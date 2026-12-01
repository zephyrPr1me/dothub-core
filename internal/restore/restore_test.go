package restore_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zephyrPr1me/dothub-core/internal/config"
	"github.com/zephyrPr1me/dothub-core/internal/git"
	"github.com/zephyrPr1me/dothub-core/internal/restore"
)

// newTestRepo sets up a minimal DotHub-style git repository in a temp dir
// with one commit containing home/.bashrc, and returns the populated Paths.
// It redirects $HOME to the fake live-home directory so that all path
// validation (symlink checks, home-boundary checks) works correctly.
func newTestRepo(t *testing.T) (config.Paths, config.Manifest) {
	t.Helper()

	base := t.TempDir()
	repoDir := filepath.Join(base, "repo")
	homeDir := filepath.Join(repoDir, "home")
	backupsDir := filepath.Join(base, "backups")
	manifestPath := filepath.Join(repoDir, "manifest.json")

	for _, d := range []string{homeDir, backupsDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	// Init git.
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not available, skipping restore test")
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command(gitBin, args...)
		cmd.Dir = repoDir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init")
	run("config", "user.name", "test")
	run("config", "user.email", "test@test.local")

	// Write a known file.
	bashrcContent := []byte("# test bashrc\nexport TEST=1\n")
	bashrcInRepo := filepath.Join(homeDir, ".bashrc")
	if err := os.WriteFile(bashrcInRepo, bashrcContent, 0o600); err != nil {
		t.Fatal(err)
	}

	hash, err := config.HashFile(bashrcInRepo)
	if err != nil {
		t.Fatal(err)
	}

	// Create a fake live home dir and redirect $HOME there.
	// This ensures safeResolveDst's home-boundary check passes.
	liveHome := filepath.Join(base, "livehome")
	if err := os.MkdirAll(liveHome, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", liveHome)

	liveBashrc := filepath.Join(liveHome, ".bashrc")
	if err := os.WriteFile(liveBashrc, []byte("# old content"), 0o600); err != nil {
		t.Fatal(err)
	}

	m := config.Manifest{
		Version: "1",
		Files: map[string]config.FileEntry{
			".bashrc": {
				OriginalPath: liveBashrc,
				RepoPath:     "home/.bashrc",
				SHA256:       hash,
				UpdatedAt:    config.Now(),
			},
		},
	}
	if err := config.Save(manifestPath, m); err != nil {
		t.Fatal(err)
	}

	run("add", ".")
	run("commit", "-m", "initial")

	paths := config.Paths{
		DataDir:    base,
		RepoDir:    repoDir,
		HomeDir:    homeDir,
		BackupsDir: backupsDir,
		Manifest:   manifestPath,
	}
	return paths, m
}

// ─── Tests ───────────────────────────────────────────────────────────────────

func TestRestore_RestoredContentMatchesBlob(t *testing.T) {
	paths, m := newTestRepo(t)

	opts := restore.Options{
		Target: ".bashrc",
		Commit: "HEAD",
		Yes:    true,
		Stdout: os.Stdout,
	}

	result, err := restore.Run(paths, m, opts)
	if err != nil {
		t.Fatalf("restore.Run: %v", err)
	}

	if result.RelPath != ".bashrc" {
		t.Errorf("RelPath: got %q want .bashrc", result.RelPath)
	}

	// Restored file should contain the repo content.
	got, err := os.ReadFile(m.Files[".bashrc"].OriginalPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "export TEST=1") {
		t.Errorf("restored content does not match repo blob: %q", got)
	}
}

func TestRestore_BackupCreated(t *testing.T) {
	paths, m := newTestRepo(t)

	opts := restore.Options{Target: ".bashrc", Yes: true, Stdout: os.Stdout}
	result, err := restore.Run(paths, m, opts)
	if err != nil {
		t.Fatalf("restore.Run: %v", err)
	}

	if result.BackupPath == "" {
		t.Fatal("expected BackupPath to be set")
	}
	if _, err := os.Stat(result.BackupPath); err != nil {
		t.Errorf("backup file missing at %s: %v", result.BackupPath, err)
	}
}

func TestRestore_SHA256Verified(t *testing.T) {
	paths, m := newTestRepo(t)

	opts := restore.Options{Target: ".bashrc", Yes: true, Stdout: os.Stdout}
	result, err := restore.Run(paths, m, opts)
	if err != nil {
		t.Fatalf("restore.Run: %v", err)
	}

	actual, err := config.HashFile(m.Files[".bashrc"].OriginalPath)
	if err != nil {
		t.Fatal(err)
	}
	if result.SHA256 != actual {
		t.Errorf("SHA256 mismatch: result=%s actual=%s", result.SHA256, actual)
	}
}

func TestRestore_UntrackedTargetFails(t *testing.T) {
	paths, m := newTestRepo(t)

	opts := restore.Options{Target: ".vimrc", Yes: true, Stdout: os.Stdout}
	_, err := restore.Run(paths, m, opts)
	if err == nil {
		t.Fatal("expected error for untracked file, got nil")
	}
	if !strings.Contains(err.Error(), "not tracked") {
		t.Errorf("error should mention 'not tracked': %v", err)
	}
}

func TestRestore_InvalidCommitFails(t *testing.T) {
	paths, m := newTestRepo(t)

	opts := restore.Options{Target: ".bashrc", Commit: "deadbeef000", Yes: true, Stdout: os.Stdout}
	_, err := restore.Run(paths, m, opts)
	if err == nil {
		t.Fatal("expected error for invalid commit, got nil")
	}
	if !strings.Contains(err.Error(), "commit not found") {
		t.Errorf("error should mention 'commit not found': %v", err)
	}
}

func TestRestore_CancelledByUser(t *testing.T) {
	paths, m := newTestRepo(t)

	// Inject a reader that answers "n".
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	w.WriteString("n\n")
	w.Close()

	opts := restore.Options{
		Target: ".bashrc",
		Yes:    false,
		Stdin:  r,
		Stdout: os.Stdout,
	}
	_, err = restore.Run(paths, m, opts)
	if err == nil {
		t.Fatal("expected cancellation error, got nil")
	}
	if !strings.Contains(err.Error(), "cancelled") {
		t.Errorf("error should mention 'cancelled': %v", err)
	}
}

func TestRestore_TildeTarget(t *testing.T) {
	paths, m := newTestRepo(t)

	// $HOME is already set to liveHome by newTestRepo.
	// Confirm that "~/.bashrc" resolves to the same entry as ".bashrc".
	opts := restore.Options{
		Target: "~/.bashrc",
		Yes:    true,
		Stdout: os.Stdout,
	}
	result, err := restore.Run(paths, m, opts)
	if err != nil {
		t.Fatalf("restore.Run with tilde path: %v", err)
	}
	if result.RelPath != ".bashrc" {
		t.Errorf("RelPath: got %q want .bashrc", result.RelPath)
	}
}

func TestRestore_EnsureRepoHasHead(t *testing.T) {
	paths, _ := newTestRepo(t)

	// Verify git.ResolveRev works (dependency used by restore).
	hash, err := git.ResolveRev(paths.RepoDir, "HEAD")
	if err != nil {
		t.Fatalf("ResolveRev HEAD: %v", err)
	}
	if len(hash) != 40 {
		t.Errorf("expected 40-char hash, got %q", hash)
	}
}
