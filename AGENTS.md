# timeBuddy

CLI tool for comparing times across multiple time zones, written in Go.

## Commands

- Build: `go build -o timeBuddy .`
- Test: `go test ./...` (single test: `go test ./cmd -run Test_buildTree`)
- Lint: `golangci-lint run`
- Tests as CI runs them: `scripts/test-coverage.sh` (race detector, coverage minimum)
- All checks: `pre-commit run --all-files`

## Architecture

- `main.go` — thin wrapper that calls `cmd.Execute()`.
- `cmd/` — Cobra command definitions and CLI entry points: `root.go` (timezone processing, table rendering, live mode), `list.go` (timezone listing), `wizard.go` (interactive Bubbletea timezone picker).
- `logger/` — zerolog wrapper mapping `-v` repetitions to log levels.

## Conventions

- Go style: `.github/instructions/go.instructions.md`. Helpers return wrapped errors; the CLI boundary handles them — commands use `RunE`, never `Run` or `log.Fatal()`.
- Tests are table-driven, live beside the code, and are named `Test_functionName_scenario`.
- Conventional Commits enforced by commitizen (`.cz.yaml`) via the pre-commit `commit-msg` hook; commits and release tags are GPG-signed.

## Gotchas

- Pre-commit and the required CI jobs enforce the same lint, `go mod tidy` and test checks. `scripts/test-coverage.sh` sets the coverage minimum; when it fails, add tests and keep the minimum.
- Set the golangci-lint version only in `.pre-commit-config.yaml`: `lint.yml` reads it from the `# frozen: vX.Y.Z` comment beside `rev`, so change the hash and the comment together.
- The version string lives in `cmd/root.go`; CI (`verBumpChkr.yml`) fails a PR whose commits call for a release (`feat`, `fix`, `refactor`, `perf`, breaking) without a matching bump, or that bumps it when none do. It is managed by `cz bump` (`version_files` in `.cz.yaml`).
- `time/tzdata` is embedded via blank import, so tests pass without system timezone data.
- Releases are cut by GoReleaser when a `v*` tag is pushed — never build release artifacts by hand.

## Agent skills

### Issue tracker

Issues live in GitHub Issues on JakeTRogers/timeBuddy, managed with the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

The five default triage labels are used as-is (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root (created when first needed). See `docs/agents/domain.md`.
