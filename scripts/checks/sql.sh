# shellcheck shell=sh
# SQL checks, run by scripts/check.sh (docs/adr/0012): sqlfluff formats and lints the queries,
# the final-state schema and every migration added after the standard was adopted (settings in
# .sqlfluff); sqlc checks the queries against the schema and that the generated code in
# backend/internal/db is up to date; committed migrations stay as they are. The database's Go
# tests run with the Go checks.
#
# Migrations up to LAST_UNLINTED were committed before the SQL checks existed. Reformatting them
# would edit committed migrations, so sqlfluff leaves them as written.
LAST_UNLINTED=32
need() {
    command -v "$1" >/dev/null || {
        echo "$1 is missing: $2" >&2
        return 1
    }
}
sql_files() {
    printf '%s\n' backend/sqlc/queries/*.sql backend/sqlc/schema/schema.sql
    for f in backend/migrations/[0-9]*.sql; do
        n=${f##*/}
        n=${n%%_*}
        case "$n" in '' | *[!0-9]*) continue ;; esac
        n=${n#"${n%%[!0]*}"} # 033 -> 33: leading zeros would read as octal
        [ "${n:-0}" -gt "$LAST_UNLINTED" ] && printf '%s\n' "$f"
    done
    return 0
}
format_check() {
    need sqlfluff "install it (your package manager, or pipx install sqlfluff)." || return 1
    sql_files | xargs -r -d '\n' sqlfluff lint --nocolor --rules layout,capitalisation || {
        echo "Format them with: sqlfluff fix --rules layout,capitalisation FILE..." >&2
        return 1
    }
}
lint() {
    need sqlc "install it (sqlc 1.31.1, docs/adr/0015)." || return 1
    need sqlfluff "install it (your package manager, or pipx install sqlfluff)." || return 1
    sql_files | xargs -r -d '\n' sqlfluff lint --nocolor || return 1
    (cd backend/sqlc && sqlc vet) || return 1
    (cd backend/sqlc && sqlc diff) || {
        echo "backend/internal/db is out of date: run make generate." >&2
        return 1
    }
    migrations_unchanged
}
# A migration that has been committed may already have run somewhere: change the schema with a
# new migration instead.
migrations_unchanged() {
    git rev-parse --verify -q HEAD >/dev/null || return 0
    changed=$(git -c core.quotePath=false diff --name-only --diff-filter=DMR HEAD -- 'backend/migrations/*.sql')
    [ -z "$changed" ] || {
        printf 'Committed migrations changed (add a new migration instead):\n%s\n' "$changed" >&2
        return 1
    }
}
run_tests() { :; }
audit() { :; }
