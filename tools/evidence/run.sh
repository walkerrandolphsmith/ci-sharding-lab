#!/usr/bin/env bash
# Regenerates the README evidence from a fresh run of the lab.
#
# This RESETS the local stack (the history is deleted), then:
#   1. runs all three strategies with no history (cold start)
#   2. runs them again, now planned from history (warm). Setup here is the
#      laptop's: every toolchain installed, caches warm.
#   3. estimates the longest shard for 2 to 6 shards
#   4. plans with the setup measured on GitHub hosted runners, and with
#      near-zero setup (a self-hosted pool with a prebuilt image)
#   5. replays losing and restoring the history
#
# Each step's terminal output is saved under docs/evidence/ as text and
# rendered to docs/images/ with freeze (brew install charmbracelet/tap/freeze).
# Captures are scrubbed of the checkout path, home directory and user name
# before they are written, and the script stops if any remain.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"

for tool in freeze docker node; do
  command -v "$tool" >/dev/null || { echo "missing $tool" >&2; exit 1; }
done

EVIDENCE="$ROOT/docs/evidence"
IMAGES="$ROOT/docs/images"
RAW="$(mktemp -d "${TMPDIR:-/tmp}/evidence.XXXXXX")"
trap 'rm -rf "$RAW"' EXIT
mkdir -p "$EVIDENCE" "$IMAGES"
CLI=(node tools/shard/cli.mjs)
export NX_DAEMON=false NX_TUI=false

FREEZE_ARGS=(
  --language ansi
  --theme dracula
  --window
  --width 1500
  --wrap 160
  --font.size 14
  --font.ligatures=false
  --line-height 1.3
  --padding 20
  --margin 0
  --border.radius 8
)
user_name="$(id -un)"

sanitize() {
  sed -e "s|$ROOT/||g" -e "s|$ROOT|.|g" -e "s|$HOME|~|g" -e "s|$user_name|user|g" -e 's/\r//g'
}

# capture <name> <shown command> <command...>
capture() {
  local name=$1 shown=$2
  shift 2
  echo "== $name"
  {
    printf '\033[32m$\033[0m \033[1m%s\033[0m\n' "$shown"
    "$@" 2>&1
  } >"$RAW/$name.ansi"
  sanitize <"$RAW/$name.ansi" >"$RAW/$name.clean"
  if grep -q -e "$HOME" -e "$user_name" "$RAW/$name.clean"; then
    echo "capture $name still contains a path or user name" >&2
    exit 1
  fi
  sed -e $'s/\033\\[[0-9;]*m//g' "$RAW/$name.clean" >"$EVIDENCE/$name.txt"
  freeze "${FREEZE_ARGS[@]}" --output "$IMAGES/$name.png" <"$RAW/$name.clean" >/dev/null
  chmod 644 "$IMAGES/$name.png" "$EVIDENCE/$name.txt"
}

report() {
  local name=$1 title=$2
  "${CLI[@]}" report --title "$title" --markdown "$EVIDENCE/$name.md" --json "$RAW/$name.json" >/dev/null
  # Keep the JSON free of machine-specific data: it only holds relative
  # file names and timings, but sanitize anyway.
  sanitize <"$RAW/$name.json" >"$EVIDENCE/$name.json"
}

echo "== resetting the local stack (history is deleted)"
docker compose down -v >/dev/null 2>&1 || true
docker compose up -d --build --wait >/dev/null
"${CLI[@]}" wait

rm -rf dist/shard-plan dist/shard-results
capture 01-cold-start "make compare   # first run: no history yet" "${CLI[@]}" compare --run-key evidence-1
report 01-cold-start "Run 1: no history"

rm -rf dist/shard-plan dist/shard-results
capture 02-with-history "make compare   # second run: planned from run 1" "${CLI[@]}" compare --run-key evidence-2
report 02-with-history "Run 2: planned from history"

capture 03-simulate "make simulate" "${CLI[@]}" simulate --json "$RAW/simulate.json"
sanitize <"$RAW/simulate.json" >"$EVIDENCE/03-simulate.json"

export SIMULATE_JSON="$RAW/setup-what-if.json"
capture 04-setup-what-if "make setup-what-if" bash tools/evidence/setup-what-if.sh
sanitize <"$RAW/setup-what-if.json" >"$EVIDENCE/04-setup-what-if.json"

capture 05-history-demo "make history-demo" bash tools/evidence/history-demo.sh

node tools/evidence/chart.mjs "$EVIDENCE/01-cold-start.json" "$IMAGES/01-cold-start-shards.svg" "Run 1, no history: wall time per shard"
node tools/evidence/chart.mjs "$EVIDENCE/02-with-history.json" "$IMAGES/02-with-history-shards.svg" "Run 2, planned from history: wall time per shard"

echo "evidence written to docs/evidence and docs/images"
