#!/usr/bin/env bash
. "$(dirname "$0")/lib.sh"
chmod 711 "$work"; src="$work/meta"; metadata_fixture "$src"; cp "$(command -v restic)" "$work/restic"
capture() {
  local name="$1" user="$2" caps="$3"
  sudo install -d -o "$user" -m 700 "$work/$name"
  sudo systemd-run --quiet --wait --pipe --collect -p "User=$user" -p NoNewPrivileges=yes -p "AmbientCapabilities=$caps" -p "CapabilityBoundingSet=$caps" \
    -p PrivateNetwork=yes -E RESTIC_PASSWORD=replay -E "RESTIC_CACHE_DIR=$work/$name/cache" -E "RESTIC_REPOSITORY=$work/$name/repo" \
    sh -c "'$work/restic' init -q && '$work/restic' backup -q '$src' && id=\$('$work/restic' snapshots --json | sed 's/.*\"id\":\"\\([0-9a-f]*\\)\".*/\\1/') && '$work/restic' cat tree \"\$id:$src\" > '$work/$name/tree'" > "$work/$name.log" 2>&1
  echo $?
}
tree() { sudo cat "$work/$1/tree" | jq -S '[.nodes[] | del(.atime)]'; }
without_trusted() { tree "$1" | jq -S 'map(if .extended_attributes then .extended_attributes |= map(select(.name | startswith("trusted.") | not)) | if .extended_attributes == [] then del(.extended_attributes) else . end else . end)'; }
trusted() { tree "$1" | jq '[.[].extended_attributes // [] | .[] | select(.name | startswith("trusted."))] | length'; }

heading "What the backup itself contains, by the rights of the process"
row "root: exit code" 0 "$(capture root root "$(printf '%s ' CAP_SYS_ADMIN CAP_DAC_READ_SEARCH CAP_DAC_OVERRIDE CAP_FOWNER)")"
row "agent user with CAP_DAC_READ_SEARCH: exit code" 0 "$(capture agent nobody CAP_DAC_READ_SEARCH)"
row "  messages about something missing" 0 "$(wc -l < "$work/agent.log")"
row "agent user with CAP_SYS_ADMIN too: exit code" 0 "$(capture admin nobody 'CAP_DAC_READ_SEARCH CAP_SYS_ADMIN')"
row "entries, root" 16 "$(tree root | jq length)"
row "trusted attributes: root, agent, agent with CAP_SYS_ADMIN" "1 0 1" "$(trusted root) $(trusted agent) $(trusted admin)"
row "file capability and ACL in the tree of the agent" "security.capability system.posix_acl_access user.note" "$(tree agent | jq -r '[.[].extended_attributes // [] | .[].name] | unique | join(" ")')"
row "everything else is equal to root" 0 "$(code diff <(without_trusted root) <(without_trusted agent))"
printf '\nDifferences: %s\n' "$differences"
