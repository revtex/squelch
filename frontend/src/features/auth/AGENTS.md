# frontend/src/features/auth

## Purpose

Sign-in and the browser side of the session, part of the `web` component. It holds the `/login` page, the `auth` slice that keeps the access JWT in memory, the auth endpoints and the Listener's account endpoints, and the hooks that restore and renew the session.

## Ownership

- `Login.tsx`: the `/login` page.
  - It redirects to `/setup` while setup is needed, and to `/` when someone is already signed in.
  - It sends the username, password and "remember me". When the server says the password must change, it shows the change-password form (at least 8 characters, must match the confirmation) before going on.
  - After sign-in it returns to the `from` path in router state only if `isSafePostLoginPath` accepts it, and it never sends a non-admin to `/admin`.
- `authSlice.ts`: the `auth` slice.
  - State: `token`, `role`, `username`, `passwordNeedChange`, `setupStatus` and `authReady`.
  - Actions: `setCredentials`, `clearCredentials`, `setSetupStatus` and `setAuthReady`, with selectors for each.
  - Auth endpoints: `postLogin`, `postRefresh`, `postLogout` and `changePassword` (`PUT /auth/password`).
  - Listener account endpoints: `getTGSelection` and `updateTGSelection` (`/listener/tg-selection`, versioned), and `getPreferences` and `updatePreferences` (`/listener/preferences`). The preferences update applies at once and is rolled back if the save fails.
- `types.ts`: `LoginResponse`, `RefreshResponse`, `ChangePasswordRequest` and `ListenerPreferences`.
- `useAuthInit.ts`: tries one silent refresh when the app mounts. If the refresh cookie is valid, the user is signed in. Either way it sets `authReady`, and `main.tsx` shows only a spinner until then.
- `useTokenRefresh.ts`: reads `exp` from the JWT and refreshes one minute before it. If that refresh fails, it clears the credentials.
- `index.ts`: the barrel. It exports only `authSlice.ts` and `types.ts`.
- `*.test.ts`, `*.test.tsx`: Vitest tests beside the file they cover.

## Local Contracts

- The access JWT lives only in `state.auth.token`. It never goes into localStorage or sessionStorage, and it never appears in logs or error UI (CLAUDE.md; Security Rule 5).
- The refresh token is the httpOnly `refresh_token` cookie on path `/api` (Security Rule 13). Scripts never read it; a refresh is `POST /api/v1/auth/refresh` with credentials.
- The server also sets an httpOnly `os_session` cookie that carries the access JWT, so `<audio>` requests can authenticate (`backend/internal/auth/cookie.go`). This feature never touches that cookie either.
- Every refresh goes through `refreshSession()` in `app/api.ts`. The base query forwards `postRefresh` to it, so `useAuthInit`, `useTokenRefresh`, the WebSocket re-auth and audio recovery all share one in-flight request. Don't add another refresh path. Two refreshes at once can replay the single-use refresh cookie and revoke the whole token family.
- `refreshSession()` dispatches the action type `"auth/setCredentials"` as a plain string. Keep the slice named `auth` and keep the `setCredentials` payload shape.
- Role checks here only decide where to redirect. The server enforces admin access (Security Rules 1 and 8). With public access on, the Listener screen opens without a token (Rule 9).
- `main.tsx` imports `Login.tsx`, `useAuthInit.ts` and `useTokenRefresh.ts` by direct path, which keeps them out of the barrel and avoids a cycle with `app/store.ts`. `app/store.ts`, `app/api.ts`, the scanner feature and the `shared/` WebSocket files all import the barrel.

## Work Guidance

- react.md covers the session flow under "State and data", "Security", "Key Behaviours" and "When You Should Push Back". Where its Key Behaviours give `/api/auth/*` paths, the client actually calls `/api/v1/auth/*`.

## Verification

- `cd frontend && pnpm test src/features/auth`
- `cd frontend && pnpm exec tsc --noEmit && pnpm lint`
- `scripts/check.sh`

## Child DOX Index

None.
