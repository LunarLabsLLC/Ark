#!/usr/bin/env bash
set -euo pipefail
exec trivy fs --config trivy.yaml "$1"
