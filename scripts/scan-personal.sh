#!/bin/sh
# Checks the staged changes for personal details before a commit (docs/STANDARD.md section 1):
# the added lines and the paths of the staged files.
# The patterns are extended regexes, one per line, matched without regard to case, in a file
# outside the repository so the list itself is never committed:
#   $PERSONAL_PATTERNS, or ${XDG_CONFIG_HOME:-~/.config}/project-standard/personal-patterns.txt
# A line starting with # is a comment, and so is the rest of a line after a space and #.
# Put your names, user names, email addresses, hostnames, domains and home-folder paths there.
# Exit codes: 0 clean, 1 personal details found (or no patterns), 2 a pattern grep can't use.
set -eu
list="${PERSONAL_PATTERNS:-${XDG_CONFIG_HOME:-$HOME/.config}/project-standard/personal-patterns.txt}"
patterns=""
[ ! -r "$list" ] || patterns=$(tr -d '\r' <"$list" |
    sed -e 's/^[[:space:]]*//' -e '/^#/d' -e 's/[[:space:]]#.*$//' -e 's/[[:space:]]*$//' -e '/^$/d')
if [ -z "$patterns" ]; then
    echo "No personal-detail patterns found in $list." >&2
    echo "Create it (one extended regex per line) before committing." >&2
    exit 1
fi
git rev-parse --git-dir >/dev/null || exit 2

# Prints the lines of stdin that match a pattern; exits 2 when grep can't use the patterns.
matching() {
    status=0
    grep -iE -e "$patterns" || status=$?
    [ "$status" -le 1 ] || {
        echo "grep could not use the patterns in $list (exit $status): fix the one it names." >&2
        exit 2
    }
}

: | matching # a pattern grep can't use fails even when nothing is staged
# Added lines carry '>' instead of '+', so no added line is mistaken for a +++ header.
lines=$(git diff --cached -U0 --output-indicator-new='>' | sed -n 's/^>//p' | matching)
paths=$(git -c core.quotePath=false diff --cached --name-only --diff-filter=d | matching)
if [ -n "$lines$paths" ]; then
    echo "The staged changes contain personal details; remove them before committing:"
    [ -z "$paths" ] || printf 'In file paths:\n%s\n' "$paths"
    [ -z "$lines" ] || printf 'In added lines:\n%s\n' "$lines"
    exit 1
fi
echo "No personal details in the staged changes."
