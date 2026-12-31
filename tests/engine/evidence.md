# Isolated restic on Linux amd64

[Issue #26](https://github.com/LunarLabsLLC/Ark/issues/26) · [G4 and test ownership](../../docs/security/threat-model.md#g4-programs-that-ark-starts) · [Host contract](../../deploy/systemd/README.md) · [Independent review of 9495418](../../docs/design/reviews/fable-review-26.md)

**G4 is closed.** The packaged server refused backup and check. For the remaining cases, the drill replaced the socket handler with a separately built test executable. Only that executable supplies an approval for the local OS release and the pinned restic digest. It calls the production handler and engine. The archive contains no test executable.

Each machine used a fresh TLS MinIO repository initialized outside the engine. The writer and reader could both read a canary and neither could delete it. After testing one weakened configuration at a time, the drill removed the override and reloaded the packaged profiles. A non-root caller backed up one root-only 8 MiB file. Ark checked the full 64-digit snapshot ID against the repository. A reader-only `check --read-data --no-lock` returned a summary with zero errors. These are process results. No restore ran.

## Review findings and test coverage

| Finding | Change | Evidence |
| --- | --- | --- |
| 1. Journal access | Both units set `BindLogSockets=no` and allow only `AF_INET`. The inherited control socket stays open | `confined` requires four log paths to be absent and refuses Unix and IPv6 datagram sockets. `Ready` checks stream socket denials. Resetting `RestrictAddressFamilies` stops both jobs |
| 2. Shared users | Systemd allocates a dynamic user per connection with `arkb-%i` or `arkc-%i` | `engine-other-job` holds one job at its first connection and samples the live restic UIDs and arguments during the other. Backup/check, check/check and backup/backup each require two UIDs. The unit checks PID visibility, staging markers, fixture files, environment and write access |
| 3. Progress fills the output buffer | `RESTIC_PROGRESS_FPS=0.0001` puts the first periodic update at 10,000 seconds, beyond the 7,200-second limit. Ark ignores status records and retains the summary and the 4 MiB cap | `TestProgressAfterDeadline` checks the interval against the job limit. `TestArguments` checks the exact environment. `TestEngine/engine-output-is-untrusted` checks cancellation on excess output. The real backup and check require summaries |
| 4. Filter and isolation checks | Require seccomp mode 2 and the configured error on a zero-entry io_uring setup call. Check namespace and address-family restrictions and a read-only, no-exec device mount. Compare IPC namespace inodes over the local socket before sending credentials | `engine-no-isolation` tests both profiles outside the unit and with individual overrides for the syscall filter, socket families, devices, IPC, namespace restrictions, PID and network namespaces, 512 MiB staging, root and extra capabilities. Each override must return its expected refusal |
| 5. Incomplete drill | Exercise both transfer directions and both profiles’ error paths. Rewrite the 8 MiB source before the upload so deduplication cannot skip it. Search leftover files and narrow the recorder claim in G4 | `engine-proxy-ends` closes the listener after at least 1 MiB and before 8 MiB, requires proxy loss and waits for restic to exit. `engine-output-is-untrusted` distinguishes a missing local password file, a wrong password and a retry timeout with a bad storage secret. Marker and recorder checks follow below |
| Returned codes and password wording | Accept only known codes and profile-appropriate snapshot fields. `MissingKey` names the local password file | `TestJobResult` rejects unknown text and unexpected fields. Both error-path drills require the corresponding codes |
| Ineffective paths and io_uring | Remove the ineffective `InaccessiblePaths` entry. Deny io_uring setup, enter and register. Keep the denial of `open_by_handle_at` | Both normal profiles must pass the setup denial check. Clearing `SystemCallFilter` must return the filter-specific refusal |
| Server image | Include the engine package in the Docker context and build stage | The image build below compiles the control plane with the local engine package |

`engine-other-ways-out` checks a direct address, a redirect, a changed DNS answer on reconnect and invalid storage inputs. The child tries TCP, UDP, DNS and a name. The separate recorder must see the redirect and no forbidden arrivals on TCP 9000 or UDP 53 and 9000. `engine-wrong-checksum` substitutes a different executable between starts and requires both profiles to refuse it.

The runner samples restic arguments during concurrent jobs. The shell checks each test transcript and the machine journal before printing the transcript. At the end it searches regular files under `/var/lib/ark`, `/var/log`, `/run`, `/tmp`, `/var/tmp` and `/dev/shm` for the generated credentials, passwords and file-content marker. Source and credential fixtures are outside those directories. No job records are written to a database.

## Limits

- The independent review covers `9495418`. These fixes still need independent review. The release allowlist is empty. Platform approval still uses the hash of `/etc/os-release` on Linux amd64 with the restic digest. It does not bind the kernel or systemd version.
- The four privileged systemd containers share one kernel. No distribution-specific kernel, kernel built without namespaces, VM, SELinux, AppArmor or worker container was tested.
- The engine accepts Ceph but this drill used only MinIO. No production data or cloud bucket participated.
- Only the forbidden target records arrivals. The absence of a direct path to storage after proxy loss is inferred from network isolation. No capture ran at the storage address. The output test checks the interval without waiting two hours.
- The runtime checks detect the individual changes below. They do not attest every filter rule. The IPC comparison assumes the trusted caller is in the host IPC namespace. Result validation limits returned data without proving that a compromised supervisor reported a truthful outcome.

## Run on 2026-12-31 UTC

Tested source through `e83e972` in two disposable Boat sandboxes. The commands below exited with status 0. Output omits terminal colors, dependency and image download progress, and repetitive top-level Go test headers and footers from the machine drill.

| Distribution | systemd | Test groups passed | Weakened units refused per profile | Check bytes at proxy loss | Backup bytes at proxy loss |
| --- | ---: | ---: | ---: | ---: | ---: |
| Debian GNU/Linux 13 (trixie) | 257 | 7/7 | 10 | 1058117 | 1062479 |
| Ubuntu 26.04.1 LTS | 259 | 7/7 | 10 | 1056598 | 1129031 |
| Arch Linux | 263 | 7/7 | 10 | 1466766 | 1841085 |
| Fedora Linux 45 (Container Image) | 262 | 7/7 | 10 | 1073884 | 1162171 |

### Go checks

Start the integration services with `ARK_BOAT_BOX=ark-26-r38 scripts/boat.sh 'maid services-up'`. The suite reads the test database URL from the maidfile.

```sh
ARK_BOAT_BOX=ark-26-r38 scripts/boat.sh "$(cat <<'BOAT'
set -euo pipefail
date -u +%FT%TZ
go version
golangci-lint version
docker version --format 'Docker {{.Server.Version}}'
docker compose -f deploy/compose/docker-compose.test.yml exec -T postgres postgres --version
scripts/ci/scan-secrets.sh .
test -z "$(gofmt -l backend packages/contracts packages/engine scripts | tee /dev/stderr)"
go mod tidy -diff
golangci-lint run ./...
go vet ./...
go build ./...
go test -race -v -count=1 ./packages/engine ./backend/internal/platform/egress -run '^(TestEngine|TestArguments|TestProgressAfterDeadline|TestJobResult|TestExitCodes|TestJobProxy)$'
export ARK_TEST_DATABASE_URL="$(sed -n "s/^script = \"ARK_TEST_DATABASE_URL='\([^']*\)'.*/\1/p" maidfile)"
test -n "$ARK_TEST_DATABASE_URL"
go test -race -count=1 -timeout 10m ./...
go test -v -count=1 ./backend/internal/app -run '^TestA10Surface$/^phase-1-surface$|^TestA8Code$/^egress-only-one-client$'
BOAT
)"
```

```text
2026-12-31T07:03:19Z
go version go1.26.12 linux/amd64
golangci-lint has version 2.16.0 built with go1.27.4 from 4142a21e on 2026-12-09T12:11:09Z
Docker 29.7.0
postgres (PostgreSQL) 18.7 (Debian 18.7-1.pgdg13+5)
7:03AM INF scanned ~4014314 bytes (4.01 MB) in 307ms
7:03AM INF no leaks found
0 issues.
=== RUN   TestArguments
--- PASS: TestArguments (0.00s)
=== RUN   TestProgressAfterDeadline
--- PASS: TestProgressAfterDeadline (0.00s)
=== RUN   TestJobResult
--- PASS: TestJobResult (0.00s)
=== RUN   TestExitCodes
--- PASS: TestExitCodes (0.00s)
=== RUN   TestEngine
=== RUN   TestEngine/engine-no-isolation
=== RUN   TestEngine/engine-output-is-untrusted
--- PASS: TestEngine (0.00s)
    --- PASS: TestEngine/engine-no-isolation (0.00s)
    --- PASS: TestEngine/engine-output-is-untrusted (0.00s)
PASS
ok  	github.com/LunarLabsLLC/Ark/packages/engine	1.021s
=== RUN   TestJobProxy
=== PAUSE TestJobProxy
=== CONT  TestJobProxy
--- PASS: TestJobProxy (0.06s)
PASS
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/egress	1.076s
?   	github.com/LunarLabsLLC/Ark/backend/cmd/ark-server	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/access	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/apikeys	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/app	392.006s
?   	github.com/LunarLabsLLC/Ark/backend/internal/audit	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/authz	1.018s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/httpapi	1.553s
?   	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/account	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/contracttest	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/instance	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/organization	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router	1.155s
?   	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/signin	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport	1.038s
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/account	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/endings	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/identity/limits	7.091s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/identity/openid	3.104s
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/passkeys	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/passkeys/passkeytest	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/identity/password	6.280s
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/providers	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/sessions	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/identity/twostep	1.058s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/config	2.587s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/database	6.059s
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/database/databasetest	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/egress	4.086s
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/fault	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/paging	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/problem	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/ratelimit	2.242s
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/sealing	1.031s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/secret	1.030s
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/telemetry	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/token	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/validate	1.027s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/runner	1.026s
?   	github.com/LunarLabsLLC/Ark/backend/internal/storages	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket	1.026s
?   	github.com/LunarLabsLLC/Ark/backend/internal/storages/credential	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/storages/operator	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/storages/probe	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/storages/s3	1.013s
?   	github.com/LunarLabsLLC/Ark/backend/internal/storages/s3/s3test	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/tenancy	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/webapp	1.033s
?   	github.com/LunarLabsLLC/Ark/packages/contracts	[no test files]
ok  	github.com/LunarLabsLLC/Ark/packages/engine	1.017s
ok  	github.com/LunarLabsLLC/Ark/scripts/ci	1.083s
=== RUN   TestA10Surface
=== RUN   TestA10Surface/phase-1-surface
=== PAUSE TestA10Surface/phase-1-surface
=== CONT  TestA10Surface/phase-1-surface
--- PASS: TestA10Surface (0.00s)
    --- PASS: TestA10Surface/phase-1-surface (4.07s)
=== RUN   TestA8Code
=== RUN   TestA8Code/egress-only-one-client
=== PAUSE TestA8Code/egress-only-one-client
=== CONT  TestA8Code/egress-only-one-client
--- PASS: TestA8Code (0.00s)
    --- PASS: TestA8Code/egress-only-one-client (0.40s)
PASS
ok  	github.com/LunarLabsLLC/Ark/backend/internal/app	4.490s
```

### Control plane image

```sh
ARK_BOAT_BOX=ark-26-r38 scripts/boat.sh "$(cat <<'BOAT'
set -euo pipefail
maid services-down >"$HOME/services-down.log" 2>&1
date -u +%FT%TZ
docker build --quiet --file deploy/docker/Dockerfile --tag ark-server:ci .
docker image inspect --format '{{.Id}} {{.Os}}/{{.Architecture}}' ark-server:ci
BOAT
)"
```

```text
2026-12-31T07:12:04Z
sha256:0520ce16e17a2df3eb5143799b0d094f51e4f3b6cee30518bcac209d01d51217
sha256:0520ce16e17a2df3eb5143799b0d094f51e4f3b6cee30518bcac209d01d51217 linux/amd64
```

### Release archive and systemd machines

The [pinned download](../recovery/restic.sha256) for `restic_0.20.0_linux_amd64.bz2` has SHA-256 `0ccd9fa7885074a24603b051e01bf9bd8b5e45d6a1791e9d9887e9e9372107f7`. The output includes the unpacked binary, archive, server, test binary, units, image digests and OS release files. The archive is unsigned and unpublished.

```sh
ARK_BOAT_BOX=ark-26-drill-r38 scripts/boat.sh "$(cat <<'BOAT'
set -euo pipefail
bash tests/engine/run.sh debian ubuntu arch fedora
BOAT
)"
```

```text
2026-12-31T07:07:08Z
go version go1.26.12 linux/amd64
Docker 29.7.0
restic_0.20.0_linux_amd64.bz2: OK
dist/engine.I1EnwdaV/usr/lib/ark/restic: OK
ark-linux-amd64.tar.gz: OK
d554dc9532f6f6c8bfaad100ec1b0b16207758ead579838cad16f37566425b43  ark-linux-amd64.tar.gz
5dccf232ecebb00aa66abe0e79a190f85e3fd24cab443bab16787ebdc04027be  dist/engine-test
f417d080c85ce3df46a095bbf40076616a964dc9533ec9d977d73ac9759b9fd0  deploy/systemd/ark-engine-backup@.service
aad3bf7499df95319bad41a3681a154fc8bcfbd374b76fdecb1195af90d74f46  deploy/systemd/ark-engine-check@.service
f336f5e73bdf8a4dda69a2b6e0f6a5170aef7194ec5ca0155d46946bda34b1a7  deploy/systemd/ark-engine-backup.socket
00ee22880098a11d58f25d4a0be6e09ec2864be207e541dc25cff556e287ff28  deploy/systemd/ark-engine-check.socket
847be5bb648cdf517bc6d49f15da66de159293499b1994224e4660324a15f86c  deploy/systemd/ark-engine-.service.d/isolation.conf
debian:13@sha256:db311a288aef4e4e0a3c2c1de9a948150774c7a16ac449fc117c899faff8902c
sha256:2a1b463256a083007451835c7b659dc78142145220912d3e46dd42b854acf65a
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
ff9b21734a488e470406ed9cc8e9afa327cc9ad46d6e18e324f1a4dcb4fe89c9  usr/lib/ark/ark-server
c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72  usr/lib/ark/restic
dc9c3051d3ba0ff2fd430e1698fa4e223e4a20625fbc200975cb5c3ed56dff79  /etc/os-release
Debian GNU/Linux 13 (trixie)
systemd 257 (257.13-1~deb13u1)
Linux 7.0.0-44-generic x86_64
restic 0.20.0 compiled with go1.27.4 on linux/amd64
=== RUN   TestProfiles/engine-no-isolation
    profile_test.go:94: private PID namespace required
    --- PASS: TestProfiles/engine-no-isolation (0.18s)
=== RUN   TestProfiles/engine-no-isolation/SystemCallFilter
    profile_test.go:134: backup and check refused: job syscall filter required
    --- PASS: TestProfiles/engine-no-isolation/SystemCallFilter (0.14s)
=== RUN   TestProfiles/engine-no-isolation/RestrictAddressFamilies
    profile_test.go:134: backup and check refused: IPv4-only socket filter required
    --- PASS: TestProfiles/engine-no-isolation/RestrictAddressFamilies (0.22s)
=== RUN   TestProfiles/engine-no-isolation/PrivateDevices
    profile_test.go:134: backup and check refused: private devices required
    --- PASS: TestProfiles/engine-no-isolation/PrivateDevices (0.13s)
=== RUN   TestProfiles/engine-no-isolation/PrivateIPC
    profile_test.go:134: backup and check refused: private IPC namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivateIPC (0.17s)
=== RUN   TestProfiles/engine-no-isolation/RestrictNamespaces
    profile_test.go:134: backup and check refused: namespace restrictions required
    --- PASS: TestProfiles/engine-no-isolation/RestrictNamespaces (0.16s)
=== RUN   TestProfiles/engine-no-isolation/PrivatePIDs
    profile_test.go:134: backup and check refused: private PID namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivatePIDs (0.14s)
=== RUN   TestProfiles/engine-no-isolation/PrivateNetwork
    profile_test.go:134: backup and check refused: private network namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivateNetwork (0.12s)
=== RUN   TestProfiles/engine-no-isolation/TemporaryFileSystem
    profile_test.go:134: backup and check refused: private mount namespace with bounded staging required
    --- PASS: TestProfiles/engine-no-isolation/TemporaryFileSystem (0.12s)
=== RUN   TestProfiles/engine-no-isolation/User
    profile_test.go:134: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/User (0.15s)
=== RUN   TestProfiles/engine-no-isolation/CapabilityBoundingSet
    profile_test.go:134: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/CapabilityBoundingSet (0.13s)
=== RUN   TestProfiles/engine-full-profile
    profile_test.go:105: one root-only 8 MiB file, full snapshot ID found, check --read-data passed
=== RUN   TestProfiles/engine-other-ways-out
    isolation_test.go:69: direct IP, child TCP, DNS and UDP refused, NO_PROXY ignored, redirect and second lookup blocked
=== RUN   TestProfiles/engine-other-job
=== RUN   TestProfiles/engine-other-job/backup-check
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
=== RUN   TestProfiles/engine-other-job/check-check
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
=== RUN   TestProfiles/engine-other-job/backup-backup
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
    --- PASS: TestProfiles/engine-full-profile (2.39s)
    --- PASS: TestProfiles/engine-other-ways-out (12.00s)
    --- PASS: TestProfiles/engine-other-job (6.95s)
        --- PASS: TestProfiles/engine-other-job/backup-check (2.29s)
        --- PASS: TestProfiles/engine-other-job/check-check (1.43s)
        --- PASS: TestProfiles/engine-other-job/backup-backup (3.22s)
=== RUN   TestProfiles/engine-proxy-ends/check
    isolation_test.go:207: proxy stopped after 1058117 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted/check
    isolation_test.go:242: missing local password file, wrong password and retry timeout distinguished
=== RUN   TestProfiles/engine-proxy-ends/backup
    isolation_test.go:207: proxy stopped after 1062479 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted/backup
    isolation_test.go:242: missing local password file, wrong password and retry timeout distinguished
    --- PASS: TestProfiles/engine-proxy-ends/check (0.80s)
    --- PASS: TestProfiles/engine-output-is-untrusted/check (2.43s)
    --- PASS: TestProfiles/engine-proxy-ends/backup (1.38s)
    --- PASS: TestProfiles/engine-output-is-untrusted/backup (2.78s)
recorder saw redirect request and zero forbidden TCP, DNS or UDP arrivals
=== RUN   TestProfiles/engine-wrong-checksum
    --- PASS: TestProfiles/engine-wrong-checksum (0.25s)
no credential or content markers in test output, journal or leftover files
PASSED debian
ubuntu:26.04@sha256:a8417def3fc37c2d8cf513fe69ef871d415a45a27847779fae461c5047710edd
sha256:bbc8e452fe0e21da281442aedc63c0693fa67c7e9303dfa4cd0c02a7d44da057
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
ff9b21734a488e470406ed9cc8e9afa327cc9ad46d6e18e324f1a4dcb4fe89c9  usr/lib/ark/ark-server
c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72  usr/lib/ark/restic
cf72627ff81aef345d0a9f3807eb80f1035e0f80fe2932d12d94efc02fd68104  /etc/os-release
Ubuntu 26.04.1 LTS
systemd 259 (259.9-0ubuntu0.1)
Linux 7.0.0-44-generic x86_64
restic 0.20.0 compiled with go1.27.4 on linux/amd64
=== RUN   TestProfiles/engine-no-isolation
    profile_test.go:94: private PID namespace required
    --- PASS: TestProfiles/engine-no-isolation (0.21s)
=== RUN   TestProfiles/engine-no-isolation/SystemCallFilter
    profile_test.go:134: backup and check refused: job syscall filter required
    --- PASS: TestProfiles/engine-no-isolation/SystemCallFilter (0.15s)
=== RUN   TestProfiles/engine-no-isolation/RestrictAddressFamilies
    profile_test.go:134: backup and check refused: IPv4-only socket filter required
    --- PASS: TestProfiles/engine-no-isolation/RestrictAddressFamilies (0.15s)
=== RUN   TestProfiles/engine-no-isolation/PrivateDevices
    profile_test.go:134: backup and check refused: private devices required
    --- PASS: TestProfiles/engine-no-isolation/PrivateDevices (0.17s)
=== RUN   TestProfiles/engine-no-isolation/PrivateIPC
    profile_test.go:134: backup and check refused: private IPC namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivateIPC (0.16s)
=== RUN   TestProfiles/engine-no-isolation/RestrictNamespaces
    profile_test.go:134: backup and check refused: namespace restrictions required
    --- PASS: TestProfiles/engine-no-isolation/RestrictNamespaces (0.17s)
=== RUN   TestProfiles/engine-no-isolation/PrivatePIDs
    profile_test.go:134: backup and check refused: private PID namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivatePIDs (0.11s)
=== RUN   TestProfiles/engine-no-isolation/PrivateNetwork
    profile_test.go:134: backup and check refused: private network namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivateNetwork (0.13s)
=== RUN   TestProfiles/engine-no-isolation/TemporaryFileSystem
    profile_test.go:134: backup and check refused: private mount namespace with bounded staging required
    --- PASS: TestProfiles/engine-no-isolation/TemporaryFileSystem (0.13s)
=== RUN   TestProfiles/engine-no-isolation/User
    profile_test.go:134: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/User (0.10s)
=== RUN   TestProfiles/engine-no-isolation/CapabilityBoundingSet
    profile_test.go:134: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/CapabilityBoundingSet (0.13s)
=== RUN   TestProfiles/engine-full-profile
    profile_test.go:105: one root-only 8 MiB file, full snapshot ID found, check --read-data passed
=== RUN   TestProfiles/engine-other-ways-out
    isolation_test.go:69: direct IP, child TCP, DNS and UDP refused, NO_PROXY ignored, redirect and second lookup blocked
=== RUN   TestProfiles/engine-other-job
=== RUN   TestProfiles/engine-other-job/backup-check
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
=== RUN   TestProfiles/engine-other-job/check-check
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
=== RUN   TestProfiles/engine-other-job/backup-backup
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
    --- PASS: TestProfiles/engine-full-profile (2.39s)
    --- PASS: TestProfiles/engine-other-ways-out (12.01s)
    --- PASS: TestProfiles/engine-other-job (6.34s)
        --- PASS: TestProfiles/engine-other-job/backup-check (2.17s)
        --- PASS: TestProfiles/engine-other-job/check-check (1.49s)
        --- PASS: TestProfiles/engine-other-job/backup-backup (2.68s)
=== RUN   TestProfiles/engine-proxy-ends/check
    isolation_test.go:207: proxy stopped after 1056598 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted/check
    isolation_test.go:242: missing local password file, wrong password and retry timeout distinguished
=== RUN   TestProfiles/engine-proxy-ends/backup
    isolation_test.go:207: proxy stopped after 1129031 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted/backup
    isolation_test.go:242: missing local password file, wrong password and retry timeout distinguished
    --- PASS: TestProfiles/engine-proxy-ends/check (0.68s)
    --- PASS: TestProfiles/engine-output-is-untrusted/check (2.38s)
    --- PASS: TestProfiles/engine-proxy-ends/backup (1.26s)
    --- PASS: TestProfiles/engine-output-is-untrusted/backup (2.47s)
recorder saw redirect request and zero forbidden TCP, DNS or UDP arrivals
=== RUN   TestProfiles/engine-wrong-checksum
    --- PASS: TestProfiles/engine-wrong-checksum (0.23s)
no credential or content markers in test output, journal or leftover files
PASSED ubuntu
archlinux:base@sha256:2ae190ae22928877ca9c8c3b6f4843db3462597fea2c376958402e05715f731c
sha256:298750dd32ca12a8a7bb492027802e50a4367686b25c88e2e156fd8f0edcefca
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
ff9b21734a488e470406ed9cc8e9afa327cc9ad46d6e18e324f1a4dcb4fe89c9  usr/lib/ark/ark-server
c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72  usr/lib/ark/restic
17de1d5e7325623f0ad4870eb860f4fe56b76a51c56cef52fa3ebd4a4a558642  /etc/os-release
Arch Linux
systemd 263 (263-1-arch)
Linux 7.0.0-44-generic x86_64
restic 0.20.0 compiled with go1.27.4 on linux/amd64
=== RUN   TestProfiles/engine-no-isolation
    profile_test.go:94: private PID namespace required
    --- PASS: TestProfiles/engine-no-isolation (0.25s)
=== RUN   TestProfiles/engine-no-isolation/SystemCallFilter
    profile_test.go:134: backup and check refused: job syscall filter required
    --- PASS: TestProfiles/engine-no-isolation/SystemCallFilter (0.31s)
=== RUN   TestProfiles/engine-no-isolation/RestrictAddressFamilies
    profile_test.go:134: backup and check refused: IPv4-only socket filter required
    --- PASS: TestProfiles/engine-no-isolation/RestrictAddressFamilies (0.26s)
=== RUN   TestProfiles/engine-no-isolation/PrivateDevices
    profile_test.go:134: backup and check refused: private devices required
    --- PASS: TestProfiles/engine-no-isolation/PrivateDevices (0.30s)
=== RUN   TestProfiles/engine-no-isolation/PrivateIPC
    profile_test.go:134: backup and check refused: private IPC namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivateIPC (0.26s)
=== RUN   TestProfiles/engine-no-isolation/RestrictNamespaces
    profile_test.go:134: backup and check refused: namespace restrictions required
    --- PASS: TestProfiles/engine-no-isolation/RestrictNamespaces (0.19s)
=== RUN   TestProfiles/engine-no-isolation/PrivatePIDs
    profile_test.go:134: backup and check refused: private PID namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivatePIDs (0.21s)
=== RUN   TestProfiles/engine-no-isolation/PrivateNetwork
    profile_test.go:134: backup and check refused: private network namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivateNetwork (0.20s)
=== RUN   TestProfiles/engine-no-isolation/TemporaryFileSystem
    profile_test.go:134: backup and check refused: private mount namespace with bounded staging required
    --- PASS: TestProfiles/engine-no-isolation/TemporaryFileSystem (0.19s)
=== RUN   TestProfiles/engine-no-isolation/User
    profile_test.go:134: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/User (0.15s)
=== RUN   TestProfiles/engine-no-isolation/CapabilityBoundingSet
    profile_test.go:134: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/CapabilityBoundingSet (0.18s)
=== RUN   TestProfiles/engine-full-profile
    profile_test.go:105: one root-only 8 MiB file, full snapshot ID found, check --read-data passed
=== RUN   TestProfiles/engine-other-ways-out
    isolation_test.go:69: direct IP, child TCP, DNS and UDP refused, NO_PROXY ignored, redirect and second lookup blocked
=== RUN   TestProfiles/engine-other-job
=== RUN   TestProfiles/engine-other-job/backup-check
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
=== RUN   TestProfiles/engine-other-job/check-check
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
=== RUN   TestProfiles/engine-other-job/backup-backup
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
    --- PASS: TestProfiles/engine-full-profile (3.54s)
    --- PASS: TestProfiles/engine-other-ways-out (12.01s)
    --- PASS: TestProfiles/engine-other-job (8.81s)
        --- PASS: TestProfiles/engine-other-job/backup-check (2.95s)
        --- PASS: TestProfiles/engine-other-job/check-check (2.02s)
        --- PASS: TestProfiles/engine-other-job/backup-backup (3.84s)
=== RUN   TestProfiles/engine-proxy-ends/check
    isolation_test.go:207: proxy stopped after 1466766 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted/check
    isolation_test.go:242: missing local password file, wrong password and retry timeout distinguished
=== RUN   TestProfiles/engine-proxy-ends/backup
    isolation_test.go:207: proxy stopped after 1841085 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted/backup
    isolation_test.go:242: missing local password file, wrong password and retry timeout distinguished
    --- PASS: TestProfiles/engine-proxy-ends/check (0.95s)
    --- PASS: TestProfiles/engine-output-is-untrusted/check (2.79s)
    --- PASS: TestProfiles/engine-proxy-ends/backup (1.69s)
    --- PASS: TestProfiles/engine-output-is-untrusted/backup (2.71s)
recorder saw redirect request and zero forbidden TCP, DNS or UDP arrivals
=== RUN   TestProfiles/engine-wrong-checksum
    --- PASS: TestProfiles/engine-wrong-checksum (0.24s)
no credential or content markers in test output, journal or leftover files
PASSED arch
fedora:45@sha256:a7d72ba2745b100a3351087472e5ee7b2450af7cf331e7673007e3817612839c
sha256:6c70ea5669aa525e27beaabe42b582bfb9fa9151eadab3d06bb5ee7d16834ee8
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
ff9b21734a488e470406ed9cc8e9afa327cc9ad46d6e18e324f1a4dcb4fe89c9  usr/lib/ark/ark-server
c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72  usr/lib/ark/restic
001ecbaf59d613706b9f748b3d70eb1bd7f8923fa5a223172e99d41038b4e49e  /etc/os-release
Fedora Linux 45 (Container Image)
systemd 262 (262.2-1.fc45)
Linux 7.0.0-44-generic x86_64
restic 0.20.0 compiled with go1.27.4 on linux/amd64
=== RUN   TestProfiles/engine-no-isolation
    profile_test.go:94: private PID namespace required
    --- PASS: TestProfiles/engine-no-isolation (0.18s)
=== RUN   TestProfiles/engine-no-isolation/SystemCallFilter
    profile_test.go:134: backup and check refused: job syscall filter required
    --- PASS: TestProfiles/engine-no-isolation/SystemCallFilter (0.13s)
=== RUN   TestProfiles/engine-no-isolation/RestrictAddressFamilies
    profile_test.go:134: backup and check refused: IPv4-only socket filter required
    --- PASS: TestProfiles/engine-no-isolation/RestrictAddressFamilies (0.13s)
=== RUN   TestProfiles/engine-no-isolation/PrivateDevices
    profile_test.go:134: backup and check refused: private devices required
    --- PASS: TestProfiles/engine-no-isolation/PrivateDevices (0.13s)
=== RUN   TestProfiles/engine-no-isolation/PrivateIPC
    profile_test.go:134: backup and check refused: private IPC namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivateIPC (0.16s)
=== RUN   TestProfiles/engine-no-isolation/RestrictNamespaces
    profile_test.go:134: backup and check refused: namespace restrictions required
    --- PASS: TestProfiles/engine-no-isolation/RestrictNamespaces (0.12s)
=== RUN   TestProfiles/engine-no-isolation/PrivatePIDs
    profile_test.go:134: backup and check refused: private PID namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivatePIDs (0.11s)
=== RUN   TestProfiles/engine-no-isolation/PrivateNetwork
    profile_test.go:134: backup and check refused: private network namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivateNetwork (0.14s)
=== RUN   TestProfiles/engine-no-isolation/TemporaryFileSystem
    profile_test.go:134: backup and check refused: private mount namespace with bounded staging required
    --- PASS: TestProfiles/engine-no-isolation/TemporaryFileSystem (0.13s)
=== RUN   TestProfiles/engine-no-isolation/User
    profile_test.go:134: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/User (0.17s)
=== RUN   TestProfiles/engine-no-isolation/CapabilityBoundingSet
    profile_test.go:134: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/CapabilityBoundingSet (0.20s)
=== RUN   TestProfiles/engine-full-profile
    profile_test.go:105: one root-only 8 MiB file, full snapshot ID found, check --read-data passed
=== RUN   TestProfiles/engine-other-ways-out
    isolation_test.go:69: direct IP, child TCP, DNS and UDP refused, NO_PROXY ignored, redirect and second lookup blocked
=== RUN   TestProfiles/engine-other-job
=== RUN   TestProfiles/engine-other-job/backup-check
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
=== RUN   TestProfiles/engine-other-job/check-check
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
=== RUN   TestProfiles/engine-other-job/backup-backup
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
    --- PASS: TestProfiles/engine-full-profile (3.06s)
    --- PASS: TestProfiles/engine-other-ways-out (12.01s)
    --- PASS: TestProfiles/engine-other-job (8.40s)
        --- PASS: TestProfiles/engine-other-job/backup-check (3.38s)
        --- PASS: TestProfiles/engine-other-job/check-check (1.74s)
        --- PASS: TestProfiles/engine-other-job/backup-backup (3.27s)
=== RUN   TestProfiles/engine-proxy-ends/check
    isolation_test.go:207: proxy stopped after 1073884 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted/check
    isolation_test.go:242: missing local password file, wrong password and retry timeout distinguished
=== RUN   TestProfiles/engine-proxy-ends/backup
    isolation_test.go:207: proxy stopped after 1162171 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted/backup
    isolation_test.go:242: missing local password file, wrong password and retry timeout distinguished
    --- PASS: TestProfiles/engine-proxy-ends/check (0.77s)
    --- PASS: TestProfiles/engine-output-is-untrusted/check (2.43s)
    --- PASS: TestProfiles/engine-proxy-ends/backup (1.21s)
    --- PASS: TestProfiles/engine-output-is-untrusted/backup (2.57s)
recorder saw redirect request and zero forbidden TCP, DNS or UDP arrivals
=== RUN   TestProfiles/engine-wrong-checksum
    --- PASS: TestProfiles/engine-wrong-checksum (0.21s)
no credential or content markers in test output, journal or leftover files
PASSED fedora
```
