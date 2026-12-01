# DotHub Core

> One tool to manage your Linux configurations.

DotHub Core is a lightweight Linux dotfile manager written in Go with no external dependencies. It detects your environment, discovers configuration files, tracks them in a local git repository, and restores them safely — with a verified backup snapshot before every overwrite.

**Category:** Frankenstein — Kiroween 2026  
**Language:** Go 1.21+ · standard library only · external `git` via `os/exec`
**Version** 0.1.0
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

- Go 1.21 or later
- `git` on `$PATH`

---

## Installation

```bash
# Install directly with go install
go install github.com/zephyrPr1me/dothub-core/cmd/dothub@latest

# Or clone and build locally
git clone https://github.com/zephyrPr1me/dothub-core
cd dothub
make build          # → ./bin/dothub
./bin/dothub help
```

Check the installed version:

```
$ dothub --version
dothub 83046a2-dirty (commit 83046a2, built 2026-12-01T14:17:26Z)
```

---

## Quickstart

```bash
# 1. Create the storage directory and initialise the git repo
dothub init

# 2. Inspect your environment (distro, shell, git location)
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
| `dothub detect` | Print distro, shell, home directory, and git availability |
| `dothub scan` | Check which known dotfiles exist under `$HOME` |
| `dothub add <path>` | Copy a dotfile into the repo and record it in `manifest.json` |
| `dothub save -m "<msg>"` | Sync live files, stage everything, create a git commit |
| `dothub history` | Show commit log: short hash, date, message |
| `dothub diff` | Show what changed in live dotfiles since the last `save` |
| `dothub restore <target>` | Restore a dotfile from HEAD (or `--commit <hash>`) |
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
- Absolute path: `dothub add /home/arthas/.gitconfig`

---

## Storage Layout

```
~/.local/share/dothub/
├── repo/
│   ├── .git/                        standard git repository
│   ├── home/
│   │   ├── .bashrc                  tracked copies of your dotfiles
│   │   ├── .zshrc
│   │   └── .gitconfig
│   └── manifest.json                path map + sha256 + timestamps
└── backups/
    ├── .bashrc.20261201-191311-564831928.bak
    └── .zshrc.20261202-083045-123456789.bak
```

`manifest.json` is the single source of truth. DotHub never guesses where a file lives:

```json
{
  "version": "1",
  "files": {
    ".bashrc": {
      "original_path": "/home/arthas/.bashrc",
      "repo_path": "home/.bashrc",
      "sha256": "5f54979e8f5058bf67f5e779825d0908f16c4e25e5dbbc987bf780d3b311e39a",
      "updated_at": "2026-12-01T14:05:45Z"
    }
  }
}
```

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
└── restore/restore.go          resolve → backup → git show → write → verify
```

**Design constraints:**
- Standard library only — zero external Go modules.
- `git` is an external CLI tool; no git internals are reimplemented.
- Every restore backs up the live file first. If the backup fails, the restore aborts.
- All file writes are atomic: write to a `.tmp` sibling, then `os.Rename` into place.
- Build metadata (version, commit, build time) is injected at compile time via `-ldflags`.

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

Current coverage: **restore 78 %** · **backup 66 %** · **config 60 %** · **cli 47 %**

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
