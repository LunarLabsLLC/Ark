#!/usr/bin/env bash
. "$(dirname "$0")/lib.sh"
chmod 711 "$work"; src="$work/source"; metadata_fixture "$src"
sudo bash -c "mkdir '$src/folder' && setfattr -n user.note -v kept '$src/folder' && setfacl -d -m u:1234:rx '$src/folder' && chmod 750 '$src/folder'"
cp "$(command -v restic)" "$(command -v kopia)" "$work/"
root_caps='CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_FSETID CAP_MKNOD CAP_SETFCAP CAP_SETGID CAP_SETUID CAP_SYS_ADMIN'
run() {
  local home="$1" user="$2" caps="$3" status; shift 3
  sudo systemd-run --quiet --wait --pipe --collect -p "User=$user" -p NoNewPrivileges=yes -p "AmbientCapabilities=$caps" \
    -p "CapabilityBoundingSet=$caps" -p PrivateNetwork=yes -E "HOME=$work/$home" -E RESTIC_PASSWORD=fixture -E KOPIA_PASSWORD=fixture \
    -E "RESTIC_REPOSITORY=$work/$home/repository" -E "RESTIC_CACHE_DIR=$work/$home/cache" -E KOPIA_CHECK_FOR_UPDATES=false \
    -E "KOPIA_CONFIG_PATH=$work/$home/kopia.config" -E "KOPIA_CACHE_DIRECTORY=$work/$home/cache" -E "KOPIA_LOG_DIR=$work/$home/logs" \
    -- "$@" > "$work/$home.out" 2> "$work/$home.messages"
  status=$?
  cat "$work/$home.messages" >> "$work/$home.all"
  printf '| %s | `%s` | %s | %s |\n' "$home" "$(printf '%s ' "$@" | sed "s#$work/##g; s# \$##")" "$status" \
    "$(sed "s#$work/##g; s#|#/#g" "$work/$home.messages" | tr '\r' '\n' | grep -v '^ *$' | tail -3 | paste -sd ' ' | sed 's#^$#none#')"
}
restic_pair() {
  sudo install -d -o "$2" -m 711 "$work/$1"
  run "$1" "$2" "$3" "$work/restic" init -q
  run "$1" "$2" "$3" "$work/restic" backup "$src"
  run "$1" root "$root_caps" "$work/restic" restore "latest:$src" --target "$work/$1/restored"
}
kopia_pair() {
  sudo install -d -o "$2" -m 711 "$work/$1"
  run "$1" "$2" "$3" "$work/kopia" repository create filesystem --path "$work/$1/repository"
  run "$1" "$2" "$3" "$work/kopia" snapshot create --json "$src"
  cp "$work/$1.out" "$work/$1.snapshot"
  run "$1" root "$root_caps" "$work/kopia" restore "$(jq -r .rootEntry.obj "$work/$1.snapshot")" "$work/$1/restored"
}
printf '%s\n' "Run $(date -u +%FT%TZ), $(uname -srm), $(systemctl --version | head -1), file system $(findmnt -no FSTYPE -T "$work"), $(python3 --version)." '' \
  "- $("$work/restic" version), SHA-256 of the program \`$(sha256sum < "$work/restic" | cut -d' ' -f1)\`" \
  "- kopia $("$work/kopia" --version), SHA-256 of the program \`$(sha256sum < "$work/kopia" | cut -d' ' -f1)\`" '' \
  'Each command ran in its own systemd unit with `NoNewPrivileges` and without a network. `-root` made the backup as root with '"$root_caps"'. `-agent` made it as `nobody` with only CAP_DAC_READ_SEARCH. Every restore ran as root with the rights of `-root`.' '' \
  '| Run | Command | Exit code | Last messages |' '| --- | --- | --- | --- |'
restic_pair restic-root root "$root_caps"
kopia_pair kopia-root root "$root_caps"
restic_pair restic-agent nobody CAP_DAC_READ_SEARCH
kopia_pair kopia-agent nobody CAP_DAC_READ_SEARCH
printf '\n%s\n\n%s\n%s\n' 'Kept after the restore, compared with the source by `engines.py`:' \
  '| | restic, root | kopia, root | restic, agent | kopia, agent |' '| --- | --- | --- | --- | --- |'
sudo python3 -I "$here/engines.py" "$src" "$work"/{restic-root,kopia-root,restic-agent,kopia-agent}/restored > "$work/kept"
cat "$work/kept"

kept() { awk -F' [|] ' -v name="| $1" -v column="$2" '$1 == name { sub(/ \|$/, "", $column); print $column }' "$work/kept"; }
printf '\nSummary of the kopia snapshots, as kopia wrote it:\n\n'
for name in kopia-root kopia-agent; do printf -- '- %s: `%s`\n' "$name" "$(jq -c .rootEntry.summ "$work/$name.snapshot")"; done
heading "What ADR 0002 relies on"
for name in 'hard link' '`user.*` attribute' 'file capability' 'ACL' 'device number'; do
  all="$(kept "$name" 2 | grep -oE '[0-9]+$')"
  row "restic, root: $name" "$all of $all" "$(kept "$name" 2)"
  row "kopia, root: $name" "0 of $all" "$(kept "$name" 3)"
done
row "kopia, root: errors and ignored errors in the summary of the snapshot" "0 0" "$(jq -r '.rootEntry.summ | "\(.numFailed // 0) \(.numIgnoredErrors // 0)"' "$work/kopia-root.snapshot")"
row "kopia, root: messages that name a file or a kind of file it left out" 0 "$(grep -ciE 'fifo|device|byte|attribute|capabilit|acl|unsupported|unknown|ignor|skip|warn|error' "$work/kopia-root.all")"
row "options of kopia for attributes, ACLs or hard links" 0 "$( { "$work/kopia" snapshot create --help-full; "$work/kopia" policy set --help-full; "$work/kopia" restore --help-full; } 2>&1 | grep -ciE 'xattr|extended attr|acl|hard ?link')"
printf '\nDifferences: %s\n' "$differences"
