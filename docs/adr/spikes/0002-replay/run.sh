#!/usr/bin/env bash
set -uo pipefail
cd "$(dirname "$0")"
out="${ARK_REPLAY_OUT:-/data/ark-replay/results}"
mkdir -p "$out"
[ "$#" -gt 0 ] || set -- lock prune writers gateway dump metadata engines route container
failed=0
declare -A jobs
for name in "$@"; do timeout "${ARK_REPLAY_LIMIT:-70}" "./$name.sh" > "$out/$name.md" 2> "$out/$name.err" & jobs[$name]=$!; done
for name in "$@"; do
  wait "${jobs[$name]}"; status=$?
  echo "== $name"
  cat "$out/$name.md"
  [ ! -s "$out/$name.err" ] || { echo "-- stderr"; tail -5 "$out/$name.err"; }
  [ "$status" = 0 ] && grep -qx 'Differences: 0' "$out/$name.md" || { echo "-- FAILED, exit code $status"; failed=1; }
done
exit "$failed"
