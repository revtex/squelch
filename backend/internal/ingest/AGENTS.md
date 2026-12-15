# backend/internal/ingest

## Purpose

Turning a recording into a Call, for every way one arrives: the legacy and v1 upload endpoints (`internal/handler/calls`) and the folder monitors (`internal/dirmonitor`). Component `ingest` in `docs/architecture.md`; why it exists is docs/adr/0017.

## Ownership

- `ingest.go`: `Service` (`New(Deps)`), `Deps` (Queries, Processor, and the optional Hub, Notifier, Transcriber), `Call` (what the caller parsed: IDs, `TalkgroupInfo`, time, the nullable metadata, `APIKeyID`, the `Audio`, and `MayUseSystem` for an API key's scope), `Audio` (`Store`, `Type`), `Outcome` and `Result`, `ErrStoreAudio`, `CallEvent` and `Notifier` (the forwarding services' event and interface), and `Ingest`, which runs the steps in order.
- `resolve.go`: find or create the System (`autoPopulateSystems`) and the Talkgroup (the System's `AutoPopulateTalkgroups`), fill an existing Talkgroup's empty fields (`backfill`), the blacklist, and `ResolveGroupID` and `ResolveTagID` (find or create by label through a `labelTable`; the CSV import uses them too).
- `store.go`: the duplicate check (`disableDuplicateDetection`, `duplicateDetectionTimeFrame`), storing the audio (`audioConversion`, `audioEncodingPreset`; probes the length when none was sent) and inserting the Call.
- `publish.go`: after the insert: Units from the sources list and the talker alias, the CAL broadcast to listeners allowed the Talkgroup, the accepted log line, the forwarding event (with Group and Tag labels), and the transcription job.
- `lists.go`: `fillFromLists` (the Unit, talker alias and error and spike counts Trunk Recorder sends only inside its sources and frequencies lists), and the Unit upserts from the sources list.
- `lists_test.go`: the list readers, the blacklist, `needsBackfill` and the CAL payload. End-to-end behaviour is pinned by the golden tests in `handler/calls` and `dirmonitor`.

## Local Contracts

- `Ingest` never writes a reply or reads a request: callers parse their input into a `Call` and turn the `Result` into their own answer. An error means a step failed (wrapped with `ErrStoreAudio` when it was storing the audio); every refusal is an `Outcome`, never an error.
- Steps run in this order, and a refusal stops them before anything is stored: System (and `MayUseSystem`), blacklist, Talkgroup, duplicate check, store, insert, then publish. Nothing after the insert can refuse the Call.
- Nothing here waits on another service: an upload's reply goes out only when its handler returns, so transcription is queued, not run.
- When an insert of a System, Talkgroup, Group or Tag fails, the row is looked up again and used: another Call may have created it at the same moment (`systemCreatedMeanwhile`, `talkgroupCreatedMeanwhile`, `labelTable.create`). Only a row that still isn't there is an error.
- A value the Recorder sent is never replaced: `fillFromLists` fills only empty fields, and `backfill` only a Talkgroup's empty ones.
- Every log line for a step starts `ingest:` and carries `via` (`legacy`, `v1`, `folder`).

## Work Guidance

- Go rules: `.github/conventions/go.md`. A new step goes in the file for its stage and into `Ingest`'s order, not into a caller.
- A change to what a Call stores or sends shows in both golden files (`internal/handler/calls/testdata/ingest_golden.json`, `internal/dirmonitor/testdata/ingest_golden.json`); regenerate them with `-update-golden` only for a change meant to be seen, and read the diff first.

## Verification

- `cd backend && go test ./internal/ingest/ ./internal/handler/calls/ ./internal/dirmonitor/`
- `scripts/check.sh` for everything.

## Child DOX Index

None.
