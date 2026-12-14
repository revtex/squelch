# backend/internal/secrets

## Purpose

The start-up check that every stored `enc::` secret still decrypts under the configured encryption key, so a server whose secrets weren't re-encrypted after v3.0.0, or that runs with the wrong key, refuses to start with one clear message. This folder is the `secrets` component (depends on `auth` and `db`).

## Ownership

- `check.go`:
  - `CheckReadable(ctx, q, encryptionKey)` reads every setting, every Downstream's API key, every Instance's `password_enc` and every Webhook's `secret`. It returns `ErrUnreadable` naming each value that is `enc::` but won't decrypt, with instructions to run `squelch-rekey` or check `SQUELCH_ENCRYPTION_KEY`. With no key configured it checks nothing.
  - `Queries` is the subset of `*db.Queries` it needs (`ListSettings`, `ListDownstreams`, `ListTRInstances`, `ListWebhooks`); a `checker` collects where each unreadable value lives.
- `check_test.go`: against an in-memory database, readable secrets pass, an unreadable setting or Webhook secret is named (never its value), no key skips the check, plaintext values are not flagged.

## Local Contracts

- The `enc::` scheme itself is not here. `backend/internal/auth/crypto.go` owns it: AES-256-GCM, with the key derived by HKDF-SHA256 from the operator's encryption key (salt `sha256("squelch")`, info `squelch-secrets-v1`), stored as `enc::` plus base64 of nonce and ciphertext. This package only calls `auth.IsEncrypted` and `auth.DecryptString`.
- Check only, never write. Encrypting plaintext secrets at start-up is `migrateSecrets` in `backend/cmd/server/secrets.go`. Re-encrypting under a new key derivation is `squelch-rekey` alone, run by the operator (docs/adr/0006).
- The server calls `CheckReadable` after the encryption key is resolved and before `migrateSecrets`, and stops when it fails (`CONVENTIONS.md` Security Rule 12: fail fast on a missing or wrong key).
- The error names where a value lives (`settings.<key>`, `downstream <id> api key`, `trunk recorder instance <id> password`, `webhook <id> secret`), never the value or its plaintext (Security Rule 5).

## Work Guidance

- A new table or column that stores `enc::` values must be added here, or a wrong key shows up only when that secret is used. Add it to `migrateSecrets` too; `squelch-rekey` finds it on its own.

## Verification

- `cd backend && go test ./internal/secrets/`
- `scripts/check.sh` for everything.

## Child DOX Index

None.
