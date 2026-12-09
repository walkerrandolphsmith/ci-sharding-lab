#!/usr/bin/env bash
# Prints every spec file, relative to the project root, one per line.
set -euo pipefail
cd "$(dirname "$0")/.."
find spec -name '*_spec.rb' | LC_ALL=C sort
