#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
. ./orders.sh
at='"2026-12-31T00:00:00Z"'
other='{"number":1,"confirmed_at":null,"ended_at":null,"outcome":null}'
waits='{"number":2,"confirmed_at":null,"ended_at":null,"outcome":null}'
cases=(
  "waits|equal|$other,$waits"
  "is confirmed|different|$other,{\"number\":2,\"confirmed_at\":$at,\"ended_at\":null,\"outcome\":null}"
  "is missing|different|$other"
  "is there twice|different|$waits,$waits"
  "ended without the machine|different|{\"number\":2,\"confirmed_at\":null,\"ended_at\":$at,\"outcome\":\"expired\"}"
  "was carried out|different|{\"number\":2,\"confirmed_at\":$at,\"ended_at\":$at,\"outcome\":\"done\"}"
)
failed=0
for case in "${cases[@]}"; do
  IFS='|' read -r what want orders <<< "$case"
  got="$(progress_of 2 <<< "{\"data\":[$orders]}")"
  verdict=different
  [ "$got" != "$untaken" ] || verdict=equal
  printf 'the order %s: "%s" is %s\n' "$what" "$got" "$verdict"
  [ "$verdict" = "$want" ] || failed=1
done
[ "$failed" = 0 ] || { echo "FAIL agent-drill-finds-wrong-orders"; exit 1; }
echo "ok   agent-drill-finds-wrong-orders"
