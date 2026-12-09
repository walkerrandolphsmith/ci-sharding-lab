#!/usr/bin/env bash
# Runs the Rails unit tests (RSpec) and writes JUnit XML. The command of the
# rails:test:unit target.
#
#   SHARD_PLAN   optional path to a shard plan (dist/shard-plan/<strategy>.json).
#   SHARD_INDEX  zero-based shard index, required with SHARD_PLAN. When both
#                are set, only the spec files the plan gives rails on that
#                shard run. With none, the target does nothing.
#   JUNIT_DIR    optional directory for the report, written as rails.xml.
#                Defaults to dist/junit at the workspace root. rails.time next
#                to it gets the start and end time of the run, so the shard
#                client can tell setup and boot from test time.
set -euo pipefail
cd "$(dirname "$0")/.."
root="$(cd ../.. && pwd)"
junit_dir="${JUNIT_DIR:-$root/dist/junit}"

files=()
if [[ -n "${SHARD_PLAN:-}" ]]; then
  slice="$(node "$root/tools/shard/cli.mjs" slice rails)"
  while IFS= read -r line; do
    [[ -n "$line" ]] && files+=("$line")
  done <<<"$slice"
  if [[ ${#files[@]} -eq 0 ]]; then
    echo "rails: no spec files on shard $((SHARD_INDEX + 1)) of $SHARD_PLAN"
    exit 0
  fi
fi

mkdir -p "$junit_dir"
now() { node -e 'process.stdout.write(String(Date.now() / 1000))'; }
started="$(now)"
status=0
bundle exec rspec \
  --format progress \
  --format RspecJunitFormatter --out "$junit_dir/rails.xml" \
  ${files[@]+"${files[@]}"} || status=$?
printf '%s %s\n' "$started" "$(now)" >"$junit_dir/rails.time"
exit "$status"
