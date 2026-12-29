#!/usr/bin/env bash
. "$(dirname "$0")/lib.sh"
chmod 711 "$work" && mkdir -p "$work/certs" "$work/job" "$work/source"
cp "$here/bridge.py" "$(command -v restic)" "$work/job/"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 2 -subj /CN=storage.test \
  -addext 'subjectAltName=DNS:storage.test,DNS:other.test' -keyout "$work/certs/private.key" -out "$work/certs/public.crt" 2>/dev/null
chmod 755 "$work/certs" && chmod 644 "$work/certs/"* && cp "$work/certs/public.crt" "$work/job/ca.crt"
root_secret="$(secret)"
docker run -d --name "ark-${work##*.}-9105" -p 127.0.0.1:9105:9000 -e MINIO_ROOT_USER=root -e "MINIO_ROOT_PASSWORD=$root_secret" \
  -v "$work/certs:/certs:ro" "$minio" server --certs-dir /certs /data >/dev/null
stops+=("docker rm -f ark-${work##*.}-9105" "sudo systemctl stop 'ark-${work##*.}-*.service'")
until curl -fsk https://127.0.0.1:9105/minio/health/live >/dev/null; do sleep 0.2; done
head -c 3M /dev/urandom > "$work/source/private.bin"; chmod 600 "$work/source/private.bin"
sudo chown -R root:root "$work/source"; sudo chmod 700 "$work/source"; sudo chown -R nobody "$work/job"
start_proxy() {
  rm -f "$work/proxy.sock"
  python3 "$here/bridge.py" proxy "$work/proxy.sock" storage.test:9105=127.0.0.1:9105 >> "$work/proxy.log" 2>&1 & proxy=$!
  stops+=("kill $proxy"); until [ -S "$work/proxy.sock" ]; do sleep 0.1; done
}
start_proxy
unit() {
  sudo systemd-run --unit "ark-${work##*.}-$RANDOM$RANDOM" --quiet --wait --pipe --collect -p User=nobody -p PrivateNetwork=yes -p NoNewPrivileges=yes \
    -p AmbientCapabilities=CAP_DAC_READ_SEARCH -p CapabilityBoundingSet=CAP_DAC_READ_SEARCH \
    -p ProtectSystem=strict -p PrivateDevices=yes -p "ReadWritePaths=$work/job" -p TemporaryFileSystem=/staging:size=64M,mode=1777 \
    -E TMPDIR=/staging -E RESTIC_PASSWORD=replay -E "RESTIC_CACHE_DIR=$work/job/cache" -E AWS_ACCESS_KEY_ID=root -E "AWS_SECRET_ACCESS_KEY=$root_secret" "$@"
}
restic_direct() { unit "$work/job/restic" --cacert "$work/job/ca.crt" -r "s3:https://$1:9105/route" "${@:2}"; }
restic_bridged() { unit "${extra[@]}" python3 "$work/job/bridge.py" inside "$work/proxy.sock" "$work/job/restic" --cacert "$work/job/ca.crt" -r "s3:https://$1:9105/route" "${@:2}"; }
extra=()

heading "A systemd unit with CAP_DAC_READ_SEARCH, PrivateNetwork and one way out"
row "network devices inside" lo "$(unit sh -c 'tail -n +3 /proc/net/dev | cut -d: -f1 | tr -d " "')"
row "through the bridge: init" 0 "$(code restic_bridged storage.test init)"
row "through the bridge: backup of files only root can read" 0 "$(code restic_bridged storage.test backup "$work/source")"
row "through the bridge: check --read-data" 0 "$(code restic_bridged storage.test check --read-data)"
row "  the proxy saw only the approved origin" "accepted CONNECT storage.test:9105" "$(sort -u "$work/proxy.log")"
row "writing to the source" 2 "$(code unit sh -c "echo x > $work/source/private.bin")"
row "more than 64 MiB in the staging directory" 1 "$(code unit dd if=/dev/zero of=/staging/x bs=1M count=65)"

heading "Ways around it"
row "no proxy setting, by name" 124 "$(code timeout 6 bash -c "$(declare -f unit restic_direct); work=$work root_secret=$root_secret; restic_direct storage.test snapshots")"
row "no proxy setting, by address" 124 "$(code timeout 6 bash -c "$(declare -f unit restic_direct); work=$work root_secret=$root_secret; restic_direct 127.0.0.1 snapshots")"
row "NO_PROXY for the storage" 124 "$(code timeout 6 bash -c "$(declare -f unit restic_bridged); work=$work root_secret=$root_secret; extra=(-E NO_PROXY=storage.test); restic_bridged storage.test snapshots")"
row "another name on the same server" 124 "$(code timeout 6 bash -c "$(declare -f unit restic_bridged); work=$work root_secret=$root_secret; extra=(); restic_bridged other.test snapshots")"
row "  the proxy refused it" yes "$(grep -q '^refused CONNECT other.test:9105' "$work/proxy.log" && echo yes || echo no)"
row "UDP to a public resolver" 1 "$(code unit python3 -c "import socket; socket.socket(socket.AF_INET, socket.SOCK_DGRAM).sendto(b'x', ('1.1.1.1', 53))")"
kill "$proxy"; rm -f "$work/proxy.sock"
row "proxy stopped: restic goes on trying until it is ended" 124 "$(code timeout 8 bash -c "$(declare -f unit restic_bridged); work=$work root_secret=$root_secret; extra=(); restic_bridged storage.test snapshots")"
printf '\nDifferences: %s\n' "$differences"
