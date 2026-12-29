#!/usr/bin/env bash
. "$(dirname "$0")/lib.sh"
mkdir -p "$work/disk" "$work/src" && head -c 2M /dev/urandom > "$work/src/data.bin"
for machine in a b; do
  secret > "$work/$machine.secret"
  printf '%s:{SHA}%s\n' "$machine" "$(tr -d '\n' < "$work/$machine.secret" | openssl dgst -sha1 -binary | base64)" >> "$work/disk/.htpasswd"
done
rest-server --listen 127.0.0.1:9104 --path "$work/disk" --append-only --private-repos >/dev/null 2>&1 &
stops+=("kill $!"); sleep 1
rest() { local m="$1"; shift; RESTIC_REST_USERNAME="$m" RESTIC_REST_PASSWORD="$(cat "$work/$m.secret")" restic -r "rest:http://127.0.0.1:9104/${into:-$m}/" "$@"; }
http() { curl -s -o /dev/null -w '%{http_code}' -u "$1:$(cat "$work/$1.secret")" "${@:2}"; }

heading "rest-server 0.15.0 with --append-only --private-repos"
row "a creates its repository" 0 "$(code rest a init)"
row "a backs up" 0 "$(code rest a backup "$work/src")"
pack="$(cd "$work/disk/a/data" && find . -type f -printf '%f\n' | head -1)"
before="$(find "$work/disk/a/data" -name "$pack" -exec sha256sum {} + | cut -c1-64)"
row "a overwrites a pack" 403 "$(http a -X POST --data-binary garbage "http://127.0.0.1:9104/a/data/$pack")"
row "a overwrites config" 403 "$(http a -X POST --data-binary garbage "http://127.0.0.1:9104/a/config")"
row "a deletes a pack" 403 "$(http a -X DELETE "http://127.0.0.1:9104/a/data/$pack")"
row "the pack is unchanged" "$before" "$(find "$work/disk/a/data" -name "$pack" -exec sha256sum {} + | cut -c1-64)"
row "a: forget --prune" 3 "$(code rest a forget --keep-last 0 --prune --unsafe-allow-remove-all --host "$(hostname)")"
row "b reads the repository of a" 401 "$(http b "http://127.0.0.1:9104/a/config")"
into=a row "b opens the repository of a, with its password" 1 "$(into=a code rest b --no-lock snapshots)"
row "a writes a pack whose name is not its SHA-256" 400 "$(http a -X POST --data-binary garbage "http://127.0.0.1:9104/a/data/$(printf other | sha256sum | cut -c1-64)")"
printf '\nDifferences: %s\n' "$differences"
