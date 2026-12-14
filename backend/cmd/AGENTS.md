# backend/cmd

## Purpose

The three programs. `server/` is the `server` component (the `squelch` binary); `migrate/` and `rekey/` are the `tools` component (the `migrate` and `squelch-rekey` binaries).

## Ownership

- `server/main.go`: the `squelch` program's entry point.
  - Package comment: the top-level Swagger annotations (`@title`, `@BasePath /api`, the `BearerAuth`, `APIKeyAuth` and `BearerAPIKey` schemes); `swag init -g main.go` reads them here.
  - `main`: `handleStartCommands` (refuses system changes in a test run, then `localCommand`: `help`, `setup`, `upgrade`, `config validate`, `service doctor`), `loadConfig` (`config.Load`, `--version`, `--config-save`), the remote CLI (`cli.Run`), then `runService`: kardianos service control (`--service`) or the service run.
  - `program`: the kardianos `service.Interface`. `Start` runs `program.run` (in `startup.go`), which exits 1 when it fails to start or a listener fails. kardianos calls `Stop` on SIGINT, SIGTERM or a service stop and returns from `Run` as soon as `Stop` returns, so `Stop` closes `stopping` and waits for `done` (at most `stopWait`, 30 s): returning earlier ends the process before the graceful shutdown.
- `server/startup.go`: `program.run`, the start-up order, as named steps on `server`, which collects what the routes need in a `routes.Deps`. Timezone, logging (log file beside the database), `db.Open` (applies migrations), `seed.Seed`, `--admin-password` reset, encryption key, `announce`, `checkSecrets`, `loadIPBlocks`, `buildRouter`; then `runUntilStopped`: the signal context (also cancelled by `Stop`, through `stopOn`), the services, `newForwarding`, `serve` and `shutdown`; it returns the listener error that ended it, if any. Steps that call code making its own context (`newForwarding`, `enableTranscription`) run from `runUntilStopped`, which takes no context, so contextcheck stays quiet.
- `server/banner.go`: `announce`: probes FFmpeg and libfdk_aac, applies the stored log level, reads the settings the banner shows (`bootSettings`), and prints the banner (`printStartupBanner`).
- `server/startup_security.go`: `checkSecrets` (`secrets.CheckReadable`, `migrateSecrets`, the JWT signing secret), `loadIPBlocks` (trusted addresses, IP blocks, the optional GeoIP file), `buildRouter` (Gin, multipart limit, trusted proxies), and `jwtSecretStore`.
- `server/services.go`: the services in start order: login limits, FFmpeg pool and processor, the transcription manager (`enableTranscription` reloads it from settings), call pruner, connection history and the hourly cleanup (`every`), the Downstream and Webhook services, the WS hub and connection registry, and the BKGND stream; `startServices` registers the routes last.
- `server/services_after_hub.go`: the services that report to the hub: audit and job-history pruning, transcription recovery, folder monitors, and Trunk Recorder MQTT (`relayTREvents`).
- `server/listen.go`: `serve` (the HTTP server, or an HTTPS redirect when SSL is set, and the TLS or Let's Encrypt server), `httpsURL` (the redirect target: same host name, the HTTPS port), the start-up log line, and `shutdown`.
- `server/transcription.go`: `consumeTranscriptionResults` (stores each result and broadcasts TRN to the clients allowed to hear the call) and `callFanout` (every accepted Call goes to both forwarding services).
- `server/setup.go`, `server/upgrade.go`, `server/service.go`, `server/binary.go`: the local commands. `setup` (flags or `--interactive`, directories, config file, binary, service install and start), `upgrade` (stop, copy, restart) and `config validate`; the service definition, `serviceState`, `service doctor` and `serviceArguments` (drops one-off flags from the saved service command line); and the binary copy through a temporary file.
- `server/secrets.go`: `migrateSecrets`. With an encryption key set, it encrypts plaintext sensitive settings (`admin.SensitiveSettingKeys`), Downstream API keys, Instance passwords and Webhook secrets in one transaction, and fails on a stored value the key can't decrypt. With no key, it fails when any of them is encrypted, and otherwise warns.
- `server/admin_reset.go`: `resetAdminPassword` for `--admin-password` / `SQUELCH_ADMIN_PASSWORD`. It sets the first Admin's password (8 to 128 characters), revokes their refresh tokens and JWTs, and logs a warning to remove the flag.
- `server/main_test.go`, `server/localcommand_test.go`, `server/lifecycle_test.go`, `server/admin_reset_test.go`, `server/migratesecrets_test.go`: tests for `setup`, `upgrade`, `config validate`, `serviceArguments`, which arguments are local commands, the HTTPS redirect target, `stopOn`, the password reset, and `migrateSecrets` on Instance passwords, Webhook secrets, Downstream labels and settings.
- `migrate/main.go`: `migrate up` opens the database with `db.Open`, which applies every pending migration. `down` is refused. The database path comes from `config.Load`, as for the server.
- `rekey/main.go`: `squelch-rekey` (docs/adr/0006). It re-encrypts `enc::` values written under the pre-v3.0.0 key derivation.
  - Inputs: `-db`, `-key` or `-key-file` (or `SQUELCH_DB_FILE`, `SQUELCH_ENCRYPTION_KEY`, `SQUELCH_ENCRYPTION_KEY_FILE`), `-apply`, `-backup`, `-no-backup`.
  - It opens the file directly (no migrations), runs `PRAGMA integrity_check`, scans every text column of every table for `enc::` values, and classifies each one: current scheme, old scheme, or neither (abort, naming `table.column rowid`).
  - Without `-apply` it reports and exits. With it, it backs up with `VACUUM INTO` and rewrites every value in one transaction.
- `rekey/legacy.go`: the pre-v3.0.0 HKDF inputs and `decryptLegacy`. The only place the old scheme exists.
- `rekey/legacyfixture_test.go`: a test-only encryptor for the old scheme. `rekey/rekey_test.go`: the tool's tests (pinned legacy key, scan, all-or-nothing rewrite, backup, key file, odd table names).

## Local Contracts

- `cmd/server` wires and starts; logic belongs in `internal/` (root AGENTS.md). A new start-up step is a method on `server` in the file for its stage, added to the order in `startup.go`; logic it needs goes in the owning `internal/` package.
- Start-up order matters. `secrets.CheckReadable` runs before `migrateSecrets`, so an unmigrated v2 database is reported as such and not as a wrong key. `migrateSecrets` runs before the JWT secret is initialised, so a plaintext secret gets encrypted first. IP blocks load before the server listens, and failing to read them stops start-up.
- The server never re-encrypts under a new key derivation; only `squelch-rekey` does, run once by the operator with the server stopped (docs/adr/0006).
- The pre-v3.0.0 inputs in `rekey/legacy.go` are HKDF inputs, not labels: never edit them. When no supported install holds pre-v3.0.0 ciphertext, delete the tool.
- `rekey` reads SQL directly because it must see every table, including columns added later; it is the one program here that does not go through `db.Open` and sqlc.
- The release build (`.github/workflows/release.yml`) and the `Dockerfile` build `./cmd/rekey` beside the server; `backend/Makefile` builds only the server.

## Work Guidance

- A new startup flag belongs in `internal/config` (flag, environment variable, JSON field, help text); `cmd/server` only reads it.
- A new secret-bearing column needs both `migrateSecrets` (plaintext to `enc::` at start-up) and `secrets.CheckReadable` (refuse to start when it won't decrypt) to cover it; `rekey` finds it without changes.

## Verification

- `cd backend && go test ./cmd/...` (needs `backend/docs/`, see `backend/AGENTS.md`).
- `scripts/check.sh` for everything.

## Child DOX Index

None.
