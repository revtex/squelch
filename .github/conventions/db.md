# Database conventions

**Applies to:** `backend/sqlc/**` and `backend/migrations/**` — SQLite schema, migrations, sqlc queries, indexes.

Part of the conventions set — see [CONVENTIONS.md](../CONVENTIONS.md) for the
shared rules and [PROJECT_LAYOUT.md](../PROJECT_LAYOUT.md) for structure.

## Working in this area

- Before adding or modifying a query, read the table in `backend/sqlc/schema/schema.sql` and cross-check with the latest migration under `backend/migrations/`.
- Before adding an index or column, Grep the query files to understand existing access patterns — do not add indexes speculatively. Prefer the Grep tool over shell search.
- After editing `.sql` files, run `cd backend/sqlc && sqlc generate`. Then `go vet ./...` to confirm the generated code compiles with callers.
- Migrations are append-only. Never rewrite existing migrations.
- Keep output focused: the files touched as clickable links, any new indexes/queries added, and any schema concerns (denormalization, nullability, cascade behavior).

## Tech Stack

- SQLite via `modernc.org/sqlite` (pure Go driver, no CGO)
- sqlc 1.31.1 (pinned, docs/adr/0015) with `version: "2"` config for type-safe query code generation
- Squelch's own migration runner in `backend/internal/db/open.go` (docs/adr/0012): `db.Open` applies, in file-name order, every file not yet recorded in the `schema_migrations` table, running its `-- +migrate Up` section in one transaction
- Migration files: numbered sequential SQL files (`001_*.sql`, `002_*.sql`, ...), each with `-- +migrate Up` and `-- +migrate Down` sections, embedded via `go:embed` in `backend/migrations/migrations.go`
- SQLite connection pragmas set on every open: `PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000; PRAGMA foreign_keys=ON` (see `backend/internal/db/open.go`)

## File Layout

```
backend/
  migrations/
    migrations.go                 ← `migrations.FS`: go:embed of every *.sql for the runner in internal/db/open.go
    001_create_users.sql          ← sequential, append-only once released
    002_create_app_state.sql
    ... (one table or feature per file)
    032_transcription_auto_retries.sql
  sqlc/
    sqlc.yaml                     ← sqlc v2 config (engine, paths, overrides)
    schema/
      schema.sql                  ← final-state schema for sqlc type inference, kept by hand (NOT a migration)
    queries/
      users.sql
      settings.sql
      ... (one file per table; matches the table name)
  internal/db/                    ← sqlc-generated code — do not edit manually (open.go and the tests excepted)
    open.go                       ← connection + migration runner (hand-written)
    migrations_test.go            ← Down-then-Up round trip; schema.sql checked against the migrations
    models.go                     ← generated: row structs
    querier.go                    ← generated: Querier interface
    *.sql.go                      ← generated: one file per query file
```

## Schema Conventions

- Table names: `snake_case` plural (`systems`, `talkgroups`, `api_keys`)
- Primary keys: `id INTEGER PRIMARY KEY AUTOINCREMENT`
- Foreign keys: declared inline with `REFERENCES parent(id) ON DELETE ...` — pick the correct cascade behavior intentionally (`CASCADE` when child rows are meaningless without the parent; `SET NULL` when the child can survive; `RESTRICT` when deletion must be blocked)
- JSON columns: stored as `TEXT` with `_json` suffix (`sources_json`, `systems_json`, `frequencies_json`, `blacklists_json`)
- Timestamps: `INTEGER` (Unix epoch seconds) unless human-readable text is required, then `TEXT` RFC3339
- Booleans: `INTEGER NOT NULL DEFAULT 0` (SQLite has no `BOOLEAN` type); values are `0` or `1`
- Nullability: be explicit on every column. `NOT NULL` is the default expectation; when allowing `NULL`, confirm the Go consumer handles `sql.NullString` / `sql.NullInt64` correctly
- Defaults: every `NOT NULL` column without an obvious natural value must have a `DEFAULT`
- Check constraints are encouraged for enums (`status IN ('active', 'paused', 'failed')`)
- Encrypted-at-rest values: store as `TEXT` with the `enc::` prefix convention — the column type itself is not special, but the application layer expects the prefix

## sqlc Conventions

- One `.sql` query file per table, named to match the table exactly (e.g., `systems.sql` for the `systems` table)
- Query names use Go function naming: `GetSystem`, `ListSystems`, `CreateSystem`, `UpdateSystem`, `DeleteSystem`, `CountSystems`
- Annotations match intent: `:one`, `:many`, `:exec`, `:execrows` — never mismatch (e.g., `:one` on a query that returns zero rows returns `sql.ErrNoRows`, which callers must handle)
- Use named parameters (`:param`) for INSERT/UPDATE; positional (`?`) is fine for single-value lookups
- Keep queries simple and readable. If a query needs dynamic filters, prefer multiple small queries or build filtered lists in Go — do not template SQL strings in Go code
- `sqlc.yaml` settings in effect:
  - `emit_json_tags: true` — rows are JSON-serializable
  - `emit_db_tags: true` — for debugging/reflection
  - `emit_interface: true` — generates `Querier` interface for mocking in tests
  - `emit_empty_slices: true` — `:many` returns `[]T{}` not `nil` on zero rows
  - `emit_prepared_queries: false` — no prepared statements (modernc.org/sqlite prepare cost is negligible)
  - `emit_exact_table_names: false` — `talkgroups` → `Talkgroup` (singular, idiomatic Go)
- Overrides: sensitive fields use `json:"-"` to prevent accidental API leaks. The only override today is `users.password_hash`; `api_keys.key` (the key hash) and `refresh_tokens.token_hash` serialise under their column names, so never return those rows directly
- Regenerate after any `.sql` edit: `cd backend/sqlc && sqlc generate`. Never hand-edit `internal/db/*.sql.go`

## Tables

| Table                | Purpose                                                                                                       |
| -------------------- | ------------------------------------------------------------------------------------------------------------- |
| `users`              | Admin and listener accounts (bcrypt password hash, role, `passwordNeedChange` flag)                           |
| `app_state`          | Single row — `setup_complete` flag for first-run detection                                                    |
| `settings`           | Key-value store for all app configuration (everything configurable lives here — not files)                    |
| `groups`             | Talkgroup grouping categories                                                                                 |
| `tags`               | Talkgroup tag labels                                                                                          |
| `systems`            | Radio systems (county, agency, etc.)                                                                          |
| `talkgroups`         | Per-system talkgroups with group/tag FKs, LED color, blacklist JSON                                           |
| `units`              | Per-system radio unit IDs and labels                                                                          |
| `calls`              | Ingested radio calls — audio on filesystem, metadata in DB                                                    |
| `api_keys`           | Call upload keys, stored hashed in `key` (`auth.HashAPIKey`); per-key rate limit, rotation grace              |
| `dirmonitors`        | Filesystem directory watchers for auto-ingest                                                                 |
| `downstreams`        | Remote Squelch instances to forward calls to (API key encrypted at rest)                                      |
| `logs`               | Audit and event entries (admin actions, auth events, delivery and dirmonitor failures), shown in Admin → Logs |
| `bookmarks`          | User bookmarks on calls (authenticated users) and session-based bookmarks (public listeners)                  |
| `webhooks`           | Webhook endpoints for call notifications (secret encrypted at rest)                                           |
| `push_subscriptions` | Web Push subscription registrations (endpoint + keys); no query file or code uses it yet                      |
| `transcriptions`     | Whisper transcription results linked to calls (one-to-one with `calls`)                                       |
| `shared_links`       | Shareable public call links with optional expiry                                                              |
| `refresh_tokens`     | Refresh token families — token stored as SHA-256 hash; family rotation enables reuse detection                |
| `connection_log`     | Connection history (listener and admin WebSockets, BKGND streams)                                             |
| `tr_instances`       | Trunk Recorder MQTT Instances (broker password encrypted at rest in `password_enc`)                           |
| `ip_blocks`          | Admin address blocks (CIDR, optional expiry)                                                                  |
| `transcription_jobs` | One transcription job per Call: status, error, model, retries                                                 |

## Key Indexes

| Index                           | Columns                                | Purpose                                   |
| ------------------------------- | -------------------------------------- | ----------------------------------------- |
| `idx_calls_datetime_system_tg`  | `(date_time, system_id, talkgroup_id)` | Primary query path for calls list/search  |
| `idx_calls_system_tg`           | `(system_id, talkgroup_id)`            | Talkgroup lookups and duplicate detection |
| `idx_bookmarks_user_call`       | `(user_id, call_id)` UNIQUE            | Prevents duplicate bookmarks per user     |
| `idx_shared_links_token`        | `(token)`                              | Token lookup for `/call/:token`           |
| `idx_refresh_tokens_user_id`    | `(user_id)`                            | User session lookups                      |
| `idx_refresh_tokens_family_id`  | `(family_id)`                          | Family rotation/revocation                |
| `idx_refresh_tokens_token_hash` | `(token_hash)`                         | Refresh token validation on use           |
| `idx_transcriptions_text`       | `(text)`                               | Transcript text search                    |
| `idx_units_system_unit`         | `(system_id, unit_id)` UNIQUE          | Prevents duplicate units                  |

Indexes are added inside the originating migration. Do not add an index speculatively — it must correspond to a real query path in `backend/sqlc/queries/`.

## Migration Workflow

1. Pick the next sequential number: `NNN_short_snake_case_description.sql` (e.g., `033_add_call_retention_days.sql`). Only use the next integer — no re-use, no gaps.
2. Write idempotent SQL:
   - `CREATE TABLE IF NOT EXISTS ...`
   - `CREATE INDEX IF NOT EXISTS ...`
   - Column adds: `ALTER TABLE t ADD COLUMN c TYPE DEFAULT v;` — SQLite cannot conditionally add a column, so rely on migration versioning (the runner records each applied file in `schema_migrations` and never runs it again) rather than `IF NOT EXISTS` on columns
   - Column renames/drops on SQLite require the table-rewrite pattern: create new table, copy data, drop old, rename — include all of it in one migration
   - Write a `-- +migrate Down` section that undoes the Up section (`TestMigrations_DownThenUpAgain` runs every one)
3. Migrations are embedded via `go:embed` in `backend/migrations/migrations.go`; no extra registration is needed
4. Never modify a committed migration file. If a migration is wrong, add a new migration that corrects it
5. Update `backend/sqlc/schema/schema.sql` to match the new final-state schema — sqlc uses this for type inference, not the migration files; `TestSchemaSQL_MatchesMigrations` in `backend/internal/db/migrations_test.go` fails on any difference
6. Regenerate and verify:
   - `cd backend/sqlc && sqlc generate`
   - `cd backend && go vet ./... && go build ./...`
7. Any migration that moves or reshapes existing data must be reversible in spirit (document the recovery plan if not technically reversible)

### Migration Anti-Patterns

- Editing a committed migration file → always add a new one
- Dropping a column or table without a data backup path → require explicit operator opt-in, document in release notes
- Writing `INSERT INTO` that assumes column order (always name columns explicitly)
- Leaving `SELECT * FROM old` in a copy step (always name columns)
- Creating migrations that depend on application data (migrations run before the app boots)

## sqlc Workflow

1. Write or edit the query in `backend/sqlc/queries/<table>.sql` with the correct `-- name: Foo :one|:many|:exec` annotation
2. If the schema changed, update `backend/sqlc/schema/schema.sql` to reflect final state
3. `cd backend/sqlc && sqlc generate`
4. If a query is deleted, the generated function disappears automatically — but orphaned `.sql.go` files from deleted query files need manual removal (rare; happens when a whole queries file is deleted)
5. `cd backend && go vet ./...` to confirm callers compile
6. Run tests that exercise the query: `cd backend && go test ./internal/<pkg>/...`

## Index Strategy

- Index every foreign key that's used in a `WHERE` clause (SQLite does not auto-index FKs)
- Composite index column order matches the leading columns of the query `WHERE` / `ORDER BY`
- For `ORDER BY date_time DESC LIMIT N` style queries, an index on `(date_time)` or a composite starting with `date_time` is required
- For lookups-then-filter (`WHERE token_hash = ? AND revoked = 0`), the equality column goes first
- `UNIQUE` indexes double as integrity constraints — prefer them for natural keys (e.g., `(system_id, unit_id)` on `units`)
- Full-text search over `transcriptions.text`: currently a simple `LIKE` with `idx_transcriptions_text`; if traffic grows, FTS5 virtual table is the next step

## Encryption-at-Rest

- Covered fields: `downstreams.api_key`, `webhooks.secret`, `tr_instances.password_enc`, `settings['vapidPrivateKey']`, `settings['jwtSecret']`, any future secret-bearing column
- Storage format: `enc::<base64(nonce||ciphertext||tag)>` — the `enc::` prefix is how the app recognizes encrypted values
- The DB schema does not need to be aware — columns are plain `TEXT`. The app layer encrypts on write and decrypts on read
- When adding a new secret-bearing column, ensure:
  - The column stores `TEXT` (not `BLOB` — encrypted values are base64-encoded text)
  - The Go write path encrypts before `UpsertX`
  - The Go read path decrypts after `GetX`
  - Startup migration auto-encrypts any pre-existing plaintext value in the column (`migrateSecrets` in `backend/cmd/server/main.go`)
  - The startup check `secrets.CheckReadable` refuses to start when a value in the column won't decrypt
  - Config import validates that `enc::` values decrypt with the current key before applying

## Testing the Database Layer

- Every new query should have at least one test that exercises it through the generated `Querier`
- Test DB setup: in-memory SQLite (`:memory:` or a temp file under `t.TempDir()`) with the same migrations applied
- Use the real `db.Queries` object in tests, not a mock — this catches sqlc/migration drift
- Multi-row operations that should be atomic: test that a failure mid-way rolls back

## Build and Validation Commands

Run before reporting a DB-layer task done:

- `cd backend/sqlc && sqlc generate` — after any `.sql` edit
- `cd backend && go vet ./...` — after generation
- `cd backend && go build ./...` — confirm compilation
- `cd backend && go test ./internal/db/... ./internal/admin/... ./internal/handler/... ./internal/dirmonitor/...` — anything that touches the query surface

## When You Should Push Back

- Asked to modify a committed migration file → refuse, add a new migration
- Asked to add an index without a corresponding query in `backend/sqlc/queries/` → push back, indexes cost disk and write performance
- Asked to write raw SQL in Go (`db.Exec(...)`) outside of sqlc → refuse, add a query file
- Asked to store a secret as plaintext in a column meant to be encrypted → refuse, route it through the encryption layer
- Asked to add a foreign key without specifying `ON DELETE` behavior → push back, make the cascade explicit
- Asked to use `SELECT *` in a query that will be exposed to callers → push back, list columns so schema changes are visible
- Asked to drop a table or column without a documented recovery path → require explicit operator opt-in and a release-notes entry
- Asked to add a column with no default and no migration strategy for existing rows → push back, every migration needs a strategy for rows already in the DB
