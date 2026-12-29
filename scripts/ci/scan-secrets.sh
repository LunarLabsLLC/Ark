#!/usr/bin/env bash
set -euo pipefail
kind=dir
[ ! -e "$1/.git" ] || kind=git
exec gitleaks "$kind" --redact --no-banner --config .gitleaks.toml "$1"
