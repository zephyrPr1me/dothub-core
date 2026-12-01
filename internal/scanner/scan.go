// Package scanner discovers known dotfiles under the user's home directory.
package scanner

import (
	"fmt"
	"os"
	"path/filepath"
)

// knownFiles lists every config file DotHub tracks, relative to $HOME.
var knownFiles = []string{
	".bashrc",
	".zshrc",
	".gitconfig",
	".config/starship.toml",
	".config/kitty/kitty.conf",
}

// Result describes one known config file and whether it exists on disk.
type Result struct {
	RelPath string // relative to home, e.g. ".config/starship.toml"
	AbsPath string // full resolved path
	Found   bool
}

// Scan checks each known config file under home and returns one Result per
// entry. An error is returned only when the home directory cannot be resolved.
func Scan() ([]Result, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("cannot determine home directory: %w", err)
	}

	results := make([]Result, 0, len(knownFiles))
	for _, rel := range knownFiles {
		abs := filepath.Join(home, rel)
		_, statErr := os.Stat(abs)
		results = append(results, Result{
			RelPath: rel,
			AbsPath: abs,
			Found:   statErr == nil,
		})
	}
	return results, nil
}

// PrintReport writes a human-readable scan summary to stdout.
func PrintReport(results []Result) {
	found, missing := 0, 0
	for _, r := range results {
		if r.Found {
			found++
		} else {
			missing++
		}
	}

	fmt.Println("Config Scan")
	fmt.Println("───────────")
	for _, r := range results {
		if r.Found {
			fmt.Printf("  ✓  %s\n", r.RelPath)
		} else {
			fmt.Printf("  ✗  %s  (not found)\n", r.RelPath)
		}
	}
	fmt.Printf("\n  %d found, %d missing\n", found, missing)
}
