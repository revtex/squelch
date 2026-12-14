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
format_check() { (cd backend && golangci-lint fmt --diff ./...); }
lint() { swagger && (cd backend && golangci-lint run ./...); }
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
# Per-edit lint (scripts/check.sh --loop): only problems new since the last commit.
lint_files() { swagger && (cd backend && golangci-lint run --new-from-rev=HEAD ./...); }
