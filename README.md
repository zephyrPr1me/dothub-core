# DotHub Core

> One tool to manage your Linux configurations.

DotHub Core is a lightweight Linux dotfile manager written in Go with no external dependencies. It detects your environment, discovers configuration files, tracks them in a local git repository, and restores them safely — with a verified, sha256-checked backup snapshot before every overwrite.

**Category:** Frankenstein — Kiroween 2026  
**Language:** Go 1.26+ · Bubble Tea v1 · Lip Gloss v2 · external `git` via `os/exec`  
**Version:** v0.1.0

---

## The Problem

Reinstalling Linux or accidentally breaking `.bashrc`, `.zshrc`, `.gitconfig`, or terminal configs (Starship, Kitty) means hours of manual recovery. Settings are scattered across the home directory with no version history and no safe rollback.

## The Frankenstein Approach

DotHub stitches proven, existing building blocks into one cohesive tool:

| Building block | Role |
|---|---|
| Linux `/etc/os-release` | Distro detection |
| `$SHELL` / `os.UserHomeDir()` | User context |
| External `git` via `os/exec` | Version history, diffs, commits |
| `crypto/sha256` | Integrity verification at every step |
| `encoding/json` manifest | Explicit path mapping between live files and repo copies |
| Timestamped backup snapshots | Non-destructive restore safety net |

No reinventing git internals. No external Go modules. Just the right pieces assembled correctly.

---

## Requirements

- Go 1.26 or later
- `git` on `$PATH`
- Linux (reads `/etc/os-release`; storage under `~/.local/share/dothub/`)

---

## Installation

```bash
# Install directly with go install
go install github.com/zephyrPr1me/dothub-core/cmd/dothub@latest

# Or clone and build locally
git clone https://github.com/zephyrPr1me/dothub-core
cd dothub-core
make build          # → ./bin/dothub
./bin/dothub help
```

Check the installed version:

```
$ dothub --version
dothub v0.1.0 (commit c1c3dcc, built 2026-12-01T14:26:36Z)
```

---

## Quickstart

```bash
# 1. Create the storage directory and initialise the git repo
dothub init

# 2. Inspect your environment (distro, login shell, git location)
dothub detect

# 3. See which known dotfiles exist in your home directory
dothub scan

# 4. Start tracking files — short names, tilde paths, or full paths all work
dothub add .bashrc
dothub add ~/.zshrc
dothub add ~/.gitconfig

# 5. Commit a snapshot
dothub save -m "baseline before reinstall"

# 6. After editing your dotfiles, see what changed
dothub diff

# 7. Save the updated versions
dothub save -m "added starship prompt"

# 8. Browse the history
dothub history

# 9. Restore a file — shows a confirmation prompt before overwriting
dothub restore .bashrc

# 10. Restore a specific older version without prompting
dothub restore .zshrc --commit a72a1f2 --yes
```

---

## Command Reference

| Command | Description |
|---|---|
| `dothub init` | Create `~/.local/share/dothub/` layout and `git init` the repo |
| `dothub detect` | Print distro, login shell, home directory, and git availability |
| `dothub scan` | Check which known dotfiles exist under `$HOME` |
| `dothub add <path>` | Copy a dotfile into the repo and record it in `manifest.json` |
| `dothub save -m "<msg>"` | Sync live files, stage everything, create a git commit |
| `dothub history` | Show commit log: short hash, date, message |
| `dothub diff` | Show what changed in live dotfiles since the last `save` |
| `dothub restore <target>` | Restore a dotfile from HEAD (or `--commit <hash>`) |
| `dothub tui` | Launch the interactive terminal dashboard |
| `dothub --version` | Print version, commit, and build timestamp |
| `dothub help` | Show usage summary |

**`restore` flags:**

| Flag | Meaning |
|---|---|
| `--commit <hash>` | Restore from a specific commit instead of HEAD |
| `--yes` / `-y` | Skip the `[y/N]` confirmation prompt |

**`add` accepts any of:**
- Short name: `dothub add .bashrc` (resolved from `$HOME`)
- Tilde path: `dothub add ~/.config/starship.toml`
- Absolute path: `dothub add /home/user/.gitconfig`

---

## Storage Layout

```
~/.local/share/dothub/          (mode 0700)
├── repo/
│   ├── .git/                   standard git repository
│   ├── home/                   (mode 0700)
│   │   ├── .bashrc             tracked copies of your dotfiles  (mode 0600)
│   │   ├── .zshrc
│   │   └── .gitconfig
│   └── manifest.json           path map + sha256 + timestamps  (mode 0600)
└── backups/                    (mode 0700)
    ├── .bashrc.20261201-191311-564831928.bak   (mode 0600)
    └── .zshrc.20261202-083045-123456789.bak
```

`manifest.json` is the single source of truth. DotHub never guesses where a file lives:

```json
{
  "version": "1",
  "files": {
    ".bashrc": {
      "original_path": "/home/user/.bashrc",
      "repo_path": "home/.bashrc",
      "sha256": "5f54979e8f5058bf67f5e779825d0908f16c4e25e5dbbc987bf780d3b311e39a",
      "updated_at": "2026-12-01T14:05:45Z"
    }
  }
}
```

---

## Security

Dotfiles often contain API tokens, SSH config, and shell secrets. DotHub applies conservative defaults throughout:

- **Restrictive permissions.** All storage directories are created `0700`. Copied config files, the manifest, and backup snapshots are all written `0600`. `os.Chmod` is called after `os.MkdirAll` to tighten permissions on directories that already exist.
- **Symlink rejection.** `dothub add` uses `os.Lstat` and refuses to track symbolic links. `filepath.EvalSymlinks` is applied to both the source path and `$HOME` to prevent directory-traversal via symlinked path components.
- **Restore destination validation.** Before overwriting any file, the `OriginalPath` stored in `manifest.json` is re-validated: symlinks at the destination are rejected, and the resolved path must remain inside `$HOME`.
- **Backup before overwrite.** Every restore snapshots the live file to `backups/` and sha256-verifies the copy matches the source. If the backup fails, the restore is aborted.
- **Atomic writes.** Every file write goes through a `.tmp` sibling followed by `os.Rename` to prevent partial writes from leaving the system in an inconsistent state.
- **No system mutations.** `detect`, `scan`, `add`, `save`, and `diff` never modify `/etc`, install packages, or execute shell scripts.

---

## Architecture

```
cmd/dothub/main.go              Entry point, --version flag, cli.Run()

internal/
├── cli/commands.go             Subcommand router and all command handlers
├── config/
│   ├── paths.go                Resolves ~/.local/share/dothub/* paths
│   └── manifest.go             Load/Save manifest.json, HashFile, CopyFile
├── environment/detect.go       Reads /etc/os-release, $SHELL, LookPath("git")
├── scanner/scan.go             Checks known dotfiles under $HOME
├── git/git.go                  os/exec wrapper: Add, Commit, Log, Diff, Show, ResolveRev
├── backup/backup.go            Timestamped snapshot with sha256 verification
├── restore/restore.go          resolve → validate → backup → write → verify
└── tui/                        Interactive terminal dashboard (Bubble Tea + Lip Gloss)
    ├── model.go                Root model, screen enum, data structs
    ├── update.go               Init, loadData cmd, Update dispatcher
    ├── view.go                 View: header, tabs, body (4 screens), footer
    └── styles.go               Lip Gloss colour palette and style definitions
```

**Design constraints (from steering rules):**
- Standard library for all business logic — only Bubble Tea and Lip Gloss added for the TUI layer.
- `git` is an external CLI tool; no git internals are reimplemented.
- `manifest.json` is the single source of truth for all path mapping.
- All file writes are atomic: write `.tmp` → `os.Rename`.
- Build metadata (version, commit, build time) is injected via `-ldflags`.

---

## Development

The Makefile covers the full development workflow:

```bash
make            # fmt + vet + test + build (default)
make build      # compile → ./bin/dothub with version ldflags
make install    # go install to $GOPATH/bin
make test       # run all tests (cache disabled)
make test-race  # run with the race detector
make cover      # per-package coverage summary in the terminal
make cover-html # save coverage.html
make lint       # golangci-lint if installed, else go vet
make snapshot   # build + print --version + help  (quick sanity check)
make clean      # remove ./bin, coverage.out, coverage.html
make help       # list all targets
```

All tests use `t.TempDir()` and `t.Setenv("HOME", ...)` for full filesystem isolation — they never touch your real home directory. Running `make test` from a clean checkout is safe on any machine.

Current coverage: **restore 76 %** · **backup 67 %** · **config 60 %** · **cli 48 %**

---

## TUI Dashboard

Launch with `dothub tui`. Requires a terminal at least 80×24; looks best at 120×35.

**Screens:**

| Key | Screen | Shows |
|---|---|---|
| `1` | Dashboard | Distro, shell, git status, repo init, tracked count, last commit, scan summary |
| `2` | Configs | All known dotfiles with on-disk and tracked status |
| `3` | History | Commit log: short hash, date, message |
| `4` | Changes | Live `git diff` output with syntax colouring |

**Navigation:**

| Key | Action |
|---|---|
| `↑` / `k` | Move cursor up |
| `↓` / `j` | Move cursor down |
| `1`–`4` | Switch screen |
| `Esc` | Return to Dashboard |
| `q` / `Ctrl+C` | Quit |

---

## Out of Scope (MVP)

- Web UI or dashboard
- Cloud sync or multi-device support
- User accounts or authentication
- Package installation or shell script execution
- Custom version-control engine (git handles all history)

---

## License

MIT
