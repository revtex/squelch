# scripts

## Purpose

The project standard's checks (docs/STANDARD.md sections 5 and 9): `check.sh` runs every check before work is done, and `agent-check.sh` runs the per-edit subset after each edit an agent makes. Not part of the shipped program.

## Ownership

Starter-owned (copied from the project starter, never edited here; update them by copying the starter's newer version):

- `check.sh`: the full gate, in order: formatting, file length, maintainability, architecture, changelog, lint, tests, dependencies (licences and known vulnerabilities), then rule changes since the last commit. Stops at the first failure. `--quick` runs only formatting, file length, maintainability, architecture and the changelog; `--offline` skips the vulnerability lookup; `--loop` runs `loop-check.sh`.
- `agent-check.sh`: the `.claude/settings.json` hook after every Edit or Write; runs `check.sh --loop` with a time limit and hands any report back to the agent.
- `loop-check.sh`: the per-edit checks on what changed since the last commit (file length, the changed functions' caps, architecture, each part's `lint_files`).
- `changes.py`: what changed since the last commit, for the scoped checks.
- `baseline.py`: `--record` writes `quality-baseline.json`; `long-files` is the file-length gate, which lets the recorded files stay over 450 lines.
- `quality.py`: SIG 4-star maintainability measures (unit size, complexity, interfacing, duplication) against the baseline; `--list` names the units over the limits. Helpers: `quality_braces.py` (TypeScript and other brace languages), `quality_strip.py` (blanks comments and literals for it), `quality_python.py`, `quality_rust.py`, `quality_powershell.py`.
- `quality_changed.py`: the per-edit maintainability check: only functions changed since the last commit, which may not get worse.
- `architecture.py`: checks the code against the Components table in `docs/architecture.md`; `architecture_imports.py` reads each language's imports for it.
- `changelog.py`: checks `CHANGELOG.md` against Keep a Changelog 1.1.0.
- `licences.py`: the allowed-licence check (`licences_names.py` names a licence from its text). Squelch calls it through `checks/go_licences.py` and `checks/pnpm_licences.py`.
- `rule_changes.py`: lists every change since the last commit that could loosen a rule (`rule_changes_packages.py` reads manifests for it).
- `trend.py`: records the quality measures per release in `docs/quality-trend.md` (`--record VERSION`).
- `scan-personal.sh`: refuses staged changes that match the personal-detail patterns kept outside the repo.

Squelch's own:

- `checks/*.sh`: one part per language or tool, each defining `format_check`, `lint`, `run_tests`, `audit` and `lint_files`: `go.sh` (in `backend/`; generates Swagger first), `web.sh` (in `frontend/`, through pnpm), `sql.sh` (sqlfluff, `sqlc vet` and `sqlc diff`, committed migrations unchanged), `shell.sh`, `docker.sh` (hadolint and each compose file), `ci.sh` (actionlint and zizmor on `.github/workflows`).
- `checks/go_licences.py`, `checks/pnpm_licences.py`: run `licences.py`'s rules on the Go modules in `backend/` and on pnpm's licence list, which `licences.py` can't read itself.
- `licences-allow.txt`: packages accepted whatever their licence, each with the reason.
- `quality-baseline.json`: where the project stood when the baseline was recorded (measures over their limits, files over 450 lines).

## Local Contracts

- Starter-owned files stay identical to the starter's: a fix goes to the starter first, then is copied here.
- `checks/*.sh` are POSIX `sh` sourced by `check.sh` (no shebang, `# shellcheck shell=sh` first), and run from the repository root.
- Changing a check, its settings, `licences-allow.txt` or `quality-baseline.json` loosens or moves a rule: it needs the user's OK and the reason in the commit message (`rule_changes.py` lists such changes).

## Work Guidance

- Add a tool's check to the part for its language; a new part needs the five functions, even if some are `:`.
- `checks.yml` in `.github/workflows` runs `check.sh` in CI: a new tool it needs gets a pinned, checksum- or hash-checked install step there.

## Verification

- `scripts/check.sh`; `shellcheck -s sh scripts/checks/*.sh` and `shfmt -i 4 -ci -d scripts` for the shell parts.

## Child DOX Index

None.
