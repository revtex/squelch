# frontend/src/features/admin

## Purpose

The admin dashboard at `/admin/*`: the frame (sidebar, top bar, phone dock, command palette) and one sub-feature folder per panel. Part of the `web` component in `docs/architecture.md`.

## Ownership

- `Admin.tsx`: the routed page, lazy-loaded by `main.tsx` as `@/features/admin/Admin`. Redirects to `/login` without a token, shows Access Denied to a non-admin, mounts `useAdminWebSocket`, wraps the page in `.admin-ui`, `NavigationGuardProvider` and `ToastProvider`, and draws the Shell: sidebar with nav badges, top bar with the Ctrl K search and socket status, phone dock and More sheet, and the nested `<Routes>`. Old paths (`activity`, `downstreams`, `webhooks`, `options`) redirect; unknown ones go to `/admin/overview`.
- `index.ts`: empty barrel (`export {}`); nothing outside imports the admin through it.
- `Admin.test.tsx`: the auth gate, sidebar, More sheet, command palette, socket status, sign-out and the unknown-path redirect.
- `_shell/`: the chrome and primitives every panel uses; not a panel itself. `index.ts` re-exports all of it.
  - `useAdminWebSocket.ts`: connects `adminWsClient` while an admin is signed in, refreshes the token when the socket reports it expired, sends `tr.*` events to `trunk-recorder`'s slice, and turns `<x>.updated` topics into RTK Query tag invalidations.
  - `useAdminWsOps.ts`: every admin WebSocket operation as a typed hook (`useListUsersQuery`, `useCreateApiKeyMutation`, …), grouped by area. `useWsQuery.ts` holds the base hooks (`useWsQuery`, `useWsMutation`, `useLazyWsQuery`) with RTK-Query-shaped results, topic refetch (one topic or several), polling and skip. The System list refetches on `talkgroups.updated` and `units.updated` too, since each System carries those counts.
  - `useAdminWsStatus.ts`: the socket's Live / Reconnecting / Offline state for the top bar.
  - `adminSlice.ts`: not a Redux slice. RTK Query endpoints injected into the shared `api` for the multipart import and import-preview uploads (talkgroups, units, groups, tags), the one admin write that can't go over the socket.
  - `nav.ts`: `NAV_GROUPS` (the five sidebar groups, labels, short labels, icons, palette keywords), `NAV_ITEMS`, `DOCK_ITEMS` (the phone bar's four).
  - `CommandPalette.tsx`: the Ctrl K search over pages, users, talkgroups, API keys, settings, folder monitors and downstreams; a row opens the page with `?open=<id>`.
  - `useNavigationGuard.tsx`: the unsaved-changes guard (`setGuard`, `requestNavigation`) and its confirm dialog.
  - Page primitives: `PageHeader`, `Card`, `DataTable` (sorting, paging, ticked rows, card layout under 640 px), `DetailsPanel` (with `PanelSection`, `FactList`), `InlineConfirm`, `ActionButton`, `OpenButton`, `FilterChips` (and `ToggleChips`, chip classes), `SearchBox`, `StatTile`/`StatGrid`, `Notice`, `Field` (with `SettingRow`, `SwitchRow`, `Segmented`), `SystemPicker`.
  - Hooks: `useToast.tsx` (provider and `useToast`, with undo), `useDetails.ts` (open row and focus return), `useOpenParam.ts` (`?open=<id>`), `useHour12.ts` (the 12-hour clock setting), `useNow.ts`, `useElementWidth.ts`.
  - `format.ts`: dates, times, durations, "ago", bytes, plurals, date inputs.
- `overview/`: the **Overview** landing page.
  - `OverviewPanel.tsx`: needs attention, service health, tiles, calls chart, busiest talkgroups, recent admin activity.
  - `attention.ts`: pure rules for the attention list, health pills and sidebar badges (`navBadges`), with their thresholds.
  - `useOverviewSources.ts`: gathers the lists those rules read; exports `OverviewDataContext` and `useOverviewData`.
  - `chart.ts` (series filling, peak, average), `CallsChart.tsx` (SVG area chart with a text summary).
- `trunk-recorder/`: the **Trunk Recorder** page (MQTT status of Instances).
  - `TrunkRecorderPanel.tsx`: instance switcher in the URL, connection banner, tiles, tabs; `InstancePanel.tsx` and `InstanceForm.tsx` edit an Instance's broker settings, `instanceFormBody.ts` builds the REST bodies.
  - Tabs: `DashboardTab`, `CallsTab`, `RecordersTab`, `UnitsTab`, `MessagesTab`, `ConfigTab`.
  - `trMqttSlice.ts`: the Redux slice that reads every `tr.*` event and snapshot into a capped per-Instance view; registered in `app/store.ts` through the barrel. `useTrMqtt.ts` holds its selector hooks.
  - `trMqttApi.ts`: RTK Query endpoints for `/admin/tr/instances`. `types.ts`: Instance and event shapes. `trunk.ts`: tabs, Instance state, row extraction from the plugin's loose JSON, CSV. `format.ts`: display helpers. `useFreeze.ts`: pause a live list.
  - `index.ts` exports the panel by name, the slice and its actions, `useListTrInstancesQuery`, `useTrMqttState`, `instanceState`.
- `logs/`: the **Logs & audit** page.
  - `LogsPanel.tsx`: Server log and Audit trail tabs, level and range filters, follow, download. `LogDetails.tsx`: one line in full.
  - `useAdminLogs.ts`: log, audit and level-count queries over the socket (its own small query hook, with live polling). `logLines.ts`: parsing, chips, related links, text export.
- `users/`: the **Users** page.
  - `UsersPanel.tsx`: the table, filters and bulk actions. `UserForm.tsx`, `UserDetails.tsx`, `ResetPasswordForm.tsx`: create, inspect and act on one user. `LockoutsCard.tsx`: addresses the sign-in limiter holds.
  - `status.ts`: user status, filters, system labels, search, `generatePassword`.
- `connections/`: the **Connections** page.
  - `ConnectionsPanel.tsx`: Live, Signed-in devices, History and Blocked addresses tabs (`LiveTab`, `DevicesTab`, `HistoryTab`, `BlocksTab`). `ConnectionDetails.tsx` and `BlockAddressDialog.tsx`: the side panels.
  - `useConnectionActions.ts`: disconnect, sign out device, sign out everywhere, block. `selection.ts`: what the details panel shows per row kind. `format.ts`: kind labels and badges, reasons, user-agent to device label. `place.ts` and `Country.tsx`: GeoIP country, flag and credit (ADR 0009). `types.ts`: the History link callback.
- `api-keys/`: the **API keys** page.
  - `ApiKeysPanel.tsx`: table and filters. `ApiKeyForm.tsx` (with `useKeyForm.ts`), `ApiKeyDetails.tsx`: create, edit, disable, rotate, delete.
  - `NewSecretPanel.tsx`: the one showing of a new or rotated secret, with a test command and recorder snippets; `CopyField.tsx`. `keys.ts`: status, filters, search, `testCommand`, `trunkRecorderSnippet`.
- `shared-links/`: the **Shared links** page. `SharedLinksPanel.tsx` lists shared Calls with revoke, restore and revoke-expired.
- `systems/`: the **Systems & talkgroups** page.
  - `SystemsPanel.tsx`: the page and the systems list card; `SystemDetail.tsx`: the chosen System's header and its three tabs; `SystemOverlays.tsx`: the side panel's forms and details.
  - `useSystemsPage.ts`: the chosen System from the address (or a group or tag link), its talkgroups and units, and one-change-at-a-time busy and error state. `systemOps.ts`: every change the page makes, one small factory each, and reordering. `systemsPage.ts`: the pure parts, with unit tests.
  - `SystemList.tsx` (with reordering), `SystemForm.tsx`; `SystemActions.tsx`: the chosen System's header buttons, whose Import and Export work on units on the Units tab and on talkgroups elsewhere (`csvEntityFor`).
  - `TalkgroupsTab.tsx` (table, filters, bulk change), `TalkgroupDetails.tsx`, `TalkgroupForm.tsx`, `TalkgroupFields.tsx`; `UnitsTab.tsx` (with `UnitForm`); `BlockedTab.tsx`. Import opens `tools`' `ImportWizard`.
  - `systems.ts`: tabs, LED colours, titles, search, form state and input mapping, and `csvEntityFor`.
- `groups-tags/`: the **Groups & tags** page. `GroupsTagsPanel.tsx` holds two `LabelCard.tsx` lists, edited in place, with a reassign-on-delete question.
- `transcription/`: the **Transcription** page.
  - `TranscriptionPanel.tsx`: connection banner, tiles, and the `SettingsTab`, `ModelsTab` and `JobsTab` (Recent jobs) tabs.
  - `transcription.ts`: languages, the whisper.cpp model catalogue, model rows, job labels. `useModelDownloads.ts`: download progress from `transcription.download.*` events.
- `dir-monitor/`: the **Folder monitors** page.
  - `DirMonitorPanel.tsx`, `DirMonitorDetails.tsx`, and `DirMonitorForm.tsx`: the create and edit panel, which switches to the folder browser and holds unsaved changes against navigation.
  - `DirMonitorFields.tsx` (the fields the chosen recorder type uses), `MaskField.tsx` (the filename-mask tester), `FolderBrowser.tsx` (walks the server's folders).
  - `dirMonitorForm.ts`: the form's values to and from a monitor (`fromMonitor`, `toValues`), with unit tests.
  - `monitors.ts`: recorder types, mask tokens, state badges, filters, summaries.
- `forwarding/`: the **Forwarding** page (Downstreams and Webhooks tabs).
  - `ForwardingPanel.tsx`, `TargetDetails.tsx`, `DownstreamForm.tsx`, `WebhookForm.tsx`, `SystemsPicker.tsx`.
  - `targets.ts`: tabs, names, delivery state, filters, test results. The barrel also exports `deliveryState` and `targetName` for `overview`.
- `settings/`: the **Settings** page.
  - `SettingsPanel.tsx`: every server Setting in named groups, saved together from one bar, with storage and trusted-address lines.
  - `settings.ts`: the group and row definitions (`GROUPS`), validation, change tracking, and `SETTINGS_INDEX` for the command palette. `useActiveSection.ts`: which group is on screen.
- `tools/`: the **Backup & import** page.
  - `ToolsPanel.tsx`: configuration backup and restore, radio data CSV export and import, RadioReference enrichment, API docs.
  - `RestorePanel.tsx` (review, mode, typed RESTORE), `ImportWizard.tsx` (one wizard for talkgroups, units, groups, tags and RadioReference; exported for `systems`), `tools.ts` (review and restore helpers), `RowActions.tsx` (a radio-data row's Import and Export, named for their data).
- `dashboards/`: `DashboardsPanel.tsx` only redirects old `/admin/activity` links to Overview or Trunk Recorder.
- `*.test.ts`, `*.test.tsx`: Vitest tests beside the file they cover.

## Local Contracts

- Panels reach each other only through a sub-feature's `index.ts` barrel (`@/features/admin/<x>`); `_shell` and its files are open to every panel. Inside a sub-feature, files import each other with `./`. eslint (`frontend/eslint.config.js`) enforces both.
- Admin reads and writes go over the admin WebSocket through the hooks in `_shell/useAdminWsOps.ts`. Each op name matches one in `backend/internal/ws/admin_router.go`; a list query passes its `<x>.updated` topic so it refetches when the server announces a change. HTTP is used only for file uploads (`_shell/adminSlice.ts`), Trunk Recorder Instances (`trunk-recorder/trMqttApi.ts`), legacy upload usage (`useGetLegacyUsageQuery` in `app/api.ts`), and the API docs session in `ToolsPanel.tsx`.
- `useAdminWebSocket` runs once, in `Admin.tsx`. An RTK Query cache fed over HTTP stays fresh only if its topic is in that hook's topic-to-tag map.
- Only `trMqttSlice.ts` reads `tr.*` payloads; Trunk Recorder components read through the `useTrMqtt.ts` selectors.
- The Shell calls `useOverviewSources` once and shares it through `OverviewDataContext`. Sidebar badges, the top bar's ingest time and the Overview read it with `useOverviewData` instead of fetching again.
- Details, forms and confirmations open in `DetailsPanel`; destructive actions ask with `InlineConfirm`, never a browser dialog. Feedback goes through `useToast`.
- A form with unsaved changes registers `useNavigationGuard().setGuard`. Sidebar, dock, More sheet and palette navigation all go through `requestNavigation`.
- Page state worth linking (tab, range, filter, chosen System or Instance) lives in the URL's search params. `?open=<id>` opens a row's details through `useOpenParam`; the command palette depends on it for users, talkgroups, API keys, folder monitors and downstreams.
- A new section needs a `NavItem` in `_shell/nav.ts` (sidebar, More sheet, palette and page title read it) and a `<Route>` in `Admin.tsx`.
- Secrets stay write-only in the UI (Security Rules 5 and 12): an API key's secret is shown once, in `NewSecretPanel`, right after create or rotate; a blank downstream key or webhook secret keeps the stored one; an Instance password is kept (omitted), cleared (`""`) or set.
- The token and role checks in `Admin.tsx` are only for the UI; the server enforces admin access (Security Rules 1 and 8).

## Work Guidance

- Follow `.github/conventions/react.md` for code style, and `.github/PROJECT_LAYOUT.md` §3 for where files go: a sub-feature has a `<Name>Panel.tsx` root, a one-line `index.ts` barrel and colocated tests.
- A new admin operation starts on the backend (`internal/admin`, then `internal/ws/admin_router.go`), then gets a hook in `_shell/useAdminWsOps.ts`. Don't add RTK Query endpoints for admin CRUD.
- Admin server types come from `@/types` (`src/types/admin.ts`); types used by one panel stay in that sub-feature (`connections/types.ts`, `trunk-recorder/types.ts`).
- Keep decisions in the sub-feature's plain `.ts` helpers (`keys.ts`, `monitors.ts`, `targets.ts`, `attention.ts`, `settings.ts`, `trunk.ts`, …) and test them; components render.
- Panel tests mock `@/features/admin/_shell` with `importOriginal` and override the op hooks they use; components that subscribe to the socket directly mock `@/shared/services/ws/adminClient`.
- The admin's look is `src/admin.css` (ADR 0010); write DaisyUI classes and the `admin-*` colours in panels.
- `Admin.tsx`, `_shell/useAdminWsOps.ts`, `forwarding/ForwardingPanel.tsx`, `logs/LogsPanel.tsx`, `settings/SettingsPanel.tsx`, `tools/ImportWizard.tsx`, `trunk-recorder/trMqttSlice.ts` and `users/UsersPanel.tsx` (and three test files) are over 450 lines and held by `scripts/quality-baseline.json`: they may not grow, so split by responsibility before adding to them.
- A user-visible panel change updates `docs/admin-guide.md`, whose panel names match the labels in `_shell/nav.ts`.

## Verification

- `cd frontend && pnpm test src/features/admin`
- `cd frontend && npx tsc --noEmit && pnpm lint`
- `scripts/check.sh` for everything.

## Child DOX Index

None.
