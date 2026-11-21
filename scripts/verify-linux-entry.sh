#!/bin/sh
# Runs only inside the isolated tooling image, not against a business workspace.
set -eu
sh -n start.sh
sh start.sh --demo-seed --check
node scripts/verify-desktop.mjs

# The wrapper execs Node, so its PID receives termination and owns shutdown.
sh start.sh --demo-seed --no-open >/tmp/launcher.log 2>&1 &
launcher_pid=$!
cleanup() { kill -TERM "$launcher_pid" 2>/dev/null || true; wait "$launcher_pid" 2>/dev/null || true; }
trap cleanup EXIT INT TERM
node --input-type=module -e '
const deadline=Date.now()+120000;
let ready=false;
while(Date.now()<deadline){try{ready=(await fetch("http://127.0.0.1:8083/",{signal:AbortSignal.timeout(1000)})).ok;if(ready)break}catch{}await new Promise(r=>setTimeout(r,200))}
if(!ready)throw new Error("POSIX launcher readiness timed out");
'
if sh start.sh --demo-seed --check >/tmp/collision.log 2>&1; then
  echo 'Second launch unexpectedly took over an occupied port' >&2
  exit 1
fi
kill -0 "$launcher_pid"
kill -TERM "$launcher_pid"
wait "$launcher_pid"
trap - EXIT INT TERM
test ! -f .sentinel/demo/portal/portal.lock
test ! -f .sentinel/demo/collector.db.collector.lock
if PATH=/usr/local/bin:/usr/bin:/bin sh start.sh --demo-seed --check >/tmp/missing-go.log 2>&1; then
  echo 'Missing Go toolchain unexpectedly passed preflight' >&2
  exit 1
fi
grep -q 'go failed' /tmp/missing-go.log
echo 'PASS: POSIX entry point, port collision, SIGTERM cleanup and missing dependency'
