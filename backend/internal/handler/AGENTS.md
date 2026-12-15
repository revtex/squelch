# backend/internal/handler

## Purpose

The HTTP handlers of both API surfaces, the canonical `/api/v1/*` and the deprecated legacy `/api/*`, and the routes that wire them onto Gin. Component `http` in `docs/architecture.md`, except `shared/`, which is component `http-shared`.

## Ownership

- `routes/routes.go`: `RegisterRoutes(r, Deps)`: the global middleware order, every legacy and v1 route with its middleware, both WebSocket surfaces (`wsHandler` puts the proxy-resolved client address on the request context), the Swagger UI behind the docs cookie, and `serveFrontend` (the embedded SPA, `index.html` fallback, JSON 404 for `/api/*` and `/ws*`, plain 404 for `/.well-known/*`). Sets the served Swagger version from the binary.
- `routes/*_test.go`: full-engine tests. `testhelpers_test.go` has `newTestDB`, `newTestEngine` and `seedAdminUser`; the other seed helpers sit in the test file that first needed them: `seedAPIKey` and `newTestEngineWithCalls` in `calls_test.go`, `seedSystem` in `admin_test.go`, `seedListenerUser` and `seedCall` in `bookmarks_test.go`, `seedSharedLink` in `share_test.go`, `newTestEngineWithAudio` in `audio_test.go`. Search them before adding one.
- `shared/`: the package both surfaces and `middleware` use.
  - `errors.go`: the v1 envelope `APIError`/`APIErrorResponse`, the stable `Code*` constants, `WriteAPIError` (adds `details.requestId` on 5xx), `DefaultCodeForStatus`.
  - `grants.go`: `LoadUserGrants` (nil for admins and anonymous callers; deny-all when the user row can't be read), `IsGranted`, `RequireUserOrPublicAccess`.
  - `dto.go`: Swagger-only mirrors of the db types (`ErrorResponse`, `Group`, `User`, ...), never used at runtime.
  - `call_search.go`: `CallSearchResult`/`CallSearchResponse`. `content_disposition.go`: RFC 6266 `ContentDisposition`. `settings.go`: `GetSettingValue`, `MaxImportRows`.
- `auth/`: `auth.go`: login, refresh (family rotation), logout, password change, `/me`, Talkgroup Selection get/put with an optimistic `version`, and `PostDocsSession` (the Swagger cookie). Browsers get the refresh token as an httpOnly cookie plus the `os_session` cookie; `X-Squelch-Client: native` gets the refresh token in the body. `preferences.go`: a Listener's own client settings (`keypadBeeps`). `replay_cache.go`: the 30 s `RefreshReplayGrace` that answers a duplicate refresh with the same tokens instead of revoking the family.
- `calls/`: `calls.go`: the `Handler` (with the `ingest.Service` `routes` builds) and the per-API-key upload limiter (60/min default, 600 max). `upload.go`: legacy `POST /api/call-upload` and `/api/trunk-recorder-call-upload`: rdio-scanner field names and aliases, the 417 key test, its replies. `upload_v1.go`: `POST /api/v1/calls` (native field names, RFC 3339 `startedAt`, v1 envelope) and `POST /api/v1/calls/test`. `upload_form.go`: what both share: `uploadEndpoint` (`legacyUpload`, `v1Upload`: each endpoint's name, error shape and number fields), `admitUpload` (key and rate), `formCall` (the form into an `ingest.Call`), `uploadedAudio`, `apiKeyMayUpload` for scoped keys. `search.go`: the paginated Call search (`GetCalls`: count and read the page, `writeSearchError`); `search_params.go`: its query (`parseCallSearch`, checked in a fixed order: IDs, group and tag labels, dates, page, limit, sort) and the listener's grants as an SQL filter (`grantFilter`), so pages are full and totals exact; `search_results.go`: `resultBuilder`, which joins each Call's labels, group, tag, transcript and bookmark, caching the rows it reads. `audio.go`: one Call's audio. `transcript.go`: one Call's transcript.
- `share/share.go`: create, read and delete a Call's share link (10 per user per minute), and the public `/shared/:token` metadata and audio, with expiry from the link or the `sharedLinkExpiry` setting. `share/audio_url.go`: `sharedAudioURL`, the audio address a shared Call's metadata gives, on the surface the request came in on.
- `bookmarks/bookmarks.go`: a user's bookmark IDs, bookmarked Calls, and the toggle.
- `stream/stream.go`: `GET /api/v1/listener/stream`, the BKGND audio stream over HTTP, plus `NewManager`, which wires `internal/stream` to the database (the Call's file path, contained in the recordings folder) and to each Listener's Selection, AVOIDs and grants.
- `health/health.go`: `GET /api/health` and `/api/v1/health`. `setup/setup.go`: first-run status and creating the first admin (serialised by a mutex).
- `admin/`: the admin REST endpoints that can't go over the admin WebSocket:
  - `imports/`: `talkgroups.go`, `units.go` and `labels.go`: the Talkgroup, Unit, group and tag CSV imports, read by the wizard's parsers and applied by `admin.ImportTalkgroups`, `ImportUnits`, `ImportGroups` and `ImportTags` like the wizard's (docs/adr/0018, 0019, 0020), with their own modes (overwrite, skip, for talkgroups and units) and replies; `form.go`: the form, error and reply helpers they share; `imports.go`: the `Handler`; `preview.go`: the v1 preview endpoints, which write nothing. `tgimport_golden_test.go`, `unitimport_golden_test.go` and `labelimport_golden_test.go` run the same files through the API and the wizard against `testdata/`.
  - `radioreference/radioreference.go`: the RadioReference CSV preview against a System.
  - `transcriptions/transcriptions.go`: transcription status.
  - `legacyusage/handler.go`: `GET /api/v1/admin/legacy-usage`, read from `middleware.DefaultLegacyUsageStore`.
  - `trmqtt/trmqtt.go`: CRUD, test, reconnect and snapshot for Trunk Recorder Instances.
- `*/legacy_contract_test.go`: freeze the legacy wire format of each package. `calls/v1_test.go`: the native call surface. `calls/ingest_golden_test.go`: both upload endpoints' replies, stored rows and forwarding events, against `calls/testdata/ingest_golden.json`. `calls/search_golden_test.go`: what the search returns for each filter, sort, page and caller, against `calls/testdata/search_golden.json`. `*_internal_test.go`: tests of unexported helpers (the upload limiter, `grantFilter`). All other `*_test.go` files test the package beside them.

## Local Contracts

- New endpoints go on `/api/v1` only (docs/adr/0002). Each legacy route carries `dep("/api/v1/...")` (`middleware.Deprecated`) naming its exact v1 successor.
- Every route and its middleware are registered in `routes/routes.go` and nowhere else. Global order: `IPBlock`, `RequestID`, `CORS`, `Logger` (`gin.Recovery` is added in `cmd/server`). The v1 group carries `V1Marker` and `V1ErrorEnvelope`.
- WebSocket routes are registered on the root router through `wsHandler`, never inside the `/api/v1` group: the envelope middleware would break the upgrade.
- Admin routes are `JWTAuth` + `RequireAdmin` + a 2 MiB body cap (Security Rules 1, 8). Upload routes are a 50 MiB body cap before `APIKeyAuth` (Rule 2). Login and refresh sit behind `RateLimit`; the public `/shared/*` routes behind `RateLimitByIP(30)`.
- Admin CRUD goes over the admin WebSocket through `internal/admin`. REST admin endpoints exist only for file uploads and the few reads registered here; shared admin logic goes in `internal/admin`, not in a handler.
- Errors: a v1-only handler writes `shared.WriteAPIError` with one of the existing `Code*` constants. A handler that serves both surfaces writes `{"error":"..."}` and relies on `V1ErrorEnvelope` to rewrite it on v1.
- Anonymous access only while `publicAccess` is `"true"` (`shared.RequireUserOrPublicAccess`, Rule 9). A Listener's grants come from `shared.LoadUserGrants`, and a Call outside them is a 404, not a 403.
- Audio paths are cleaned, refused if absolute or starting with `..`, and opened through `os.OpenRoot(recordingsDir)` (Rule 6). `stream.callSource` hands the path to FFmpeg, so it checks containment explicitly.
- The upload endpoints only read the form, admit the key and answer: every ingest step is `internal/ingest` (docs/adr/0017). A change to their replies or stored rows shows in `calls/testdata/ingest_golden.json`; regenerate it (`-update-golden`) only for a change meant to be seen.
- `trmqtt` answers 404 while `trMqttEnabled` isn't `"true"` or the Manager is nil. Broker passwords are stored `enc::` and never echoed or logged (Rules 5, 12).
- `shared` imports only `auth` and `db`: `middleware` imports it, so it must never import `middleware` or another handler package.
- Swaggo: `swag init` reads only `cmd/server` and `internal/handler`, with `@BasePath /api`, so `@Router` paths start after `/api`. A handler serving both surfaces has two `@Router` lines (`/x` and `/v1/x`) and tags `Feature,v1-Feature`; a v1-only handler uses `v1-Feature`. Model names come from `// @name`.
- `routes` imports the generated `github.com/revtex/squelch/docs` (`backend/docs/`, gitignored), so nothing here builds until it is generated.

## Work Guidance

- Go rules: `.github/conventions/go.md`; test patterns and coverage minima: `.github/conventions/testing.md`. New HTTP endpoint tests go in `routes/` with the existing helpers.
- Changing a legacy response breaks its `legacy_contract_test.go` on purpose: legacy shapes stay frozen for rdio-scanner Recorders.
- `admin/trmqtt/trmqtt.go`, `auth/auth.go` and `share/share.go` are over the 450-line limit and on the baseline: split by responsibility rather than adding to them.

## Verification

- `cd backend && go test ./internal/handler/...` (if `backend/docs/docs.go` is missing, generate it with the `swag init` line in `backend/Makefile`, or let `scripts/check.sh` do it).
- `make build` to confirm Swaggo annotations parse.
- `scripts/check.sh` for everything.

## Child DOX Index

None.
