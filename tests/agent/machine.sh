set -euo pipefail
trap 'echo "agent drill failed at line $LINENO" >&2' ERR
distribution="$1"
cut="${ARK_AGENT_CUT:-90}"
work="$(mktemp -d "$PWD/dist/agent-drill.XXXXXXXX")"
machine="agent-$(tr '[:upper:]' '[:lower:]' <<< "${work##*.}")"
ark="$work/ark"
finish() {
  docker rm -f "$machine" "$machine-ark" >/dev/null 2>&1 || true
  docker network rm "$machine" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap finish EXIT
. tests/agent/orders.sh
different=0
row() {
  local same=yes
  [ "$2" = "$3" ] || { same="**no**"; different=$((different + 1)); }
  printf '| %s | %s | %s | %s |\n' "$1" "$2" "$3" "$same"
}
heading() { printf '\n**%s**\n\n| | Expected | Got | Equal |\n| --- | --- | --- | --- |\n' "$1"; }
on() { docker exec -i "$machine" bash -c "$1"; }
beside_ark() { sudo nsenter -t "$(docker inspect -f '{{.State.Pid}}' "$machine-ark")" -n "$@"; }
person() {
  local method="$1" path="$2" body="${3:-}"
  beside_ark curl --silent --show-error --config "$ark/person" --request "$method" ${body:+--data "$body"} "$(cat "$ark/base")$path"
}
about() { person GET "/$id" | jq -r "$1"; }
until_is() {
  local limit="$1" want="$2" got
  shift 2
  for _ in $(seq "$((limit * 2))"); do
    got="$("$@" 2>/dev/null || true)"
    [ "$got" != "$want" ] || break
    sleep 0.5
  done
  printf '%s' "$got"
}
token() { person POST "/$id/enrollments" | tee -a "$work/offers" | jq -r .token | tee "$work/token"; }
secret_of() { cut -c71-; }
marked() { jq -r .token "$work/offers" | secret_of | sort -u; }
fingerprint() { grep -oE '[0-9a-f]{4}( [0-9a-f]{4}){15}' "$1" || true; }
confirm() { person POST "/$id/confirmation" "$(jq -cn --arg typed "$1" '{fingerprint: $typed}')" | jq -r '.state // .code'; }
scan() { person POST "/$id/inventory-scans" | jq -r '.number // .code'; }
order() { person GET "/$id/orders" | jq -r --argjson number "$1" '.data[] | select(.number == $number) | [.outcome, .reason] | map(select(. != null)) | join(" ")'; }
progress() { person GET "/$id/orders" | progress_of "$1"; }
unit() { on "systemctl show -p $1 --value ark-agent"; }
ended() { unit ExecMainStatus; }
listeners() { on "cat /proc/net/tcp /proc/net/tcp6 | awk '\$4 == \"0A\" { print \$2 }' | sort"; }
sockets() { on 'user="$(id -u ark-agent)"; cat /proc/net/tcp /proc/net/tcp6 /proc/net/udp /proc/net/udp6 | awk -v user="$user" '"'"'$8 == user && ($4 == "0A" || $4 == "07")'"'"' | wc -l'; }
reports() { grep '"msg":"report"' "$ark/log" | jq -r --arg agent "$id" 'select(.agent == $agent) | .number'; }
megabytes() { awk -v bytes="$1" 'BEGIN { printf "%.1f", bytes / 1048576 }'; }

docker network create "$machine" >/dev/null
mkdir -p "$ark/lose"
docker create --name "$machine-ark" --user "$(id -u):$(id -g)" --network ark-test_default -v "$PWD/dist/agent-ark:/ark:ro" -v "$ark:/drill" \
  -e ARK_AGENT_DRILL=/drill -e ARK_AGENT_DRILL_LISTEN=0.0.0.0:8443 -e 'ARK_TEST_DATABASE_URL=postgres://ark:ark@postgres:5432/ark?sslmode=disable' \
  --entrypoint /ark "ark-recovery-$distribution" -test.run '^TestAgentDrill$' -test.v -test.timeout 5h >/dev/null
docker network connect "$machine" "$machine-ark"
docker start "$machine-ark" >/dev/null
address="$(docker inspect -f "{{(index .NetworkSettings.Networks \"$machine\").IPAddress}}" "$machine-ark")"
docker run -d --name "$machine" --hostname "$distribution" --privileged --cgroupns private --tmpfs /run --tmpfs /tmp --network "$machine" --add-host "ark.test:$address" \
  "ark-recovery-$distribution" /usr/lib/systemd/systemd systemd.mask={systemd-udevd,systemd-sysctl,systemd-modules-load,getty@tty1}.service >/dev/null
on 'for i in $(seq 150); do if [[ "$(systemctl is-system-running 2>/dev/null || true)" =~ ^(running|degraded)$ ]]; then exit 0; fi; sleep 0.2; done; exit 1'
for _ in $(seq 120); do [ ! -f "$ark/base" ] || break; sleep 0.5; done
[ -f "$ark/base" ] || { docker logs "$machine-ark"; exit 1; }
before="$(listeners)"

printf '# `agent-on-four-distributions`: %s\n\n' "$distribution"
printf '%s\n' "- Run $(date -u +%FT%TZ), the network is cut for $cut seconds" \
  "- Machine: $(on '. /etc/os-release; echo "$PRETTY_NAME"'), $(on 'systemctl --version | head -1'), image from \`$(sed -n "s/^FROM \(.*\) AS $distribution\$/\1/p" tests/recovery/machines/Dockerfile)\`" \
  "- Kernel: $(uname -srm), **shared with the host of the container**. The machine runs privileged, so SELinux and AppArmor are untested" \
  "- Archive of the agent: \`$(cut -d' ' -f1 dist/ark-agent-linux-amd64.tar.gz.sha256)\`. **A release of Ark refuses all of this.** The server is a test executable that opens the gate, and so is the program that answers for a complete isolation"

docker cp -q dist/ark-agent-linux-amd64.tar.gz "$machine:/root/"
on 'cd / && tar -xzf /root/ark-agent-linux-amd64.tar.gz && sha256sum --quiet -c usr/share/doc/ark-agent/SHA256SUMS && systemd-sysusers && systemd-tmpfiles --create ark-agent.conf && systemctl daemon-reload
install -m 644 /usr/share/doc/ark-agent/agent.toml /etc/ark/agent.toml'
heading "Enrollment"
row "systemd accepts the units" "" "$(on 'systemd-analyze verify /usr/lib/systemd/system/ark-agent.service /usr/lib/systemd/system/ark-engine-agent.socket 2>&1 | grep -i "ark-" || true')"
id="$(person POST "" '{"name":"drill"}' | jq -r .id)"
burnt="$(token)"
on "ark-agent enroll '$burnt'" > "$work/argument" 2>&1 && status=0 || status=$?
row "a token as an argument: exit code, and the message has the token" "1 no" "$status $(grep -qF "$(secret_of <<< "$burnt")" "$work/argument" && echo yes || echo no)"
docker exec -d "$machine" bash -c 'while [ ! -e /run/sampled ]; do cat /proc/[0-9]*/cmdline /proc/[0-9]*/environ 2>/dev/null | tr "\0" "\n" | sort -u >> /run/samples; sleep 0.05; done'
first="$(token)"
on 'ark-agent enroll https://ark.test:9 --token-file /dev/stdin' <<< "$first" > "$work/closed" 2>&1 && status=0 || status=$?
row "enroll while nothing answers: exit code" 1 "$status"
on 'ark-agent enroll https://ark.test:8443 --token-file /dev/stdin' <<< "$burnt" > "$work/burnt" 2>&1 && status=0 || status=$?
row "enroll with a token that a newer one has ended: exit code and reason" "1 token_refused" "$status $(grep -o token_refused "$work/burnt" | head -1)"
{ sleep 3; printf '%s\n' "$first"; sleep 5; } | script -qefc "docker exec -it $machine ark-agent enroll https://ark.test:8443" /dev/null > "$work/prompt" 2>&1
shown="$(fingerprint "$work/prompt")"
row "enroll at the prompt: a fingerprint is shown" 64 "$(tr -cd '0-9a-f' <<< "$shown" | wc -c)"
on 'ark-agent enroll https://ark.test:8443 --token-file /dev/stdin' <<< "$first" > "$work/again" 2>&1 && status=0 || status=$?
row "enroll with the same token again: exit code and reason" "1 token_refused" "$status $(grep -o token_refused "$work/again" | head -1)"
on 'touch /run/sampled'
on 'systemctl enable --quiet --now ark-engine-agent.socket ark-agent'
row "state in Ark, with a heartbeat of this version" "waiting ${ARK_VERSION:-dev}" "$(until_is 30 "waiting ${ARK_VERSION:-dev}" about '.state + " " + .heartbeat.version')"
row "an order before the confirmation" not_confirmed "$(scan)"
row "a wrong fingerprint" validation_failed "$(confirm "$(tr '0-9a-f' '1-9a-f0' <<< "$shown")")"
row "the fingerprint that the machine shows" active "$(confirm "$shown")"

heading "The channel"
number="$(scan)"
row "an inventory scan" done "$(until_is 40 done order "$number")"
row "the root file system is in the inventory" / "$(about '.inventory.file_systems[].path | select(. == "/")')"
row "the isolation test of a release" closed "$(about .heartbeat.isolation)"
row "sockets of the agent that listen, and new listeners on the machine" "0 0" "$(sockets) $(comm -13 <(echo "$before") <(listeners) | grep -c . || true)"
on 'printf "allowed_orders = []\n" > /etc/ark/agent.toml'
number="$(scan)"
row "an order that the local policy does not allow" "refused outside_policy" "$(until_is 20 "refused outside_policy" order "$number")"
on 'printf "allowed_orders = [\"inventory.scan\"]\n" > /etc/ark/agent.toml; chmod 666 /etc/ark/agent.toml'
number="$(scan)"
row "an order while everybody can write the policy" "refused policy_open" "$(until_is 20 "refused policy_open" order "$number")"
on 'chmod 644 /etc/ark/agent.toml'
docker cp -q dist/agent-approved "$machine:/usr/lib/ark-agent-approved"
on 'chmod 755 /usr/lib/ark-agent-approved; mkdir -p /run/systemd/system/ark-engine-agent@.service.d
printf "%s\n" "[Service]" ExecStart= "ExecStart=/usr/lib/ark-agent-approved isolation" BindReadOnlyPaths=/usr/lib/ark-agent-approved > /run/systemd/system/ark-engine-agent@.service.d/test.conf
systemctl daemon-reload; systemctl restart ark-agent'
row "the isolation test with an approval" complete "$(until_is 40 complete about .heartbeat.isolation)"
on 'echo PrivateNetwork=no >> /run/systemd/system/ark-engine-agent@.service.d/test.conf; systemctl daemon-reload; systemctl restart ark-agent'
row "the isolation test of a unit with the network of the machine" failed "$(until_is 40 failed about .heartbeat.isolation)"

heading "Lost answers, \`agent-lost-answers\`"
touch "$ark"/lose/{1,2,3}
number="$(scan)"
remaining() { ls "$ark/lose" | wc -l; }
some_lost() { [ "$(remaining)" -ge 3 ] || echo yes; }
row "answers were lost before the agent is killed" yes "$(until_is 60 yes some_lost)"
on 'systemctl kill --signal=KILL ark-agent'
row "answers that are still to be lost" 0 "$(until_is 90 0 remaining)"
row "the order" done "$(until_is 90 done order "$number")"
row "state in Ark" active "$(about .state)"

heading "No contact for $cut seconds, \`agent-reports-after-disconnect\`"
sleep 2
earlier="$(reports | tail -1)"
docker network disconnect "$machine" "$machine"
began="$(date +%s)"
number="$(scan)"
for _ in 1 2 3 4; do sleep "$((cut / 6))"; on 'systemctl restart ark-agent'; done
sleep 5
on 'ark-agent status' > "$work/away"
row "what the machine says" "unreachable, 4 reports wait" "$(sed -n 's/^State: *//p' "$work/away"), $(sed -n 's/^Reports waiting: *//p' "$work/away") reports wait"
while [ "$(($(date +%s) - began))" -lt "$cut" ]; do sleep 1; done
docker network connect "$machine" "$machine"
row "the order that was given meanwhile" done "$(until_is 180 done order "$number")"
expected="$(seq -s' ' "$((earlier + 1))" "$((earlier + 5))")"
arrived() { reports | tail -n "+$(($(reports | grep -nx "$earlier" | cut -d: -f1) + 1))" | paste -sd' '; }
row "numbers of the reports that arrived, in this order" "$expected" "$(until_is 60 "$expected" arrived)"
row "all reports since the enrollment, each once and in order" "$(seq -s' ' 1 "$((earlier + 5))")" "$(reports | paste -sd' ')"

heading "A full disk"
on 'systemctl stop ark-agent; cp -a /var/lib/ark-agent /root/kept; mount -t tmpfs -o "size=2m,mode=700,uid=$(id -u ark-agent),gid=$(id -g ark-agent)" tmpfs /var/lib/ark-agent; cp -a /root/kept/. /var/lib/ark-agent/
head -c 2M /dev/zero > /var/lib/ark-agent/filler 2>/dev/null; systemctl start ark-agent'
row "what Ark sees" disk_full "$(until_is 90 disk_full about .heartbeat.problem)"
number="$(scan)"
sleep 15
row "an order is not taken" "$untaken" "$(progress "$number")"
on 'rm /var/lib/ark-agent/filler'
row "the order when there is room again" "$carried_out" "$(until_is 90 "$carried_out" progress "$number")"
row "what Ark sees" '""' "$(until_is 90 '""' about '.heartbeat.problem | tojson')"

heading "Memory"
on 'systemctl restart ark-agent'
sleep 60
number="$(scan)"
until_is 40 done order "$number" >/dev/null
sleep 20
resident="$(on 'awk "/^VmHWM/ { print \$2 * 1024 }" "/proc/$(systemctl show -p MainPID --value ark-agent)/status"')"
row "the idle agent: at most 40 MiB" yes "$([ "$(unit MemoryCurrent)" -lt 41943040 ] && [ "$resident" -lt 41943040 ] && echo yes || echo no)"
printf '| control group now, its peak, and the most resident memory of the process, in MiB | | %s, %s, %s | |\n' "$(megabytes "$(unit MemoryCurrent)")" "$(megabytes "$(unit MemoryPeak)")" "$(megabytes "$resident")"

heading "An expired certificate"
on 'systemctl stop ark-agent; cat /var/lib/ark-agent/identity.json' > "$work/identity"
{ printf '\x30\x2e\x02\x01\x00\x30\x05\x06\x03\x2b\x65\x70\x04\x22\x04\x20'; jq -r .key "$work/identity" | base64 -d; } > "$work/key"
openssl req -new -keyform DER -key "$work/key" -subj /CN=drill -out "$work/request"
mv "$work/request" "$ark/request"
for _ in $(seq 60); do [ ! -f "$ark/expired" ] || break; sleep 0.5; done
jq --rawfile certificate "$ark/expired" '.certificate = $certificate' "$work/identity" | on 'cat > /var/lib/ark-agent/identity.json; systemctl start ark-agent'
row "its service: exit code" 78 "$(until_is 40 78 ended)"
row "what the machine says" "certificate expired" "$(on 'ark-agent status' | sed -n 's/^State: *//p')"
sleep 12
row "its service after the pause between two starts" failed "$(unit ActiveState)"

heading "A copy and a revocation"
on 'systemctl stop ark-agent; umount /var/lib/ark-agent; systemctl start ark-agent'
row "a machine that was set back to an older state" stopped "$(until_is 40 stopped about .state)"
row "its service: exit code" 78 "$(until_is 20 78 ended)"
sleep 12
row "its service after the pause between two starts" failed "$(unit ActiveState)"
on 'ark-agent enroll https://ark.test:8443 --token-file /dev/fd/3 3<&0' <<< "$(token)" > "$work/descriptor" 2>&1
row "enrolled again, with the token from a descriptor" waiting "$(about .state)"
on 'systemctl restart ark-agent'
row "confirmed again" active "$(confirm "$(fingerprint "$work/descriptor")")"
number="$(scan)"
row "an order for the new identity" done "$(until_is 40 done order "$number")"
last="$(token)"
row "revoked" revoked "$(person POST "/$id/revocation" | jq -r .state)"
row "its service ends: exit code" 78 "$(until_is 10 78 ended)"
row "what the machine says" revoked "$(on 'ark-agent status' | sed -n 's/^State: *//p')"
on 'ark-agent enroll https://ark.test:8443 --token-file /dev/stdin' <<< "$last" > "$work/last" 2>&1 && status=0 || status=$?
row "enroll a revoked machine: exit code and reason" "1 token_refused" "$status $(grep -o token_refused "$work/last" | head -1)"

heading "Tokens, \`agent-token-hidden\`"
on 'journalctl --sync; journalctl -b -o export --no-pager' > "$work/journal"
on 'cat /run/samples' > "$work/samples"
beside_ark curl --silent "$(cat "$ark/metrics")" > "$work/metrics"
touch "$ark/stop"
for _ in $(seq 60); do [ ! -f "$ark/database" ] || break; sleep 0.5; done
docker logs "$machine-ark" > "$work/server" 2>&1
marked > "$work/marks"
row "tokens that this drill used" 4 "$(wc -l < "$work/marks")"
for place in prompt argument closed burnt again descriptor last journal samples metrics ark/log ark/database server; do
  [ -s "$work/$place" ] || { echo "$place is empty"; exit 1; }
  row "lines with a token in \`${place#ark/}\`" 0 "$(grep -aFcf "$work/marks" "$work/$place" || true)"
done
row "the search finds a token where one is" yes "$(grep -qFf "$work/marks" "$work/offers" && echo yes || echo no)"
row "the samples have the command of the enrollment" yes "$(grep -qx enroll "$work/samples" && echo yes || echo no)"
row "files of the machine with a token" 0 "$(on 'grep -rlaF -D skip -f - /etc /var /root /run /tmp /usr/share 2>/dev/null | wc -l' < "$work/marks")"
printf '\nDifferences: %s\n' "$different"
[ "$different" = 0 ]
