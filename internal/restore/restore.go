// Package restore writes saved dotfile content back to its live location.
// It always creates a timestamped backup snapshot before overwriting and
// verifies the restored file's sha256 against the blob retrieved from git.
package restore

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/zephyrPr1me/dothub-core/internal/backup"
	"github.com/zephyrPr1me/dothub-core/internal/config"
	"github.com/zephyrPr1me/dothub-core/internal/git"
)

// Options controls the behaviour of a restore operation.
type Options struct {
	// Target is the user-supplied identifier: ".bashrc", "~/.zshrc",
	// ".config/starship.toml", or an absolute path.
	Target string
	// Commit is an optional git revision (hash, HEAD, HEAD~1, etc.).
	// When empty, HEAD is used.
	Commit string
	// Yes skips the interactive confirmation prompt.
	Yes bool
	// Stdin and Stdout allow callers (and tests) to inject I/O.
	Stdin  *os.File
	Stdout *os.File
}

// Result summarises what happened after a successful restore.
type Result struct {
	RelPath    string // e.g. ".bashrc"
	BackupPath string // timestamped .bak file
	CommitHash string // full resolved commit hash
	SHA256     string // hex sha256 of the written file
}

// Run executes the restore workflow described in the spec:
//  1. Resolve the target to a manifest entry.
//  2. Resolve the requested commit (default HEAD).
//  3. Retrieve the blob via `git show <rev>:home/<rel>`.
//  4. Display a summary and prompt for confirmation (unless --yes).
//  5. Snapshot the live file into backups/.
//  6. Write the restored content, preserving original file permissions.
//  7. Verify sha256 of the written file against the retrieved blob.
func Run(paths config.Paths, m config.Manifest, opts Options) (Result, error) {
	out := opts.Stdout
	if out == nil {
		out = os.Stdout
	}
	in := opts.Stdin
	if in == nil {
		in = os.Stdin
	}

	// ── 1. Resolve target → manifest entry ───────────────────────────────
	rel, entry, err := resolveTarget(opts.Target, m)
	if err != nil {
		return Result{}, err
	}

	// ── 2. Resolve commit ─────────────────────────────────────────────────
	rev := opts.Commit
	if rev == "" {
		rev = "HEAD"
	}
	fullHash, err := git.ResolveRev(paths.RepoDir, rev)
	if err != nil {
		if errors.Is(err, git.ErrRevNotFound) {
			return Result{}, fmt.Errorf("commit not found: %q — run 'dothub history' to list commits", rev)
		}
		return Result{}, err
	}

	// ── 3. Retrieve blob from git ─────────────────────────────────────────
	blobPath := filepath.ToSlash(filepath.Join("home", rel))
	blob, err := git.Show(paths.RepoDir, rev, blobPath)
	if err != nil {
		if errors.Is(err, git.ErrRevNotFound) {
			return Result{}, fmt.Errorf(
				"file %q not found at commit %s\n  (it may not have been tracked at that revision)",
				rel, git.ShortHash(fullHash),
			)
		}
		return Result{}, fmt.Errorf("cannot retrieve file from repository: %w", err)
	}

	// Pre-compute the expected hash from the blob.
	h := sha256.New()
	h.Write(blob)
	expectedHash := hex.EncodeToString(h.Sum(nil))

	// ── 4. Confirm ────────────────────────────────────────────────────────
	dst := entry.OriginalPath
	backupHint := filepath.Join(paths.BackupsDir, filepath.Base(dst)+".YYYYMMDD-HHMMSS.bak")

	if !opts.Yes {
		fmt.Fprintf(out, "Restore plan\n")
		fmt.Fprintf(out, "────────────\n")
		fmt.Fprintf(out, "  target  : %s\n", dst)
		fmt.Fprintf(out, "  commit  : %s  (%s)\n", git.ShortHash(fullHash), fullHash)
		fmt.Fprintf(out, "  backup  : %s\n", backupHint)
		fmt.Fprintf(out, "  sha256  : %s\n\n", expectedHash)
		fmt.Fprintf(out, "Overwrite %s? [y/N] ", dst)

		var answer string
		fmt.Fscanln(in, &answer)
		if !isYes(answer) {
			return Result{}, fmt.Errorf("restore cancelled")
		}
	}

	// ── 5. Backup live file (if it exists) ───────────────────────────────
	var bakPath string
	if _, statErr := os.Stat(dst); statErr == nil {
		bakPath, err = backup.Snapshot(dst, paths.BackupsDir)
		if err != nil {
			return Result{}, fmt.Errorf("backup failed — restore aborted: %w", err)
		}
		fmt.Fprintf(out, "  backed up → %s\n", bakPath)
	} else {
		fmt.Fprintf(out, "  no existing file to back up at %s\n", dst)
	}

	// ── 6. Write restored content ─────────────────────────────────────────
	// Preserve original permissions when possible; fall back to 0644.
	mode := os.FileMode(0o644)
	if srcInfo, statErr := os.Stat(dst); statErr == nil {
		mode = srcInfo.Mode()
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return Result{}, fmt.Errorf("cannot create parent directory for restore: %w", err)
	}
	tmp := dst + ".restore.tmp"
	if err := os.WriteFile(tmp, blob, mode); err != nil {
		return Result{}, fmt.Errorf("cannot write restored content: %w", err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return Result{}, fmt.Errorf("cannot move restored file into place: %w", err)
	}

	// ── 7. Verify ─────────────────────────────────────────────────────────
	writtenHash, err := config.HashFile(dst)
	if err != nil {
		return Result{}, fmt.Errorf("cannot verify restored file: %w", err)
	}
	if writtenHash != expectedHash {
		return Result{}, fmt.Errorf(
			"restore integrity check failed\n  expected sha256=%s\n  got      sha256=%s",
			expectedHash, writtenHash,
		)
	}

	return Result{
		RelPath:    rel,
		BackupPath: bakPath,
		CommitHash: fullHash,
		SHA256:     writtenHash,
	}, nil
}

// resolveTarget turns a user-supplied target string into the manifest key
// (relative path like ".bashrc" or ".config/starship.toml") and its entry.
func resolveTarget(raw string, m config.Manifest) (string, config.FileEntry, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", config.FileEntry{}, err
	}

	// Normalise to relative path.
	var rel string
	switch {
	case strings.HasPrefix(raw, "~/"):
		rel = raw[2:]
	case filepath.IsAbs(raw):
		r, err := filepath.Rel(home, raw)
		if err != nil || strings.HasPrefix(r, "..") {
			return "", config.FileEntry{}, fmt.Errorf("path %q is not inside home directory", raw)
		}
		rel = r
	default:
		rel = raw
	}
	rel = filepath.Clean(rel)

	entry, ok := m.Files[rel]
	if !ok {
		// Give the user a helpful list of what is tracked.
		tracked := make([]string, 0, len(m.Files))
		for k := range m.Files {
			tracked = append(tracked, "  • "+k)
		}
		if len(tracked) == 0 {
			return "", config.FileEntry{}, fmt.Errorf(
				"%q is not tracked — no files have been added yet\n  Run 'dothub add <path>' first", rel,
			)
		}
		return "", config.FileEntry{}, fmt.Errorf(
			"%q is not tracked in manifest.json\n\nTracked files:\n%s",
			rel, strings.Join(tracked, "\n"),
		)
	}

	return rel, entry, nil
}

func isYes(s string) bool {
	s = strings.TrimSpace(strings.ToLower(s))
	return s == "y" || s == "yes"
}
