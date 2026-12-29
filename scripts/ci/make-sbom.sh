#!/usr/bin/env bash
set -euo pipefail
rm -f sbom.cdx.json sbom.spdx.json
syft scan dir:. -c .syft.yaml
jq --exit-status --slurp '.[0].components | length > 0' sbom.cdx.json >/dev/null || { echo "FAIL sbom.cdx.json lists nothing"; exit 1; }
jq --exit-status --slurp '.[0].packages | length > 0' sbom.spdx.json >/dev/null || { echo "FAIL sbom.spdx.json lists nothing"; exit 1; }
echo "ok   sbom"
