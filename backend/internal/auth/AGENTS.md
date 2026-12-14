# backend/internal/auth

## Purpose

The security primitives every transport shares: passwords, JWT access tokens and their in-memory revocation, refresh-token helpers, auth cookies, system grants, the sign-in rate limiter, and the `enc::` secrets-at-rest cipher. It is the `auth` component in `docs/architecture.md`.

## Ownership

- `auth.go`: roles, token lifetimes and `MaxRefreshFamilies`; the JWT secret (`InitJWTSecret`, `JWTSecret`, `SetJWTSecretForTest`); `HashPassword`/`CheckPassword` and `DummyHash`; `Claims`, `GenerateToken`/`GenerateSessionToken`, `ParseToken`; `GenerateRefreshToken`/`HashRefreshToken`; `HashAPIKey`; the `TokenTracker` deny list and its global `Tokens`; the Swagger UI cookie (`SetSwaggerCookie`, `ValidateSwaggerCookie`).
- `cookie.go`: the `refresh_token` and `os_session` cookies (set and clear).
- `crypto.go`: `EncryptString`, `DecryptString`, `IsEncrypted` and the HKDF key derivation behind them.
- `grants.go`: `SystemGrant`, `ParseSystemGrants` (a `systems_json` column), `HasSystemAccess`, `GrantsIncludeSystem`, `DenyAllGrants`, `APIKeySystemsContextKey`.
- `ratelimit.go`: `RateLimiter`, the per-IP sign-in lockout (`TryBegin`/`End`, `RecordFailure`, `Reset`, `SetLimits`, `List`, `Clear`).
- `*_test.go`: `auth_test.go`, `cookie_test.go` and `ratelimit_test.go` are external (`package auth_test`); `crypto_test.go` and `grants_test.go` are internal. `crypto_test.go` holds `TestKeyDerivationInputsAreFrozen`.

## Local Contracts

- Imports nothing from this module (Components table). `InitJWTSecret` takes a small loader interface instead of `*db.Queries` for that reason.
- Passwords use bcrypt cost 12 (Security Rule 4; `TestBcryptCost`). Logins against a missing user compare against `DummyHash` so timing does not reveal which usernames exist.
- JWTs are HS256 only, and `ParseToken` rejects any other method. Access tokens last `AccessTokenExpiry` (15 minutes). A caller accepts a token only if `ParseToken` succeeds and `Tokens.Rejects(claims)` is false. `Rejects` refuses a revoked JTI, a signed-out refresh family (`RevokeFamily`), and any token issued before this process started, because revocations live only in memory.
- `TokenTracker.Track` keeps at most `MaxRefreshFamilies` (20) live tokens per user and denies the oldest (Security Rule 15).
- The JWT secret resolves in this order: `SQUELCH_JWT_SECRET`, then the `jwtSecret` setting (decrypted), then a new random secret that is stored encrypted when there is an encryption key. `cmd/server` calls `InitJWTSecret` before serving. Without that call, tokens are signed with an ephemeral secret and a warning is logged.
- Refresh tokens are 32 random bytes, sent hex-encoded in the cookie and stored only as a SHA-256 hash (Security Rule 13). Family storage, rotation and reuse detection are in `internal/handler/auth`, which uses these helpers.
- Cookies are httpOnly and scoped to path `/api`, so both API surfaces receive them. `refresh_token` is SameSite=Lax and `os_session` (the access JWT, for `<audio src>`) is SameSite=Strict. Both are Secure on TLS or `X-Forwarded-Proto: https`. Don't narrow the path: `/api/auth` would stop matching `/api/v1/...`.
- Grants: a nil list allows everything; a non-nil empty list allows nothing. An unparseable `systems_json` denies everything, so a corrupt grant never widens access. Both stored shapes parse: `[1,2]` and `[{"id":1,"talkgroups":[5]}]`.
- `enc::` values are the prefix plus base64(nonce, AES-256-GCM ciphertext), under a key derived with HKDF-SHA256 (Security Rule 12). `DecryptString` returns values without the prefix unchanged. The HKDF salt and info string are key material. Changing either makes every stored secret unreadable, so it needs a `squelch-rekey` pass and a major version (docs/adr/0006). `TestKeyDerivationInputsAreFrozen` pins the derived key.
- Every `TryBegin` that returns true is paired with `End`. The defaults are 3 failures and a 10-minute lockout; the admin's `loginMaxFailures` and `loginLockoutMinutes` settings override them through `SetLimits` (`admin.ApplyLoginLimits`). The cleanup goroutine exits when its context ends.
- Log lines carry `user_id`, `jti` or an address, never a token, password or decrypted secret (Security Rule 5).

## Work Guidance

- Security-sensitive changes follow `CONVENTIONS.md` § Change ordering: implement the change, then review it against the Security Rules as a separate pass.
- `auth.go` is over the 450-line limit and is listed in `scripts/quality-baseline.json`. Put new code in a new file rather than growing it.

## Verification

- `cd backend && go test ./internal/auth/...`
- `cd backend && go test ./internal/middleware/... ./internal/handler/...`: callers that decide access with these helpers.
- `scripts/check.sh` for everything.

## Child DOX Index

None.
