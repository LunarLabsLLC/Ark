#!/usr/bin/env bash
set -uo pipefail
cd "$(dirname "$0")" || exit
evidence="${ARK_RECOVERY_OUT:-$PWD/evidence}/planted-difference.md"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$(dirname "$evidence")"
cases=(
  'ACL|PLANT|setfacl -b acl'
  'ACL|PLANT|setfacl -m u:5:r hard'
  'file capability|PLANT|setcap cap_sys_admin+ep setuid'
  '`user.*` attribute|PLANT|setfattr -n user.leak -v new user'
  'mode, with setuid|PLANT|chmod 700 ..'
  'time, to the nanosecond|PLANT|touch -d 2001-01-01 ..'
  '`user.*` attribute|RESTORE|--exclude-xattr user.second'
  'links from outside the folder|PLANT|t="$(stat -c %y .)" && ln -f /restored/db/srv/db/files/time time && touch -d "$t" .|2'
)
jobs=() failed=0
for number in "${!cases[@]}"; do
  IFS='|' read -r _ kind change _ <<< "${cases[$number]}"
  env "ARK_RECOVERY_$kind=$change" ARK_RECOVERY_STORAGES=versitygw ARK_RECOVERY_OUT="$work/$number" ./run.sh debian > "$work/$number.log" 2>&1 & jobs[number]=$!
done
{
  printf '# recovery-runner-finds-difference\n\nRun %s. Each line is one run of `tests/recovery/run.sh debian` against VersityGW. `PLANT` changes the restored `web` in its directory `files`, so `..` is the top directory of the repository. `RESTORE` adds the option to the restore of `web`. The runner has to end with 1, for this one difference and no other. A hard link between the two restores is a difference of both, so it counts twice\n\n| Changed | Has to be named | Named | Differences | Exit code | |\n| --- | --- | --- | --- | --- | --- |\n' "$(date -u +%FT%TZ)"
  for number in "${!cases[@]}"; do
    IFS='|' read -r expected kind change differences <<< "${cases[$number]}"
    wait "${jobs[$number]}"; got=$?
    named="$(sed -n 's/^| web: checks that found a difference to the source | none | \(.*\) | DIFFERENT |$/\1/p' "$work/$number.log")"
    count="$(sed -n 's/^Differences: //p' "$work/$number.log")"
    verdict=found
    [ "$named" = "$expected" ] && [ "$count" = "${differences:-1}" ] && [ "$got" = 1 ] || { verdict='NOT FOUND'; failed=1; cat "$work/$number.log" >&2; }
    printf '| `ARK_RECOVERY_%s="%s"` | %s | %s | %s | %s | %s |\n' "$kind" "$change" "$expected" "$named" "$count" "$got" "$verdict"
  done
  [ "$failed" = 0 ]
} > "$evidence"
failed=$?
cat "$evidence"
[ "$failed" = 0 ] || { echo "FAIL recovery-runner-finds-difference"; exit 1; }
echo "ok   recovery-runner-finds-difference"
