// Package cli routes subcommands and owns their top-level error handling.
package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"

	"github.com/arthas/dothub/internal/config"
	"github.com/arthas/dothub/internal/environment"
	"github.com/arthas/dothub/internal/scanner"
)

// Run dispatches args[0] to the matching subcommand.
// It is called from main with os.Args[1:].
func Run(args []string) error {
	if len(args) == 0 {
		printUsage()
		return nil
	}

	switch args[0] {
	case "init":
		return cmdInit()
	case "detect":
		return cmdDetect()
	case "scan":
		return cmdScan()
	case "help", "--help", "-h":
		printUsage()
		return nil
	default:
		return fmt.Errorf("unknown command %q — run 'dothub help' for usage", args[0])
	}
}

// ─── init ────────────────────────────────────────────────────────────────────

// manifest is the structure written to manifest.json on init.
// Day 2 will add tracked file entries; for now we record format version only.
type manifest struct {
	Version string                 `json:"version"`
	Files   map[string]interface{} `json:"files"`
}

func cmdInit() error {
	paths, err := config.Resolve()
	if err != nil {
		return err
	}

	// Create required directories.
	for _, dir := range []string{paths.HomeDir, paths.BackupsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("cannot create directory %s: %w", dir, err)
		}
	}

	// Initialize git repo (idempotent: 'git init' is safe to re-run).
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return fmt.Errorf("git not found in PATH — please install git first")
	}

	cmd := exec.Command(gitBin, "init", paths.RepoDir)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git init failed: %w", err)
	}

	// Write manifest.json only when it doesn't already exist.
	if _, statErr := os.Stat(paths.Manifest); os.IsNotExist(statErr) {
		m := manifest{
			Version: "1",
			Files:   make(map[string]interface{}),
		}
		data, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			return fmt.Errorf("cannot encode manifest: %w", err)
		}
		if err := os.WriteFile(paths.Manifest, data, 0o644); err != nil {
			return fmt.Errorf("cannot write manifest.json: %w", err)
		}
		fmt.Println("Created manifest.json")
	} else {
		fmt.Println("manifest.json already exists, skipping")
	}

	fmt.Printf("\nDotHub initialised at %s\n", paths.DataDir)
	return nil
}

// ─── detect ──────────────────────────────────────────────────────────────────

func cmdDetect() error {
	info, err := environment.Detect()
	if err != nil {
		return err
	}
	environment.PrintReport(info)

	if info.GitPath == "" {
		fmt.Fprintln(os.Stderr, "\nWarning: git is not available. 'dothub init', 'add', 'save', and 'restore' require git.")
	}
	return nil
}

// ─── scan ─────────────────────────────────────────────────────────────────────

func cmdScan() error {
	results, err := scanner.Scan()
	if err != nil {
		return err
	}
	scanner.PrintReport(results)
	return nil
}

// ─── help ─────────────────────────────────────────────────────────────────────

func printUsage() {
	fmt.Print(`dothub — manage your Linux dotfiles with git

Usage:
  dothub <command> [arguments]

Commands:
  init      Create DotHub storage and initialize the git repository
  detect    Show environment info (distro, shell, home, git)
  scan      List known config files and whether they exist
  help      Show this message

`)
}
