# backend/internal/ws

## Purpose

The WebSocket hub and both channels' protocols: Listeners receive Calls, config and counts; Admins send operations and receive events. Component `ws` in `docs/architecture.md`.

## Ownership

- `hub.go`: `Hub`, its `Run` loop (register, unregister and fan-out on one goroutine, kept in step with the `connections` registry), the non-blocking `Broadcast`, and the typed broadcasts `BroadcastCAL` (also hands the Call id to the BKGND stream through `SetCallNotifier`), `BroadcastCFG` (one config per distinct grant set), `BroadcastTRN`, `BroadcastAdminEvent` and `SendStreamCue`. Also the debounced listener count (at most once every 3 s), the disconnects (`DisconnectByUser`, `DisconnectByJTI`, which also end BKGND sessions through `SessionRevoker`, and `DisconnectAnonymous`), and the setters wired after start-up (`SetDirMonitorReloader`, `SetDirMonitorStatus`, `SetTRInstanceSync`, `SetConnections`). `HubDeps`, `Reloader` and `TranscriberReloader` are aliases of `internal/admin` types.
- `client.go`: `Client` (who is connected, its grants, its protocol), `trySend` (never blocks), `adopt` (records the signed-in account) and `serve` (register, then the two loops).
- `handshake.go`: the four upgrade handlers `HandleListenerWS`, `HandleListenerWSv1`, `HandleAdminWS`, `HandleAdminWSv1`, the accept options (no compression), the `maxClients`, per-user `limit` and `publicAccess` checks, and the first-message JWT sign-in (`signIn`; `loadAccount` also backs the 5-minute re-check).
- `pumps.go`: `readPump` (inbound frames in either framing: feed-map echo, admin requests) and `writePump` (queued frames, 30 s ping, account re-check every 5 min).
- `welcome.go`: the welcome and config frames (`sendWelcome`, `buildCFGFrames`, `buildCFGPayload`), scoped to the client's grants.
- `live_ops.go`: the admin ops that read live hub or log state (`activity.*`, `logs.query`, `logs.counts`).
- `admin_router.go`: `adminOpHandlers`, the map from wire op name (`users.list`, `import.config`, ...) to an `admin.Operations` method or a `Client` op; `handleAdminRequest`, which runs one and answers in the client's framing; and `errorString`, which turns an `admin.UserError` into its message and anything else into "internal error".
- `messages.go`: the legacy array-framed frames, `["CMD", payload]`: `CAL`, `CFG`, `VER`, `LSC`, `LFM`, `XPR`, `MAX`, `TRN`, `ADM_EVT`/`ADM_REQ`/`ADM_RES`, and `ParseCommand`.
- `messages_v1.go`: the native JSON-object frames with a `type` field (`connection.welcome`, `connection.rejected`, `scanner.config`, `call.new`, `call.transcript`, `session.expired`, `listener.count`, `stream.cue`, `listener.feedMap.snapshot`/`update`, `admin.event`/`request`/`response`), the admin error codes, and the inbound frame shapes.
- `*_test.go`: internal-package tests (`package ws`) beside the code they cover; `hub_drop_test.go` covers slow-client drops and shutdown races, `grants_scope_test.go` grant-scoped config and Calls, `handshake_test.go` every sign-in refusal and both framings end to end, `welcome_test.go` the config's exact JSON.

## Local Contracts

- Two channels, each on two surfaces. Canonical: `/api/v1/ws/listener` and `/api/v1/ws/admin`, JSON-object frames with a `type` field. Deprecated: `/ws` and `/api/ws` (listener) and `/api/admin/ws`, three-letter array frames. Don't build on the legacy framing (docs/adr/0002). The routes are mounted in `internal/handler/routes`.
- A client's `protocolVersion` is fixed by the handler that accepted it. Every server-initiated event is built in both encodings and sent through `broadcastBoth`, so each client gets its own; `stream.cue` exists only in v1.
- Auth is the first text frame on both surfaces, a JSON array whose first element is the JWT, within 10 s; the token never goes in the URL. Listener: listener or admin role, user enabled and not expired, else the session-expired frame and close; with `publicAccess` `"true"` no frame is needed and the client receives everything. Admin: admin role only, every time (Security Rules 1, 8, 9).
- A Client's `grants` decide what it receives: nil receives all, empty non-nil receives nothing. `call.new` and `call.transcript` go only to clients whose grants allow the Call; the config sent is scoped to the grants.
- Sends never block: a full 256-frame send buffer drops the frame and counts it, and a send on a closed channel is recovered. The hub's broadcast queue drops with a warning when full.
- Inbound frames are capped at 4 KiB from Listeners and 16 MiB from Admins (config imports). Compression stays off: context takeover broke iOS Safari.
- `call.new` and `CAL` carry metadata only; clients fetch the audio from the Call audio endpoint.
- Admin op names and frame shapes are a wire contract with `frontend/src/shared/services/ws/`; renaming one breaks the frontend. v1 admin errors reuse the REST codes (`validation_failed`, `internal_error`) plus `unknown_op`.
- This package is a transport: admin business logic lives in `internal/admin`, which never imports `ws`. Only ops that read live hub or log state stay on `Client`.

## Work Guidance

- Go rules, including the non-blocking broadcast rule: `.github/conventions/go.md`. A new concurrency primitive needs a success, a context-cancel and a backpressure test (`.github/conventions/testing.md`).
- A new admin operation goes in `internal/admin` and gets one line in `adminOpHandlers`.
- A new server event gets a builder in both `messages.go` and `messages_v1.go`, and the matching change in `frontend/src/shared/services/ws/` and `frontend/src/shared/types/ws.ts`.
- `hub.go` is over the 450-line limit and on the baseline: split by responsibility rather than adding to it.

## Verification

- `cd backend && go test -race ./internal/ws/...`
- `cd frontend && pnpm test src/shared/services/ws` when a frame changes.
- `scripts/check.sh` for everything.

## Child DOX Index

None.
