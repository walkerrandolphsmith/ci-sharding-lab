#!/usr/bin/env bash
# Shows why timing history has to survive between CI runs.
#
# The Postgres service container in CI starts empty on every run. This
# script plays that out locally: export the history (what the record job
# does), wipe the database (a fresh service container), plan with nothing to
# go on, then import the snapshot (what the plan job does) and plan again.
#
# Needs the compose stack running with some history in it (make up, then
# make compare once).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"
CLI=(node tools/shard/cli.mjs)
WORK="$(mktemp -d "${TMPDIR:-/tmp}/history-demo.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT

step() { printf '\n\033[1m%s\033[0m\n' "$*"; }
shards() {
  for f in "$1"/web.timing.shard-*.txt; do
    n="${f##*shard-}"
    printf '  shard %s: %s\n' "$((${n%.txt} + 1))" "$(paste -sd ' ' "$f")"
  done
}

step "1. Export the history, as the record job does at the end of a run"
"${CLI[@]}" history export --out "$WORK/history.json" | sed "s|$WORK|\$TMP|"

step "2. Wipe the database, as a fresh Postgres service container would be"
docker compose down -v >/dev/null 2>&1
docker compose up -d --wait >/dev/null 2>&1
"${CLI[@]}" wait

step "3. Plan web with an empty history"
"${CLI[@]}" plan --projects web --strategies timing --plan-dir "$WORK/cold"
shards "$WORK/cold"

step "4. Import the snapshot, as the plan job does at the start of a run"
"${CLI[@]}" history import --in "$WORK/history.json" | sed "s|$WORK|\$TMP|"

step "5. Plan web again"
"${CLI[@]}" plan --projects web --strategies timing --plan-dir "$WORK/warm"
shards "$WORK/warm"
