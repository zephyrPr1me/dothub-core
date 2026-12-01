// Package config resolves DotHub's well-known storage paths.
package config

import (
	"os"
	"path/filepath"
)

// Paths holds every directory and file location DotHub cares about.
type Paths struct {
	// DataDir is ~/.local/share/dothub
	DataDir string
	// RepoDir is ~/.local/share/dothub/repo  (the git repository root)
	RepoDir string
	// HomeDir is ~/.local/share/dothub/repo/home  (tracked files live here)
	HomeDir string
	// BackupsDir is ~/.local/share/dothub/backups
	BackupsDir string
	// Manifest is ~/.local/share/dothub/repo/manifest.json
	Manifest string
}

// Resolve builds a Paths value rooted at the user's home directory.
// It returns an error when $HOME is unset or empty.
func Resolve() (Paths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, err
	}

	data := filepath.Join(home, ".local", "share", "dothub")
	repo := filepath.Join(data, "repo")

	return Paths{
		DataDir:    data,
		RepoDir:    repo,
		HomeDir:    filepath.Join(repo, "home"),
		BackupsDir: filepath.Join(data, "backups"),
		Manifest:   filepath.Join(repo, "manifest.json"),
	}, nil
}
