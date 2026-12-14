# backend/internal/stream

## Purpose

The server-side background audio stream (BKGND mode, docs/adr/0004). It gives each stream listener one continuous MP3 stream, with silence between Calls, so playback survives a locked phone. It is the `stream` component in `docs/architecture.md`.

## Ownership

- `mp3.go`: package doc; the canonical stream format (`streamSampleRate`, `streamBitrate`, `streamChannels`, `ContentType`); MPEG Layer III frame-header parsing (`parseFrameHeader`); `splitFrames`, which cuts encoder output into whole frames; and `frameDuration`.
- `encoder.go`: `canonicalArgs`, the FFmpeg argument list; `runFFmpeg`; `encodeFile`, which turns a Call's recording into frames; and `encodeSilence`, which makes the idle filler.
- `manager.go`: `Manager` (`New`, `Start`, `Ready`, `Notify`, `Serve`, `DisconnectUser`, `DisconnectJTI`, `SetConnections`, `SetCuePublisher`), the per-listener frame queue, the tuning constants, and the hooks it is built with (`Call`, `CallSource`, `Filter`, `CuePublisher`).
- `*_test.go`: internal (`package stream`). `encoder_test.go` skips its FFmpeg tests when `ffmpeg` is not on PATH (`requireFFmpeg`); `manager_test.go` swaps `Manager.encode` so it never needs FFmpeg.

## Local Contracts

- Every source, silence included, is transcoded to one format: 22.05 kHz mono 32 kbps MPEG-2 Layer III, with `-reservoir 0`, no Xing header and no ID3 tag. Frames from different sources are concatenated, so they must all share these parameters, and with the bit reservoir off each frame stands alone. Change the format only as a whole. `TestCanonicalArgs_DisablesTheBitReservoir` guards the reservoir flag.
- The only module package this imports is `internal/connections` (Components table). Database lookup, path containment and the listener's Selection come in from outside: `internal/handler/stream`'s `NewManager` supplies the `CallSource` (which confines the audio path to the recordings folder, Security Rule 6) and the `Filter`.
- `Filter` runs once per listener per Call and is never cached, because listeners retune their Selection all the time.
- `Notify` does nothing when nobody is listening. Otherwise it transcodes a Call once and gives the same frames to every listener the filter admits.
- Each listener's backlog is capped at `maxQueueSeconds` (120 s). Past the cap, the oldest queued audio is dropped.
- `Serve` sends `primeSeconds` of silence first, then one frame per frame period. It sends a Call's cue when that Call's first frame is dequeued, not when it is queued. The offset is the frame position times the period. The cue is published from its own goroutine so it never stalls the pacing.
- `Start` runs FFmpeg once, for the silence. If it fails, the stream stays off (`Ready` is false) and `cmd/server` does not hook `Notify` to the hub. `Ready` and `Notify` are safe on a nil `*Manager`.
- Each stream is in the connection registry as `connections.KindStream` from connect to disconnect. `DisconnectUser` and `DisconnectJTI` end streams with `connections.ReasonSignout` when an account or session is revoked.
- FFmpeg runs through `exec.CommandContext` with arguments built only by `canonicalArgs` (Security Rule 7).

## Work Guidance

- Read docs/adr/0004 before changing how BKGND behaves. The server owns the timeline, so lock-screen next and previous cannot work, and the Queue count means nothing in this mode.
- `.github/conventions/testing.md` asks a new concurrency primitive for a success test, a context-cancel test and a backpressure test. `manager_test.go` has each kind.

## Verification

- `cd backend && go test ./internal/stream/...`
- `cd backend && go test -race ./internal/stream/...` after changing the manager's locking or goroutines.
- `scripts/check.sh` for everything.

## Child DOX Index

None.
