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

## Re-check of head `7e5924a`

Reviewer: Claude Fable 5.2. Date: 2026-12-31. Range: `43cb1d6..7e5924a`.

**Verdict: merge**, as a squash so the commit bodies of finding 3 go away. Findings 1 and 2 are fixed. Four new findings are low and can follow.

### Findings of the first review

| # | Finding | Result | How verified |
| --- | --- | --- | --- |
| 1 | Lost answer to a take keeps the bucket reserved | Fixed | Own proxy: the commit arrived, its answer was dropped. The job ran once (15 requests, 1 attempt), the place was free, and the same server ran the next test and a job of another organization |
| 2 | Lost answer to a result stores a false late result | Fixed | Own proxy: the answer to the commit of the result was dropped. The server reported once more, the job stayed `succeeded`, `late_results` stayed empty, no line "came after its lease" |
| 3 | Commit bodies over 100 characters | Open, as agreed | `conventional-commits` still fails on this head |
| – | Lease check without a test | Fixed | Removing it, or moving it back before `credential.Open`, fails `jobs_test.go:161` |
| – | Retry of a report without a test | Fixed | One try only fails `job-result-without-answer` |
| – | Limits without a test | Fixed | 1000 times longer fails `jobs_test.go:107` and `jobs_test.go:344` |
| – | Recent sign-in by the clock of the server | Partly | The comparison uses the database clock, the sign-in time does not: new finding 2 |
| – | Two faults caught only by the time limit | Fixed | A lock of a living process taken as proof panics in 4 s. A take without the lock fails `jobs_test.go:309` |
| – | Limit for an organization equals two slots | Open | Not changed |
| – | Readiness says "tested" | Fixed | Both findings have tests |

### New findings

1. **Low: a stop can take 20 s.** `backend/internal/jobs/worker/worker.go:90`. With the take's commit held back, a stop during a look took 20.0 s on both versions; `stopping` is read before the look, so a second full look follows. Fix: decide after the look, `if err == nil || ctx.Err() != nil { return began }`.
2. **Low: recent sign-in mixes two clocks.** `backend/internal/identity/signin.go:140`, `backend/internal/authz/principal.go:85`. A database clock 61 minutes ahead gave 403 `recent_sign_in_required` right after sign-in: `authenticated_at` is written with the server's `time.Now()` and compared with `clock_timestamp()`. Fix: write it with the database clock in `sessions.go:64`, or correct the threat model sentence.
3. **Low: the clock of the request guard has no test.** `backend/internal/httpapi/router/guard.go:117`. With the guard on the server clock the package passed. `providers.go:321` sends the provider request before the second check. Fix: a provider test from a server whose clock is behind that asserts the provider got no request.
4. **Low: `internal/app` is close to the CI limit.** `.github/workflows/ci.yml:104`. 446.6 s on PostgreSQL 18 and 326.4 s on 16 against 600 s; the fixes did not make it slower. Fix: raise the limits or split the package.
5. **Note, not from this change: a connection that dies silently keeps the organization locked.** `backend/internal/jobs/queue/take.go:46`. `take` waits for that lock without a limit; an `idle_in_transaction_session_timeout` on the pool would bound it.

### Regressions looked for

- A slot blocked forever while the database is away: not a regression; after the line came back the job ran or ended.
- Organization lock across a network wait: no, `Began` holds it for one `SELECT` (`attempt.go:47`).
- A stop racing a real result: not seen; a stop after a lost take answer ended the job as `cancelled` with 0 requests.
- A look that runs a job of another server: no, the look asks for its own attempt ID (`attempt.go:52`). Two servers with the commit dropped: the job ran once.

### What ran

Sandbox with Go 1.26.12, PostgreSQL 18.7 and 16.16. Eight tests with my own proxy passed with the race detector on both versions. The two new tests passed 4 times in a row on 18.7. Of 20 planted faults, 19 were caught and 1 survived (new finding 3). Taken from CI at this head: both test jobs, web, scan, recovery and verify. Not run: real S3 servers, the whole package on 16 in the sandbox, a stop signal to a real process, a silent network cut longer than TCP keepalive, file locks on a network file system.
