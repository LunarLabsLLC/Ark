#!/usr/bin/env bash
. "$(dirname "$0")/lib.sh"
start_minio 9102
mc mb --with-lock root/prune >/dev/null && mc retention set --default COMPLIANCE 1d root/prune >/dev/null
for kind in writer reader maintenance; do identity "$kind" "p-$kind" prune m1; done
repo=prune/m1
as p-maintenance init >/dev/null
mkdir -p "$work/src"
for n in $(seq 1 400); do head -c 40K /dev/urandom > "$work/src/f$n"; done
as p-writer backup "$work/src" >/dev/null 2>&1
for n in $(seq 1 2 400); do rm "$work/src/f$n"; done
as p-writer backup "$work/src" >/dev/null 2>&1
old="$(as p-reader --no-lock snapshots --json | jq -r 'sort_by(.time)[0].id')"
new="$(as p-reader --no-lock snapshots --json | jq -r 'sort_by(.time)[1].id')"
inventory prune m1 > "$work/generation1"

heading "One plan: forget, then a prune that dies"
row "forget the full ID" 0 "$(code as p-maintenance forget "$old")"
row "snapshots left" "$new" "$(as p-reader --no-lock snapshots --json | jq -r '.[].id')"
as p-maintenance --limit-upload 400 prune --max-unused 0 > "$work/prune.log" 2>&1 &
sleep 4
row "prune is still running when it is killed" yes "$(pgrep -f 'limit-upload 400 prune' >/dev/null && echo yes || echo no)"
pkill -KILL -f 'limit-upload 400 prune'; wait 2>/dev/null
row "it was repacking" yes "$(grep -q '^repacking packs' "$work/prune.log" && ! grep -qE '^(rebuilding index|removing|deleting)' "$work/prune.log" && echo yes || echo no)"
row "restore after the crash" 0 "$(code as p-reader --no-lock restore "$new" --target "$work/r1")"
row "restored equals source" 0 "$(code diff -r "$work/src" "$work/r1$work/src")"
row "check --read-data after the crash" 0 "$(code as p-reader --no-lock check --read-data)"
row "second prune is stopped by the lock that was left" 11 "$(code as p-maintenance prune --max-unused 0)"
row "unlock --remove-all, after the process is known to be gone" 0 "$(code as p-maintenance unlock --remove-all)"
row "prune again" 0 "$(code as p-maintenance prune --max-unused 0)"
row "check --read-data" 0 "$(code as p-reader --no-lock check --read-data)"

heading "What the first inventory is worth after the prune"
inventory prune m1 > "$work/any"
mc ls --recursive --json root/prune/m1/ | jq -r '"m1/" + .key' | grep -v '^m1/locks/' | sort > "$work/current"
row "recorded objects that are no longer current" yes "$([ "$(cut -f1 "$work/generation1" | sort | comm -23 - "$work/current" | wc -l)" -gt 0 ] && echo yes || echo no)"
row "current objects that the first inventory does not know" yes "$([ "$(cut -f1 "$work/generation1" | sort | comm -13 - "$work/current" | wc -l)" -gt 0 ] && echo yes || echo no)"
row "copy the first inventory to a new bucket" 0 "$(code recover "$work/generation1" prune before)"
identity reader before-reader before m1; repo=before/m1
row "both snapshots are there" 2 "$(as before-reader --no-lock snapshots --json | jq length)"
row "check --read-data there" 0 "$(code as before-reader --no-lock check --read-data)"

heading "Reader without a lock while prune runs"
repo=prune/m1
for n in $(seq 2 4 400); do rm -f "$work/src/f$n"; done
as p-writer backup "$work/src" >/dev/null 2>&1
as p-reader --no-lock --limit-download 700 restore "$new" --target "$work/r2" > "$work/reader.log" 2>&1 &
reader=$!
sleep 2
as p-maintenance forget "$new" >/dev/null 2>&1
row "forget and prune finish" 0 "$(code as p-maintenance prune --max-unused 0)"
wait "$reader"; status=$?
row "the restore that ran beside it fails" 1 "$status"
printf '\nDifferences: %s\n' "$differences"
