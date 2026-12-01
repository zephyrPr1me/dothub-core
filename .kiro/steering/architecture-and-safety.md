# Steering Rules: DotHub Core

## Architectural Boundaries
- Keep the codebase lean and modular under `cmd/dothub/` and `internal/` (`cli`, `environment`, `scanner`, `git`, `backup`, `restore`, `config`).
- Rely on the Go standard library by default unless a specific dependency is strictly justified.
- Treat `git` as an external CLI tool invoked via `os/exec`. Do not reimplement Git internals or invent a custom history format.
- Keep `manifest.json` as the explicit mapping between original home paths and stored files inside `~/.local/share/dothub/repo/`.

## Safety & Non-Destructive File Handling
- **Backup before overwrite:** Every `restore` operation MUST snapshot the existing destination file into `~/.local/share/dothub/backups/` before writing restored content.
- **Explicit behavior:** Never silently clobber files without clear status reporting and explicit confirmation/guardrails where destructive overwrites occur.
- **No automatic system mutations:** Do not modify system-wide `/etc` settings, install OS packages, or source/execute user shell scripts during `detect`, `scan`, `add`, `save`, or `restore`.
- **Fail loudly with context:** Return clear, actionable errors when `git` is missing, paths do not exist, or checksum verification fails.

## Feature Freeze Discipline
- Protect the 5 MVP capabilities (`detect`, `scan`, `add`/`save`/`history`/`diff`, `restore`, CLI).
- Reject scope creep (cloud sync, auth, web UI, package installation) until after the December 4 submission.