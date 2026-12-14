# frontend

## Purpose

The web front end's package root: pnpm, TypeScript, Vite, ESLint and Prettier settings, the HTML shell, the PWA manifest and icons, and the service worker. With `src/` it makes up the `web` component in `docs/architecture.md` (`frontend/src`, `frontend/sw.ts`). `make build` copies the built `dist/` into the Go binary (ADR 0001).

## Ownership

- `package.json`: the scripts (`dev`, `build` = `tsc && vite build`, `preview`, `test` = `vitest --run --passWithNoTests`, `test:ui`, `lint` = `eslint . --max-warnings 0`, `format`, `format:check`), the dependencies at exact versions, and `packageManager` (pnpm 10.33.0). `pnpm.onlyBuiltDependencies` lists the one package allowed to run an install script (`esbuild`). `pnpm.overrides` forces fixed versions on transitive packages that had known vulnerabilities.
- `pnpm-lock.yaml`: the committed lockfile, written by pnpm. It also records the overrides.
- `pnpm-workspace.yaml`: pnpm settings only, since this is a single package and not a workspace. `minimumReleaseAge: 10080` (7 days) and `saveExact: true`.
- `.npmrc`: `package-import-method=copy`, so pnpm copies packages into `node_modules` instead of linking them.
- `tsconfig.json`: strict TypeScript for `src/` only, with unused locals and parameters, implicit returns, switch fallthrough and missing `override` all errors, `unknown` in `catch`, the `@/*` → `src/*` path, and Vitest globals. `tsconfig.node.json` covers `vite.config.ts`.
- `vite.config.ts`: the React and Tailwind plugins, the `@` alias, the dev proxy (`/api`, `/api/v1/ws`, `/api/ws` and `/ws` to `localhost:3000`), and the Vitest settings (jsdom, globals, `src/test-setup.ts`).
- `eslint.config.js`: the flat ESLint config. It sets up typescript-eslint recommended, react-hooks and react-refresh, adds stricter rules (type-only imports, `eqeqeq`, `no-console` except `warn`/`error`/`info`, and more), and defines the `no-restricted-imports` feature boundaries described in `src/AGENTS.md`. It ignores `dist`, `coverage`, `tmp` and `sw.ts`. Test files may use `any` and non-null assertions.
- `.prettierrc.json` (`printWidth: 100`) and `.prettierignore` (`dist`, `node_modules`, `tmp`, the lockfile, `*.md`).
- `Makefile`: `build`, `dev`, `test`, `lint` (`pnpm lint`, then `pnpm format:check`) and `clean` (removes `dist`). The root `Makefile` calls these targets.
- `index.html`: the page shell. It links the manifest, sets a `theme-color` meta tag (which `applyStoredTheme` rewrites at runtime), provides `#root` and loads `/src/main.tsx`.
- `public/`: copied into `dist/` unchanged. `manifest.json` holds the PWA name, standalone display and icons; `icon-192.png` and `icon-512.png` are those icons.
- `sw.ts`: a service worker. On install it caches `/` and `/index.html`, and on activate it deletes older caches. It passes Call and shared-Call audio requests straight through so `<audio>` keeps Range requests. It fetches `/api` network-first and never writes those responses to the cache. Everything else is cache-first.
- `src/`: the app (see the Child DOX Index).

## Local Contracts

- Nothing builds, registers or checks `sw.ts`. `tsconfig.json` includes only `src/`, ESLint ignores the file, Vite builds only from `index.html`, and no code calls `navigator.serviceWorker.register`. Putting it into use means changing the build as well as the file. It must never cache authenticated API responses (react.md).
- `dist/` and `node_modules/` are build output and stay uncommitted. The root `make build` copies `dist/` into `backend/internal/static/dist`.
- The dev proxy sends everything to `localhost:3000`, but the backend listens on `:3022` by default and `backend/.air.toml` passes no `--listen`. For `make dev`, start the backend with `SQUELCH_LISTEN=:3000`, or the proxy reaches nothing.
- The proxy keeps the legacy `/api/ws` and `/ws` WebSocket paths for backend compatibility. The app itself connects only to `/api/v1/ws/*`.

## Work Guidance

- Use pnpm, never npm (CLAUDE.md), and run commands from `frontend/`. The root AGENTS.md covers dependency approval, the lockfile and `pnpm-workspace.yaml`. Record a transitive security fix in `pnpm.overrides`.
- Code rules are in `.github/conventions/react.md`. Changing a lint, TypeScript or Prettier setting loosens a rule and needs the user's OK first (root AGENTS.md).
- Run `pnpm build` after changing `vite.config.ts`, `index.html`, `public/`, `tsconfig*.json` or a dependency. Type checks and tests don't catch bundling errors.

## Verification

- `cd frontend && pnpm lint && pnpm format:check`
- `cd frontend && pnpm exec tsc --noEmit`
- `cd frontend && pnpm test`
- `cd frontend && pnpm build`
- `scripts/check.sh` runs all of the above, plus the licence check and `pnpm audit` on `pnpm-lock.yaml`.

## Child DOX Index

- [src/AGENTS.md](src/AGENTS.md): the React app: the entry point, styles, store and shared RTK Query `api`, the `shared/` layer, type barrels, fonts, and the `setup` and `shared-call` features. Its own children cover admin, scanner and auth.
