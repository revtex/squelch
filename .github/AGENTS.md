# .github

## Purpose

The project's rules for contributors and agents, and its GitHub automation: CI workflows, branch and tag protection, and the PR template.

## Ownership

- `CONVENTIONS.md`: the tech stack, change ordering, the numbered Security Rules (always enforced), tooling, changelog and release policy.
- `PROJECT_LAYOUT.md`: the directory layout, package boundaries, file-split heuristics and naming. Where the tree contradicts it, the tree is the bug.
- `conventions/*.md`: per-area rules, each read before non-trivial work in its area: `go.md`, `react.md`, `db.md`, `docs.md`, `testing.md`, `reviewer.md` (security and quality review), `cleanup.md` (dead code, never behaviour).
- `workflows/`: GitHub Actions.
  - `checks.yml`: runs `scripts/check.sh` with every tool installed at a pinned version.
  - `ci.yml`: the "Go tests", "Frontend tests" and "CHANGELOG updated" jobs the `main` ruleset requires.
  - `codeql.yml`: CodeQL for Go, TypeScript and the workflows.
  - `docker.yml`: builds the image and pushes it to ghcr.io.
  - `release.yml`: builds the release binaries for each platform on a `v*` tag and attaches them to the GitHub release.
  - `ghcr-cleanup.yml`: weekly prune of untagged and `sha-*` image versions.
- `requirements/`: the Python tools CI installs with `pip --require-hashes --no-deps` (`zizmor.txt`, `sqlfluff.txt` with every package sqlfluff needs).
- `rulesets/`: the branch and tag protection as committed JSON (`protect-main.json`, `protect-tags.json`); `README.md` says what each enforces and how to apply it.
- `pull_request_template.md`: the PR summary and checklist.

## Local Contracts

- Every workflow pins each action to a full commit SHA with its version in a comment, keeps the top-level permissions read-only (`contents: read`, or `{}` when no job reads the code), grants a write permission only to the job that needs it with a comment saying why, checks out with `persist-credentials: false`, passes untrusted input through `env`, and has a concurrency group.
- Tools a workflow downloads are pinned and checked: a release binary against its published sha256, a Python tool through `requirements/` with hashes.
- The job names "Go tests", "Frontend tests" and "CHANGELOG updated" are required by `rulesets/protect-main.json`: renaming one means changing the ruleset too.
- CI stays on GitHub Actions (docs/adr/0014).

## Work Guidance

- Move a pinned action or tool on purpose: the new SHA or checksum from the project's own release page, never from a search result.
- A new conventions file is listed here and in the root `CLAUDE.md`.

## Verification

- `scripts/check.sh` (its `ci` part runs actionlint and zizmor with the auditor persona on `workflows/`).

## Child DOX Index

None.
