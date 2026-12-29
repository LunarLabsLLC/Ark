#!/usr/bin/env bash
. "$(dirname "$0")/lib.sh"
export RESTIC_REPOSITORY="$work/repo"
restic init >/dev/null
cat > "$work/receive" <<'S'
#!/bin/sh
cat "$1/pipe" || exit 1
status="$(cat "$1/status")"
exit "$status"
S
chmod +x "$work/receive"
separate() {
  local dir; dir="$(mktemp -d "$work/pipe.XXXX")"; mkfifo "$dir/pipe" "$dir/status"
  ( "$@" > "$dir/pipe" & wait $!; echo $? > "$dir/status" ) &
  restic backup --stdin-from-command --stdin-filename db.sql -- "$work/receive" "$dir"
}
good() { seq 1 100000; }
broken() { seq 1 100000; return 1; }
killed() { seq 1 100000; kill -KILL "$BASHPID"; }

heading "The dump runs in its own process, restic only reads a pipe"
row "dump that succeeds" 0 "$(code separate good)"
row "  snapshots" 1 "$(restic snapshots --json | jq length)"
row "  the same bytes" "$(good | sha256sum)" "$(restic dump latest db.sql | sha256sum)"
row "dump that ends with an error" 1 "$(code separate broken)"
row "dump that is killed" 1 "$(code separate killed)"
row "  snapshots" 1 "$(restic snapshots --json | jq length)"
printf '\nDifferences: %s\n' "$differences"
