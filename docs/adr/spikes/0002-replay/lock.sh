#!/usr/bin/env bash
. "$(dirname "$0")/lib.sh"
start_minio 9101
mkdir -p "$work/src" && head -c 70M /dev/urandom > "$work/src/keep.bin"
seq 1 200000 > "$work/src/lines.txt"
mc mb --with-lock root/locked >/dev/null && mc retention set --default COMPLIANCE 1d root/locked >/dev/null
mc mb root/open >/dev/null && mc version enable root/open >/dev/null
for bucket in locked open; do
  for kind in writer reader maintenance; do identity "$kind" "$bucket-$kind" "$bucket" m1; done
  identity maintenance-deny "$bucket-deny" "$bucket" m1
  repo="$bucket/m1"
  as "$bucket-maintenance" init >/dev/null
done

heading "Identities, bucket with lock"
repo=locked/m1
row "writer: backup" 0 "$(code as locked-writer backup "$work/src")"
row "writer: forget" 3 "$(code as locked-writer forget --keep-last 1 --prune --group-by '' --keep-tag none latest)"
row "reader: snapshots without --no-lock" 1 "$(code as locked-reader snapshots)"
row "reader: check --read-data --no-lock" 0 "$(code as locked-reader --no-lock check --read-data)"
row "reader: restore --no-lock" 0 "$(code as locked-reader --no-lock restore latest --target "$work/r0")"
row "restored equals source" 0 "$(code diff -r "$work/src" "$work/r0$work/src")"
inventory locked m1 > "$work/recorded"
snapshot="$(as locked-reader --no-lock snapshots --json | jq -r '.[0].id')"
row "inventory holds config, key, snapshot, index, packs" "1 1 1 1 yes" "$(
  for kind in config keys/ snapshots/ index/; do printf '%s ' "$(grep -c "^m1/$kind" "$work/recorded")"; done
  [ "$(grep -c '^m1/data/' "$work/recorded")" -gt 0 ] && echo yes)"
row "each object except config is named by the SHA-256 of its contents" 0 "$(
  grep -v '^m1/config' "$work/recorded" | while IFS=$'\t' read -r key version; do
    [ "$(mc cat --version-id "$version" "root/locked/$key" | sha256sum | cut -c1-64)" = "${key##*/}" ] || echo bad
  done | wc -l)"

heading "What refuses the deletion of one version"
pack="$(grep '^m1/data/' "$work/recorded" | head -1)"; key="${pack%%$'\t'*}"; version="${pack##*$'\t'}"
row "lock, maintenance without the right" 1 "$(code mc rm --version-id "$version" "locked-maintenance/locked/$key")"
row "  the reason is the lock, not the policy" yes "$(said worm)"
row "lock, maintenance with an explicit deny" 1 "$(code mc rm --version-id "$version" "locked-deny/locked/$key")"
row "  the reason is the policy" yes "$(said 'access denied')"
row "lock, root with every right" 1 "$(code mc rm --version-id "$version" "root/locked/$key")"
row "  the reason is the lock" yes "$(said worm)"
repo=open/m1; as open-writer backup "$work/src" >/dev/null 2>&1; inventory open m1 > "$work/recorded-open"
remove_open() {
  local line; line="$(sed -n "$2p" <(grep '^m1/data/' "$work/recorded-open"))"
  row "no lock, $1: exit code" "$3" "$(code mc rm --version-id "${line##*$'\t'}" "$1/open/${line%%$'\t'*}")"
  row "  versions left with this ID" "$4" "$(versions open | jq -r .versionId | grep -c -- "${line##*$'\t'}")"
}
row "packs in the bucket without lock, at least 3" yes "$([ "$(grep -c '^m1/data/' "$work/recorded-open")" -ge 3 ] && echo yes || echo no)"
remove_open open-writer 1 1 1
remove_open open-deny 1 1 1
remove_open open-maintenance 1 0 0
remove_open root 2 0 0

heading "Overwritten pack, everything deleted, recovery from the recorded versions"
repo=locked/m1
echo garbage > "$work/garbage"
row "writer overwrites a pack" 0 "$(code mc cp "$work/garbage" "locked-writer/locked/$key")"
row "reader: check finds it" 1 "$(code as locked-reader --no-lock check --read-data)"
row "newest version no longer matches its name" no "$([ "$(mc cat "root/locked/$key" | sha256sum | cut -c1-64)" = "${key##*/}" ] && echo yes || echo no)"
mc rm --recursive --force root/locked/m1/ >/dev/null 2>&1
row "root deletes every object: current objects left" 0 "$(mc ls --recursive root/locked/m1/ | wc -l)"
row "copy the recorded versions to a new bucket" 0 "$(code recover "$work/recorded" locked recovered)"
identity reader recovered-reader recovered m1
repo=recovered/m1
row "check --read-data there, reader, no unlock needed" 0 "$(code as recovered-reader --no-lock check --read-data)"
row "restore there" 0 "$(code as recovered-reader --no-lock restore "$snapshot" --target "$work/r1")"
row "restored equals source" 0 "$(code diff -r "$work/src" "$work/r1$work/src")"
newest="$(versions locked | jq -r --arg k "$key" 'select(.key == $k and .isDeleteMarker != true) | [.versionOrdinal, .versionId] | @tsv' | sort -nr | head -1 | cut -f2)"
row "recovery by the newest version would take the false pack" yes "$([ "$newest" != "$version" ] && echo yes || echo no)"
printf '\nDifferences: %s\n' "$differences"
