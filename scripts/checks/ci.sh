# shellcheck shell=sh
# Workflow checks, run by scripts/check.sh: actionlint checks the GitHub workflows in .github/workflows (docs/adr/0014)
# (syntax, expressions, and their scripts through ShellCheck), and zizmor checks them for
# security mistakes (unpinned actions, too many permissions, untrusted input in scripts).
need() {
    command -v "$1" >/dev/null || {
        echo "$1 is missing: install it ($2)." >&2
        return 1
    }
}
format_check() { :; }
lint() {
    need actionlint "your package manager, or its release binary" || return 1
    need zizmor "your package manager, or pipx install zizmor" || return 1
    set --
    for f in .github/workflows/*.yml .github/workflows/*.yaml; do
        [ ! -f "$f" ] || set -- "$@" "$f"
    done
    [ $# -gt 0 ] || {
        echo "No workflows in .github/workflows (*.yml or *.yaml): add one or remove the ci part." >&2
        return 1
    }
    actionlint "$@" || return 1
    zizmor --offline --no-progress --persona=auditor "$@"
}
run_tests() { :; }
audit() { :; }
