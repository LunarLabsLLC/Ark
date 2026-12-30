#!/usr/bin/env bash
set -uo pipefail
cd "$(dirname "$0")" || exit
out="${ARK_RECOVERY_OUT:-$PWD/evidence}"
export given=/tmp/ark-recovery-downloads restic_archive=restic_0.20.0_linux_amd64.bz2 old_archive=restic_0.13.1_linux_amd64.bz2
[ "$#" -gt 0 ] || set -- debian ubuntu arch fedora
mkdir -p "$out" "$given"
sudo install -d -o "$(id -u)" /data/ark-replay
release() {
  local version="${1#restic_}" from
  from="https://github.com/restic/restic/releases/download/v${version%%_*}"
  [ -s "$given/$1" ] || curl -fsSL --retry 3 -o "$given/$1" "$from/$1" || return
  curl -fsSL --retry 3 "$from/SHA256SUMS" | grep " $1\$" > "$given/$1.sha256" && (cd "$given" && sha256sum -c "$1.sha256" >&2)
}
release "$restic_archive" && release "$old_archive" || exit 1
declare -A jobs
for distribution in "$@"; do docker build --quiet --target "$distribution" --tag "ark-recovery-$distribution" machines >/dev/null & jobs[$distribution]=$!; done
for distribution in "$@"; do wait "${jobs[$distribution]}" || { echo "no machine for $distribution" >&2; exit 1; }; done
jobs=() failed=0
for distribution in "$@"; do
  for storage in minio versitygw; do
    name="$distribution-$storage"
    timeout 300 ./drill.sh "$distribution" "$storage" > "$out/$name.md" 2> "$given/$name.err" & jobs[$name]=$!
  done
done
for name in "${!jobs[@]}"; do
  wait "${jobs[$name]}"; status=$?
  cat "$out/$name.md" "$given/$name.err"
  if [ "$status" = 0 ] && grep -qx 'Differences: 0' "$out/$name.md"; then echo "PASSED $name"; else echo "FAILED $name, exit code $status"; failed=1; fi
done
exit "$failed"
