# React / TypeScript conventions

**Applies to:** `frontend/**` — components, hooks, Redux slices, services, and frontend tests.

Part of the conventions set — see [CONVENTIONS.md](../CONVENTIONS.md) for the
shared rules and [PROJECT_LAYOUT.md](../PROJECT_LAYOUT.md) for structure.

## Working in this area

- Read before writing: read the component you're editing plus any parent that passes props or dispatches actions. Use Grep when tracing symbol usage.
- Implement the requested change directly. State assumptions when ambiguous and proceed.
- Validate changes with `npx tsc --noEmit` from `frontend/`. Run `pnpm test` when you've touched tested code paths.
- Prefer editing existing components and hooks over creating new ones. New files need a clear reason.
- Use DaisyUI component classes, not custom CSS. Use `@/` path alias for imports from `src/`.
- Keep output focused: short summary, files touched as clickable links, any follow-ups. Skip restating the diff.
- Follow the conventions below as hard constraints — strict TS (no `any`), RTK Query for all server data, JWT never in `localStorage`.

## Tech Stack

- React 18 with TypeScript strict mode
- Vite 6 as the build tool
- DaisyUI 5 components (Tailwind CSS 4 component library)
- Tailwind CSS 4 via `@tailwindcss/vite` for styling (seven dark DaisyUI themes, picked per browser)
- Redux Toolkit + RTK Query for state and server data
- React Router DOM 7 for client-side routing
- `@tanstack/react-virtual` for virtual scrolling in the Listener's Search list
- `lucide-react` for icons (stroke-based, tree-shakeable — never ship the full icon pack)
- Service Worker (`frontend/sw.ts`) for PWA app-shell caching — nothing builds, registers, type-checks or lints it yet
- Vitest + React Testing Library + `@testing-library/user-event` + jsdom for unit tests
- Prettier formats every file (`pnpm format`, checked by `pnpm format:check` and `make lint`); settings in `.prettierrc.json`, printWidth 100
- ESLint 10 with `typescript-eslint`, `react-hooks`, `react-refresh` plugins; `--max-warnings 0` is the bar
- pnpm as the package manager

## Conventions

### General

- All components are function components with named TypeScript props interfaces (`interface FooProps { ... }`)
- Strict TypeScript: no `any`, no `@ts-ignore`; use `unknown` + narrowing instead of `any`
- Use `@/` path alias for imports from `src/`; no relative `../../` chains
- One component per file; filename matches the exported component (`FooPanel.tsx` exports `FooPanel`)
- Prefer editing existing components over creating new ones. New files need a clear reason (new route, new admin panel, or a reusable primitive used by 2+ callers)
- Do not add new dependencies without clear justification — stdlib React + existing deps first

### Styling

- Use DaisyUI component classes (`btn`, `card`, `modal`, `table`, `input input-bordered`, `toggle`, `badge`, `toast`, `menu`, `stats`, `dropdown`, `tooltip`, `range`) — do not hand-roll equivalents
- Compose with Tailwind utilities; never write custom CSS unless a truly unique visual requires it
- The admin restyles DaisyUI in one place, `src/admin.css`, scoped to `.admin-ui` (ADR 0010). Keep writing DaisyUI classes in admin pages and change their look there, not per page. In the admin, use `text-base-content-dim` for secondary text and the `admin-*` colours (`border-admin-line`, `bg-admin-ok-bg`, `text-admin-warn-fg`, …), not `text-base-content/60` or `border-base-300`
- Theming: `data-theme="squelch-<name>"` on `<html>` (`classic` default, plus `midnight`, `graphite`, `ember`, `moss`, `plum`, `ash`); palette tokens (`base-100`, `primary`, `secondary`, `error`, plus the theme-owned `base-content-dim` and `lcd-*` colours) only — no raw hex in components. The palettes are generated from squelch-mobile's `design-tokens/tokens.json`; change them there first and regenerate, so the web and the app stay one palette
- Mobile-first responsive on Tailwind's default breakpoints: `sm` (≥640px), `md` (≥768px), `lg` (≥1024px)
- Icons: import from `lucide-react` as individual named imports; never `import * as Icons`

### State and data

- Global state: Redux Toolkit slices live next to the feature that owns them (`features/scanner/scannerSlice.ts`, `features/auth/authSlice.ts`, `features/admin/trunk-recorder/trMqttSlice.ts`) and are registered in `src/app/store.ts`
- Server data: the single RTK Query `api` in `src/app/api.ts`; features attach endpoints with `api.injectEndpoints` from their own slice files — every HTTP call goes through the base API; no raw `fetch` in components or slices. Admin reads and writes go over the admin WebSocket through the hooks in `features/admin/_shell/useAdminWsOps.ts`
- Component local UI state: `useState` / `useReducer` — not Redux
- Derived state: `useMemo` / reselect `createSelector` — never recompute in render
- Never store JWT tokens in `localStorage` or `sessionStorage`. JWTs live in `authSlice` memory only; session persistence is an httpOnly refresh cookie handled by the server
- `localStorage` is allowed for non-sensitive user preferences (an anonymous Listener's Selection, theme, keypad beeps), always through `src/shared/utils/storage.ts` under `squelch-` keys

### WebSocket

- Listener WS client: `src/shared/services/ws/client.ts` (`wsClient`) — singleton on `/api/v1/ws/listener`, dispatches frames to Redux
- Admin WS client: `src/shared/services/ws/adminClient.ts` (`adminWsClient`) — singleton on `/api/v1/ws/admin`, request/response correlation via `reqId`, used by `features/admin/_shell/useAdminWsOps.ts`
- Never parse WS JSON in a component — all message handling happens in the service and results flow through Redux (admin data through `adminWsClient.request` / `on`)
- Reconnect with exponential backoff and jitter (30 s cap); on a `session.expired` frame, refresh the JWT (the single-flighted `refreshSession()` in `src/app/api.ts`) and reconnect with the new token
- Unknown WS messages are logged and ignored, not thrown

### Audio

- `src/shared/services/audio/player.ts` (`audioPlayer`) owns the LIVE Queue and the single `HTMLAudioElement`. Components never create their own `<audio>` element for queued Calls
- `src/shared/services/audio/streamPlayer.ts` (`streamPlayer`) plays the BKGND stream; `streamCues.ts` (`streamCues`) holds each Call's label until the stream reaches it
- `src/shared/services/audio/beep.ts` owns the keypad beeps, played through Web Audio
- Always initialize audio on a user gesture (playback button click, or `audioPlayer`'s first-gesture unlock listeners) — browsers block autoplay otherwise

### Hooks

- Custom hooks live in the feature that uses them (`features/scanner/hooks/`, `features/auth/`, `features/admin/_shell/`, …); cross-feature hooks in `src/shared/hooks/` — one hook per file, filename starts with `use`
- Hook dependencies listed exhaustively; rely on `eslint-plugin-react-hooks`
- Return stable references (memoized handlers) when values will be passed to child components

### Accessibility

- Every icon-only button has `aria-label` or a visually-hidden label
- Modal open/close moves focus correctly (first focusable in, trigger on close)
- Keyboard navigation works for all interactive elements (Tab order, Enter/Space activation)
- `role=` only when semantic HTML is insufficient

### Security

- Never expose JWT, refresh tokens, API keys, or any `enc::` values in console logs or error UI
- Never use `dangerouslySetInnerHTML`. User-generated content (transcript text, talkgroup labels) is rendered as plain text
- Treat every server response as untrusted: validate shape at the RTK Query layer, not in consumers

### Testing

- Co-locate tests: `Foo.test.tsx` next to `Foo.tsx`
- Render with a Redux `<Provider>` + `MemoryRouter` wrapper
- When network needs mocking, mock the RTK Query or admin-op hooks with `vi.mock`, or stub `fetch` with `vi.spyOn(globalThis, "fetch")` (`msw` is not a dependency)
- Never hit the real network or real WebSocket in tests
- `vitest --run` is CI; `vitest --ui` is local exploration

## File Layout

```
frontend/
  index.html                        ← Vite entry; PWA manifest link
  sw.ts                             ← Service Worker (app-shell cache; not built or registered)
  vite.config.ts                    ← Vite config (@/ alias, dev proxy, Vitest settings)
  eslint.config.js                  ← flat ESLint config, including the feature import boundaries
  public/
    manifest.json                   ← PWA manifest
  src/
    main.tsx                        ← React entry, Router, Redux Provider, theme bootstrap, lazy-loaded pages
    index.css                       ← Tailwind + DaisyUI imports, theme definitions, fonts
    admin.css                       ← the admin's look, scoped to .admin-ui (ADR 0010)
    test-setup.ts                   ← Vitest setup (jest-dom matchers, AudioContext stub)
    app/
      api.ts                        ← the single RTK Query api + refreshSession()
      store.ts                      ← Redux store configuration
      audioListenerMiddleware.ts    ← applies LIVE/HOLD/AVOID/Selection, queues Calls in audioPlayer
    features/
      auth/                         ← Login.tsx, authSlice.ts (JWT in memory, auth + Listener account endpoints), useAuthInit.ts, useTokenRefresh.ts
      setup/                        ← Setup.tsx, the first-run page
      shared-call/                  ← SharedCall.tsx, the /call/:token public player; appHandoff.ts
      scanner/                      ← Scanner.tsx (listener page), scannerSlice.ts, callsSlice.ts, shareSlice.ts, types.ts
        components/                 ← LEDPanel, DisplayPanel, TranscriptPanel, ControlToolbar, HistoryPanel, SelectTGPanel, SearchPanel, BookmarksPanel, BookmarkButton, ShareCallButton, ThemePicker, KeypadBeepsPicker
        hooks/                      ← useScanner, useAudioPlayer, useTGSelectionSync, useKeypadBeeps, useActiveUnit, usePlaybackPosition
      admin/
        Admin.tsx                   ← admin dashboard shell (sidebar, top bar, dock, nested routes)
        _shell/                     ← admin chrome and primitives: useAdminWebSocket, useAdminWsOps, useWsQuery, useNavigationGuard, useToast, DataTable, DetailsPanel, CommandPalette, nav.ts, adminSlice.ts (upload endpoints), …
        overview/ trunk-recorder/ logs/ users/ connections/ api-keys/ shared-links/ systems/
        groups-tags/ transcription/ dir-monitor/ forwarding/ settings/ tools/ dashboards/
                                    ← one sub-feature per admin page: <Name>Panel.tsx + index.ts barrel
    shared/
      hooks/                        ← useTheme.ts, useWebSocket.ts (listener WS lifecycle)
      services/
        ws/                         ← client.ts (listener WS), adminClient.ts (admin WS)
        audio/                      ← player.ts (LIVE Queue), streamPlayer.ts (BKGND), streamCues.ts, beep.ts
        download/                   ← filename.ts (sanitizeDownloadFilename)
      types/                        ← api, config, ui, ws (barrel: index.ts)
      utils/                        ← storage.ts, platform.ts
    types/
      index.ts                      ← transitional @/types barrel (shared/types + admin.ts)
      admin.ts                      ← admin DTOs
    assets/fonts/                   ← bundled WOFF2 fonts + their OFL licences
```

## UI Design Principles

The canonical summary. Key points:

- **Dark only** — seven DaisyUI themes shared with the mobile app (Squelch classic default). Block themes draw the display's head (clock, tag, talkgroup name) as a solid ink block over a dithered edge; `squelch-classic` keeps the original pale LCD with scanlines. Fonts are bundled (SIL OFL, licences in `src/assets/fonts/`): Selawik for chrome, JetBrains Mono for the display, Big Shoulders Display Black for the talkgroup name, and IBM Plex Sans and Mono for the admin only
- **Scanner page** — vertically-stacked single column, max-width 672px, 24px padding, laid out like the mobile app:
  - LED bar: branding (left), LED, ⋮ menu (Theme, Keypad beeps, Bookmarks, Admin, Change password, About, Sign in/out)
  - Display panel: ink-block head (clock, counts, system + tag chip, group · label, auto-sized TG name), dither strip, then frequency/TGID, site/unit, and a badge row (HOLD/AVOID/PATCH, E/S chip, bookmark/share, call clock). Type steps up from the phone sizes at `sm`
  - Transcript: inside the display (when `liveTranscriptDisplay` is on) — header with line/speaker count, a duration-weighted timeline, and a three-line window that follows playback
  - Transport: volume (left), replay / play-pause (primary, 64px) / skip, centred
  - Mode row: LIVE (+ BKGND on mobile, joined), HOLD▾, AVOID▾, SELECT, SEARCH — equal cells, wrapping 3 + 2 when narrow; "on" is `success` for LIVE, `primary` otherwise
  - RECENT: up to five one-line rows below the controls, each a button that replays the Call; the Call on the air gets the accent rail, and a talkgroup LED colour becomes its rail
- **Side panels** — SelectTG and Search open as full-screen panels; Bookmarks slides in from the right
- **Admin dashboard** — sidebar (icons from `md`, icons+labels from `lg`; below `md` a bottom dock plus a More sheet) + content area (max-width 1288px)
- **Login/Setup** — centered DaisyUI card (`max-w-sm`, 384px) on `base-100` background
- **Shared call page** — standalone card at `/call/:token` with audio player, transcript, download
- Control toolbar uses DaisyUI `btn`, `btn-circle`, `dropdown`, `tooltip`, `range` — no custom beveled/hardware-style buttons
- Admin UI uses DaisyUI: `table`, `modal`, `toast`, `input`, `select`, `btn`, `badge`, `toggle`, `menu`

## Build and Validation Commands

Before reporting a task done, run the validation loop from `frontend/`:

- `npx tsc --noEmit` — full type-check (must be clean)
- `pnpm lint` — ESLint at `--max-warnings 0`
- `pnpm test` — Vitest when touching tested code paths
- `pnpm build` — run before any change that might affect bundling or the PWA manifest

## Key Behaviours

- On app load: `GET /api/v1/setup/status`; if `needsSetup=true` redirect to `/setup`; `publicAccess` flag determines auth behavior
- Login: `POST /api/v1/auth/login` with username + password; JWT stored in memory (Redux state only); httpOnly refresh cookie enables session persistence; role determines route access
- RBAC: admin role → full dashboard access; listener role → scanner UI only; non-admin users are rejected from admin routes
- Refresh tokens: `useAuthInit.ts` bootstraps session on page load via `POST /api/v1/auth/refresh`; `useTokenRefresh.ts` schedules proactive refresh one minute before JWT expiry; both go through `refreshSession()`; refresh cookie is httpOnly, Secure over HTTPS, SameSite=Lax
- Public access mode: when `publicAccess=true`, scanner opens directly — no login or access code needed; admin routes still require auth
- Listener WebSocket: `useWebSocket.ts` (`src/shared/hooks/`) connects `wsClient`; `call.new` frames dispatch `callReceived` to `scannerSlice`, and `app/audioListenerMiddleware.ts` queues the Call in `audioPlayer`, which fetches its audio from `/api/v1/calls/:id/audio`; binary frames are ignored
- Admin WebSocket: `useAdminWebSocket.ts` + `useAdminWsOps.ts` (`features/admin/_shell/`) use `admin.request`/`admin.response` frames for CRUD and `admin.event` frames for live admin events; most admin operations go through WS, not REST, for lower latency
- Listener auth: the listener socket sends the JWT as its first frame; public-access mode connects without a token
- Audio: `HTMLAudioElement` in `player.ts`; first-in-first-out Queue managed in the service; LIVE queues each Call that passes HOLD, AVOID and the Selection; BKGND plays the server's stream through `streamPlayer`
- Selection: a signed-in Listener's is stored on the server (`/api/v1/listener/tg-selection`, versioned); an anonymous one persists in `localStorage` keyed by `?id=` URL param — enables multiple browser instances with independent selections
- Avoid talkgroup: 30/60/120 min countdown tracked in Redux; the display shows the AVOID badge while it runs
- HOLD SYS / HOLD TG: filter `call.new` Calls so only the held system/talkgroup enters the queue
- Theme: `applyStoredTheme()` in `main.tsx` sets `data-theme` on `<html>` before first render so every route uses the chosen palette; `useTheme.ts` holds the choice (localStorage `squelch-theme`, per browser) and the picker lives in the scanner's ⋮ menu. Retired `squelch-dark`/`squelch-light` values fall back to the default
- Bookmarks: star icon on calls; signed-in users only, persisted to the DB via RTK Query
- Shareable links: share button creates a token via RTK Query and copies `/call/<token>` URL; `SharedCall.tsx` renders a minimal public player for the token
- Transcripts: `TranscriptPanel.tsx` shows the transcript inside the display; `call.transcript` WS frame updates live; search panel supports transcript text search
- The Listener's `SearchPanel` uses `@tanstack/react-virtual` for its list; admin lists page through `_shell/DataTable`
- `sw.ts` caches the app shell (`/`, `/index.html`, then other static requests cache-first), fetches `/api` network-first without writing it to the cache, and passes Call audio straight through; it is not yet built or registered. It never caches authenticated API responses
- PWA manifest enables mobile home screen install with standalone display mode
- Navigation guard (`useNavigationGuard` / `NavigationGuardProvider` in `_shell/useNavigationGuard.tsx`) warns admins before leaving a panel with unsaved form state

## When You Should Push Back

- Asked to use `localStorage` for a JWT or refresh token → refuse, keep JWT in Redux and rely on httpOnly refresh cookie
- Asked to use `dangerouslySetInnerHTML` → refuse, render as text
- Asked to add `any` or `@ts-ignore` → push back, narrow the type properly
- Asked to add a raw `fetch` call outside `src/app/api.ts` → refuse, add an RTK Query endpoint
- Asked to hand-roll a DaisyUI-equivalent component → refuse, use the existing DaisyUI class
- Asked to add a CSS file for a one-off style → refuse, use Tailwind utilities
- Asked to cache authenticated API responses in the Service Worker → refuse, SW only caches app shell
- Asked to add a heavy dependency for functionality that already exists in stdlib React, Redux Toolkit, or the existing deps → push back
