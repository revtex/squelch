# backend/internal

## Purpose

Every package the three programs use; nothing outside the module can import them. This folder owns the small packages directly: the `config` component (`config`, `cli`), most of `support` (`logging`, `safehttp`, `delivery`, `geoip`, `seed`, `static`), `connections`, `ipblock`, and `forwarding` (`downstream`, `webhook`). The larger packages have their own AGENTS.md.

## Ownership

- `cli/cli.go`: the remote CLI subcommands `squelch login`, `logout`, `change-password`, `config-get`, `config-set`, `user-add` and `user-remove`. They call a running server's HTTP API (`--server` or `SQUELCH_SERVER`, default `config.DefaultServerURL`: `http://localhost:3022`, or `:3023` in a test run; cleaned to scheme, host and path) and keep the JWT in `~/.squelch-token` (mode `0600`; inside the test folder in a test run). `Run` returns false when the arguments name no subcommand.
- `config/config.go`: the server's start-up `Config`: flags, `SQUELCH_*` environment variables, the JSON config file (`squelch.json`) and defaults, in that precedence (`Load`). Also `Version` (set by the link flag), `SaveJSON` (`0600`, never the encryption key), `ResolveEncryptionKey` (reads `--encryption-key-file`), `ValidateJSONFile` (refuses a file with the old `encryption_key` field), the trusted proxy and trusted address lists, `ParsePrefix`, and the usage and `help <topic>` text.
- `config/testrun.go`: the test-run switch `SQUELCH_CONFIG_DIR` (`TestDir` is its only reader; empty or relative counts as unset): `TestPath` for defaults inside the test folder, `DefaultListen` (`127.0.0.1:3023` in a test run) and `DefaultServerURL` for the CLI, the folder created at `Load`, and `RefuseInTestRun`, which `cmd/server` calls first to refuse `setup`, `upgrade` and `--service`.
- `config/platform.go`: per-OS default paths for `setup` (config file, database, recordings, binary) and `BinaryExtension`.
- `connections/registry.go`: `Registry`, the admin's live view of every connection (listener and admin WebSockets, BKGND streams): `Add`, `Remove`, `List`, `Close`, `CloseWhere`, plus change and observer hooks and a country lookup.
- `connections/client.go`: `Client` (resolved IP, socket peer, User-Agent capped at 512 bytes) carried in the request context (`WithClient`, `ClientFrom`, `ClientFromRequest`).
- `connections/history.go`: `History`, the `Observer` that writes connections to `connection_log` through a bounded queue (drops when full), closes rows a previous run left open, and prunes past `connectionHistoryDays` (0 turns it off).
- `delivery/tracker.go`: `Tracker`, per-target delivery results for Downstreams and Webhooks: the last outcome, the last success, and counts over the last day, with a `Persister` callback for storing them.
- `downstream/pusher.go`: `Service`, which forwards accepted Calls to each active Downstream. One goroutine and a 1000-event buffer per Downstream, filtered by its system grants. It sends a multipart POST to `<url>/api/call-upload` with `X-API-Key`, with up to 5 retries and backoff, through `safehttp.Client`, reading at most 64 KiB of each response (`maxDrain`). Also `CallEvent` (the accepted-Call event both forwarding services take), `Reload`, `Test`, `Stats`.
- `geoip/geoip.go`: `DB`, country lookup from an operator-supplied MMDB file (DB-IP or GeoLite2), reloaded when the file is replaced; `IsLocal`; the credit line each vendor requires. `geoip/geoiptest/geoiptest.go`: builds small MMDB files for tests; import it only from tests.
- `ipblock/ipblock.go`: `Matcher`, the admin's address blocks (loaded from `ip_blocks`, swept when expired) and the trusted list from `--trusted-addresses`, which can never be blocked; `Refuse` answers a request and warns once a minute per block.
- `ipblock/guard.go`: `Check`, which turns what an admin typed into a block or a `GuardError`: not an address, host bits set, wider than the minimum prefix, loopback, or overlapping a trusted address.
- `logging/logging.go`: the slog set-up. A tee handler writes to stdout (text in development, JSON otherwise), the log file beside the database, and a 10,000-entry ring buffer that the admin's log page queries (`QueryEntries`, `CountEntries`). `LoadHistoricalLogs` refills the buffer from the file at start-up, and `SetLevel` changes the level while running.
- `safehttp/safehttp.go`: `Client(timeout)`, the outbound HTTP client: redirects not followed, timeouts always set, and with `SQUELCH_BLOCK_INTERNAL_HTTP=1` private, loopback, link-local, multicast and unspecified targets refused at dial time (so DNS rebinding can't get past it). It does not cap response bodies; callers do.
- `seed/seed.go`: `Seed`, run on every start in one transaction with `INSERT OR IGNORE`: the `app_state` row and the default settings every time, the default groups and tags only until `LabelsSeededKey` is recorded. `seed/seed_test.go`: a new database is filled, a deleted default group stays deleted, a missing setting is added, and migration 035 protects an existing install.
- `static/static.go`: `DistFS`, the built frontend embedded with `//go:embed all:dist`. `static/dist/` holds only `.gitkeep` in git; the root `make build` copies `frontend/dist` into it.
- `webhook/sender.go`: `Service`, which sends each accepted Call to every active Webhook whose filter matches it: Squelch's JSON payload signed with `X-Squelch-Signature` (HMAC-SHA256, `Sign`) when a secret is set, or a Discord embed. Up to 3 attempts, through `safehttp.Client`. Also `Payload`, `SamplePayload`, `Test`, `Stats`.
- `*_test.go` beside each file: that package's tests. `cli` and `static` have none; `logging` has one.
- The other folders here have their own AGENTS.md (Child DOX Index).

## Local Contracts

- Imports follow the Components table in `docs/architecture.md`. `config` (with `cli`) and the `support` packages import nothing from the project. `connections` uses only `db`. `ipblock` uses `config` and `db`. `downstream` and `webhook` use `audio`, `auth`, `db` and `support`, and `webhook` takes `downstream.CallEvent`.
- Every outbound HTTP request from the server goes through `safehttp.Client` (`CONVENTIONS.md` Security Rule 14). Private addresses are allowed unless `SQUELCH_BLOCK_INTERNAL_HTTP` is set, because Squelch is self-hosted. A caller that reads a response body limits it (`io.LimitReader`).
- Downstream API keys and Webhook secrets may be stored as `enc::` values. `downstream` and `webhook` decrypt them only to send, never log them, and fail the delivery when a value is encrypted and no key is set (Security Rules 5 and 12).
- Webhook payloads are signed with HMAC-SHA256 (Security Rule 10). `downstream` sends only audio inside the recordings folder (`filepath.Rel` check, Security Rule 6).
- The encryption key comes from a flag, a key file or the environment, never the JSON config file. `SaveJSON` leaves it out, and `ValidateJSONFile` refuses a file that has it.
- Trusted addresses and trusted proxies are server configuration (`config`), not database rows, so an admin account can't change them (docs/adr/0008). Country lookup reads a local file only and sends no address anywhere (docs/adr/0009).
- `seed` never changes an existing row. It puts back a missing default setting on every start, but inserts default groups and tags once per database (`LabelsSeededKey`; migration 035 marks databases from before it), so an admin's deletions stick.

## Work Guidance

- Go rules: `.github/conventions/go.md`. Where a package goes and when to add one: `.github/PROJECT_LAYOUT.md` §2.1 and §2.2. A new package also gets a row (or a path in a row) in the Components table.
- Logic that both HTTP and WebSocket need goes in `internal/admin`, not in a transport.
- A new start-up setting goes in `config`: flag, `SQUELCH_*` variable, JSON field where it belongs, and help text.
- A new default setting goes in `seed`; its `INSERT OR IGNORE` also adds it to existing installs on their next start.

## Verification

- `cd backend && go test ./internal/...`
- One package: `cd backend && go test ./internal/<pkg>/...`
- `scripts/check.sh` for everything.

## Child DOX Index

| Path | What it covers |
| --- | --- |
| [db/AGENTS.md](db/AGENTS.md) | Opening SQLite, the migration runner, the sqlc-generated queries |
| [secrets/AGENTS.md](secrets/AGENTS.md) | The start-up check that every `enc::` secret still decrypts |
| [admin/AGENTS.md](admin/AGENTS.md) | Admin business logic shared by the HTTP and WebSocket transports |
| [audio/AGENTS.md](audio/AGENTS.md) | FFmpeg conversion, duplicate detection, transcription |
| [auth/AGENTS.md](auth/AGENTS.md) | Passwords, JWTs, refresh-token families, the `enc::` cipher |
| [stream/AGENTS.md](stream/AGENTS.md) | The server-side BKGND audio stream |
| [trmqtt/AGENTS.md](trmqtt/AGENTS.md) | Trunk Recorder status over MQTT |
| [handler/AGENTS.md](handler/AGENTS.md) | The HTTP handlers of both API surfaces and the route wiring, all subfolders included |
| [middleware/AGENTS.md](middleware/AGENTS.md) | Gin middleware: authentication, rate limits, IP blocks, deprecation, the v1 error envelope |
| [ws/AGENTS.md](ws/AGENTS.md) | The WebSocket hub and both channels' protocols |
| [dirmonitor/AGENTS.md](dirmonitor/AGENTS.md) | Dirmonitors and their status leaf package (`dirmonitor/status/`) |
| [ingest/AGENTS.md](ingest/AGENTS.md) | Turning a recording into a Call, shared by the upload endpoints and the dirmonitors |
