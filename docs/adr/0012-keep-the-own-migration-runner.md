# 0012. Keep Squelch's own migration runner under the project standard

- **Status:** Accepted
- **Date:** 2026-12-14

## Context
The project standard's SQL add-on expects golang-migrate's layout: a pair of
files per migration (`NNN_name.up.sql`, `NNN_name.down.sql`), golang-migrate's
`schema_migrations` table, and sqlc reading the migrations as its schema.

Squelch has run its own runner since its first release (`internal/db/open.go`).
It keeps one file per migration, with `-- +migrate Up` and `-- +migrate Down`
sections, and records each applied file by name in a `schema_migrations` table
with a TEXT `version`. sqlc reads a hand-kept final-state schema,
`sqlc/schema/schema.sql`. Every existing install has that table.

## Decision
We keep the runner, its file format and its tracking table. The standard's SQL
checks are pointed at Squelch's folders (`backend/migrations`,
`backend/sqlc/queries`, `backend/sqlc/sqlc.yaml`). The add-on's rule that a
committed migration is never edited applies unchanged. sqlfluff lints the
queries and every migration added after this decision. The 32 migrations
committed before it are left as written, since reformatting them would edit
committed migrations. A test applies every migration, rolls each back with its
Down section, and applies them all again, as the add-on's own test does.

## Consequences
Existing installs need no conversion, and the migration history stays
readable as one file per change. The cost is a format the add-on's tooling
doesn't know, so the check script carries Squelch-specific paths. sqlc still
reads `schema.sql`, which must be kept in step with the migrations by hand.
The new test is the first time the Down sections have run.

## Alternatives considered
- **Move to golang-migrate's layout.** It would match the add-on exactly, but
  needs a one-time conversion of every install's `schema_migrations` table
  (TEXT names to golang-migrate's integer version and dirty flag) at startup.
  A failed conversion would leave a server unable to start. That risk bought
  nothing the runner lacks.
