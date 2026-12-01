package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// FileEntry records everything DotHub knows about one tracked config file.
type FileEntry struct {
	// OriginalPath is the absolute source location, e.g. /home/arthas/.bashrc
	OriginalPath string `json:"original_path"`
	// RepoPath is the path inside repo/ relative to repo root, e.g. home/.bashrc
	RepoPath string `json:"repo_path"`
	// SHA256 is the hex-encoded sha256 of the last-added/saved content.
	SHA256 string `json:"sha256"`
	// UpdatedAt is an RFC3339 timestamp of the last add/save.
	UpdatedAt string `json:"updated_at"`
}

// Manifest is the in-memory representation of manifest.json.
type Manifest struct {
	Version string               `json:"version"`
	Files   map[string]FileEntry `json:"files"`
}

// Load reads and unmarshals manifest.json at the given path.
// It upgrades the old "files": {} form (map[string]interface{}) transparently:
// if the file field is empty, it initialises to an empty map.
func Load(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("cannot read manifest: %w", err)
	}

	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("cannot parse manifest: %w", err)
	}
	if m.Files == nil {
		m.Files = make(map[string]FileEntry)
	}
	return m, nil
}

// Save marshals m and atomically overwrites the manifest at path.
// The manifest is written with mode 0600 — it records file paths and checksums
// that may be sensitive.  Writes via a sibling temp file so a crash cannot
// leave the manifest partially written.
func Save(path string, m Manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("cannot encode manifest: %w", err)
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("cannot write manifest temp file: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("cannot replace manifest.json: %w", err)
	}
	return nil
}

// HashFile computes the sha256 of the file at path and returns the hex string.
func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("cannot open file for hashing: %w", err)
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("cannot hash file: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// CopyFile copies src to dst, creating parent directories as needed.
// dst is written with mode 0600 (config files may contain tokens/keys) and
// atomically via a temp file.
func CopyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return fmt.Errorf("cannot create destination directory: %w", err)
	}

	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("cannot open source file: %w", err)
	}
	defer in.Close()

	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("cannot create destination temp file: %w", err)
	}

	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("cannot copy file contents: %w", err)
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("cannot close destination temp file: %w", err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("cannot rename temp file into place: %w", err)
	}
	return nil
}

// Now returns the current time formatted as RFC3339.
func Now() string {
	return time.Now().UTC().Format(time.RFC3339)
}
