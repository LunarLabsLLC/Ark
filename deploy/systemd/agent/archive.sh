set -euo pipefail
mkdir -p dist
tree="$(mktemp -d dist/agent.XXXXXXXX)"
trap 'rm -rf "$tree"' EXIT
units=usr/lib/systemd/system
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=${ARK_VERSION:-dev}" -o "$tree/usr/bin/ark-agent" ./agent/cmd/ark-agent
install -Dm 644 -t "$tree/$units" deploy/systemd/agent/ark-agent.service deploy/systemd/agent/ark-engine-agent.socket deploy/systemd/agent/ark-engine-agent@.service
install -Dm 644 deploy/systemd/ark-engine-.service.d/isolation.conf "$tree/$units/ark-engine-.service.d/isolation.conf"
install -Dm 644 deploy/systemd/agent/paths.conf "$tree/$units/ark-engine-agent@.service.d/paths.conf"
install -Dm 644 deploy/systemd/agent/sysusers.conf "$tree/usr/lib/sysusers.d/ark-agent.conf"
install -Dm 644 deploy/systemd/agent/tmpfiles.conf "$tree/usr/lib/tmpfiles.d/ark-agent.conf"
install -Dm 644 -t "$tree/usr/share/doc/ark-agent" deploy/systemd/agent/agent.toml LICENSE THIRD_PARTY_NOTICES.md
install -m 644 docs/operations/agents.md "$tree/usr/share/doc/ark-agent/README.md"
(cd "$tree" && find usr -type f -print0 | sort -z | xargs -0 sha256sum > SHA256SUMS && install -m 644 SHA256SUMS usr/share/doc/ark-agent/ && rm SHA256SUMS)
(cd "$tree" && find usr -type f | sort) | tar --owner=0 --group=0 --mtime=@0 -C "$tree" -czf dist/ark-agent-linux-amd64.tar.gz -T -
(cd dist && sha256sum ark-agent-linux-amd64.tar.gz > ark-agent-linux-amd64.tar.gz.sha256 && sha256sum -c ark-agent-linux-amd64.tar.gz.sha256)
