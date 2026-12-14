# backend/migrations

## Purpose

The database schema as numbered, append-only migrations, embedded in every binary that opens the database. This folder is the `migrations` component, which depends on nothing.

## Ownership

- `NNN_<verb>_<noun>.sql` (`001_create_users.sql` to `036_unlink_dirmonitors_on_delete.sql`): one schema change each, in two sections. `-- +migrate Up` holds the change, and `-- +migrate Down` holds the SQL that undoes it (a no-op `SELECT 1;` where nothing can be undone, as in `021_remove_planned_settings.sql`). Some also insert or delete default `settings` rows. `036_unlink_dirmonitors_on_delete.sql` is the table-rebuild pattern to copy: same columns, rows, IDs and `sqlite_sequence` counter.
- `migrations.go`: package `migrations`, whose `FS` embeds every `*.sql` file here (`//go:embed *.sql`).

## Local Contracts

- The runner is `backend/internal/db/open.go` (docs/adr/0012), not golang-migrate. `db.Open` applies, in file-name order, every file not yet recorded by name in `schema_migrations`. It runs only the Up section, in one transaction with the row that records it. The server never runs a Down section; `cmd/migrate down` is refused.
- File names sort as the apply order: the next number, zero-padded to three digits, no gaps or reuse. Every `.sql` file in this folder is embedded and applied; there is no registration step.
- A committed migration is never edited, renamed or deleted (root AGENTS.md); `scripts/checks/sql.sh` fails on one.
- Every migration has a Down section that runs cleanly: `TestMigrations_DownThenUpAgain` (in `internal/db`) rolls all of them back newest first, expects only `schema_migrations` to remain, then applies them again and compares the schema.
- sqlfluff formats and lints only migrations numbered above 032 (`LAST_UNLINTED=32` in `scripts/checks/sql.sh`); 001 to 032 stay as written.
- A migration runs before the app starts, so it never depends on application data.

## Work Guidance

- Migration rules (idempotent `IF NOT EXISTS`, the SQLite table-rewrite pattern for renames and drops, explicit `ON DELETE`, named columns in `INSERT`, no speculative indexes): `.github/conventions/db.md`.
- A new migration is the first step of a schema change; the rest (`schema.sql`, queries, `make generate`) is in `backend/sqlc/AGENTS.md`.
- Format a new migration with `sqlfluff fix --rules layout,capitalisation FILE` before committing it, while it can still be changed.

## Verification

- `cd backend && go test ./internal/db/` (Down then Up again, and `schema.sql` against the migrations).
- `scripts/check.sh` for everything (sqlfluff, `sqlc vet`, `sqlc diff`, unchanged committed migrations).

## Child DOX Index

None.
