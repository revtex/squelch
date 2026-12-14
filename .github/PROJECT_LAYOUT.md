# Squelch — Project Layout & Conventions

Reference for human contributors and subagents. Terse on purpose. When in doubt, follow the existing tree; when the existing tree contradicts this doc, this doc wins and the tree is the bug.

Companion to [.github/CONVENTIONS.md](CONVENTIONS.md). Per-domain detail lives in [.github/conventions/](conventions/).

---

## 1. Top-level layout

```
squelch/
  backend/         Go binary, sqlc, migrations
  frontend/        React + TypeScript SPA
  docs/            Tracked docs: user guides (listener-, admin-, deployment-, recorder-, tr-mqtt-guide, troubleshooting), architecture.md, features.md, STANDARD.md
  docs/adr/        Architecture Decision Records — numbered, append-only (README.md has the format)
  docs/research/   Committed research notes, primary-sourced (what an ADR cites for evidence)
  docs/plans/      Local-only working notes (gitignored — never reference from tracked files)
  scripts/         check.sh and the checks it runs (quality, licences, changelog, …)
  CONTEXT.md       Domain model — the project's shared vocabulary
  .github/         Workflows, conventions, this doc
  .claude/skills/  Packaged workflows invoked as /<name> (tracked; the rest of .claude/ is not)
  .devcontainer/   Codespaces / dev container
```

Industry analogues: backend follows [golang-standards/project-layout](https://github.com/golang-standards/project-layout) (`cmd/` + `internal/`), frontend follows [Bulletproof React](https://github.com/alan2207/bulletproof-react) (feature-scoped, no shared `utils/` dumping ground).

---

## 2. Backend (`backend/`)

```
backend/
  cmd/
    server/                main package — wires everything, runs the HTTP server
    migrate/               migration CLI (separate binary)
    rekey/                 squelch-rekey: re-encrypts old-scheme `enc::` values (ADR 0006)
  internal/                everything is internal — no public Go API
    admin/                 transport-agnostic admin business logic
    audio/                 FFmpeg pipeline + bounded worker pool
    auth/                  JWT + in-memory revocation, refresh-token and cookie
                           helpers, bcrypt, `enc::` cipher (refresh-family
                           rotation and reuse detection live in handler/auth)
    cli/                   remote CLI commands (login, config-get/set, user-add/remove)
    config/                config loading + validation
    connections/           registry of live connections (sockets + streams) for the admin
    db/                    sqlc-generated code + DB connection
    delivery/              per-target delivery tracker shared by downstream and webhook
    dirmonitor/            filesystem watchers for recorder ingest
      status/              per-monitor runtime state the admin reads (leaf package)
    downstream/            forwarding to other rdio-scanner / squelch instances
    handler/               HTTP handlers (Gin) — feature-scoped
      auth/                /api/v1/auth/*, /api/v1/listener/{tg-selection,preferences}, /api/v1/admin/docs/session
      bookmarks/           /api/v1/bookmarks/*
      calls/               /api/v1/calls/*
      health/              /api/health, /api/v1/health
      setup/               /api/v1/setup/*
      share/               /api/v1/calls/:id/share, /api/v1/shared/:token[/audio]
      stream/              /api/v1/listener/stream
      shared/              DTOs + helpers used across handler subpackages
      admin/               /api/v1/admin/* — one subpackage per feature
        imports/
        legacyusage/
        radioreference/
        transcriptions/
        trmqtt/
      routes/              wiring: RegisterRoutes instantiates handlers and registers
                           every route with its middleware
    geoip/                 country lookup from an operator-supplied MMDB file (geoiptest/: test databases)
    ipblock/               address blocks and the never-blocked trusted list
    logging/               slog setup
    middleware/            Gin middleware (auth, request-id, logging, ratelimit, ip block, CORS, deprecation, v1 envelope); gin.Recovery() is added in cmd/server
    safehttp/              HTTP client with SSRF-style defaults (no redirects, timeouts, opt-in private-address block; callers cap bodies)
    secrets/               readability check for stored `enc::` values at startup
    seed/                  default rows (settings, groups, tags), inserted if missing on every start
    static/                frontend `dist/` embed via go:embed
    stream/                continuous server-encoded audio stream (background listening)
    trmqtt/                trunk-recorder MQTT status ingest
    webhook/               webhook sender (generic signed JSON, Discord)
    ws/                    WebSocket hub + protocol (listener + admin)
  migrations/              numbered .sql files, append-only
  sqlc/
    sqlc.yaml
    queries/               one .sql file per table
    schema/schema.sql      mirror of final-state schema (kept by hand; checked by TestSchemaSQL_MatchesMigrations)
  docs/                    swaggo output — generated by `swag init`, gitignored
  tools.go                 `tools` build tag; blank-imports libraries to keep them in go.mod
```

### 2.1 Package boundaries

- **`cmd/`** is the only place `main.go` is allowed. Wire dependencies, then call into `internal/`.
- **`internal/`** subpackages are each a single feature or cross-cutting concern. No package re-exports another package's types.
- **Transport vs business logic split:** HTTP and WS are transports under `handler/` and `ws/`; business logic that admin operations both call lives in `internal/admin/`. Same rule applies to anything else with two transports (e.g. CLI + HTTP).
- A package owns its own DTOs, its own errors, and its own Swaggo annotations.
- **No `utils/`, `helpers/`, `common/` packages.** If two packages need the same code, find a real domain name for it (`safehttp`, `delivery`, `logging`).

### 2.2 When to add a package

Add an `internal/<name>/` package when **one** of these is true:

- It owns long-lived state (a hub, a watcher, a worker pool).
- It encapsulates a third-party integration (RadioReference, FFmpeg, whisper).
- It has a clearly different lifecycle from its caller (background goroutine, separate context).
- It is reused by ≥ 2 unrelated transports (HTTP + WS, HTTP + CLI).

Don't add a package for "things that feel related." A 200-line `.go` file inside an existing package is fine.

### 2.3 When to split a `.go` file

Default file size budget: ~500–800 lines. Split when:

- File exceeds ~800 lines **and** has clear seams (one file per resource, one per protocol opcode group).
- Multiple unrelated tests dominate the file (move tests next to the symbol under test).
- A single struct's methods grow past one screen — split methods into `<type>_methods.go` only if the file is over budget.

Convention: feature handler subpackages use `<feature>.go` (`auth.go`, `share.go`, `bookmarks.go`; `legacyusage` uses `handler.go`) and split per concern when it grows (`calls/upload.go`, `search.go`, `audio.go`). Request/response types sit beside the handler that uses them; `shared/dto.go` holds only Swagger mirrors. Full-engine endpoint tests live in `handler/routes/`; a feature package holds its own `legacy_contract_test.go` and internal tests.

### 2.4 Naming

- Files: lowercase, `_` for word separation: `admin_router.go`, `replay_cache.go`.
- Tests: `<file>_test.go`. Table-driven tests: `Test<Func>_<Scenario>` with cases as struct slice.
- Packages: short, lowercase, no underscores. Match the directory name.
- Exported symbols: `CamelCase`. Unexported: `camelCase`. Stutter (`auth.AuthHandler`) is wrong — prefer `auth.Handler`.

### 2.5 Errors, logging, security

- Always return errors; never `panic` in HTTP/WS handlers. Recovery middleware is a safety net, not a strategy.
- Wrap with `fmt.Errorf("doing X: %w", err)`; only sentinel errors are bare `errors.New`.
- Logging: `log/slog` only. No `log.Println`, no `fmt.Println` in production code paths.
- Never log secrets — passwords, JWTs, refresh tokens, decrypted `enc::` values, API keys (log a truncated identifier only).
- All SQL via sqlc; no string concatenation.
- External processes via `exec.CommandContext` with arg slice; never a shell string.
- Outbound HTTP via `safehttp.Client`.
- See [.github/CONVENTIONS.md § Security Rules](CONVENTIONS.md) for the full OWASP-aligned list.

### 2.6 Database conventions

- One query file per table in `backend/sqlc/queries/<table>.sql`.
- Migrations in `backend/migrations/NNN_<verb>_<noun>.sql`, zero-padded 3 digits, **append-only** — never rewrite a committed migration.
- `backend/sqlc/schema/schema.sql` mirrors the final-state schema; it is kept by hand, so update it with every migration (`TestSchemaSQL_MatchesMigrations` in `backend/internal/db/migrations_test.go` checks it).
- After editing `.sql` files: `cd backend/sqlc && sqlc generate`.
- Every index must correspond to a real query path; remove indexes that no query uses.

### 2.7 Swagger / API contract

- Every public `/api/*` (and `/api/v1/*`) endpoint has Swaggo annotations on the handler.
- There is no `make swag` target: `swag init` runs as part of `make build` (see `backend/Makefile`). `backend/docs/` is generated and gitignored, so nothing there is committed — the annotations on the handlers are the only tracked copy. After editing annotations, run `make build` to confirm they parse.
- Response envelopes for v1: `{"error":{"code","message","details"}}` with stable string codes, defined in `backend/internal/handler/shared/errors.go`: `validation_failed`, `invalid_credentials`, `forbidden`, `not_found`, `call_not_found`, `system_not_found`, `talkgroup_not_found`, `conflict`, `duplicate_call`, `unprocessable`, `rate_limited`, `unavailable`, `internal_error`. Reuse one rather than inventing a code.

---

## 3. Frontend (`frontend/`)

```
frontend/
  index.html
  vite.config.ts
  tsconfig.json
  eslint.config.js
  sw.ts                    PWA service worker (app-shell cache; not yet built or registered)
  public/manifest.json     PWA manifest
  src/
    main.tsx               entry — wires store, router, lazy-loads pages
    index.css              Tailwind + DaisyUI imports
    admin.css              the admin's look: DaisyUI classes restyled under .admin-ui (ADR 0010)
    test-setup.ts          Vitest setup: jest-dom matchers, AudioContext stub
    app/
      api.ts               single shared RTK Query api object (one createApi call;
                           sub-feature endpoints attach via api.injectEndpoints)
      store.ts             Redux store assembly
      audioListenerMiddleware.ts
    features/              feature-first surfaces — each owns its page, components,
                           hooks, slices, types, and tests
      auth/                Login page + authSlice + useAuthInit + useTokenRefresh
      setup/               Setup page (first-run admin account)
      scanner/             Scanner page + scanner panels + scanner/calls/share slices
      shared-call/         SharedCall page (deep-link playback)
      admin/               Admin page + per-tab admin sub-features
        Admin.tsx          chrome — top bar + sidebar + phone dock + nested <Routes>
        index.ts           barrel
        _shell/            admin chrome shared by every sub-feature (adminSlice's
                           upload endpoints, useAdminWebSocket, useAdminWsOps,
                           useNavigationGuard, useWsQuery, …)
                           and the page primitives: PageHeader, DataTable,
                           DetailsPanel, Card, StatTile, Notice, FilterChips,
                           SearchBox, Field/SettingRow/SwitchRow, SystemPicker,
                           InlineConfirm, ActionButton, useToast,
                           useDetails, useOpenParam, useHour12, useNow,
                           useElementWidth, and
                           format.ts (dates, durations, counts)
                           — underscore prefix marks "not a feature"
        users/             one folder per admin tab; each has <Panel>.tsx,
        api-keys/          index.ts barrel, optional sub-feature hooks, slice,
        groups-tags/       components, and colocated tests
        connections/       ConnectionsPanel + Live/Devices/History/Blocks tabs,
                           ConnectionDetails, format.ts (kind labels, user
                           agent → "Chrome 129 · Windows")
        systems/           SystemsPanel (master–detail) + SystemList/SystemForm,
                           TalkgroupsTab/TalkgroupDetails/TalkgroupForm/
                           TalkgroupFields, UnitsTab, BlockedTab (Import uses
                           tools/ImportWizard), systems.ts helpers
        overview/          OverviewPanel (needs attention, health strip,
                           tiles, calls chart, busiest talkgroups, recent
                           admin activity), CallsChart + chart.ts series,
                           attention.ts (the attention, health and sidebar
                           count rules), useOverviewSources (the Shell reads
                           it once and shares it through OverviewDataContext)
        dashboards/        the old Dashboards page: DashboardsPanel, a
                           redirect for `/admin/activity` links
        trunk-recorder/    TrunkRecorderPanel (switcher, banner, tiles, tabs) +
                           InstancePanel/InstanceForm, DashboardTab/CallsTab/
                           RecordersTab/UnitsTab/MessagesTab/ConfigTab,
                           trMqttSlice (tr.* events + snapshot hydration),
                           trMqttApi (REST), trunk.ts row/CSV helpers
        logs/              LogsPanel + useAdminLogs
        tools/             the Backup & import page: ToolsPanel, RestorePanel
                           (review → mode → typed word), ImportWizard (one
                           wizard for talkgroups/units/groups/tags and
                           RadioReference), tools.ts review + restore helpers
        settings/  dir-monitor/  forwarding/  shared-links/
        transcription/     TranscriptionPanel (banner, tiles, tabs) +
                           SettingsTab/ModelsTab/JobsTab, useModelDownloads
                           (download progress events), transcription.ts catalogue
    shared/                lowest layer — cross-feature primitives. No imports
                           from features/ (a few documented exceptions live in
                           eslint.config.js for the WS / Call-type debt).
      hooks/               useTheme, useWebSocket, …
      services/
        audio/             player (LIVE Queue), streamPlayer (BKGND),
                           streamCues, beep
        download/          filename.ts — sanitizeDownloadFilename
        ws/                listener + admin WebSocket clients
      types/               api, config, ui, ws (barrel: index.ts)
      utils/               storage, platform
    types/                 transitional @/types barrel + admin.ts (§3.6)
    assets/fonts/          bundled WOFF2 fonts + OFL licences
```

Industry analogue: [Bulletproof React](https://github.com/alan2207/bulletproof-react) — feature folders, no shared `utils/`, dependency direction partly enforced by eslint (§3.1). Two intentional deviations from strict Bulletproof:

1. **Single shared `api.ts`** instead of one `createApi` per feature — sub-features attach via `api.injectEndpoints`. Tag invalidation across sub-features stays trivial.
2. **Single `shared/`** instead of sibling `lib/` + `components/` + `hooks/` + `types/` — flat enough at this scale, easy to split later if any of them grows.

### 3.1 Imports

- All imports use the `@/` alias for `src/`. No relative `../../` chains.
- **Dependency direction:** `pages` (lazy-loaded in `main.tsx`) → `features/` → `shared/` → `app/`. eslint `no-restricted-imports` (see [frontend/eslint.config.js](../frontend/eslint.config.js)) enforces part of it: code outside a feature reaches it only through its barrel, and `shared/` may not import `@/features/*` (exceptions below). Nothing checks `app/`: `app/store.ts` and `app/api.ts` import feature barrels.
- **Sibling features are opaque.** Cross-feature imports flow through public barrels only:
  - `@/features/scanner` ✓
  - `@/features/admin/users` ✓ (admin sub-features expose their own barrel)
  - `@/features/scanner/components/SearchPanel` ✗ — reaching past the barrel is forbidden
  - `@/features/admin/users/UsersTable` ✗ — admin sub-feature internals are opaque to siblings
- **`_shell/` exception.** `@/features/admin/_shell` (and its files) is explicitly allowed because every admin sub-feature shares the same WS plumbing, navigation guard, and `useWsQuery` helper. The underscore prefix marks it as "not a feature itself."
- **`shared/` debt.** `shared/services/ws/`, `shared/services/audio/player.ts`, `shared/services/audio/streamCues.ts`, `shared/hooks/useWebSocket.ts`, and `shared/types/ws.ts` are allowed to import the `@/features/auth` and `@/features/scanner` barrels (auth dispatch, `Call` type). Tracked, not expanded.

### 3.2 Pages

- Pages are top-level routed components. They live **inside their feature** (`features/auth/Login.tsx`, `features/admin/Admin.tsx`, …) — there is no separate `pages/` directory.
- `main.tsx` is the only file that lazy-imports page modules directly; it has its own eslint exception so it can bypass barrels and avoid cycles with `app/store.ts`.
- A page is a **thin shell**: routing, layout, top-level dispatch. Business logic lives in feature components, hooks, and slices.
- A page that grows past ~300 lines is a smell — push panels out into the same feature folder.

### 3.3 State

- **Server data:** RTK Query, single shared `api` object in [frontend/src/app/api.ts](../frontend/src/app/api.ts). Feature-specific endpoints attach via `api.injectEndpoints` from inside the feature folder. **No per-feature `createApi`.**
- **Client state:** Redux Toolkit slices live **next to the feature that owns them** (`features/scanner/scannerSlice.ts`, `features/auth/authSlice.ts`, `features/admin/trunk-recorder/trMqttSlice.ts`). Slices that are genuinely cross-feature are rare; promote to `shared/` only when ≥ 2 features need them.
- WebSocket events dispatch into Redux via the WS client + middleware — components never parse WS frames.
- JWT tokens live in **Redux memory only**. No `localStorage`, no `sessionStorage`. Refresh token is an httpOnly cookie scoped to `/api`.

### 3.4 Feature folder layout

A feature folder owns one routed surface (or one admin sub-tab). Typical shape:

```
features/admin/users/
  UsersPanel.tsx          named root file, default export
  UsersPanel.test.tsx     public-surface test (RTL, op hooks mocked with vi.mock)
  index.ts                barrel: export { default } from "./UsersPanel";
  useUsers.ts             feature-internal hook (only if it needs to exist —
                          a 1-line wrapper around an RTK Query hook does not)
  usersSlice.ts           feature-internal Redux slice, if any
  types.ts                feature-internal types (server DTOs go in shared/types)
```

Rules:

- **Named root file**, never `index.tsx`. Stack traces, editor tabs, and `git blame` need a real name. The `index.ts` barrel is `.ts`, no JSX.
- **One default export per file.** Subcomponent files don't bundle multiple components.
- **Folder-as-component split.** When a panel grows past ~500 lines and has ≥ 2 clear seams (table ↔ editor, filters ↔ list ↔ pagination), split sibling components into the same feature folder (`UsersPanel.tsx`, `UserForm.tsx`, `UserDetails.tsx`). The barrel exports the root, plus only what a sibling needs (`overview`, `forwarding`, `settings` and `tools` add helpers; `trunk-recorder` exports its panel by name, with its slice and selectors, for `app/store.ts`).
- **Don't over-extract.** A subcomponent that needs > 3 props or a callback chain ≥ 2 hops outside its parent has the wrong seam — leave it inline.
- **Sub-folders inside a feature are an internal concern.** `features/scanner/components/`, `features/scanner/hooks/` are fine when the feature has lots of pieces; small features stay flat. The barrel still hides everything.

### 3.5 Hooks

- Feature-internal hooks live **inside the feature folder** (`features/auth/useTokenRefresh.ts`, `features/admin/logs/useAdminLogs.ts`, `features/admin/_shell/useWsQuery.ts`).
- Cross-feature hooks live in `shared/hooks/` (`useTheme`, `useWebSocket`).
- A custom hook that wraps **only** an `api.ts` query/mutation does not need to exist — call the RTK Query hook directly from the component.

### 3.6 Types

- **Cross-feature / server DTOs** live in `shared/types/` (`api`, `config`, `ui`, `ws`). The barrel `shared/types/index.ts` re-exports them.
- **Feature-internal types** live in the feature folder as `types.ts` (`features/scanner/types.ts`, `features/auth/types.ts`).
- Mirror server DTO names where practical; document any divergence in the same file.
- **Transitional `src/types/`.** `@/types` still works as a re-export of `@/shared/types/*` plus a small `admin.ts` module — kept until existing call sites are migrated. New code should import from `@/shared/types` or the feature's `types.ts`.

### 3.7 Strictness

- TypeScript strict mode. **No `any`. No `@ts-ignore`.** Use `unknown` and narrow.
- No `dangerouslySetInnerHTML`.
- DaisyUI 5 classes for UI primitives; no hand-rolled equivalents.
- All async work goes through RTK Query or explicit Redux thunks — never naked `fetch` in components.

### 3.8 Naming

- Components: `PascalCase.tsx` matching the default export name.
- Hooks: `useCamelCase.ts`.
- Slices: `<domain>Slice.ts`.
- Services: lowercase noun (`player.ts`, `beep.ts`, `client.ts`).
- Tests: colocated, `<file>.test.ts(x)`. Test descriptions present-tense (`it("renders empty state when ...")`).

---

## 4. Cross-cutting

### 4.1 Tests

- **Backend:** table-driven, `httptest.NewRecorder` against the full Gin engine for handler tests (`handler/routes/`), `httptest.NewServer` for WebSocket and outbound-HTTP targets, the in-process `github.com/mochi-mqtt/server/v2` broker for MQTT tests, real sqlite (modernc.org) — never mock the DB.
- **Frontend:** Vitest + React Testing Library. Test the **component** (queries, user events), not implementation details. RTK Query and admin-op hooks are mocked at the module boundary with `vi.mock`, or `fetch` is stubbed with `vi.spyOn(globalThis, "fetch")`; MSW is not a dependency.
- Tests live next to source: `foo.go` → `foo_test.go`, `Bar.tsx` → `Bar.test.tsx`.
- No fixture directories named `__mocks__/` or `__fixtures__/` unless absolutely necessary; prefer inline test data.

### 4.2 Tooling expectations

- Search: VS Code `grep_search` first; in the terminal use `rg` (ripgrep), never plain `grep`.
- Listing: `list_dir` or `file_search`, never shell `find`.
- Validation after a backend change: `cd backend && go vet ./... && go build ./...`.
- Validation after a frontend change: `cd frontend && npx tsc --noEmit && pnpm test`.
- Backend live reload: [air](https://github.com/cosmtrek/air). Frontend dev server: [Vite](https://vitejs.dev/). Single `make dev` runs both.
- SQL: `sqlc generate` after every `.sql` change. `make build` (which runs `swag init`) after every Swaggo change.

### 4.3 Build / release / changelog

- Versioning: [SemVer](https://semver.org/). Tags `vX.Y.Z`.
- `CHANGELOG.md` follows [Keep a Changelog](https://keepachangelog.com/). Bullets describe **what changed in the product**, never reference plan filenames.
- Any user-visible change ships with a release tag in the same session — never leave a user-visible bullet sitting in `[Unreleased]`.
- Pure CI / internal-docs / refactor changes can batch under `[Unreleased]` or use the `skip-changelog` PR label.

### 4.4 Local-only planning docs

- The entire `docs/plans/` directory is **gitignored**. Files there are personal scratchpads.
- **Never** reference plan files from any tracked file — CHANGELOG, committed docs, commit messages, PR titles, code comments.
- If you find a tracked file that links into `docs/plans/`, that's a bug — remove the reference.
- `docs/research/` is the tracked counterpart: notes meant to be cited. If code or an ADR references a research note, that note must be committed — a citation to a file nobody else has is worse than no citation.
- ADRs are append-only. Never renumber or rewrite a committed one; supersede it with a new ADR and mark the old one superseded.

### 4.5 Subagent delegation

Domain work goes to its expert agent:

| Domain                                      | Agent            |
| ------------------------------------------- | ---------------- |
| Backend Go                                  | Go Expert        |
| React / TypeScript                          | React Expert     |
| Schema, migrations, sqlc                    | Database Expert  |
| User-facing docs                            | Docs Expert      |
| Security / quality review                   | Reviewer         |
| Writing tests                               | Testing Expert   |
| Dead code, unused imports, stale files      | Cleanup Expert   |
| Read-only investigation across the codebase | Explore          |

The top-level conversation coordinates and reports; agents do the work. Inline handling is acceptable only for trivial one-liners.

---

## 5. Industry references

- [golang-standards/project-layout](https://github.com/golang-standards/project-layout) — `cmd/` + `internal/`.
- [Bulletproof React](https://github.com/alan2207/bulletproof-react) — feature folders, no shared `utils/`.
- [Keep a Changelog](https://keepachangelog.com/) — CHANGELOG format.
- [Semantic Versioning](https://semver.org/) — version numbers.
- [Conventional Commits](https://www.conventionalcommits.org/) — commit message format (`feat:`, `fix:`, `refactor:`, `chore:`, `docs:`, `test:`).
- [The Twelve-Factor App](https://12factor.net/) — config via env, logs as event streams, stateless processes.
- [OWASP Top 10](https://owasp.org/www-project-top-ten/) — the security baseline (see CONVENTIONS.md § Security Rules).

---

## 6. When the rules conflict with reality

- If you find code that violates this doc, the code is the bug — fix it in your PR if it's in scope, otherwise note it and move on.
- If a rule blocks legitimate work, propose an amendment to this doc in the same PR rather than working around it silently.
- Pragmatism beats dogma. The seam test, the package-boundary test, and the file-size budgets are guidelines — explain in the PR description when you deviate.
