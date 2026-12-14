#!/bin/sh
# Runs as appuser (uid 1001), never root (docs/adr/0013). A bind-mounted data folder must be
# writable by that user: chown -R 1001:1001 on the host folder.
set -e

# Resolve paths from env (match Dockerfile defaults).
DB_FILE="${SQUELCH_DB_FILE:-/data/squelch.db}"
REC_DIR="${SQUELCH_RECORDINGS_DIR:-/data/recordings}"

# Ensure directories exist.
mkdir -p "$REC_DIR" "$(dirname "$DB_FILE")"

exec ./squelch "$@"
