# Features

The checklist the project is built against. Squelch reimplements [rdio-scanner](https://github.com/chuot/rdio-scanner), so this table lists rdio-scanner's features as its own docs state them: the README, the user guide and the admin guide in `docs/`, and the release notes up to v8.0.0-beta.2. The admin guide is long, and its chapters on access codes, dirwatch types, conversion modes and the REST API were not read in full, so a row may be added when they are.

Status: done, partial (say what is missing), missing, or won't do (say why). Features Squelch has that rdio-scanner lacks are in the README's "Coming from rdio-scanner" table, not here.

## Ingest

| Feature | Status | Notes |
| --- | --- | --- |
| Upload API, `POST /api/call-upload` | done | Same fields; kept on the legacy `/api/*` surface (ADR 0002) |
| Older `POST /api/trunk-recorder-call-upload` | done | Deprecated in both |
| Trunk Recorder, SDRTrunk and voxcall uploads | done | See the README's recorder table |
| Folder watching (dirwatch) for Trunk Recorder, SDRTrunk, RTLSDR-Airband, DSDPlus Fast Lane and ProScan | done | Called directory monitoring here |
| Call identity from file name, MP3 tags or sidecar JSON | done | Per monitor type |
| Auto-populate unknown systems and talkgroups | done | Squelch also creates groups, tags and units |
| Refuse an unknown call, with the reason in the log, when auto-populate is off | done | |
| Forward calls to another server (downstreams), scoped to systems and talkgroups | done | Called forwarding here |
| Forwarded calls keep their unit and frequency data | done | |

## Listener app

| Feature | Status | Notes |
| --- | --- | --- |
| Live feed toggle, calls played as they arrive | done | |
| Call queue counter, oldest first | done | |
| Listener count, when the admin turns it on | done | "Show listener count" option |
| Pause and resume | done | |
| Replay last call | done | |
| Skip to the next call | done | |
| Hold a system or a talkgroup | done | |
| Avoid a talkgroup until undone, or for 30, 60 or 120 minutes | done | |
| Shown and silenced when the server connection drops | done | |
| Talkgroup selection by system, with bulk on and off per system or group | done | Squelch also searches and selects by tag |
| Groups and tags in the selection panel and in search | done | |
| Selection kept across reloads | done | |
| Warning before leaving the page while the live feed is on | missing | |
| Status light: idle, lit during a call, steady while paused | done | |
| LED colour per system, talkgroup, group or tag, the group winning | partial | Per system and talkgroup; not per group or tag |
| Display of frequency, TGID, unit ID and the AVOID, PATCH and DELAYED flags | done | |
| Archive search: sort order, date, system, talkgroup, group, tag, reset | done | Squelch adds a date range and bookmarks |
| Search results with play, stop and a page count | done | |
| Download a call's audio from search | done | A download button on each result, not a mode switch |
| Recent calls table on the main screen | done | |

## Access control

| Feature | Status | Notes |
| --- | --- | --- |
| Access codes deciding which systems and talkgroups a listener gets | done | Named user accounts with per-user grants replace codes |
| Expiry and connection limits per access code | done | Per user |
| API keys for recorders, scoped to systems and talkgroups | done | Squelch adds per-key rate limits |
| Admin login: forced password change, lockout after failed attempts | done | |

## Admin

| Feature | Status | Notes |
| --- | --- | --- |
| Admin interface | done | |
| Conflict warning when two admins save the same section | missing | |
| Ask before loading a newer version of the admin page | missing | |
| Dashboard | done | |
| Systems, talkgroups and units, with a type per radio standard | done | |
| Sites | missing | |
| Alert tones per group, tag, system or talkgroup | missing | |
| Call delay per system or talkgroup | missing | Squelch has a delay per directory monitor only |
| A talkgroup in many groups | missing | One group per talkgroup |
| Config export and import | done | JSON backup and restore |
| Talkgroup and unit list import per system | done | CSV in Squelch, rdio-scanner or RadioReference format |
| Logs: filter, search, counts, auto-refresh | done | |
| Options: prune days, duplicate window, conversion mode | done | |
| REST API with an OpenAPI description | done | Swagger, generated from the handler annotations |
| MCP server and command-line client | missing | |
| Reset the admin password from the command line | done | |

## Audio

| Feature | Status | Notes |
| --- | --- | --- |
| Convert to AAC (m4a) from any input format | done | FFmpeg, with several presets |
| Store the original, and log why, when conversion fails | done | |
| FFmpeg bundled, no separate install | partial | In the Docker image; the plain binary needs FFmpeg on the PATH |
| Duplicate detection within a time window | done | |

## Server

| Feature | Status | Notes |
| --- | --- | --- |
| SQLite database | done | |
| MariaDB, MySQL and PostgreSQL | won't do | One SQLite file keeps installs simple (see CLAUDE.md) |
| Audio stored in the database | won't do | Audio is kept on disk, metadata in SQLite |
| Listen address, HTTPS with a certificate file, automatic certificates | done | Automatic certificates are experimental |
| Settings in an ini file | won't do | Settings live in the database; only server flags come from the command line, environment or a JSON file |
| Behind a reverse proxy, with trusted proxies | done | |
| Install as a system service | done | |
| Backup and restore | done | |
| Upgrade from the previous major version | done | Import of an rdio-scanner configuration |
| Releases for Linux, macOS and Windows | done | amd64 and arm64; no FreeBSD, no 32-bit |
| Container image for linux/amd64, linux/arm64 and linux/arm/v7 | partial | No linux/arm/v7 |
