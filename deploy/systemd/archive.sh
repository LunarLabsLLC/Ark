set -euo pipefail
archive=restic_0.20.0_linux_amd64.bz2
cache="${XDG_CACHE_HOME:-$HOME/.cache}/ark"
mkdir -p dist "$cache"
tree="$(mktemp -d dist/engine.XXXXXXXX)"
trap 'rm -rf "$tree"' EXIT
if [ ! -f "$cache/$archive" ]; then
  curl -fsSL --retry 3 "https://github.com/restic/restic/releases/download/v0.20.0/$archive" -o "$tree/$archive"
  mv "$tree/$archive" "$cache/$archive"
fi
grep " $archive\$" tests/recovery/restic.sha256 | (cd "$cache" && sha256sum --check -)
install -d "$tree/usr/lib/ark" "$tree/usr/lib/systemd/system" "$tree/var/lib/ark/engine-backup" "$tree/var/lib/ark/engine-check" "$tree/var/lib/ark/engine-create" "$tree/usr/share/doc/ark"
bunzip2 -c "$cache/$archive" > "$tree/usr/lib/ark/restic"
digest="$(awk '$1 == "Digest" && $2 == "=" {gsub(/"/, "", $3); print $3}' packages/engine/engine.go)"
echo "$digest  $tree/usr/lib/ark/restic" | sha256sum -c -
chmod 755 "$tree/usr/lib/ark/restic" "$tree"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$tree/usr/lib/ark/ark-server" ./backend/cmd/ark-server
install -m 644 deploy/systemd/*.socket deploy/systemd/*.service "$tree/usr/lib/systemd/system/"
install -Dm 644 deploy/systemd/ark-engine-.service.d/isolation.conf "$tree/usr/lib/systemd/system/ark-engine-.service.d/isolation.conf"
install -m 644 LICENSE THIRD_PARTY_NOTICES.md deploy/systemd/README.md "$tree/usr/share/doc/ark/"
(cd "$tree" && find usr -type f -print0 | sort -z | xargs -0 sha256sum > SHA256SUMS)
tar --sort=name --owner=0 --group=0 --mtime=@0 -C "$tree" -czf dist/ark-linux-amd64.tar.gz .
(cd dist && sha256sum ark-linux-amd64.tar.gz > SHA256SUMS && sha256sum -c SHA256SUMS)
