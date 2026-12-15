# backend/internal/dirmonitor

## Purpose

Dirmonitors: watch the folders Recorders write into, read each recording's metadata from the Recorder's own file naming or sidecar, and ingest it as a Call. Component `dirmonitor` in `docs/architecture.md`; `status/` is part of component `support`.

## Ownership

- `watcher.go`: `Service` (`NewService`, `Start`, `Reload`, `Status`, `Forget`): one goroutine per active `dirmonitors` row, which recovers from a panic and records why it stopped. `NewService` takes `Deps` (an alias of `ingest.Deps`).
- `watch_loops.go`: the two ways to watch: fsnotify with a per-file `debouncer` of at least 2 s, or a `poller` scanning every `delay` ms (at least 500) that handles each file once and forgets files once they are gone.
- `handle_file.go`: `handleFile`, one file's steps in order: the claim (a file of a recording already being handled, or just handled, is left alone), confinement (`resolveInside`), the extension filter, the parser, the mask, companion confinement, the size and timestamp checks, then `ingestCall`, with each outcome recorded in the status; and `openWithinDir`.
- `claims.go`: `claims`, the recordings being handled, keyed by monitor and file name: `claim` takes all of a recording's files or none, and `release` keeps a recording with a sidecar claimed for `pairMemory` (a minute), so the report of its other file is ignored.
- `folder_ingest.go`: `ingestCall`: applies the monitor's fixed System and Talkgroup (`destination` and `apply`: their radio numbers, looked up from the row IDs the monitor stores; a Talkgroup link also names its System; none for Trunk Recorder), checks the parsed IDs, finds a System known only by its label (one label at a time under `labelMu`, creating it with the next free ID when `autoPopulateSystems` is on, and trying again up to `systemCreateAttempts` when another creator takes that ID), hands the Call to `ingest` as `folderCall` with a `folderAudio` (opened through `openWithinDir`, typed by `mimeFromExt`), turns a missing System or Talkgroup into the monitor's error, then deletes the source and sidecar through an `os.Root` when `delete_after` is set.
- `parsers.go`: `ParsedCall`, `ParseFunc` and `parserForType` (one parser per `type`), the generic fallback that `proscan` also uses, and the shared helpers `modTime`, `positiveInt` and `matchedInt`.
- One file per Recorder: `parse_trunkrecorder.go` (JSON sidecar plus its audio, whichever arrives last), `parse_sdrtrunk.go` (ID3 tags, else `<system>_<talkgroup>_<unix>` file names), `parse_airband.go` (RTLSDR-Airband: time and frequency from the name), `parse_dsdplus.go` (name and date-named folder; system ID by mode).
- `id3.go`: a minimal ID3v2.3/v2.4 reader for the Artist, Title and Comment frames SDRTrunk writes (Latin-1, UTF-8 or UTF-16).
- `mask.go`: `ParseMask` (a `#TOKEN` mask such as `#DATE_#TIME_#TG` read against a file name; also the admin's mask tester, wired in `cmd/server`), `ApplyMaskValues` (one small applier per token family on `maskValues`), and `ExpandMask`/`TokensFromCall`, which only tests use.
- `status/status.go`: `Tracker` and `Snapshot`: each monitor's state (`watching`, `polling`, `stopped`), last error, last file and its result, and Calls ingested in 24 h, for the admin.
- `*_test.go`: internal-package tests; `concurrent_ingest_test.go` handles a Trunk Recorder pair's two files, and two calls on a new Talkgroup, at the same moment (on a file database: an in-memory one is private to each connection); `claims_test.go` covers `claims`; `companion_confinement_test.go` covers sidecar and audio siblings that escape the folder; `ingest_golden_test.go` checks what each kind of recording becomes against `testdata/ingest_golden.json`; `destination_test.go` covers `destination`; `watch_loops_test.go` runs both watch loops against a real folder; `parser_cases_test.go` builds real ID3 tags (v2.3 and v2.4, each text encoding) and covers DSD+ system IDs by mode.

## Local Contracts

- Every file is resolved through symlinks and must lie inside the watched folder, the companion files a parser picks included (`openWithinDir`, through `os.OpenRoot`); deletes go through an `os.Root` of the folder (Security Rule 6).
- A parser returns `(nil, nil)` to skip a file (for example a sidecar whose audio hasn't arrived) and reads only files; it never touches the database. It applies the monitor's frequency, but never its System and Talkgroup links: those are row IDs, which only `destination` can turn into radio numbers, after the mask.
- A mask fills only fields the parser left empty, except the date and time, which it replaces when it has both `#DATE` and `#TIME`.
- Every ingest step after parsing is `internal/ingest` (docs/adr/0017), shared with the upload endpoints; this package keeps only what is folder-specific. The golden test is how a change to what a folder Call stores shows up.
- A recording is handled once: its files are claimed before the audio checks and ingest, because the watcher reports each file and handles each report on its own goroutine.
- Each monitor's goroutine recovers from a panic, so one bad file can't stop the service. `Reload` is serialised and restarts every watcher under the application context from `Start`, never a request's.
- `status` imports nothing from the project, so `internal/admin` can read it without importing the watcher; a nil `Tracker` records nothing.

## Work Guidance

- Go rules: `.github/conventions/go.md`; tests use `t.TempDir()` for every folder (`.github/conventions/testing.md`).
- A new Recorder type is a `parse<Name>` function in its own `parse_<name>.go`, a case in `parserForType`, and parser tests in `parsers_test.go`.

## Verification

- `cd backend && go test ./internal/dirmonitor/...`
- `scripts/check.sh` for everything.

## Child DOX Index

None.
