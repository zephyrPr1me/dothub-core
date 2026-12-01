// Package git is a thin wrapper around the external git binary.
// All commands run with the working directory set to the DotHub repo.
// No git internals are reimplemented; this package only shells out via
// os/exec following the steering rule that treats git as an external tool.
package git

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ErrNothingToCommit is returned by Commit when git reports nothing to commit.
var ErrNothingToCommit = errors.New("nothing to commit")

// run executes a git subcommand inside repoDir and returns the combined
// stdout/stderr output.  stderr is kept separate so callers can surface it
// clearly when the command fails.
func run(repoDir string, args ...string) (stdout string, stderr string, err error) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return "", "", fmt.Errorf("git not found in PATH — please install git first")
	}

	var outBuf, errBuf bytes.Buffer
	cmd := exec.Command(gitBin, args...)
	cmd.Dir = repoDir
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	runErr := cmd.Run()
	return outBuf.String(), errBuf.String(), runErr
}

// EnsureUserConfig sets a local user.name and user.email inside repoDir when
// the values are not already configured (local or global).  Both fields are
// checked independently because some systems have one but not the other.
func EnsureUserConfig(repoDir string) error {
	// Derive fallbacks from the OS environment.
	name := os.Getenv("USER")
	if name == "" {
		name = "dothub"
	}
	host, _ := os.Hostname()
	if host == "" {
		host = "localhost"
	}
	email := name + "@" + host

	// Check and set user.name if missing.
	nameOut, _, nameErr := run(repoDir, "config", "user.name")
	if nameErr != nil || strings.TrimSpace(nameOut) == "" {
		if _, _, err := run(repoDir, "config", "user.name", name); err != nil {
			return fmt.Errorf("cannot set git user.name: %w", err)
		}
	}

	// Check and set user.email independently — a system can have one but not
	// the other, which still causes commits to fail.
	emailOut, _, emailErr := run(repoDir, "config", "user.email")
	if emailErr != nil || strings.TrimSpace(emailOut) == "" {
		if _, _, err := run(repoDir, "config", "user.email", email); err != nil {
			return fmt.Errorf("cannot set git user.email: %w", err)
		}
	}

	return nil
}

// Add stages paths (or "." for everything) inside repoDir.
func Add(repoDir string, paths ...string) error {
	args := append([]string{"add"}, paths...)
	_, errOut, err := run(repoDir, args...)
	if err != nil {
		return fmt.Errorf("git add failed: %s", strings.TrimSpace(errOut))
	}
	return nil
}

// Commit creates a commit with the given message.
// Returns ErrNothingToCommit when the index is clean.
func Commit(repoDir, message string) error {
	stdout, errOut, err := run(repoDir, "commit", "-m", message)
	if err != nil {
		combined := strings.ToLower(stdout + errOut)
		if strings.Contains(combined, "nothing to commit") ||
			strings.Contains(combined, "nothing added to commit") {
			return ErrNothingToCommit
		}
		return fmt.Errorf("git commit failed: %s", strings.TrimSpace(errOut))
	}
	return nil
}

// LogEntry holds the parsed fields of a single commit.
type LogEntry struct {
	Hash    string
	Date    string
	Message string
}

// Log returns the commit history of repoDir in chronological-descending order.
// Returns an empty slice (no error) only when the repository has no commits yet.
// All other git failures are returned as errors.
func Log(repoDir string) ([]LogEntry, error) {
	// Format: hash<US>date<US>subject<RS>  (US=\x1f, RS=\x1e as safe delimiters)
	stdout, errOut, err := run(repoDir, "log",
		"--format=%H\x1f%ad\x1f%s\x1e",
		"--date=format:%Y-%m-%d %H:%M",
	)
	if err != nil {
		combined := strings.ToLower(stdout + errOut)
		// "does not have any commits" is the only expected empty-repo message.
		if strings.Contains(combined, "does not have any commits") ||
			strings.Contains(combined, "bad default revision") {
			return nil, nil
		}
		return nil, fmt.Errorf("git log failed: %s", strings.TrimSpace(errOut))
	}

	var entries []LogEntry
	for _, block := range strings.Split(stdout, "\x1e") {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		parts := strings.SplitN(block, "\x1f", 3)
		if len(parts) != 3 {
			continue
		}
		entries = append(entries, LogEntry{
			Hash:    parts[0],
			Date:    parts[1],
			Message: parts[2],
		})
	}
	return entries, nil
}

// Diff returns the unified diff between the working tree and the last commit
// for all tracked files in repoDir.  When there is no diff, an empty string is
// returned.  Errors from git are propagated to the caller.
func Diff(repoDir string) (string, error) {
	// Staged changes (index vs HEAD).
	stagedOut, stagedErr, err := run(repoDir, "diff", "--cached")
	if err != nil {
		return "", fmt.Errorf("git diff --cached failed: %s", strings.TrimSpace(stagedErr))
	}
	// Unstaged changes (working tree vs index).
	unstagedOut, unstagedErr, err := run(repoDir, "diff")
	if err != nil {
		return "", fmt.Errorf("git diff failed: %s", strings.TrimSpace(unstagedErr))
	}

	combined := strings.TrimSpace(stagedOut) + strings.TrimSpace(unstagedOut)
	return strings.TrimSpace(combined), nil
}

// Show retrieves the raw byte content of a file at a given revision.
// rev is any git revision expression (commit hash, HEAD, HEAD~1, etc.).
// path is the path relative to the repository root (e.g. "home/.bashrc").
// Returns ErrRevNotFound when the revision or path does not exist.
func Show(repoDir, rev, path string) ([]byte, error) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("git not found in PATH — please install git first")
	}

	var outBuf, errBuf bytes.Buffer
	cmd := exec.Command(gitBin, "show", rev+":"+path)
	cmd.Dir = repoDir
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	if err := cmd.Run(); err != nil {
		msg := strings.ToLower(errBuf.String())
		if strings.Contains(msg, "does not exist") ||
			strings.Contains(msg, "unknown revision") ||
			strings.Contains(msg, "bad revision") ||
			strings.Contains(msg, "invalid object") ||
			strings.Contains(msg, "not a valid object") {
			return nil, ErrRevNotFound
		}
		return nil, fmt.Errorf("git show failed: %s", strings.TrimSpace(errBuf.String()))
	}
	return outBuf.Bytes(), nil
}

// ErrRevNotFound is returned by Show when the requested revision or path
// does not exist in the repository.
var ErrRevNotFound = fmt.Errorf("revision or path not found in repository")

// ResolveRev resolves a revision expression to its full commit hash.
// Returns ErrRevNotFound when the revision is invalid.
func ResolveRev(repoDir, rev string) (string, error) {
	stdout, errOut, err := run(repoDir, "rev-parse", "--verify", rev)
	if err != nil {
		msg := strings.ToLower(errOut)
		if strings.Contains(msg, "unknown revision") ||
			strings.Contains(msg, "not a valid object") ||
			strings.Contains(msg, "needed a single revision") {
			return "", ErrRevNotFound
		}
		return "", fmt.Errorf("git rev-parse failed: %s", strings.TrimSpace(errOut))
	}
	return strings.TrimSpace(stdout), nil
}

// ShortHash truncates a commit hash to 7 characters for display purposes.
func ShortHash(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}
	return hash
}
