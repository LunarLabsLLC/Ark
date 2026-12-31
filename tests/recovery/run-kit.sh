#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
bash deploy/systemd/archive.sh
CGO_ENABLED=0 go test -trimpath -c -o dist/engine-test ./backend/internal/runner
CGO_ENABLED=0 go test -trimpath -c -o dist/kit-test ./backend/internal/app
export ARK_RECOVERY_DRILL=kit ARK_RECOVERY_STORAGES="${ARK_RECOVERY_STORAGES:-minio versitygw ceph}" ARK_RECOVERY_OUT="${ARK_RECOVERY_OUT:-$PWD/tests/recovery/evidence/kit}"
[ "$#" -gt 0 ] || set -- debian ubuntu arch fedora
failed=0
for distribution in "$@"; do tests/recovery/run.sh "$distribution" || failed=1; done
exit "$failed"
