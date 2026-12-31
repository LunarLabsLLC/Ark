set -euo pipefail
cd "$(dirname "$0")/../.."
date -u +%FT%TZ
go version
docker version --format 'Docker {{.Server.Version}}'
bash deploy/systemd/archive.sh
cat dist/SHA256SUMS
CGO_ENABLED=0 go test -trimpath -c -o dist/engine-test ./backend/internal/runner
sha256sum dist/engine-test deploy/systemd/*.service deploy/systemd/*.socket deploy/systemd/ark-engine-.service.d/isolation.conf
[ "$#" -gt 0 ] || set -- debian ubuntu arch fedora
for distribution in "$@"; do
  sed -n "s/^FROM \(.*\) AS $distribution\$/\1/p" tests/recovery/machines/Dockerfile
  docker build --quiet --target "$distribution" --tag "ark-recovery-$distribution" tests/recovery/machines
  bash tests/engine/machine.sh "$distribution"
done
