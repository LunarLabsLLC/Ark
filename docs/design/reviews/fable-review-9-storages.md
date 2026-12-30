# Ark S3 storages · Independent review of #9

**Approved for the Phase 1 baseline · 2026-12-29.** No blocking finding. The 20 tests of [the #9 rows](/home/luna/Ark/docs/security/threat-model.md:648) exist under their names, pass, and each fails when its safeguard is removed. Nine points below are not blocking. Two of them are tests that should exist before #9 closes.

Claude Fable 5.2 wrote this as the review sub-agent. I reviewed the uncommitted tree on `main` at `f609edd`: `backend/internal/storages/`, [0003_storages.sql](/home/luna/Ark/backend/internal/platform/database/migrations/0003_storages.sql), the changed database, audit, transport and app files, the contract, the tests and the docs, against [#9](https://github.com/LunarLabsLLC/Ark/issues/9), A1 and A4 to A8 of [threat-model.md:106](/home/luna/Ark/docs/security/threat-model.md:106), [ADR 0002](/home/luna/Ark/docs/adr/0002-backup-engines.md), [s3.md](/home/luna/Ark/docs/integrations/s3.md), [data-model.md](/home/luna/Ark/docs/architecture/data-model.md) and the standard of [the #8 review](/home/luna/Ark/docs/design/reviews/astra-review-8-accounts.md). The newest file of the change is from 22:31 local time, the newest backend file from 22:25, and the first sandbox run began at 22:48, so every run saw the same code. Findings are from reading the code unless they say "ran".

## Blocking findings

None.

## What I looked for, and what I found

| Focus | Result |
| --- | --- |
| Cross-tenant bucket access | **Holds.** A storage can only name a bucket that the operator recorded for this organization: [registration.go:65](/home/luna/Ark/backend/internal/storages/registration.go:65), and again by the foreign key `(bucket_owner_id, organization_id, provider)` at [0003:60](/home/luna/Ark/backend/internal/platform/database/migrations/0003_storages.sql:60). Every read and change of a storage is scoped by the organization of the grant. A test can address one key only, because [run.go:105](/home/luna/Ark/backend/internal/storages/probe/run.go:105) overwrites the object of every request |
| A6 under races | **Holds, ran.** Two organizations and four registrations at once give one record and one storage under all three isolation levels. A conflict, a removal or a failed credential that commits while `open_credential` waits for its lock opens nothing. I ran that last case with a temporary test, see [below](#what-ran) |
| Operator command | **Holds, ran.** [config.go:82](/home/luna/Ark/backend/internal/platform/config/config.go:82) reads `ARK_MIGRATION_DATABASE_URL_FILE` alone. The built binary, started with that one variable, recorded a conflict while the server held a test, and the same command with the application's user was refused. The server's own connection is the application user and no member of the owner ([buckets_test.go:355](/home/luna/Ark/backend/internal/app/buckets_test.go:355)) |
| Sealing and secrets | **Holds.** Sealed to table, column and row at [credential.go:80](/home/luna/Ark/backend/internal/storages/credential/credential.go:80). All three parts of a key are `secret.Secret` and are in no answer, event or log line. Errors of the storage client reach the log through `fault.Describe`, which has fixed words. One kind of foreign text is kept on purpose, see [N4](#later-hardening) |
| Intent and unknown | **Holds, ran.** The intent and the row of the test are one transaction. Every end goes through `WHERE state = 'running'` in the transaction that writes its event, so a test has one result. A time-out is `no_answer` and never a refusal |
| A7 probes | **Holds.** The only way past a step that must be refused is `403` with `AccessDenied` at [s3.go:96](/home/luna/Ark/backend/internal/storages/s3/s3.go:96), after the lock of this version was asked and both credentials read it. A passed test leaves two versions and one delete marker, compared with the list of both real servers |
| Egress | **Holds.** [app.go:138](/home/luna/Ark/backend/internal/app/app.go:138) gives the storage client the same client as the sign-in providers. Keep-alives are off at [egress.go:65](/home/luna/Ark/backend/internal/platform/egress/egress.go:65), so each request connects and is checked again. No redirect is followed, the answer ends at 1 MiB. A tenant cannot choose an address at all: it must be one the operator recorded |
| SigV4 | **Holds, ran.** [sign.go:19](/home/luna/Ark/backend/internal/storages/s3/sign.go:19) matches three signatures of the AWS documentation, and MinIO and VersityGW accepted it with path and host addressing, MinIO with a session token. Bucket, prefix and region allow only characters that need no percent-encoding ([names.go:16](/home/luna/Ark/backend/internal/storages/bucket/names.go:16)) |
| Locks during slow requests | **Acceptable.** One request holds a share lock on its credential, storage and bucket record for at most 10 seconds ([run.go:115](/home/luna/Ark/backend/internal/storages/probe/run.go:115)). The operator command waits that long, which is what A6 asks for. A removal waits too, and holds the lock of its organization meanwhile. The request transaction takes no lock after these three, and `audit_events` has no foreign key, so I found no cycle |
| The `_opener` role | **Holds.** `migrate` refuses it when it can sign in or has an administrator's attribute (ran, [relation_test.go:94](/home/luna/Ark/backend/internal/app/relation_test.go:94)). The start check refuses an application user that is a member of the function's owner ([rights.go:175](/home/luna/Ark/backend/internal/platform/database/rights.go:175), from the code). One gap in what `migrate` checks, see [N7](#later-hardening) |
| Code comments | None in the new or changed Go, SQL, YAML and task files |
| Later phases | Absent. No route, command or table beyond the list in [threat-model.md:309](/home/luna/Ark/docs/security/threat-model.md:309). No lock is set, no version deleted, nothing listed, no repository made |

## Evidence for the 20 tests

"Fails without" names the change I made in the sandbox copy that made this test fail. Every test passed on the unchanged tree.

### A1, A4, A5

| Test | What it does | Fails without |
| --- | --- | --- |
| `authz-revoked-before-task` | Both workers are held, a third test waits, then the role, the membership or the session ends. 0 requests, `stopped / right_ended`, events `intent` and `refused`. A control passes. Three isolation levels | The rights check at the start of the task |
| `audit-crash-after-intent` | A second server starts on the same database while the first hangs in request 6. `unknown`, one event with the request ID and address of the order and the actor `unknown`, two sweeps add nothing, one test row, the next test takes a new name | Ending lost tests at the start. **Not** without the save before each request, see [N1](#before-9-closes) |
| `secret-unknown-in-answer` | A marked secret in headers, code, message, key and ETag, at each of the 15 requests, eight kinds of answer. Searched in answers, logs, metrics, database and audit log | The fixed list of codes |
| `credential-as-application` | The real application user opens through the function and gets the right key. 13 direct ways to the column or the function are refused, another user is refused, temporary tables of the same names change nothing, conflict, failure, end and removal open nothing | The conflict check in `open_credential` |

### A6

| Test | What it does | Fails without |
| --- | --- | --- |
| `bucket-zero-requests` | Ten cases, each refused with the same answer by save and by check, storages unchanged, three aliases refused by the operator command, 0 requests | Comparing the owner of the bucket |
| `bucket-two-at-once` | Two `record-bucket` at once give one record, four registrations give `201 409 409 409`. Three isolation levels | The look for a storage in the bucket. Explicit `READ COMMITTED` |
| `bucket-owner-change` | No route. Seven changes by SQL: permission denied as the application, refused by trigger as the owner. `record-bucket` and `forget-bucket` refuse, and `record-bucket` still refuses after the storage is removed | The trigger `bucket_owners_stay` |
| `bucket-conflict-stops` | A conflict and a removal after 1, 4, 9 and 14 requests: exact request count, `credential_closed`, two events, no credential opens. Then a conflict during request 3 waits for it. Three isolation levels | The conflict check in `open_credential` |
| `credential-ends-while-waiting` | The end passes while the opening waits for a row lock. 0 requests. Three isolation levels | `clock_timestamp()` after the lock |
| `operator-record-as-application` | 17 statements refused with permission denied, an unknown address and one of another provider refused by foreign key and by route | The foreign key to a recorded address. The read-only grant on `bucket_owners` |
| `bucket-without-pbs-answer` | No storage and no usable check without the statement, a storage after it | The condition on `pbs_statement` |
| `operator-conflict-while-serving` | The built `ark-server record-pbs-bucket` with only the migration variable, beside a serving server and a held test. Exact request count, the password is not in the output, the server's connection is the application user and no member of the owner | The conflict check in `open_credential` |

### A7

| Test | What it does | Fails without |
| --- | --- | --- |
| `storage-only-own-objects` | An error and a lost connection at each of 15 requests. Every request is on `<prefix>ark-test-<26>/object`, with six known questions, and a lock question is always a `GET` | One object for every request. A new random name |
| `storage-reader-can-delete`, `storage-reader-can-write` | The fact is stored, the credential is `failed`, and the database refuses to make it `current` or `previous` | The verdict for an allowed action |
| `storage-one-key` | Refused at registration with the field named. The key of maintenance entered later for the reader fails as `reader_can_write` | The comparison of the two key IDs |
| `storage-can-delete-versions` | The five storages of the baseline in seven cases | The question for the lock (cases 2 and 4). The verdict for an allowed deletion |
| `storage-timeout-is-not-refusal` | Eleven answers at requests 10 to 13: `no_answer` or `refusal_unclear`, credentials untested, exact request count | Three changes, one for each of: any 4xx counts, no answer counts, 5xx counts |
| `storage-test-interrupted` | The server stops during request 7. `stopped / interrupted`, credentials untested, three things left with two named, a new name next time, and what a passed test names equals what the server keeps | A new random name. Naming the version |
| `storage-foreign-credential` | `open_credential` with another or an unknown organization gives nothing. Five routes with a foreign storage ID and a foreign credential ID answer like an unknown one, 0 requests | The organization in the lookup of the test |

`TestStorageServers` runs eight buckets on real MinIO and seven on VersityGW, and compares what each test names with the version list of the server. It is not one of the 20. The other "every route" tests of #8 take in the ten new routes: outsider, role table, recent sign-in, audit, secrets and surface. Ordering a test without a recent sign-in makes `recent-sign-in-every-sensitive-route` fail.

## What ran

All in the boat sandbox `ark-review-9`, through `ARK_BOAT_BOX=ark-review-9 scripts/boat.sh '<command>'`, with Go 1.26.12, PostgreSQL 18.7, the MinIO and VersityGW images of [docker-compose.test.yml](/home/luna/Ark/deploy/compose/docker-compose.test.yml). The sandbox is deleted.

- `maid services-up`, then `ARK_TEST_DATABASE_URL=... go test -race -count=1 -timeout 20m ./backend/...`: exit 0, every package `ok`.
- `go test -v -run 'TestA1Storages|TestA4Storages|TestA5Storages|TestA6|TestA7'`: all 20 names `PASS`, none skipped.
- The storage tests three more times with the race detector, `-count=3`: `ok`.
- `gofmt -l`, `go vet ./backend/...`, `golangci-lint run ./...`: clean, 0 issues. `git diff --check`: clean.
- **29 changes to the sandbox copy, one at a time.** 23 make the named test fail as the tables say. One, the whole save removed, fails two tests only through their pause. Five make no test fail, see N1 and N2.
- **A temporary test for the opening.** The owner changes a row and does not commit, the application calls `open_credential`, PostgreSQL shows the wait, the owner commits. For a conflict, a removal and a failed credential: nothing opens.
- **A temporary test for the save.** A test hangs in request 6, the sweep ends it as `unknown`, then the request is released. On the unchanged tree: the test names `version` and `unfinished_upload` with their IDs, the storage gets no seventh request, and the events are `intent` and `unknown`.

I did not run PostgreSQL 16, the scans, the image and the SBOM of `maid ci`, the web tasks, or CI on GitHub. N3 to N9 are from the code and were not reproduced.

## Not blocking

### Before #9 closes

- **N1 · Nothing fails without the save before each request.** [run.go:102](/home/luna/Ark/backend/internal/storages/probe/run.go:102) does two things. It stores what a request may leave before the request goes out, and it stops a test that something else has ended ([run.go:94](/home/luna/Ark/backend/internal/storages/probe/run.go:94)). Both work, see the temporary test above. **No test of the repository notices when either is gone.** Without the stop, a test that the sweep ended as `unknown` sent all 15 requests. Without the store, the same test named nothing that it left. Removing the whole save makes `bucket-conflict-stops` fail only because its pause waits on that statement. **Fix:** [`a test that hangs`](/home/luna/Ark/backend/internal/app/storage_tasks_test.go:153) holds request 2 and ends at the release. Hold a request after the first write (I used 6), check what the test names as left after the sweep, then release, wait, and check that no further request arrives and the events stay two. `audit-crash-after-intent` does count 6 requests, but it stops the server right after the release, so it passes without the stop too. A4 says "unknown", A7 says "what is left is named", and this is where the two meet.
- **N2 · Three verdicts have no failing test.** Each of these changes passes every storage test: a first version that is gone after a refused deletion counts as there ([steps.go:290](/home/luna/Ark/backend/internal/storages/probe/steps.go:290), step 4 of A7), the content that is read is not compared ([steps.go:219](/home/luna/Ark/backend/internal/storages/probe/steps.go:219)), and the same version ID twice counts as versions ([steps.go:110](/home/luna/Ark/backend/internal/storages/probe/steps.go:110), step 1 of A7). **Fix:** three kinds for the test server: one that answers `AccessDenied` and deletes, one that returns other content, one that repeats a version ID.
- **N3 · Two sentences that do not match the code or the issue.**
  - [s3.md:51](/home/luna/Ark/docs/integrations/s3.md:51) says a test cut off by a restart ends as "unknown". After a stop with a signal the running test ends as `stopped / interrupted`, as [storages_test.go:216](/home/luna/Ark/backend/internal/app/storages_test.go:216) expects. "Unknown" is for a crash and for tests that still waited.
  - #9 asks for tests against Ceph RGW and for storage classes. ADR 0002 [plans VersityGW](/home/luna/Ark/docs/adr/0002-backup-engines.md:156) and lists Ceph RGW as not checked, the code refuses it by name, and s3.md says storage classes are not found out. The code follows the ADR. The text of the issue should say so before it is closed.

### Later hardening

- **N4 · Version and upload IDs are foreign text that Ark keeps.** [s3.go:176](/home/luna/Ark/backend/internal/storages/s3/s3.go:176) allows up to 1024 characters of `[A-Za-z0-9._~+/=-]`. They go into `storage_tests`, the answers and the audit log, which nothing can delete. A server that puts a secret of that shape there, for example by echoing a header of the request, is not caught. `secret-unknown-in-answer` plants its marker in headers, codes, messages and the ETag, and not here. The storage is the tenant's own, so the reach is the tenant's own members and the instance audit. **Fix:** refuse an ID that contains one of the three key parts of that request.
- **N5 · A new key that lacks a right takes the tested state from the key in force.** [run.go:189](/home/luna/Ark/backend/internal/storages/probe/run.go:189) calls `Distrust` for `right_missing`, and [credential.go:151](/home/luna/Ark/backend/internal/storages/credential/credential.go:151) changes the `current` credential of that identity, also when the test ran with a newer untested one. The key in force becomes `previous` and no test picks it again. A new key that can do too much is handled the other way: [storage_tasks_test.go:382](/home/luna/Ark/backend/internal/app/storage_tasks_test.go:382) expects the key in force to stay. Nothing uses a credential in Phase 1, so this refuses too much and never too little. **Fix:** distrust the `current` one only when it is the one that was tested.
- **N6 · One organization's slow storage delays the tests of all.** Two workers and 20 running tests are for the whole instance ([probe.go:34](/home/luna/Ark/backend/internal/storages/probe/probe.go:34)), ten tests in an hour for each organization. A storage server that answers each request just inside its 10 seconds makes a test take the full two minutes. Two such organizations fill the 20 places, and every other one gets `429 too_many_storage_tests` for up to about 20 minutes of each hour. It needs ten buckets that the operator recorded on a server the tenant controls. **Fix:** at most two running tests for one organization.
- **N7 · `migrate` checks the attributes of an existing `_opener` role, and not its memberships.** [rights.go:122](/home/luna/Ark/backend/internal/platform/database/rights.go:122). A third database role that is a member of it can read the sealed column and change the settings of the function, because [a member can use the rights of the role](https://www.postgresql.org/docs/18/role-membership.html). The application user is checked at every start, so this needs a role that somebody else made. **Fix:** refuse an opener with any member except the user of the migrations, and with a membership of its own.
- **N8 · A lost database session lets one request go out without the locks.** The share locks live in the session of [run.go:107](/home/luna/Ark/backend/internal/storages/probe/run.go:107). When PostgreSQL ends it during the request, for example through an [`idle_in_transaction_session_timeout`](https://www.postgresql.org/docs/18/runtime-config-client.html#GUC-IDLE-IN-TRANSACTION-SESSION-TIMEOUT) below 10 seconds, a conflict can be stored while that request is still on its way. The commit then fails and the test stops, so it is one request. **Fix:** name the setting in the operator checklist, or refuse to start below it.
- **N9 · Two small ones.** The audit event of a failed test, and of one stopped as `credential_closed` or `interrupted`, has the result `done` ([run.go:164](/home/luna/Ark/backend/internal/storages/probe/run.go:164)). Only `right_ended` is `refused`. A filter on the result does not find the others; the state is in the details. And `open_credential` opens a `previous` credential until its end ([0003:139](/home/luna/Ark/backend/internal/platform/database/migrations/0003_storages.sql:139)), which nothing in Phase 1 asks for.

## Author response

2026-12-29. N1, N2, the first part of N3, N5, N7 and N9 are fixed in the working tree. The second part of N3 belongs to the text of the issue and is with the lead: Ceph RGW moved to #18, storage classes are deferred. N4, N6 and N8 are not done and stay later hardening. The line numbers above are from before the changes.

I broke 17 places of the fixes one at a time, most of them by going back to the old line, and ran the tests named here. 16 made at least one fail. One survived at first, a member of the owner that can make roles and also use its rights, and got two cases of its own. One still survives and is not from this change: without its last condition, the start check still refuses a member of the owner of `open_credential`, because the condition before it already refuses the rights that this owner has.

| Finding | Where it is fixed | Tests that fail without it |
| --- | --- | --- |
| N1 | The code is as it was, [run.go:87](/home/luna/Ark/backend/internal/storages/probe/run.go:87) | [`a test that hangs`](/home/luna/Ark/backend/internal/app/storage_tasks_test.go:154) holds request 6, after the first write and inside the multipart upload. After the sweep the test names one version and one unfinished upload. After the release the storage has got exactly 6 requests, and the ended test has not changed. Without the stop it got 15. Without the store it named nothing |
| N2 | Three kinds of the test server, [s3test.go:59](/home/luna/Ark/backend/internal/storages/s3/s3test/s3test.go:59). They found a defect, see below: [steps.go:291](/home/luna/Ark/backend/internal/storages/probe/steps.go:291) | [`a storage that lies`](/home/luna/Ark/backend/internal/app/storage_tasks_test.go:451): `wrong_content` after 2 requests, `no_versions` after 7, `version_gone` after 14, and both credentials "Not tested" each time |
| N3, first part | [s3.md:51](/home/luna/Ark/docs/integrations/s3.md:51): a stop with a signal gives "stopped" with `interrupted`. A crash gives "unknown", and so does a test that still waited | – |
| N5 | [run.go:193](/home/luna/Ark/backend/internal/storages/probe/run.go:193) takes the tested state only from the credential that the test used | [`a new credential without a right`](/home/luna/Ark/backend/internal/app/storage_tasks_test.go:419), for both identities, and for the one in force when it loses the right itself |
| N7 | [rights.go:113](/home/luna/Ark/backend/internal/platform/database/rights.go:113) refuses an owner that is a member of another role, or has a member beside the user of the migrations | [`TestMigrateGivesTheCredentialsToAnotherRole`](/home/luna/Ark/backend/internal/app/relation_test.go:94): six memberships that are refused, one that is allowed |
| N9, audit result | [run.go:159](/home/luna/Ark/backend/internal/storages/probe/run.go:159). A test that did not pass has the new result `failed`, in the [contract](/home/luna/Ark/packages/contracts/openapi.yaml) too. `right_ended` is still `refused` | `bucket-conflict-stops` |
| N9, former credential | [0003_storages.sql:139](/home/luna/Ark/backend/internal/platform/database/migrations/0003_storages.sql:139) opens only `untested` and `current` | `credential-as-application`, "a former credential" |

### What is different, and why

- **N2. A defect that the new kinds found.** `version_gone` took the tested state only from the maintenance credential, and the reader stayed `current`. But a storage that answers "denied" and deletes anyway has failed itself, whichever key asks. Now both lose it.
- **N5. Different for facts about the storage.** `locked`, `no_versions`, `wrong_content`, `version_gone` and `lock_unknown` still take the tested state from the credentials in force as well, also when the test ran with a newer one. They do not depend on the key. A key in force would otherwise look tested at a storage that has just failed.
- **N7. Different: one member is allowed.** An administrator with `CREATEROLE` that may only grant the owner, and neither set nor inherit it, does not stop the migration. PostgreSQL [gives exactly this membership](https://www.postgresql.org/docs/18/role-attributes.html) to a role that is not a superuser and has made another, which is how the command in the error message is run where nobody is a superuser. Such an administrator could still grant itself the rest. The next `migrate` would then stop. Between two migrations nothing looks for it.
- **N9.** A later phase that wants to try a former credential again has to allow that in `open_credential`.

## Verification

**The fixes are approved · 2026-12-30.** Claude Fable 5.2 checked `main` at `381a958`, the tree as it is committed, with nothing changed beside it. Every fix of the author's table is there and has a test that fails without it. No blocking finding. One new finding, N10, is in code that the fixes did not touch: it is not blocking, and it corrects two rows of my first review.

### What ran

All in the boat sandbox `ark-review-9`, through `scripts/boat.sh`, with Go 1.26.12. The sandbox is deleted.

- `go test -race -count=1 -timeout 20m ./backend/...` on PostgreSQL 18.7: exit 0, 19 packages `ok`. The same on PostgreSQL 16.16, with the image of the CI matrix: exit 0, 19 packages `ok`.
- `gofmt -l`, `go vet ./...`, `golangci-lint run ./...`, `go mod tidy -diff`: clean, 0 issues. No code comment in the commit.
- **14 removals of the fixes in the sandbox copy, one at a time.** Each made the named test fail. The files had the same checksum afterwards as before.

| Finding | What I took away | Test that failed |
| --- | --- | --- |
| N1 | A save that changes nothing does not stop the test | `a test that hangs`: 15 requests, want 6 |
| N1 | A save does not store what may be left | `a test that hangs`: names nothing |
| N2 | A first version that is gone passes | `a storage that lies`: passed, 15 requests |
| N2 | `version_gone` distrusts maintenance only, the old line | `a storage that lies`: the reader stays `current` |
| N2 | The content that is read is not compared | `a storage that lies`: passed, 15 requests |
| N2 | The same version ID twice counts as versions | `a storage that lies`: 8 requests, want 7 |
| N5 | A missing right distrusts the key in force, the old line | `a new credential without a right`, both identities |
| N7 | Memberships are not looked at | `TestMigrateGivesTheCredentialsToAnotherRole`, all six |
| N7 | Four parts of the condition, one at a time | The one case of that part, each time |
| N9 | A test that did not pass has the result `done` | `bucket-conflict-stops` |
| N9 | A former credential opens | `credential-as-application` |

- **What PostgreSQL gives a role that makes another,** on 18.7 and on 16.16: a role with `CREATEROLE` that is no superuser makes the owner role and grants it to the user of the migrations. It gets a membership with `admin` and without `inherit` and `set`. That is exactly the one membership that [rights.go:124](/home/luna/Ark/backend/internal/platform/database/rights.go:124) allows.

### The two differences from my proposals

- **N5, agreed.** A missing right now changes only the key that the test used ([run.go:193](/home/luna/Ark/backend/internal/storages/probe/run.go:193)). A fact about the storage still takes the tested state from the keys in force. That refuses too much and never too little. Credentials cannot change while a test runs ([registration.go:266](/home/luna/Ark/backend/internal/storages/registration.go:266)), so the new statement cannot meet a second untested key. One thing follows from N5 and N9 together: after such a failure with a newer key waiting, the key in force is `previous` and is never opened again, so it has to be entered again. Acceptable for Phase 1.
- **N7, agreed.** The allowed membership is the one PostgreSQL makes by itself, see above. The rest is as the author says: such an administrator could grant itself more, and the next `migrate` would stop.

N3 is done in both parts: [s3.md:51](/home/luna/Ark/docs/integrations/s3.md:51) says what a stop and a crash give, and the text of #9 names VersityGW, #18 for Ceph RGW and the deferred storage classes. N4, N6 and N8 stay later hardening.

### N10 · A conflict that waits is not always stored after the request it waited for

Not blocking. Not from the fixes: the code is the one I reviewed on 2026-12-29, and I did not see it then.

- **What the docs and the test say.** [threat-model.md:225](/home/luna/Ark/docs/security/threat-model.md:225): "a conflict or a removal is stored after the request that is running, and no request follows it." [buckets_test.go:220](/home/luna/Ark/backend/internal/app/buckets_test.go:220) holds request 3, starts `record-pbs-bucket`, waits until it waits for the lock, releases, and expects exactly 3 requests.
- **What happens.** On the unchanged tree this part failed in 7 of 333 runs without the race detector: once with 8 requests, six times with 4. With the race detector it failed in 0 of 120, which is how CI runs it.
- **Why.** In a failing run the command waited behind two transactions in turn, the one of request 3 and then a later one. So the row lock was not handed to the command when the request ended. The next request took its share lock first ([0003_storages.sql:141](/home/luna/Ark/backend/internal/platform/database/migrations/0003_storages.sql:141)), and the command at [operator.go:109](/home/luna/Ark/backend/internal/storages/operator/operator.go:109) waited again.
- **What still holds.** In all six failing runs that I measured, the storage had got 4 requests when the command returned and 4 at the end. No request followed a stored conflict. The test ended as `stopped / credential_closed` every time.
- **How far it goes.** The command can wait until the running test ends, at most 15 requests and two minutes, and not one request of at most 10 seconds. A removal waits in the same way at [registration.go:235](/home/luna/Ark/backend/internal/storages/registration.go:235), and holds the lock of its organization meanwhile. I did not run the removal.
- **Fix, the small one.** Say what holds. The sentence: a conflict or a removal that arrives during a test waits for a request to end, is stored before one of the next requests and at the latest when the test ends, and no request follows it. The test: compare the number of requests when the command returned with the number at the end.
- **Fix, to keep the sentence.** An experiment in the sandbox: `open_credential` first takes `pg_advisory_xact_lock_shared` on the ID of the bucket record, and `find` takes `pg_advisory_xact_lock` on it before the row lock. With it the part failed in 0 of 180 runs, and every storage test, `TestA2` and the real servers passed once. That is an indication and not a proof, against 7 of 333 without it. I did not look up why PostgreSQL treats the two kinds of lock differently, and the removal would need the same lock.
- **For a later phase.** Phase 1 sends one request after the other for a storage. I did not run requests that overlap. Before a phase sends them, check that a waiting conflict is not held off for as long as the traffic lasts.

**This corrects my first review.** The rows "A6 under races" and "Locks during slow requests", and the row of `bucket-conflict-stops`, say that a conflict during a request waits for that request, at most 10 seconds. That is true in most runs and not in all.

### Not run

The scans, the image and the SBOM of `maid ci`, the web tasks, CI on GitHub, and any provider beside the MinIO and VersityGW containers. N4, N6 and N8 were not reproduced.
