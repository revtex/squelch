#!/bin/sh
# Runs after every file an agent writes (.claude/settings.json wires it up for Claude Code;
# other agent tools can call it the same way): the line and 4-star limits and the
# architecture and changelog checks, which take about a second, so a function that grows too big or an
# import that crosses the design is fixed while it is fresh instead of at the end. Exit code 2 hands the report back to the agent. The full scripts/check.sh still
# runs before a task is done.
# A hook that runs out of time (60 s in .claude/settings.json) passes without a word, so the
# checks are stopped sooner, and that is reported as a failure.
cd "$(dirname "$0")/.." || exit 0
cat >/dev/null # the agent's event details: not needed
max_seconds=50
status=0
if command -v timeout >/dev/null 2>&1; then
    report=$(timeout "$max_seconds" scripts/check.sh --loop 2>&1) || status=$?
else
    report=$(scripts/check.sh --loop 2>&1) || status=$?
fi
[ "$status" -ne 0 ] || exit 0
printf '%s\n' "$report" | tail -40 >&2
[ "$status" -ne 124 ] || echo "The per-edit checks ran over $max_seconds s and were stopped before they finished: run scripts/check.sh --loop to see what is slow." >&2
exit 2
