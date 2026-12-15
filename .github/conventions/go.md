# Go backend conventions

**Applies to:** `backend/**` — Gin handlers, sqlc queries, the WebSocket hub, audio pipeline, dirmonitor, downstream, auth, middleware, and Go tests.

Part of the conventions set — see [CONVENTIONS.md](../CONVENTIONS.md) for the
shared rules and [PROJECT_LAYOUT.md](../PROJECT_LAYOUT.md) for structure.

## Working in this area

- Read before writing: for any non-trivial change, read the handler/package you're modifying and any callers, and Grep the symbols you'll touch. Prefer the Grep and Glob tools over shell search.
- Implement the requested change directly. Do not ask clarifying questions for ambiguities you can resolve yourself — state your assumption and proceed.
- Use `sqlc generate` after editing `backend/sqlc/queries/*.sql`. Use `go vet ./...` and `go build ./...` to validate changes before reporting done. If `docs/` is missing, generate it: `make build`, or the `swag init` line from `backend/Makefile` (a stub won't do: `internal/handler/routes` uses `docs.SwaggerInfo`).
- Add or update tests alongside code changes. Do not defer tests unless the user explicitly says so.
- Keep output focused: a short summary of what changed, the files touched as clickable links, and any follow-ups. Skip restating the plan or the diff.
- Follow the conventions below exactly — e.g., `log/slog` only, sqlc only, no panics in handlers. These are not guidelines; they are hard constraints.

## Tech Stack

- Go 1.27
- Gin HTTP framework
- modernc.org/sqlite (pure Go SQLite driver, no CGO)
- sqlc for type-safe query generation
- github.com/coder/websocket for WebSocket hub (compression disabled on purpose: context takeover broke iOS Safari)
- golang-jwt/jwt v5 for JWT auth
- golang.org/x/crypto/bcrypt for password hashing
- Squelch's own migration runner in `internal/db/open.go` (docs/adr/0012); migrations embedded via `go:embed`
- kardianos/service for system service (daemon) support
- log/slog for structured logging (no `log.Println` — use `slog.Info/Warn/Error` with key-value pairs)
- go:embed for embedding frontend dist/ into the binary
- FFmpeg invoked as an external subprocess for audio conversion (bounded worker pool)
- go-whisper HTTP API sidecar for speech-to-text transcription (whisper.cpp, CPU or GPU); supports diarization via tinydiarize model
- swaggo/swag for OpenAPI/Swagger generation (`swag init` runs as part of `make build`)

## Conventions

### General

- All packages use lowercase names matching their directory name
- Return `(T, error)` from all functions that can fail — never panic in handlers
- Wrap errors with context: `fmt.Errorf("doing X: %w", err)`. Use `errors.Is`/`errors.As` at the call site, not string comparison
- Use sentinel errors (`var ErrNotFound = errors.New(...)`) for conditions callers need to distinguish
- Use `context.Context` as the first parameter of any function that does I/O, and propagate it to every downstream call
- No global mutable state outside explicitly locked structures or `sync.Once` initialization

### Logging

- Use `log/slog` for all logging — structured key-value pairs, never `fmt.Println`, `log.Println`, or `log.Printf`
- Use stable field names: `user_id`, `request_id`, `call_id`, `system_id`, `talkgroup_id`, `error`
- Never log admin passwords, JWT tokens, API keys, refresh tokens, or decrypted secrets
- `RequestID` middleware puts a UUID v4 in the Gin context (`requestID`) and the `X-Request-ID` response header; the `Logger` middleware writes it as `request_id` on each request's log line. It is not in the slog context, so a handler that wants it on its own log lines reads it from the Gin context

### HTTP / Gin handlers

- Handlers write JSON with typed response structs (preferred) or `c.JSON(status, gin.H{...})` — never naked strings
- Handlers live in feature packages under `internal/handler/<feature>/`. Request body and response types live in the same file as the handler; if reused across handler packages, move them to `internal/handler/shared/`. Swagger-only mirrors of the db row types live in `internal/handler/shared/dto.go`
- Validate input early; return `400` with a clear error message on bad input
- Use `c.AbortWithStatusJSON(status, gin.H{"error": "..."})` to terminate the request cleanly; `return` immediately after. A v1-only handler writes `shared.WriteAPIError` with a `shared.Code*` constant instead
- All routes are registered in `internal/handler/routes/routes.go` — keep route declarations grouped by feature and middleware
- Every public endpoint must have swaggo annotations (`// @Summary`, `// @Tags`, `// @Router`, `// @Success`, `// @Failure`, `// @Security`)
- API keys are validated by `APIKeyAuth`: on legacy routes from the `X-API-Key` header, then `?key=`, then a multipart `key` field; on `/api/v1` only from `Authorization: Bearer`
- JWT tokens are validated in `internal/middleware/auth.go` (`JWTAuth` + `RequireAdmin`)

### Database / sqlc

- All database queries go through sqlc-generated interfaces in `internal/db` — never hand-written `db.Exec` or `db.Query`
- One `.sql` query file per table under `backend/sqlc/queries/`, named to match the table
- After editing any `.sql` query file: `cd backend/sqlc && sqlc generate`. After editing migrations: add a new file, do not rewrite historical ones
- SQLite connection opens with WAL mode: `PRAGMA journal_mode=WAL; PRAGMA busy_timeout=5000; PRAGMA foreign_keys=ON`
- Multi-row mutations that must be atomic: wrap in `db.BeginTx` / `tx.Commit()` / `defer tx.Rollback()`
- Timestamps: `INTEGER` (Unix epoch seconds) unless human-readable is required, then `TEXT` RFC3339
- JSON columns use the `_json` suffix and store as `TEXT`

### Concurrency

- Every goroutine has a documented lifecycle: bound to a `ctx`, terminated on cancel, or joined by a `sync.WaitGroup`
- Long-lived loops use `select { case <-ctx.Done(): return; ... }` — never bare `for { ... }`
- All broadcasts from the WS hub are non-blocking (`select` with `default` drop) — a slow client cannot stall others
- File handles and HTTP response bodies: always `defer f.Close()` / `defer resp.Body.Close()` right after the error check
- DB rows are iterated to completion or closed; sqlc-generated `:many` queries already handle this

### External processes and HTTP clients

- FFmpeg: build args as a `[]string` slice, pass to `exec.CommandContext(ctx, bin, args...)` — never `sh -c` or shell interpolation
- go-whisper: use `safehttp.Client` with a configured timeout; send/receive typed JSON structs
- Downstream push, webhooks and every other outbound request: `safehttp.Client`, which blocks redirects (SSRF defense); requests honor `ctx`
- Any long-running external call must have a per-call timeout, not just a global client timeout

### Config and secrets

- Precedence: CLI flag > environment variable > JSON config file > default — documented in `internal/config`
- Application config (talkgroups, systems, api keys, etc.) lives in the `settings` table, not files
- Encryption key (`SQUELCH_ENCRYPTION_KEY` or `--encryption-key`) is required when `enc::` values exist in the DB; startup fails fast on missing/wrong key
- Never log decrypted secret values; never return decrypted secrets from API responses unless the route is explicitly for export/reveal and authorized

### Testing

- Write table-driven tests in `_test.go` files alongside implementation files
- API tests use `net/http/httptest` + in-memory SQLite — see `.github/conventions/testing.md` for the full matrix
- Use `t.TempDir()` for any filesystem work; never touch the developer's real DB or audio dir
- Tests must not leave goroutines running past completion; cancel contexts and join before returning

### Dependencies

- Do not add new modules without clear justification. Prefer stdlib or existing deps
- After adding or removing an import: `go mod tidy` to keep `go.sum` clean
- Check licence compatibility for any new dependency (MIT / Apache-2.0 / BSD are fine; AGPL is not)

## File Layout

```
backend/
  cmd/server/                ← main.go: config loading; startup*.go and services*.go: server startup (`buildRouter` adds `gin.Recovery()`); listen.go: graceful shutdown
  cmd/migrate/main.go        ← standalone migration runner (`migrate up`)
  cmd/rekey/main.go          ← `squelch-rekey`, re-encrypts `enc::` values under the current key derivation
  docs/                      ← swaggo-generated OpenAPI artifacts (written by `swag init` in `make build`; gitignored)
  internal/handler/          ← Gin HTTP handlers, one package per feature
    routes/routes.go         ← all route registration and middleware wiring
    setup/                   ← first-run setup flow
    auth/                    ← login / refresh / logout, password change, preferences
    calls/                   ← call upload (legacy + v1), search, audio, transcript
    share/                   ← shareable call links
    bookmarks/               ← per-user call bookmarks
    stream/                  ← the BKGND audio stream over HTTP
    health/                  ← /api/v1/health (+ legacy /api/health alias)
    admin/                   ← the admin REST endpoints the WebSocket can't carry: CSV imports, RadioReference CSV preview, transcription status, legacy usage, Trunk Recorder Instances
    shared/                  ← types and helpers both surfaces use; dto.go holds the Swagger model types
  internal/admin/            ← admin business logic shared by HTTP and the admin WebSocket (config export in exports.go, restore in imports.go)
  internal/ws/               ← WebSocket hub + listener client + admin client + protocol messages
    hub.go                   ← broadcast, client registry
    client.go                ← the Client: its state, non-blocking sends, serve
    handshake.go             ← the four upgrade routes, capacity checks, first-message auth
    pumps.go                 ← read loop (both framings) and write loop (pings, account re-check)
    welcome.go               ← the welcome and grant-scoped config frames
    live_ops.go              ← admin ops on live state (activity, logs)
    messages.go              ← legacy array-framed messages
    messages_v1.go           ← v1 JSON-object frames with a `type` field
    admin_router.go          ← maps admin WS op names to `internal/admin` methods, and answers requests
  internal/db/               ← sqlc-generated (do not edit manually); plus open.go (connection + migration runner)
  internal/audio/            ← FFmpeg pipeline, duplicate detection, bounded worker pool, Whisper transcriber, pruner
  internal/dirmonitor/       ← fsnotify watcher + per-recorder parsers (trunk-recorder, SDRTrunk, etc.)
  internal/downstream/       ← call push to remote Squelch instances
  internal/webhook/          ← webhook delivery (generic signed JSON or Discord)
  internal/stream/           ← the server-side BKGND audio stream
  internal/trmqtt/           ← Trunk Recorder status over MQTT
  internal/secrets/          ← start-up check that every `enc::` secret decrypts
  internal/safehttp/         ← hardened outbound HTTP client
  internal/auth/             ← JWT + bcrypt + rate limiter + TokenTracker (max 20 per user, `MaxRefreshFamilies`) + refresh-token helpers + auth cookies + grants + AES-256-GCM encryption-at-rest (crypto.go)
  internal/seed/             ← DB seed on every start (app_state, settings, groups, tags)
  internal/logging/          ← slog handler configuration
  internal/cli/              ← remote CLI subcommands (`squelch login`, `config-get`, `user-add`, ...)
  internal/config/           ← server startup config (flags, env vars, JSON file, encryption key, help text)
  internal/static/           ← embedded frontend assets (go:embed)
  internal/middleware/       ← Gin middleware (JWTAuth, RequireAdmin, APIKeyAuth, RateLimit, RateLimitByIP, MaxBodySize, IPBlock, RequestID, Logger, CORS, Deprecated, V1ErrorEnvelope)
  migrations/                ← numbered .sql files (embedded via go:embed)
  sqlc/queries/              ← .sql query files (source of truth for internal/db)
  sqlc/schema/schema.sql     ← hand-kept final-state schema for sqlc type inference
```

## Build and Validation Commands

Before reporting a task done, run the validation loop:

- `cd backend && go vet ./...` — catches most obvious issues
- `cd backend && go build ./...` — compiles the whole tree
- `cd backend && go test ./...` — when touching tested code paths
- `cd backend/sqlc && sqlc generate` — after any `.sql` query file edit
- `make build` (or the `swag init` line from `backend/Makefile`) — after adding or changing swaggo annotations on a handler
- If `backend/docs/` is missing (gopls import error), generate it the same way; `scripts/checks/go.sh` also generates it when `backend/docs/docs.go` is missing

## Swagger / OpenAPI

- Every public `/api/*` endpoint must have swaggo annotations
- There is no `make swag` target: `swag init` runs as part of `make build` (`backend/Makefile`) and regenerates `backend/docs/`
- Warnings about `mProfCycleWrap` from swag are upstream Go artifacts; harmless
- `backend/docs/` (`docs.go`, `swagger.json`, `swagger.yaml`) is generated and gitignored; the annotations in the handler source are the only tracked copy. `internal/handler/routes` imports the package and serves the Swagger UI from it

## Migration Workflow

1. Pick the next sequential number: `NNN_short_snake_case_description.sql` (e.g., `036_add_call_retention_days.sql`)
2. Write idempotent SQL: `CREATE TABLE IF NOT EXISTS`, `CREATE INDEX IF NOT EXISTS`, `ALTER TABLE ... ADD COLUMN` guarded by sqlite feature checks if needed. Each file has a `-- +migrate Up` and a `-- +migrate Down` section; the runner in `internal/db/open.go` applies only Up and records the file in `schema_migrations`
3. Migrations are embedded via `go:embed` in `backend/migrations/migrations.go`; no extra registration needed
4. Never modify a committed migration file; add a new one to correct or extend
5. Update `backend/sqlc/schema/schema.sql` to match the new final-state schema so sqlc type inference stays correct (`TestSchemaSQL_MatchesMigrations` checks it)
6. Run `sqlc generate` and `go build ./...` to verify

## Key Behaviours

- First run: `app_state.setup_complete = 0` → `/api/setup/status` returns `{needsSetup: true}`; setup creates the initial admin user and marks setup complete
- RBAC: two roles (`admin`, `listener`); JWT payload includes `userId`, `username`, `role`, `jti` (UUID v4); `RequireAdmin` middleware on admin-only routes
- Max 20 active tokens per user (`auth.MaxRefreshFamilies`) enforced by in-memory `TokenTracker`; oldest token denied on the 21st; revoked tokens checked in `JWTAuth` middleware
- Login rate limit (in-memory, per IP): by default 3 failed attempts → 10-minute lockout; the `loginMaxFailures` and `loginLockoutMinutes` settings override both (`admin.ApplyLoginLimits`)
- Refresh tokens: 30-day expiry, family-based rotation (reuse detection revokes entire family), stored as SHA-256 hashed values, delivered in httpOnly/Secure/SameSite=Lax cookies, hourly cleanup goroutine purges expired tokens
- Duplicate detection (`audio.IsDuplicate`, window from the `duplicateDetectionTimeFrame` ms setting; 0 turns it off): a Call is a duplicate if one exists with the same system, talkgroup and timestamp, or any Call on that system and talkgroup lies within ± the window (at least 1 s)
- Call pruning: background goroutine on 1-hour ticker deletes calls older than `pruneDays` in batches of 500; skips calls with bookmarks or shared links
- Audio conversion: 4 modes (0=disabled, 1=enabled, 2=enabled+`acompressor`, 3=enabled+`loudnorm`); the codec comes from the `audioEncodingPreset` setting (AAC-LC, HE-AAC or MP3). Args: `ffmpeg -y -i <input> <preset codec args> [-af acompressor|loudnorm] <output>`; AAC presets write `.m4a` with `-movflags +faststart -f ipod`, MP3 presets write `.mp3`; jobs run through a bounded worker pool (`runtime.NumCPU()` workers)
- Transcription: after the Call is stored, submit it for go-whisper HTTP transcription if `transcriptionEnabled` is true; `TranscriberManager.Reload` starts a pool of 2 workers; broadcast the transcript (`call.transcript` on v1, `TRN` on legacy) on completion
- Directory monitor: fsnotify watches configured directories; per-recorder parsers (trunk-recorder JSON sidecar, SDRTrunk filename mask, etc.); delete-after-ingest only after validating the file is inside the watched dir
- Downstream pusher: fan-out — one goroutine per active downstream with buffered channel (1000 events); grant filtering via `systems_json`; multipart POST to remote `/api/call-upload` with `X-API-Key` header; exponential backoff retry (1s→30s cap, max 5, jitter); HTTP client disables redirects (SSRF); audio path traversal check; `Reload` triggered by admin CRUD; graceful `Stop` on shutdown
- Webhook delivery: after call ingest, match webhooks by their `systems_json` system/talkgroup grants; one worker goroutine per active webhook; generic (JSON + HMAC-SHA256) or Discord (embed); up to 3 attempts with backoff
- WS frames on `/api/v1/ws/listener` and `/api/v1/ws/admin` are JSON objects with a `type` field (`messages_v1.go`); the deprecated `/ws`, `/api/ws` and `/api/admin/ws` use `[command, payload]` arrays (`messages.go`). `call.new`/`CAL` carry metadata only; clients fetch the audio over HTTP
- WS compression: disabled (`websocket.CompressionDisabled` in `ws/handshake.go`) — context takeover broke iOS Safari
- WS listener auth: the first text frame carries a JWT (listener or admin role) within 10 s, or none when the `publicAccess` setting is enabled; admin WS always requires JWT with admin role
- Public access mode: when `publicAccess` setting is `true`, WS listeners connect without auth and receive all systems/TGs; admin routes are never public
- Admin WS protocol: v1 `admin.request` (client→server) / `admin.response` (server→client, keyed by request id) / `admin.event` (server-initiated); legacy `ADM_REQ` / `ADM_RES` / `ADM_EVT`. `ws/admin_router.go` dispatches each op into `internal/admin`
- LSC broadcasts are debounced (max once per 3 seconds)
- Health check: `GET /api/v1/health` returns `{status: "ok", version: "..."}` — no auth required (legacy `/api/health` alias still served, with deprecation headers)
- Graceful shutdown: root context from `signal.NotifyContext` (SIGINT/SIGTERM), passed to every long-lived goroutine so they stop when it is cancelled; `srv.Shutdown` (10 s timeout) drains HTTP and the TLS server; then the downstream service and the Trunk Recorder manager stop
- Per-API-key rate limiting on call upload (default 60/min)
- RadioReference integration: the admin imports a RadioReference talkgroup CSV through the import wizard (`admin.ParseTalkgroupCSV`, then `admin.ImportTalkgroups`, docs/adr/0018); `handler/admin/radioreference` still serves its API-only preview endpoint (no online lookups, no RR credentials)
- Config export/restore (`admin/exports.go`, `admin/imports.go`, over the admin WebSocket): export settings, users, groups, tags, systems, talkgroups, units, api keys, dirmonitors, downstreams, webhooks and Trunk Recorder Instances as JSON; restore (merge or replace) validates structure, refuses `enc::` values the current key can't decrypt, snapshots the live config, and applies in one transaction
- Secrets encryption at rest: AES-256-GCM with HKDF-SHA256 key derivation from passphrase; encrypted values prefixed with `enc::`; covers downstream API keys, webhook secrets, Trunk Recorder Instance broker passwords and the sensitive settings (`admin.SensitiveSettingKeys`, today `jwtSecret`); at startup `secrets.CheckReadable` fails fast on a missing/wrong key and `migrateSecrets` (`cmd/server/secrets.go`) encrypts plaintext sensitive settings, downstream API keys, Instance passwords and webhook secrets; config restore validates encrypted values can be decrypted before applying

## When You Should Push Back

- Asked to add a new dependency for something stdlib covers → suggest the stdlib approach first
- Asked to add a raw SQL query in a handler → refuse, add a sqlc query instead
- Asked to `panic()` in any non-startup code → refuse, return an error
- Asked to log a token, password, or decrypted secret → refuse, log an identifier or hash instead
- Asked to rewrite a committed migration → refuse, add a new migration
- Asked to catch an error silently → push back, at minimum log it with context
- Asked to do `exec.Command("sh", "-c", userInput)` or any shell interpolation → refuse, build arg slice
