#!/usr/bin/env bash
set -euo pipefail
tools="${ARK_REPLAY_TOOLS:-/data/ark-replay/tools}"
minio=cgr.dev/chainguard/minio@sha256:a983f12acfd924339915814eac52147034055aaf58d3f1374f1f51dd4a1bc8e9
client=cgr.dev/chainguard/minio-client@sha256:58b0008d2ad5b459cd384453030c8348b4002f592c3f85bb32e71f5e20b6538d
sudo install -d -o "$(id -u)" "$(dirname "$tools")" "$tools"
cd "$tools"
release() {
  [ -s "$3" ] || curl -fsSLO "https://github.com/$1/$3"
  curl -fsSL "https://github.com/$1/$2" | grep " $3\$" | sha256sum -c - >&2
}
release restic/restic/releases/download/v0.20.0 SHA256SUMS restic_0.20.0_linux_amd64.bz2
release restic/rest-server/releases/download/v0.15.0 SHA256SUMS rest-server_0.15.0_linux_amd64.tar.gz
release kopia/kopia/releases/download/v0.23.1 checksums.txt kopia-0.23.1-linux-x64.tar.gz
bzip2 -dkfc restic_0.20.0_linux_amd64.bz2 > restic && chmod +x restic
tar -xzf rest-server_0.15.0_linux_amd64.tar.gz --strip-components=1 --wildcards '*/rest-server'
tar -xzf kopia-0.23.1-linux-x64.tar.gz --strip-components=1 --wildcards '*/kopia'
docker pull -q "$minio" >&2 & docker pull -q "$client" >&2 & wait
id="$(docker create "$client")" && docker cp -q "$id:/usr/bin/mc" mc && docker rm "$id" >/dev/null
uname -srm
. /etc/os-release && echo "$PRETTY_NAME"
./restic version
./rest-server --version
./kopia --version
./mc --version | head -1
docker version --format 'docker {{.Server.Version}}'
docker run --rm "$minio" --version | head -1
