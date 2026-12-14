#!/bin/sh
# The project's checks, in the order an agent should fix them (docs/STANDARD.md section 5):
#   formatting, the 450-line file limit, the 4-star maintainability limits
#   (scripts/quality.py --list names the units to split), the architecture in
#   docs/architecture.md (scripts/architecture.py), the CHANGELOG.md format
#   (scripts/changelog.py), lint with warnings as errors, tests,
#   and dependencies (known vulnerabilities and licences). It ends by listing any change that
#   loosens these rules (scripts/rule_changes.py): those need the user's OK.
#   scripts/check.sh            run everything
#   scripts/check.sh --quick    formatting, line, quality, architecture and changelog only
#   scripts/check.sh --loop     only what changed since the last commit, fast enough for every
#                               edit (scripts/loop-check.sh)
#   scripts/check.sh --offline  everything but the vulnerability lookup, which needs the network
# Each language or part of the project adds its own commands in scripts/checks/<part>.sh,
# defining format_check, lint, run_tests and audit (and lint_files for --loop, optionally);
# every file there runs, in name order.
set -eu
cd "$(dirname "$0")/.."
LIMIT=450 # also in scripts/baseline.py and scripts/loop-check.sh
MODE="${1:-}"
case "$MODE" in
    "" | --quick | --loop | --offline) ;;
    *)
        echo "unknown option: $MODE (have --quick, --loop, --offline)" >&2
        exit 2
        ;;
esac
[ "$MODE" = --loop ] && exec scripts/loop-check.sh

# Runs step $1 (format_check, lint, run_tests or audit) of every scripts/checks/*.sh.
each_part() {
    found=0
    for part in scripts/checks/*.sh; do
        [ -f "$part" ] || continue
        found=1
        echo "-- $(basename "$part" .sh)"
        # shellcheck source=/dev/null  # each part is a file of this project
        (. "./$part" && "$1")
    done
    [ "$found" = 1 ] || echo "(nothing configured yet: add scripts/checks/<part>.sh)"
}

# For each part's audit: fails unless lockfile $1 exists and git doesn't ignore it, so the
# exact versions installed are the ones reviewed and committed.
need_lockfile() {
    [ -f "$1" ] || {
        echo "$1 is missing: create it ($2) and commit it." >&2
        return 1
    }
    ! git check-ignore -q "$1" 2>/dev/null || {
        echo "$1 is git-ignored: remove it from .gitignore and commit it." >&2
        return 1
    }
}

echo "== formatting"
each_part format_check

echo "== file length (max $LIMIT lines)"
python3 -I scripts/baseline.py long-files

echo "== maintainability (SIG 4-star limits)"
python3 -I scripts/quality.py

echo "== architecture (docs/architecture.md)"
python3 -I scripts/architecture.py

echo "== changelog (Keep a Changelog)"
python3 -I scripts/changelog.py
[ "$MODE" = --quick ] && exit 0

echo "== lint"
each_part lint

echo "== tests"
each_part run_tests

echo "== dependencies (licences, known vulnerabilities)"
export CHECK_OFFLINE=false
[ "$MODE" = --offline ] && CHECK_OFFLINE=true
each_part audit

echo "== rule changes since the last commit (each needs the user's OK)"
rules=$(python3 -I scripts/rule_changes.py)
echo "$rules"
case "$rules" in
    "These changes loosen"*) pending=" Rules were loosened (listed above): they need the user's OK before this is done." ;;
    *) pending="" ;;
esac
if [ "$CHECK_OFFLINE" = true ]; then
    echo "All offline checks passed. Known vulnerabilities were NOT checked: run scripts/check.sh online.$pending"
else
    echo "All checks passed.$pending"
fi
