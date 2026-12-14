# backend/cmd

## Purpose

The three programs. `server/` is the `server` component (the `squelch` binary); `migrate/` and `rekey/` are the `tools` component (the `migrate` and `squelch-rekey` binaries).

## Ownership

- `server/main.go`: the `squelch` program.
  - Package comment: the top-level Swagger annotations (`@title`, `@BasePath /api`, the `BearerAuth`, `APIKeyAuth` and `BearerAPIKey` schemes).
  - `main`: local subcommands first (`help`, `setup`, `upgrade`, `config validate`, `service doctor`), then `config.Load`, `--version`, `--config-save`, the remote CLI (`cli.Run`), kardianos service control (`--service`), and finally the service run.
  - `program.run`, the start-up order: timezone, logging (log file beside the database), external-tool check, `db.Open` (applies migrations), `seed.Seed`, `--admin-password` reset, encryption key, banner, `secrets.CheckReadable`, `migrateSecrets`, JWT signing secret, IP blocks, GeoIP, Gin router and trusted proxies, FFmpeg pool, transcription, call pruner, connection history, hourly cleanup, the Downstream and Webhook services, WS hub, connection registry, BKGND stream, audit pruning, Trunk Recorder MQTT, `routes.RegisterRoutes`, the HTTP, TLS and autocert servers, and graceful shutdown on a signal.
  - Helpers: `setup` and `upgrade` (install the binary, save the config, drive the service), `serviceArguments` (drops one-off flags from the saved service command line), `jwtSecretStore`, `consumeTranscriptionResults`, and `callFanout` (every accepted Call goes to both forwarding services).
- `server/secrets.go`: `migrateSecrets`. With an encryption key set, it encrypts plaintext sensitive settings (`admin.SensitiveSettingKeys`), Downstream API keys, Instance passwords and Webhook secrets in one transaction, and fails on a stored value the key can't decrypt. With no key, it fails when any of them is encrypted, and otherwise warns.
- `server/admin_reset.go`: `resetAdminPassword` for `--admin-password` / `SQUELCH_ADMIN_PASSWORD`. It sets the first Admin's password (8 to 128 characters), revokes their refresh tokens and JWTs, and logs a warning to remove the flag.
- `server/main_test.go`, `server/admin_reset_test.go`, `server/migratesecrets_test.go`: tests for `setup`, `upgrade`, `config validate`, `serviceArguments`, the password reset, and `migrateSecrets` on Instance passwords, Webhook secrets, Downstream labels and settings.
- `migrate/main.go`: `migrate up` opens the database with `db.Open`, which applies every pending migration. `down` is refused. The database path comes from `config.Load`, as for the server.
- `rekey/main.go`: `squelch-rekey` (docs/adr/0006). It re-encrypts `enc::` values written under the pre-v3.0.0 key derivation.
  - Inputs: `-db`, `-key` or `-key-file` (or `SQUELCH_DB_FILE`, `SQUELCH_ENCRYPTION_KEY`, `SQUELCH_ENCRYPTION_KEY_FILE`), `-apply`, `-backup`, `-no-backup`.
  - It opens the file directly (no migrations), runs `PRAGMA integrity_check`, scans every text column of every table for `enc::` values, and classifies each one: current scheme, old scheme, or neither (abort, naming `table.column rowid`).
  - Without `-apply` it reports and exits. With it, it backs up with `VACUUM INTO` and rewrites every value in one transaction.
- `rekey/legacy.go`: the pre-v3.0.0 HKDF inputs and `decryptLegacy`. The only place the old scheme exists.
- `rekey/legacyfixture_test.go`: a test-only encryptor for the old scheme. `rekey/rekey_test.go`: the tool's tests (pinned legacy key, scan, all-or-nothing rewrite, backup, key file, odd table names).

## Local Contracts

- `main.go` wires and starts; logic belongs in `internal/` (root AGENTS.md). `server/main.go` is in `scripts/quality-baseline.json` at 1561 lines: don't make it longer. New start-up code goes in a new file in `server/` or in the owning `internal/` package.
- Start-up order matters. `secrets.CheckReadable` runs before `migrateSecrets`, so an unmigrated v2 database is reported as such and not as a wrong key. `migrateSecrets` runs before the JWT secret is initialised, so a plaintext secret gets encrypted first. IP blocks load before the server listens, and failing to read them stops start-up.
- The server never re-encrypts under a new key derivation; only `squelch-rekey` does, run once by the operator with the server stopped (docs/adr/0006).
- The pre-v3.0.0 inputs in `rekey/legacy.go` are HKDF inputs, not labels: never edit them. When no supported install holds pre-v3.0.0 ciphertext, delete the tool.
- `rekey` reads SQL directly because it must see every table, including columns added later; it is the one program here that does not go through `db.Open` and sqlc.
- The release build (`.github/workflows/release.yml`) and the `Dockerfile` build `./cmd/rekey` beside the server; `backend/Makefile` builds only the server.

## Work Guidance

- A new startup flag belongs in `internal/config` (flag, environment variable, JSON field, help text); `main.go` only reads it.
- A new secret-bearing column needs both `migrateSecrets` (plaintext to `enc::` at start-up) and `secrets.CheckReadable` (refuse to start when it won't decrypt) to cover it; `rekey` finds it without changes.

## Verification

- `cd backend && go test ./cmd/...` (needs `backend/docs/`, see `backend/AGENTS.md`).
- `scripts/check.sh` for everything.

## Child DOX Index

None.
