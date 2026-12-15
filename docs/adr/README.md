# Architecture Decision Records

One file per decision that would be expensive to reverse or confusing to
rediscover. An ADR records *why*, which the code cannot.

## Format

Numbered, append-only, named `NNNN-kebab-summary.md`. Never renumber or rewrite
a committed ADR — supersede it with a new one and mark the old one superseded.

```markdown
# NNNN. Title

- **Status:** Accepted | Superseded by [NNNN](...) | Deprecated
- **Date:** YYYY-MM-DD

## Context
The forces in play. What made this a decision rather than an obvious step.

## Decision
What we chose, in the present tense: "We store X as Y."

## Consequences
What this buys and what it costs — both, honestly. The costs are the part a
future reader needs.

## Alternatives considered
Each real option, and the specific reason it lost. Omit this section rather
than invent it: a reconstructed alternative is worse than none.
```

## Index

| ADR | Title | Status |
| --- | --- | --- |
| [0001](0001-single-binary-embedded-spa.md) | Single binary with embedded SPA | Accepted |
| [0002](0002-two-http-api-surfaces.md) | Two HTTP API surfaces | Accepted |
| [0003](0003-secrets-at-rest.md) | Secrets at rest with frozen key derivation | Superseded by [0006](0006-rotate-key-derivation-with-an-external-tool.md) |
| [0004](0004-background-audio-server-stream.md) | Background audio via a server-side stream | Accepted |
| [0005](0005-rename-to-squelch.md) | Rename to Squelch with compatibility shims | Accepted |
| [0006](0006-rotate-key-derivation-with-an-external-tool.md) | Rotate the key-derivation inputs with an external tool | Accepted |
| [0007](0007-share-link-app-handoff.md) | Hand share links to the app with a custom scheme, not Universal Links | Accepted |
| [0008](0008-ip-blocks-are-global-with-a-server-side-trusted-list.md) | IP blocks are global, with a trusted list only the host can change | Accepted |
| [0009](0009-country-from-a-local-database-only.md) | Country comes from a local database file only | Accepted |
| [0010](0010-admin-has-its-own-type-and-component-styling.md) | The admin has its own type and component styling, derived from the scanner theme | Accepted |
| [0011](0011-the-wordmark-is-fixed-identity.md) | The SQUELCH wordmark is fixed identity, outside any redesign | Accepted |
| [0012](0012-keep-the-own-migration-runner.md) | Keep Squelch's own migration runner under the project standard | Accepted |
| [0013](0013-container-image-stays-on-alpine.md) | The container image stays on Alpine and runs as a non-root user | Accepted |
| [0014](0014-ci-stays-on-github-actions.md) | CI stays on GitHub Actions and runs the standard's checks | Accepted |
| [0015](0015-go-1-27-and-sqlc-1-31.md) | Go 1.27.5 and sqlc 1.31.1 | Accepted |
| [0016](0016-installs-are-system-wide.md) | Squelch installs system-wide: the container or `squelch setup` | Accepted |
| [0017](0017-one-ingest-path.md) | One ingest path for every way a Call arrives | Accepted |
| [0018](0018-one-talkgroup-import.md) | One talkgroup import, shared by the wizard and the API | Accepted |
| [0019](0019-one-unit-import.md) | One unit import, shared by the wizard and the API | Accepted |
| [0020](0020-one-group-and-tag-import.md) | One group and tag import, shared by the wizard and the API | Accepted |

## Not yet written

Decisions that are real and already load-bearing, but whose rationale is not
written down anywhere we can transcribe from. Each needs the person who made it
to fill in the alternatives — do not reconstruct them:

- SQLite in WAL mode, with sqlc and append-only migrations, over an embedded
  alternative or a server database.
- All application configuration in the database rather than in config files.
- JWT access tokens held in memory only, with an httpOnly refresh cookie and
  family rotation.
- Bulletproof React, a single shared RTK Query `api`, and WebSocket frames
  parsed into Redux by middleware rather than by components.
- Two WebSocket channels (`/api/v1/ws/listener` for listeners, `/api/v1/ws/admin` for admin).
- Trunk Recorder integration over MQTT status only, with audio staying on the
  existing ingest path.
