# Architecture

## Components

Each component owns the paths listed (folders or files) and may use only the components in its Depends on. Core components depend on nothing in the project; the entry point ties the others together. No cycles. `scripts/architecture.py` checks the code against this table, so when the design changes, change the table in the same change.

| Component | Paths | Owns | Depends on |
| --- | --- | --- | --- |
| `server` | `backend/cmd/server` | the server program: flags, start-up order, wiring every service, shutdown | `admin`, `audio`, `auth`, `config`, `connections`, `db`, `dirmonitor`, `forwarding`, `http`, `ipblock`, `middleware`, `secrets`, `support`, `trmqtt`, `ws` |
| `tools` | `backend/cmd/migrate`, `backend/cmd/rekey` | the `migrate` and `squelch-rekey` programs | `auth`, `config`, `db` |
| `migrations` | `backend/migrations` | the schema, as numbered append-only migrations embedded in the binary | nothing |
| `db` | `backend/internal/db` | opening SQLite, applying migrations, and the queries sqlc generates | `migrations` |
| `config` | `backend/internal/config`, `backend/internal/cli` | server flags, environment variables, the JSON config file, the service command line | nothing |
| `support` | `backend/internal/logging`, `backend/internal/safehttp`, `backend/internal/delivery`, `backend/internal/geoip`, `backend/internal/seed`, `backend/internal/static`, `backend/internal/dirmonitor/status` | leaf helpers: the log store, the hardened outbound HTTP client, delivery status, the GeoIP lookup, first-run seed data, the embedded SPA, folder-monitor status values | nothing |
| `auth` | `backend/internal/auth` | passwords, JWTs, refresh-token families, the secrets-at-rest cipher | nothing |
| `audio` | `backend/internal/audio` | FFmpeg conversion, duplicate detection, transcription | `db`, `support` |
| `connections` | `backend/internal/connections` | the registry of live listener and admin connections | `db` |
| `ipblock` | `backend/internal/ipblock` | blocked and trusted addresses | `config`, `db` |
| `forwarding` | `backend/internal/downstream`, `backend/internal/webhook` | sending calls on to downstream servers and webhooks | `audio`, `auth`, `db`, `support` |
| `trmqtt` | `backend/internal/trmqtt` | Trunk Recorder status over MQTT | `auth`, `db` |
| `secrets` | `backend/internal/secrets` | checking at start-up that every stored secret decrypts under the key | `auth`, `db` |
| `stream` | `backend/internal/stream` | the server-side background audio stream | `connections` |
| `http-shared` | `backend/internal/handler/shared` | the HTTP error envelope, request helpers and DTOs both API surfaces use | `auth`, `db` |
| `middleware` | `backend/internal/middleware` | authentication, rate limits, IP blocks, deprecation headers, the v1 error envelope | `auth`, `db`, `http-shared`, `ipblock` |
| `admin` | `backend/internal/admin` | admin business logic, shared by the HTTP and WebSocket transports | `audio`, `auth`, `connections`, `db`, `forwarding`, `ipblock`, `middleware`, `support` |
| `ws` | `backend/internal/ws` | the WebSocket hub and both channels' protocols | `admin`, `auth`, `connections`, `db`, `support` |
| `ingest` | `backend/internal/ingest` | turning a recording into a Call: System and Talkgroup, blacklist, duplicate check, storing, inserting, and telling listeners, forwarding and transcription | `audio`, `db`, `forwarding`, `ws` |
| `dirmonitor` | `backend/internal/dirmonitor` | watching folders and reading the recordings written there | `audio`, `db`, `ingest`, `support`, `ws` |
| `http` | `backend/internal/handler` | the HTTP handlers of both API surfaces and the routes that wire them | `admin`, `audio`, `auth`, `connections`, `db`, `forwarding`, `http-shared`, `ingest`, `ipblock`, `middleware`, `stream`, `support`, `trmqtt`, `ws` |
| `web` | `frontend/src` | the React single-page app (scanner, admin, sign-in, setup, shared calls) | nothing |

## Main flows

**A recorder uploads a call.**
1. A recorder posts the audio and its metadata to `POST /api/v1/calls` (`http`:
   `PostCallUploadV1`), or to the deprecated rdio-scanner path `POST /api/call-upload`
   (`PostCallUpload`). Both authenticate with an API key (`middleware`).
2. `audio` checks it isn't a duplicate and converts it with FFmpeg. The file goes under the
   recordings folder, and the call's row goes into SQLite (`db`).
3. `ws` broadcasts the new call to every listener whose filters match (`BroadcastCAL`).
4. `forwarding` sends it on to downstream servers and webhooks, and `audio` queues it for
   transcription when that is on.

**A folder monitor finds a recording.** `dirmonitor` watches a folder, parses the recorder's
file naming, and then takes the same path as an upload from step 2.

**A listener tunes in.** The browser signs in (`http`: auth), opens `/api/v1/ws/listener`
(`ws`), and receives each new call as it is broadcast. The background stream (`stream`)
serves the same calls as one continuous audio stream.

**An admin changes something.** The admin pages call `/api/v1/admin/*` (`http`) or send an
operation over `/api/v1/ws/admin` (`ws`). Most admin work goes over the socket into `admin`,
which writes to the database and announces the change to every open admin page; the HTTP
routes cover file uploads, Trunk Recorder Instances and a few reports.

## Decisions

Decisions that shape the design are recorded as ADRs in [docs/adr/](adr/README.md), which
also lists the ones still to be written. Known debt against this table:

- **The front end is one component.** Its folders import each other both ways: `app` (the
  store and API) imports the `admin`, `auth` and `scanner` features, which import `app` back,
  and `shared` imports the `auth` and `scanner` features. Splitting it into `web-app`,
  `web-shared` and one component per feature needs those cycles removed first. eslint's
  `no-restricted-imports` already keeps sibling features apart.
- **Prettier formats the front end** (`frontend/.prettierrc.json`, the starter's settings).
  It was added when Squelch adopted the standard, which has a formatter for every language;
  ESLint has no formatting rules here, so the two don't overlap. The first run reformatted
  187 files and changed no code.
- **No per-user install** ([ADR 0016](adr/0016-installs-are-system-wide.md)). The standard's
  no-admin install rule doesn't apply: Squelch installs system-wide, as the container or with
  `squelch setup`.
- **One ingest path** ([ADR 0017](adr/0017-one-ingest-path.md)). The upload endpoints and the
  folder monitors read their input into an `ingest.Call`; `ingest` alone resolves the System
  and Talkgroup, applies the blacklist and duplicate check, stores and inserts the Call, and
  tells listeners, Downstreams, Webhooks and transcription.
- **Creating a row a Call names tolerates a Call creating it at the same moment.** When
  ingest's insert of a System, Talkgroup, Group or Tag fails, it looks the row up again and
  uses it, rather than taking a lock across uploads. Folder monitors also claim a recording's
  files while handling it, keeping a pair (audio and sidecar) claimed for a minute, so Trunk
  Recorder's two files make one Call. They also find or create a System from its label one at
  a time, since labels are not unique in the database.
