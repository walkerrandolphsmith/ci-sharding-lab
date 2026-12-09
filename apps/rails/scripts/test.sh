#!/usr/bin/env bash
# Runs the Rails unit tests (RSpec) and writes JUnit XML.
#
#   SHARD_FILES  optional path to a file listing spec files (one per line,
#                relative to apps/rails). When set, only those files run.
#   JUNIT_FILE   optional output path. Defaults to dist/junit/rails/all.xml
#                at the workspace root.
set -euo pipefail
cd "$(dirname "$0")/.."
root="$(cd ../.. && pwd)"
junit="${JUNIT_FILE:-$root/dist/junit/rails/all.xml}"
mkdir -p "$(dirname "$junit")"

files=()
if [[ -n "${SHARD_FILES:-}" ]]; then
  while IFS= read -r line; do
    [[ -n "$line" ]] && files+=("$line")
  done < "$SHARD_FILES"
  if [[ ${#files[@]} -eq 0 ]]; then
    echo "rails: this shard has no spec files"
    printf '<?xml version="1.0" encoding="UTF-8"?>\n<testsuite name="rspec" tests="0" failures="0" errors="0" time="0"></testsuite>\n' > "$junit"
    exit 0
  fi
fi

exec bundle exec rspec \
  --format progress \
  --format RspecJunitFormatter --out "$junit" \
  ${files[@]+"${files[@]}"}
