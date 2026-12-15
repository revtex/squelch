# frontend/src/features/scanner

## Purpose

The Listener screen at `/` and `/scanner`, part of the `web` component. Here a Listener hears Calls in LIVE or BKGND, chooses a Selection, sets HOLD and AVOID, and searches, bookmarks and shares past Calls. The folder name is older than the product name; CONTEXT.md calls this the listener UI and keeps "scanner" out of new names.

## Ownership

- `Scanner.tsx`: the page, a default export that `main.tsx` lazy-loads.
  - Redirects to `/setup` or `/login` based on the setup status and the token.
  - Opens Search filtered by the `?system=` and `?talkgroup=` row ids.
  - Expires AVOID entries every 10 s.
  - Reads cached display prefs from sessionStorage.
  - Turns LIVE off and resets the display when the Listener leaves the page.
  - Offers BKGND only to a signed-in Listener on a mobile platform.
- `scannerSlice.ts`: the `scanner` state.
  - It holds LIVE, pause, HOLD (System or Talkgroup), the AVOID list, the current Call, RECENT (5 Calls), the listener count, the connection status and the display config.
  - It also holds the Selection (`tgSelection`, `tgSelectionReady`), BKGND (`backgroundAudio`, `streamState`), and transcripts that arrive before their Call.
  - `configReceived` turns true only after a real `scanner.config` frame.
  - `callReceived` copies System and Talkgroup labels from the config into the Call.
  - `setConfig` caches the display prefs in sessionStorage `squelch-display-prefs`.
- `callsSlice.ts`: the `calls` state (Search filters, page, sort, bookmarked-only, download mode) and the `searchCalls` endpoint (`GET /calls`).
- `shareSlice.ts`: the share endpoints.
  - `getSharedCall`, which `shared-call` uses.
  - `shareCall` and `unshareCall` (`/calls/:id/share`).
  - The admin's shared-link list and delete.
- `types.ts`: `Call` and `TranscriptionSegment`.
- `index.ts`: the public barrel. It exports the three slices and `types.ts`; components and hooks stay private.
- `hooks/useScanner.ts`: the page's main hook. It mounts `useWebSocket` and `useAudioPlayer`. It owns the switch between LIVE and BKGND: it suspends `audioPlayer`, starts `streamPlayer` inside the same user gesture, and ties `streamCues` to the stream's clock.
- `hooks/useAudioPlayer.ts`: connects the `audioPlayer` callbacks (current Call, playing, Queue length) to the slice and filters the Queue when HOLD turns on.
- `hooks/useTGSelectionSync.ts`: keeps the Selection and AVOID list in sync.
  - Signed in, it uses `/listener/tg-selection` with a `version` field. After a 409 it retries with the server's version, up to twice, then makes up to five delayed retries.
  - Anonymous, it uses localStorage `squelch-tg-selection-<?id=>`.
  - It is mounted on the page so it runs while the panel is closed.
- `hooks/useKeypadBeeps.ts`: picks the keypad beep style. It uses the account preference when signed in, otherwise localStorage `squelch-keypad-beeps`, otherwise the instance default.
- `hooks/useActiveUnit.ts`: finds the Unit transmitting now from the Call's `sources` JSON and the playback position.
- `hooks/usePlaybackPosition.ts`: samples the seconds played in the current Call 10 times a second, and provides `formatElapsed`.
- `components/LEDPanel.tsx`: the top bar: branding (the `SQUELCH` wordmark by default), the connection LED, and the ⋮ menu (theme, keypad beeps, bookmarks, admin, change password, about, sign in or out).
- `components/ThemePicker.tsx` and `components/KeypadBeepsPicker.tsx`: the two pickers in that menu.
- `components/DisplayPanel.tsx`: the display.
  - Top: clock, counts, System and tag, and the Talkgroup name, made smaller until it fits.
  - Below: frequency and TGID, site and Unit, and the HOLD, AVOID and PATCH badges with error and spike counts.
  - Also the bookmark and share buttons.
- `components/TranscriptPanel.tsx`: the transcript inside the display: a timeline and a three-line window that follows playback.
- `components/BookmarkButton.tsx`: the star toggle.
- `components/ControlToolbar.tsx`: volume, replay, play/pause and skip, and the mode row (LIVE, BKGND, HOLD, AVOID, SELECT, SEARCH).
- `components/HistoryPanel.tsx`: RECENT, where each row replays its Call.
- `components/SelectTGPanel.tsx`: a full-screen panel for setting the Selection by System, group and tag, and for managing the AVOID list.
- Search, full-screen and paged, by System, Talkgroup, group, tag, date and transcript:
  - `components/SearchPanel.tsx`: the header and the query; it puts the parts below together.
  - `components/searchFilters.ts`: the rules, with no React (unit-tested): each list filter offers only what the other picks leave (`availableChoices`), picks no longer offered are dropped (`droppedChoices`), the query (`searchQueryParams`), the header's count (`activeFilterCount`), and a result as a playable Call (`searchResultToCall`).
  - `hooks/useSearchFilterOptions.ts`: applies those rules to the config and the `calls` state, and drops stale picks once the config has arrived.
  - `components/SearchFilters.tsx`: the sidebar, one small component per filter. `components/SearchFilterParts.tsx`: its store-free pieces (`BoxSection`, `ChecklistFilter`).
  - `components/SearchResults.tsx`: the pager and the virtual list. `components/SearchCallRow.tsx`: one row, which can play, download, bookmark and share.
- `components/BookmarksPanel.tsx`: a drawer on the right with the signed-in Listener's bookmarked Calls.
- `components/ShareCallButton.tsx`: shares a Call from a list row and shows the link.
- `*.test.ts`, `*.test.tsx`: Vitest tests beside the file they cover.

## Local Contracts

- Files in this feature import each other by relative path. Everything else imports the feature through `@/features/scanner`.
- The barrel exports only data (slices, endpoints, types). `app/store.ts`, `app/audioListenerMiddleware.ts`, `shared-call` and the `shared/` exception files import it. Adding a component or hook to it would pull UI into those files and risk an import cycle through `app/store.ts`.
- `app/audioListenerMiddleware.ts` applies LIVE, HOLD, AVOID and the Selection to incoming Calls, and `useAudioPlayer.ts` applies HOLD to the Queue. If a mode's meaning changes, update the slice, the middleware and that hook together.
- Calls play only through `audioPlayer`: queued by `callReceived`, or played at once with `audioPlayer.playNow` from search, bookmarks and RECENT. Components never create an `<audio>` element.
- BKGND is mobile only (CONTEXT.md). It starts only from a user gesture, so `backgroundAudio`, `streamState` and `isPaused` are never restored when the page loads. In BKGND the server owns the timeline (ADR 0004), so the Queue count shows a dash.
- A signed-in Listener's Selection is stored on the server. Never change it as a side effect (CONTEXT.md). Every write carries the last `version`, and the server answers 409 if that version is out of date. Before `configReceived` and `tgSelectionReady` turn true, don't treat a missing config as "nothing disabled".
- Browser storage goes through `@/shared/utils/storage`. The Selection key includes the `?id=` value, so each browser instance keeps its own Selection.
- Transcript text and Talkgroup labels render as plain text (react.md, Security). Download names go through `sanitizeDownloadFilename`.

## Work Guidance

- The layout spec is the Scanner page part of react.md's "UI Design Principles", and its Audio section covers playback. Where react.md says SelectTG and Search slide in from the sides, the code uses full-screen panels.
- Use the CONTEXT.md words: Call, System, Talkgroup, Unit, Selection, AVOID, LIVE, BKGND, Queue. Never "channel".
- Two files here are already over the 450-line limit and listed in `scripts/quality-baseline.json`: `components/DisplayPanel.tsx` and `components/SelectTGPanel.tsx`. Move code out of them into new files in `components/` instead of adding to them.

## Verification

- `cd frontend && pnpm test src/features/scanner`
- `cd frontend && pnpm test src/app/audioListenerMiddleware.test.ts src/shared/services/audio` when playback or the LIVE/BKGND rules change
- `cd frontend && pnpm exec tsc --noEmit && pnpm lint`
- `scripts/check.sh`

## Child DOX Index

None.
