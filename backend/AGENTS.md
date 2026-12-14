# backend

## Purpose

The Go module `github.com/revtex/squelch`: the `squelch` server, the `migrate` and `squelch-rekey` programs, and every package they use. It holds every component in `docs/architecture.md` except `web`; the module root files here belong to the build and to `tools` (`tools.go`).

## Ownership

- `go.mod`, `go.sum`: the module, Go 1.27.5 (docs/adr/0015), and every dependency at an exact version.
- `Makefile`: `build` runs `swag init -d cmd/server,internal/handler -g main.go --parseDependency --parseInternal -o docs`, then builds `./cmd/server` with `-X github.com/revtex/squelch/internal/config.Version=$(VERSION)` (from `git describe`); `dev` runs air; `test` is `go test ./...`; `lint` is `golangci-lint run ./...`; `migrate` is `go run ./cmd/migrate up`; `generate` is `cd sqlc && sqlc generate`; `clean` removes the binaries, `tmp/`, the generated Swagger files, and the dev database and recordings under `../data/`. The root `Makefile` calls these targets.
- `.golangci.yml`: golangci-lint v2 settings: the enabled linters, the gosec exclusions (G104, G115, G306), the revive rules, the generated files left out (`docs/`, the sqlc files in `internal/db`, `internal/handler/shared/dto.go`), the rules relaxed for `_test.go`, and gofmt plus goimports as formatters.
- `.air.toml`: the `make dev` hot reload. It rebuilds `./cmd/server` into `tmp/squelch` when a `.go` file under `cmd/` or `internal/` changes, and runs it with `--recordings-dir ../data/recordings --db-file ../data/squelch.db`.
- `.swaggo`: swag type overrides: `sql.NullString` and `sql.NullInt64` shown as plain types, and the `db.*` row types swapped for Swagger model types.
- `tools.go`: behind the `tools` build tag, blank imports that keep modules in `go.mod`. `webpush-go` and `golang-migrate` are held only here; the others are now imported by real code too.
- `docs/` (gitignored, not tracked): the Swagger package `swag init` writes. `internal/handler/routes` imports it.
- `cmd/`, `migrations/`, `sqlc/`, `internal/`: see their own AGENTS.md.

## Local Contracts

- Anything that builds `internal/handler/routes` (the server, its tests, `go vet ./...`) needs `backend/docs/` generated first: run `make build` or the `swag init` line above. `scripts/checks/go.sh` generates it when it is missing.
- The checks build with `GOFLAGS=-mod=readonly`, so `go.mod` and `go.sum` must already list every module the code imports: run `go mod tidy` after adding or removing an import.
- The server's version comes only from the `-X ...internal/config.Version` link flag; a build without it reports `dev`.
- Never commit `docs/`, `tmp/` or the `squelch`, `server`, `migrate` and `rekey` binaries (all gitignored).

## Work Guidance

- Go rules: `.github/conventions/go.md`. Tests: `.github/conventions/testing.md`. Schema, migrations and queries: `.github/conventions/db.md`.
- After editing Swaggo annotations, run `make build` (or the `swag init` line) to confirm they parse; the annotations are the only tracked copy of the API description.

## Verification

- `cd backend && go vet ./... && go build ./...`
- `cd backend && go test ./...` (`make test`); the checks run `go test -race -count=1 ./...`.
- `cd backend && golangci-lint fmt --diff ./... && golangci-lint run ./...`
- `scripts/check.sh` for everything.

## Child DOX Index

| Path | What it covers |
| --- | --- |
| [cmd/AGENTS.md](cmd/AGENTS.md) | The `squelch` server, `migrate` and `squelch-rekey` programs |
| [migrations/AGENTS.md](migrations/AGENTS.md) | The numbered, append-only schema migrations embedded in the binary |
| [sqlc/AGENTS.md](sqlc/AGENTS.md) | `sqlc.yaml`, the query files, and the hand-kept final-state schema |
| [internal/AGENTS.md](internal/AGENTS.md) | Every package the programs use; owns the small ones directly and indexes the rest |
