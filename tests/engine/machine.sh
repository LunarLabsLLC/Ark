set -euo pipefail
trap 'echo "machine drill failed at line $LINENO" >&2' ERR
distribution="$1"
work="$(mktemp -d "$PWD/dist/drill.XXXXXXXX")"
machine="engine-${work##*.}"
storage="$machine-minio"
network="$machine-net"
recorder="$machine-recorder"
finish() {
  docker rm -f "$machine" "$storage" "$recorder" >/dev/null 2>&1 || true
  docker network rm "$network" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap finish EXIT
on() { docker exec "$machine" bash -ec "$1"; }
clean() {
  local status=0
  grep -aFqf "$work/markers" "$@" || status=$?
  if [ "$status" != 1 ]; then echo "marker check failed"; exit 1; fi
}
drill() {
  local status=0
  docker exec --user ark --env "ARK_ENGINE_DRILL=$1" "$machine" /usr/lib/ark/engine-test -test.run '^TestProfiles$' -test.v -test.timeout 90s > "$work/output" 2>&1 || status=$?
  on 'journalctl --sync; journalctl -b -o export --no-pager' > "$work/journal"
  docker exec "$machine" sh -c 'cat /fixtures/made 2>/dev/null || true' >> "$work/markers"
  clean "$work/output" "$work/journal"
  cat "$work/output"
  return "$status"
}
override() {
  local suite="$1"
  shift
  printf '%s\n' '[Service]' "$@" | docker exec -i "$machine" bash -ec 'cat > /run/systemd/system/ark-engine-.service.d/weaken.conf; systemctl daemon-reload'
  drill "$suite"
}
new_source() {
  on 'umask 077; printf "content-mark-" > /srv/ark/source/private; head -c 8388595 /dev/urandom >> /srv/ark/source/private'
}
spike=docs/adr/spikes/0002-replay
minio="$(sed -n 's/^minio=//p' "$spike/setup.sh")"
client="$(sed -n 's/^client=//p' "$spike/setup.sh")"
echo "$minio"
echo "$client"
docker network create --internal --subnet 172.28.26.0/24 "$network" >/dev/null
mkdir -p "$work/certs" "$work/mc/certs/CAs" "$work/fixtures"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 1 -subj /CN=storage.test \
  -addext 'subjectAltName=DNS:storage.test,DNS:other.test,DNS:redirect.test' -keyout "$work/certs/private.key" -out "$work/certs/public.crt" 2>/dev/null
cp "$work/certs/public.crt" "$work/mc/certs/CAs/ca.crt"
access="$(openssl rand -hex 10)"
root="$(openssl rand -hex 24)"
printf 'MINIO_ROOT_USER=%s\nMINIO_ROOT_PASSWORD=%s\n' "$access" "$root" > "$work/minio.env"
printf 'MC_HOST_local=https://%s:%s@storage.test:9000\n' "$access" "$root" > "$work/mc.env"
printf 'AWS_ACCESS_KEY_ID=%s\nAWS_SECRET_ACCESS_KEY=%s\n' "$access" "$root" > "$work/init.env"
docker run --detach --name "$storage" --network "$network" --network-alias storage.test --user "$(id -u):$(id -g)" \
  --env-file "$work/minio.env" --tmpfs /data:mode=1777 -v "$work/certs:/certs:ro" "$minio" server --certs-dir /certs /data >/dev/null
mc() {
  docker run --rm --network "$network" --user "$(id -u):$(id -g)" --env-file "$work/mc.env" \
    -v "$work/mc:/mc" "$client" --config-dir /mc "$@"
}
docker exec "$storage" minio --version | head -1
for i in $(seq 30); do
  if mc mb --ignore-existing local/drill >/dev/null 2>&1; then break; fi
  if [ "$i" = 30 ]; then echo "MinIO not ready"; exit 1; fi
  sleep 1
done
printf test > "$work/mc/canary"
mc cp /mc/canary local/drill/repo/canary >/dev/null
for identity in writer reader; do
  sed 's/BUCKET/drill/g;s/PREFIX/repo/g' "$spike/policies/$identity.json" > "$work/mc/policy"
  mc admin accesskey create --json --policy /mc/policy local/ > "$work/fixtures/$identity"
  jq -e '.accessKey and .secretKey' "$work/fixtures/$identity" >/dev/null
  jq -r '"MC_HOST_limited=https://" + .accessKey + ":" + .secretKey + "@storage.test:9000"' "$work/fixtures/$identity" >> "$work/mc.env"
  mc cat limited/drill/repo/canary | grep -qx test
  if mc rm limited/drill/repo/canary > "$work/refusal" 2>&1 || ! grep -qi 'denied' "$work/refusal"; then echo "deletion denial not confirmed for $identity"; exit 1; fi
  sed -i '/^MC_HOST_limited=/d' "$work/mc.env"
  echo "$identity read canary, deletion denied"
done
dist/engine-test policy maintenance drill made/ > "$work/mc/policy"
mc admin accesskey create --json --policy /mc/policy local/ > "$work/fixtures/maintenance"
jq -r '"MC_HOST_limited=https://" + .accessKey + ":" + .secretKey + "@storage.test:9000"' "$work/fixtures/maintenance" >> "$work/mc.env"
if mc cat limited/drill/repo/canary > "$work/refusal" 2>&1 || ! grep -qiE 'denied|insufficient permissions' "$work/refusal"; then cat "$work/refusal"; echo "read denial not confirmed for maintenance"; exit 1; fi
sed -i '/^MC_HOST_limited=/d' "$work/mc.env"
echo "maintenance has the policy that Ark prints, read outside its prefix denied"
mc rm local/drill/repo/canary >/dev/null
openssl rand -hex 24 > "$work/fixtures/password"
openssl rand -hex 24 > "$work/fixtures/wrong"
{
  printf '%s\n' "$access" "$root"
  cat "$work/fixtures/password" "$work/fixtures/wrong"
  jq -r '.accessKey, .secretKey' "$work/fixtures/writer" "$work/fixtures/reader" "$work/fixtures/maintenance"
  echo content-mark-
  echo ark-crash-marker
} > "$work/markers"
docker run -d --name "$recorder" --network "$network" --ip 172.28.26.20 --network-alias redirect.test --network-alias other.test \
  -v "$work/certs:/certs:ro" -v "$PWD/dist/engine-test:/probe:ro" --entrypoint /probe "ark-recovery-$distribution" recorder >/dev/null
docker run -d --name "$machine" --privileged --cgroupns private --tmpfs /run --tmpfs /tmp --network "$network" \
  "ark-recovery-$distribution" /usr/lib/systemd/systemd systemd.mask={systemd-udevd,systemd-sysctl,systemd-modules-load,getty@tty1}.service >/dev/null
on 'for i in $(seq 150); do if [[ "$(systemctl is-system-running 2>/dev/null || true)" =~ ^(running|degraded)$ ]]; then exit 0; fi; sleep 0.2; done; exit 1'
docker cp -q dist/ark-linux-amd64.tar.gz "$machine:/root/"
docker cp -q "$work/fixtures" "$machine:/fixtures"
on 'cd /; tar -xzf /root/ark-linux-amd64.tar.gz; sha256sum -c SHA256SUMS; sha256sum usr/lib/ark/* /etc/os-release; groupadd --system ark; useradd --system -g ark ark
  chown -R ark:ark /fixtures; chmod 700 /fixtures; chmod 600 /fixtures/*
  install -d /etc/ark /srv/ark/source; chmod 700 /srv/ark/source'
new_source
docker cp -q dist/engine-test "$machine:/usr/lib/ark/"
docker cp -q "$work/certs/public.crt" "$machine:/etc/ark/engine-ca.pem"
on '. /etc/os-release; echo "$PRETTY_NAME"; systemctl --version | head -1; uname -srm; /usr/lib/ark/restic version
  systemctl set-environment NO_PROXY=\*; systemctl daemon-reload; systemctl start ark-engine-backup.socket ark-engine-check.socket ark-engine-create.socket'
docker exec --env-file "$work/init.env" "$machine" /usr/lib/ark/restic --no-cache --cacert /etc/ark/engine-ca.pem \
  -r s3:https://storage.test:9000/drill/repo --password-file /fixtures/password init -q
drill closed
on 'mv /usr/lib/ark/ark-server /usr/lib/ark/release; cp /usr/lib/ark/engine-test /usr/lib/ark/ark-server'
on 'mkdir -p /run/systemd/system/ark-engine-.service.d'
for setting in SystemCallFilter= RestrictAddressFamilies= PrivateDevices=no PrivateIPC=no RestrictNamespaces=no PrivatePIDs=no PrivateNetwork=no LimitCORE=0; do
  override "${setting%%=*}" "$setting"
done
filter="$(grep '^SystemCallFilter=' deploy/systemd/ark-engine-.service.d/isolation.conf)"
for entry in open_by_handle_at:EACCES setrlimit:EPERM prlimit64:EPERM; do
  override "${entry%%:*}" SystemCallFilter= "${filter/ $entry/}"
done
override netlink RestrictAddressFamilies=AF_NETLINK
override InaccessiblePaths InaccessiblePaths=+/proc/sys/kernel/core_pattern
override TemporaryFileSystem TemporaryFileSystem= 'TemporaryFileSystem=/tmp:ro,nodev,nosuid,noexec /var/tmp:ro,nodev,nosuid,noexec /dev/shm:ro,nodev,nosuid,noexec /staging:nodev,nosuid,noexec,size=512M,mode=1777'
override User User=root DynamicUser=no
override DynamicUser DynamicUser=no User=nobody
override CapabilityBoundingSet CapabilityBoundingSet=CAP_NET_BIND_SERVICE AmbientCapabilities=CAP_NET_BIND_SERVICE
if [[ "$distribution" == arch && "${ARK_ENGINE_ARCH_COLLECTOR:-}" == 1 ]]; then
  (source tests/engine/collector.sh)
else
  override crash Environment=ARK_ENGINE_CRASH=1
fi
on 'rm /run/systemd/system/ark-engine-.service.d/weaken.conf; systemctl daemon-reload'
on 'declare -A user=([backup]=arkb [check]=arkc [create]=arki)
for profile in backup check create; do
  unit="ark-engine-$profile@probe.service"
  test "$(systemctl show -p SystemCallArchitectures --value "$unit")" = native
  test "$(systemctl show -p DynamicUser --value "$unit")" = yes
  test "$(systemctl show -p User --value "$unit")" = "${user[$profile]}-probe"
  filter="$(systemctl show -p SystemCallFilter --value "$unit")"
  [[ "$filter" == "~"* ]]
  for call in add_key keyctl request_key memfd_create; do [[ " ${filter#\~} " == *" $call "* ]]; done
done'
echo "all three units require native syscalls, per-instance dynamic users and deny add_key, keyctl, request_key and memfd_create"
drill full
drill create
new_source
drill transfer
docker logs "$recorder" > "$work/recorded" 2>&1
grep -qx recording "$work/recorded"
grep -qx redirect "$work/recorded"
if grep -q unexpected "$work/recorded"; then echo "unexpected traffic"; exit 1; fi
echo "recorder saw redirect request and zero forbidden TCP, DNS or UDP arrivals"
on 'mv /usr/lib/ark/restic /usr/lib/ark/good; cp /usr/lib/ark/release /usr/lib/ark/restic'
drill wrong
docker exec -i "$machine" bash -ec '
  status=0
  grep -raFq -D skip -f - /var/lib/ark /var/log /run /tmp /var/tmp /dev/shm || status=$?
  test "$status" = 1
' < "$work/markers"
echo "no credential or content markers in test output, journal or leftover files"
echo "PASSED $distribution"
