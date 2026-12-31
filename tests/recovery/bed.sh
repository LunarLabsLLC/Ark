. "$bed/../../docs/adr/spikes/0002-replay/lib.sh"
distribution="$1" storage="$2"
id="$(printf '%s' "${work##*.}" | tr '[:upper:]' '[:lower:]')-$distribution-$storage"
bucket="ark-$id" network=ark-test_default compose="$bed/../../deploy/compose/docker-compose.test.yml"
stops=("docker rm -f source-$id empty-$id provider-$id" "docker volume rm source-$id restored-$id provider-$id")
restic_sha256="$(awk -v archive="$restic_archive" '$2 == archive { print $1 }' "$bed/restic.sha256")"
environment=()
s3() { curl --silent --show-error --fail-with-body --aws-sigv4 aws:amz:us-east-1:s3 --request "$1" --data-binary "${3:-}" "$2" "${@:4}"; }
policy() { jq -c --arg bucket "$bucket" '(.. | strings) |= gsub("BUCKET"; $bucket) | (.. | strings) |= gsub("PREFIX/"; "") | del(.Statement[].Condition)' "$here/policies/$1.json"; }
. "$bed/storages/$storage.sh"
credential() {
  local value; value="$(secret)"
  create_credential "$1-$id" "$2" "$value"
  environment=(-e "AWS_ACCESS_KEY_ID=$1-$id" -e "AWS_SECRET_ACCESS_KEY=$value")
  login="$1-$id:$value"
}
machine() {
  docker run -d --name "$1-$id" --hostname "$1" --privileged --cgroupns private --tmpfs /run --tmpfs /tmp --network "$network" "${@:2}" \
    "ark-recovery-$distribution" /usr/lib/systemd/systemd systemd.mask={systemd-udevd,systemd-sysctl,systemd-modules-load,getty@tty1}.service >/dev/null
  for _ in $(seq 150); do [[ "$(on "$1" 'systemctl is-system-running')" =~ running|degraded ]] && break; sleep 0.2; done
  route "$1" add unreachable 169.254.169.254 || exit 1
}
route() { sudo nsenter -t "$(docker inspect -f '{{.State.Pid}}' "$1-$id")" -n ip route "${@:2}"; }
on() { docker exec -i "${environment[@]}" "$1-$id" bash -c "$2" 2>&1; }
run() {
  printf '%s$ %s\n' "$1" "$2"
  on "$1" "$2" | tee "$work/out"
  status="${PIPESTATUS[0]}"
  [ "$status" = 0 ] || printf '[exit code %s]\n' "$status"
}
must() { run "$@"; [ "$status" = 0 ] || { printf '```\n\nStopped, the drill cannot go on\n'; exit 1; }; }
block() { printf '\n```console\n'; "$@"; printf '```\n'; }
place() { docker volume inspect -f '{{.Mountpoint}}' "$1-$id"; }
compare() { sudo python3 -I "$bed/compare.py" "$(place source)/$1" "$(place restored)/$2/srv/$1"; }
lost() {
  [ "$(wc -l < "$1")" = 16 ] || echo "the comparison did not finish"
  sed -E '/^\| links from outside the folder \|/!{/ \| ([1-9][0-9]*) of \1 \|$/d}; /^\| (every other attribute|links from outside the folder) \| none \|$/d; s/^\| (.*) \| .*$/\1/' "$1"
}
tried() { s3 "$1" "${server/ark:ark-at-test/$login}/$bucket/$2" "" -o /dev/null -w '%{http_code}' 2>/dev/null; }
read_id() {
  local answer repository_id
  answer="$(on "$1" "$2")" && repository_id="$(jq -er .id <<< "$answer" 2>/dev/null)" && [[ "$repository_id" =~ ^[0-9a-f]{64}$ ]] && echo "$repository_id" || echo "the read failed"
}
joined() { paste -sd'|' | sed 's/|/, /g; s/^$/none/'; }
missing() {
  printf '\n**Without %s.** %s\n' "$1" "${5:-Nothing else is changed}"
  block run empty "$4"
  row "$1: exit code" "$2" "$status" >> "$work/missing"
  row "$1: the message names it" "$3" "$(grep -oF -m1 -- "$3" "$work/out")" >> "$work/missing"
}
back() {
  on empty "$2" > "$work/out"
  row "$1, there again: exit code" 0 "$?" >> "$work/missing"
}
facts() {
  printf '%s\n' "- Run $(date -u +%FT%TZ)" \
    "- Machines: $(on source '. /etc/os-release; echo "$PRETTY_NAME"'), $(on source 'systemctl --version | head -1'), image from \`$(sed -n "s/^FROM \(.*\) AS $distribution\$/\1/p" "$bed/machines/Dockerfile")\`" \
    "- Kernel: $(on source 'uname -srm'). **Containers share the kernel of their host.** The host runs $(. /etc/os-release && echo "$PRETTY_NAME") with $(uname -sr) and these security modules: $(sudo cat /sys/kernel/security/lsm). The machines run privileged, so SELinux and AppArmor are untested" \
    "- Storage: $(storage_version), image \`$(docker compose -f "$compose" config --images "$storage")\`" \
    "- Docker $(docker version --format '{{.Server.Version}}'), file system of the data $(findmnt -no FSTYPE -T "$(docker info -f '{{.DockerRootDir}}')")" \
    "- restic from \`$restic_archive\`, published SHA-256 \`$restic_sha256\`" ''
}
sources() {
  must source 'mkdir -p /data/ark-replay; sudo() { "$@"; }; . /replay/lib.sh
for name in web db; do
  mkdir /srv/$name; files=/srv/$name/files; metadata_fixture $files; head -c 1M /dev/urandom > $files/origin; setfattr -n user.second -v kept $files/user
  mkdir $files/folder; setfattr -n user.note -v kept $files/folder; setfacl -d -m u:1234:rx $files/folder; chmod 750 $files/folder
done
secret > /root/custodian-key; truncate -s 4M /srv/db/files/vault.luks
cryptsetup luksFormat --batch-mode --type luks1 --pbkdf-force-iterations 1000 /srv/db/files/vault.luks /root/custodian-key
ls -lAb /srv/db/files'
}
shows() {
  compare "$1" "$2" > "$work/kept-$1"
  printf '\n`%s`, source and restored, with the top directory and in both directions by [`compare.py`](%s/compare.py):\n\n| | Equal |\n| --- | --- |\n' "$1" "${up:-..}"
  cat "$work/kept-$1"
}
statements='[]'
allow() {
  statements="$(policy "$2" | jq -c --arg who "$1" --argjson before "$statements" '$before + [.Statement[] | .Principal = {AWS: $who}]')"
  s3 PUT "$server/$bucket?policy=" "$(jq -nc --argjson all "$statements" '{Version: "2012-10-17", Statement: $all}')"
}
