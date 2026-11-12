#!/bin/sh
set -eu
exec node "$(dirname "$0")/check-release-week8.mjs" "$@"
