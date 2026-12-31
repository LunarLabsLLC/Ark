#!/usr/bin/env bash
bed="$(cd "$(dirname "$0")" && pwd)"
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

mkdir "$work/kit"
head -c 32 /dev/urandom | base64 > "$work/kit/recovery-password"
s3 PUT "$server/$bucket"
printf '# Cold restore of two repositories: %s, %s\n\n' "$distribution" "$storage"
machine source -v "source-$id:/srv" -v "$here:/replay:ro" -v "$given:/downloads:ro" -v "$bed/restic.sha256:/restic.sha256:ro"
printf '%s\n' "- Run $(date -u +%FT%TZ)" \
  "- Machines: $(on source '. /etc/os-release; echo "$PRETTY_NAME"'), $(on source 'systemctl --version | head -1'), image from \`$(sed -n "s/^FROM \(.*\) AS $distribution\$/\1/p" "$bed/machines/Dockerfile")\`" \
  "- Kernel: $(on source 'uname -srm'). **Containers share the kernel of their host.** The host runs $(. /etc/os-release && echo "$PRETTY_NAME") with $(uname -sr) and these security modules: $(sudo cat /sys/kernel/security/lsm). The machines run privileged, so SELinux and AppArmor are untested" \
  "- Storage: $(storage_version), image \`$(docker compose -f "$compose" config --images "$storage")\`" \
  "- Docker $(docker version --format '{{.Server.Version}}'), file system of the data $(findmnt -no FSTYPE -T "$(docker info -f '{{.DockerRootDir}}')")" \
  "- restic from \`$restic_archive\`, published SHA-256 \`$restic_sha256\`" ''

printf '## cold-restore-two-repositories\n\n**The machine that is lost.** Two repositories in one bucket, each with a daily password of its own and the recovery password\n'
prepare() {
  must source "cd /downloads && sha256sum --check /restic.sha256 && bunzip2 < $restic_archive > /usr/local/bin/restic && chmod 755 /usr/local/bin/restic && restic version"
  must source 'mkdir -p /data/ark-replay; sudo() { "$@"; }; . /replay/lib.sh
for name in web db; do
  mkdir /srv/$name; files=/srv/$name/files; metadata_fixture $files; head -c 1M /dev/urandom > $files/origin; setfattr -n user.second -v kept $files/user
  mkdir $files/folder; setfattr -n user.note -v kept $files/folder; setfacl -d -m u:1234:rx $files/folder; chmod 750 $files/folder
  secret > /root/daily-$name
done
secret > /root/custodian-key; truncate -s 4M /srv/db/files/vault.luks
cryptsetup luksFormat --batch-mode --type luks1 --pbkdf-force-iterations 1000 /srv/db/files/vault.luks /root/custodian-key
ls -lAb /srv/db/files'
  credential old maintenance
  for name in web db; do
    unit="systemd-run --quiet --wait --pipe --collect -p NoNewPrivileges=yes -p 'CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_SYS_ADMIN' -E HOME=/root -E AWS_ACCESS_KEY_ID -E AWS_SECRET_ACCESS_KEY restic -r s3:$inside/$bucket/$name --password-file /root/daily-$name"
    must source "$unit init"
    must source "$unit key add --new-password-file /dev/stdin" < "$work/kit/recovery-password"
    must source "$unit backup /srv/$name"
  done
  docker cp -q "source-$id:/root/custodian-key" "$work/custodian-key"
}
block prepare
old=("${environment[@]}")
sealed_repository >&2

{
  cat <<KIT
restic_archive=$restic_archive
restic_sha256=$restic_sha256
storage='$(storage_version)'
storage_account='user ark of the server, its password is with the operator'
provider_key='none, the provider does not encrypt this bucket'
KIT
  environment=("${old[@]}")
  for name in web db; do
    mkdir -p "$work/kit/$name/keys"
    s3 GET "$server/$bucket/$name/config" "" -o "$work/kit/$name/config"
    for key in $(s3 GET "$server/$bucket?list-type=2&prefix=$name/keys/" | grep -oP '(?<=<Key>)[^<]+'); do s3 GET "$server/$bucket/$key" "" -o "$work/kit/$key"; done
    open="restic -q -r s3:$inside/$bucket/$name --password-file /dev/stdin"
    short="$(on source "$open key list --json" < "$work/kit/recovery-password" | jq -r '.[] | select(.current).id')"
    repository="$(read_id source "$open cat config" < "$work/kit/recovery-password")"
    [ "$repository" != "the read failed" ] || { echo "the ID of $name could not be read for the inventory" >&2; exit 1; }
    cat <<KIT
${name}_address=s3:$inside/$bucket/$name
${name}_id=$repository
${name}_recovery_key_file=$(cd "$work/kit/$name/keys" && echo "$short"*)
${name}_recovery_generation=1
KIT
  done
  echo "web_source_keys=none"
  echo "db_source_keys='LUKS key of vault.luks, with the custodian operations'"
} > "$work/kit/inventory"

disable_credential "old-$id"
printf '\n**The old credential is %s,** done at %s. restic repeats the refusal until `timeout` ends it, so the cause is in the repeated lines and not in the last one. Then the machine is gone. Its files stay in a volume that only the comparison reads\n' "$ending" "$(date -u +%TZ)"
block run source "timeout 10 restic -r s3:$inside/$bucket/web --password-file /root/daily-web snapshots"
refusal="$(grep -oE 'account is disabled|does not exist in our records' "$work/out" | head -1) $status"
docker rm -f "source-$id" >/dev/null

printf '\n**The kit,** beside `recovery-password` and the copies of `config` and `keys/`\n'
block cat "$work/kit/inventory"

credential new reader
new=("${environment[@]}")
machine empty -v "restored-$id:/restored"
printf '\n**The empty machine,** started at %s, with a new credential that can only read\n' "$(date -u +%TZ)"
found="$(on empty 'command -v restic ark-server ark-agent; ls -d /srv/web /srv/db /root/.cache/restic /root/.aws 2>/dev/null; ls -A /restored; env | grep -E "RESTIC|ARK_"')"
docker cp -q "$work/kit" "empty-$id:/root/kit"
docker cp -q "$given/$restic_archive" "empty-$id:/root/"
restore() {
  run empty 'cd /root && . kit/inventory && echo "$restic_sha256  $restic_archive" | sha256sum -c - && bunzip2 < $restic_archive > /usr/local/bin/restic && chmod 755 /usr/local/bin/restic && restic version'
  local options="${ARK_RECOVERY_RESTORE:+ $ARK_RECOVERY_RESTORE}"
  for name in web db; do
    run empty ". /root/kit/inventory && restic -r \$${name}_address --no-lock --password-file /root/kit/recovery-password restore latest$options --target /restored/$name"
    options=
    restored[$name]="$status"
  done
}
declare -A restored
block restore
[ -z "${ARK_RECOVERY_PLANT:-}" ] || on empty "cd /restored/web/srv/web/files && $ARK_RECOVERY_PLANT" >&2 || { echo "the plant failed: $ARK_RECOVERY_PLANT" >&2; exit 1; }
for name in web db; do
  compare "$name" "$name" > "$work/kept-$name"
  printf '\n`%s`, source and restored, with the top directory and in both directions by [`compare.py`](../compare.py):\n\n| | Equal |\n| --- | --- |\n' "$name"
  cat "$work/kept-$name"
done

printf '\nNot compared: access, change and birth times, inode flags such as `nodump`, the mode of a symbolic link, which Linux ignores, and holes. restic fills the holes of a sparse file unless it runs with `--sparse`, so the restored trees take %s KiB on the disk and the source trees %s KiB\n' \
  "$(sudo du -skc "$(place restored)"/web/srv/web "$(place restored)"/db/srv/db | tail -1 | cut -f1)" "$(sudo du -skc "$(place source)"/{web,db} | tail -1 | cut -f1)"
heading "Cold restore of two repositories"
row "state of systemd on the empty machine" running "$(on empty 'systemctl is-system-running')"
row "kernel of the machine is the one of the host" "$(uname -r)" "$(on empty 'uname -r')"
row "restic, Ark, old sessions or data on the empty machine before the kit arrived" none "${found:-none}"
case "$storage" in minio) says='account is disabled 124' ;; *) says='does not exist in our records 124' ;; esac
row "old credential before the restore: message and exit code" "$says" "$refusal"
for name in web db; do
  row "$name: exit code of the restore" 0 "${restored[$name]}"
  row "$name: ID in the inventory is a repository ID" yes "$([[ "$(sed -n "s/^${name}_id=//p" "$work/kit/inventory")" =~ ^[0-9a-f]{64}$ ]] && echo yes || echo no)"
  row "$name: ID of the repository is the one in the inventory" "$(sed -n "s/^${name}_id=//p" "$work/kit/inventory")" "$(read_id empty ". /root/kit/inventory && restic -q -r \$${name}_address --no-lock --password-file /root/kit/recovery-password cat config")"
  row "$name: checks that found a difference to the source" none "$(lost "$work/kept-$name" | joined)"
done
row "answers to the new credential when it writes an object and deletes \`config\`" "403 403" "$(tried PUT web/data/new) $(tried DELETE web/config)"
row "the two sources are not equal to each other" yes "$(sudo cmp -s "$(place source)/web/files/origin" "$(place source)/db/files/origin" && echo no || echo yes)"

printf '\n## cold-restore-one-thing-missing\n\nEach line of the table in [threat 20](../../../docs/security/threat-model.md#20-loss-of-keys-or-of-ark-itself) is missing once, everything else is there\n'
printf '\n| Missing | Expected | Got | |\n| --- | --- | --- | --- |\n' > "$work/missing"
open='. /root/kit/inventory && timeout 30 restic -r $web_address --no-lock --no-cache --password-file /root/kit/recovery-password snapshots'
missing "a password of the repository" 1 "/root/none does not exist" "${open/kit\/recovery-password/none}"
s3 DELETE "$server/$bucket/web/config"
missing "\`config\` at the storage" 10 "repository does not exist" "$open"
s3 PUT "$server/$bucket/web/config" "@$work/kit/web/config"
back "\`config\`, put back from the inventory" "$open"
key="$(sed -n 's/^web_recovery_key_file=//p' "$work/kit/inventory")"
s3 DELETE "$server/$bucket/web/keys/$key"
missing "the key file that fits the password" 12 "wrong password or no key found" "$open"
s3 PUT "$server/$bucket/web/keys/$key" "@$work/kit/web/keys/$key"
back "the key file, put back from the inventory" "$open"
environment=()
row "ways of the machine to 169.254.169.254" "unreachable 169.254.169.254" "$(route empty show type unreachable | xargs)" >> "$work/missing"
missing "access to the storage" 1 "no credentials found" "$open" "restic first asks 169.254.169.254, where a cloud hands out credentials. The machines have no route to it, so nobody answers and restic says so at once"
without_provider_key
environment=("${new[@]}")
docker cp -q "$given/." "empty-$id:/root/downloads"
docker cp -q "$bed/restic.sha256" "empty-$id:/root/downloads/"
missing "a restic that reads the format" 1 "unsupported repository version" "cd /root/downloads && sha256sum --check restic.sha256 && bunzip2 < $old_archive > /root/old-restic && chmod 755 /root/old-restic && . /root/kit/inventory && /root/old-restic -r \$web_address --no-lock --no-cache --password-file /root/kit/recovery-password snapshots"
vault='cryptsetup open --test-passphrase --key-file'
missing "the key of the source" 2 "No key available with this passphrase" "$vault /root/kit/recovery-password /restored/db/srv/db/files/vault.luks"
docker cp -q "$work/custodian-key" "empty-$id:/root/custodian-key"
back "the key of the source, from its custodian" "$vault /root/custodian-key /restored/db/srv/db/files/vault.luks"
cat "$work/missing"

printf '\n## recovery-runner-finds-difference\n\nOne thing is changed in a copy of the restored `db`, and the same comparison has to name it\n'
heading "Planted"
while IFS='|' read -r expected plant <&3; do
  if on empty "rm -rf /restored/planted && cp -a /restored/db /restored/planted && cd /restored/planted/srv/db/files && as=/restored/db/srv/db/files && $plant" >&2; then
    compare db planted > "$work/kept"
    got="$(lost "$work/kept" | joined)"
  else
    got="the copy or the change failed"
  fi
  row "\`$(sed 's/|/\\|/g' <<< "$plant")\`" "$expected" "$got"
done 3< "$bed/plants"
printf '\nDifferences: %s\n' "$differences"
[ "$differences" = 0 ]
