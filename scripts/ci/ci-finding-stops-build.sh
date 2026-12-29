#!/usr/bin/env bash
set -euo pipefail
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
git_in() { git -C "$1" -c user.name=ci -c user.email=ci@example.test -c commit.gpgsign=false "${@:2}"; }

expect() {
  local name="$1" status="$2" finding="$3" got=0
  shift 3
  "$@" >"$work/output" 2>&1 || got=$?
  if [ "$got" != "$status" ] || ! grep -q -- "$finding" "$work/output"; then
    cat "$work/output"
    echo "FAIL $name: exit $got, want $status with \"$finding\""
    exit 1
  fi
  echo "ok   $name: exit $got"
}

plant() {
  mkdir "$work/$1"
  printf '%s\n' "$3" >"$work/$1/$2"
  git_in "$work/$1" init --quiet
  git_in "$work/$1" add .
  git_in "$work/$1" commit --quiet --message "test: plant"
}

module() { printf 'module example.test/planted\n\ngo 1.26\n\nrequire %s\n' "$1"; }

plant clean-secret settings.env "region = eu-central-1"
plant planted-secret settings.env "aws_access_key_id = AKIA""Q3EGRZ7MXV2KTB5N"
plant clean-package go.mod "$(module "golang.org/x/sync v0.25.0")"
plant planted-package go.mod "$(module "golang.org/x/crypto v0.1.0")"
plant planted-medium go.mod "$(module "golang.org/x/net v0.37.0")"

expect "no secret passes" 0 "no leaks found" scripts/ci/scan-secrets.sh "$work/clean-secret"
expect "planted secret stops" 1 "leaks found: 1" scripts/ci/scan-secrets.sh "$work/planted-secret"
expect "current package passes" 0 "go.mod" scripts/ci/scan-packages.sh "$work/clean-package"
expect "package with a known hole stops" 1 "CVE-2024-45337" scripts/ci/scan-packages.sh "$work/planted-package"
expect "package with a hole of medium severity stops" 1 "CVE-2025-22872" scripts/ci/scan-packages.sh "$work/planted-medium"
echo "ok   ci-finding-stops-build"
