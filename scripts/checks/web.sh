# shellcheck shell=sh
# Web front-end checks, run by scripts/check.sh. The front end is in frontend/ and uses pnpm
# (version pinned by package.json's packageManager). Needs `pnpm install --frozen-lockfile`
# in frontend/ first.
pnpm_web() {
    [ -d frontend/node_modules ] || {
        echo "frontend/node_modules is missing: run pnpm install --frozen-lockfile in frontend/." >&2
        return 1
    }
    (cd frontend && pnpm run --silent "$@")
}
format_check() { pnpm_web format:check; }
lint() { pnpm_web lint && (cd frontend && pnpm exec tsc --noEmit); }
# The tests, then the production build (tsc, then Vite), which catches what bundling
# breaks and type checks don't: a missing asset, a bad import, a plugin error.
run_tests() { pnpm_web test && pnpm_web build; }
# scripts/licences.py reads npm's package-lock.json, which a pnpm project doesn't have, so the
# licences of the packages that ship come from pnpm itself, checked against the same allow list.
audit() {
    need_lockfile frontend/pnpm-lock.yaml "pnpm install in frontend/" || return 1
    (cd frontend && pnpm licenses list --prod --json) | python3 -I scripts/checks/pnpm_licences.py || return 1
    [ "$CHECK_OFFLINE" = true ] && return 0
    (cd frontend && pnpm audit)
}
# Per-edit lint (scripts/check.sh --loop): ESLint on the changed files under frontend/.
lint_files() {
    [ -d frontend/node_modules ] || return 0
    set --
    while IFS= read -r f; do
        [ -f "$f" ] && set -- "$@" "${f#frontend/}"
    done <<LIST
$(printf '%s\n' "$CHANGED_FILES" | grep -E '^frontend/.*\.(ts|tsx|js|jsx)$' || true)
LIST
    [ $# -eq 0 ] || (cd frontend && pnpm exec eslint --max-warnings 0 "$@")
}
