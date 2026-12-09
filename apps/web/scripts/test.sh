#!/usr/bin/env bash
# Runs the web unit tests and writes JUnit XML. The command of the
# web:test:unit target.
#
#   SHARD_PLAN   optional path to a shard plan (dist/shard-plan/<strategy>.json).
#   SHARD_INDEX  zero-based shard index, required with SHARD_PLAN. When both
#                are set, only the test files the plan gives web on that shard
#                run. With none, the target does nothing.
#   JUNIT_DIR    optional directory for the report, written as web.xml.
#                Defaults to dist/junit at the workspace root. web.time next
#                to it gets the start and end time of the run, so the shard
#                client can tell setup and boot from test time.
set -euo pipefail
cd "$(dirname "$0")/.."
root="$(cd ../.. && pwd)"
junit_dir="${JUNIT_DIR:-$root/dist/junit}"

if [[ -n "${SHARD_PLAN:-}" ]]; then
  slice="$(node "$root/tools/shard/cli.mjs" slice web)"
  if [[ -z "$slice" ]]; then
    echo "web: no test files on shard $((SHARD_INDEX + 1)) of $SHARD_PLAN"
    exit 0
  fi
  # vitest.config.ts reads the list from SHARD_FILES.
  list_dir="$(mktemp -d "${TMPDIR:-/tmp}/web-shard.XXXXXX")"
  trap 'rm -rf "$list_dir"' EXIT
  printf '%s\n' "$slice" >"$list_dir/files.txt"
  export SHARD_FILES="$list_dir/files.txt"
fi

mkdir -p "$junit_dir"
export JUNIT_FILE="$junit_dir/web.xml"
now() { node -e 'process.stdout.write(String(Date.now() / 1000))'; }
started="$(now)"
status=0
"$root/node_modules/.bin/vitest" run || status=$?
printf '%s %s\n' "$started" "$(now)" >"$junit_dir/web.time"
exit "$status"
