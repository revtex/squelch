# shellcheck shell=sh
# Go checks, run by scripts/check.sh. The Go module is in backend/. Builds use exactly the
# module versions go.mod and go.sum record (-mod=readonly), never newer ones fetched on the fly.
export GOFLAGS="-mod=readonly"
# The HTTP routes import the generated Swagger package (backend/docs, gitignored), so it is
# generated before anything builds the backend. Same command as backend/Makefile.
swagger() {
    [ -f backend/docs/docs.go ] && return 0
    command -v swag >/dev/null || {
        echo "swag is missing: go install github.com/swaggo/swag/cmd/swag@v1.16.4" >&2
        return 1
    }
    (cd backend && swag init -q -d cmd/server,internal/handler -g main.go --parseDependency --parseInternal -o docs)
}
need_linter() {
    command -v golangci-lint >/dev/null || {
        echo "golangci-lint is missing: install it (your package manager, or its release binary)." >&2
        return 1
    }
}
format_check() { need_linter && (cd backend && golangci-lint fmt --diff ./...); }
lint() { need_linter && swagger && (cd backend && golangci-lint run ./...); }
run_tests() { swagger && (cd backend && go test -race -count=1 ./...); }
audit() {
    need_lockfile backend/go.sum "go mod tidy in backend/" || return 1
    (cd backend && go mod verify) || return 1
    python3 -I scripts/checks/go_licences.py || return 1
    [ "$CHECK_OFFLINE" = true ] && return 0
    command -v govulncheck >/dev/null || {
        echo "govulncheck is missing: install it (go install golang.org/x/vuln/cmd/govulncheck@latest, or your package manager)." >&2
        return 1
    }
    swagger && (cd backend && govulncheck ./...)
}
# Per-edit lint (scripts/check.sh --loop): only the packages of the changed Go files, so it stays
# fast on a large module, and only problems new since the last commit. Paths are relative to
# backend/, where golangci-lint runs.
lint_files() {
    set --
    while IFS= read -r dir; do
        # backend/ itself holds only tools.go, behind the tools build tag, so it has no package
        # to lint; the full lint covers it.
        case "$dir" in '' | .) continue ;; esac
        if has_go_files "backend/${dir#./}"; then set -- "$@" "$dir"; fi
    done <<EOF
$(printf '%s\n' "$CHANGED_FILES" | grep '^backend/.*\.go$' | sed -e 's|^backend/|./|' -e 's|/[^/]*$||' | sort -u || true)
EOF
    [ $# -gt 0 ] || return 0
    need_linter && swagger || return 1
    if git rev-parse --verify -q HEAD >/dev/null 2>&1; then set -- --new-from-rev=HEAD "$@"; fi
    (cd backend && golangci-lint run "$@")
}
has_go_files() {
    [ -d "$1" ] || return 1
    for f in "$1"/*.go; do
        [ ! -f "$f" ] || return 0
    done
    return 1
}
