package backup_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zephyrPr1me/dothub-core/internal/backup"
	"github.com/zephyrPr1me/dothub-core/internal/config"
)

func TestSnapshot_CreatesBackupFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, ".bashrc")
	backupsDir := filepath.Join(dir, "backups")

	content := []byte("# bashrc content\nexport PATH=$PATH:~/bin\n")
	if err := os.WriteFile(src, content, 0o644); err != nil {
		t.Fatal(err)
	}

	bakPath, err := backup.Snapshot(src, backupsDir)
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}

	// File exists.
	if _, err := os.Stat(bakPath); err != nil {
		t.Fatalf("backup file not found at %s: %v", bakPath, err)
	}

	// Name follows the pattern.
	base := filepath.Base(bakPath)
	if !strings.HasPrefix(base, ".bashrc.") || !strings.HasSuffix(base, ".bak") {
		t.Errorf("unexpected backup filename: %s", base)
	}

	// Content matches source.
	got, err := os.ReadFile(bakPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(content) {
		t.Errorf("backup content mismatch: got %q want %q", got, content)
	}
}

func TestSnapshot_HashMatchesSource(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, ".zshrc")
	backupsDir := filepath.Join(dir, "backups")

	if err := os.WriteFile(src, []byte("zsh config"), 0o600); err != nil {
		t.Fatal(err)
	}

	srcHash, err := config.HashFile(src)
	if err != nil {
		t.Fatal(err)
	}

	bakPath, err := backup.Snapshot(src, backupsDir)
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}

	bakHash, err := config.HashFile(bakPath)
	if err != nil {
		t.Fatal(err)
	}

	if srcHash != bakHash {
		t.Errorf("hash mismatch: src=%s bak=%s", srcHash, bakHash)
	}
}

func TestSnapshot_CreatesBackupsDirIfMissing(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "file.txt")
	backupsDir := filepath.Join(dir, "deep", "nested", "backups")

	if err := os.WriteFile(src, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	bakPath, err := backup.Snapshot(src, backupsDir)
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if _, err := os.Stat(bakPath); err != nil {
		t.Fatalf("backup not found: %v", err)
	}
}

func TestSnapshot_MissingSourceFails(t *testing.T) {
	dir := t.TempDir()
	_, err := backup.Snapshot(filepath.Join(dir, "nonexistent.txt"), dir)
	if err == nil {
		t.Fatal("expected error for missing source file, got nil")
	}
}

func TestSnapshot_DirectorySourceFails(t *testing.T) {
	dir := t.TempDir()
	subdir := filepath.Join(dir, "subdir")
	if err := os.Mkdir(subdir, 0o700); err != nil {
		t.Fatal(err)
	}
	_, err := backup.Snapshot(subdir, dir)
	if err == nil {
		t.Fatal("expected error when source is a directory, got nil")
	}
}

func TestSnapshot_SymlinkSourceFails(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.txt")
	link := filepath.Join(dir, "link.txt")
	if err := os.WriteFile(real, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	_, err := backup.Snapshot(link, filepath.Join(dir, "backups"))
	if err == nil {
		t.Fatal("expected error when source is a symlink, got nil")
	}
	if !strings.Contains(err.Error(), "symbolic link") {
		t.Errorf("error should mention 'symbolic link': %v", err)
	}
}

func TestSnapshot_MultipleBackupsCoexist(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, ".gitconfig")
	backupsDir := filepath.Join(dir, "backups")

	if err := os.WriteFile(src, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	bak1, err := backup.Snapshot(src, backupsDir)
	if err != nil {
		t.Fatal(err)
	}

	// Modify source, snapshot again.
	if err := os.WriteFile(src, []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	bak2, err := backup.Snapshot(src, backupsDir)
	if err != nil {
		t.Fatal(err)
	}

	if bak1 == bak2 {
		t.Error("two snapshots should have different paths")
	}

	entries, err := os.ReadDir(backupsDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) < 2 {
		t.Errorf("expected at least 2 backup files, got %d", len(entries))
	}
}
