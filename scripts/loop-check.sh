#!/bin/sh
# The per-edit checks (scripts/check.sh --loop; scripts/agent-check.sh runs them after every
# edit). They cover only what changed since the last commit, so they stay fast and stay
# usable on a project that is already over the limits: what you touch must meet the standard,
# and the rest waits until it is touched (docs/STANDARD.md section 5).
#   - changed source files: at most 450 lines (scripts/baseline.py long-files --changed; one
#     already over, under its old name if it was renamed, is a note, not a failure)
#   - changed functions: the hard caps, ratcheted the same way (scripts/quality_changed.py)
#   - new imports: allowed by docs/architecture.md (scripts/architecture.py --changed)
#   - CHANGELOG.md, if it changed
#   - each part's lint_files, if it defines one, on the changed files (fast linters only)
# With no commit yet, everything counts as changed. What was already over a limit and didn't
# get worse is listed as a note, not a failure.
set -eu
cd "$(dirname "$0")/.."

all_files() {
    find . \( -name '.?*' -o -name target -o -name node_modules -o -name vendor -o -name venv \
        -o -name dist -o -name build -o -name __pycache__ \) -prune -o -type f -print | sed 's|^\./||'
}

# Paths as they are (core.quotePath=false), not quoted with octal escapes: src/café.py stays
# src/café.py. --relative keeps them relative to the project folder.
if git rev-parse --verify -q HEAD >/dev/null 2>&1; then
    CHANGED_FILES=$({
        git -c core.quotePath=false diff --name-only --relative HEAD
        git -c core.quotePath=false ls-files --others --exclude-standard
    } | sort -u)
else
    CHANGED_FILES=$(all_files)
fi
export CHANGED_FILES

echo "== file length (changed source files, max 450 lines)"
python3 -I scripts/baseline.py long-files --changed

echo "== maintainability (changed functions)"
python3 -I scripts/quality_changed.py

echo "== architecture (changed imports)"
python3 -I scripts/architecture.py --changed

if printf '%s\n' "$CHANGED_FILES" | grep -qx CHANGELOG.md; then
    echo "== changelog"
    python3 -I scripts/changelog.py
fi

for part in scripts/checks/*.sh; do
    [ -f "$part" ] || continue
    (
        # shellcheck source=/dev/null  # each part is a file of this project
        . "./$part"
        if command -v lint_files >/dev/null 2>&1; then
            echo "== lint (changed files: $(basename "$part" .sh))"
            lint_files
        fi
    )
done
