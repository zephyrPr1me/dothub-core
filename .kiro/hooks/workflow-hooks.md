# Kiro Hooks & Automation Notes

Use this file to document Kiro hooks configured for **DotHub Core** during development so judges can inspect how automation supported the build.

## Recommended Hooks to Configure in Kiro
1. **Go Formatting & Vet on Save (`post-edit` / `on-save` for `*.go`)**
   - Run `gofmt -w .` and `go vet ./...` after editing Go files so formatting and static checks stay clean throughout the sprint.
2. **CLI Smoke Check Before Commit**
   - Run `go build ./cmd/dothub` and verify `./dothub --help` / `./dothub detect` compiles without errors before committing milestones.
3. **Repository & `.kiro` Readiness Check**
   - Ensure `.kiro/` remains tracked in Git (not ignored), `LICENSE` is present, and no secrets or temporary build binaries are committed.