#!/usr/bin/env bash
# Runs the web unit tests and writes JUnit XML.
#
#   SHARD_FILES  optional path to a file listing test files (one per line,
#                relative to apps/web). When set, only those files run.
#   JUNIT_FILE   optional output path. Defaults to dist/junit/web/all.xml
#                at the workspace root.
set -euo pipefail
cd "$(dirname "$0")/.."
root="$(cd ../.. && pwd)"
export JUNIT_FILE="${JUNIT_FILE:-$root/dist/junit/web/all.xml}"
mkdir -p "$(dirname "$JUNIT_FILE")"

if [[ -n "${SHARD_FILES:-}" && ! -s "$SHARD_FILES" ]]; then
  echo "web: this shard has no test files"
  printf '<?xml version="1.0" encoding="UTF-8"?>\n<testsuites name="web" tests="0" failures="0" errors="0" time="0"></testsuites>\n' > "$JUNIT_FILE"
  exit 0
fi

exec "$root/node_modules/.bin/vitest" run
