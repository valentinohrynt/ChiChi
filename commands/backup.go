package commands

import (
	"context"
	"errors"
	"flag"
	"os"

	"app/services"
	"app/services/backup"

	"go.laravel.com/console"
)

type BackupCreate struct {
	output string
}

func (*BackupCreate) Name() string { return "chichi:backup-create" }
func (*BackupCreate) Description() string {
	return "Create a verified checksummed SQLite workspace backup archive"
}
func (c *BackupCreate) Flags(f *flag.FlagSet) {
	f.StringVar(&c.output, "output", "", "Backup output directory (default storage/backups)")
}
func (c *BackupCreate) Run(ctx context.Context, out *console.Console) error {
	base := os.Getenv("APP_BASE_PATH")
	if base == "" {
		base = "."
	}
	result, err := backup.Create(ctx, backup.CreateOptions{
		BaseDir: base, DatabaseDriver: services.From(ctx).InternalDriver, OutputDir: c.output,
	})
	if err != nil {
		return err
	}
	out.Successf("Backup created: %s (%d bytes, SHA-256 %s). Archive contains .env secrets if present; store privately.", result.Path, result.Size, result.SHA256)
	return nil
}

type BackupRestore struct {
	archive string
	target  string
	confirm string
}

func (*BackupRestore) Name() string { return "chichi:backup-restore" }
func (*BackupRestore) Description() string {
	return "Verify and restore a backup into a new offline directory"
}
func (c *BackupRestore) Flags(f *flag.FlagSet) {
	f.StringVar(&c.archive, "archive", "", "Backup archive path")
	f.StringVar(&c.target, "target", "", "New or empty restore directory")
	f.StringVar(&c.confirm, "confirm-restore", "", "Type RESTORE after stopping all ChiChi processes")
}
func (c *BackupRestore) Run(ctx context.Context, out *console.Console) error {
	if services.From(ctx).LiveEnabled {
		return errors.New("stop messaging and disable CHICHI_GO_LIVE before restoring a backup")
	}
	if c.archive == "" || c.target == "" {
		return errors.New("--archive and --target are required")
	}
	result, err := backup.Restore(ctx, backup.RestoreOptions{ArchivePath: c.archive, TargetDir: c.target, Confirmation: c.confirm})
	if err != nil {
		return err
	}
	out.Successf("Backup verified with SQLite quick_check and checksums; restored into %s. Point APP_BASE_PATH at this directory only after reviewing .env and permissions.", result.TargetDir)
	return nil
}
