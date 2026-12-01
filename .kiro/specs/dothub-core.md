# Specification: DotHub Core

- **Project:** DotHub Core (`dothub`)
- **Category:** Frankenstein
- **Tagline:** One tool to manage your Linux configurations.
- **Language & Stack:** Go (standard library), `os/exec` (external `git`), `os` / `io`, `crypto/sha256`, `encoding/json`, Linux filesystem.
- **Deadline:** December 4, 2026 (14:00 PST).

## Problem Statement
When a user reinstalls Linux or breaks shell/terminal configurations (such as `.bashrc`, `.zshrc`, `.gitconfig`, Starship, or Kitty), recovering working settings becomes manual, error-prone, and fragmented.

## Frankenstein Concept
Combine existing, battle-tested building blocks — Linux environment inspection, external `git` via `os/exec`, `sha256` integrity checks, `manifest.json` path mapping, and local backup snapshots — into a single cohesive Go CLI utility.

## Local Storage Layout
```text
~/.local/share/dothub/
├── repo/
│   ├── home/
│   │   ├── .bashrc
│   │   ├── .zshrc
│   │   └── .gitconfig
│   └── manifest.json
└── backups/

MVP Scope (5 Core Capabilities)

    Environment Detection (detect)

        Detect Linux distribution.

        Detect current shell.

        Detect home directory.

        Verify whether git is available in PATH.

    Config Scanner (scan)

        Discover known configuration files under the user's home directory:

            ~/.bashrc

            ~/.zshrc

            ~/.gitconfig

            ~/.config/starship.toml

            ~/.config/kitty/kitty.conf

    Git Integration (init, add, save, history, diff)

        dothub init: initialize local DotHub storage and Git repository under ~/.local/share/dothub/repo and create manifest.json.

        dothub add <path>: copy target config into repo/home/... and record path/checksum metadata in manifest.json.

        dothub save -m "<message>": stage changes and create a Git commit.

        dothub history: show commit history for tracked configurations.

        dothub diff: inspect unstaged/uncommitted configuration diffs.

    Safe Restore (restore)

        Support restoring a configuration (e.g., dothub restore .bashrc) from a target commit or previous saved version.

        Always back up the current live file into ~/.local/share/dothub/backups/ before overwriting.

        Verify integrity (sha256) and result after restoration; never silently overwrite without safe backup and clear confirmation/feedback.

    CLI Interface

        Single Go CLI binary (cmd/dothub/main.go) routing subcommands cleanly via internal/cli/commands.go.

Out of Scope for MVP

    Web dashboard or GUI

    User accounts or authentication

    Cloud sync or multi-device synchronization

    Custom version-control engine (must delegate history/diff/commits to git)

    Package managers or automatic software installation

    Executing arbitrary shell commands from config files or mutating system-wide settings automatically

Delivery Schedule

    Dec 1 (Foundation): Project structure, CLI routing, init, detect, scan.

    Dec 2 (Core Features): add, Git repo setup, save, history, diff.

    Dec 3 (Restore & Testing): Safe restore, backup snapshots, error handling, scenario tests, README.md & demo prep.

    Dec 4 (Submission — Feature Freeze): Clean build/install check, final demo, GitHub repo verification, Devpost submission.