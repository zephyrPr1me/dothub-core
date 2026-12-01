// Package cli_test contains integration tests that drive the CLI through
// realistic init → add → save → restore workflows using temporary directories.
// These tests exercise the happy path end-to-end and selected error paths.
package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zephyrPr1me/dothub-core/internal/cli"
	"github.com/zephyrPr1me/dothub-core/internal/config"
)

// ─── environment helpers ─────────────────────────────────────────────────────

// withTempHome redirects $HOME to a fresh temp dir for the duration of the
// test and restores it on cleanup.  All DotHub path resolution goes through
// os.UserHomeDir() which reads $HOME, so this fully isolates each test.
func withTempHome(t *testing.T) (home string) {
	t.Helper()

	_, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not available, skipping CLI integration test")
	}

	home = t.TempDir()
	orig := os.Getenv("HOME")
	t.Setenv("HOME", home)
	t.Cleanup(func() { os.Setenv("HOME", orig) })
	return home
}

// runCLI calls cli.Run and returns the error.
func runCLI(t *testing.T, args ...string) error {
	t.Helper()
	return cli.Run(args)
}

// mustRun calls cli.Run and fails the test if it returns an error.
func mustRun(t *testing.T, args ...string) {
	t.Helper()
	if err := cli.Run(args); err != nil {
		t.Fatalf("cli.Run(%v): %v", args, err)
	}
}

// ─── init ────────────────────────────────────────────────────────────────────

func TestCLI_Init_CreatesLayout(t *testing.T) {
	home := withTempHome(t)

	mustRun(t, "init")

	paths, err := config.Resolve()
	if err != nil {
		t.Fatal(err)
	}

	for _, dir := range []string{paths.RepoDir, paths.HomeDir, paths.BackupsDir} {
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("expected directory %s to exist: %v", dir, err)
		}
	}

	if _, err := os.Stat(paths.Manifest); err != nil {
		t.Errorf("manifest.json not found: %v", err)
	}

	// Git repo must be initialised.
	gitDir := filepath.Join(paths.RepoDir, ".git")
	if _, err := os.Stat(gitDir); err != nil {
		t.Errorf(".git dir not found in repo: %v", err)
	}

	_ = home
}

func TestCLI_Init_Idempotent(t *testing.T) {
	withTempHome(t)

	mustRun(t, "init")
	// Second init should not fail.
	mustRun(t, "init")
}

// ─── add ─────────────────────────────────────────────────────────────────────

func TestCLI_Add_TracksFile(t *testing.T) {
	home := withTempHome(t)
	mustRun(t, "init")

	src := filepath.Join(home, ".bashrc")
	if err := os.WriteFile(src, []byte("# bashrc\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	mustRun(t, "add", ".bashrc")

	paths, _ := config.Resolve()
	m, err := config.Load(paths.Manifest)
	if err != nil {
		t.Fatal(err)
	}

	entry, ok := m.Files[".bashrc"]
	if !ok {
		t.Fatal(".bashrc not found in manifest after add")
	}
	if entry.OriginalPath != src {
		t.Errorf("OriginalPath: got %q want %q", entry.OriginalPath, src)
	}
	if entry.SHA256 == "" {
		t.Error("SHA256 should not be empty")
	}

	stored := filepath.Join(paths.HomeDir, ".bashrc")
	if _, err := os.Stat(stored); err != nil {
		t.Errorf("stored file not found at %s: %v", stored, err)
	}
}

func TestCLI_Add_MissingFileFails(t *testing.T) {
	withTempHome(t)
	mustRun(t, "init")

	err := runCLI(t, "add", ".nonexistent_config")
	if err == nil {
		t.Fatal("expected error for nonexistent file, got nil")
	}
}

func TestCLI_Add_OutsideHomeFails(t *testing.T) {
	withTempHome(t)
	mustRun(t, "init")

	err := runCLI(t, "add", "/etc/hostname")
	if err == nil {
		t.Fatal("expected error for file outside home, got nil")
	}
}

func TestCLI_Add_SymlinkFails(t *testing.T) {
	home := withTempHome(t)
	mustRun(t, "init")

	// Create a real file and a symlink pointing to it.
	real := filepath.Join(home, ".real_secret")
	link := filepath.Join(home, ".bashrc")
	if err := os.WriteFile(real, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}

	err := runCLI(t, "add", ".bashrc")
	if err == nil {
		t.Fatal("expected error for symlink, got nil")
	}
	if !strings.Contains(err.Error(), "symbolic link") {
		t.Errorf("error should mention 'symbolic link': %v", err)
	}
}

func TestCLI_Add_UpdatesExistingEntry(t *testing.T) {
	home := withTempHome(t)
	mustRun(t, "init")

	src := filepath.Join(home, ".gitconfig")
	if err := os.WriteFile(src, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "add", ".gitconfig")

	// Overwrite source and add again.
	if err := os.WriteFile(src, []byte("v2 updated"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "add", ".gitconfig")

	paths, _ := config.Resolve()
	m, _ := config.Load(paths.Manifest)
	hash1, _ := config.HashFile(src)
	if m.Files[".gitconfig"].SHA256 != hash1 {
		t.Error("manifest SHA256 not updated after re-add")
	}
}

// ─── save ────────────────────────────────────────────────────────────────────

func TestCLI_Save_CommitsTrackedFiles(t *testing.T) {
	home := withTempHome(t)
	mustRun(t, "init")

	src := filepath.Join(home, ".zshrc")
	if err := os.WriteFile(src, []byte("# zsh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "add", ".zshrc")
	mustRun(t, "save", "-m", "first commit")

	paths, _ := config.Resolve()
	out, err := exec.Command("git", "-C", paths.RepoDir, "log", "--oneline").Output()
	if err != nil {
		t.Fatalf("git log: %v", err)
	}
	if !strings.Contains(string(out), "first commit") {
		t.Errorf("commit not found in git log: %s", out)
	}
}

func TestCLI_Save_NothingToCommit(t *testing.T) {
	home := withTempHome(t)
	mustRun(t, "init")

	src := filepath.Join(home, ".bashrc")
	if err := os.WriteFile(src, []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "add", ".bashrc")
	mustRun(t, "save", "-m", "initial")

	// Second save with no changes should not error.
	mustRun(t, "save", "-m", "nothing changed")
}

func TestCLI_Save_NoTrackedFilesFails(t *testing.T) {
	withTempHome(t)
	mustRun(t, "init")

	err := runCLI(t, "save", "-m", "empty")
	if err == nil {
		t.Fatal("expected error when no files tracked, got nil")
	}
}

// ─── restore ─────────────────────────────────────────────────────────────────

func TestCLI_Restore_YesFlag(t *testing.T) {
	home := withTempHome(t)
	mustRun(t, "init")

	src := filepath.Join(home, ".bashrc")
	original := []byte("# original content\n")
	if err := os.WriteFile(src, original, 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "add", ".bashrc")
	mustRun(t, "save", "-m", "baseline")

	// Corrupt the live file.
	if err := os.WriteFile(src, []byte("# corrupted\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	mustRun(t, "restore", ".bashrc", "--yes")

	got, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(original) {
		t.Errorf("restored content mismatch: got %q want %q", got, original)
	}
}

func TestCLI_Restore_BackupExists(t *testing.T) {
	home := withTempHome(t)
	mustRun(t, "init")

	src := filepath.Join(home, ".gitconfig")
	if err := os.WriteFile(src, []byte("[user]\n  name = test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, "add", ".gitconfig")
	mustRun(t, "save", "-m", "saved")

	// Modify live file.
	if err := os.WriteFile(src, []byte("[user]\n  name = changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	mustRun(t, "restore", ".gitconfig", "--yes")

	paths, _ := config.Resolve()
	entries, err := os.ReadDir(paths.BackupsDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Error("expected at least one backup file after restore")
	}
}

func TestCLI_Restore_UntrackedFails(t *testing.T) {
	withTempHome(t)
	mustRun(t, "init")

	err := runCLI(t, "restore", ".vimrc", "--yes")
	if err == nil {
		t.Fatal("expected error for untracked file, got nil")
	}
}

// ─── uninitialised store ──────────────────────────────────────────────────────

func TestCLI_AddWithoutInit_ReturnsError(t *testing.T) {
	withTempHome(t)
	// Intentionally do NOT run init.
	err := runCLI(t, "add", ".bashrc")
	if err == nil {
		t.Fatal("expected error when DotHub not initialised")
	}
	if !strings.Contains(err.Error(), "not initialised") {
		t.Errorf("error should mention 'not initialised': %v", err)
	}
}

// ─── unknown command ─────────────────────────────────────────────────────────

func TestCLI_UnknownCommand(t *testing.T) {
	withTempHome(t)
	err := runCLI(t, "frobnicate")
	if err == nil {
		t.Fatal("expected error for unknown command, got nil")
	}
	if !strings.Contains(err.Error(), "unknown command") {
		t.Errorf("error should mention 'unknown command': %v", err)
	}
}
