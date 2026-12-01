// Package cli routes subcommands and owns their top-level error handling.
package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/zephyrPr1me/dothub-core/internal/config"
	"github.com/zephyrPr1me/dothub-core/internal/environment"
	"github.com/zephyrPr1me/dothub-core/internal/git"
	"github.com/zephyrPr1me/dothub-core/internal/restore"
	"github.com/zephyrPr1me/dothub-core/internal/scanner"
	"github.com/zephyrPr1me/dothub-core/internal/tui"
)

// Version is set by main so the tui command can display it.
var Version = "dev"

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
	case "restore":
		return cmdRestore(args[1:])
	case "tui":
		return cmdTUI()
	case "help", "--help", "-h":
		printUsage()
		return nil
	default:
		return fmt.Errorf("unknown command %q — run 'dothub help' for usage", args[0])
	}
}

// ─── tui ─────────────────────────────────────────────────────────────────────

func cmdTUI() error {
	m := tui.New(Version)
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

// ─── init ────────────────────────────────────────────────────────────────────

func cmdInit() error {
	paths, err := config.Resolve()
	if err != nil {
		return err
	}

	// Create required directories with restrictive permissions.
	// MkdirAll does not change permissions on already-existing directories,
	// so we Chmod each one explicitly afterwards.
	for _, dir := range []string{paths.HomeDir, paths.BackupsDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("cannot create directory %s: %w", dir, err)
		}
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("cannot set permissions on %s: %w", dir, err)
		}
	}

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

	if err := git.EnsureUserConfig(paths.RepoDir); err != nil {
		return err
	}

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
		fmt.Fprintln(os.Stderr, "\nWarning: git is not available.")
		fmt.Fprintln(os.Stderr, "  The 'init', 'add', 'save', and 'restore' commands require git.")
		fmt.Fprintln(os.Stderr, "  Install git and re-run 'dothub init'.")
	}
	return nil
}

// ─── scan ────────────────────────────────────────────────────────────────────

func cmdScan() error {
	results, err := scanner.Scan()
	if err != nil {
		return err
	}
	scanner.PrintReport(results)
	return nil
}

// ─── add ─────────────────────────────────────────────────────────────────────

func cmdAdd(args []string) error {
	if len(args) == 0 {
		return usageError("add", "dothub add <path>\n\n  <path>  .bashrc | ~/.zshrc | /home/user/.gitconfig")
	}

	paths, err := config.Resolve()
	if err != nil {
		return err
	}
	if err := checkInit(paths); err != nil {
		return err
	}

	src, err := resolveSrcPath(args[0])
	if err != nil {
		return err
	}

	// Use Lstat (not Stat) so we see the symlink itself, not its target.
	linfo, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("file not found: %s", src)
	}
	if linfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s is a symbolic link — DotHub tracks regular files only\n"+
			"  Resolve the real path and add that directly", src)
	}
	if !linfo.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", src)
	}

	// Resolve any symlinks in the path components (directory traversal safety).
	realSrc, err := filepath.EvalSymlinks(src)
	if err != nil {
		return fmt.Errorf("cannot resolve real path of %s: %w", src, err)
	}
	src = realSrc

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	// Re-verify after symlink resolution that we are still inside $HOME.
	realHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		realHome = home
	}
	rel, err := filepath.Rel(realHome, src)
	if err != nil || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("file must be inside your home directory (%s)", home)
	}

	dst := filepath.Join(paths.HomeDir, rel)
	if err := config.CopyFile(src, dst); err != nil {
		return err
	}

	hash, err := config.HashFile(dst)
	if err != nil {
		return err
	}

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

// ─── save ────────────────────────────────────────────────────────────────────

func cmdSave(args []string) error {
	message, err := parseSaveArgs(args)
	if err != nil {
		return err
	}

	paths, err := config.Resolve()
	if err != nil {
		return err
	}
	if err := checkInit(paths); err != nil {
		return err
	}

	m, err := config.Load(paths.Manifest)
	if err != nil {
		return err
	}

	if len(m.Files) == 0 {
		return fmt.Errorf("no files tracked yet — run 'dothub add <path>' first")
	}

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

func parseSaveArgs(args []string) (string, error) {
	switch {
	case len(args) >= 2 && args[0] == "-m":
		return strings.Join(args[1:], " "), nil
	case len(args) == 1 && args[0] != "-m":
		return args[0], nil
	default:
		return "", usageError("save", "dothub save -m \"<message>\"")
	}
}

// ─── history ─────────────────────────────────────────────────────────────────

func cmdHistory() error {
	paths, err := config.Resolve()
	if err != nil {
		return err
	}
	if err := checkInit(paths); err != nil {
		return err
	}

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

// ─── diff ────────────────────────────────────────────────────────────────────

func cmdDiff() error {
	paths, err := config.Resolve()
	if err != nil {
		return err
	}
	if err := checkInit(paths); err != nil {
		return err
	}

	m, err := config.Load(paths.Manifest)
	if err != nil {
		return err
	}

	if len(m.Files) == 0 {
		fmt.Println("No files tracked yet — run 'dothub add <path>' first.")
		return nil
	}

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

	diff, err := git.Diff(paths.RepoDir)
	if err != nil {
		return err
	}

	if diff == "" {
		fmt.Println("  no changes — dotfiles match the last save")
	} else {
		fmt.Println(diff)
	}

	// Restore repo copies to last-committed state so we don't dirty the tree.
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return nil // best-effort: if git is gone now, nothing to clean up
	}
	for rel, entry := range m.Files {
		if _, statErr := os.Stat(entry.OriginalPath); statErr != nil {
			continue
		}
		repoFile := filepath.Join(paths.HomeDir, rel)
		repoHash, _ := config.HashFile(repoFile)
		if repoHash != entry.SHA256 {
			relInRepo := filepath.Join("home", rel)
			cmd := exec.Command(gitBin, "checkout", "--", relInRepo)
			cmd.Dir = paths.RepoDir
			_ = cmd.Run()
		}
	}

	return nil
}

// ─── restore ─────────────────────────────────────────────────────────────────

func cmdRestore(args []string) error {
	if len(args) == 0 {
		return usageError("restore",
			"dothub restore <target> [--commit <hash>] [--yes|-y]\n\n"+
				"  <target>          .bashrc | ~/.zshrc | .config/starship.toml\n"+
				"  --commit <hash>   restore from a specific commit (default: HEAD)\n"+
				"  --yes | -y        skip confirmation prompt")
	}

	opts := restore.Options{}
	remaining := args

	// Parse flags.
	for i := 0; i < len(remaining); i++ {
		switch remaining[i] {
		case "--commit", "-c":
			if i+1 >= len(remaining) {
				return fmt.Errorf("--commit requires a value — run 'dothub history' to list commits")
			}
			opts.Commit = remaining[i+1]
			i++
		case "--yes", "-y":
			opts.Yes = true
		default:
			if opts.Target != "" {
				return fmt.Errorf("unexpected argument %q", remaining[i])
			}
			opts.Target = remaining[i]
		}
	}

	if opts.Target == "" {
		return usageError("restore",
			"dothub restore <target> [--commit <hash>] [--yes|-y]")
	}

	paths, err := config.Resolve()
	if err != nil {
		return err
	}
	if err := checkInit(paths); err != nil {
		return err
	}

	m, err := config.Load(paths.Manifest)
	if err != nil {
		return err
	}

	result, err := restore.Run(paths, m, opts)
	if err != nil {
		return err
	}

	fmt.Printf("\nRestore complete\n")
	fmt.Printf("────────────────\n")
	fmt.Printf("  file    : %s\n", result.RelPath)
	fmt.Printf("  commit  : %s\n", git.ShortHash(result.CommitHash))
	if result.BackupPath != "" {
		fmt.Printf("  backup  : %s\n", result.BackupPath)
	}
	fmt.Printf("  sha256  : %s\n", result.SHA256[:16]+"…")
	fmt.Println("  ✓ integrity verified")
	return nil
}

// ─── helpers ─────────────────────────────────────────────────────────────────

// resolveSrcPath turns user-supplied path into an absolute path.
// Accepts: .bashrc (relative to $HOME), ~/foo, or /absolute/path.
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
		candidate := filepath.Join(home, raw)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		abs, err := filepath.Abs(raw)
		if err != nil {
			return "", fmt.Errorf("cannot resolve path %q", raw)
		}
		return abs, nil
	}
}

// checkInit returns a clear error when DotHub has not been initialised.
func checkInit(paths config.Paths) error {
	if _, err := os.Stat(paths.Manifest); os.IsNotExist(err) {
		return fmt.Errorf(
			"DotHub not initialised\n\n"+
				"  Run 'dothub init' to create the storage directory and git repository at:\n"+
				"  %s",
			paths.DataDir,
		)
	}
	return nil
}

// usageError returns a formatted error that includes the command's usage text.
func usageError(cmd, usage string) error {
	return fmt.Errorf("usage: %s", usage)
}

// ─── help ────────────────────────────────────────────────────────────────────

func printUsage() {
	fmt.Print(`dothub — manage your Linux dotfiles with git

Usage:
  dothub <command> [arguments]

Commands:
  init                          Create DotHub storage and initialize git
  detect                        Show environment info (distro, shell, home, git)
  scan                          List known config files and whether they exist
  add <path>                    Track a config file (.bashrc, ~/.zshrc, full path)
  save -m "<message>"           Sync tracked files and create a git commit
  history                       Show commit history
  diff                          Show live dotfiles vs last save
  restore <target> [--commit]   Restore a dotfile from a saved commit
  tui                           Launch the interactive terminal dashboard
  help                          Show this message

Restore flags:
  --commit <hash>   Restore from a specific commit (default: HEAD)
  --yes | -y        Skip the confirmation prompt

Storage:  ~/.local/share/dothub/
  repo/             Git repository with tracked dotfiles
  backups/          Timestamped snapshots created before every restore

`)
}
