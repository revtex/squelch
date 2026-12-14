# shellcheck shell=sh
# Shell checks, run by scripts/check.sh: shfmt formats (4-space indents, indented case items) and
# ShellCheck lints (settings in .shellcheckrc) every shell script git knows: *.sh, and files with
# no extension whose first line runs sh, bash or dash.
is_shell() {
    [ -f "$1" ] || return 1
    case "${1##*/}" in
        *.sh) return 0 ;;
        *.*) return 1 ;;
    esac
    head -n 1 "$1" | grep -qE '^#! ?(/usr)?/bin/(env +)?(ba|da)?sh( |$)'
}
shell_files() {
    git ls-files --cached --others --exclude-standard | while IFS= read -r f; do
        if is_shell "$f"; then printf '%s\n' "$f"; fi
    done
}
need() {
    command -v "$1" >/dev/null || {
        echo "$1 is missing: install it (your package manager)." >&2
        return 1
    }
}
format_check() {
    need shfmt || return 1
    shell_files | xargs -r -d '\n' shfmt -i 4 -ci -d || {
        echo "Format them with: shfmt -i 4 -ci -w FILE..." >&2
        return 1
    }
}
lint() { need shellcheck && shell_files | xargs -r -d '\n' shellcheck; }
# Shell is for glue (installing, entry points, checks): logic that needs tests belongs in the
# project's main language, where it has them.
run_tests() { :; }
audit() { :; }
# Per-edit lint (scripts/check.sh --loop): ShellCheck on the changed shell scripts.
lint_files() {
    command -v shellcheck >/dev/null || return 0
    set --
    while IFS= read -r f; do
        if is_shell "$f"; then set -- "$@" "$f"; fi
    done <<LIST
$CHANGED_FILES
LIST
    [ $# -eq 0 ] || shellcheck "$@"
}
