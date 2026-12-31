#!/usr/bin/env bash
set -uo pipefail
cd "$(dirname "$0")" || exit
drill="${ARK_RECOVERY_DRILL:-drill}" out="${ARK_RECOVERY_OUT:-$PWD/evidence}" logs="$(mktemp -d)"
trap 'rm -rf "$logs"' EXIT
export given=/tmp/ark-recovery-downloads restic_archive=restic_0.20.0_linux_amd64.bz2 old_archive=restic_0.13.1_linux_amd64.bz2
[ "$#" -gt 0 ] || set -- debian ubuntu arch fedora
mkdir -p "$out" "$given"
sudo install -d -o "$(id -u)" /data/ark-replay
release() {
  [ ! -s "$given/$1" ] || return 0
  local version="${1#restic_}" from published
  from="https://github.com/restic/restic/releases/download/v${version%%_*}"
  published="$(curl -fsSL --retry 3 "$from/SHA256SUMS")" && grep -qxF "$(grep " $1\$" restic.sha256)" <<< "$published" || { echo "restic.sha256 is not what restic published for $1" >&2; return 1; }
  curl -fsSL --retry 3 -o "$logs/$1" "$from/$1" && mv "$logs/$1" "$given/$1"
}
release "$restic_archive" && release "$old_archive" && (checksums="$PWD/restic.sha256"; cd "$given" && sha256sum --check "$checksums" >&2) || exit 1
declare -A jobs
for distribution in "$@"; do docker build --quiet --target "$distribution" --tag "ark-recovery-$distribution" machines >/dev/null & jobs[$distribution]=$!; done
for distribution in "$@"; do wait "${jobs[$distribution]}" || { echo "no machine for $distribution" >&2; exit 1; }; done
jobs=() failed=0
for distribution in "$@"; do
  for storage in ${ARK_RECOVERY_STORAGES:-minio versitygw}; do
    name="$distribution-$storage"
    timeout 300 "./$drill.sh" "$distribution" "$storage" > "$out/$name.md" 2> "$logs/$name" & jobs[$name]=$!
  done
done
for name in "${!jobs[@]}"; do
  wait "${jobs[$name]}"; status=$?
  cat "$out/$name.md" "$logs/$name"
  if [ "$status" = 0 ] && grep -qx 'Differences: 0' "$out/$name.md"; then echo "PASSED $name"; else echo "FAILED $name, exit code $status"; failed=1; fi
done
exit "$failed"
