#!/bin/sh
# Checks the staged changes for personal details before a commit (docs/STANDARD.md section 1).
# The patterns are extended regexes, one per line (# starts a comment), in a file outside the
# repository so the list itself is never committed:
#   $PERSONAL_PATTERNS, or ${XDG_CONFIG_HOME:-~/.config}/project-standard/personal-patterns.txt
# Put your names, user names, email addresses, hostnames, domains and home-folder paths there.
set -eu
list="${PERSONAL_PATTERNS:-${XDG_CONFIG_HOME:-$HOME/.config}/project-standard/personal-patterns.txt}"
pattern=$(grep -v '^[[:space:]]*#' "$list" 2>/dev/null | grep . | paste -sd'|' - || true)
if [ -z "$pattern" ]; then
    echo "No personal-detail patterns found in $list." >&2
    echo "Create it (one extended regex per line) before committing." >&2
    exit 1
fi
hits=$(git diff --cached -U0 | grep '^+' | grep -v '^+++' | grep -iE "$pattern" || true)
if [ -n "$hits" ]; then
    echo "The staged changes contain personal details; remove them before committing:"
    echo "$hits"
    exit 1
fi
echo "No personal details in the staged changes."
