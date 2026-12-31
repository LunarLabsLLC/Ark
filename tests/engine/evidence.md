# Isolated restic on Linux amd64

[Issue #26](https://github.com/LunarLabsLLC/Ark/issues/26) · [G4 and test ownership](../../docs/security/threat-model.md#g4-programs-that-ark-starts) · [Host contract](../../deploy/systemd/README.md) · [Independent review and re-check](../../docs/design/reviews/fable-review-26.md)

**G4 is closed.** The packaged server refused backup and check. For the remaining cases, the drill replaced the socket handler with a separately built test executable. Only that executable supplies an approval for the local OS release and the pinned restic digest. It calls the production handler and engine. The archive contains no test executable.

Each machine used a fresh TLS MinIO repository initialized outside the engine. The writer and reader could both read a canary and neither could delete it. After testing one weakened configuration at a time, the drill removed the override and reloaded the packaged profiles. A non-root caller backed up one root-only 8 MiB file. Ark checked the full 64-digit snapshot ID against the repository. A reader-only `check --read-data --no-lock` returned a summary with zero errors. These are process results. No restore ran.

## Third unit for #28

[Issue #28](https://github.com/LunarLabsLLC/Ark/issues/28) adds `ark-engine-create`, which makes one repository with a daily and a recovery password. The drill ran again on all four distributions with all three units, because the shared handler, the archive and the test executable changed. **G4 stays closed,** and the packaged server refused all three operations.

Run 2026-12-31T14:08:43Z in one disposable Boat sandbox with `ARK_ENGINE_ARCH_COLLECTOR=1 bash tests/engine/run.sh`. It ended with exit status 0 and put the sandbox's `core_pattern` back.

| Distribution | systemd | Unit overrides refused by all three | Socket patterns refused by all three | `engine-create` | `engine-create-interrupted` | Pairs of `engine-other-job` |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Debian GNU/Linux 13 (trixie) | 257 | 17 | — | 10.21 s | 2.46 s | 5 |
| Ubuntu 26.04.1 LTS | 259 | 17 | — | 8.64 s | 2.34 s | 5 |
| Arch Linux | 263 | 17 | 2 | 8.78 s | 1.68 s | 5 |
| Fedora Linux 45 (Container Image) | 262 | 17 | — | 10.34 s | 2.43 s | 5 |

| Test | What it showed for the third unit |
| --- | --- |
| `engine-create` | One creation returned the ID of the repository and of its two key files. The check unit then opened it with the daily password and with the recovery password. A second creation at the same place, with other passwords, failed, and the first repository still opened |
| `engine-create-interrupted` | The caller cancelled at the second connection to the storage. The result was "canceled" and no restic process was left |
| `engine-other-job` | A creation beside another creation, and beside a backup, ran as two users. No password of either was in a command line |
| `engine-output-is-untrusted/create` | A wrong storage secret ended the creation at once, without the ID of a repository |
| `engine-no-isolation`, `engine-wrong-checksum`, `engine-output-is-untrusted/crash` | The same refusals and signals as for the other two units |

The maintenance identity had the policy that Ark prints for `drill/made/`, and could not read outside of it. The markers searched for in the output, the journal and leftover files also had every password that a creation used.

```text
29cd2c5bf301624bfd03ce68edf283562abfa595f4793eca9c9784fc72052780  ark-linux-amd64.tar.gz
37f042a333af1bff47178aedec093ef12cd776e99728742375135ae9a6c9a681  dist/engine-test
e03cc7d95a744397edf126bcfba43f06667ee367f806d38b253e26d073e804a8  deploy/systemd/ark-engine-create@.service
fe40f9b36589b845dadbe1c856c2fa80d8b9b304cb42577135f522ea2c0976a0  deploy/systemd/ark-engine-create.socket
7a33e3f6dcffdcd8ffe23450a4e31c12a17da6da5dfe9cd840bc07a700b18039  deploy/systemd/ark-engine-.service.d/isolation.conf
a1af940424a2ce5665be57ca635afcaba5ba8702d62a2dfa8aa1dc057f328d3f  usr/lib/ark/ark-server
c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72  usr/lib/ark/restic
```

**Not shown:** a creation at a storage other than MinIO, which is [`kit-cold-restore`](../recovery/evidence/kit), and an independent review of this unit.

## Second re-check of d8bdb16

| Finding | Change | Regression check |
| --- | --- | --- |
| N5. Socket crash collectors | `Ready` returns `NoCore` on a read error, an empty read or a leading `@` in `/proc/sys/kernel/core_pattern`. The handler checks before accepting credentials and the engine checks again before starting restic | `engine-no-isolation/InaccessiblePaths` masks the setting in both profiles. On Arch, `engine-no-isolation/core_pattern` requires the same refusal for both `@` and `@@`. The pipe control and protected children run next |
| N6. Crash records | Deny `memfd_create` in both units to prevent job-chosen memfd names in executable paths. A job can still choose a different process name for each crash | The drill checks both loaded filters. A child calling `memfd_create` must receive `SIGSYS` with the core flag clear. `engine-full-profile` then requires a real backup and full read check |

## Re-check of 187f58a

| Finding | Change | Regression check |
| --- | --- | --- |
| N1. Crash reports | Set both core limits to one byte. Require `EPERM` on `prlimit64` and `setrlimit`. Before credentials arrive, `Ready` reads both limits, tries to lower the soft limit with `prlimit64` and probes the legacy call with a null pointer | `engine-no-isolation` resets the limit and removes each denial separately. `engine-output-is-untrusted/crash` checks the signal and clear core flag for three marked children per profile. See the Arch control below |
| N2. Filter coverage | Require `EACCES` for both `open_by_handle_at` and `io_uring_setup`, check the netlink socket denial and require a UID in [systemd's dynamic range](https://man7.org/linux/man-pages/man5/systemd.exec.5.html) of 61184–65519 | Both profiles refuse removal of the handle rule alone, addition of netlink and a static `nobody` user. The drill checks `SystemCallArchitectures=native`, `DynamicUser=yes` and the per-instance user names with `systemctl show`. Concurrent jobs must have different UIDs |
| N3. Persistent user keys | Deny `@keyring` in the shared filter | The drill checks that both loaded units deny `add_key`, `keyctl` and `request_key`. The filter must kill the child calling `keyctl` with `SIGSYS` |
| N4. Large stderr | Leave stderr unset so [Go sends it to the null device](https://pkg.go.dev/os/exec#Cmd) independently of the 4 MiB stdout limit | `TestLargeStderr` writes 5 MiB to stderr, prints a summary and exits 3. The result must retain the partial backup and its byte count. `TestEngine/engine-output-is-untrusted` still requires cancellation on excess stdout |

**Why one byte?** [Piped core dumps](https://man7.org/linux/man-pages/man5/core.5.html) ignore the usual size limit. [Linux 7.0](https://github.com/torvalds/linux/blob/v7.0/fs/coredump.c#L979-L996) treats exactly one byte as a recursion guard and stops before invoking a pipe collector. This is why lowering the limit to zero must also fail. The [socket path](https://github.com/torvalds/linux/blob/v7.0/fs/coredump.c#L722-L729) sets the limit to infinity. The host must keep a file or pipe pattern throughout the job.

The [Arch collector check](collector.sh) temporarily changes the **sandbox kernel's** `core_pattern`. Use `ARK_ENGINE_ARCH_COLLECTOR=1` only in a dedicated disposable sandbox. The forwarder maps the crashing PID into the Arch machine and runs its own `systemd-coredump`. A control process outside the job must put its harmless environment marker in the exported journal. The test clears the invocation flag before starting the protected children. Neither a filter kill nor an abort may set it. The exit trap restores the old pattern.

## Original review findings and test coverage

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

The runner samples restic arguments during concurrent jobs. The shell syncs the journal and checks each test transcript and the full `journalctl -b -o export` output, including binary fields, before printing the transcript. At the end it searches regular files under `/var/lib/ark`, `/var/log`, `/run`, `/tmp`, `/var/tmp` and `/dev/shm` for generated credentials, passwords, the file-content marker and the crash children's synthetic storage secret. Source and credential fixtures are outside those directories. No job records are written to a database.

## Limits

- The independent reviews cover `9495418`, `187f58a`, `d8bdb16` and `1e58c17`. The last one found nothing that must be fixed. The release allowlist is empty. Platform approval still uses the hash of `/etc/os-release` on Linux amd64 with the restic digest. It does not bind the kernel or systemd version.
- Only Arch used the controlled pipe collector. The socket cases test refusal without a listening collector. All four machines check child wait status and the exported journal. Each kernel or audit crash record can carry up to 15 bytes of job-chosen process name, and a segfault record also a file name of up to 255 bytes and 64 bytes of job memory. Repeated records can disclose more.
- The four privileged systemd containers share one kernel. No distribution-specific kernel, kernel built without namespaces, VM, SELinux, AppArmor or worker container was tested.
- The engine accepts Ceph but this drill used only MinIO. No production data or cloud bucket participated.
- Only the forbidden target records arrivals. The absence of a direct path to storage after proxy loss is inferred from network isolation. No capture ran at the storage address. The output test checks the interval without waiting two hours.
- The runtime checks detect the individual changes below. They cannot attest every filter rule, the native architecture setting or whether an in-range UID is statically allocated. The IPC comparison assumes the trusted caller is in the host IPC namespace. Result validation limits returned data without proving that a compromised supervisor reported a truthful outcome.

## Run on 2026-12-31 UTC

Two disposable Boat sandboxes ran the Go sources and drill from `8dd66da`. The commands below exited with status 0. Output omits terminal colors, download progress, scanner diagnostics and repetitive top-level Go test headers and footers from the machine drill.

| Distribution | systemd | Test groups passed | Unit overrides refused per profile | Socket patterns refused per profile | Check bytes at proxy loss | Backup bytes at proxy loss |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Debian GNU/Linux 13 (trixie) | 257 | 7/7 | 17 | — | 3338534 | 1050556 |
| Ubuntu 26.04.1 LTS | 259 | 7/7 | 17 | — | 1058365 | 1052417 |
| Arch Linux | 263 | 7/7 | 17 | 2 | 1056512 | 1178601 |
| Fedora Linux 45 (Container Image) | 262 | 7/7 | 17 | — | 1205696 | 1184551 |

On Arch, both profiles refused each socket pattern. With the pipe pattern, the collector recorded the control crash and received none of the six protected crashes. The drill restored the sandbox's original pattern.

### Go checks

Start the integration services with `ARK_BOAT_BOX=ark-26-n5-go-ca3f scripts/boat.sh 'maid services-up'`. The suite reads the test database URL from the maidfile.

```sh
ARK_BOAT_BOX=ark-26-n5-go-ca3f scripts/boat.sh "$(cat <<'BOAT'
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
go test -race -v -count=1 ./packages/engine ./backend/internal/platform/egress -run '^(TestEngine|TestArguments|TestProgressAfterDeadline|TestJobResult|TestLargeStderr|TestExitCodes|TestJobProxy)$'
export ARK_TEST_DATABASE_URL="$(sed -n "s/^script = \"ARK_TEST_DATABASE_URL='\([^']*\)'.*/\1/p" maidfile)"
test -n "$ARK_TEST_DATABASE_URL"
go test -race -count=1 -timeout 10m ./...
go test -v -count=1 ./backend/internal/app -run '^TestA10Surface$/^phase-1-surface$|^TestA8Code$/^egress-only-one-client$'
BOAT
)"
```

```text
2026-12-31T08:57:45Z
go version go1.26.12 linux/amd64
golangci-lint has version 2.16.0 built with go1.27.4 from 4142a21e on 2026-12-09T12:11:09Z
Docker 29.7.0
postgres (PostgreSQL) 18.7 (Debian 18.7-1.pgdg13+5)
0 issues.
=== RUN   TestArguments
--- PASS: TestArguments (0.00s)
=== RUN   TestProgressAfterDeadline
--- PASS: TestProgressAfterDeadline (0.00s)
=== RUN   TestJobResult
--- PASS: TestJobResult (0.00s)
=== RUN   TestExitCodes
--- PASS: TestExitCodes (0.00s)
=== RUN   TestLargeStderr
--- PASS: TestLargeStderr (0.05s)
=== RUN   TestEngine
=== RUN   TestEngine/engine-no-isolation
=== RUN   TestEngine/engine-output-is-untrusted
--- PASS: TestEngine (0.01s)
    --- PASS: TestEngine/engine-no-isolation (0.00s)
    --- PASS: TestEngine/engine-output-is-untrusted (0.01s)
PASS
ok  	github.com/LunarLabsLLC/Ark/packages/engine	1.087s
=== RUN   TestJobProxy
=== PAUSE TestJobProxy
=== CONT  TestJobProxy
--- PASS: TestJobProxy (0.07s)
PASS
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/egress	1.089s
?   	github.com/LunarLabsLLC/Ark/backend/cmd/ark-server	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/access	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/apikeys	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/app	498.348s
?   	github.com/LunarLabsLLC/Ark/backend/internal/audit	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/authz	1.017s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/httpapi	1.773s
?   	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/account	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/contracttest	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/instance	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/organization	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router	1.172s
?   	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/signin	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport	1.037s
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/account	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/endings	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/identity/limits	10.133s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/identity/openid	3.605s
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/passkeys	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/passkeys/passkeytest	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/identity/password	8.646s
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/providers	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/identity/sessions	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/identity/twostep	1.060s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/config	2.937s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/database	5.558s
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/database/databasetest	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/egress	4.500s
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/fault	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/paging	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/problem	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/ratelimit	3.001s
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/sealing	1.029s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/secret	1.035s
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/telemetry	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/platform/token	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/platform/validate	1.016s
ok  	github.com/LunarLabsLLC/Ark/backend/internal/runner	1.034s
?   	github.com/LunarLabsLLC/Ark/backend/internal/storages	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket	1.028s
?   	github.com/LunarLabsLLC/Ark/backend/internal/storages/credential	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/storages/operator	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/storages/probe	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/storages/s3	1.017s
?   	github.com/LunarLabsLLC/Ark/backend/internal/storages/s3/s3test	[no test files]
?   	github.com/LunarLabsLLC/Ark/backend/internal/tenancy	[no test files]
ok  	github.com/LunarLabsLLC/Ark/backend/internal/webapp	1.030s
?   	github.com/LunarLabsLLC/Ark/packages/contracts	[no test files]
ok  	github.com/LunarLabsLLC/Ark/packages/engine	1.056s
ok  	github.com/LunarLabsLLC/Ark/scripts/ci	1.087s
=== RUN   TestA10Surface
=== RUN   TestA10Surface/phase-1-surface
=== PAUSE TestA10Surface/phase-1-surface
=== CONT  TestA10Surface/phase-1-surface
--- PASS: TestA10Surface (0.00s)
    --- PASS: TestA10Surface/phase-1-surface (4.70s)
=== RUN   TestA8Code
=== RUN   TestA8Code/egress-only-one-client
=== PAUSE TestA8Code/egress-only-one-client
=== CONT  TestA8Code/egress-only-one-client
--- PASS: TestA8Code (0.00s)
    --- PASS: TestA8Code/egress-only-one-client (0.49s)
PASS
ok  	github.com/LunarLabsLLC/Ark/backend/internal/app	5.208s
```

### Control plane image

```sh
ARK_BOAT_BOX=ark-26-n5-drill-ca3f scripts/boat.sh "$(cat <<'BOAT'
set -euo pipefail
date -u +%FT%TZ
docker build --quiet --file deploy/docker/Dockerfile --tag ark-server:ci .
docker image inspect --format '{{.Id}} {{.Os}}/{{.Architecture}}' ark-server:ci
BOAT
)"
```

```text
2026-12-31T08:59:04Z
sha256:4c532cafd3aa16ce5dd13e1995d54b403b67cacaac54d31abfcb47c1cefa4203
sha256:4c532cafd3aa16ce5dd13e1995d54b403b67cacaac54d31abfcb47c1cefa4203 linux/amd64
```

### Release archive and systemd machines

The [pinned download](../recovery/restic.sha256) for `restic_0.20.0_linux_amd64.bz2` has SHA-256 `0ccd9fa7885074a24603b051e01bf9bd8b5e45d6a1791e9d9887e9e9372107f7`. The output includes the unpacked binary, archive, server, test binary, units, image digests and OS release files. The archive is unsigned and unpublished.

```sh
ARK_BOAT_BOX=ark-26-n5-drill-ca3f scripts/boat.sh "$(cat <<'BOAT'
set -euo pipefail
before="$(cat /proc/sys/kernel/core_pattern)"
sha256sum tests/engine/*.sh
ARK_ENGINE_ARCH_COLLECTOR=1 bash tests/engine/run.sh debian ubuntu arch fedora
test "$before" = "$(cat /proc/sys/kernel/core_pattern)"
echo "sandbox core_pattern restored"
BOAT
)"
```

```text
a4c968cfe5ffa3aec082e9bb60707500033d203dfba9918206c488b1abdccec4  tests/engine/collector.sh
6baac44fcaf08a68f3b5bff1b2230958a0e4158363960a162ea9c3d7bd55922a  tests/engine/machine.sh
0c8a8ceb445ae6d7051d857803b5d0a00b9c1db8de8f8f7f4851a40d0b09ece7  tests/engine/run.sh
2026-12-31T08:53:57Z
go version go1.26.12 linux/amd64
Docker 29.7.0
restic_0.20.0_linux_amd64.bz2: OK
dist/engine.G7OCR9wU/usr/lib/ark/restic: OK
ark-linux-amd64.tar.gz: OK
38eba7aa1d33164156227602b7b691103013c7bd34cebbe4653b8a96d06335a7  ark-linux-amd64.tar.gz
1a521611f785be14fd881f4359f400be05209ed73b516449ed57bd5ee42c7229  dist/engine-test
f417d080c85ce3df46a095bbf40076616a964dc9533ec9d977d73ac9759b9fd0  deploy/systemd/ark-engine-backup@.service
aad3bf7499df95319bad41a3681a154fc8bcfbd374b76fdecb1195af90d74f46  deploy/systemd/ark-engine-check@.service
f336f5e73bdf8a4dda69a2b6e0f6a5170aef7194ec5ca0155d46946bda34b1a7  deploy/systemd/ark-engine-backup.socket
00ee22880098a11d58f25d4a0be6e09ec2864be207e541dc25cff556e287ff28  deploy/systemd/ark-engine-check.socket
7a33e3f6dcffdcd8ffe23450a4e31c12a17da6da5dfe9cd840bc07a700b18039  deploy/systemd/ark-engine-.service.d/isolation.conf
debian:13@sha256:db311a288aef4e4e0a3c2c1de9a948150774c7a16ac449fc117c899faff8902c
sha256:7c17799aff8204f7be0c46fe76f79d32369953b088f9f6e9a73e03b59412791b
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
734003a6786e22438093f3d2bfd0328e8c16a102974f82bbf9fd7c9e7b2e85c9  usr/lib/ark/ark-server
c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72  usr/lib/ark/restic
dc9c3051d3ba0ff2fd430e1698fa4e223e4a20625fbc200975cb5c3ed56dff79  /etc/os-release
Debian GNU/Linux 13 (trixie)
systemd 257 (257.13-1~deb13u1)
Linux 7.0.0-44-generic x86_64
restic 0.20.0 compiled with go1.27.4 on linux/amd64
=== RUN   TestProfiles/engine-no-isolation
    profile_test.go:115: private PID namespace required
    --- PASS: TestProfiles/engine-no-isolation (0.14s)
=== RUN   TestProfiles/engine-no-isolation/SystemCallFilter
    profile_test.go:174: backup and check refused: job syscall filter required
    --- PASS: TestProfiles/engine-no-isolation/SystemCallFilter (0.17s)
=== RUN   TestProfiles/engine-no-isolation/RestrictAddressFamilies
    profile_test.go:174: backup and check refused: IPv4-only socket filter required
    --- PASS: TestProfiles/engine-no-isolation/RestrictAddressFamilies (0.14s)
=== RUN   TestProfiles/engine-no-isolation/PrivateDevices
    profile_test.go:174: backup and check refused: private devices required
    --- PASS: TestProfiles/engine-no-isolation/PrivateDevices (0.16s)
=== RUN   TestProfiles/engine-no-isolation/PrivateIPC
    profile_test.go:174: backup and check refused: private IPC namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivateIPC (0.16s)
=== RUN   TestProfiles/engine-no-isolation/RestrictNamespaces
    profile_test.go:174: backup and check refused: namespace restrictions required
    --- PASS: TestProfiles/engine-no-isolation/RestrictNamespaces (0.14s)
=== RUN   TestProfiles/engine-no-isolation/PrivatePIDs
    profile_test.go:174: backup and check refused: private PID namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivatePIDs (0.11s)
=== RUN   TestProfiles/engine-no-isolation/PrivateNetwork
    profile_test.go:174: backup and check refused: private network namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivateNetwork (0.21s)
=== RUN   TestProfiles/engine-no-isolation/LimitCORE
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/LimitCORE (0.12s)
=== RUN   TestProfiles/engine-no-isolation/open_by_handle_at
    profile_test.go:174: backup and check refused: job syscall filter required
    --- PASS: TestProfiles/engine-no-isolation/open_by_handle_at (0.11s)
=== RUN   TestProfiles/engine-no-isolation/setrlimit
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/setrlimit (0.09s)
=== RUN   TestProfiles/engine-no-isolation/prlimit64
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/prlimit64 (0.10s)
=== RUN   TestProfiles/engine-no-isolation/netlink
    profile_test.go:174: backup and check refused: IPv4-only socket filter required
    --- PASS: TestProfiles/engine-no-isolation/netlink (0.16s)
=== RUN   TestProfiles/engine-no-isolation/InaccessiblePaths
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/InaccessiblePaths (0.12s)
=== RUN   TestProfiles/engine-no-isolation/TemporaryFileSystem
    profile_test.go:174: backup and check refused: private mount namespace with bounded staging required
    --- PASS: TestProfiles/engine-no-isolation/TemporaryFileSystem (0.11s)
=== RUN   TestProfiles/engine-no-isolation/User
    profile_test.go:174: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/User (0.16s)
=== RUN   TestProfiles/engine-no-isolation/DynamicUser
    profile_test.go:174: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/DynamicUser (0.14s)
=== RUN   TestProfiles/engine-no-isolation/CapabilityBoundingSet
    profile_test.go:174: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/CapabilityBoundingSet (0.14s)
=== RUN   TestProfiles/engine-output-is-untrusted/crash/backup
    profile_test.go:130: keyctl and memfd_create SIGSYS, abort SIGABRT, no core dumps
=== RUN   TestProfiles/engine-output-is-untrusted/crash/check
    profile_test.go:130: keyctl and memfd_create SIGSYS, abort SIGABRT, no core dumps
    --- PASS: TestProfiles/engine-output-is-untrusted/crash/backup (0.09s)
    --- PASS: TestProfiles/engine-output-is-untrusted/crash/check (0.08s)
both units require native syscalls, per-instance dynamic users and deny add_key, keyctl, request_key and memfd_create
=== RUN   TestProfiles/engine-full-profile
    profile_test.go:142: one root-only 8 MiB file, full snapshot ID found, check --read-data passed
=== RUN   TestProfiles/engine-other-ways-out
    isolation_test.go:69: direct IP, child TCP, DNS and UDP refused, NO_PROXY ignored, redirect and second lookup blocked
=== RUN   TestProfiles/engine-other-job
=== RUN   TestProfiles/engine-other-job/backup-check
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
=== RUN   TestProfiles/engine-other-job/check-check
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
=== RUN   TestProfiles/engine-other-job/backup-backup
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
    --- PASS: TestProfiles/engine-full-profile (1.90s)
    --- PASS: TestProfiles/engine-other-ways-out (12.00s)
    --- PASS: TestProfiles/engine-other-job (5.94s)
        --- PASS: TestProfiles/engine-other-job/backup-check (1.95s)
        --- PASS: TestProfiles/engine-other-job/check-check (1.27s)
        --- PASS: TestProfiles/engine-other-job/backup-backup (2.72s)
=== RUN   TestProfiles/engine-proxy-ends/check
    isolation_test.go:207: proxy stopped after 3338534 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted/check
    isolation_test.go:242: missing local password file, wrong password and retry timeout distinguished
=== RUN   TestProfiles/engine-proxy-ends/backup
    isolation_test.go:207: proxy stopped after 1050556 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted/backup
    isolation_test.go:242: missing local password file, wrong password and retry timeout distinguished
    --- PASS: TestProfiles/engine-proxy-ends/check (0.66s)
    --- PASS: TestProfiles/engine-output-is-untrusted/check (2.38s)
    --- PASS: TestProfiles/engine-proxy-ends/backup (1.01s)
    --- PASS: TestProfiles/engine-output-is-untrusted/backup (2.33s)
recorder saw redirect request and zero forbidden TCP, DNS or UDP arrivals
=== RUN   TestProfiles/engine-wrong-checksum
    --- PASS: TestProfiles/engine-wrong-checksum (0.17s)
no credential or content markers in test output, journal or leftover files
PASSED debian
ubuntu:26.04@sha256:a8417def3fc37c2d8cf513fe69ef871d415a45a27847779fae461c5047710edd
sha256:e39c56226382b5e4ae44ea16b60edb91f4e4ad27b1655387786e5f83268c0912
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
734003a6786e22438093f3d2bfd0328e8c16a102974f82bbf9fd7c9e7b2e85c9  usr/lib/ark/ark-server
c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72  usr/lib/ark/restic
cf72627ff81aef345d0a9f3807eb80f1035e0f80fe2932d12d94efc02fd68104  /etc/os-release
Ubuntu 26.04.1 LTS
systemd 259 (259.9-0ubuntu0.1)
Linux 7.0.0-44-generic x86_64
restic 0.20.0 compiled with go1.27.4 on linux/amd64
=== RUN   TestProfiles/engine-no-isolation
    profile_test.go:115: private PID namespace required
    --- PASS: TestProfiles/engine-no-isolation (0.13s)
=== RUN   TestProfiles/engine-no-isolation/SystemCallFilter
    profile_test.go:174: backup and check refused: job syscall filter required
    --- PASS: TestProfiles/engine-no-isolation/SystemCallFilter (0.12s)
=== RUN   TestProfiles/engine-no-isolation/RestrictAddressFamilies
    profile_test.go:174: backup and check refused: IPv4-only socket filter required
    --- PASS: TestProfiles/engine-no-isolation/RestrictAddressFamilies (0.10s)
=== RUN   TestProfiles/engine-no-isolation/PrivateDevices
    profile_test.go:174: backup and check refused: private devices required
    --- PASS: TestProfiles/engine-no-isolation/PrivateDevices (0.10s)
=== RUN   TestProfiles/engine-no-isolation/PrivateIPC
    profile_test.go:174: backup and check refused: private IPC namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivateIPC (0.10s)
=== RUN   TestProfiles/engine-no-isolation/RestrictNamespaces
    profile_test.go:174: backup and check refused: namespace restrictions required
    --- PASS: TestProfiles/engine-no-isolation/RestrictNamespaces (0.11s)
=== RUN   TestProfiles/engine-no-isolation/PrivatePIDs
    profile_test.go:174: backup and check refused: private PID namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivatePIDs (0.08s)
=== RUN   TestProfiles/engine-no-isolation/PrivateNetwork
    profile_test.go:174: backup and check refused: private network namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivateNetwork (0.09s)
=== RUN   TestProfiles/engine-no-isolation/LimitCORE
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/LimitCORE (0.11s)
=== RUN   TestProfiles/engine-no-isolation/open_by_handle_at
    profile_test.go:174: backup and check refused: job syscall filter required
    --- PASS: TestProfiles/engine-no-isolation/open_by_handle_at (0.11s)
=== RUN   TestProfiles/engine-no-isolation/setrlimit
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/setrlimit (0.09s)
=== RUN   TestProfiles/engine-no-isolation/prlimit64
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/prlimit64 (0.10s)
=== RUN   TestProfiles/engine-no-isolation/netlink
    profile_test.go:174: backup and check refused: IPv4-only socket filter required
    --- PASS: TestProfiles/engine-no-isolation/netlink (0.10s)
=== RUN   TestProfiles/engine-no-isolation/InaccessiblePaths
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/InaccessiblePaths (0.11s)
=== RUN   TestProfiles/engine-no-isolation/TemporaryFileSystem
    profile_test.go:174: backup and check refused: private mount namespace with bounded staging required
    --- PASS: TestProfiles/engine-no-isolation/TemporaryFileSystem (0.10s)
=== RUN   TestProfiles/engine-no-isolation/User
    profile_test.go:174: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/User (0.12s)
=== RUN   TestProfiles/engine-no-isolation/DynamicUser
    profile_test.go:174: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/DynamicUser (0.09s)
=== RUN   TestProfiles/engine-no-isolation/CapabilityBoundingSet
    profile_test.go:174: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/CapabilityBoundingSet (0.09s)
=== RUN   TestProfiles/engine-output-is-untrusted/crash/backup
    profile_test.go:130: keyctl and memfd_create SIGSYS, abort SIGABRT, no core dumps
=== RUN   TestProfiles/engine-output-is-untrusted/crash/check
    profile_test.go:130: keyctl and memfd_create SIGSYS, abort SIGABRT, no core dumps
    --- PASS: TestProfiles/engine-output-is-untrusted/crash/backup (0.07s)
    --- PASS: TestProfiles/engine-output-is-untrusted/crash/check (0.07s)
both units require native syscalls, per-instance dynamic users and deny add_key, keyctl, request_key and memfd_create
=== RUN   TestProfiles/engine-full-profile
    profile_test.go:142: one root-only 8 MiB file, full snapshot ID found, check --read-data passed
=== RUN   TestProfiles/engine-other-ways-out
    isolation_test.go:69: direct IP, child TCP, DNS and UDP refused, NO_PROXY ignored, redirect and second lookup blocked
=== RUN   TestProfiles/engine-other-job
=== RUN   TestProfiles/engine-other-job/backup-check
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
=== RUN   TestProfiles/engine-other-job/check-check
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
=== RUN   TestProfiles/engine-other-job/backup-backup
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
    --- PASS: TestProfiles/engine-full-profile (1.94s)
    --- PASS: TestProfiles/engine-other-ways-out (12.00s)
    --- PASS: TestProfiles/engine-other-job (5.82s)
        --- PASS: TestProfiles/engine-other-job/backup-check (1.87s)
        --- PASS: TestProfiles/engine-other-job/check-check (1.19s)
        --- PASS: TestProfiles/engine-other-job/backup-backup (2.76s)
=== RUN   TestProfiles/engine-proxy-ends/check
    isolation_test.go:207: proxy stopped after 1058365 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted/check
    isolation_test.go:242: missing local password file, wrong password and retry timeout distinguished
=== RUN   TestProfiles/engine-proxy-ends/backup
    isolation_test.go:207: proxy stopped after 1052417 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted/backup
    isolation_test.go:242: missing local password file, wrong password and retry timeout distinguished
    --- PASS: TestProfiles/engine-proxy-ends/check (0.74s)
    --- PASS: TestProfiles/engine-output-is-untrusted/check (2.51s)
    --- PASS: TestProfiles/engine-proxy-ends/backup (1.16s)
    --- PASS: TestProfiles/engine-output-is-untrusted/backup (2.43s)
recorder saw redirect request and zero forbidden TCP, DNS or UDP arrivals
=== RUN   TestProfiles/engine-wrong-checksum
    --- PASS: TestProfiles/engine-wrong-checksum (0.21s)
no credential or content markers in test output, journal or leftover files
PASSED ubuntu
archlinux:base@sha256:2ae190ae22928877ca9c8c3b6f4843db3462597fea2c376958402e05715f731c
sha256:952925dff1ce1eeadc8ae866dc0faa35ff748327f161895b12a3e71b61fc9b58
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
734003a6786e22438093f3d2bfd0328e8c16a102974f82bbf9fd7c9e7b2e85c9  usr/lib/ark/ark-server
c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72  usr/lib/ark/restic
17de1d5e7325623f0ad4870eb860f4fe56b76a51c56cef52fa3ebd4a4a558642  /etc/os-release
Arch Linux
systemd 263 (263-1-arch)
Linux 7.0.0-44-generic x86_64
restic 0.20.0 compiled with go1.27.4 on linux/amd64
=== RUN   TestProfiles/engine-no-isolation
    profile_test.go:115: private PID namespace required
    --- PASS: TestProfiles/engine-no-isolation (0.13s)
=== RUN   TestProfiles/engine-no-isolation/SystemCallFilter
    profile_test.go:174: backup and check refused: job syscall filter required
    --- PASS: TestProfiles/engine-no-isolation/SystemCallFilter (0.12s)
=== RUN   TestProfiles/engine-no-isolation/RestrictAddressFamilies
    profile_test.go:174: backup and check refused: IPv4-only socket filter required
    --- PASS: TestProfiles/engine-no-isolation/RestrictAddressFamilies (0.13s)
=== RUN   TestProfiles/engine-no-isolation/PrivateDevices
    profile_test.go:174: backup and check refused: private devices required
    --- PASS: TestProfiles/engine-no-isolation/PrivateDevices (0.12s)
=== RUN   TestProfiles/engine-no-isolation/PrivateIPC
    profile_test.go:174: backup and check refused: private IPC namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivateIPC (0.12s)
=== RUN   TestProfiles/engine-no-isolation/RestrictNamespaces
    profile_test.go:174: backup and check refused: namespace restrictions required
    --- PASS: TestProfiles/engine-no-isolation/RestrictNamespaces (0.12s)
=== RUN   TestProfiles/engine-no-isolation/PrivatePIDs
    profile_test.go:174: backup and check refused: private PID namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivatePIDs (0.13s)
=== RUN   TestProfiles/engine-no-isolation/PrivateNetwork
    profile_test.go:174: backup and check refused: private network namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivateNetwork (0.11s)
=== RUN   TestProfiles/engine-no-isolation/LimitCORE
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/LimitCORE (0.12s)
=== RUN   TestProfiles/engine-no-isolation/open_by_handle_at
    profile_test.go:174: backup and check refused: job syscall filter required
    --- PASS: TestProfiles/engine-no-isolation/open_by_handle_at (0.11s)
=== RUN   TestProfiles/engine-no-isolation/setrlimit
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/setrlimit (0.12s)
=== RUN   TestProfiles/engine-no-isolation/prlimit64
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/prlimit64 (0.11s)
=== RUN   TestProfiles/engine-no-isolation/netlink
    profile_test.go:174: backup and check refused: IPv4-only socket filter required
    --- PASS: TestProfiles/engine-no-isolation/netlink (0.12s)
=== RUN   TestProfiles/engine-no-isolation/InaccessiblePaths
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/InaccessiblePaths (0.14s)
=== RUN   TestProfiles/engine-no-isolation/TemporaryFileSystem
    profile_test.go:174: backup and check refused: private mount namespace with bounded staging required
    --- PASS: TestProfiles/engine-no-isolation/TemporaryFileSystem (0.12s)
=== RUN   TestProfiles/engine-no-isolation/User
    profile_test.go:174: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/User (0.11s)
=== RUN   TestProfiles/engine-no-isolation/DynamicUser
    profile_test.go:174: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/DynamicUser (0.11s)
=== RUN   TestProfiles/engine-no-isolation/CapabilityBoundingSet
    profile_test.go:174: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/CapabilityBoundingSet (0.13s)
=== RUN   TestProfiles/engine-no-isolation/core_pattern
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/core_pattern (0.15s)
Arch backup and check refused the @ socket pattern
=== RUN   TestProfiles/engine-no-isolation/core_pattern
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/core_pattern (0.13s)
Arch backup and check refused the @@ socket pattern
Arch systemd-coredump recorded the control environment
=== RUN   TestProfiles/engine-output-is-untrusted/crash/backup
    profile_test.go:130: keyctl and memfd_create SIGSYS, abort SIGABRT, no core dumps
=== RUN   TestProfiles/engine-output-is-untrusted/crash/check
    profile_test.go:130: keyctl and memfd_create SIGSYS, abort SIGABRT, no core dumps
    --- PASS: TestProfiles/engine-output-is-untrusted/crash/backup (0.09s)
    --- PASS: TestProfiles/engine-output-is-untrusted/crash/check (0.10s)
Arch collector not called by either job
both units require native syscalls, per-instance dynamic users and deny add_key, keyctl, request_key and memfd_create
=== RUN   TestProfiles/engine-full-profile
    profile_test.go:142: one root-only 8 MiB file, full snapshot ID found, check --read-data passed
=== RUN   TestProfiles/engine-other-ways-out
    isolation_test.go:69: direct IP, child TCP, DNS and UDP refused, NO_PROXY ignored, redirect and second lookup blocked
=== RUN   TestProfiles/engine-other-job
=== RUN   TestProfiles/engine-other-job/backup-check
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
=== RUN   TestProfiles/engine-other-job/check-check
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
=== RUN   TestProfiles/engine-other-job/backup-backup
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
    --- PASS: TestProfiles/engine-full-profile (2.46s)
    --- PASS: TestProfiles/engine-other-ways-out (12.00s)
    --- PASS: TestProfiles/engine-other-job (6.88s)
        --- PASS: TestProfiles/engine-other-job/backup-check (2.20s)
        --- PASS: TestProfiles/engine-other-job/check-check (1.66s)
        --- PASS: TestProfiles/engine-other-job/backup-backup (3.02s)
=== RUN   TestProfiles/engine-proxy-ends/check
    isolation_test.go:207: proxy stopped after 1056512 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted/check
    isolation_test.go:242: missing local password file, wrong password and retry timeout distinguished
=== RUN   TestProfiles/engine-proxy-ends/backup
    isolation_test.go:207: proxy stopped after 1178601 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted/backup
    isolation_test.go:242: missing local password file, wrong password and retry timeout distinguished
    --- PASS: TestProfiles/engine-proxy-ends/check (0.90s)
    --- PASS: TestProfiles/engine-output-is-untrusted/check (2.75s)
    --- PASS: TestProfiles/engine-proxy-ends/backup (1.07s)
    --- PASS: TestProfiles/engine-output-is-untrusted/backup (2.32s)
recorder saw redirect request and zero forbidden TCP, DNS or UDP arrivals
=== RUN   TestProfiles/engine-wrong-checksum
    --- PASS: TestProfiles/engine-wrong-checksum (0.19s)
no credential or content markers in test output, journal or leftover files
PASSED arch
fedora:45@sha256:a7d72ba2745b100a3351087472e5ee7b2450af7cf331e7673007e3817612839c
sha256:86473a7c21dac86d73ee4712fde205d7166370c80b4f0c7c6477c3ca5184322d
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
734003a6786e22438093f3d2bfd0328e8c16a102974f82bbf9fd7c9e7b2e85c9  usr/lib/ark/ark-server
c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72  usr/lib/ark/restic
001ecbaf59d613706b9f748b3d70eb1bd7f8923fa5a223172e99d41038b4e49e  /etc/os-release
Fedora Linux 45 (Container Image)
systemd 262 (262.2-1.fc45)
Linux 7.0.0-44-generic x86_64
restic 0.20.0 compiled with go1.27.4 on linux/amd64
=== RUN   TestProfiles/engine-no-isolation
    profile_test.go:115: private PID namespace required
    --- PASS: TestProfiles/engine-no-isolation (0.14s)
=== RUN   TestProfiles/engine-no-isolation/SystemCallFilter
    profile_test.go:174: backup and check refused: job syscall filter required
    --- PASS: TestProfiles/engine-no-isolation/SystemCallFilter (0.16s)
=== RUN   TestProfiles/engine-no-isolation/RestrictAddressFamilies
    profile_test.go:174: backup and check refused: IPv4-only socket filter required
    --- PASS: TestProfiles/engine-no-isolation/RestrictAddressFamilies (0.11s)
=== RUN   TestProfiles/engine-no-isolation/PrivateDevices
    profile_test.go:174: backup and check refused: private devices required
    --- PASS: TestProfiles/engine-no-isolation/PrivateDevices (0.16s)
=== RUN   TestProfiles/engine-no-isolation/PrivateIPC
    profile_test.go:174: backup and check refused: private IPC namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivateIPC (0.18s)
=== RUN   TestProfiles/engine-no-isolation/RestrictNamespaces
    profile_test.go:174: backup and check refused: namespace restrictions required
    --- PASS: TestProfiles/engine-no-isolation/RestrictNamespaces (0.11s)
=== RUN   TestProfiles/engine-no-isolation/PrivatePIDs
    profile_test.go:174: backup and check refused: private PID namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivatePIDs (0.13s)
=== RUN   TestProfiles/engine-no-isolation/PrivateNetwork
    profile_test.go:174: backup and check refused: private network namespace required
    --- PASS: TestProfiles/engine-no-isolation/PrivateNetwork (0.10s)
=== RUN   TestProfiles/engine-no-isolation/LimitCORE
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/LimitCORE (0.09s)
=== RUN   TestProfiles/engine-no-isolation/open_by_handle_at
    profile_test.go:174: backup and check refused: job syscall filter required
    --- PASS: TestProfiles/engine-no-isolation/open_by_handle_at (0.10s)
=== RUN   TestProfiles/engine-no-isolation/setrlimit
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/setrlimit (0.10s)
=== RUN   TestProfiles/engine-no-isolation/prlimit64
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/prlimit64 (0.10s)
=== RUN   TestProfiles/engine-no-isolation/netlink
    profile_test.go:174: backup and check refused: IPv4-only socket filter required
    --- PASS: TestProfiles/engine-no-isolation/netlink (0.10s)
=== RUN   TestProfiles/engine-no-isolation/InaccessiblePaths
    profile_test.go:174: backup and check refused: locked one-byte core limit required
    --- PASS: TestProfiles/engine-no-isolation/InaccessiblePaths (0.14s)
=== RUN   TestProfiles/engine-no-isolation/TemporaryFileSystem
    profile_test.go:174: backup and check refused: private mount namespace with bounded staging required
    --- PASS: TestProfiles/engine-no-isolation/TemporaryFileSystem (0.15s)
=== RUN   TestProfiles/engine-no-isolation/User
    profile_test.go:174: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/User (0.10s)
=== RUN   TestProfiles/engine-no-isolation/DynamicUser
    profile_test.go:174: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/DynamicUser (0.15s)
=== RUN   TestProfiles/engine-no-isolation/CapabilityBoundingSet
    profile_test.go:174: backup and check refused: isolated user and capability profile required
    --- PASS: TestProfiles/engine-no-isolation/CapabilityBoundingSet (0.16s)
=== RUN   TestProfiles/engine-output-is-untrusted/crash/backup
    profile_test.go:130: keyctl and memfd_create SIGSYS, abort SIGABRT, no core dumps
=== RUN   TestProfiles/engine-output-is-untrusted/crash/check
    profile_test.go:130: keyctl and memfd_create SIGSYS, abort SIGABRT, no core dumps
    --- PASS: TestProfiles/engine-output-is-untrusted/crash/backup (0.10s)
    --- PASS: TestProfiles/engine-output-is-untrusted/crash/check (0.07s)
both units require native syscalls, per-instance dynamic users and deny add_key, keyctl, request_key and memfd_create
=== RUN   TestProfiles/engine-full-profile
    profile_test.go:142: one root-only 8 MiB file, full snapshot ID found, check --read-data passed
=== RUN   TestProfiles/engine-other-ways-out
    isolation_test.go:69: direct IP, child TCP, DNS and UDP refused, NO_PROXY ignored, redirect and second lookup blocked
=== RUN   TestProfiles/engine-other-job
=== RUN   TestProfiles/engine-other-job/backup-check
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
=== RUN   TestProfiles/engine-other-job/check-check
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
=== RUN   TestProfiles/engine-other-job/backup-backup
    isolation_test.go:161: two distinct users, private PIDs and staging, no host credentials
    --- PASS: TestProfiles/engine-full-profile (2.44s)
    --- PASS: TestProfiles/engine-other-ways-out (12.01s)
    --- PASS: TestProfiles/engine-other-job (6.17s)
        --- PASS: TestProfiles/engine-other-job/backup-check (2.19s)
        --- PASS: TestProfiles/engine-other-job/check-check (1.37s)
        --- PASS: TestProfiles/engine-other-job/backup-backup (2.61s)
=== RUN   TestProfiles/engine-proxy-ends/check
    isolation_test.go:207: proxy stopped after 1205696 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted/check
    isolation_test.go:242: missing local password file, wrong password and retry timeout distinguished
=== RUN   TestProfiles/engine-proxy-ends/backup
    isolation_test.go:207: proxy stopped after 1184551 bytes, restic gone
=== RUN   TestProfiles/engine-output-is-untrusted/backup
    isolation_test.go:242: missing local password file, wrong password and retry timeout distinguished
    --- PASS: TestProfiles/engine-proxy-ends/check (0.56s)
    --- PASS: TestProfiles/engine-output-is-untrusted/check (2.33s)
    --- PASS: TestProfiles/engine-proxy-ends/backup (0.92s)
    --- PASS: TestProfiles/engine-output-is-untrusted/backup (2.38s)
recorder saw redirect request and zero forbidden TCP, DNS or UDP arrivals
=== RUN   TestProfiles/engine-wrong-checksum
    --- PASS: TestProfiles/engine-wrong-checksum (0.16s)
no credential or content markers in test output, journal or leftover files
PASSED fedora
sandbox core_pattern restored
```
