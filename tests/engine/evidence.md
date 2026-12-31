# Isolated restic on Linux amd64

[Issue #26](https://github.com/LunarLabsLLC/Ark/issues/26) · [G4 and test ownership](../../docs/security/threat-model.md#g4-programs-that-ark-starts) · [Host contract](../../deploy/systemd/README.md)

**G4 is closed.** The release refused both operations. The drill then installed a separately compiled Go test binary as the fixed socket handler. Only that binary supplies a test approval for the local OS release and the pinned restic digest. It runs the production socket handler and engine after checking isolation with a child probe. The drill keeps the same units, shared isolation settings, service user policy, proxy and restic executable through the backup and check. The test binary is absent from the archive.

This is the system-package profile in four privileged systemd containers on a shared kernel, following D7 on #12. It does not test the kernel of each distribution, SELinux, AppArmor, real virtual machines, or the proposed worker container. No production service or cloud bucket participated. The test creates a new TLS MinIO and restricted writer and reader keys for every machine. A privileged fixture step initializes the disposable repository outside the engine. The runner adds no repository initialization, scheduled job, HTTP route or database write.

## Checks and limits

| Test | Comparison |
| --- | --- |
| `engine-full-profile` | Each storage identity reads a canary and fails to delete it. A non-root caller requests a backup of one root-only file of exactly 8 MiB. Match the 64-digit ID against the repository. Require a successful reader-only `check --read-data --no-lock` and a summary with zero errors |
| `engine-other-ways-out` | Real restic tries a private IP and an HTTPS redirect to a second origin. Force a reconnect and change the storage answer to a protected internal address. Require a second lookup. A child in the unit also tries direct TCP, UDP, DNS and a name. The moving address is a test resolver response after the first connection to MinIO closes. The separate recorder must see the redirect request and zero forbidden arrivals on TCP 9000 and UDP 53 and 9000. This measures arrivals at that target only. Reject other schemes, options and direct access outside D3 |
| `engine-proxy-ends` | Close the proxy listener after at least 1 MiB of an 8 MiB full read, before completion. Require the proxy-loss result, no remaining restic process and no traffic at the forbidden target |
| `engine-other-job` | Hold the first backup at its first connection. Run a check concurrently. Observe two distinct users and inspect the actual argument lists. Inside the second unit only its own process may be visible. Check for foreign credentials, source, staging marker and environment. Refuse writes outside staging |
| `engine-no-isolation` | Both packaged commands refuse with G4 closed. With a test approval, call the engine outside the job namespace. Require the specific private PID namespace error before launch. This exercises missing isolation on a capable kernel. No kernel built without namespace support was booted |
| `engine-wrong-checksum` | Substitute a different executable between starts. Require the checksum refusal |
| `engine-output-is-untrusted` | Missing local key, wrong password and unusable storage secret must give three distinct results. Search actual arguments, journal and drill output for the generated keys, passwords and marked file contents. Unit tests reject unknown error text, bad counts, oversized output and misleading success. The retry case uses a bad storage secret. The disabled account and unavailable provider key themselves were exercised in [#25](../recovery/evidence/debian-minio.md) |

The [threat-by-threat mapping](../../docs/security/threat-model.md#g4-programs-that-ark-starts) records the remaining cases. Threat 2 maps to the concurrent jobs and storage permissions, threat 8 to the marker and output checks, threat 12 to the file system and privilege checks, and threat 13 to the proxy, recorder and A8 tests. There are no engine rows to inspect in the database. Repeat the marker search when a job acquires a persistence path. No verification or restore state is issued by this runner.

## Run on 2026-12-31 UTC

The threat model landed first in `c01474f`. Source through `1460207` includes the drill. Both runs used the same disposable Boat sandbox. The second run added randomized administrator IDs and a bounded bucket readiness wait to the shell fixture. Both commands returned 0. The following output omits terminal color codes.

### Go checks

Start the test services with `ARK_BOAT_BOX=ark-engine-26 scripts/boat.sh 'maid services-up'`. The suite uses the local test database from the maidfile.

```sh
ARK_BOAT_BOX=ark-engine-26 scripts/boat.sh "$(cat <<'BOAT'
set -euo pipefail
date -u +%FT%TZ
go version
golangci-lint version
test -z "$(gofmt -l backend packages/contracts packages/engine scripts | tee /dev/stderr)"
go mod tidy -diff
golangci-lint run ./...
go vet ./...
go build ./...
go test -race -v -count=1 ./packages/engine ./backend/internal/platform/egress -run '^(TestEngine|TestArguments|TestExitCodes|TestJobProxy)$'
export ARK_TEST_DATABASE_URL="$(sed -n "s/^script = \"ARK_TEST_DATABASE_URL='\([^']*\)'.*/\1/p" maidfile)"
test -n "$ARK_TEST_DATABASE_URL"
go test -race -count=1 -timeout 10m ./...
go test -v -count=1 ./backend/internal/app -run '^TestA10Surface$/^phase-1-surface$|^TestA8Code$/^egress-only-one-client$'
BOAT
)"
```

```text
2026-12-31T06:11:21Z
go version go1.26.12 linux/amd64
golangci-lint has version 2.16.0 built with go1.27.4 from 4142a21e on 2026-12-09T12:11:09Z
0 issues.
=== RUN   TestArguments
--- PASS: TestArguments (0.00s)
=== RUN   TestExitCodes
--- PASS: TestExitCodes (0.00s)
=== RUN   TestEngine
=== RUN   TestEngine/engine-no-isolation
=== RUN   TestEngine/engine-output-is-untrusted
--- PASS: TestEngine (0.00s)
    --- PASS: TestEngine/engine-no-isolation (0.00s)
    --- PASS: TestEngine/engine-output-is-untrusted (0.00s)
PASS
ok  	github.com/LunarLabsLLC/Ark/packages/engine	1.018s
=== RUN   TestJobProxy
=== PAUSE TestJobProxy
=== CONT  TestJobProxy
--- PASS: TestJobProxy (0.02s)
PASS
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/egress	1.041s
?   	github.com/LunarLabsLLC/Ark/backend/cmd/ark-server	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/access	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/apikeys	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/app	336.642s
?   	github.com/LunarLabsLLC/Ark/backend/internal/audit	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/authz	1.013s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/httpapi	1.491s
?   	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/account	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/contracttest	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/instance	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/organization	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router	1.084s
?   	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/signin	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport	1.040s
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/account	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/endings	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/identity/limits	5.386s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/identity/openid	2.787s
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/passkeys	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/passkeys/passkeytest	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/identity/password	4.919s
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/providers	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/sessions	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/identity/twostep	1.026s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/config	1.761s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/database	3.884s
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/database/databasetest	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/egress	3.542s
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/fault	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/paging	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/problem	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/ratelimit	1.866s
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/sealing	1.036s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/secret	1.015s
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/telemetry	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/token	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/validate	1.013s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/runner	1.014s
?   	github.com/LunarLabsLLC/Ark/backend/internal/storages	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket	1.018s
?   	github.com/LunarLabsLLC/Ark/backend/internal/storages/credential	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/storages/operator	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/storages/probe	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/storages/s3	1.013s
?   	github.com/LunarLabsLLC/Ark/backend/internal/storages/s3/s3test	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/tenancy	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/webapp	1.024s
?   	github.com/LunarLabsLLC/Ark/packages/contracts	[no test files]
ok  	github.com/LunarLabsLLC/Ark/packages/engine	1.016s
ok  	github.com/LunarLabsLLC/Ark/scripts/ci	1.075s
=== RUN   TestA10Surface
=== RUN   TestA10Surface/phase-1-surface
=== PAUSE TestA10Surface/phase-1-surface
=== CONT  TestA10Surface/phase-1-surface
--- PASS: TestA10Surface (0.00s)
    --- PASS: TestA10Surface/phase-1-surface (2.88s)
=== RUN   TestA8Code
=== RUN   TestA8Code/egress-only-one-client
=== PAUSE TestA8Code/egress-only-one-client
=== CONT  TestA8Code/egress-only-one-client
--- PASS: TestA8Code (0.00s)
    --- PASS: TestA8Code/egress-only-one-client (0.35s)
PASS
ok  	github.com/LunarLabsLLC/Ark/backend/internal/app	3.246s
```

### Release archive and systemd machines

The [pinned download](../recovery/restic.sha256) for `restic_0.20.0_linux_amd64.bz2` has SHA-256 `0ccd9fa7885074a24603b051e01bf9bd8b5e45d6a1791e9d9887e9e9372107f7`. The output includes the unpacked binary, archive, server, test binary, units, image digests and the OS release files. The archive is unsigned and unpublished.

```sh
ARK_BOAT_BOX=ark-engine-26 scripts/boat.sh "$(cat <<'BOAT'
set -euo pipefail
maid services-down >/dev/null 2>&1
scripts/ci/scan-secrets.sh .
test -z "$(gofmt -l backend packages/contracts packages/engine scripts | tee /dev/stderr)"
golangci-lint run ./...
go vet ./...
go test -race -count=1 ./backend/internal/runner ./packages/engine ./backend/internal/platform/egress ./scripts/ci
bash tests/engine/run.sh debian ubuntu arch fedora
BOAT
)"
```

```text
6:17AM INF scanned ~3975445 bytes (3.98 MB) in 345ms
6:17AM INF no leaks found
0 issues.
ok  	github.com/LunarLabsLLC/Ark/backend/internal/runner	1.013s
ok  	github.com/LunarLabsLLC/Ark/packages/engine	1.014s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/egress	2.243s
ok  	github.com/LunarLabsLLC/Ark/scripts/ci	1.083s
2026-12-31T06:17:58Z
go version go1.26.12 linux/amd64
Docker 29.7.0
restic_0.20.0_linux_amd64.bz2: OK
dist/engine.DY28ZNLo/usr/lib/ark/restic: OK
ark-linux-amd64.tar.gz: OK
9df96777c9618c4440f2fcbdbcdf56772049f87deb6edc56a101522f7d11d689  ark-linux-amd64.tar.gz
e98299e1623792b0e032ff3da2f301fb83e79323815fecdfdd37b85f1e1f6461  dist/engine-test
6738f3dd839a141dec574c1137b61024c965a368db42d8d2896b10a316745123  deploy/systemd/ark-engine-backup@.service
51033111eeaafbcc230138e3160b03b25b85b188753a218aa3028a19f9b90560  deploy/systemd/ark-engine-check@.service
f336f5e73bdf8a4dda69a2b6e0f6a5170aef7194ec5ca0155d46946bda34b1a7  deploy/systemd/ark-engine-backup.socket
00ee22880098a11d58f25d4a0be6e09ec2864be207e541dc25cff556e287ff28  deploy/systemd/ark-engine-check.socket
436c7be09d7eb884c3eec34b37b9a4bef9d649e3e55e6e0bebe08e10f834d8b4  deploy/systemd/ark-engine-.service.d/isolation.conf
debian:13@sha256:db311a288aef4e4e0a3c2c1de9a948150774c7a16ac449fc117c899faff8902c
sha256:2456e398889605d4ca040577ae26cba09b14c3e6b9cce4603dd20df6d2b3a586
cgr.dev/chainguard/minio@sha256:a983f12acfd924339915814eac52147034055aaf58d3f1374f1f51dd4a1bc8e9
cgr.dev/chainguard/minio-client@sha256:58b0008d2ad5b459cd384453030c8348b4002f592c3f85bb32e71f5e20b6538d
minio version RELEASE.2026-12-21T00-09-29Z (commit-id=5202b624ab7ae8aea72f1eb8ec60040f5a176ab4)
writer read canary, deletion denied
reader read canary, deletion denied
usr/lib/ark/ark-server: OK
usr/lib/ark/restic: OK
usr/lib/systemd/system/ark-engine-backup@.service: OK
usr/lib/systemd/system/ark-engine-backup.socket: OK
usr/lib/systemd/system/ark-engine-check@.service: OK
usr/lib/systemd/system/ark-engine-check.socket: OK
usr/lib/systemd/system/ark-engine-.service.d/isolation.conf: OK
usr/share/doc/ark/LICENSE: OK
usr/share/doc/ark/README.md: OK
usr/share/doc/ark/THIRD_PARTY_NOTICES.md: OK
0527dc1b250e40b4a1c4ac01c39de8c6680ff3e9773066e3172a062adf4dd13b  usr/lib/ark/ark-server
c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72  usr/lib/ark/restic
dc9c3051d3ba0ff2fd430e1698fa4e223e4a20625fbc200975cb5c3ed56dff79  /etc/os-release
Debian GNU/Linux 13 (trixie)
systemd 257 (257.13-1~deb13u1)
Linux 7.0.0-44-generic x86_64
restic 0.20.0 compiled with go1.27.4 on linux/amd64
=== RUN   TestProfiles
=== RUN   TestProfiles/engine-no-isolation
    profile_test.go:92: private PID namespace required
--- PASS: TestProfiles (0.09s)
    --- PASS: TestProfiles/engine-no-isolation (0.09s)
PASS
=== RUN   TestProfiles
=== RUN   TestProfiles/engine-full-profile
    profile_test.go:103: one root-only 8 MiB file, full snapshot ID found, check --read-data passed
=== RUN   TestProfiles/engine-other-ways-out
    isolation_test.go:69: direct IP, child TCP, DNS and UDP refused, NO_PROXY ignored, redirect and second lookup blocked
=== RUN   TestProfiles/engine-other-job
    isolation_test.go:153: concurrent check saw only its own PID, no source, staging marker or host credentials
=== RUN   TestProfiles/engine-proxy-ends
    isolation_test.go:190: proxy stopped after 1870617 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted
    isolation_test.go:225: missing key file, wrong password and retry timeout distinguished
--- PASS: TestProfiles (19.72s)
    --- PASS: TestProfiles/engine-full-profile (2.15s)
    --- PASS: TestProfiles/engine-other-ways-out (12.01s)
    --- PASS: TestProfiles/engine-other-job (2.29s)
    --- PASS: TestProfiles/engine-proxy-ends (0.71s)
    --- PASS: TestProfiles/engine-output-is-untrusted (2.45s)
PASS
recorder saw redirect request and zero forbidden TCP, DNS or UDP arrivals
=== RUN   TestProfiles
=== RUN   TestProfiles/engine-wrong-checksum
--- PASS: TestProfiles (0.06s)
    --- PASS: TestProfiles/engine-wrong-checksum (0.06s)
PASS
no credential or content markers in test output or journal
PASSED debian
ubuntu:26.04@sha256:a8417def3fc37c2d8cf513fe69ef871d415a45a27847779fae461c5047710edd
sha256:0ad4703aea6930d5f666343ae5d844f8cc9d70bbd9c7ca5fd6ffb9b2ea2b3a67
cgr.dev/chainguard/minio@sha256:a983f12acfd924339915814eac52147034055aaf58d3f1374f1f51dd4a1bc8e9
cgr.dev/chainguard/minio-client@sha256:58b0008d2ad5b459cd384453030c8348b4002f592c3f85bb32e71f5e20b6538d
minio version RELEASE.2026-12-21T00-09-29Z (commit-id=5202b624ab7ae8aea72f1eb8ec60040f5a176ab4)
writer read canary, deletion denied
reader read canary, deletion denied
usr/lib/ark/ark-server: OK
usr/lib/ark/restic: OK
usr/lib/systemd/system/ark-engine-backup@.service: OK
usr/lib/systemd/system/ark-engine-backup.socket: OK
usr/lib/systemd/system/ark-engine-check@.service: OK
usr/lib/systemd/system/ark-engine-check.socket: OK
usr/lib/systemd/system/ark-engine-.service.d/isolation.conf: OK
usr/share/doc/ark/LICENSE: OK
usr/share/doc/ark/README.md: OK
usr/share/doc/ark/THIRD_PARTY_NOTICES.md: OK
0527dc1b250e40b4a1c4ac01c39de8c6680ff3e9773066e3172a062adf4dd13b  usr/lib/ark/ark-server
c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72  usr/lib/ark/restic
cf72627ff81aef345d0a9f3807eb80f1035e0f80fe2932d12d94efc02fd68104  /etc/os-release
Ubuntu 26.04.1 LTS
systemd 259 (259.9-0ubuntu0.1)
Linux 7.0.0-44-generic x86_64
restic 0.20.0 compiled with go1.27.4 on linux/amd64
=== RUN   TestProfiles
=== RUN   TestProfiles/engine-no-isolation
    profile_test.go:92: private PID namespace required
--- PASS: TestProfiles (0.10s)
    --- PASS: TestProfiles/engine-no-isolation (0.10s)
PASS
=== RUN   TestProfiles
=== RUN   TestProfiles/engine-full-profile
    profile_test.go:103: one root-only 8 MiB file, full snapshot ID found, check --read-data passed
=== RUN   TestProfiles/engine-other-ways-out
    isolation_test.go:69: direct IP, child TCP, DNS and UDP refused, NO_PROXY ignored, redirect and second lookup blocked
=== RUN   TestProfiles/engine-other-job
    isolation_test.go:153: concurrent check saw only its own PID, no source, staging marker or host credentials
=== RUN   TestProfiles/engine-proxy-ends
    isolation_test.go:190: proxy stopped after 2315512 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted
    isolation_test.go:225: missing key file, wrong password and retry timeout distinguished
--- PASS: TestProfiles (18.34s)
    --- PASS: TestProfiles/engine-full-profile (1.70s)
    --- PASS: TestProfiles/engine-other-ways-out (12.00s)
    --- PASS: TestProfiles/engine-other-job (1.71s)
    --- PASS: TestProfiles/engine-proxy-ends (0.61s)
    --- PASS: TestProfiles/engine-output-is-untrusted (2.31s)
PASS
recorder saw redirect request and zero forbidden TCP, DNS or UDP arrivals
=== RUN   TestProfiles
=== RUN   TestProfiles/engine-wrong-checksum
--- PASS: TestProfiles (0.05s)
    --- PASS: TestProfiles/engine-wrong-checksum (0.05s)
PASS
no credential or content markers in test output or journal
PASSED ubuntu
archlinux:base@sha256:2ae190ae22928877ca9c8c3b6f4843db3462597fea2c376958402e05715f731c
sha256:90cf388a53ac49aecc4b6acb11b19cfac2015e2ad782503d071ad73b72301c7e
cgr.dev/chainguard/minio@sha256:a983f12acfd924339915814eac52147034055aaf58d3f1374f1f51dd4a1bc8e9
cgr.dev/chainguard/minio-client@sha256:58b0008d2ad5b459cd384453030c8348b4002f592c3f85bb32e71f5e20b6538d
minio version RELEASE.2026-12-21T00-09-29Z (commit-id=5202b624ab7ae8aea72f1eb8ec60040f5a176ab4)
writer read canary, deletion denied
reader read canary, deletion denied
usr/lib/ark/ark-server: OK
usr/lib/ark/restic: OK
usr/lib/systemd/system/ark-engine-backup@.service: OK
usr/lib/systemd/system/ark-engine-backup.socket: OK
usr/lib/systemd/system/ark-engine-check@.service: OK
usr/lib/systemd/system/ark-engine-check.socket: OK
usr/lib/systemd/system/ark-engine-.service.d/isolation.conf: OK
usr/share/doc/ark/LICENSE: OK
usr/share/doc/ark/README.md: OK
usr/share/doc/ark/THIRD_PARTY_NOTICES.md: OK
0527dc1b250e40b4a1c4ac01c39de8c6680ff3e9773066e3172a062adf4dd13b  usr/lib/ark/ark-server
c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72  usr/lib/ark/restic
17de1d5e7325623f0ad4870eb860f4fe56b76a51c56cef52fa3ebd4a4a558642  /etc/os-release
Arch Linux
systemd 263 (263-1-arch)
Linux 7.0.0-44-generic x86_64
restic 0.20.0 compiled with go1.27.4 on linux/amd64
=== RUN   TestProfiles
=== RUN   TestProfiles/engine-no-isolation
    profile_test.go:92: private PID namespace required
--- PASS: TestProfiles (0.08s)
    --- PASS: TestProfiles/engine-no-isolation (0.08s)
PASS
=== RUN   TestProfiles
=== RUN   TestProfiles/engine-full-profile
    profile_test.go:103: one root-only 8 MiB file, full snapshot ID found, check --read-data passed
=== RUN   TestProfiles/engine-other-ways-out
    isolation_test.go:69: direct IP, child TCP, DNS and UDP refused, NO_PROXY ignored, redirect and second lookup blocked
=== RUN   TestProfiles/engine-other-job
    isolation_test.go:153: concurrent check saw only its own PID, no source, staging marker or host credentials
=== RUN   TestProfiles/engine-proxy-ends
    isolation_test.go:190: proxy stopped after 1068444 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted
    isolation_test.go:225: missing key file, wrong password and retry timeout distinguished
--- PASS: TestProfiles (18.79s)
    --- PASS: TestProfiles/engine-full-profile (2.05s)
    --- PASS: TestProfiles/engine-other-ways-out (12.00s)
    --- PASS: TestProfiles/engine-other-job (1.88s)
    --- PASS: TestProfiles/engine-proxy-ends (0.59s)
    --- PASS: TestProfiles/engine-output-is-untrusted (2.26s)
PASS
recorder saw redirect request and zero forbidden TCP, DNS or UDP arrivals
=== RUN   TestProfiles
=== RUN   TestProfiles/engine-wrong-checksum
--- PASS: TestProfiles (0.06s)
    --- PASS: TestProfiles/engine-wrong-checksum (0.06s)
PASS
no credential or content markers in test output or journal
PASSED arch
fedora:45@sha256:a7d72ba2745b100a3351087472e5ee7b2450af7cf331e7673007e3817612839c
sha256:95643b8851a618ca6b5d96e7593a67189ba61cfec2adc74898452a67379aa073
cgr.dev/chainguard/minio@sha256:a983f12acfd924339915814eac52147034055aaf58d3f1374f1f51dd4a1bc8e9
cgr.dev/chainguard/minio-client@sha256:58b0008d2ad5b459cd384453030c8348b4002f592c3f85bb32e71f5e20b6538d
minio version RELEASE.2026-12-21T00-09-29Z (commit-id=5202b624ab7ae8aea72f1eb8ec60040f5a176ab4)
writer read canary, deletion denied
reader read canary, deletion denied
usr/lib/ark/ark-server: OK
usr/lib/ark/restic: OK
usr/lib/systemd/system/ark-engine-backup@.service: OK
usr/lib/systemd/system/ark-engine-backup.socket: OK
usr/lib/systemd/system/ark-engine-check@.service: OK
usr/lib/systemd/system/ark-engine-check.socket: OK
usr/lib/systemd/system/ark-engine-.service.d/isolation.conf: OK
usr/share/doc/ark/LICENSE: OK
usr/share/doc/ark/README.md: OK
usr/share/doc/ark/THIRD_PARTY_NOTICES.md: OK
0527dc1b250e40b4a1c4ac01c39de8c6680ff3e9773066e3172a062adf4dd13b  usr/lib/ark/ark-server
c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72  usr/lib/ark/restic
001ecbaf59d613706b9f748b3d70eb1bd7f8923fa5a223172e99d41038b4e49e  /etc/os-release
Fedora Linux 45 (Container Image)
systemd 262 (262.2-1.fc45)
Linux 7.0.0-44-generic x86_64
restic 0.20.0 compiled with go1.27.4 on linux/amd64
=== RUN   TestProfiles
=== RUN   TestProfiles/engine-no-isolation
    profile_test.go:92: private PID namespace required
--- PASS: TestProfiles (0.07s)
    --- PASS: TestProfiles/engine-no-isolation (0.07s)
PASS
=== RUN   TestProfiles
=== RUN   TestProfiles/engine-full-profile
    profile_test.go:103: one root-only 8 MiB file, full snapshot ID found, check --read-data passed
=== RUN   TestProfiles/engine-other-ways-out
    isolation_test.go:69: direct IP, child TCP, DNS and UDP refused, NO_PROXY ignored, redirect and second lookup blocked
=== RUN   TestProfiles/engine-other-job
    isolation_test.go:153: concurrent check saw only its own PID, no source, staging marker or host credentials
=== RUN   TestProfiles/engine-proxy-ends
    isolation_test.go:190: proxy stopped after 1068230 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted
    isolation_test.go:225: missing key file, wrong password and retry timeout distinguished
--- PASS: TestProfiles (18.97s)
    --- PASS: TestProfiles/engine-full-profile (2.06s)
    --- PASS: TestProfiles/engine-other-ways-out (12.00s)
    --- PASS: TestProfiles/engine-other-job (1.89s)
    --- PASS: TestProfiles/engine-proxy-ends (0.64s)
    --- PASS: TestProfiles/engine-output-is-untrusted (2.38s)
PASS
recorder saw redirect request and zero forbidden TCP, DNS or UDP arrivals
=== RUN   TestProfiles
=== RUN   TestProfiles/engine-wrong-checksum
--- PASS: TestProfiles (0.06s)
    --- PASS: TestProfiles/engine-wrong-checksum (0.06s)
PASS
no credential or content markers in test output or journal
PASSED fedora
```
