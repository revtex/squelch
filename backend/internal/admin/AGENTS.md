# backend/internal/admin

## Purpose

The admin's business logic, independent of any transport. Every admin operation is a method on `Operations`: users and sessions, radio data, settings, forwarding, backups, transcription, connections and address blocks. `internal/ws` serves them over the admin WebSocket, and the HTTP import handlers reuse the CSV parsers. It is the `admin` component in `docs/architecture.md`.

## Ownership

- `operations.go`: package doc; `Operations`, `New` and `Deps`; the interfaces it is given (`EventSink`, `Reloader`, `TranscriberReloader`); `UserError`; the settings key sets (`allowedSettingKeys`, `SensitiveSettingKeys`, `serverOnlySettingKeys`); `remapSystemsJSON`; and the `map*` response mappers.
- `caller.go`: `WithCaller`, which puts the calling admin connection and device in the context, and `callerFrom`, which reads them back.
- `users.go`: `UsersList` (with live connections and devices), `UsersCreate`, `UsersUpdate` (password reset, sign-out), `UsersDelete`; `checkPassword` (8–128 characters).
- `connections.go`: live connections, signed-in devices (refresh families), connection history, `ConnectionsDisconnect`, `SessionsRevoke`, `UsersSignout`; the helpers `signOutEverywhere`, `audit` (writes a line to the `logs` table, shown in Admin → Logs) and `callerName`; GeoIP country lookup.
- `lockouts.go`: lists and clears sign-in lockouts held by `auth.RateLimiter`.
- `ipblocks.go`: `IPBlocksList`, `IPBlocksCreate`, `IPBlocksDelete` (docs/adr/0008).
- `api_keys.go`: lists API keys with their usage; creates, updates, rotates and deletes them. A rotated key keeps working for `rotationGrace` (24 h).
- `systems.go`, `talkgroups.go`, `units.go`, `groups.go`, `tags.go`: create, update and delete for the radio data. Systems also have reorder and the auto-populate skip list (`SystemsBlock`, `SystemsUnblock`); talkgroups have `TalkgroupsBulk`. A group or tag that talkgroups use is deleted only when the request says where those talkgroups go.
- `tgimport.go`: `ParseTalkgroupCSV` (Squelch, rdio-scanner and RadioReference formats, up to `MaxImportRows`; `ErrEmptyImport`) and `PreviewTalkgroupImport`.
- `import_apply.go`: what the talkgroup and unit imports share: the modes (fill, overwrite, skip), `ImportTarget`, `ImportResult`, reading the wizard's request and checking the System.
- `tgimport_apply.go`: `ImportTalkgroups`, the one talkgroup import (docs/adr/0018) for the wizard's `TalkgroupsImport` and the HTTP API: groups and tags matched without regard to case, first row wins, then the audit and the broadcasts.
- `unitimport_apply.go`: `ImportUnits`, the one unit import (docs/adr/0019) for the wizard's `UnitsImport` and the HTTP API: first row wins, blank cells leave a field alone, then the audit and the `units.updated` event.
- `labelimport_apply.go`: `ImportGroups` and `ImportTags`, the one group and tag import (docs/adr/0020) for the wizard's `GroupsImport` and `TagsImport` and the HTTP API: names matched without regard to case, every label checked before anything is written, then the audit and the event.
- `csvimport.go`: parse and preview for unit and label (group and tag) CSVs (`ParseUnitCSV`, `PreviewUnitImport`, `ParseLabelCSV`, `PreviewLabelImport`), also called by `internal/handler/admin/imports`.
- `settings.go`: `ConfigGet`, `ConfigUpdate`, `checkSetting` with its `settingRanges` and `settingChoices`, and `ApplyLoginLimits`.
- `storage.go`, `storage_unix.go`, `storage_windows.go`: `Storage`, the storage figures on the Settings page. The recordings-folder walk is cached for `storageTTL` and refreshed in the background; `volumeSpace` is per platform.
- `shared_links.go`: lists, revokes and restores (same token) shared links, and revokes expired ones; the expiry comes from the `sharedLinkExpiry` setting.
- `dirmonitors.go`: folder monitor create, update, delete and restart, and the mask tester. Runtime status comes through `MonitorStatus`. `linkedMonitors` and `reloadUnlinkedMonitors`: a System or Talkgroup delete that clears a monitor's link restarts the monitors and sends `dirmonitors.updated`.
- `filesystem.go`: `FSDirectories`, the folder picker.
- `downstreams.go`, `webhooks.go`: forwarding targets (create, update, delete, test) through `Forwarder`. `sealSecret` and `sealOptionalSecret` encrypt secrets for storage, and `WebhooksSample` shows a webhook's signed payload.
- `exports.go`: `ExportConfig` (the configuration backup download), plus CSV exports of talkgroups, units, groups and tags.
- `backup.go`: the backup file shape (`backupFile`), `checkBackupSecrets`, `BackupPreview` (a per-table diff by natural keys), `BackupCounts`, and pre-restore snapshots.
- `imports.go`: `ImportConfig`, the restore (merge or replace), as steps: `readRestore` (parse, secrets, transaction support), `prepareRestore` (the review count, the brokers as they were, the pre-restore snapshot), `applyRestore` (the transaction), `reloadAfterRestore` and `announceRestore` (events, audit line). Also the backup's flat row types and `restoredPassword`.
- `restore.go`: `restore`, one restore inside its transaction: the old→new ID remaps and the rows to keep per table; `write` runs the table steps in link order. Settings, groups and tags (`labelKind`), Systems, Talkgroups, Units and brokers; `remapped` translates a file ID or drops the link.
- `restore_access.go`: the restore steps for users, API keys, folder monitors, Downstreams and Webhooks.
- `restore_remove.go`: `removeAbsent`, Replace's prune of each table the file carries (`removals`, in order), through the generic `prune`; `pruneSystems` counts what a System's cascade takes.
- `backup_tr.go`: Trunk Recorder brokers in a backup, and `TRInstanceSync`, which reconnects them after a restore.
- `transcription.go`: go-whisper status and test; model list, download, cancel and delete; the job list; retry; stats. Also `TranscriptionJobRecorder` (writes the `transcription_jobs` rows), `ApplyTranscriptionMinDuration` and `PruneTranscriptionJobs`.
- `transcription_recovery.go`: `TranscriptionRecovery`, which hands back Calls a restart left queued and retries Calls that failed because go-whisper could not be reached.
- `logs.go`: `LogsAudit` (the audit trail), `AuditRetentionDays`, `PruneAuditTrail`.
- `*_test.go`: internal (`package admin`), run against an in-memory database. `monitor_links_test.go`: deleting a System or Talkgroup a monitor points at. `restore_golden_test.go` restores one backup in six scenarios and checks every table, result, reload, event and audit line against `testdata/restore_golden.json`; regenerate it with `-update-golden` only for a change meant to be seen. `newTestOperations` in `settings_test.go` is the shared fixture; `whisperStub` in `transcription_test.go` stands in for go-whisper; `transcription_jobs_test.go` covers the job list, its recorder and retry, with `fakeTranscriber` standing in for the pool.

## Local Contracts

- An operation has the signature `func (o *Operations) Name(ctx, params json.RawMessage, callerID int64) (any, error)`. `internal/ws/admin_router.go` maps each wire name (`users.list`, ...) to one, and those names are a protocol the frontend depends on.
- Input errors are returned as `UserError`, and the admin sees the text as written, so it must never contain a secret. Any other error reaches the client only as `internal error`. Wrap internal errors with context.
- The package does not import `internal/ws`, `internal/handler` or Gin. It reaches the hub only through `EventSink`, and `DisconnectAnonymous` when the sink has it. Its imports stay within the `admin` row of the Components table.
- `Events` and every field of `Deps` may be nil. Use the nil-safe wrappers (`broadcastAdminEvent`, `broadcastCFG`, `disconnectByUser`) or the dependency's own nil-safe methods (`ipblock.Matcher`, `connections.Registry`). Otherwise check before use and refuse with a `UserError`, as `DownstreamsTest` does.
- After a write, broadcast the matching `<thing>.updated` admin event and reload the services that read those rows (`reloadDirMonitors`, `reloadDownstreams`, `reloadWebhooks`, transcription `Reload`). A settings change also calls `broadcastCFG`. Anything that can change `publicAccess` calls `enforcePublicAccess`, which drops anonymous listeners once public access is off (Security Rule 9).
- Write operations add an audit line naming the acting admin (`o.audit`, `o.callerName`). Today that covers password resets, sign-outs, API keys, lockouts, blocks, settings, radio data, forwarding, shared links, transcription, backups and restores; a new write operation does the same. `UsersCreate` and `UsersDelete` write to `slog` only.
- Changing, disabling or deleting a user revokes that user's access tokens (`auth.Tokens`) and ends their connections. Disabling also revokes their refresh families. User id 1, the primary admin, cannot be deleted, disabled or changed to listener, and no admin can delete their own account.
- Stored secrets are not sent back to clients. API keys are stored only as `auth.HashAPIKey` and listed by fingerprint; the plain key is returned once, on create or rotate. Downstream keys, webhook secrets and broker passwords appear only as `has*` flags. `jwtSecret`, `configBackupLastAt` and `seed.LabelsSeededKey` are server-only: they never appear in `ConfigGet` or in a backup. `SensitiveSettingKeys` are write-only: `ConfigGet` leaves them out (Security Rule 11). `ConfigUpdate` encrypts those settings on write and shows them as `[REDACTED]` in logs and audit lines (Security Rules 5 and 12).
- A new setting must be added to `allowedSettingKeys`, or `ConfigUpdate` rejects it and a restore drops it. If the value has a range or a fixed set of choices, add it to `settingRanges` or `settingChoices`. A new secret setting also goes in `SensitiveSettingKeys` and in `TestSensitiveSettingKeys_Documented`.
- Multi-row writes run in one transaction on `Deps.SQLDB` with `Queries.WithTx`. With no `SQLDB` the operation fails rather than writing piecemeal.
- Restores: a file is refused if it holds `enc::` values this server's key cannot read. The live configuration is written to `<database folder>/backups/pre-restore-*.json` (0600; the newest 10 are kept) before the transaction starts. Settings are only upserted, never removed. Replace deletes rows only from the tables the file carries. A folder monitor keeps no special case: Replace removes every monitor the file lacks, as the review lists them. Backups carry no password hashes, so restored users get a random password nobody knows.
- Outbound calls to go-whisper go through `safehttp` (`transcriptionHTTP`, Security Rule 14). Model ids must match `modelIDPattern`.
- `FSDirectories` lists folders only, needs an absolute path, and hides dot-folders and system folders at the root (`hiddenTopLevelDirs`).
- The only package-level mutable state is in `transcription.go`: the `downloads` map (a model download outlives the request that started it) and the `retryHandover` flag.

## Work Guidance

- A new admin operation goes here and is registered under its wire name in `internal/ws/admin_router.go`. Settle the request and response shape first (`CONVENTIONS.md` § Change ordering).
- `backup.go`, `operations.go` and `transcription.go` are over the 450-line limit and are listed in `scripts/quality-baseline.json`. Don't grow them: put new work in a new file and list it under Ownership.
- Tests build `Operations` with `newTestOperations(t, encryptionKey)` and seed rows through `db.Queries`.

## Verification

- `cd backend && go test ./internal/admin/...`
- `cd backend && go test ./internal/ws/...` when an operation's wire name, result or error changes (`admin_router_test.go`).
- `scripts/check.sh` for everything.

## Child DOX Index

None.
