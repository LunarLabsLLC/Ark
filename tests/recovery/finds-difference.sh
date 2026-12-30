#!/usr/bin/env bash
set -uo pipefail
cd "$(dirname "$0")" || exit
evidence="${ARK_RECOVERY_OUT:-$PWD/evidence}/planted-difference.md"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$(dirname "$evidence")"
export ARK_RECOVERY_OUT="$work" ARK_RECOVERY_PLANT='setfacl -b acl'
./run.sh debian > "$work/log" 2>&1
got=$?
{
  printf '# recovery-runner-finds-difference\n\nRun %s. `ARK_RECOVERY_PLANT="%s" tests/recovery/run.sh debian` takes one ACL away from the restored `web` before the comparison\n\n```console\n' "$(date -u +%FT%TZ)" "$ARK_RECOVERY_PLANT"
  grep -E 'DIFFERENT|^Differences|^PASSED|^FAILED' "$work/log"
  printf '[exit code %s]\n```\n' "$got"
} | tee "$evidence"
row='| web: checks that found a difference to the source | none | ACL | DIFFERENT |'
[ "$got" = 1 ] && [ "$(grep -cF DIFFERENT "$work/log")" = 2 ] && [ "$(grep -cxF "$row" "$work/log")" = 2 ] && [ "$(grep -cx 'Differences: 1' "$work/log")" = 2 ] || { cat "$work/log"; echo "FAIL recovery-runner-finds-difference"; exit 1; }
echo "ok   recovery-runner-finds-difference"
