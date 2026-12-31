# Fable review of #26 (PR #38) for gate G4

Reviewer: Claude Fable 5.2, who did not write the code. Head reviewed: `9495418`. Date: 2026-12-31.

**Verdict: G4 may open after fixes.** PR #38 keeps G4 closed (`Release()` is empty and the packaged binary refused both operations), so it is safe to merge as is. The gate opens only after the five findings below are fixed and the drill is rerun.

## Must fix before G4 opens

1. **High: the journal sockets are open inside both job profiles.** `deploy/systemd/ark-engine-.service.d/isolation.conf:15`
   - Ran: with the unchanged units on all four distributions, a process in the job wrote to `/run/systemd/journal/socket`, `/dev/log` and `/run/systemd/journal/stdout`, and the lines appeared in the machine's journal.
   - Scenario: a restic subverted by a hostile repository writes the repository password, the storage keys and files from `/source` into the journal, a path that never touches the proxy. Real restic does not log there, so the marker search passes.
   - Fix: `BindLogSockets=no` and `RestrictAddressFamilies=AF_INET`, both asserted in `confined()`. With those two lines the Debian drill passed all seven tests and the sockets were gone.

2. **Medium: jobs of the same profile share one user.** `isolation.conf:8`, `backend/internal/runner/isolation_test.go:128`, `tests/engine/evidence.md:16`
   - Ran: two concurrent check jobs both had uid 64612, two backup jobs both had 63692, on all four distributions. One job read a key name that another, finished, job had left in the user keyring.
   - Scenario: check jobs of two organizations run as the same user. G4 asks for an own user; the drill reports "two distinct users" only because it compares a backup with a check.
   - Fix: `User=arkb-%i` and `User=arkc-%i` in the two templates, and a drill case with two jobs of one profile. With these the uids were distinct and the Debian drill passed.

3. **Medium: a backup longer than about 40 minutes always fails.** `packages/engine/engine.go:97` against the two-hour limit at `engine.go:26`
   - Measured: restic 0.20.0 `backup --json` printed 391 status lines (75 kB) in 40 s. The 4 MiB cap is reached after 37 to 48 minutes.
   - Scenario: the job is cancelled as "invalid or excessive restic output" after data was uploaded.
   - Fix: `RESTIC_PROGRESS_FPS=0.0166` in `environment()` (0 status lines plus the summary in 40 s), or parse stdout as a stream.

4. **Medium: `Ready()` does not check the syscall filter.** `packages/engine/profile.go:39`
   - Ran: with `SystemCallFilter=` emptied, both profiles started restic. The same with `RestrictAddressFamilies`, `PrivateDevices`, `PrivateIPC` and `RestrictNamespaces` switched off.
   - Scenario: the backup job holds `CAP_DAC_READ_SEARCH`; the filter's block on `open_by_handle_at` keeps that capability from opening host files outside `/source`. The filter was confirmed to kill the call; the escape itself was not run.
   - Fix: require `Seccomp: 2` in `Ready()` and add these weakened-unit cases to the drill.

5. **Medium: tests are weaker than the threat model says.**
   - `docs/security/threat-model.md:804` says "both profiles", but `engine-proxy-ends` and `engine-output-is-untrusted` run only the check profile (`isolation_test.go:185`, `:207`).
   - `engine-no-isolation` tests only the missing PID namespace, outside the unit (`profile_test.go:89`).
   - The marker search covers test output and journal, not leftover files (`tests/engine/machine.sh:24`).
   - The recorder is not at the storage address, so "no packet another way" after the proxy stops is inferred from the namespace, not observed.
   - Fix: add the cases or correct the sentences.

## Can follow

- Supervisor writable by restic: with `kernel.yama.ptrace_scope=0` restic opened its supervisor's memory read-write (the drill kernel has 1). The caller accepts any `Code` text up to 1 KiB (`runner.go:96`); check it against the known codes.
- Approval key is the hash of `/etc/os-release` (`profile.go:14`). The tested files are container images and kernel and systemd versions are not bound. Settle before `Release()` is filled.
- `ceph` is accepted (`runner.go:34`) but only MinIO ran.
- `InaccessiblePaths=-/dev/mqueue -/run/host` (`isolation.conf:24`) has no effect; both are visible in the job. `io_uring` works inside it.
- `MissingKey` says "repository key file" but means the local password file (`runner.go:49`).

## Acceptance criteria

| # | Criterion | Result | Basis |
| --- | --- | --- | --- |
| 1 | Threat model first, rows, A10 entries | Met, one overstated row | Read the commits; surface test passed |
| 2 | Full profile on each distribution | Met for the 8 MiB fixture | Ran all four; hashes equal the evidence |
| 3 | Other ways out | IP, DNS, UDP, IPv6 met; local sockets not (1) | Ran drill and own probe |
| 4 | Proxy ends mid-transfer | Met for check only | Ran it; backup untested |
| 5 | Another job | Namespaces hold; own user not met (2) | Ran it |
| 6 | Host without namespaces | PID, network, mount, user and capability refusals work; filter unchecked | Ran weakened units |
| 7 | Secrets in no argument, log, error | Met for real restic | Read code; reran marker search |
| 8 | Evidence file, independent review | Complete and reproducible | Rebuilt byte-identical: archive `9df96777…`, test binary `e98299e1…` |

Taken from the evidence only: the full Go suite with Postgres, golangci-lint and gitleaks. Limits: one shared kernel, privileged containers, fixes tried on Debian only.

## Re-check of head `187f58a`

Reviewer: Claude Fable 5.2, who did not write the fixes. Date: 2026-12-31. Compared `9495418..187f58a`, reran the drill on all four distributions and ran my own probe inside the packaged units, in a disposable Boat sandbox (kernel 7.0.0).

**Verdict: G4 may open after fixes.** The five findings are fixed. One new finding must be fixed first (N1). I missed it in the first review; the fixes did not introduce it. PR #38 still keeps G4 closed (`Release()` is empty), so it is safe to merge.

### The five findings

| # | Finding | Result | Basis |
| --- | --- | --- | --- |
| 1 | Journal sockets | Fixed | Probe as the job in the packaged units on Debian: `/run/systemd/journal` absent, `socket(AF_UNIX)` refused for the three journal sockets, D-Bus and the systemd sockets, no probe line in the journal. The drill asserts it on all four |
| 2 | Shared user | Fixed | Probe: two concurrent check jobs ran as 62866 and 63092, two backup jobs as 62117 and 65021 (`arkc-0-151-996` and so on). Drill pairs check/check and backup/backup passed on all four |
| 3 | Output cap | Fixed | restic 0.20.0 with `RESTIC_PROGRESS_FPS=0.0001`: a 40 s backup printed 0 status lines and 1 summary (479 bytes), `check --read-data` printed 1 summary |
| 4 | `Ready()` and the filter | Fixed as asked, limits in N2 | Drill: 10 single-setting removals refused in both profiles on all four, each with its own code |
| 5 | Tests weaker than the claim | Fixed | Proxy-ends and output cases ran for both profiles, the marker search covers leftover files, the recorder sentence at `threat-model.md:791` is corrected |

From the can-follow list: unknown codes are rejected (`runner.go:114`), `io_uring_setup` returns EACCES in the job, the dead `InaccessiblePaths` line is gone, the `MissingKey` text is right, `docker build` of the server image exits 0. Not rerun: supervisor memory with `ptrace_scope=0`. Still open and listed in the evidence limits: the approval key, Ceph.

### Must fix before G4 opens

**N1. High: a crash inside a job sends its secrets to the host's crash collector.** `deploy/systemd/ark-engine-.service.d/isolation.conf:36`, `packages/engine/engine.go:63`
- Ran: packaged units on Arch (systemd 263), whose image sets `kernel.core_pattern` to `systemd-coredump`. My probe stood in for restic, with a marker in `AWS_SECRET_ACCESS_KEY`. One child was killed by the syscall filter, one aborted. Each produced a journal entry whose `COREDUMP_ENVIRON` field held the marker, and `COREDUMP_COMM` held a name the child chose. `LimitCORE=0` did not prevent it: the kernel ran the collector as root in the host namespaces and piped it the full memory image (40 MB counted). On the Ubuntu 24.04 sandbox host, apport was called for every job process the filter killed.
- Method: the containers share one kernel, so the sandbox's `core_pattern` pointed at a forwarder that ran the Arch machine's own `systemd-coredump`.
- Scenario: restic's environment holds the three storage keys. A restic that the filter kills, or that aborts, writes them to the journal. A subverted restic does this at will with one denied call, and can add the repository password and file contents through its environment, command line and process name. Same outcome as finding 1, without the proxy.
- The drill cannot see it: no case crashes a job process, and the journal check reads message text only (`tests/engine/machine.sh:24`, 0 matches while the field held the marker).
- Fix, tried: `LimitCORE=1` and `setrlimit:EPERM prlimit64:EPERM` in `SystemCallFilter`. With both, the kernel logged "RLIMIT_CORE is set to 1, aborting core", the collector was not called for a filter kill or an abort in either profile, and the Debian drill passed 7/7. `LimitCORE=1` alone fails: the job lowered its soft limit to 0 and the collector ran again.
- Also: `Ready()` requires core limit 1 and a refused attempt to lower it. The drill crashes a child in the job and requires no core-dump flag in its wait status (true before the fix, false after), and reads the journal with `-o export`.
- Left after the fix: the kernel line and the audit line for a filter kill carry the 15-byte process name the job chose. Document as accepted.

### Can follow

**N2. Low: `Ready()` checks one canary per filter, not the filter.** `packages/engine/profile.go:44-60`
- Ran on Debian, each alone, both profiles: all four passed `Ready()` and started restic.
  - `SystemCallFilter=~io_uring_setup:EACCES` only: `open_by_handle_at` reached the kernel (EFAULT; the packaged unit kills it). `Seccomp: 2` with 28 filters either way, so line 44 does not tell the two apart.
  - `SystemCallArchitectures=` reset: a 32-bit `socket(AF_UNIX)` returned a descriptor, as did AF_INET6 and AF_NETLINK.
  - `DynamicUser=no` with `User=nobody`: every job shares one user.
  - `AF_NETLINK` added to the allowed families.
- `tests/engine/evidence.md:32` says the checks do not attest every rule; `threat-model.md:793` reads as if they did.
- Fix: put the canary on the call that matters (`open_by_handle_at:EACCES`, probed in `Ready()`), and narrow the sentence at `:793` to the ten removals the drill runs.

**N3. Low: user keyrings outlive the job.** `isolation.conf:22`
- Ran: every job added a key to its user keyring. After the jobs ended, `/proc/key-users` still listed 3 keys for each of their UIDs, 15 minutes later too. The first review showed that a later process with the same UID reads such a key. Not run: a later job receiving a used UID (systemd.exec gives the dynamic range as 61184 to 65519).
- Scenario: a channel from one subverted job to a later one. Nothing of an honest job is in it.
- Fix, not tried: add `@keyring` to the denied calls.

**N4. Low: more than 4 MiB of error lines cancels a partial backup.** `packages/engine/engine.go:132`
- Measured: backing up 30,000 unreadable files exits 3 and writes 6.9 MB to stderr (231 bytes per file). The stderr writer has the same 4 MiB cap and cancels the job. Not run through the engine. The backup profile reads past permissions, so this needs another per-file error.
- Fix: discard stderr without cancelling.

### Checked, no finding

- IPv4-only: the proxy path works (full-profile drill on all four); the control socket is inherited, not created.
- Per-job dynamic users: only `/staging` is writable, `/tmp`, `/var/tmp` and `/dev/shm` stay read-only, no state directories appear.
- The seccomp status is read from the job's own process, the one restic inherits from. The IPC check assumes a caller in the host IPC namespace, as the evidence limits say.
- House rules: no comment lines in the changed Go, shell or unit files; six Conventional Commit headers of at most 65 characters, no trailers.
- Go: tests for engine, egress, runner and `scripts/ci`, vet, gofmt, tidy, golangci-lint on both packages (0 issues), `TestA10Surface/phase-1-surface` and `TestA8Code/egress-only-one-client` all pass.
- Archive, test binary and unit hashes equal the evidence.

### Acceptance criteria that changed

| # | Criterion | Result |
| --- | --- | --- |
| 3 | Other ways out | Met, local sockets closed |
| 4 | Proxy ends mid-transfer | Met for both profiles |
| 5 | Another job | Met, own user per job |
| 6 | Host without namespaces | Met for the ten removals the drill runs (N2) |
| 7 | Secrets in no argument, log, error | Not met on a host with a crash collector (N1) |

Limits: one shared kernel, privileged containers. N1 ran on Arch, its fix on Arch (collector) and Debian (drill). N2 and N3 ran on Debian only. The Debian, Ubuntu and Fedora images carry no collector, so I did not test their defaults.

## Second re-check of head `d8bdb16`

Reviewer: Claude Fable 5.2, who did not write the fixes. Date: 2026-12-31. Compared `187f58a..d8bdb16`, reran the drill on all four distributions (Arch with `ARK_ENGINE_ARCH_COLLECTOR=1`) and ran my own crash probe inside the packaged units, in a disposable Boat sandbox (kernel 7.0.0-44).

**Verdict: G4 may open after fixes.** N2, N3 and N4 are fixed. N1 is fixed for a collector reached through a pipe and not for one reached through a socket (N5, must fix). PR #38 still keeps G4 closed (`Release()` is empty), so it is safe to merge.

### N1 to N4

| # | Finding | Result | Basis |
| --- | --- | --- | --- |
| N1 | Crash collector | Partly fixed | Probe in place of `ark-server` in the packaged units on Arch, 51 crashes per profile (filter kills, aborts, segfaults), marker in `AWS_SECRET_ACCESS_KEY`. Pipe collector: 0 of 102 collected, core flag clear, no marker in the exported journal. Control with `LimitCORE=0`: 102 of 102 collected, 102 journal entries with the marker. Socket collector: 102 of 102 collected (N5) |
| N2 | `Ready()` canaries | Fixed as asked | Drill: removing the handle rule alone, adding netlink and a static `nobody` user are refused in both profiles on all four. Still passing `Ready()` on Debian, both profiles: the filter cut down to the four probed calls, `SystemCallArchitectures=` reset, `AF_ALG AF_PACKET` added, `MemoryDenyWriteExecute=no` with `LockPersonality=no`. `evidence.md:46` says so and `threat-model.md:793` is narrowed |
| N3 | User keyrings | Fixed | Probe: `add_key` and `keyctl` children killed by SIGSYS in both profiles. `/proc/key-users` listed no key for the job UIDs after the jobs (3 per UID before the fix) |
| N4 | Large stderr | Fixed | `TestLargeStderr` passes. Real restic 0.20.0 through `capture`: 30,000 unreadable files, 9.3 MB on stderr, exit 3, not cancelled, result `partial backup` with the snapshot ID |

### Must fix before G4 opens

**N5. High: the one-byte core limit does not stop a collector that listens on a socket.** `packages/engine/profile.go:53-63`, `deploy/systemd/ark-engine-.service.d/isolation.conf:36`, `tests/engine/collector.sh:21`
- Read: Linux 7.0 `fs/coredump.c`. The one-byte guard is in `coredump_pipe` (lines 979 to 996). `coredump_sock_connect` (line 726) sets the limit to unlimited without reading it.
- Ran: packaged units on Arch, sandbox `core_pattern` set to `@<path>` with my own listener. All 102 crashes in the two jobs connected and delivered about 377 kB each, with the marker inside. Core limit 1/1, core flag set. With `@@<path>` and no listener, the kernel logged a failed connection for the same crashes, so that form skips the guard too.
- Gate: with the socket pattern, `Ready()` passed in both profiles and restic started (Debian).
- Who has one: systemd on Arch (263) and Fedora 45 (262.2) ships `systemd-coredumpd.service`. Its register unit sets `kernel.core_pattern=@@/run/systemd/coredumpd/kernel`, and the preset file in the Arch image enables it. It was disabled where I looked: the Arch image, an Arch workstation (systemd 262.2, pipe pattern) and the Fedora image after package install. Debian 13 and Ubuntu 26.04 do not ship it.
- Scenario: an operator enables that stock unit. Any crash of restic, or of the supervisor that holds the password and keys in memory, hands them to the collector. This is N1 again, and it needs no attacker.
- The drill cannot see it: `collector.sh:21` replaces the pattern with a pipe before the test. My re-check of `187f58a` did the same, so the fix I proposed then only covers pipes.
- Fix, tried: in `Ready()`, read `/proc/sys/kernel/core_pattern` and return `NoCore` when it is unreadable or begins with `@` (three lines after `profile.go:63`). The job can read the file in both profiles. With the change, both profiles refused under the socket pattern and passed under the pipe pattern, and the Debian drill passed. `backend/internal/app/uses_test.go:121` needs a second `Ready os.ReadFile` line; the surface test fails without it.
- Also: a socket case in `collector.sh` that requires the refusal, and the socket limit stated in `threat-model.md:799`, `evidence.md:18` and the host contract (`deploy/systemd/README.md:7`).
- Not run: systemd's own socket collector end to end. It did not start on the sandbox kernel (its requirement check failed).

### Can follow

**N6. Low: the accepted log leak is a channel, not 15 bytes.** `docs/security/threat-model.md:799`, `tests/engine/evidence.md:42`, `isolation.conf:22`
- Ran: packaged units on Arch. A child executed from a memfd and killed by the filter left an audit record in the kernel log whose `exe=` field held the memfd name, 200 bytes that the job chose. 104 crashes in under a second left 24 kernel lines (the rest were rate-limited), 3 of them with different chosen process names. The machine's journal stored them. Not run: a host with auditd.
- Scenario: a subverted restic writes keys to the kernel and audit log one record at a time. The 15-byte name cannot be closed from the unit. The path can.
- Fix, tried: add `memfd_create` to the denied calls. The child died at that call, no chosen path reached the log, and the Debian drill passed with backup and check. Then say at `threat-model.md:799` that every crash record carries a chosen name and that records repeat.

**Nits**
- `evidence.md:18` links `coredump.c#L924-L942` at v7.0. Those lines open a core file. The guard is at L979-L996.
- `c14561f` and `1670df0` name the review model in the commit header. `AGENTS.md` allows no AI attribution in commits. Use a neutral title when squashing.
- `packages/engine/engine.go:106`: leaving `cmd.Stderr` unset sends stderr to the null device without a copy loop. Optional, not tried.

### Checked, no finding

- Other ways to change the limit: `prlimit64` and `setrlimit` return EPERM. The x32 and `int 0x80` variants are killed with the packaged units. With `SystemCallArchitectures=` reset they return EPERM, the limit stays 1/1 and nothing is collected. `PR_SET_DUMPABLE=1` before an abort changes nothing. Children started with `execve` keep 1/1.
- restic and the Go runtime under the denials: backup and check ran in the full profile on all four. Side effect: reading limits through `prlimit64` is refused too, and the open-file limit stays at 1024 of 524288 because Go cannot raise it. Small fixtures only.
- Discarding stderr hides nothing from the result: the mapping uses the exit code and stdout, and the old code discarded the content as well. Endless stderr now runs to the deadline instead of cancelling.
- Drill at `d8bdb16`: passed on Debian, Ubuntu, Arch and Fedora, 16 refusals per profile on each. On Arch the control process was recorded and the collector was not called for either job.
- Archive `fbe83ea1…`, test binary `6a4fc989…` and `isolation.conf` `23960d25…` equal the evidence.
- Go: gofmt, tidy, vet, build, race tests for engine, egress, runner and `scripts/ci`, golangci-lint (0 issues), `TestA10Surface/phase-1-surface`, `TestA8Code/egress-only-one-client` and the secret scan all pass.
- House rules: no comment lines in the changed Go, shell or unit files; five Conventional Commit headers of at most 68 characters, no trailers.

### Acceptance criteria that changed

| # | Criterion | Result |
| --- | --- | --- |
| 6 | Host without namespaces | Met for the 16 overrides the drill runs |
| 7 | Secrets in no argument, log, error | Met with a pipe collector or none. Not met with a socket collector (N5) |

Limits: one shared kernel (7.0.0-44), privileged containers. The probe ran on Arch; the gate checks and both fix trials ran on Debian. The socket result comes from my own listener, not from systemd's collector. I did not boot a real host of any distribution.

## Third re-check of head `1e58c17`

Reviewer: Claude Fable 5.2, who did not write the fixes. Date: 2026-12-31. Compared `d8bdb16..1e58c17`, reran the drill on all four distributions (Arch with `ARK_ENGINE_ARCH_COLLECTOR=1`) and ran my own crash probe and socket listener inside the packaged units on Arch, in a disposable Boat sandbox (kernel 7.0.0-44).

**Verdict: G4 may open.** N5 and N6 are fixed and nothing that must be fixed remains. Two low findings can follow (N7, N8). PR #38 itself still keeps G4 closed (`Release()` is empty).

### N5 and N6

| # | Finding | Result | Basis |
| --- | --- | --- | --- |
| N5 | Socket collector | Fixed | Sandbox `core_pattern` set to `@<path>` with my own listener. Control, probe in place of `ark-server` without `Ready()`: 6 of 6 crashes (filter kill, abort, segfault in each profile) were collected, about 40 MB each, each with the marker, core limit 1/1. With the real `Ready()`: both profiles returned `NoCore` for `@` and `@@`, the crash children did not start and the listener got 0 connections. The handler checks before the listener is sent and before any credential is read (`runner.go:131`), the engine again before restic (`engine.go:151`) |
| N6 | memfd name in audit records | Fixed as asked | A child calling `memfd_create` died with SIGSYS in both profiles, core flag clear. All 4 audit records had `exe="/usr/lib/ark/ark-server"` and no chosen name. Also refused: executing a file in `/staging` and an `O_TMPFILE` there (EACCES), `memfd_secret` (fixed name, EACCES on execute), `PR_SET_MM_EXE_FILE` (EPERM). No other directory was writable. The record size at `threat-model.md:801` is still understated (N7) |

Nits from the second re-check: the `coredump.c` link now points at L979-L996, and stderr is left unset (`TestLargeStderr` passes, the full profile ran on all four).

### Can follow

**N7. Low: a segfault record carries far more than 15 bytes.** `docs/security/threat-model.md:801`, `tests/engine/evidence.md:49`
- Ran: packaged units on Arch, both profiles, pipe pattern. A child with the default SIGSEGV action jumped into a read-only mapping of a `/staging` file. The kernel log line held the file's name (191 characters that the job chose) and a `Code:` line with 64 bytes of the mapped content. A second child jumped into a data page holding its `AWS_SECRET_ACCESS_KEY` value, and the `Code:` line held that value in hex.
- Rate: 40 such crashes in 0.25 s left 10 records, the limit of `printk_ratelimit` (10 per 5 s).
- The machine's journal stored the lines. The drill's marker search reads text and does not match the hex form (0 matches).
- Scenario: a subverted restic writes its keys to the kernel log in one record. With the process name alone it needed three. An unmodified restic does not produce this line, because the Go runtime handles SIGSEGV itself (read, not run).
- I missed this in the second re-check. The fixes did not introduce it, and the unit cannot close it.
- Fix: say at `threat-model.md:801` and `evidence.md:49` that a record can carry the process name, a file name of up to 255 bytes and 64 bytes of job memory. Optional host line in `deploy/systemd/README.md`: `debug.exception-trace=0`. Tried: with it the segfault and `Code:` lines were gone, and the audit and core-limit lines with the 15-byte name remained.
- Not run: a host with auditd or with audit rules on `execve`, which record arguments.

**N8. Low: CI does not run the socket refusal.** `.github/workflows/ci.yml:123`, `tests/engine/machine.sh:120`, `tests/engine/collector.sh:9`
- Read: the `@` and `@@` cases run only with `ARK_ENGINE_ARCH_COLLECTOR=1`. CI and `maid test-engine` run without it, so they cover the unreadable pattern (`InaccessiblePaths`) and not the socket branch at `profile.go:65`. Not run as a mutation.
- Fix: set the flag on the CI step, whose runner is disposable, or move the two socket cases out of the collector gate.

**Nits**
- `packages/engine/result.go:33`: a socket pattern is reported as "locked one-byte core limit required". Name the pattern in the text or in the host contract.
- `evidence.md:48` says the N5 and N6 fixes still need independent review. Update it after this re-check.
- `c14561f` and `1670df0` still name the review model in the commit header. Use a neutral title when squashing. The six new commits do not.

### Checked, no finding

- Drill at `1e58c17`: passed on Debian, Ubuntu, Arch and Fedora, 17 overrides refused per profile on each. On Arch both socket patterns were refused, the control process was recorded and the collector was not called for either job.
- Patterns that must keep working: `core`, `/tmp/core.%p`, `|/bin/false %P`, the sandbox's apport pipe and a pattern with a space before `@` all passed `Ready()`. The crash children died without the core flag and the listener got nothing.
- Archive `38eba7aa…`, test binary `1a521611…` and `isolation.conf` `7a33e3f6…` equal the evidence.
- Go: race tests for engine, egress, runner and `scripts/ci`, vet, gofmt, golangci-lint (0 issues), `TestA10Surface/phase-1-surface` and `TestA8Code/egress-only-one-client` all pass.
- House rules: no comment lines in the changed Go, shell or unit files; six Conventional Commit headers of at most 59 characters, no trailers, no model names.
- Documented and unchanged: a pattern switched to a socket during a job is not seen (`deploy/systemd/README.md:18`, `threat-model.md:799`). Not rerun with a real job; the control above shows the kernel still collects when the gate is not in the way.

### Acceptance criteria that changed

| # | Criterion | Result |
| --- | --- | --- |
| 6 | Host without namespaces | Met for the 17 overrides the drill runs and the two socket patterns on Arch |
| 7 | Secrets in no argument, log, error | Met for an unmodified restic with a file or pipe pattern; socket patterns are refused. A subverted job can still write to the kernel log, which is accepted; N7 corrects its size |

Limits: one shared kernel (7.0.0-44), privileged containers. My probes ran on Arch only. The socket result comes from my own listener, not from systemd's collector. No host with auditd, no real host of any distribution. Swap was not assessed (`MemorySwapMax` is infinity in both units).
