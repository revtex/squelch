# backend/internal/trmqtt

## Purpose

The in-process MQTT subscriber for the Trunk Recorder MQTT status plugin. It runs one supervised broker connection per enabled Instance (`tr_instances` row), keeps that Instance's live status in memory, and passes `tr.*` events to the admin. It is the `trmqtt` component in `docs/architecture.md`; `docs/tr-mqtt-guide.md` is the user guide.

## Ownership

- `messages.go`: package doc; `MaxPayloadBytes` (256 KB) and `ErrOversize`; the plugin's frame types (`RatesFrame`, `RecordersFrame`, `CallsActiveFrame`, `CallStartFrame`, `CallEndFrame`, `SystemFrame`, `SystemsFrame`, `ConfigFrame`, `PluginStatusFrame`, `MessageFrame`, `UnitFrame`); `UnitEventKind`; and the decoders `decode` and `decodeUnit`.
- `client.go`: `ClientConfig` and `Client`, one autopaho connection (`Start`, `Stop`, `AwaitConnection`); `dispatch`, which enforces the payload cap; `tlsConfig`; `redactURL`.
- `subscriber.go`: maps topics to handlers for one Client. `topicSpecs` lists what to subscribe to, `handle` routes a frame, `decodeAndCheck` adds the instance-id guard, and `unitKindFromTopic` reads a unit topic.
- `manager.go`: `Manager` (`Start`, `Stop`, `Add`, `Update`, `Remove`, `Reconnect`, `Snapshot`, `Subscribe`), event fan-out (`emit`), broker password decryption, and the `last_seen_at` touch.
- `snapshot.go`: `Snapshot` and `SnapshotView`, the per-Instance live state with bounded history.
- `ringbuf.go`: `Ring[T]`, a bounded ring buffer that is safe for concurrent use.
- `events.go`: `EventType` (the `tr.*` names) and `Event`.
- `enrich.go`: `Querier`, the three sqlc methods the Manager uses; `Enricher` and its default `noopEnricher`. No real lookups are wired, and `cmd/server` passes nil.
- `metrics.go`: package counters and `Metrics()`.
- `test_connect.go`: `TestConnect`, the admin's one-shot "test connection". This is production code, not a test.
- `*_test.go`: all internal (`package trmqtt`). `integration_test.go` starts an in-process broker (`github.com/mochi-mqtt/server/v2`) on 127.0.0.1; the rest are unit tests with fake queriers and emitters.

## Local Contracts

- MQTT carries status only, never audio. `topicSpecs` subscribes to the base status topics, plus the unit and message topics when they are set. The message topic ends in `/message` (singular), whatever the plugin's README says.
- Payloads over `MaxPayloadBytes` are dropped and counted, and the log line gives the size and never the contents. Decoding uses `json.Number`, so large ids keep their precision, and unknown fields are ignored.
- A frame whose non-empty `instance_id` differs from the row's `instance_id` is dropped and counted (`dropMismatch`). A frame with no `instance_id` is accepted.
- The broker password is read from `password_enc` and decrypted with the server's encryption key (`enc::`, Security Rule 12). A plaintext value is accepted with a warning. The password is never logged, is cleared from `ClientConfig` once `Start` hands it to autopaho, and never appears in a `TestConnect` error. Broker URLs are logged through `redactURL`. TLS verification is skipped only when the row asks for it.
- Clients run under the Manager's start context, not the request that added them, so a client added by an admin request keeps running after the request ends. Reconnects belong to autopaho, with a 5 s backoff and a 10 s connect timeout by default.
- `Subscribe` supports a single consumer: `cmd/server`'s `relayTREvents`, which broadcasts each event to admin pages under its `EventType` name. The events channel holds 256 events; when it is full the oldest is dropped and `tr.warn.lag` is emitted. With no subscriber, events are discarded. The channel is never closed, because a late client callback could still send on it.
- `EventType` values are the admin WebSocket topics that `frontend/src/features/admin/trunk-recorder/trMqttSlice.ts` handles. Renaming one breaks the Trunk Recorder page.
- Live state stays in memory, with fixed caps: 5000 unit events, 1000 messages, 1500 rate samples and 64 system frames per Instance. The only database write is `tr_instances.last_seen_at`, made on data events and at most once every 30 s per Instance.
- The Manager does not read the `trMqttEnabled` setting. The admin REST handler in `internal/handler/admin/trmqtt` enforces it.
- Imports only `internal/auth` and `internal/db` from this module (Components table).

## Work Guidance

- Keep `docs/tr-mqtt-guide.md` in step with any change to topics, Instance fields or what is stored. `.github/conventions/docs.md` treats a guide that doesn't match the code as a bug.
- Transport tests use the in-process broker in `integration_test.go` (`startBroker`) rather than a real one (`PROJECT_LAYOUT.md` § 4.1).

## Verification

- `cd backend && go test ./internal/trmqtt/...`
- `cd backend && go test -race ./internal/trmqtt/...` after changing the Manager's or Client's concurrency.
- `scripts/check.sh` for everything.

## Child DOX Index

None.
