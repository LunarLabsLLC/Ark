# Fable review of #27 (PR #40), job queue

Reviewer: Claude Fable 5.2, who did not write the code. Head reviewed: `43cb1d6`. Date: 2026-12-31.

**Verdict: merge after fixes.** The rules of the baseline hold: no job ran twice, no place came back early, and no late result changed anything. Two defects appear when the acknowledgement of a commit is lost, and one CI check fails.

## Must fix before merge

1. **Medium: a lost acknowledgement of a take leaves a bucket reserved on a live server.** `backend/internal/jobs/queue/take.go:21`, `backend/internal/jobs/worker/worker.go:67`
   - Ran: a TCP proxy between one server and PostgreSQL 18.7 forwarded the `commit` of the take and dropped its answer. The job was `running` with no request to the storage. After its lease it was `unknown`. The same server swept four times and ran a job of another organization, and the place stayed reserved. The next test of that storage stayed `queued`. A restart on the same data directory freed it.
   - Scenario: a restart or failover of PostgreSQL, or a broken connection, at the moment of a take. The server is alive, so it is never recorded as gone, and it does not know the attempt, so it never reports.
   - Fix: choose the ID of the attempt before the transaction. After an error, look it up until the database answers, and run the job if it exists. On shutdown end it as cancelled with a context that is not cancelled.

2. **Medium: a lost acknowledgement of a result records it twice, once as late.** `backend/internal/jobs/queue/attempt.go:63`, `backend/internal/storages/probe/run.go:56`
   - Ran: the same proxy dropped the answer to the `commit` of the result. The job was `succeeded`, and 5.5 s later it also had a late result `succeeded`. The server logged that the result came after its lease.
   - Scenario: the contract calls `late_result` what the server reported after its lease had ended. This row is false and nobody can change it.
   - Fix: keep a late result only when the attempt is open or `lost`, and let `end` return without a log line when its own result is already stored.

3. **CI check `conventional-commits` fails.** The bodies of `15653fb` and `9c15490` have lines of 225 and 297 characters; the limit is 100.

## Can follow

- The lease check before each request (`run.go:131`) has no test: without it the whole `internal/app` package passes. It repeats `Renew` from the transaction before it. Remove it, or move it after `credential.Open` with a test.
- The retry of a report (`run.go:56`) has no test: with one try only, the whole package passes. Without the retry a failed report leaves the place reserved on a live server.
- The limits of 2 and 30 minutes (`queue.go:23`) have no test: a thousand times longer passes.
- Recent sign-in at the take compares with the clock of the server (`authz/principal.go:82`). With several servers the answer depends on the server.
- A lock of a living process taken as proof, and a take without the lock of the organization, are caught only by the time limit of the test run.
- The limit for an organization equals the two ordinary slots of one server, so on a single server one organization can fill both.
- `docs/readiness.md` marks the queue as tested. Use ◐ until findings 1 and 2 have tests.

## Acceptance criteria

| # | Criterion | Result | Basis |
| --- | --- | --- | --- |
| 1 | Threat model first, rows, A10 entries | Met | Read `b8007b6` and the diff |
| 2 | Two servers never run a job twice, neither ends the test of the other | Met | Ran `job-taken-once` and `audit-crash-after-intent`; a missing second look was caught |
| 3 | The 20 tests of #9 still pass | Met | CI on PostgreSQL 16 and 18; the package passed in the sandbox on 18.7 |
| 4 | Lost lease is `unknown`, place reserved until end and real state | Met; finding 1 keeps it reserved too long | Ran |
| 5 | A result for a closed attempt is kept and changes nothing | Met; finding 2 also keeps a result that was in time | Ran |
| 6 | A right that ends while the job waits | Met | Ran; a missing recent sign-in was caught |
| 7 | A crash between intent and result leaves an open intent | Met | Ran `job-intent-and-result` |

## What ran

Sandbox with PostgreSQL 18.7 and Go 1.26.12. The eleven job tests passed with the race detector. Two new tests with the proxy failed as written above. Of 18 planted faults, 14 were caught and 4 survived: the lease check, the retry of the report and the two limits. Read only: the migrations, the docs and the contract. Taken from CI: the full suite on both versions, web, scan and recovery. Not run: PostgreSQL 16, a stop signal during a take, and file locks on a network file system.
