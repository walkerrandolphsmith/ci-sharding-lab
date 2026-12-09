#!/usr/bin/env bash
# Plans the same files with two setup costs, without running anything:
#
#   hosted      per-project setup measured on GitHub hosted runners
#               (docs/evidence/hosted-setup.json, see hosted-setup.md)
#   prebuilt    near-zero setup, a self-hosted pool whose image already has
#               every toolchain and warm caches
#
# File durations come from the API's history, so run make compare first.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"
CLI=(node tools/shard/cli.mjs)
WORK="$(mktemp -d "${TMPDIR:-/tmp}/setup-what-if.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT
HOSTED=docs/evidence/hosted-setup.json
PREBUILT='{"rails":0,"timing-api":0,"web":0}'

step() { printf '\n\033[1m%s\033[0m\n' "$*"; }

step "1. Setup measured on GitHub hosted runners ($HOSTED)"
"${CLI[@]}" plan --setup "$HOSTED" --plan-dir "$WORK/hosted"

step "2. Near-zero setup: a self-hosted pool with a prebuilt image"
"${CLI[@]}" plan --setup "$PREBUILT" --plan-dir "$WORK/prebuilt"

step "3. Shard count against the longest shard, hosted setup"
"${CLI[@]}" simulate --setup "$HOSTED" ${SIMULATE_JSON:+--json "$SIMULATE_JSON"}
