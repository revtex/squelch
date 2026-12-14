#!/bin/sh
# Runs after every file an agent writes (.claude/settings.json wires it up for Claude Code;
# other agent tools can call it the same way): the line and 4-star limits and the
# architecture and changelog checks, which take about a second, so a function that grows too big or an
# import that crosses the design is fixed while it is fresh instead of at the end. Exit code 2 hands the report back to the agent. The full scripts/check.sh still
# runs before a task is done.
cd "$(dirname "$0")/.." || exit 0
cat >/dev/null # the agent's event details: not needed
report=$(scripts/check.sh --loop 2>&1) && exit 0
printf '%s\n' "$report" | tail -40 >&2
exit 2
