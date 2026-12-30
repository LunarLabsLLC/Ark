#!/usr/bin/env bash
set -euo pipefail
[ "$#" -gt 0 ] || { echo "usage: scripts/boat.sh <command...>   (ARK_BOAT_BOX picks the sandbox, default ark-build)" >&2; exit 2; }
root="$(cd "$(dirname "$0")/.." && pwd)"
[ -f "$root/go.mod" ] && grep -q '^module github.com/LunarLabsLLC/Ark$' "$root/go.mod" || { echo "boat.sh: $root is not the Ark repository" >&2; exit 2; }
box="${ARK_BOAT_BOX:-ark-build}"
id="$(boat list --filter rsp --json | jq -r --arg n "$box" '[.sandboxes[] | select(.name == $n)][0] | .id // empty')"
if [ -z "$id" ]; then
  id="$(boat new --name "$box" --no-env --label project=ark --json | jq -r 'select(.event == "ready") | .id')"
else
  boat resume "$id" >/dev/null 2>&1 || true
fi
boat ssh "$id" -- 'rm -rf ~/Ark' >/dev/null
boat push "$id" "$root" --to /home/user/Ark >/dev/null
read -r -d '' setup <<'EOF' || true
export PATH="$HOME/.ark-tools/bin:$HOME/.cargo/bin:$PATH"
cd ~/Ark || exit 1
command -v maid >/dev/null || cargo install maid --locked -q
if ! [ -x "$HOME/.ark-tools/bin/golangci-lint" ] || ! [ -x "$HOME/.ark-tools/bin/syft" ]; then
  mkdir -p "$HOME/.ark-tools"
  python3 -c '
import shlex, yaml
ci = yaml.safe_load(open(".github/workflows/ci.yml"))
print("\n".join(f"export {k}={shlex.quote(str(v))}" for k, v in ci["env"].items()))
for job in ci["jobs"].values():
    for step in job["steps"]:
        if step.get("name", "").startswith("Install "):
            print("(\n" + step["run"] + "\n)")
' | RUNNER_TEMP="$HOME/.ark-tools" GITHUB_PATH=/dev/null bash -e >/dev/null
fi
EOF
boat ssh "$id" -- "$setup
bash -lc $(printf '%q' "$*")"
