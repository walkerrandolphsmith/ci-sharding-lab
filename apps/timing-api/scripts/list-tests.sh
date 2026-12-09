#!/usr/bin/env bash
# Prints every Go package that has tests, relative to the project root, one
# per line. A package is the smallest unit `go test` runs on its own, so it
# plays the role a test file plays in the other projects.
set -euo pipefail
cd "$(dirname "$0")/.."
here="$(pwd -P)"
go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.Dir}}{{end}}' ./... \
  | sed -e "s|^$here/||" -e '/^$/d' \
  | LC_ALL=C sort
