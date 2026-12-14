# 0014. CI stays on GitHub Actions and runs the standard's checks

- **Status:** Accepted
- **Date:** 2026-12-14

## Context
The project standard's CI add-on is a Gitea Actions workflow
(`.gitea/workflows/checks.yml`) that runs `scripts/check.sh`, with read-only
permissions, actions pinned to a commit, tools at fixed versions and a
concurrency group. Squelch is hosted on GitHub, and its CI, CodeQL, Docker,
release and registry-cleanup workflows are GitHub Actions.

## Decision
Squelch stays on GitHub Actions. The add-on's rules apply to every workflow in
`.github/workflows/`: actions pinned to a full commit SHA with the version in a
comment, the least permissions each job needs, no checkout credentials kept,
no `${{ }}` expressions inside `run:` scripts, and a concurrency group so a
newer push cancels an older run. actionlint and zizmor check the workflows, as
the add-on's check does.

## Consequences
The same checks guard the workflows as in a Gitea project, without moving the
repository or its release and image publishing. The add-on's own workflow file
isn't used, so its tool-install steps are kept in Squelch's workflows by hand.
Pinned actions need deliberate updates (Dependabot can raise them).

## Alternatives considered
- **Move CI to the private Gitea.** Matches the add-on exactly, but the
  repository, its releases and its container images are on GitHub.
