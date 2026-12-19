// Package backup creates and verifies portable, checksummed backups for a
// single SQLite workspace: consistent database snapshot, .env configuration
// and storage/app files. Restore always verifies into a new offline directory.
package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go.laravel.com/db"

	_ "modernc.org/sqlite"
)

const FormatVersion = "chichi.backup/v1"

type FileEntry struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type Manifest struct {
	FormatVersion string      `json:"format_version"`
	CreatedAt     time.Time   `json:"created_at"`
	Application   string      `json:"application"`
	Database      string      `json:"database"`
	HasEnv        bool        `json:"has_env"`
	Files         []FileEntry `json:"files"`
}

type CreateOptions struct {
	BaseDir        string
	DatabaseDriver string
	OutputDir      string
	MaxFiles       int
	MaxTotalBytes  int64
	// Snapshot overrides the default SQLite VACUUM INTO snapshot operation.
	// It is intended for tests and custom database adapters.
	Snapshot func(ctx context.Context, destination string) error
}

type ArchiveResult struct {
	Path     string   `json:"path"`
	Size     int64    `json:"size"`
	SHA256   string   `json:"sha256"`
	Manifest Manifest `json:"manifest"`
}

type filePayload struct {
	archivePath string
	sourcePath  string
}

func validateOptions(options CreateOptions) (CreateOptions, error) {
	if options.BaseDir == "" {
		options.BaseDir = "."
	}
	absBase, err := filepath.Abs(options.BaseDir)
	if err != nil {
		return options, err
	}
	options.BaseDir = absBase
	if options.DatabaseDriver == "" {
		options.DatabaseDriver = "sqlite"
	}
	if options.DatabaseDriver != "sqlite" {
		return options, errors.New("portable backup creation currently supports SQLite only; use native database backup tools for other drivers")
	}
	if options.OutputDir == "" {
		options.OutputDir = filepath.Join(options.BaseDir, "storage", "backups")
	}
	if !filepath.IsAbs(options.OutputDir) {
		options.OutputDir = filepath.Join(options.BaseDir, options.OutputDir)
	}
	if options.MaxFiles == 0 {
		options.MaxFiles = 5000
	}
	if options.MaxFiles < 1 || options.MaxFiles > 20000 {
		return options, errors.New("backup file limit out of range")
	}
	if options.MaxTotalBytes == 0 {
		options.MaxTotalBytes = 4 * 1024 * 1024 * 1024
	}
	if options.MaxTotalBytes < 1024*1024 || options.MaxTotalBytes > 20*1024*1024*1024 {
		return options, errors.New("backup byte limit out of range")
	}
	return options, nil
}

func fileHash(path string) (int64, string, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	return size, hex.EncodeToString(hash.Sum(nil)), err
}

func sqliteQuickCheck(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	header := make([]byte, 16)
	_, err = io.ReadFull(file, header)
	file.Close()
	if err != nil || string(header) != "SQLite format 3\x00" {
		return errors.New("backup database is not a valid SQLite file")
	}
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer conn.Close()
	var result string
	if err := conn.QueryRow("PRAGMA quick_check").Scan(&result); err != nil || result != "ok" {
		return errors.New("SQLite quick_check failed")
	}
	return nil
}

// Create snapshots SQLite with VACUUM INTO for a transactionally consistent
// backup even while the application is running. All output files are written
// atomically with private permissions.
func Create(ctx context.Context, options CreateOptions) (ArchiveResult, error) {
	var result ArchiveResult
	options, err := validateOptions(options)
	if err != nil {
		return result, err
	}
	if err := os.MkdirAll(options.OutputDir, 0700); err != nil {
		return result, err
	}
	tempDir, err := os.MkdirTemp(options.OutputDir, ".chichi-backup-*")
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(tempDir)
	snapshotPath := filepath.Join(tempDir, "database.sqlite")
	if options.Snapshot != nil {
		if err := options.Snapshot(ctx, snapshotPath); err != nil {
			return result, errors.New("custom database snapshot failed")
		}
	} else {
		escaped := strings.ReplaceAll(filepath.ToSlash(snapshotPath), "'", "''")
		if _, err := db.Exec(ctx, "VACUUM INTO '"+escaped+"'"); err != nil {
			return result, errors.New("SQLite backup snapshot failed")
		}
	}
	if err := sqliteQuickCheck(snapshotPath); err != nil {
		return result, err
	}
	payloads := []filePayload{{archivePath: "database/chichi.sqlite", sourcePath: snapshotPath}}
	if info, err := os.Stat(filepath.Join(options.BaseDir, ".env")); err == nil && info.Mode().IsRegular() {
		payloads = append(payloads, filePayload{archivePath: ".env", sourcePath: filepath.Join(options.BaseDir, ".env")})
	}
	storageRoot := filepath.Join(options.BaseDir, "storage", "app")
	if info, err := os.Lstat(storageRoot); err == nil && info.IsDir() && info.Mode()&os.ModeSymlink == 0 {
		err := filepath.WalkDir(storageRoot, func(current string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				return nil
			}
			if entry.Type()&os.ModeSymlink != 0 || !entry.Type().IsRegular() {
				return nil
			}
			if len(payloads) >= options.MaxFiles {
				return errors.New("backup file limit exceeded")
			}
			rel, err := filepath.Rel(options.BaseDir, current)
			if err != nil || strings.HasPrefix(rel, "..") {
				return errors.New("backup path escaped base directory")
			}
			payloads = append(payloads, filePayload{archivePath: filepath.ToSlash(rel), sourcePath: current})
			return nil
		})
		if err != nil {
			return result, err
		}
	}
	sort.Slice(payloads, func(i, j int) bool { return payloads[i].archivePath < payloads[j].archivePath })
	manifest := Manifest{FormatVersion: FormatVersion, CreatedAt: time.Now().UTC(), Application: "ChiChi", Database: "database/chichi.sqlite"}
	var totalBytes int64
	for _, item := range payloads {
		size, hash, err := fileHash(item.sourcePath)
		if err != nil {
			return result, err
		}
		totalBytes += size
		if totalBytes > options.MaxTotalBytes {
			return result, errors.New("backup exceeds maximum total size")
		}
		manifest.Files = append(manifest.Files, FileEntry{Path: item.archivePath, Size: size, SHA256: hash})
		if item.archivePath == ".env" {
			manifest.HasEnv = true
		}
	}
	archiveName := "chichi-backup-" + manifest.CreatedAt.Format("20060102-150405") + ".tar.gz"
	archivePath := filepath.Join(options.OutputDir, archiveName)
	if _, err := os.Lstat(archivePath); err == nil {
		archiveName = "chichi-backup-" + manifest.CreatedAt.Format("20060102-150405.000000000") + ".tar.gz"
		archivePath = filepath.Join(options.OutputDir, archiveName)
	}
	tempArchive, err := os.CreateTemp(options.OutputDir, ".chichi-archive-*")
	if err != nil {
		return result, err
	}
	tempName := tempArchive.Name()
	cleanup := true
	defer func() {
		tempArchive.Close()
		if cleanup {
			_ = os.Remove(tempName)
		}
	}()
	if err := tempArchive.Chmod(0600); err != nil {
		return result, err
	}
	gzipWriter := gzip.NewWriter(tempArchive)
	gzipWriter.Name = "chichi-backup.tar"
	gzipWriter.ModTime = manifest.CreatedAt
	tarWriter := tar.NewWriter(gzipWriter)
	for _, item := range payloads {
		info, err := os.Stat(item.sourcePath)
		if err != nil {
			return result, err
		}
		header := &tar.Header{Name: item.archivePath, Mode: 0600, Size: info.Size(), ModTime: info.ModTime().UTC(), Typeflag: tar.TypeReg}
		if err := tarWriter.WriteHeader(header); err != nil {
			return result, err
		}
		file, err := os.Open(item.sourcePath)
		if err != nil {
			return result, err
		}
		if _, err := io.Copy(tarWriter, file); err != nil {
			file.Close()
			return result, err
		}
		file.Close()
	}
	manifestRaw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return result, err
	}
	if err := tarWriter.WriteHeader(&tar.Header{Name: "manifest.json", Mode: 0600, Size: int64(len(manifestRaw)), ModTime: manifest.CreatedAt, Typeflag: tar.TypeReg}); err != nil {
		return result, err
	}
	if _, err := tarWriter.Write(manifestRaw); err != nil {
		return result, err
	}
	if err := tarWriter.Close(); err != nil {
		return result, err
	}
	if err := gzipWriter.Close(); err != nil {
		return result, err
	}
	if err := tempArchive.Sync(); err != nil {
		return result, err
	}
	if err := tempArchive.Close(); err != nil {
		return result, err
	}
	if err := os.Rename(tempName, archivePath); err != nil {
		return result, err
	}
	cleanup = false
	archiveInfo, err := os.Stat(archivePath)
	if err != nil {
		return result, err
	}
	_, archiveHash, err := fileHash(archivePath)
	if err != nil {
		return result, err
	}
	return ArchiveResult{Path: archivePath, Size: archiveInfo.Size(), SHA256: archiveHash, Manifest: manifest}, nil
}

type RestoreOptions struct {
	ArchivePath   string
	TargetDir     string
	Confirmation  string
	MaxFiles      int
	MaxTotalBytes int64
}

type RestoreResult struct {
	TargetDir string   `json:"target_dir"`
	Manifest  Manifest `json:"manifest"`
	Verified  bool     `json:"verified"`
}

func safeArchivePath(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsRune(name, 0) {
		return "", errors.New("unsafe archive path")
	}
	cleaned := path.Clean(name)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", errors.New("unsafe archive path")
	}
	return cleaned, nil
}

// Restore extracts and validates a backup into a new (or empty) directory. It
// never overwrites a running installation.
func Restore(ctx context.Context, options RestoreOptions) (RestoreResult, error) {
	var result RestoreResult
	if options.Confirmation != "RESTORE" {
		return result, errors.New("restore requires explicit confirmation RESTORE while all processes are stopped")
	}
	if options.ArchivePath == "" || options.TargetDir == "" {
		return result, errors.New("archive and target directory required")
	}
	if options.MaxFiles == 0 {
		options.MaxFiles = 5000
	}
	if options.MaxTotalBytes == 0 {
		options.MaxTotalBytes = 4 * 1024 * 1024 * 1024
	}
	if options.MaxFiles < 1 || options.MaxFiles > 20000 || options.MaxTotalBytes < 1024*1024 {
		return result, errors.New("invalid restore limits")
	}
	target, err := filepath.Abs(options.TargetDir)
	if err != nil {
		return result, err
	}
	if info, err := os.Lstat(target); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return result, errors.New("restore target must be a new or empty directory")
		}
		entries, err := os.ReadDir(target)
		if err != nil || len(entries) > 0 {
			return result, errors.New("restore target must be empty; existing installations are never overwritten")
		}
		// Remove empty target so staging can be atomically renamed into place.
		if err := os.Remove(target); err != nil {
			return result, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return result, err
	}
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return result, err
	}
	staging, err := os.MkdirTemp(parent, ".chichi-restore-*")
	if err != nil {
		return result, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(staging)
		}
	}()
	archive, err := os.Open(options.ArchivePath)
	if err != nil {
		return result, err
	}
	defer archive.Close()
	gzipReader, err := gzip.NewReader(archive)
	if err != nil {
		return result, errors.New("invalid backup archive")
	}
	defer gzipReader.Close()
	tarReader := tar.NewReader(gzipReader)
	extracted := map[string]FileEntry{}
	var manifest *Manifest
	var totalBytes int64
	count := 0
	for {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return result, errors.New("corrupt backup archive")
		}
		name, err := safeArchivePath(header.Name)
		if err != nil {
			return result, err
		}
		if header.Typeflag != tar.TypeReg {
			return result, errors.New("backup contains unsupported entry type")
		}
		count++
		if count > options.MaxFiles {
			return result, errors.New("backup exceeds file limit")
		}
		if header.Size < 0 || header.Size > options.MaxTotalBytes {
			return result, errors.New("backup entry too large")
		}
		totalBytes += header.Size
		if totalBytes > options.MaxTotalBytes {
			return result, errors.New("backup exceeds total size limit")
		}
		if name == "manifest.json" {
			if header.Size > 1024*1024 {
				return result, errors.New("backup manifest too large")
			}
			raw, err := io.ReadAll(io.LimitReader(tarReader, header.Size+1))
			if err != nil || int64(len(raw)) != header.Size {
				return result, errors.New("invalid backup manifest")
			}
			var parsed Manifest
			if err := json.Unmarshal(raw, &parsed); err != nil {
				return result, errors.New("invalid backup manifest JSON")
			}
			manifest = &parsed
			continue
		}
		destination := filepath.Join(staging, filepath.FromSlash(name))
		if !strings.HasPrefix(destination, staging+string(os.PathSeparator)) {
			return result, errors.New("unsafe archive path")
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
			return result, err
		}
		file, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return result, err
		}
		hash := sha256.New()
		written, copyErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(tarReader, header.Size+1))
		closeErr := file.Close()
		if copyErr != nil || closeErr != nil || written != header.Size {
			return result, errors.New("backup entry extraction failed")
		}
		extracted[name] = FileEntry{Path: name, Size: written, SHA256: hex.EncodeToString(hash.Sum(nil))}
	}
	// Drain the gzip stream so its CRC/ISIZE footer is verified even after the
	// tar end-of-archive marker was consumed.
	if _, err := io.Copy(io.Discard, io.LimitReader(gzipReader, 1024*1024)); err != nil {
		return result, errors.New("backup archive checksum failed")
	}
	if manifest == nil {
		return result, errors.New("backup manifest missing")
	}
	if manifest.FormatVersion != FormatVersion {
		return result, fmt.Errorf("unsupported backup format version %q", manifest.FormatVersion)
	}
	if len(manifest.Files) != len(extracted) {
		return result, errors.New("backup file list does not match manifest")
	}
	for _, expected := range manifest.Files {
		actual, exists := extracted[expected.Path]
		if !exists || actual.Size != expected.Size || actual.SHA256 != expected.SHA256 {
			return result, fmt.Errorf("backup checksum mismatch for %s", expected.Path)
		}
	}
	dbPath := filepath.Join(staging, filepath.FromSlash(manifest.Database))
	if err := sqliteQuickCheck(dbPath); err != nil {
		return result, err
	}
	if manifest.HasEnv {
		if _, err := os.Stat(filepath.Join(staging, ".env")); err != nil {
			return result, errors.New("backup manifest declares .env but it is missing")
		}
	}
	if err := os.Rename(staging, target); err != nil {
		return result, err
	}
	cleanup = false
	return RestoreResult{TargetDir: target, Manifest: *manifest, Verified: true}, nil
}
