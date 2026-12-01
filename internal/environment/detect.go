// Package environment inspects the host system: distro, shell, home, and git.
package environment

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Info holds everything detect gathers about the host environment.
type Info struct {
	Distro  string // e.g. "Ubuntu 24.04 LTS"
	Shell   string // value of $SHELL, e.g. "/bin/zsh"
	Home    string // value of $HOME / os.UserHomeDir()
	GitPath string // absolute path to git binary, empty when not found
}

// Detect reads /etc/os-release, $SHELL, $HOME, and PATH, returning an Info.
// It never mutates the system; failures on individual fields are soft: the
// field is left empty and an aggregated diagnostic is returned separately via
// the Warnings slice on the caller's side (see PrintReport).
func Detect() (Info, error) {
	info := Info{}

	// --- home directory ---
	home, err := os.UserHomeDir()
	if err != nil {
		return Info{}, fmt.Errorf("cannot determine home directory: %w", err)
	}
	info.Home = home

	// --- shell ---
	info.Shell = os.Getenv("SHELL")

	// --- linux distro from /etc/os-release ---
	info.Distro = parseOSRelease()

	// --- git availability ---
	gitPath, err := exec.LookPath("git")
	if err == nil {
		info.GitPath = gitPath
	}
	// git absence is not a fatal error here; callers decide whether to abort.

	return info, nil
}

// parseOSRelease reads /etc/os-release and returns a human-readable string
// such as "Ubuntu 24.04 LTS". Returns "unknown" on any read/parse failure.
func parseOSRelease() string {
	f, err := os.Open("/etc/os-release")
	if err != nil {
		return "unknown"
	}
	defer f.Close()

	fields := make(map[string]string)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		// Strip surrounding quotes (" or ').
		value = strings.Trim(value, `"'`)
		fields[strings.TrimSpace(key)] = value
	}

	name := fields["NAME"]
	version := fields["VERSION"]

	switch {
	case name != "" && version != "":
		return name + " " + version
	case name != "":
		return name
	default:
		return "unknown"
	}
}

// PrintReport writes a human-readable environment summary to stdout.
func PrintReport(info Info) {
	fmt.Println("Environment")
	fmt.Println("───────────")
	fmt.Printf("  Distro       : %s\n", orUnknown(info.Distro))
	// $SHELL is the user's default login shell, not necessarily the shell
	// running the current process.
	fmt.Printf("  Default shell: %s\n", orUnknown(info.Shell))
	fmt.Printf("  Home         : %s\n", orUnknown(info.Home))

	if info.GitPath != "" {
		fmt.Printf("  Git          : %s ✓\n", info.GitPath)
	} else {
		fmt.Println("  Git          : not found in PATH ✗")
	}
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}
