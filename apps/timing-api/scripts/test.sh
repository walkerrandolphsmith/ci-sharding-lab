#!/usr/bin/env bash
# Runs the Go unit tests and writes JUnit XML (via gotestsum). The command of
# the timing-api:test:unit target.
#
#   SHARD_PLAN   optional path to a shard plan (dist/shard-plan/<strategy>.json).
#   SHARD_INDEX  zero-based shard index, required with SHARD_PLAN. When both
#                are set, only the packages the plan gives timing-api on that
#                shard run (e.g. internal/plan). With none, the target does
#                nothing.
#   JUNIT_DIR    optional directory for the report, written as timing-api.xml.
#                Defaults to dist/junit at the workspace root. timing-api.time next
#                to it gets the start and end time of the run, so the shard
#                client can tell setup and boot from test time.
#
# Packages run one at a time (-p 1), like the other projects run one file at
# a time, so a shard takes as long as the sum of its packages.
set -euo pipefail
cd "$(dirname "$0")/.."
root="$(cd ../.. && pwd)"
junit_dir="${JUNIT_DIR:-$root/dist/junit}"

packages=()
if [[ -n "${SHARD_PLAN:-}" ]]; then
  slice="$(node "$root/tools/shard/cli.mjs" slice timing-api)"
  while IFS= read -r line; do
    [[ -n "$line" ]] && packages+=("./$line")
  done <<<"$slice"
  if [[ ${#packages[@]} -eq 0 ]]; then
    echo "timing-api: no packages on shard $((SHARD_INDEX + 1)) of $SHARD_PLAN"
    exit 0
  fi
else
  packages=("./...")
fi

mkdir -p "$junit_dir"
now() { node -e 'process.stdout.write(String(Date.now() / 1000))'; }
started="$(now)"
status=0
go tool gotestsum \
  --format testname \
  --junitfile "$junit_dir/timing-api.xml" \
  --junitfile-testsuite-name relative \
  --junitfile-testcase-classname relative \
  -- -count=1 -p 1 "${packages[@]}" || status=$?
printf '%s %s\n' "$started" "$(now)" >"$junit_dir/timing-api.time"
exit "$status"
