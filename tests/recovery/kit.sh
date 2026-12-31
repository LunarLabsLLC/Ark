#!/usr/bin/env bash
bed="$(cd "$(dirname "$0")" && pwd)"
. "$bed/bed.sh"
dist="$bed/../../dist" guide="$bed/../../docs/recovery/restore-without-ark.md" up=../..
host=example.com prefix=repositories/
policy() { "$dist/engine-test" policy "$1" "$bucket" "$prefix"; }
written() { awk -v from="## $1" '/^## / { here = $0 == from } here && /^```/ { block = $0 == "```sh"; next } here && block' "$guide"; }
of() { jq -r --arg name "$1" ".repositories[] | select(.repository.name == \$name) | $2" "$work/kit/inventory.json"; }

mkdir "$work/certs" "$work/kit"
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 1 -subj "/CN=$host" -addext "subjectAltName=DNS:$host" -keyout "$work/certs/private.key" -out "$work/certs/public.crt" 2>/dev/null
stops=("docker rm -f front-$id" "${stops[@]}")
docker run -d --name "front-$id" --network "$network" -v "$work/certs:/certs:ro" -v "$dist/engine-test:/front:ro" --entrypoint /front "ark-recovery-$distribution" front "$inside" >/dev/null
at="$host:$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "front-$id")"
s3 PUT "$server/$bucket"
s3 PUT "$server/$bucket?versioning=" '<VersioningConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Status>Enabled</Status></VersioningConfiguration>'

printf '# Cold restore of two repositories that Ark made: %s, %s\n\n' "$distribution" "$storage"
machine source --add-host "$at" -v "source-$id:/srv" -v "$here:/replay:ro"
facts
printf '%s\n' "- Archive of Ark: \`$(cut -d' ' -f1 "$dist/SHA256SUMS")\`. **A release refuses all of this.** The approvals for restic and for this kind of storage are only in two test executables, \`$(sha256sum "$dist/engine-test" | cut -c1-64)\` in the place of \`ark-server\` in the unit, and \`$(sha256sum "$dist/kit-test" | cut -c1-64)\`, which runs the server with [this test](../../../../backend/internal/app/kit_drill_test.go)" \
  "- The storage of the drill speaks HTTP. A small proxy of the same test executable ends TLS in front of it, with a certificate of the drill. The machines know its address as \`$host\`, the name that the storages have in the [compose file](../../../../deploy/compose/docker-compose.test.yml)" ''

printf '## kit-cold-restore\n\n**The machine with Ark.** Ark gets a storage, its owner gets the kit and accepts it, and Ark makes `web` and `db` through its routes, its queue and the restic unit. Then restic backs up two folders with the daily passwords and the maintenance credential of Ark\n'
credential ark-reader reader
reader="$login"
credential ark-maintenance maintenance
maintenance="$login"
prepare() {
  must source 'cd / && tar -xzf /root/ark-linux-amd64.tar.gz && sha256sum --quiet -c SHA256SUMS && install -Dm 644 /root/public.crt /etc/ark/engine-ca.pem
groupadd --system ark && useradd --system -g ark ark && install -d -o ark -g ark -m 700 /kit && install -o ark -m 600 /root/given.json /kit/
install -m 755 /root/engine-test /usr/lib/ark/ark-server && install -m 755 /root/kit-test /usr/lib/ark/
systemctl daemon-reload && systemctl start ark-engine-create.socket && /usr/lib/ark/restic version'
  must source "systemd-run --quiet --wait --pipe --collect --uid ark --gid ark -E ARK_KIT_DRILL=/kit -E SSL_CERT_FILE=/etc/ark/engine-ca.pem -E 'ARK_TEST_DATABASE_URL=postgres://ark:ark@postgres:5432/ark?sslmode=disable' /usr/lib/ark/kit-test -test.run '^TestKitDrill\$' -test.v"
  sources
  for name in web db; do
    must source "systemd-run --quiet --wait --pipe --collect -p NoNewPrivileges=yes -p 'CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_SYS_ADMIN' -E HOME=/root -E AWS_ACCESS_KEY_ID -E AWS_SECRET_ACCESS_KEY /usr/lib/ark/restic --cacert /etc/ark/engine-ca.pem -r s3:https://$host:9000/$bucket/$prefix$name --password-file /kit/daily-$name backup /srv/$name"
  done
}
jq -n --arg kind "$storage" --arg address "https://$host:9000" --arg bucket "$bucket" --arg prefix "$prefix" --arg reader "$reader" --arg maintenance "$maintenance" \
  'def key: split(":") | {ID: .[0], Secret: .[1]}; {Kind: $kind, Address: $address, Bucket: $bucket, Prefix: $prefix, Reader: ($reader | key), Maintenance: ($maintenance | key)}' > "$work/given.json"
for file in "$dist/ark-linux-amd64.tar.gz" "$dist/engine-test" "$dist/kit-test" "$work/certs/public.crt" "$work/given.json"; do docker cp -q "$file" "source-$id:/root/"; done
block prepare
for file in inventory.json recovery-password daily-web daily-db; do docker cp -q "source-$id:/kit/$file" "$work/kit/"; done

disable_credential "ark-reader-$id"
disable_credential "ark-maintenance-$id"
refused=
for login in "$reader" "$maintenance"; do refused+="$(tried GET "${prefix}web/config") "; done
docker rm -f "source-$id" >/dev/null
printf '\n**Ark is lost.** Both credentials of Ark are %s and its machine is gone, at %s. Its files stay in a volume that only the comparison reads\n' "$ending" "$(date -u +%TZ)"
printf '\n**The inventory,** as Ark exported it. The copies of `config` and of the key files are cut short here\n'
shown() { jq '(.repositories[] | .config, .key_files[].contents) |= .[:16] + "…"' "$work/kit/inventory.json"; }
block shown

credential new reader
new=("${environment[@]}")
machine empty --add-host "$at" -v "restored-$id:/restored"
printf '\n**The empty machine,** started at %s, with a new credential that can only read. It runs the commands of [the page for this case](../../../../docs/recovery/restore-without-ark.md)\n' "$(date -u +%TZ)"
found="$(on empty 'command -v restic ark-server ark-agent; ls -d /srv/web /srv/db /root/.cache/restic /root/.aws 2>/dev/null; ls -A /restored; env | grep -E "RESTIC|ARK_"')"
docker cp -q "$given/$restic_archive" "empty-$id:/root/"
docker cp -q "$work/certs/public.crt" "empty-$id:/root/ca.pem"
declare -A restored opened
place_of() { printf "cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:%s' RESTIC_PASSWORD_FILE=%s AWS_DEFAULT_REGION=%s TARGET=/restored/%s/%s" "$(of "$1" .repository.location)" "$2" "$(of "$1" .region)" "$3" "$1"; }
restore() {
  for name in web db; do
    local password="$1"; [ "$1" != daily ] || password="daily-$name"
    run empty "$(place_of "$name" "$password" "$1")
$(written '3. Open the repository')"
    opened[$1-$name]="$(sed -n '/^{/,/^}/p' "$work/out" | jq -r .id)"
    run empty "$(place_of "$name" "$password" "$1")
$(written '4. Restore')"
    restored[$1-$name]="$status"
  done
}
installs() { run empty "cd /root
$(written '2. Install restic')"; }
block installs
program="$(grep -oE '^[0-9a-f]{64}' "$work/out")"
docker cp -q "$work/kit/recovery-password" "empty-$id:/root/"
printf '\n**With the recovery password,** which is the only one on the machine\n'
block restore recovery-password
on empty 'rm -r /root/recovery-password /root/.cache/restic'
for name in web db; do docker cp -q "$work/kit/daily-$name" "empty-$id:/root/"; done
printf '\n**With the daily passwords.** The recovery password and the cache of restic are deleted from the machine before\n'
block restore daily

heading "Cold restore of two repositories that Ark made"
row "state of systemd on the empty machine" running "$(on empty 'systemctl is-system-running')"
row "restic, Ark, old sessions or data on the empty machine before the kit arrived" none "${found:-none}"
row "answers to the two credentials of Ark after the loss" "403 403 " "$refused"
row "checksum of restic is the one in the inventory" "$(jq -r .restic.sha256 "$work/kit/inventory.json")" "$program"
row "answers to the new credential when it writes an object and deletes \`config\`" "403 403" "$(tried PUT "${prefix}web/data/new") $(tried DELETE "${prefix}web/config")"
for name in web db; do
  kept="$(of "$name" '.key_files[].name' | sort)"
  row "$name: roles of the key files in the inventory" "daily, recovery" "$(of "$name" '.key_files[].role' | sort | joined)"
  row "$name: key files at the storage are the ones in the inventory" "$(joined <<< "$kept")" "$(s3 GET "$server/$bucket?list-type=2&prefix=$prefix$name/keys/" | grep -oP '(?<=<Key>)[^<]+' | sed 's|.*/||' | sort | joined)"
  for way in recovery-password daily; do
    row "$name, $way: ID of the repository is the one in the inventory" "$(of "$name" .repository.repository_id)" "${opened[$way-$name]}"
    row "$name, $way: exit code of the restore" 0 "${restored[$way-$name]}"
  done
done
row "one repository is not the other" yes "$([ "${opened[daily-web]}" != "${opened[daily-db]}" ] && echo yes || echo no)"
for way in recovery-password daily; do
  printf '\n**With %s**\n' "$way"
  for name in web db; do shows "$name" "$way/$name"; done
  heading "Restored with $way"
  for name in web db; do row "$name: checks that found a difference to the source" none "$(lost "$work/kept-$name" | joined)"; done
done
row "the two sources are not equal to each other" yes "$(sudo cmp -s "$(place source)/web/files/origin" "$(place source)/db/files/origin" && echo no || echo yes)"

printf '\n**One thing is missing at the storage,** and comes back from the inventory\n'
printf '\n| Missing | Expected | Got | |\n| --- | --- | --- | --- |\n' > "$work/missing"
on empty 'rm /root/daily-*'
docker cp -q "$work/kit/recovery-password" "empty-$id:/root/"
open="$(place_of web recovery-password none)
$(written '3. Open the repository' | sed 's/^restic/timeout 30 restic --no-cache/')"
copies() { printf 'kit$ %s\n' "$(written 'When something is missing')"; (cd "$work/kit" && eval "$(written 'When something is missing')"); }
block copies | tee "$work/copies"
key="$(of web '.key_files[] | select(.role == "recovery").name')"
row "the checksum of the key file is its name" "$key" "$(grep -oE '^[0-9a-f]{64}' "$work/copies")" >> "$work/missing"
web="$server/$bucket/${prefix}web"
s3 DELETE "$web/keys/$key"
missing "the key file of the recovery password" 12 "wrong password or no key found" "$open"
s3 PUT "$web/keys/$key" "@$work/kit/recovery-key-file"
back "the key file, put back from the inventory" "$open"
s3 DELETE "$web/config"
missing "\`config\`" 10 "repository does not exist" "$open"
s3 PUT "$web/config" "@$work/kit/config"
back "\`config\`, put back from the inventory" "$open"
cat "$work/missing"
printf '\nDifferences: %s\n' "$differences"
[ "$differences" = 0 ]
