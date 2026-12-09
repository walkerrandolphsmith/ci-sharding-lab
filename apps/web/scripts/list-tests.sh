#!/usr/bin/env bash
# Prints every unit test file, relative to the project root, one per line.
# The shard planner splits this list. Sorted with LC_ALL=C so every machine
# sees the same order.
set -euo pipefail
cd "$(dirname "$0")/.."
find src -name '*.test.ts' -o -name '*.test.tsx' | LC_ALL=C sort
