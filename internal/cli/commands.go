// Package cli routes subcommands and owns their top-level error handling.
package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/arthas/dothub/internal/config"
	"github.com/arthas/dothub/internal/environment"
	"github.com/arthas/dothub/internal/git"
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
	case "add":
		return cmdAdd(args[1:])
	case "save":
		return cmdSave(args[1:])
	case "history":
		return cmdHistory()
	case "diff":
		return cmdDiff()
	case "help", "--help", "-h":
		printUsage()
		return nil
	default:
		return fmt.Errorf("unknown command %q — run 'dothub help' for usage", args[0])
	}
}

// ─── init ────────────────────────────────────────────────────────────────────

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

	// Ensure git user config so commits never fail.
	if err := git.EnsureUserConfig(paths.RepoDir); err != nil {
		return err
	}

	// Write manifest.json only when it doesn't already exist.
	if _, statErr := os.Stat(paths.Manifest); os.IsNotExist(statErr) {
		m := config.Manifest{
			Version: "1",
			Files:   make(map[string]config.FileEntry),
		}
		if err := config.Save(paths.Manifest, m); err != nil {
			return err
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

// ─── add ──────────────────────────────────────────────────────────────────────

func cmdAdd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: dothub add <path>  (e.g. .bashrc or ~/.gitconfig)")
	}

	paths, err := config.Resolve()
	if err != nil {
		return err
	}
	requireInit(paths)

	src, err := resolveSrcPath(args[0])
	if err != nil {
		return err
	}

	// Validate: must be a regular file.
	info, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("file not found: %s", src)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", src)
	}

	// Derive the relative path inside repo/home/.
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(home, src)
	if err != nil || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("file must be inside your home directory (%s)", home)
	}

	dst := filepath.Join(paths.HomeDir, rel)

	// Copy the file.
	if err := config.CopyFile(src, dst); err != nil {
		return err
	}

	// Hash the destination (canonical copy).
	hash, err := config.HashFile(dst)
	if err != nil {
		return err
	}

	// Update manifest.
	m, err := config.Load(paths.Manifest)
	if err != nil {
		return err
	}

	action := "Added"
	if _, exists := m.Files[rel]; exists {
		action = "Updated"
	}

	m.Files[rel] = config.FileEntry{
		OriginalPath: src,
		RepoPath:     filepath.Join("home", rel),
		SHA256:       hash,
		UpdatedAt:    config.Now(),
	}

	if err := config.Save(paths.Manifest, m); err != nil {
		return err
	}

	fmt.Printf("%s  %s\n", action, rel)
	fmt.Printf("  source : %s\n", src)
	fmt.Printf("  stored : %s\n", dst)
	fmt.Printf("  sha256 : %s\n", hash[:16]+"…")
	return nil
}

// ─── save ─────────────────────────────────────────────────────────────────────

func cmdSave(args []string) error {
	message, err := parseSaveArgs(args)
	if err != nil {
		return err
	}

	paths, err := config.Resolve()
	if err != nil {
		return err
	}
	requireInit(paths)

	m, err := config.Load(paths.Manifest)
	if err != nil {
		return err
	}

	if len(m.Files) == 0 {
		return fmt.Errorf("no files tracked yet — run 'dothub add <path>' first")
	}

	// Sync every tracked file from its live location into the repo.
	synced := 0
	for rel, entry := range m.Files {
		live := entry.OriginalPath
		dst := filepath.Join(paths.HomeDir, rel)

		if _, statErr := os.Stat(live); statErr != nil {
			fmt.Fprintf(os.Stderr, "  warning: live file missing, skipping: %s\n", live)
			continue
		}

		liveHash, err := config.HashFile(live)
		if err != nil {
			return err
		}

		// Only copy when the live file differs from what is stored.
		if liveHash != entry.SHA256 {
			if err := config.CopyFile(live, dst); err != nil {
				return err
			}
			entry.SHA256 = liveHash
			entry.UpdatedAt = config.Now()
			m.Files[rel] = entry
			synced++
			fmt.Printf("  synced  %s\n", rel)
		}
	}

	if synced > 0 {
		if err := config.Save(paths.Manifest, m); err != nil {
			return err
		}
	}

	// Stage everything and commit.
	if err := git.EnsureUserConfig(paths.RepoDir); err != nil {
		return err
	}
	if err := git.Add(paths.RepoDir, "."); err != nil {
		return err
	}
	if err := git.Commit(paths.RepoDir, message); err != nil {
		if errors.Is(err, git.ErrNothingToCommit) {
			fmt.Println("Nothing to commit — dotfiles are already up to date.")
			return nil
		}
		return err
	}

	fmt.Printf("\nSaved: %q\n", message)
	return nil
}

// parseSaveArgs accepts: save -m "msg" or save "msg".
func parseSaveArgs(args []string) (string, error) {
	switch {
	case len(args) >= 2 && args[0] == "-m":
		return strings.Join(args[1:], " "), nil
	case len(args) == 1 && args[0] != "-m":
		return args[0], nil
	default:
		return "", fmt.Errorf("usage: dothub save -m \"<message>\"")
	}
}

// ─── history ──────────────────────────────────────────────────────────────────

func cmdHistory() error {
	paths, err := config.Resolve()
	if err != nil {
		return err
	}
	requireInit(paths)

	entries, err := git.Log(paths.RepoDir)
	if err != nil {
		return err
	}

	fmt.Println("History")
	fmt.Println("───────")
	if len(entries) == 0 {
		fmt.Println("  no commits yet — run 'dothub save -m \"message\"' first")
		return nil
	}
	for _, e := range entries {
		fmt.Printf("  %s  %s  %s\n", git.ShortHash(e.Hash), e.Date, e.Message)
	}
	return nil
}

// ─── diff ─────────────────────────────────────────────────────────────────────

func cmdDiff() error {
	paths, err := config.Resolve()
	if err != nil {
		return err
	}
	requireInit(paths)

	m, err := config.Load(paths.Manifest)
	if err != nil {
		return err
	}

	if len(m.Files) == 0 {
		fmt.Println("No files tracked yet.")
		return nil
	}

	// Sync live files into the repo so git diff sees current content,
	// but do NOT update manifest.json — this is a read-only preview.
	anyChanged := false
	fmt.Println("Diff (live dotfiles vs last save)")
	fmt.Println("──────────────────────────────────")

	for rel, entry := range m.Files {
		live := entry.OriginalPath

		if _, statErr := os.Stat(live); statErr != nil {
			fmt.Printf("  missing  %s  (live file not found)\n", rel)
			anyChanged = true
			continue
		}

		liveHash, err := config.HashFile(live)
		if err != nil {
			return err
		}

		if liveHash != entry.SHA256 {
			anyChanged = true
			// Copy live → repo so git diff has current content to compare.
			dst := filepath.Join(paths.HomeDir, rel)
			if err := config.CopyFile(live, dst); err != nil {
				return err
			}
		}
	}

	if !anyChanged {
		fmt.Println("  no changes — dotfiles match the last save")
		return nil
	}

	// Ask git for the actual diff output.
	diff, err := git.Diff(paths.RepoDir)
	if err != nil {
		return err
	}

	if diff == "" {
		fmt.Println("  no changes — dotfiles match the last save")
	} else {
		fmt.Println(diff)
	}

	// Restore the repo copies to what was last saved so we don't dirty the
	// working tree permanently — the user asked to view, not to stage.
	for rel, entry := range m.Files {
		if _, statErr := os.Stat(entry.OriginalPath); statErr != nil {
			continue
		}
		repoFile := filepath.Join(paths.HomeDir, rel)
		repoHash, _ := config.HashFile(repoFile)
		if repoHash != entry.SHA256 {
			// Re-copy the last-saved version back from git.
			// We use 'git checkout -- <file>' to restore the committed version.
			relInRepo := filepath.Join("home", rel)
			gitBin, lookErr := findGit()
			if lookErr != nil {
				continue
			}
			restore := exec.Command(gitBin, "checkout", "--", relInRepo)
			restore.Dir = paths.RepoDir
			_ = restore.Run()
		}
	}

	return nil
}

// ─── helpers ──────────────────────────────────────────────────────────────────

// resolveSrcPath turns the user-supplied path into an absolute path.
// It understands short names like ".bashrc" (resolved from $HOME), "~/" prefixes,
// and already-absolute paths.
func resolveSrcPath(raw string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	switch {
	case strings.HasPrefix(raw, "~/"):
		return filepath.Join(home, raw[2:]), nil
	case filepath.IsAbs(raw):
		return raw, nil
	default:
		// Treat bare names like ".bashrc" as relative to home.
		candidate := filepath.Join(home, raw)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		// Also try the current working directory.
		abs, err := filepath.Abs(raw)
		if err != nil {
			return "", fmt.Errorf("cannot resolve path %q", raw)
		}
		return abs, nil
	}
}

// requireInit prints a hint when the DotHub store does not appear initialised,
// but does not abort — the subsequent operations will produce their own errors.
func requireInit(paths config.Paths) {
	if _, err := os.Stat(paths.Manifest); os.IsNotExist(err) {
		fmt.Fprintln(os.Stderr, "hint: DotHub not initialised — run 'dothub init' first")
	}
}

func findGit() (string, error) {
	p, err := exec.LookPath("git")
	if err != nil {
		return "", fmt.Errorf("git not found in PATH")
	}
	return p, nil
}

// ─── help ─────────────────────────────────────────────────────────────────────

func printUsage() {
	fmt.Print(`dothub — manage your Linux dotfiles with git

Usage:
  dothub <command> [arguments]

Commands:
  init               Create DotHub storage and initialize the git repository
  detect             Show environment info (distro, shell, home, git)
  scan               List known config files and whether they exist
  add <path>         Track a config file (.bashrc, ~/.zshrc, or full path)
  save -m "<msg>"    Sync tracked files and create a git commit
  history            Show commit history
  diff               Show what changed in live dotfiles since the last save
  help               Show this message

`)
}
