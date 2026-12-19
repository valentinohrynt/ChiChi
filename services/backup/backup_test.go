package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func createTestSQLite(t *testing.T, path string) {
	t.Helper()
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Exec("create table sample (id integer primary key, value text); insert into sample(value) values ('backup-check');"); err != nil {
		t.Fatal(err)
	}
}

func TestBackupCreateRestoreVerifyAndRejectUnsafeArchives(t *testing.T) {
	base := t.TempDir()
	dbPath := filepath.Join(base, "data.sqlite")
	createTestSQLite(t, dbPath)
	if err := os.WriteFile(filepath.Join(base, ".env"), []byte("APP_KEY=secret-placeholder\nDATABASE_URL=sqlite:data.sqlite\n"), 0600); err != nil {
		t.Fatal(err)
	}
	privateDir := filepath.Join(base, "storage", "app", "private")
	if err := os.MkdirAll(privateDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(privateDir, "note.txt"), []byte("private note"), 0600); err != nil {
		t.Fatal(err)
	}
	// Symlinks inside storage are not followed/copied.
	if err := os.Symlink(dbPath, filepath.Join(privateDir, "link")); err != nil {
		// Symlink may require elevated rights on Windows; skip only the link fixture.
	}
	result, err := Create(context.Background(), CreateOptions{
		BaseDir: base, DatabaseDriver: "sqlite",
		Snapshot: func(_ context.Context, destination string) error {
			raw, err := os.ReadFile(dbPath)
			if err != nil {
				return err
			}
			return os.WriteFile(destination, raw, 0600)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Manifest.HasEnv || len(result.Manifest.Files) != 3 || result.Size == 0 || len(result.SHA256) != 64 {
		t.Fatalf("backup result: %#v", result)
	}
	// Restore requires explicit confirmation and an empty/new target.
	target := filepath.Join(t.TempDir(), "restored")
	if _, err := Restore(context.Background(), RestoreOptions{ArchivePath: result.Path, TargetDir: target, Confirmation: ""}); err == nil {
		t.Fatal("restore without confirmation accepted")
	}
	restored, err := Restore(context.Background(), RestoreOptions{ArchivePath: result.Path, TargetDir: target, Confirmation: "RESTORE"})
	if err != nil || !restored.Verified || restored.Manifest.FormatVersion != FormatVersion {
		t.Fatalf("restore: %#v %v", restored, err)
	}
	if raw, err := os.ReadFile(filepath.Join(target, ".env")); err != nil || !strings.Contains(string(raw), "APP_KEY=") {
		t.Fatalf("restored env missing: %v", err)
	}
	if raw, err := os.ReadFile(filepath.Join(target, "storage", "app", "private", "note.txt")); err != nil || string(raw) != "private note" {
		t.Fatalf("restored storage missing: %v", err)
	}
	conn, err := sql.Open("sqlite", filepath.Join(target, "database", "chichi.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var value string
	if err := conn.QueryRow("select value from sample limit 1").Scan(&value); err != nil || value != "backup-check" {
		t.Fatalf("restored DB content: %q %v", value, err)
	}
	// Non-empty target is never overwritten.
	if _, err := Restore(context.Background(), RestoreOptions{ArchivePath: result.Path, TargetDir: target, Confirmation: "RESTORE"}); err == nil {
		t.Fatal("existing restore target overwritten")
	}
	// Corrupted/tampered archive fails verification.
	corruptPath := filepath.Join(t.TempDir(), "corrupt.tar.gz")
	raw, _ := os.ReadFile(result.Path)
	raw[len(raw)-1] ^= 0xff
	if err := os.WriteFile(corruptPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(context.Background(), RestoreOptions{ArchivePath: corruptPath, TargetDir: filepath.Join(t.TempDir(), "bad"), Confirmation: "RESTORE"}); err == nil {
		t.Fatal("corrupted archive accepted")
	}
	// Path traversal entries are rejected.
	var malicious bytes.Buffer
	gz := gzip.NewWriter(&malicious)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: "../escape.txt", Mode: 0600, Size: 1, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("x"))
	_ = tw.Close()
	_ = gz.Close()
	maliciousPath := filepath.Join(t.TempDir(), "traversal.tar.gz")
	_ = os.WriteFile(maliciousPath, malicious.Bytes(), 0600)
	if _, err := Restore(context.Background(), RestoreOptions{ArchivePath: maliciousPath, TargetDir: filepath.Join(t.TempDir(), "evil"), Confirmation: "RESTORE"}); err == nil {
		t.Fatal("path traversal archive accepted")
	}
	if _, err := Create(context.Background(), CreateOptions{BaseDir: base, DatabaseDriver: "postgres"}); err == nil {
		t.Fatal("non-SQLite portable backup accepted")
	}
}
