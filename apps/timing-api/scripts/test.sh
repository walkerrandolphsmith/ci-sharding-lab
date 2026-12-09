#!/usr/bin/env bash
# Runs the Go unit tests and writes JUnit XML (via gotestsum).
#
#   SHARD_FILES  optional path to a file listing packages (one per line,
#                relative to apps/timing-api, e.g. internal/plan). When set,
#                only those packages run.
#   JUNIT_FILE   optional output path. Defaults to dist/junit/timing-api/all.xml
#                at the workspace root.
#
# Packages run one at a time (-p 1), like the other projects run one file at
# a time, so a shard takes as long as the sum of its packages.
set -euo pipefail
cd "$(dirname "$0")/.."
root="$(cd ../.. && pwd)"
junit="${JUNIT_FILE:-$root/dist/junit/timing-api/all.xml}"
mkdir -p "$(dirname "$junit")"

packages=()
if [[ -n "${SHARD_FILES:-}" ]]; then
  while IFS= read -r line; do
    [[ -n "$line" ]] && packages+=("./$line")
  done < "$SHARD_FILES"
  if [[ ${#packages[@]} -eq 0 ]]; then
    echo "timing-api: this shard has no packages"
    printf '<?xml version="1.0" encoding="UTF-8"?>\n<testsuites tests="0" failures="0" errors="0" time="0"></testsuites>\n' > "$junit"
    exit 0
  fi
else
  packages=("./...")
fi

exec go tool gotestsum \
  --format testname \
  --junitfile "$junit" \
  --junitfile-testsuite-name relative \
  --junitfile-testcase-classname relative \
  -- -count=1 -p 1 "${packages[@]}"
