#!/bin/sh
# Use the same launcher as Windows; exec preserves signals and its exit status.
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
if ! command -v node >/dev/null 2>&1; then
  printf '%s\n' 'Node.js is required. Install the supported project toolchain and retry.' >&2
  exit 1
fi
exec node "$root/scripts/start-dev.mjs" "$@"
