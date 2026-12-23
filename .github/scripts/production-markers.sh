#!/usr/bin/env bash
# Fail when the DEV build's markers are in the tree. CI runs this for everything that goes to main: the dev branch
# keeps them on purpose, main must never carry them. Usage: production-markers.sh [repository root]
set -euo pipefail
cd "${1:-.}"

bad=0
# refuse FILE PATTERN: the file must exist (a moved file must not silently switch the check off) and not match.
refuse() {
  if [ ! -f "$1" ]; then
    echo "::error::$1 is missing: update .github/scripts/production-markers.sh"
    bad=1
  elif grep -nE "$2" "$1"; then
    echo "::error file=$1::DEV marker in $1: main must carry the production build"
    bad=1
  fi
}

refuse frontend/src/platform/dev/dev.ts '\bDEV\b[^=]*=[[:space:]]*true'
refuse internal/config/dev.go '\bDev\b[^=]*=[[:space:]]*true'
refuse frontend/index.html '\[DEV\]'
refuse internal/assets/static/manifest.webmanifest '\[DEV\]'

if [ "$bad" = 0 ]; then echo "No DEV markers."; fi
exit "$bad"
