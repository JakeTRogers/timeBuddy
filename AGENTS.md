# timeBuddy

CLI tool for comparing times across multiple time zones, written in Go.

## Conventions

- Commands use `RunE` and return wrapped errors. Only `cmd.Execute` ends the process on one.
- Tests are table-driven, live beside the code, and are named `Test_functionName_scenario`.
- Keep the blank `time/tzdata` import in `cmd/root.go`: it embeds the time zones, so timeBuddy runs on systems without zone data.
- `cz bump` owns the version and `CHANGELOG.md`. CI fails a PR whose commits call for a release (`feat`, `fix`, `refactor`, `perf`, breaking) without a bump, or that has a bump when none do.
- `pre-commit run --all-files` covers the lint, tidy, test and coverage checks CI requires.

## Agent skills

### Issue tracker

GitHub Issues on JakeTRogers/timeBuddy, through `gh`. See `docs/agents/issue-tracker.md`.

### Triage labels

The five default labels, each named after its role. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context. Read `GLOSSARY.md` before naming a concept in code, docs or output, and any ADR in `docs/adr/` on the area you're changing. See `docs/agents/domain.md`.
