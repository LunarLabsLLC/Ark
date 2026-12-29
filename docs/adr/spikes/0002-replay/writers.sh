#!/usr/bin/env bash
. "$(dirname "$0")/lib.sh"
start_minio 9103
mc mb root/shared >/dev/null && mc version enable root/shared >/dev/null
mkdir -p "$work/src" && head -c 2M /dev/urandom > "$work/src/data.bin"
for machine in machine-a machine-b; do
  identity writer "$machine" shared "org/$machine"
  identity maintenance "$machine-maintenance" shared "org/$machine"
  repo="shared/org/$machine"; as "$machine-maintenance" init >/dev/null
done

heading "Two machines, one bucket, one writer for each prefix"
repo=shared/org/machine-a; row "a backs up into its own prefix" 0 "$(code as machine-a backup "$work/src")"
repo=shared/org/machine-b; row "b backs up into its own prefix" 0 "$(code as machine-b backup "$work/src")"
row "a lists the prefix of b" 1 "$(code mc ls machine-a/shared/org/machine-b/)"
row "a reads the config of b" 1 "$(code mc cat machine-a/shared/org/machine-b/config)"
row "a writes into the prefix of b" 1 "$(code mc cp "$work/src/data.bin" machine-a/shared/org/machine-b/data/x)"
row "a opens the repository of b, with its password" 1 "$(code as machine-a --no-lock snapshots)"
row "a deletes its own pack" 1 "$(code mc rm --recursive --force machine-a/shared/org/machine-a/data/)"
row "a overwrites its own config" 0 "$(code mc cp "$work/src/data.bin" machine-a/shared/org/machine-a/config)"

heading "End of one writer at the storage, the machine is not told"
mc admin user disable root machine-a >/dev/null
repo=shared/org/machine-a; before="$(mc ls --recursive root/shared/org/machine-a/ | wc -l)"
row "a backs up with its copied credential: restic tries until it is ended" 124 "$(code timeout 8 bash -c "$(declare -f as); work=$work port=$port repo=$repo; as machine-a backup $work/src")"
row "  objects added in the prefix of a" 0 "$(($(mc ls --recursive root/shared/org/machine-a/ | wc -l) - before))"
row "a reads with its copied credential" 1 "$(code mc ls machine-a/shared/org/machine-a/)"
repo=shared/org/machine-b; row "b still backs up" 0 "$(code as machine-b backup "$work/src")"

heading "Temporary credential, limited to one prefix"
body="Action=AssumeRole&Version=2011-06-15&DurationSeconds=900&Policy=$(jq -c . "$work/machine-b.json" | jq -sRr @uri)"
curl -s --aws-sigv4 aws:amz:us-east-1:sts --user "machine-b:$(cat "$work/machine-b.secret")" -d "$body" "http://127.0.0.1:$port/" > "$work/sts.xml"
field() { sed -n "s:.*<$1>\(.*\)</$1>.*:\1:p" "$work/sts.xml"; }
temporary() {
  AWS_ACCESS_KEY_ID="$(field AccessKeyId)" AWS_SECRET_ACCESS_KEY="$(field SecretAccessKey)" AWS_SESSION_TOKEN="$(field SessionToken)" \
    restic -r "s3:http://127.0.0.1:$port/$repo" "$@"
}
row "restic backs up with it" 0 "$(code temporary backup "$work/src")"
repo=shared/org/machine-a; row "and cannot open the other prefix" 1 "$(code temporary --no-lock snapshots)"
if [ "${1:-}" = expiry ]; then
  sleep 930
  repo=shared/org/machine-b
  before="$(mc ls --recursive root/shared/org/machine-b/ | wc -l)"
  row "after 900 seconds: restic tries until it is ended" 124 "$(code timeout 20 bash -c "$(declare -f field temporary); work=$work port=$port repo=$repo; temporary backup $work/src")"
  row "  objects added" 0 "$(($(mc ls --recursive root/shared/org/machine-b/ | wc -l) - before))"
  row "after 900 seconds: the permanent identity still works" 0 "$(code as machine-b backup "$work/src")"
fi
printf '\nDifferences: %s\n' "$differences"
