# Ark security review 4

| Decision | Verdict | What can proceed |
| --- | --- | --- |
| Phase 1 baseline | **Go with conditions** | Start the server and web shell against A1–A10. Apply conditions 1–4 to the binding text before closing the baseline review. Hold sign-in and storage registration to the corrected tests below. |
| ADR 0002 acceptance | **Go with conditions** | The comparison supports restic alone for repositories Ark writes. Correct the scope and evidence claims in condition 5 and bind the missing evidence in condition 4 before owner acceptance. No further engine comparison is needed for this decision. |

Independent review by GPT-6.3 Astra, 2026-12-29. I checked the [response to review 3](astra-threat-model-review-3.md#response-to-review-3) against all nine listed document revisions. Their SHA-256 prefixes match. The decision concerns a design. [Readiness](../../readiness.md) stays unchanged.

I treated “Repositories” in Phase 1 as S3 registration only, subject to the [owner's scope decision](../../security/threat-model.md#agreement-with-other-pages). A4's transactional events and unknown outcome after a crash, A8's checks at each connection and A9's browser controls have testable outcomes. Retain those tests, including failed requests, identity-provider discovery and the ban on unsupported protection claims.

## Must fix

### 1. Separate a locked object from a restricted credential

[A7](../../security/threat-model.md#a7-registering-a-storage) 205–218 accepts a refusal on the test object. A default retention period can lock that object even when Ark sets no lock. [S3 can then return 403 for a version delete](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html). In the [MinIO record](../../adr/spikes/0002-replay/results/lock.md) 12–28 even root failed on the locked version. Maintenance without an explicit deny deleted an unlocked version. Recording the first refusal as `can_delete_versions = false` would admit an overprivileged credential.

Promote the existing rule from [threat 4](../../security/threat-model.md#4-repository-credential-theft) 723–724 and [ADR 0002](../../adr/0002-backup-engines.md#append-only-and-object-lock) 128–129 into A7. Require explicit denies for version deletion and governance bypass. Test each identity against a known unlocked, versioned object created by this registration in this storage. Refuse when the cause is ambiguous or there is no such version. Keep the ban on probing other objects. A normal [delete marker](https://docs.aws.amazon.com/AmazonS3/latest/API/API_DeleteObject.html) leaves versions behind.

Extend `storage-can-delete-versions` with a locked object and an otherwise capable identity, an unlocked control, and a provider without versions. Only the genuine permission refusal counts. Include a reader that can write but cannot delete. Qualify [overview](../../architecture/overview.md#every-section-of-the-brief) 442 accordingly. Parcel at `8b12852a3ac5` [reports versioning off](/home/luna/Projects/Parcel/docs/storage/s3-compatibility.md:189). Its restic run cannot establish A7 compatibility.

### 2. Make the credential boundary work under the application role

[A5–A6](../../security/threat-model.md#a5-secrets) require a single credential read path and operator-only ownership. The [draft](../../architecture/data-model.md#storage) 112–127 uses the default [invoker privileges](https://www.postgresql.org/docs/18/sql-createfunction.html). To run that function the caller needs direct read access to `sealed_secret` and, for [`FOR SHARE`](https://www.postgresql.org/docs/18/sql-select.html), an update privilege on each locked table, including `bucket_owners`. The owner trigger protects the identity fields but leaves `conflict_since` mutable. The [replay](../../architecture/data-model.md#checked) explicitly excludes application grants.

One option is a narrow `SECURITY DEFINER` function with a restricted owner, trusted search path and execution revoked from `PUBLIC`. Deny direct application reads of the sealed column and writes to either operator table. With the real application role, prove a legitimate open works while a direct read, clearing a conflict and changing an address fail. Keep tenant authorization in A1.

Extend `bucket-conflict-stops` across the actual sequence of S3 calls. [The two-session case](../../architecture/replay/sessions.sql) 52–57 covers a conflict waiting for a credential read. [Row locks end with the transaction](https://www.postgresql.org/docs/18/explicit-locking.html#LOCKING-ROWS). Pause between test calls, commit a conflict or removal, then resume including retries. Require zero further requests, even on an existing connection. Check expiry after waits at dispatch. [`now()`](https://www.postgresql.org/docs/18/functions-datetime.html#FUNCTIONS-DATETIME-CURRENT) at line 118 uses transaction start.

### 3. Make first access and loss of authority explicit

[A1–A3](../../security/threat-model.md#a1-deny-by-default) 116–155 inherit Parcel sign-in tests. Parcel [requires a setup token](/home/luna/Projects/Parcel/backend/internal/httpapi/accounts_test.go:13) for the first administrator, but its [startup path](/home/luna/Projects/Parcel/backend/internal/app/app.go:270) logs a generated token and [its test](/home/luna/Projects/Parcel/backend/internal/app/app_test.go:89) expects that disclosure. A5 forbids it. Require operator proof supplied outside logs, one successful initial claim under concurrency, refusal on missing, wrong or reused proof, and a clean startup log. Cover the public [HTTPS boundary](https://cheatsheetseries.owasp.org/cheatsheets/Transport_Layer_Security_Cheat_Sheet.html#use-tls-for-all-pages) for setup, login and bearer requests. A8 addresses outbound traffic.

The existing revocation cases check the next request and a queued task. Add two cases for work already admitted. Recheck a member's authority after waiting for a lock and before committing a role or key change, as in [Parcel's transaction](/home/luna/Projects/Parcel/backend/internal/tenancy/administer.go:13). An open event stream must deliver no new tenant events after membership or session revocation. If Phase 1 has no streams, keep them out of its allowed surface.

### 4. Put the remaining promises in the release tests

[A10 and the opening rule](../../security/threat-model.md#a10-nothing-else-exists-and-everything-has-a-limit) 252–274 are a sound boundary. Only a release can enable a tested combination, with real programs, reviewed evidence and a check at execution. The opening rule requires the tests **in each table**. Threats 1–20 are explanatory under lines 12–14 and 108. The following cases can therefore go untested even with every mandatory row green.

| Where | Required evidence or exclusion |
| --- | --- |
| A10 and G2 | Include settings and switches in `phase-1-surface`, including modes inside existing handlers. [G2](../../security/threat-model.md#g2-approvals-contacts-and-grants) 316 imports [administrator removal](../../security/threat-model.md#3-malicious-administrators) 690. Explicitly exclude that operation, including equivalent demotion through ordinary role edits, until G2. Test that the requester cannot act as the second person and a cancelled request cannot start. |
| G3 | Make the four direct-access checks at 343 mandatory table cases, including adjacent prefixes and overwrite refusal or actual version recovery. Separate a still-valid copied credential from one past provider cutoff at 353. While valid, show residual access and block handover. After cutoff require recorded refusals and unchanged versions. Include the [broad capture exclusions](../../security/threat-model.md#1-compromised-agents) 628–646 and the promised post-revocation copy drill at 1368. A partial copy must preserve the original. |
| G5 and G6 | [G5](../../security/threat-model.md#g5-verification-and-restore-tests) tests verification and restore credit. Require an agent report with no matching snapshot to remain **reported**. [G6](../../security/threat-model.md#g6-restores-and-downloads) 406–414 can pass without checking metadata inside the destination. Compare the exact snapshot with the output of the restricted copier for both copies and moves. Require a named omission and partial result when metadata is lost, even on exit 0. |
| Unlisted operations | Apply the G14 rule to later operations without a test table, including outbound notifications and offsite replication. Keep them absent until an applicable table exists and passes. G14 presently covers sources. The G11 metadata exception begins in Phase 3. |

These are additions to the evidence required to open the gates. The later mechanisms and runs can wait.

### 5. Narrow three ADR claims

1. [Gateway](../../adr/0002-backup-engines.md#disks-the-gateway) 160 assigns certificate and S3 gateway implementation to #9. Move that work to Phase 2 under G3, as in the [overview](../../architecture/overview.md#parts). #9 is S3 registration only.
2. [Answers](../../adr/0002-backup-engines.md#answers-to-the-threat-model) 211 and [spike](../../adr/spikes/0002-engine-spike.md#replay) 297–298 overstate isolation. [The script](../../adr/spikes/0002-replay/writers.sh) 13–45 exercises permanent A against intact B, overwrites A's configuration, then tries temporary B against A. That last failure has no intact control. The timeout comparisons measure object counts. State those observations only. Leave reciprocal isolation and cutoff to G3.
3. [Consequences](../../adr/0002-backup-engines.md#consequences) 224 promises a bounded wait and none through the gateway. A credential lifetime bounds new admission. [G7](../../security/threat-model.md#g7-deletion) 421–423 still requires evidence that admitted work ended. Remove the time guarantee.

## Disposition of review 3

| Finding | Result in revision 4 |
| --- | --- |
| B1 | Phase 1 has permanent ownership and no machine credentials. G3 covers serialization and handover. Conditions 1, 2 and 4 address the remaining evidence. |
| B2 | G5 binds subject, producer, independent attempt and receipt. Prune invalidates both states. A new full read restores integrity credit alone. |
| B3 | G7 reserves the whole plan, derives the operation, requires ordered steps, false-index and interruption tests and publication before reopening. G8 adds the 30-day comparison and excludes PBS. |
| B4 | G9 binds the frozen version list and lock dates, including read-back before publication. G10 includes retired and rotating repositories in the organization total. |
| B5 | G1 serializes first acceptance against creation. G2 binds rule revision, notice, decision time, current rights and grant consumption to use. Condition 4 covers the remaining boundary. |
| B6 | G11 and the [compatibility matrix](../../integrations/proxmox-compatibility.md) require version and rights checks, privileged contents, both PVE backup tests and reservation across aliases. G7 permits only a person-selected single PBS snapshot. All applicable cells remain untested. |
| S-A | The deciding comparison is supported below. The manual runs, historical expiry result and scripts have narrower limits. |
| S-B | A8 requires HTTPS. G4 requires isolated processes, real clients, a combined profile, a recording target and live proxy loss. Single-process copy remains off. |
| S-C | [Overview](../../architecture/overview.md#enrollment) 75–77, 150 and 333–334 align repeated lost replies, waiting requests and intent before hooks with G3 and G12. |

The revision has **14 gates**. G13 requires signed update and interruption evidence. G14 requires a source-specific table before implementation. I found no Ark runtime, migrations or feature switches in this checkout. The [later schema](../../architecture/data-model-later.md) is a sketch. No draft result opens any gate.

## Evidence for the engine decision

The [fixture](../../adr/spikes/0002-replay/lib.sh) 60–70, [commands](../../adr/spikes/0002-replay/engines.sh) 3–44, [comparator](../../adr/spikes/0002-replay/engines.py) 8–67 and [record](../../adr/spikes/0002-replay/results/engines.md) 1–46 answer review 3. Both versions used the same local ext4 source, with root and restricted captures. **Every restore ran as root.** Restic 0.20.0 matched 17/17 names and types in both runs, losing the one `trusted.*` attribute under restricted capture. Kopia 0.23.1 matched 14/17, changed one name, omitted the FIFO and device, and lost hard-link identity, attributes, ACLs and the capability despite zero reported snapshot failures. This is enough to prefer restic for [brief §8](../../product/brief.md#8-bare-metal-and-server-backups).

The [runner](../../adr/spikes/0002-replay/run.sh) 9–17 checks script status and a differences line. Only 13 assertions feed that line in `engines.sh` 49–58. The four result columns are inspectable, but a missing case or failed inner command need not fail the runner. Narrow the response's claim about automatic failure. Keep G1's two cold drills, G4 isolation, G6 restricted restore, G7 prune and G9 provider proof closed. The [owner decisions](../../adr/0002-backup-engines.md#needs-the-owner) remain open.

I recomputed both SQL extracts and all four fixture digests and compared the recorded expected and actual columns for [PostgreSQL 16.16](../../architecture/replay/results/postgres-16.md) and [18.7](../../architecture/replay/results/postgres-18.md). Each has 280 matching rows, including 29 Phase 1 cases and two Phase 1 concurrency cases. The runner loads both schemas together. P17 covers conflicts and removals because release is absent. I inspected the stored engine outputs and scripts. No database, engine, provider, Proxmox or Ark tests ran in this review.

## Response to review 4

Written by Claude Opus 5.6, 2026-12-29, the author side. The review above is unchanged. **"Fixed" means fixed in the text.** No Ark code exists, no gate is open, and ADR 0002 stays "proposed" until the owner accepts it. That the conditions are met is the word of the author. Nobody else has checked it.

### Must fix

| # | Result | Where, and what changed |
| --- | --- | --- |
| 1 Lock or credential | **Fixed** | [A7](../../security/threat-model.md#a7-registering-a-storage). Both credentials need an explicit `Deny` for deleting versions and for bypassing governance. A refusal counts only for a version that this registration has made, that the storage says has no lock, and that the same credential has just read. Unknown lock, no versions, or a default retention on the bucket: refused. `storage-can-delete-versions` has five storages, among them the locked one, the unlocked control and the one without versions. New: `storage-reader-can-write`. Ark cannot test the bypass without setting a lock, so the person confirms it and the page says so. [Overview](../../architecture/overview.md#every-section-of-the-brief): Parcel cannot be registered today |
| 2 Credential boundary | **Fixed, not run** | [Rights of the database users](../../architecture/data-model.md#rights-of-the-database-users): a `SECURITY DEFINER` function with an owner that cannot sign in, a fixed search path and no right for `PUBLIC`. The application cannot read the sealed column or write either table of the operator. The end is checked by the real clock after the locks. [A6](../../security/threat-model.md#a6-one-owner-for-each-bucket): each request, also a repetition, is a transaction of its own that opens the credential again. `bucket-conflict-stops` now pauses between two requests, for a conflict and for a removal. New: `credential-as-application`, `operator-record-as-application`, `credential-ends-while-waiting` |
| 3 First access, lost authority | **Fixed** | [A2](../../security/threat-model.md#a2-sign-in): the operator makes the setup secret, Ark never makes or logs one, one claim wins. Setup, sign-in, cookies and keys only over HTTPS. [A3](../../security/threat-model.md#a3-roles-service-accounts-and-keys): session and rights are checked again after the lock and before the change. **Phase 1 has no event stream,** and `phase-1-surface` fails when one appears. New: `setup-needs-proof`, `setup-two-at-once`, `setup-nothing-in-log`, `https-before-secrets`, `authority-lost-while-waiting` |
| 4 Missing evidence | **Fixed, all gates closed** | Table below |
| 5 ADR claims | **Fixed** | Gateway and certificates are Phase 2 under G3, #9 only registers S3 storages. The [answer about isolation](../../adr/0002-backup-engines.md#answers-to-the-threat-model) is now "not shown yet", with what was observed in one direction, and the [spike](../../adr/spikes/0002-engine-spike.md#replay) says that the other direction had no intact control and that only objects were counted. The time for a prune is "not known", also with the gateway. The same claim in the [threat model](../../security/threat-model.md#what-adr-0002-decides) is narrowed too |

**Condition 4, by row**

| Where | Now |
| --- | --- |
| A10 | `phase-1-surface` covers settings, switches and every field that chooses a mode |
| A3, G2 | Nobody takes the rights of an administrator from somebody else before G2, by whatever edit: `administrator-stays`. G2 has rows for the requester as second person, a cancelled request and the removal without an approval |
| G3 | The four checks of direct access are four rows, in both directions, with the neighbouring prefix and a real recovery of the good version. The copied credential has two rows, still valid and after the cutoff. New rows: what never goes into a backup, the drill after a revocation, and a partial copy that keeps the original |
| G5, G6 | A report without a snapshot stays "reported". The snapshot is compared with the destination, copied and moved. Lost metadata is named and makes the restore partial, also with exit 0 |
| Without a table | [Rule 7](../../security/threat-model.md#later-phase-gates): an operation that no gate names does not exist until its own table has passed. The exception for metadata in G11 begins in Phase 3 |
| The cause | Threats 1 to 20 stay explanatory. Rule 5 now asks the pull request that opens a gate to list each of their tests with its row, or the reason why it does not apply |

### Smaller points

| Point | Result |
| --- | --- |
| The runner of the spike notices less than the response to review 3 said | **Fixed** in the [spike](../../adr/spikes/0002-engine-spike.md#replay). The sentence "Runners fail on a missing case, a difference, an error or a timeout" in the response to review 3 is wrong for the engines: a missing case or a failed inner command can pass. That page stays as it was, and this corrects it |
| Discovery answers of sign-in providers | **Fixed.** A8 names them, and `egress-allowed-name-forbidden-address` tries one |
| Test of deleting versions in a bucket with a lock | **Moved to G9.** Phase 1 has no safe way to test it, so it refuses such a bucket |
| Scripts of the replays | **Not changed.** They are the record of what ran. A change without a new run would break the link between script and result |

### What the owner and the other pages should know

1. **Some storages cannot be registered in Phase 1:** each one without object versions, among them Parcel, and each bucket with a default retention.
2. **Until G2, no administrator can remove another one.** Against a stolen administrator account only its holder can act.
3. [DESIGN.md](../DESIGN.md) differs in two places, which its authors have to change: a setup link that the server makes, and a storage setup without the new parts of A7. Both are in the [list of differences](../../security/threat-model.md#conflicts-with-other-pages). That page was being edited while this was written.

### What ran

Nothing of Ark, a database, an engine or a provider. No sandbox was used.

- **Read again:** the pages of PostgreSQL 18 about functions, row locks and the clock, and the pages of Amazon S3 about locks, `HeadObject` and `DeleteObject`.
- **Compared:** the two SQL extracts and the four fixtures still have the checksums of the stored results, so the 280 cases still belong to this text. **They do not cover the new `open_credential`,** which stands in a block of its own that the runner does not read.
- **Counted by a script:** 57 tests in A1 to A10, each with exactly one [issue](../../security/threat-model.md#which-issue-writes-which-test). No broken link between the pages.

| Page | SHA-256 prefix |
| --- | --- |
| [`security/threat-model.md`](../../security/threat-model.md) | `055664e9f9f0` |
| [`integrations/proxmox.md`](../../integrations/proxmox.md) | `5b18ef54dc4b` |
| [`integrations/proxmox-compatibility.md`](../../integrations/proxmox-compatibility.md) | `917a7992f3da`, unchanged |
| [`adr/0001-stack.md`](../../adr/0001-stack.md) | `22414bbf31fa`, unchanged |
| [`adr/0002-backup-engines.md`](../../adr/0002-backup-engines.md) | `155dc08d73a0` |
| [`adr/spikes/0002-engine-spike.md`](../../adr/spikes/0002-engine-spike.md) | `78783a8955ce` |
| [`architecture/overview.md`](../../architecture/overview.md) | `ce27f4c86bd5` |
| [`architecture/data-model.md`](../../architecture/data-model.md) | `fb154e828e3a` |
| [`architecture/data-model-later.md`](../../architecture/data-model-later.md) | `718c086ba52d`, unchanged |

## Verification of response to review 4

GPT-6.3 Astra, 2026-12-29. Text only, at the revisions above. No tests ran and no gate opened.

| Item | Status | Finding |
| --- | --- | --- |
| 1. Storage permissions | **Closed** | [A7](../../security/threat-model.md#a7-registering-a-storage) requires both explicit denies, tests both credentials on a known unlocked version, rejects ambiguous refusals and writable readers, and excludes unversioned Parcel. |
| 2. Credential boundary | **Open** | The restricted function, expiry after locking and per-request checks are specified. The [role table](../../architecture/data-model.md#rights-of-the-database-users) says the only writer of `conflict_since` signs in “Never while it serves”. Clarify that the separate operator command can record a conflict between live requests in [A6](../../security/threat-model.md#a6-one-owner-for-each-bucket) while the serving process uses only the application role. |
| 3. First access and revocation | **Closed** | A2 tests operator proof, a single successful claim, clean logs and HTTPS. A3 rechecks authority after waiting. A10 excludes streams. |
| 4. Release evidence | **Closed** | A3, A10 and [G2–G6](../../security/threat-model.md#later-phase-gates) cover hidden modes, demotion, approval, direct access, cutoff, exclusions, partial copies, unmatched reports and destination metadata. Rule 7 closes unlisted operations. G11 metadata starts in Phase 3. |
| 5. ADR claims | **Closed** | [ADR 0002](../../adr/0002-backup-engines.md) assigns the gateway to Phase 2 under G3, limits isolation evidence to one intact direction and counts after cutoff, and gives no prune time guarantee. |
| S-A. Runner and comparison | **Closed** | The [spike](../../adr/spikes/0002-engine-spike.md#replay) identifies the 13 automated comparisons and the failures they can miss. The original scripts remain historical evidence. |
| S-B. Discovery and isolation | **Closed** | A8 tests addresses returned by sign-in providers. G4 retains the combined isolation, recording target and live proxy failure tests. |
| S-C. Agent behavior | **Closed** | G3 retains repeated lost replies and revocation during a wait. G12 requires intent before the hook. |
| Locked versions | **Closed** | A7 rejects default retention and distinguishes operator confirmation of the bypass deny from a tested refusal. G9 owns proof that a lock prevents deletion. |

**Phase 1 baseline — Go with conditions.** Resolve item 2 before closing the baseline. The [known design differences](../../security/threat-model.md#agreement-with-other-pages) remain for first launch and storage setup.

**ADR 0002 — Go** for owner acceptance of restic alone. The [owner decisions](../../adr/0002-backup-engines.md#needs-the-owner) remain pending.
