# frontend/src

## Purpose

The React single-page app, which is the `web` component in `docs/architecture.md` together with `frontend/sw.ts`. This doc covers the entry point, styles, store, shared RTK Query `api`, the `shared/` layer, type barrels, fonts, and the two small features `setup/` and `shared-call/`. The admin, scanner and auth features each have their own doc.

## Ownership

- `main.tsx`: the entry point. Before the first render it applies the stored theme and connects the audio player's 401 recovery to `refreshSession`. It runs `useAuthInit` and `useTokenRefresh` and shows a spinner until `authReady`. It lazy-loads the pages: `/` and `/scanner` (Scanner), `/login`, `/setup`, `/admin/*` and `/call/:token`.
- `index.css`: loads Tailwind and DaisyUI (built-in themes off) and imports `admin.css`. It holds the `@font-face` rules for the bundled fonts and the font tokens (`font-sans` Selawik, `font-mono` JetBrains Mono, `font-sign` Big Shoulders Display). It exposes theme-owned colours as Tailwind colours (`base-content-dim`, `lcd-*`, `admin-*`). It defines the seven `squelch-*` DaisyUI themes, the custom utilities, and the classes for the Listener display (`.lcd-display`, `.lcd-head`, `.lcd-sign`, `.lcd-dither`, …).
- `admin.css`: the admin's look (ADR 0010). It restyles DaisyUI classes under `.admin-ui` in the `utilities.admin` cascade layer and mixes the `--admin-*` role colours from the active theme.
- `test-setup.ts`: Vitest setup. It loads the jest-dom matchers and stubs `AudioContext`, which jsdom lacks.
- `app/store.ts`: the Redux store, with the `api`, `scanner`, `calls`, `auth` and `trMqtt` reducers. The audio listener middleware runs first and `api.middleware` last. It exports `RootState`, `AppDispatch`, `useAppDispatch` and `useAppSelector`, and re-exports `trMqttReducer` so test stores can mount it.
- `app/api.ts`: the one `createApi`. Its base URL is `/api/v1` and it sends `state.auth.token` as a Bearer token. It declares every tag type and the setup, bookmark and legacy-usage endpoints. It also defines `refreshSession()`, the single-flighted `POST /api/v1/auth/refresh`. After a 401 the base query refreshes the session and retries the request once; if the refresh fails, it clears the credentials.
- `app/audioListenerMiddleware.ts`: runs on `callReceived`. In LIVE it applies HOLD (Talkgroup, then System), AVOID and the Selection, then queues the Call in `audioPlayer`. In BKGND it applies only the Selection and AVOID and passes the Call to `streamCues` for its lock-screen label.
- `shared/hooks/useTheme.ts`: the seven themes and `applyStoredTheme`. The choice is per browser, in localStorage `squelch-theme`.
- `shared/hooks/useWebSocket.ts`: manages the listener WebSocket. It waits for the setup status, then connects with the token, or anonymously when public access is on. On `session.expired` it refreshes the session.
- `shared/hooks/index.ts`: barrel for both hooks (callers import the files directly).
- `shared/services/ws/client.ts`: `wsClient`, the listener socket on `/api/v1/ws/listener`. On open it sends the token as `[token]`. It parses each `type`d frame and dispatches it to the scanner and auth slices, and skips repeats among the last 100 Call ids. It reconnects with backoff and jitter (30 s at most), and right away when the page becomes visible, gets focus or comes back online.
- `shared/services/ws/adminClient.ts`: `adminWsClient`, the admin socket on `/api/v1/ws/admin`. `request(op, params)` matches each reply by `reqId` and times out after 30 s. `on(topic)` subscribes to `admin.event` topics, and connection status arrives on the `__status__` topic.
- `shared/services/audio/player.ts`: `audioPlayer`, the LIVE Queue and the single `HTMLAudioElement` for per-Call audio (`/api/v1/calls/:id/audio`, authenticated by the `os_session` cookie). It handles play-now, replay, skip, volume and download, and retries a Call once after auth recovery.
- `shared/services/audio/streamPlayer.ts`: `streamPlayer`, the BKGND player for `/api/v1/listener/stream` (ADR 0004).
- `shared/services/audio/streamCues.ts`: `streamCues` holds each Call's label until the stream clock reaches that Call's `stream.cue` offset.
- `shared/services/audio/beep.ts`: the keypad beeps (`uniden`, `whistler`), played through Web Audio.
- `shared/services/download/filename.ts`: `sanitizeDownloadFilename` cleans a server-supplied file name before it goes on `<a download>`.
- `shared/types/`:
  - `api.ts`: setup status and the legacy-usage report.
  - `config.ts`: System, Talkgroup and display config from `scanner.config`.
  - `ui.ts`: `AvoidEntry`.
  - `ws.ts`: the frame unions for both channels.
  - `index.ts`: the barrel.
- `shared/utils/storage.ts`: `readStored`, `writeStored` and `removeStored`, which never throw when storage is blocked.
- `shared/utils/platform.ts`: `isIOS`, `isAndroid` and `isMobilePlatform`. The last decides whether BKGND is offered.
- `types/index.ts`: the transitional `@/types` barrel, which re-exports `shared/types/*` and `types/admin.ts`. It is still the most used type import.
- `types/admin.ts`: the admin DTOs for admin REST and WebSocket payloads.
- `assets/fonts/`: the bundled WOFF2 fonts (Selawik, JetBrains Mono, Big Shoulders Display Black, IBM Plex Sans and Mono). Each family's SIL OFL licence is in a `*-ofl.txt` file beside it.
- `features/setup/Setup.tsx`: the first-run page. It creates the admin account (`POST /setup`, password at least 8 characters, must match the confirmation) and goes to `/login`. It redirects to `/` once setup is done. `index.ts` is an empty barrel.
- `features/shared-call/SharedCall.tsx`: the public `/call/:token` player. It loads the Call through `useGetSharedCallQuery` from the scanner barrel and plays only a same-origin `/api/shared/<token>/audio` URL.
- `features/shared-call/appHandoff.ts`: builds the "open in app" link (`squelch://`, or `intent://` on Android) and refuses any token that is not a UUID (ADR 0007). `index.ts` is an empty barrel.
- `features/.gitkeep`: a placeholder file.
- `*.test.ts`, `*.test.tsx`: Vitest tests beside the file they cover.

## Local Contracts

- `eslint.config.js` enforces these import rules with `no-restricted-imports`. They check `@/` paths only.
  - Code outside a feature imports it through its barrel only: `@/features/<name>` or `@/features/<name>/index`. `@/features/<name>/<file>` fails lint, even from inside the same feature. That is why each feature imports its own files by relative path (`./`, `../`).
  - Admin sub-feature barrels (`@/features/admin/<sub>`) and anything under `@/features/admin/_shell/` are allowed. `@/features/admin/<sub>/<file>` is not.
  - `shared/**` may not import `@/features/*` or `@/pages/*`. The exceptions are `services/audio/player.ts`, `services/audio/streamCues.ts`, `services/ws/client.ts`, `services/ws/adminClient.ts`, `hooks/useWebSocket.ts`, `types/ws.ts` and their tests. These may import the `@/features/auth` and `@/features/scanner` barrels. Extending that list loosens a rule, which needs the user's OK first (root AGENTS.md).
  - `main.tsx` is exempt. It imports the pages and the auth hooks by direct path, so page code doesn't load through the barrels and form a cycle with `app/store.ts`.
  - No rule covers `app/`. `store.ts` imports the scanner, auth and `admin/trunk-recorder` barrels, and `api.ts` imports auth types, so `app` and the features import each other (`docs/architecture.md`, Decisions). Lint does not check the `features → shared → app` direction in CLAUDE.md.
- There is exactly one `createApi`, in `app/api.ts`. Features add endpoints with `api.injectEndpoints` in their own slice files. A new tag type goes into `tagTypes` in `api.ts`.
- Every token refresh goes through `refreshSession()`. Callers either call it directly or call `/auth/refresh` through the base query, which forwards to it.
- WebSocket frames are parsed only in `shared/services/ws/`. Components get listener data from Redux and admin data from `adminWsClient.request` or `on`.
- Each listener frame `type` needs a `case` in `client.ts`. The `switch` ends in a `never` check, so a new member of `WsListenerInbound` without a `case` fails `tsc`.
- `wsClient`, `adminWsClient`, `audioPlayer`, `streamPlayer` and `streamCues` are module singletons. Never create a second instance, or a second `<audio>` element for queued Calls.
- All browser storage goes through `shared/utils/storage.ts`, under keys that start with `squelch-`.
- Server-supplied file names go through `sanitizeDownloadFilename`. Check a server-supplied URL the way `SharedCall.tsx` does before using it.

## Work Guidance

- Follow `.github/conventions/react.md` for code and `.github/PROJECT_LAYOUT.md` §3 for where files go. Its File Layout, WebSocket, Audio and Key Behaviours sections still name `src/hooks/`, `src/services/`, `src/pages/` and `src/app/slices/`, which no longer exist. The tree described here is the current one.
- New code imports types from `@/shared/types` or the owning feature, not from `@/types`.
- Palettes change in squelch-mobile's design tokens first and are then regenerated (react.md). Change the admin's look only in `admin.css` (ADR 0010). The wordmark stays in capitals in `font-sign` (ADR 0011).
- A slice moves to `shared/` only when two or more features need it (PROJECT_LAYOUT §3.3).
- Three files here are already over the 450-line limit and listed in `scripts/quality-baseline.json`: `shared/services/audio/player.ts`, `shared/services/audio/player.test.ts` and `types/admin.ts`. Don't grow them.

## Verification

- `cd frontend && pnpm exec tsc --noEmit`
- `cd frontend && pnpm test src/app src/shared src/features/setup src/features/shared-call`
- `cd frontend && pnpm lint` (also checks the import rules)
- `scripts/check.sh`

## Child DOX Index

- [features/admin/AGENTS.md](features/admin/AGENTS.md): the admin dashboard: the `Admin.tsx` page, the `_shell/` chrome, and one sub-feature per admin tab.
- [features/scanner/AGENTS.md](features/scanner/AGENTS.md): the Listener screen: LIVE and BKGND playback, Selection, HOLD and AVOID, search, bookmarks and sharing.
- [features/auth/AGENTS.md](features/auth/AGENTS.md): sign-in, the in-memory `auth` slice, the session restore and refresh hooks, and the Listener account endpoints.
