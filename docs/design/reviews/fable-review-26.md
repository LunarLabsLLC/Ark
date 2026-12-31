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
