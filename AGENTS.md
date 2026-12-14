# DOX framework

- DOX is highly performant AGENTS.md hierarchy installed here
- Agent must follow DOX instructions across any edits

## Core Contract

- AGENTS.md files are binding work contracts for their subtrees
- Work products, source materials, instructions, records, assets, and durable docs must stay understandable from the nearest applicable AGENTS.md plus every parent AGENTS.md above it

## Read Before Editing

1. Read the root AGENTS.md
2. Identify every file or folder you expect to touch
3. Walk from the repository root to each target path
4. Read every AGENTS.md found along each route
5. If a parent AGENTS.md lists a child AGENTS.md whose scope contains the path, read that child and continue from there
6. Use the nearest AGENTS.md as the local contract and parent docs for repo-wide rules
7. If docs conflict, the closer doc controls local work details, but no child doc may weaken DOX

Do not rely on memory. Re-read the applicable DOX chain in the current session before editing.

## Update After Editing

Every meaningful change requires a DOX pass before the task is done.

Update the closest owning AGENTS.md when a change affects:

- purpose, scope, ownership, or responsibilities
- durable structure, contracts, workflows, or operating rules
- required inputs, outputs, permissions, constraints, side effects, or artifacts
- user preferences about behavior, communication, process, organization, or quality
- AGENTS.md creation, deletion, move, rename, or index contents

Update parent docs when parent-level structure, ownership, workflow, or child index changes. Update child docs when parent changes alter local rules. Remove stale or contradictory text immediately. Small edits that do not change behavior or contracts may leave docs unchanged, but the DOX pass still must happen.

## Hierarchy

- Root AGENTS.md is the DOX rail: project-wide instructions, global preferences, durable workflow rules, and the top-level Child DOX Index
- Child AGENTS.md files own domain-specific instructions and their own Child DOX Index
- Each parent explains what its direct children cover and what stays owned by the parent
- The closer a doc is to the work, the more specific and practical it must be

## Child Doc Shape

- Create a child AGENTS.md when a folder becomes a durable boundary with its own purpose, rules, responsibilities, workflow, materials, or quality standards
- Work Guidance must reflect the current standards of the project or user instructions; if there are no specific standards or instructions yet, leave it empty
- Verification must reflect an existing check; if no verification framework exists yet, leave it empty and update it when one exists

Default section order:
- Purpose
- Ownership
- Local Contracts
- Work Guidance
- Verification
- Child DOX Index

## Style

- Keep docs concise, current, and operational
- Document stable contracts, not diary entries
- Put broad rules in parent docs and concrete details in child docs
- Prefer direct bullets with explicit names
- Do not duplicate rules across many files unless each scope needs a local version
- Delete stale notes instead of explaining history
- Trim obvious statements, repeated rules, misplaced detail, and warnings for risks that no longer exist

## Closeout

1. Re-check changed paths against the DOX chain
2. Update nearest owning docs and any affected parents or children
3. Refresh every affected Child DOX Index
4. Remove stale or contradictory text
5. Run existing verification when relevant
6. Report any docs intentionally left unchanged and why

## User Preferences

When the user requests a durable behavior change, record it here or in the relevant child AGENTS.md

- This project follows [docs/STANDARD.md](docs/STANDARD.md): ground rules, structure, docs, quality gates, testing, installing, multi-agent work and the definition of done. The rules below are this project's own additions; none of them drops a rule of the standard.
- Commit or push only when the user asks. Run `scripts/scan-personal.sh` on the staged changes before any commit.
- Every source file stays at or under 450 lines (`scripts/check.sh` enforces it). Split by responsibility before a file grows past that, and list the new file in its folder's AGENTS.md.
- The code stays at a 4-star SIG maintainability level: `scripts/quality.py` applies SIG's published 4-star limits to production code and `scripts/check.sh` fails above them. Write functions of at most about 15 lines, 5 branches and 2 parameters; never above 30 lines, 10 branches or 4 parameters. Inline callbacks count toward their enclosing function, so long event handlers become named functions. `scripts/quality.py --list` names the units to split.
- Core logic has no UI, platform or I/O-framework code, and has unit tests.
- The code matches the Components table in `docs/architecture.md`: every source file belongs to a component, and components use only what their Depends on lists (`scripts/architecture.py`). A design change updates the table in the same change.
- Every change a user would notice gets a line in `CHANGELOG.md` under `## [Unreleased]`, in Keep a Changelog form (Added, Changed, Deprecated, Removed, Fixed, Security). Releases happen only when the user asks, and each one records the quality trend with `scripts/trend.py --record VERSION`.
- Never loosen a rule to make a check pass: a new Depends on, a changed check or lint setting, an allow-list or exclude entry, or a suppression (`#[allow]`, `noqa`, `eslint-disable`) needs the user's OK and a recorded reason. `scripts/check.sh` lists any since the last commit.
- `scripts/agent-check.sh` checks what you changed after every edit (file length, function caps, architecture, the linter); fix what it reports before moving on. Notes about code that was already over the limits don't block, but don't make that code worse.
- Every new package needs the user's OK first: what it's for and why existing code won't do. Lockfiles are committed (`backend/go.sum`, `frontend/pnpm-lock.yaml`); install with `pnpm install --frozen-lockfile` in `frontend/`; never approve an install script or loosen `frontend/pnpm-workspace.yaml` (7-day minimum release age, exact versions) without the user. Dependencies must have allowed licences and no known vulnerabilities (`scripts/check.sh` checks both).
- Each task ends with a plain-language account for the user: what changed, why, how it fits, and what was not checked. Design decisions go in `docs/architecture.md` under Decisions.
- Helper programs are optional: a missing one disables its feature with a clear message, never a crash.
- The app is named "Squelch" (command `squelch`, binaries `squelch`, `squelch-rekey` and `migrate`). The words for its domain are in `CONTEXT.md`; read it before naming anything.
- Test runs must leave the user's system alone. `SQUELCH_CONFIG_DIR=<absolute scratch dir>` is the standard's single switch: `config.TestDir` (`backend/internal/config/testrun.go`) is the only reader. In a test run the database, recordings, JSON config, ACME cache and CLI token default into that folder, the server listens on `127.0.0.1:3023` (the CLI's default there too), and `setup`, `upgrade` and `--service` refuse. Run the real server this way to try a change; Go tests still open in-memory databases and pass every path explicitly.
- Go module `github.com/revtex/squelch` in `backend/` (Go 1.27.5, docs/adr/0015): programs in `backend/cmd/` stay thin; the logic lives in `backend/internal/` packages. Layout, package boundaries and naming are in `.github/PROJECT_LAYOUT.md`; Go rules in `.github/conventions/go.md`. Lint and format settings are in `backend/.golangci.yml`; a `//nolint` names the linter and says why.
- SQLite through pure-Go `modernc.org/sqlite`, in `backend/internal/db`. The schema is Squelch's own numbered migrations in `backend/migrations` (one file each, `-- +migrate Up` and `-- +migrate Down`; docs/adr/0012), never edited once committed. The SQL lives in `backend/sqlc/queries` (one file per table), `backend/sqlc/schema/schema.sql` mirrors the final schema, and `make generate` (sqlc 1.31.1) writes the typed Go into `backend/internal/db`. sqlfluff formats and lints the queries, the schema and every migration after 032 (settings in `.sqlfluff`). DB rules: `.github/conventions/db.md`.
- Web front end in `frontend/` (React 18, TypeScript strict, Vite, Vitest, ESLint, DaisyUI, pnpm), Bulletproof React by feature. Prettier formats it (`pnpm format`; settings in `frontend/.prettierrc.json`), and ESLint lints it. Its rules are in `.github/conventions/react.md` and `CLAUDE.md`.
- Shell scripts are glue (install, entry points, checks), POSIX `sh` unless a script needs bash. shfmt formats them (`shfmt -i 4 -ci -w FILE`) and ShellCheck lints them (settings in `.shellcheckrc`); a sourced file with no shebang starts with `# shellcheck shell=sh`. Logic that needs tests belongs in the project's main language.
- Container image from `Dockerfile`: the frontend and the Go program built in their own stages, run by the non-root `appuser` on Alpine, which packages FFmpeg (the one exception to the standard's distroless image: docs/adr/0013). Base images are pinned by digest and updated on purpose. The compose files run it with its optional services. hadolint lints the Dockerfile (settings in `.hadolint.yaml`).
- Squelch installs system-wide only: the container image, or `squelch setup` with admin rights (docs/adr/0016). The standard's no-admin install rule doesn't apply, so don't add a per-user install without a new ADR.
- CI is GitHub Actions (docs/adr/0014). `.github/workflows/checks.yml` runs `scripts/check.sh` on pushes to `main` and `dev` and on pull requests; the other workflows run CI, CodeQL, the image and releases. Every workflow pins actions to a commit, keeps the least permissions and no checkout credentials, and installs tools at fixed versions (downloads checked against a checksum). actionlint and zizmor check them.

## Child DOX Index

| Path | What it covers |
| --- | --- |
| [backend/AGENTS.md](backend/AGENTS.md) | The Go module: the server, its tools, migrations, SQL and every internal package |
| [frontend/AGENTS.md](frontend/AGENTS.md) | The React front end: tooling, the HTML shell and manifest, and `src/` |
| [scripts/AGENTS.md](scripts/AGENTS.md) | The standard's checks (`check.sh`, the per-edit hook) and Squelch's check parts |
| [docs/AGENTS.md](docs/AGENTS.md) | User guides, architecture, features, ADRs, research and the standard |
| [.github/AGENTS.md](.github/AGENTS.md) | Conventions, layout, workflows, rulesets and the PR template |

Rules kept in their own files, which the child docs point to rather than repeat: [CLAUDE.md](CLAUDE.md) (commands, architecture in brief, the rules easiest to get wrong), [.github/PROJECT_LAYOUT.md](.github/PROJECT_LAYOUT.md), [.github/CONVENTIONS.md](.github/CONVENTIONS.md) (with the numbered Security Rules), [.github/conventions/](.github/conventions/), [CONTEXT.md](CONTEXT.md) (the domain vocabulary) and [docs/adr/](docs/adr/README.md).

Owned here, at the root:

- `README.md` (what Squelch is, install, use), `CHANGELOG.md`, `CONTRIBUTING.md`, `SECURITY.md`, `LICENSE`, `CONTEXT.md`, `CLAUDE.md` (imports this file).
- `Makefile`: `make dev`, `build`, `test`, `lint`, `generate`, `migrate`, `clean`, delegating to `backend/` and `frontend/`.
- `Dockerfile` and `entrypoint.sh`: the Alpine image, run as `appuser` (docs/adr/0013); `.dockerignore`.
- Compose files: `docker-compose.yml` (Squelch, with the go-whisper transcription sidecar), `docker-compose.squelch.yml` (Squelch with a bundled Mosquitto MQTT broker for the Trunk Recorder dashboard), `docker-compose.whisper-nvidia.yml` (go-whisper on an NVIDIA GPU), and `mosquitto/` (a standalone broker's compose file and the broker config).
- Tool settings: `.editorconfig`, `.gitattributes`, `.gitignore`, `.hadolint.yaml`, `.shellcheckrc`, `.sqlfluff`, `.vscode/settings.json`, `.claude/settings.json` (the per-edit hook).
- `.devcontainer/`: the dev container with every tool at its pinned version.
- `.claude/skills/`: the packaged workflows listed in `CLAUDE.md`; `security-audit/` is vendored (its own `LICENSE`) and re-copied from upstream on purpose, never edited here.
