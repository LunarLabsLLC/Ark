set -euo pipefail
cd "$(dirname "$0")/../.."
bash tests/agent/finds-wrong-orders.sh
bash deploy/systemd/agent/archive.sh
CGO_ENABLED=0 go test -trimpath -c -o dist/agent-ark ./backend/internal/app
CGO_ENABLED=0 go test -trimpath -c -o dist/agent-approved ./agent/cmd/ark-agent
[ "$#" -gt 0 ] || set -- debian ubuntu arch fedora
out="${ARK_AGENT_OUT:-$PWD/dist/agent-evidence}"
mkdir -p "$out"
running=()
for distribution in "$@"; do
  docker build --quiet --target "$distribution" --tag "ark-recovery-$distribution" tests/recovery/machines >/dev/null
  bash tests/agent/machine.sh "$distribution" > "$out/$distribution.md" 2>&1 &
  running+=("$!")
done
failed=0
for i in "${!running[@]}"; do
  wait "${running[$i]}" || failed=1
  shift_to=$((i + 1))
  cat "$out/${!shift_to}.md"
done
exit "$failed"
