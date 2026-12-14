# backend/internal/middleware

## Purpose

The Gin middleware for both API surfaces: authentication, rate and body limits, address blocks, request IDs and logging, CORS, the RFC 8594 deprecation headers on legacy `/api/*`, and the v1 error envelope. Component `middleware` in `docs/architecture.md`.

## Ownership

- `middleware.go`: the package doc comment only.
- `auth.go`: `JWTAuth` (Bearer token; refused when revoked, issued before start-up or past the account expiry), `OptionalJWTAuth`, `OptionalJWTOrSessionAuth` (Bearer first, then the `os_session` cookie only on same-site requests by `Sec-Fetch-Site`; never aborts), `RequireAdmin`, `APIKeyAuth`, `SwaggerCookieAuth`.
- `limits.go`: `RateLimit` (login lockout from `auth.RateLimiter`), `MaxBodySize`, `RateLimitByIP` (per-minute window, at most 10,000 tracked addresses).
- `ipblock.go`: `IPBlock`, 403 in the v1 envelope for a blocked address on every route.
- `logging.go`: `RequestID` (UUID v4 in `X-Request-ID` and context key `requestID`) and `Logger` (one slog line a request; `/api/health` and `OPTIONS` at debug).
- `cors.go`: `CORS`: same-origin only; cross-port localhost only in Gin debug mode.
- `deprecation.go`: `Deprecated(successor, sunset)` (`Deprecation`, `Sunset`, `Link: rel="successor-version"`, `Cache-Control: no-store`, then a usage record and a warn log), `LegacyAPISunset`, and `LegacyUsageStore`/`DefaultLegacyUsageStore`, a 4,096-entry ring buffer aggregated over 24 hours.
- `v1.go`: `V1Marker` (sets `apiVersion` = `v1`) and `V1ErrorEnvelope`, which rewrites `{"error":"..."}` 4xx/5xx bodies into `{"error":{"code","message","details"}}`.
- `*_test.go`: tests, mostly external (`middleware_test`); `limits_internal_test.go` tests the unexported bounded limiter; `syncrecorder_test.go` is a race-safe recorder for reading a stream mid-write; `token_epoch_test.go` covers tokens from before start-up.

## Local Contracts

- Gin context keys set here are read by the handlers: `userID`, `username`, `role`, `jti`, `fam` (JWT), `apiKeyID`, `apiKeyIdent`, `apiKeyCallRate`, `auth.APIKeySystemsContextKey` (API key), `requestID`, `apiVersion`. Renaming one breaks `internal/handler`.
- `APIKeyAuth` reads the key from `X-API-Key`, then `?key=`, then a multipart `key` field on legacy routes, and only from `Authorization: Bearer` on v1 (Security Rule 2); a JWT-shaped Bearer value is refused as `invalid_credentials`. Keys over 128 characters are refused before hashing. A rotated key's previous value works until its grace time ends. A scoped key's grants go into the context, deny-all when unparseable. Last use is written at most once a minute per key.
- `RequireAdmin` runs after `JWTAuth` and answers 403 to any role but admin (Rules 1, 8).
- Middleware writes legacy `{"error":"..."}` bodies and relies on `V1ErrorEnvelope` on v1 routes. The exceptions write the v1 envelope directly: `IPBlock` and the JWT-shaped branch of `APIKeyAuth`. A body already in the v1 shape is never wrapped twice.
- `V1ErrorEnvelope` passes any status below 400 straight through without buffering (the BKGND stream never ends), and `envelopeRewriter.Unwrap` lets `http.ResponseController` clear the write deadline. It must never wrap a WebSocket upgrade.
- `IPBlock` runs before every other middleware, so a blocked client costs one lookup.
- The legacy usage report and its log line carry an API-key ident cut to six characters, a key id, or `u:<userID>`, never a raw key (Rule 5).
- This package imports `auth`, `db`, `ipblock` and `handler/shared` only. `handler/admin/legacyusage` and `handler/routes` import it, so it never imports another handler package.

## Work Guidance

- Go rules: `.github/conventions/go.md`. The coverage minimum for new middleware (passes a valid request, refuses an invalid one with the right status, keeps no state between requests) is in `.github/conventions/testing.md`.
- The two-surface design and why the legacy surface stays: docs/adr/0002.
- `middleware_test.go` is over the 450-line limit and on the baseline: put new tests in a new file.

## Verification

- `cd backend && go test ./internal/middleware/...`
- `cd backend && go test ./internal/handler/routes/...` for the middleware as wired.
- `scripts/check.sh` for everything.

## Child DOX Index

None.
