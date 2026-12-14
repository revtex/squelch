# backend/sqlc

## Purpose

The input sqlc turns into the typed Go in `backend/internal/db`: its settings, every query, and the final-state schema it reads. Part of the `db` component.

## Ownership

- `sqlc.yaml`: sqlc config version 2, SQLite engine. It reads `queries/` and `schema/` and writes package `db` to `../internal/db`, with JSON and db struct tags, the `Querier` interface, empty slices for `:many`, no prepared queries, singular model names (`talkgroups` gives `Talkgroup`), and one override: `users.password_hash` is tagged `json:"-"`.
- `queries/<table>.sql`: one file per table, named for it, each query headed `-- name: Name :one|:many|:exec|:execrows`. `queries/activity.sql` is the exception: aggregate queries over `calls` for the admin's activity numbers, not a table. The `push_subscriptions` table has no query file.
- `schema/schema.sql`: the final-state schema (every table and index the migrations build), written by hand. sqlc reads this, not the migrations.

## Local Contracts

- `schema/schema.sql` must describe exactly what the migrations build: the same tables, columns, types, defaults, keys and indexes (column order aside). `TestSchemaSQL_MatchesMigrations` in `backend/internal/db/migrations_test.go` fails on any difference, and on a table no migration creates.
- The generated code in `backend/internal/db` must match what sqlc 1.31.1 (docs/adr/0015) writes from these files: `sqlc diff` in `scripts/checks/sql.sh` fails otherwise. Run `make generate` after every change here.
- sqlfluff formats and lints every file here (settings in `/.sqlfluff`: SQLite dialect, `?` and `@name` parameters, upper-case keywords and functions, 100-character lines). `sqlc vet` checks the queries against the schema.
- A column that must never reach an API response gets a `json:"-"` override in `sqlc.yaml`.
- An index in `schema.sql` exists only because a query here uses it (`.github/conventions/db.md`).

## Work Guidance

- Query and schema conventions (names like `GetSystem`/`ListSystems`, `:one` versus `:many`, named parameters, no `SELECT *` exposed to callers, dynamic filters built as several small queries): `.github/conventions/db.md`.
- Order of a schema change: new migration in `backend/migrations`, the same change in `schema/schema.sql`, the queries, `make generate`, then the Go callers.
- Deleting a whole query file leaves its `*.sql.go` in `internal/db`: delete that by hand.
- Format with `sqlfluff fix --rules layout,capitalisation FILE`.

## Verification

- `make generate`, then `cd backend && go vet ./... && go build ./...`
- `cd backend/sqlc && sqlc vet && sqlc diff`
- `cd backend && go test ./internal/db/`
- `scripts/check.sh` for everything.

## Child DOX Index

None.
