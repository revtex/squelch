# 0017. One ingest path for every way a Call arrives

- **Status:** Accepted
- **Date:** 2026-12-14

## Context
A recording reaches Squelch three ways: the legacy rdio-scanner upload
(`POST /api/call-upload`), the native v1 upload (`POST /api/v1/calls`) and the
folder monitors. Each turned it into a Call with its own copy of the same steps:
find or create the System and Talkgroup, apply the blacklist and the duplicate
check, store the audio, insert the Call and its Units, broadcast it, pass it to
Downstreams and Webhooks, and queue it for transcription.

The copies were large (`PostCallUpload` 494 lines, `PostCallUploadV1` 476,
`ingestCall` 387) and had drifted. Folder-monitor Calls never got the talker
alias, the error and spike counts, or the Unit the uploads take from a Trunk
Recorder sources and frequencies list, though Trunk Recorder's sidecar carries
them. The docs asked that a change to one copy be made to the other two, which
nothing checked.

## Decision
A new component, `ingest` (`backend/internal/ingest`), owns the steps from
"here is a Call" to "it is stored and everyone has been told". It depends on
`audio`, `db`, `forwarding` and `ws`, which its callers already used.

Each way in keeps what is really its own:

- The upload handlers read their form (their own field names, rdio-scanner's
  417 key test on the legacy endpoint, RFC 3339 on v1), check the API key's
  rate and System scope, and turn the `Outcome` into their own reply.
- The folder monitor parses the Recorder's files, finds a System known only by
  its label, and deletes the files afterwards when asked.

`ingest.Ingest` returns an `Outcome` (Accepted, Forbidden, SystemNotFound,
TalkgroupNotFound, Blacklisted, Duplicate) and an error for a failed step, and
logs each step once, with a `via` field naming the way in.

## Consequences
One place to change how a Call is ingested, and folder-monitor Calls now carry
the same fields as uploaded ones. The upload replies did not change: a golden
test (`handler/calls/testdata/ingest_golden.json`) pins both endpoints' replies,
the rows they store and the forwarding event, and a second one
(`dirmonitor/testdata/ingest_golden.json`) pins the folder monitor's. Log lines
for these steps changed wording (`ingest: ...` with `via`), which the admin's
Logs page shows.

## Alternatives considered
- **Merge only the two upload handlers inside `handler/calls`.** Smaller, with
  no new component, but the folder monitor may not import `internal/handler`,
  so it would have kept its third copy and its missing fields.
- **Leave the copies and test them against each other.** Keeps every path
  unchanged, but the drift this ADR describes happened under exactly that rule.
