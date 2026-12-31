# Fable review of #28 (PR #42), recovery kit and first repository

Reviewer: Claude Fable 5.2, who did not write the code. Head reviewed: `8588f19`. Date: 2026-12-31.

**Verdict: merge after fixes.** G1 and G4 stay closed: both `Release()` lists are empty and approvals exist only in test files. No password or key reached a log, argv, an audit event, a plain column or a second response. One check can be defeated by the attacker it is meant to find, and two claims have no test.

## Must fix before merge

1. **Medium: a full `keys/` folder hides a foreign key file.** `backend/internal/storages/s3/s3.go:84`, `backend/internal/platform/egress/egress.go:23`, `backend/internal/repositories/work.go:136`, `backend/internal/repositories/keyfiles.go:37`
   - Ran: own test on the head, against the S3 stand-in of the test suite. A ready repository got one foreign key file and 1200 objects with names of 900 characters below `keys/`. The check ended `failed` with `no_answer`. `unknown_key_files` stayed empty and the time of the last check stayed the one from before. The foreign file was never named.
   - Scenario: Ark asks for 1000 names in one answer. With long names the answer is larger than the 1 MiB limit of the egress client, so the list cannot be read. Whoever can write below `keys/` adds a key file and the filler objects. Every later check looks like a network fault, and the repository and the inventory keep saying that no unknown key file exists.
   - Fix: ask for 100 names in one answer, so the existing path "not all names seen, report `other`" applies. When the list cannot be read at all, store `other` and the time of the check instead of keeping the old clean result. Add this case as a test.

2. **The refusal of virtual-host addressing has no test.** `backend/internal/repositories/place.go:56`
   - Ran: with the condition switched off, the whole `internal/app` package passes (282 s). No test file contains `addressing_unsupported`.
   - Scenario: a later change removes or inverts the check, and Ark creates a repository in a storage it says it refuses.
   - Fix: one case in `TestG1`: order a repository in a storage with `virtual_host`, expect 409 `addressing_unsupported` and no request to the storage.

3. **The CI job `kit` is not a required step.** `.github/workflows/ci.yml:131`, `scripts/ci/workflow_test.go:41`
   - Ran: with the step `tests/recovery/run-kit.sh debian` replaced by `echo skipped`, `go test ./scripts/ci/` passes.
   - Scenario: `kit-cold-restore` is removed or skipped and no check fails.
   - Fix: add `"kit": {"tests/recovery/run-kit.sh debian"}` to `required`.

## Can follow, before G1 opens

- **G1's own list is not pinned shut.** `backend/internal/repositories/gate/gate.go:16`, `gate_test.go:24`. Ran: with `Release()` returning an approval for the pinned restic on MinIO, every package passes (312 s). G1 is closed today only because `engine.Release()` is empty. The case "what a release has" fails once G4 opens, so the fault is caught late. Fix: assert that `gate.Release()` is empty; the pull request that opens G1 removes the assertion on purpose.
- **A unit that never started uses up the name.** `backend/internal/repositories/creation.go:50`, `backend/internal/runner/runner.go:69` and `:121`. The state is set to `failed` before the engine is asked, and `no_unit` means both "never connected" and "lost after the start". Seen in a fault run: the engine refused and the repository was `failed` with `engine_unavailable`. If `ark-engine-create.socket` is not enabled, every attempt uses up a name and the storage can never be removed. Fix: a separate code for "not connected", mapped to `cancelled`.
- **No page shows the password yet.** The pull request changes no web file. The API half of the criterion is met and tested (`repositories_test.go:200`). History and the back-forward cache need a browser test when the page exists.
- **Timeout of 15 minutes: right for now.** The step "Test" took 485 s on PostgreSQL 18 in CI, 81% of the old limit. In the sandbox `internal/app` took 766 s with the race detector. The job limit of 20 minutes keeps Go's limit first, so a stuck test is still named. One package holds almost all of the time; split it before the limit is raised again.
- Nits: both identities may list the whole bucket (`backend/internal/storages/bucket/operator.go:49`), acceptable with one storage per bucket. The reader policy in `docs/recovery/restore-without-ark.md:22` leaves out the Deny statement that Ark prints.

## Acceptance criteria

| # | Criterion | Result | Basis |
| --- | --- | --- | --- |
| 1 | Threat model first, rows, A10 entries | Met | Read `2cff5c0`, the first commit, and the diff |
| 2 | Two first deliveries, one beside a creation: one wins | Met | Ran; removing the unique index was caught |
| 3 | Second delivery refused, also with another generation, except D1 | Met | Ran; `CHECK (generation = 1)` and void only before acceptance, read |
| 4 | No repository before acceptance, no acceptance from another account | Met | Ran; both faults caught, the foreign key in the database also refuses |
| 5 | Nothing from cache, history or a second request | Met for the API | Read and ran; no page exists yet |
| 6 | Two repositories made by Ark pass the cold restore with each password | Met | Ran on Debian and MinIO; a planted wrong password failed |
| 7 | A dump opens nothing, a moved sealed password is refused | Met | Ran; sealing without the row was caught |
| 8 | A killed creation keeps the place, never a second repository | Met | Ran; three faults caught |
| 9 | A key file Ark did not make is reported | Met in the plain case | Ran; finding 1 defeats it |
| 10 | Evidence file linked by the pull request that opens G1 | Not due | G1 stays closed; the evidence reproduced |

## What ran

Sandbox with 4 vCPU and 8 GB, Go 1.26.12, PostgreSQL 18.7 and 16.16.

- Every package passed with the race detector except `TestStorageServers/ceph-real`: the Ceph container exited with 250 in the sandbox. `internal/app` passed without that test (568 s).
- Of 21 planted faults, 18 were caught. Three survived: findings 2 and 3 and the G1 list.
- Kit drill on Debian and MinIO: passed with 0 differences and the same result rows as the committed evidence. The checksums of `engine-test`, `kit-test` and the archive equal the evidence. With a daily password in the place of the recovery password the drill failed with 5 differences.
- PostgreSQL 16.16: the kit, repository, sealing, migration and job tests passed (97 s).
- Read only: migration 0007 and the rights, the three unit files, the threat model, the guide, and 11 of the 12 evidence files. Taken from CI on this head, all passing: Ceph, VersityGW, `kit`, `recovery`, `scan`, `web`, both test jobs. Not run: the other three distributions of the drill.

Checked without a finding: sealing is bound to table, column and row, and the application's database user cannot change the organization of a row. The unit `ark-engine-create` has the isolation of the check unit. No code comments in the added lines. Six Conventional Commits by `ohemilyy`, no AI names.

## Re-check of head d5159ba

Reviewer: Claude Fable 5.2. Date: 2026-12-31. Range: `8588f19..d5159ba`, seven commits.

**Verdict: merge.** The three must-fix findings are fixed and each fix has a test that fails without it. G1 and G4 stay closed. One new low finding and three nits can follow before G1 opens.

### Earlier findings

| Finding | Result | Basis |
| --- | --- | --- |
| 1. A full `keys/` folder hides a foreign key file | Fixed | Ran my own test again: 1200 names of 900 characters after the foreign file give the foreign name and `other`, before it `other`. An answer larger than 1 MiB, an answer that is no list, a refused list and no answer all give `other` and a new check time. Faults "1000 names again" and "keep the old result" were caught |
| 2. The refusal of virtual-host addressing has no test | Fixed | With the refusal switched off, `TestG1` fails at `repositories_test.go:270` |
| 3. The CI job `kit` is not a required step | Fixed | With the step replaced by `echo skipped`, `scripts/ci` fails at `workflow_test.go:101` |
| G1's own list is not pinned shut | Fixed | With an approval in `Release()`, the gate test fails at `gate_test.go:14` |
| A unit that never started uses up the name | Fixed for a failed connection | A failed dial ends as `cancelled` and the name is free. A unit that is lost after the connection still ends as `failed`. Four faults were caught. A unit cannot send the new code: `Valid` refuses it |
| The reader policy leaves out the Deny statement | Fixed | Read: the guide equals `bucket/operator.go:47-51` |

Unchanged: no page shows the password yet.

### New findings, can follow before G1 opens

- **Low: a check without a complete list replaces the named result.** `backend/internal/repositories/keyfiles.go:37`, `:98`, `:107`, `packages/contracts/openapi.yaml:4131`
  - Ran: a repository with a foreign key file and without its recovery key file named both. After one check without an answer, the repository and the inventory said `other` and no missing file. The next check with an answer named both again.
  - Scenario: the alarm stays and the audit event keeps the names. But "missing: none" is stored although nothing was compared, and the contract says "when they were compared last".
  - Fix: without a complete list, keep `missing_key_files` and the earlier names and only add `other`. Or say in the contract that `missing_key_files` is empty whenever the list was not complete.
- Nit: on MinIO one object below `keys/` with a control character in its name gave an answer with status 200 that Ark could not read. On the stand-in such an answer ends as `other`, so this is safe, but the foreign file is never named. `backend/internal/storages/s3/s3.go:179`. The S3 option `encoding-type=url` exists for such names; not tried here.
- Nit: the stand-in does not escape names in XML, MinIO and VersityGW do. `backend/internal/storages/s3/s3test/s3test.go:297`. Both ways end as `other`.
- Nit: the table of limits has no row for 100 names in one answer. `docs/security/threat-model.md:1925`.

### What ran

Sandbox with 4 vCPU and 8 GB, with Postgres, MinIO and VersityGW from the compose file.

- With the race detector, the packages `runner`, `engine`, `repositories`, `gate`, `s3`, `egress` and `scripts/ci` passed, and so did `TestG1` and `TestRepositories`.
- Of 13 planted faults, 13 were caught: the three survivors of the first review, and ten in the new code.
- Own test with 13 steps on the stand-in. No step with a foreign key file left the repository clean. Each check sent one request.
- Ark's client against MinIO and VersityGW: 150 names of 1000 bytes gave 100 names, marked as truncated, in 120 KB and 128 KB. 101 names of 1000 quote characters gave 512 KB and 524 KB, half of the limit of 1 MiB. Exactly 100 names gave a complete list.
- Taken from CI on this head, all passing: both test jobs, `kit`, `recovery`, `scan`, `verify`, `web` and the commit check. The step "Test" took 587 s on PostgreSQL 18 and 604 s on 16, of 900 s.
- Not run: the whole suite in the sandbox, Ceph, a dial that a server stop cuts off (read only), and names with `&` on the real servers, because Ark's signer was refused for them.

Checked without a finding: Ark asks for one page and never follows a continuation token, so nothing can loop. No code comments in the added lines. Seven Conventional Commits by `ohemilyy`, no AI names.
