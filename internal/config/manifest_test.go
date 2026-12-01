package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zephyrPr1me/dothub-core/internal/config"
)

// ─── HashFile ────────────────────────────────────────────────────────────────

func TestHashFile_KnownContent(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "data.txt")
	// echo -n "hello" | sha256sum → 2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824
	if err := os.WriteFile(f, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := config.HashFile(f)
	if err != nil {
		t.Fatalf("HashFile: %v", err)
	}
	want := "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	if got != want {
		t.Errorf("hash mismatch\n  got  %s\n  want %s", got, want)
	}
}

func TestHashFile_MissingFile(t *testing.T) {
	_, err := config.HashFile("/nonexistent/path/file.txt")
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
}

// ─── CopyFile ────────────────────────────────────────────────────────────────

func TestCopyFile_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	dst := filepath.Join(dir, "sub", "dst.txt") // sub/ does not exist yet

	content := []byte("dotfile content\n")
	if err := os.WriteFile(src, content, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := config.CopyFile(src, dst); err != nil {
		t.Fatalf("CopyFile: %v", err)
	}

	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != string(content) {
		t.Errorf("content mismatch: got %q want %q", got, content)
	}
}

func TestCopyFile_MissingSrc(t *testing.T) {
	dir := t.TempDir()
	err := config.CopyFile(filepath.Join(dir, "nope.txt"), filepath.Join(dir, "dst.txt"))
	if err == nil {
		t.Fatal("expected error for missing source, got nil")
	}
}

// ─── Manifest Load / Save ────────────────────────────────────────────────────

func TestManifest_SaveLoad_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "manifest.json")

	m := config.Manifest{
		Version: "1",
		Files: map[string]config.FileEntry{
			".bashrc": {
				OriginalPath: "/home/user/.bashrc",
				RepoPath:     "home/.bashrc",
				SHA256:       "abc123",
				UpdatedAt:    "2026-12-01T00:00:00Z",
			},
		},
	}

	if err := config.Save(path, m); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if loaded.Version != "1" {
		t.Errorf("version: got %q want %q", loaded.Version, "1")
	}
	entry, ok := loaded.Files[".bashrc"]
	if !ok {
		t.Fatal(".bashrc not found in loaded manifest")
	}
	if entry.SHA256 != "abc123" {
		t.Errorf("sha256: got %q want %q", entry.SHA256, "abc123")
	}
}

func TestManifest_Load_EmptyFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "manifest.json")
	// Old Day-1 format with files as empty object.
	if err := os.WriteFile(path, []byte(`{"version":"1","files":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	m, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if m.Files == nil {
		t.Error("Files map should not be nil after loading empty object")
	}
}

func TestManifest_Load_MissingFile(t *testing.T) {
	_, err := config.Load("/nonexistent/manifest.json")
	if err == nil {
		t.Fatal("expected error for missing manifest, got nil")
	}
}

func TestManifest_Save_AtomicOnCorrupt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "manifest.json")

	m1 := config.Manifest{Version: "1", Files: map[string]config.FileEntry{}}
	if err := config.Save(path, m1); err != nil {
		t.Fatal(err)
	}

	// Confirm original is intact even after a second save.
	m2 := config.Manifest{Version: "1", Files: map[string]config.FileEntry{
		".zshrc": {OriginalPath: "/home/u/.zshrc", SHA256: "def456"},
	}}
	if err := config.Save(path, m2); err != nil {
		t.Fatal(err)
	}

	loaded, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := loaded.Files[".zshrc"]; !ok {
		t.Error(".zshrc should be present after second save")
	}
	// Temp file must have been cleaned up.
	if _, err := os.Stat(path + ".tmp"); err == nil {
		t.Error("temp file should not exist after successful save")
	}
}

// ─── Now ─────────────────────────────────────────────────────────────────────

func TestNow_RFC3339(t *testing.T) {
	ts := config.Now()
	if !strings.HasSuffix(ts, "Z") {
		t.Errorf("Now() should return UTC time ending in Z, got %q", ts)
	}
	if len(ts) < 20 {
		t.Errorf("Now() string too short: %q", ts)
	}
}
