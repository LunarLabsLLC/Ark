set -uo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
tools="${ARK_REPLAY_TOOLS:-/data/ark-replay/tools}"
export PATH="$tools:$PATH"
work="$(mktemp -d "/data/ark-replay/run.XXXXXX")"
export RESTIC_CACHE_DIR="$work/cache" MC_CONFIG_DIR="$work/mc" RESTIC_PROGRESS_FPS=0
export RESTIC_PASSWORD_FILE="$work/daily.pass"
head -c 32 /dev/urandom | base64 > "$RESTIC_PASSWORD_FILE"
stops=()
finish() {
  local stop
  for stop in "${stops[@]}"; do eval "$stop" >/dev/null 2>&1; done
  sudo rm -rf "$work"
}
trap finish EXIT
minio=cgr.dev/chainguard/minio@sha256:a983f12acfd924339915814eac52147034055aaf58d3f1374f1f51dd4a1bc8e9
differences=0
row() {
  local verdict=same
  [ "$2" = "$3" ] || { verdict=DIFFERENT; differences=$((differences + 1)); }
  printf '| %s | %s | %s | %s |\n' "$1" "$2" "$3" "$verdict"
}
code() { "$@" > "$work/out" 2>&1; echo $?; }
said() { grep -q -i -- "$1" "$work/out" && echo yes || echo no; }
heading() { printf '\n| %s | Expected | Got | |\n| --- | --- | --- | --- |\n' "$1"; }
secret() { head -c 18 /dev/urandom | base64 | tr '+/' 'ab'; }
start_minio() {
  port="$1"; name="ark-${work##*.}-$1"; root_secret="$(secret)"
  docker run -d --name "$name" -p "127.0.0.1:$port:9000" -e MINIO_ROOT_USER=root -e "MINIO_ROOT_PASSWORD=$root_secret" "$minio" server /data >/dev/null
  stops+=("docker rm -f $name")
  until curl -fs "http://127.0.0.1:$port/minio/health/live" >/dev/null; do sleep 0.2; done
  mc alias set root "http://127.0.0.1:$port" root "$root_secret" >/dev/null
}
identity() {
  local kind="$1" user="$2" bucket="$3" prefix="$4" value
  value="$(secret)"
  sed "s#BUCKET#$bucket#g; s#PREFIX#$prefix#g" "$here/policies/$kind.json" > "$work/$user.json"
  mc admin user add root "$user" "$value" >/dev/null
  mc admin policy create root "$user" "$work/$user.json" >/dev/null
  mc admin policy attach root "$user" --user "$user" >/dev/null
  mc alias set "$user" "http://127.0.0.1:$port" "$user" "$value" >/dev/null
  printf '%s' "$value" > "$work/$user.secret"
}
as() {
  local user="$1"; shift
  AWS_ACCESS_KEY_ID="$user" AWS_SECRET_ACCESS_KEY="$(cat "$work/$user.secret")" restic -r "s3:http://127.0.0.1:$port/$repo" "$@"
}
versions() { mc ls --recursive --versions --json "root/$1/" | jq -c 'select(.type == "file")'; }
inventory() {
  versions "$1" | jq -r --arg skip "$2/locks/" 'select(.isDeleteMarker != true and (.key | startswith($skip) | not))
    | [.key, .versionId, .versionOrdinal] | @tsv' | sort -k1,1 -k3,3nr | awk -F'\t' '!seen[$1]++ { print $1 "\t" $2 }'
}
recover() {
  local list="$1" from="$2" to="$3"
  mc mb "root/$to" >/dev/null
  while IFS=$'\t' read -r key version; do
    mc cp --version-id "$version" "root/$from/$key" "root/$to/$key" >/dev/null || return 1
  done < "$list"
}
metadata_fixture() {
  mkdir "$1"
  sudo bash -c "
cd '$1'
for f in owner time user trusted acl capability setuid hard sparse; do echo \$f > \$f; done
chown 1234:2345 owner; touch -d '2024-02-03 04:05:06.123456789' time
setfattr -n user.note -v kept user; setfattr -n trusted.note -v kept trusted
setfacl -m u:1234:r acl; cp /bin/true capability; setcap cap_net_raw+ep capability
chown root setuid; chmod 4755 setuid; ln hard hard2; ln -s owner link; ln -s nowhere broken
mkfifo fifo; mknod device c 1 3; truncate -s 8M sparse
echo x > \$'line\\nbreak'; echo x > \$'byte\\xff'; chmod 600 owner; chmod 700 .; chown root:root ."
}
