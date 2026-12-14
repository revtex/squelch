# backend/internal/audio

## Purpose

Everything done to a Call's audio after it arrives: storing the recording, converting it with FFmpeg in a bounded worker pool, duplicate detection, pruning old Calls, and the go-whisper transcription pipeline. It is the `audio` component in `docs/architecture.md`.

## Ownership

- `processor.go`: `Processor` (`Store` for multipart uploads; `StoreFile` and `StoreReader` for folder-monitor files); `convertStored`, which runs the conversion and keeps the right file; `createUniqueFile`.
- `worker.go`: `ConversionMode` (the `audioConversion` setting, 0–3); `EncodingPreset` (the `audioEncodingPreset` setting) and its helpers (`IsValidEncodingPreset`, `ParseEncodingPreset`, `OutputExt`, `OutputMIME`); `WorkerPool`; `ffmpegArgs`; and the startup probes `CheckFFmpeg` and `CheckLibFDKAAC`.
- `probe.go`: `ProbeDurationMs`, which uses ffprobe and returns the length in milliseconds (the unit a Call stores), or 0 when it can't tell. `probe_internal_test.go` tests it.
- `duplicate.go`: `IsDuplicate`.
- `pruner.go`: `PruneLoop`, an hourly loop that deletes Calls older than the `pruneDays` setting together with their files.
- `transcriber.go`: `TranscriberPool`, the go-whisper HTTP client (`/api/whisper/transcribe`, `/api/whisper/model`) with retries on transient errors; the job and result types; `sidecarUnreachable` and `isTransientError`.
- `transcriber_manager.go`: the `Transcriber` interface, `TranscriberManager` (hot reload, backlog, dispatcher, reachability probe, `Retry`, `Requeue`), and `JobRecorder`, which `admin.TranscriptionJobRecorder` implements.
- `export_test.go`: exposes `ffmpegArgs` to the external tests as `FfmpegArgs`.
- `*_test.go`: `*_internal_test.go` and `pruner_test.go` are internal (`package audio`); the rest are external (`package audio_test`). `convert_collision_test.go` uses a shell-script stand-in for FFmpeg and skips without a POSIX shell.

## Local Contracts

- FFmpeg and ffprobe run through `exec.CommandContext` with an argument slice. Conversion arguments come only from `ffmpegArgs`, which uses the mode, the preset and paths this package chose (Security Rule 7).
- Stored names go through `filepath.Base` and refuse `..`. A recording lands in `<recordings>/YYYY/MM/DD/` (UTC), and the path returned and stored with the Call is relative to the recordings folder.
- A stored file never overwrites another recording. `createUniqueFile` opens with `O_EXCL` and adds a random suffix on collision. The conversion output name is reserved before FFmpeg runs, because FFmpeg is called with `-y`.
- With conversion off, or an unknown mode, the original file is kept. After a successful conversion the original is removed. If conversion fails, both the original and the reserved output are removed and an error is returned.
- MP3 presets write `.mp3` (`audio/mpeg`). Every other preset writes `.m4a` (`audio/mp4`) with the `ipod` muxer and `+faststart`, so the index comes first. HE-AAC presets need an FFmpeg with libfdk_aac, and the admin refuses them when `CheckLibFDKAAC` is false.
- `IsDuplicate`: a window of 0 or less turns detection off. Otherwise a Call is a duplicate if it has the same system, talkgroup and timestamp as an existing Call (so re-imports are idempotent), or if another Call on that system and talkgroup lies within ± the window (at least 1 s).
- The pruner deletes a file only when its resolved path stays inside the recordings folder (Security Rule 6). It works in batches of 500, and its query skips Calls that have a bookmark or a shared link.
- go-whisper is reached only over HTTP, through `safehttp.Client` (Security Rules 7 and 14). The base URL must be http or https, a response body is read up to 10 MB, and error bodies are cut to 512 characters.
- `TranscriberManager.Submit` runs on the upload request path and never waits for go-whisper. Jobs go into an in-memory backlog of 10,000. When the backlog is full, the Call is recorded as skipped and `ErrTranscriptionBacklogFull` is returned. `Retry` waits for room in the pool, and `Requeue` waits behind live Calls.
- When go-whisper stops answering, transcription stays on. Calls wait in the backlog, and a probe checks every 30 s and resumes sending when it answers. Calls shorter than `transcriptionMinDurationMs` are skipped unless the job is forced.
- Every worker and loop is bound to a context. `TranscriberPool` closes its results channel after all its workers exit. `Reload` cancels the old pool and starts a new one with 2 workers. The conversion pool has `runtime.NumCPU()` workers and a queue 4× that size.

## Work Guidance

- A missing FFmpeg or go-whisper turns its feature off with a log line; nothing here may stop the server for that reason (root `AGENTS.md`, helper programs are optional).
- `transcriber_manager.go` is over the 450-line limit and is listed in `scripts/quality-baseline.json`. Put new code in a new file rather than growing it.
- Tests use `t.TempDir()` for recordings and an in-memory database for `IsDuplicate` and the pruner. Tests for FFmpeg and go-whisper use stand-ins (a shell script, an `httptest` server), never the real programs (`.github/conventions/testing.md`).

## Verification

- `cd backend && go test ./internal/audio/...`
- `cd backend && go test -race ./internal/audio/...` after changing a pool or the manager.
- `scripts/check.sh` for everything.

## Child DOX Index

None.
