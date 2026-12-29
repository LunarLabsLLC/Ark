# Ark security review 3

| Decision | Verdict | Reason |
| --- | --- | --- |
| Threat model as the Phase 1 security baseline | **No-go** | Two foundational rules still fail in the proposed design. The draft permits a bucket release with live writer access, and the approval path can authorize an action without the promised wait. Fix B1 and B5 before adopting the baseline. Keep later operations disabled behind the corrected B2–B4 and B6 gates. |
| ADR 0002 acceptance | **No-go as written** | Keep restic as the preferred candidate. The ADR permits ambiguous verification and recovery, relies on a maintenance sequence the draft contradicts, and overstates the evidence for its deciding comparison. Resolve the ADR items in B1–B4, B5 bootstrap, B6 scope and S-A, then put the remaining choices to the owner. |

Independent review by GPT-6.3 Astra, 2026-12-29. I reviewed the text, draft SQL, fixtures and transcripts against [review 2 and its response](astra-threat-model-review-2.md). I also ran [17 additional checks](#independent-database-checks) against the draft on PostgreSQL 16.16 and 18.7 in `ark-build`. Both returned the same results. These are counterexamples to specific design claims. They establish no reachable Ark endpoint or production failure. I did not rerun the engine, provider or Proxmox experiments. [Readiness](../../readiness.md) stays unchanged.

The acceptance test here is a consistent design. A rule may belong to the application if the text names the enforcing transaction and the refusal case. An explicitly disabled feature can wait for its implementation tests. P1–P17 refer to the observations at the end. Line numbers refer to the revisions listed there. A proposed query that returns the opposite answer needs correcting or an explicit limit on what it guarantees.

## Must fix

### B1. Keep storage authority on Ark's side and close access before reassignment

**Partly resolved.** [TM §§1, 4, 9](../../security/threat-model.md#1-compromised-agents) 147–164, 182–194, 263–273, 405–420 and [Overview](../../architecture/overview.md#identities) 260–287 now require bounded access, independent identities, overwrite protection and operator inventory for shared PBS. The disclosure boundary for shared repositories is explicit. Include overwrite denial or tested version recovery in the explicit admission test at TM 160, alongside the three tests already listed.

1. **Rotation and restore.** Overview 289 sends the new storage credential to agents, then separately discusses renewing machine access. [DM Jobs](../../architecture/data-model.md#jobs) 945–961 requires `reader` on an agent restore, while TM 795, 907 and Overview 278–281 reserve that identity for Ark. Rotate reader, issuer and maintenance credentials only on the trusted side. Give an agent only its own bounded access. For an alternate target, use a worker-mediated transfer or a separate expiring, read-only grant scoped to the authorized material. Never deliver a source repository password and broad reader access to recover one file on a different machine.
2. **Cutoff.** [DM Storage](../../architecture/data-model.md#storage) 448–522 derives the bucket from the repository's *current* storage. Moving the storage hid a live credential from the old bucket and allowed release (P1). An `ending` writer and another machine's `current` writer coexisted on an unshared repository (P14). On two connections the release returned before issuance committed (P17). The release ran inside a transaction that the fixture rolled back. Bind grants to the original owner record, prefix, account revision and machine. Serialize issuance, renewal, moves, release and maintenance against the same owner and repository rows. Close admission first, drain active work and all outstanding grants, then recheck before release. A plain [Read Committed lookup](https://www.postgresql.org/docs/18/transaction-iso.html#XACT-READ-COMMITTED) cannot see the pending issuance.
3. **Recovery after revocation.** TM 187 names `restic copy` while TM 536, Overview 185 and [ADR](../../adr/0002-backup-engines.md#how-restic-is-used) 59 keep it off. DM 956 gives replication maintenance rights. Define the currently permitted path with a reader and a separately bounded destination writer. Staging and re-backing up create a new snapshot. Preserve source identity and original receipt time for retention, compare contents and metadata against the original, and keep the original when the copy is partial. A successful test of a reduced copy cannot retire the last complete one.

### B2. Bind evidence to the exact point and an independent attempt

**Partly resolved.** [DM Taking a job](../../architecture/data-model.md#taking-a-job) 1486–1577 and Jobs 987–1027 now bind the runner, organization or opted-in pool, ability and zone at claim, plus the assigned agent on attempts. The separate late result and partial status are useful. [TM §19](../../security/threat-model.md#19-false-assurance) 710–727 and response 144 still promise more than [DM Recovery points](../../architecture/data-model.md#recovery-points) 1083–1225 enforce.

- **P2** recorded a restore ending two days before receipt. It showed `created verified tested`. The receipt-time guard is on `check_subjects`, but the restore branch reads `checks.tested_point_id` directly. **P3** changed the external snapshot ID and retained verification. **P11** accepted the same worker as producer and verifier. If TM 721 intends only a different job, specify how that protects against a compromised producing worker. DM 1119 links the producer by job ID alone, so the foreign key permits a different tenant. The [seed](../../architecture/replay/seed.sql) 4–20, 33–47, 149–158 also dates checks a day before their attempts.
- Require a matching subject for both paths, immutable external ID and source, creation attempt bound to tenant and place, and a verifier distinct from the producer. Bound check times by receipt and the actual attempt. Seal the covered set at completion. Reject a stale report after reassignment. [Cases](../../architecture/replay/cases.sql) 171–183 tests age only on `data` and claims twice as `worker a`, despite the case name.
- **Define what survives a rewrite.** Cases 209–213 deliberately revive an old restore test after a fresh full read. That contradicts response 144's after-prune requirement. Keep historical results dated and require a new comparison for current post-rewrite restore credit. ADR 67's “or a restore” must never allow a file restore to verify the point. Require independent full coverage for integrity and a separate comparison for restore testing, as in Overview 368–376. [Restic distinguishes full and subset reads](https://restic.readthedocs.io/en/stable/045_working_with_repos.html#checking-integrity-and-consistency).

### B3. Hold one reservation throughout maintenance and enforce the gates on dispatch

**Partly resolved.** [TM §14](../../security/threat-model.md#14-retention-policy-abuse) 557–620, [DM Removing](../../architecture/data-model.md#removing) 1397–1481 and [sessions](../../architecture/replay/sessions.sql) 28–50 cover batch and pending removals, four minima, holds, conflicting reservations and an unknown lease. The fallback, false-index gate and full read are explicit. Keep them.

1. **The empty test list does not stop all deletion.** P4 took a restic `forget` with no tests by setting a spare `integration_mode` to `read`. DM 948–961 permits that combination and 1512–1521 exempts it. P12 took the same kind of job with zero attempts left. Derive operation, required modes and tests from job type and actual endpoints. Reject stray fields, require attempts remaining, reject a second start of a consumed step and build the command from the locked, approved items. Revalidate policy version, protection, revocation, recovery-plan dependencies and approval digest at dispatch. DM 1535–1545 checks only a subset.
2. **A plan is longer than an attempt.** P5 issued a new writer during an exclusive `forget`. DM 478–490 ignores the plan. Reservations at 1051–1067, 1522–1527 and 1557–1566 belong to attempts. Keeping the first blocks the next step, releasing it opens a gap. Reserve the repository for the **plan**, allow only its own ordered steps including the reader check, and exclude new grants, autonomous writes and unrelated jobs until reconciliation and publication. At TM 588, Overview 238 and DM 1062–1063, require evidence that already admitted work has ended. Credential refusal alone cannot prove that a local target write or an accepted remote task ended.
3. **The positive closure case violates the specified order.** The fixture at cases 287–295 inserts generation 2 in `listing`, puts prune ten minutes *before* forget and closes successfully. DM 1349–1369 accepts it. Require a complete preflight, ordered completed steps, the exact post-prune generation and full check, and an external receipt before reopening. Reconcile ADR 113 with Overview 342 by extending and reading back locks **before** publishing their evidence. Keep the previous recoverable set protected throughout. Test interruption and restart at each transition.

### B4. Make the scope of a recovery claim match its evidence

**Partly resolved.** [TM §§5 and 20](../../security/threat-model.md#when-ark-may-say-immutable) 308–324, 735–780, [ADR](../../adr/0002-backup-engines.md#a-second-password-for-recovery) 80–95, 107–117, 201 and [DM Evidence for recovery](../../architecture/data-model.md#evidence-for-recovery) 532–677 add matching key files, immutable drill records, source keys, account revisions and publication receipts. The old same-generation A/B case is covered. The following claims remain unsafe.

- **Kit.** P6 moved the untried repository to generation 2 and the generation 1 view reported `1 of 1 proven`. DM 652–668 groups by generation. That answer is valid only for that generation. Add the organization-wide denominator across all repositories with data, including retired ones and those mid-rotation. Require an active matching key and a drill for each current path. Keep generation counts separately. Bind a required checkpoint to its actual manifest and receipt, beyond the `from_checkpoint` flag. Include provider access, KMS and the required version list in the short recovery instructions at TM 814 and Overview 394.
- **Locks.** P7 substituted another pack without changing counts and retained `immutable`. P13 moved the repository to a second storage with no inventory there and retained it too. The view at DM 555–602, 1227–1267 never binds a generation to the storage revision or compares its published digest with current membership. Freeze the verified member list, bind its receipt to the storage, repository, configuration and exact [object versions](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html), and compare the actual indexed pack set. Invalidate on a move, mismatched receipt, missing required key or drift. Keep lock refreshes separate from the published set. Remove the bucket-guarantee exception at TM 314 or require proof that covers each recorded version and end date, as ADR 116 requires. Keep every provider disabled.

### B5. Apply the approval rule that was actually authorized

**Partly resolved.** [TM §§1, 3, 8, 16, 20](../../security/threat-model.md#3-malicious-administrators) 131–135, 175–180, 239–249, 377–388, 650–662, 755–771, Overview 65–69, 108–134 and [PX Tasks](../../integrations/proxmox.md#tasks) 270–275 resolve the prompt, raw output, sensitive order, scoped live view, mandatory exclusions, named bootstrap and inventory-export rules in the design. The unknown-secret and broad-path tests stay open. [DM](../../architecture/data-model.md#contacts-approvals-and-grants) 42–74 correctly invalidates an edited contact. Single use worked in the recorded concurrency case. The activation path is weaker.

- **P8** used a zero-hour approval under a 72-hour rule without an accepted notice row. **P15** used a four-day-old decision by moving the start of the window. DM 86–143 takes the delay from the approval itself and sets only the earliest possible start. The seed 88–91 and cases 432–435 use no linked notice. Derive the mode and delay from a protected rule revision, bind the original confirmed contact's accepted notice and cancellation, and anchor expiry to the actual decision or end of the wait. Check current quorum, freeze, reset, membership and both parties' rights under the same serialization as changes. Check time at use after waits. PostgreSQL [`now()` is fixed at transaction start](https://www.postgresql.org/docs/18/functions-datetime.html#FUNCTIONS-DATETIME-CURRENT).
- **P16** returned a download job using an exhausted enrollment grant. DM 163–197 and 1543–1545 check revocation and expiry at claim, with no specified atomic consumption of scope and quota. Bind the exact actor, action, source, destination and permitted uses. Recompute the approved operation from authoritative rows and consume once in the [execution transaction](https://cheatsheetseries.owasp.org/cheatsheets/Transaction_Authorization_Cheat_Sheet.html). Include the 72-hour delayed policy change and its digest at DM 145–161, 196. A matching arbitrary digest in seed 84–87 and cases 312–316 only proves equality of two supplied values.
- DM 389–445, 525 enforces unique generation numbers and acceptance timestamps. It permits an approved higher generation first, then a bootstrap labelled 1, and does not derive acceptance from named account access. Serialize the one bootstrap against repository creation, retain immutable delivery history, require an empty organization and verified custodian acceptance, and test replay of an existing row. Apply ordinary approval to every later delivery. Leave those routes disabled until approval exists, including before Phase 5.

### B6. Apply Proxmox limits to contents, deletion and the real server

**Partly resolved.** [PX](../../integrations/proxmox.md#connecting) 35–61, 87–102, 148–167, 184–206, 240–242 and 279–292 now require independent ACL confirmation, a live rights check, disjoint scopes, both UIDs for overwrite, and object-specific evidence for empty and unknown-size responses. [CM](../../integrations/proxmox-compatibility.md#which-versions-are-listed) 3–7, 72–89 removes the administrator exception and gates both backup and `remove=0`. [DM](../../architecture/data-model.md#what-is-protected) 682–797 separates credentials. Keep those rules.

1. **P9** returned a download job with an unknown product version and no passing test for it. DM 1512–1521 exempts `read_contents` alongside `read`. PX 101, 158 and 184 classify contents as privileged. Exempt only permitted metadata reads. Require the exact operation, product version and current Ark release, both PVE backup tests, relevant PVE/PBS pair and shared-profile tests. Refresh version and rights before dispatch. An untested version change must invalidate the switch.
2. **P10 reproduces the positive fixture.** Cases 464–472 and seed 60–69 authorize a planner's `retention` deletion in PBS. TM 605–606 expressly forbids it. ADR 148–149 permits single checked deletions. Reject automated retention and any batch here. Require one explicitly selected, authorized snapshot. Replace the positive fixture and retain the old one as a denial.
3. **The reservation is too narrow.** PX 167 reserves the whole PBS. DM 920, 1525–1527, 1557–1563 reserves the integration ID, while seed 127–137 already has two IDs for one server. Reserve the canonical server across aliases, projects and namespaces, including dependent work through PVE. Test simultaneous use through two connections and a lost task result. Remove the multiple-organization exception in PX 71 and clarify the trust qualifier in PX 328. TM 401, 691 and DM 701–708, 828 require one organization for a dedicated server.

### ADR evidence required before acceptance

**S-A is partly resolved.** [ADR 7, 28–47, 177](../../adr/0002-backup-engines.md#restic-or-kopia) makes metadata the decisive result. [Spike 74–90, 307–319](../../adr/spikes/0002-engine-spike.md#what-the-first-runs-did-not-record) explicitly lacks the original fixture and comparison commands. The new script compares restic *capture* trees only. Record a narrow, versioned same-fixture comparison of both candidates with the exact capture, restore and comparison commands, service identities and omissions. Alternatively base acceptance on a documented restic requirement and explicitly classify the comparative result as provisional. No need to repeat timing rounds to decide metadata. Replace ADR 7's blanket measurement claim with links to the actual observations and separate proposals.

## Should fix

### S-A. Command and version audit

**The record is incomplete.** These are the limits of the supplied evidence, including repeated claims in the other pages. A recorded command and a matching version support only what that command observed.

| Record | What can be traced | Correction |
| --- | --- | --- |
| [DM Checked](../../architecture/data-model.md#checked) 1654–1677 | [Runner](../../architecture/replay/run.sh) 6–33, stubs, seed, cases and two sessions. [16.16](../../architecture/replay/results/postgres-16.md) and [18.7](../../architecture/replay/results/postgres-18.md) match the extracted DDL digest `a654f73d778f`. I counted 198 cases per version. B1–B6 account for 26, 45, 45, 27, 31 and 14. Four are other checks and six use two sessions. Both report zero differences. | These are consistent stored outputs. The first 192 cases and the extra probes below ran in this review. I inspected the six original session records separately. Fix the case labels and expectations in B2, B3, B5 and B6. Record fixture digests alongside the DDL hash. The outputs alone cannot date the predictions. |
| [Spike Setup and §§1–11](../../adr/spikes/0002-engine-spike.md#setup) 8–264, [Stack](../../adr/0001-stack.md#the-agent-go-or-rust) 59, ADR 28–43, 125–126, 190–204 | Engine versions, storage builds, representative commands and observations. The 307–336 MiB range is now scoped to 1 GB in 15,577 files. The manual comparison names restic 0.20.0 and Kopia 0.23.1. §§3 and 9 have command fragments, §10 the initial disk invocation. | Expand the missing items at 307–319 for §§7 and 9–11. No complete damage procedure, key/descriptor and overwrite setup, Go version and handler build command, or original privilege and restore invocations. Timing, space, lock extension, VersityGW, concurrency, interruption, outage and Kopia results remain historical. No stored request trace establishes the conditional-header claim at ADR 102. Link a source or capture. |
| [Replay](../../adr/spikes/0002-engine-spike.md#replay) 266–305 and response 134–135, 143–166 | [Setup](../../adr/spikes/0002-replay/setup.sh) 3–24, [runner](../../adr/spikes/0002-replay/run.sh) 4–13, eight scripts and [nine stored outputs](../../adr/spikes/0002-replay/results/) including the separate expiry invocation. All nine say zero differences. restic 0.20.0, rest-server 0.15.0, MinIO and `mc` digests, systemd 257 and Docker 29.8.2 are recorded. | Keep the version output with each run. [Container](../../adr/spikes/0002-replay/container.sh) 3–11 fetches a moving tag and main branch despite the recorded image and profile hashes. Pin both for replay. Make both runners fail on missing output, timeout, child failure, count mismatch or differences. Current summaries alone cannot enforce success. |
| [PX V observations](../../integrations/proxmox.md#what-the-v-runs-cannot-show) 9–30, 47–61, 75–146, 158–224, 230–265, 268–313 and CM 6, 81–89 | PBS 4.2.16-3, PVE 9.3.1, Debian 13, selected paths and observations. Paired failures and successes remain. No new Proxmox run is claimed. | No full commands, ordered ACLs, fixtures, final task records, client or SeaweedFS versions or complete digests. Keep all V rows as research only, including master-key recovery, PVE rights, cache and S3 observations. Replace “proves” in PX 16. Preserve the NIC, per-grant and full comparison gates from review 1 S1 and N2. |
| Parcel references at ADR 43, 135 and Spike 19 | The local Parcel revision `8b12852a3ac5` records restic 0.20.0 in `docs/storage/s3-compatibility.md` 234–245 with commands in `backend/internal/httpapi/testdata/s3-clients/restic.sh` 4–14. Its test Compose file pins VersityGW 1.11.0. | Link the sibling evidence at its revision. Parcel's run does not establish an Ark run. Change ADR 135's present-tense Ark test claim to planned coverage. Ark's one historical VersityGW run names 1.12.0. |

**Narrow the replay summaries.** Carry each correction through TM 328, 345, 495, 540–543, 582–588 and 866–875, Overview 155–157, 289, 376, and ADR 67, 108, 125–139, 219, 228. TM 870, 872, 874–875 still rely on the manual §9 for key changes, `ls`, file-descriptor input and overwrite options. The replay does cover a reader's `snapshots`, restore and full check. Treat Overview 142's “tested every day” and ADR 201's release test as intended practice. Paths below are relative to [the engine replay](../../adr/spikes/0002-replay/).

- **Locks and disk.** `lock.sh` 17–68 and `results/lock.md` 12–40 distinguish the WORM response without the explicit deny from the policy denial with it. Correct Spike 290's claim that the lock refused both. The current listing went empty. Copying recorded versions yielded a successful full check and file comparison. `lib.sh` 10–14, 49–60 removes the temporary lists. Response 163 says version IDs are stored, but the result files omit the manifest, IDs and timestamps. Preserve a sanitized list and version-specific extension/read-back result. `gateway.sh` 13–25 supports disk refusals only. No S3 gateway or certificate path ran.
- **Writers.** `writers.sh` 13–46 checks permanent A against B, overwrites A's config before disabling it, then tries temporary B against A. Retain an intact foreign positive control. Compare exact object **versions** even when key counts stay unchanged, and record provider refusals for read, list, put and deletion after cutoff. [Timeout status 124](https://man7.org/linux/man-pages/man1/timeout.1.html) at 8 or 20 seconds plus a count cannot establish unlimited retry or expiry by itself. `policies/writer.json` 5 permits a bare prefix as a list selector. Test adjacent names such as `a/` and `ab/` because [S3 prefixes are strings](https://docs.aws.amazon.com/AmazonS3/latest/userguide/using-prefixes.html). Only the maintenance-deny fixture contains the explicit denies. Keep these experiments separate from production policy.
- **Prune and dump.** `prune.sh` 17–41 restores and compares the surviving snapshot, unlocks and reruns prune, then lists two snapshots and checks the saved generation. It never restores both from that generation or invokes repair. Correct Spike 291 and response 145. Lines 47–53 show a failed reader and a successful prune without asserting the second forget result. `dump.sh` 12–27 supports the two failed stand-ins and the successful byte comparison. No database or cross-origin isolation was exercised.
- **Metadata and isolation.** `metadata.sh` 13–33 compares trees excluding access time and trusted attributes, with a separate trusted count. The capture runs with `-q`. Limit “no message” to that invocation. `route.sh` 21–48 and `bridge.py` 26–73 demonstrate one fixed CONNECT mapping, a small backup/check and selected refusals. The stopped-proxy test starts a **new** command after shutdown. Timeouts alone do not show that no packet escaped. Test a live interruption with a recording destination. TM 873 says proxies did not run, contradicting TM 543. ADR 228 should name the tested routes only. `container.sh` 16–24 tests mounts, networking and a local backup in separate invocations. The combined profile, proxy and workload remain open.
- **Before another replay**, scope cleanup to objects created by the run. `route.sh` 49 stops every matching transient service, `prune.sh` 22–23 kills by command pattern, and `setup.sh` 6 recursively changes ownership of the tools directory's parent. Track exact unit names, process IDs, containers and private directories. Avoid unconditional removal by fixed name in `lib.sh` 29 and the schema runner 14. Keep generated credentials and private keys out of process arguments and broadly readable files, including `lib.sh` 30–43, `writers.sh` 32, `gateway.sh` 11 and `route.sh` 7–9, 25, 41–48.

### S-B. Isolate each process and its credentials

**The process split is specified.** TM 505–545, Overview 184–185 and ADR 59 cover dumps, PBS export, database restore and repository copy. Keep one-process copy off and resolve the exception in B1. Limit the operator's plain HTTP exception at TM 508 to paths that cannot disclose credentials, data or control traffic. Test redirects, two allowed endpoints, denied addresses after resolution, lost proxy and credential separation with the real clients. The replay establishes only one restic route.

### S-C. Define the order of enrollment and offline actions

**The original enrollment conflict is resolved.** TM 131–144, 164, 881–884, Overview 65–72, 140–150 and DM 291–295 name the installer alternative, machine fingerprint, loss of one response, the limit on detecting a lone copy and local scheduled intent. Move the intent at Overview 322 before the hook at 321, so a crash in the hook still leaves a record. At TM 142, retain the last acknowledged value or reissue the same pending value until acknowledged. Test two lost replies in a row before treating an older value as evidence of a clone. Align immediate connection revocation at TM 139 with next-request enforcement at Overview 74, including a pending poll.

## Notes

**All three proposed answers in [ADR 207–255](../../adr/0002-backup-engines.md#open-conflicts) follow review 2.** TM 924–929 correctly leaves the owner decisions open. Replace the blanket agreement at 922 with the actual outstanding cross-references.

1. **Metadata.** Keep extraction unprivileged, revalidate in the restricted copier and compare against the same snapshot. An omitted attribute stays partial. At Overview 155, [`CAP_DAC_READ_SEARCH`](https://man7.org/linux/man-pages/man7/capabilities.7.html) does not deny writes already permitted to the service user. Enforce read-only capture mounts, separate capture rights from TM 479's extraction rules, and apply the same validation and metadata restrictions to TM 481's same-filesystem move. Retain the stated `trusted.*` capture limit.
2. **Isolation.** Keep the separate Compose worker conditional on the pinned profile passing the combined job. Stack 32–34, 49–51 and Overview 380–393 correctly gate the system package on isolation. Make the same condition explicit in the distributed Helm and Compose row. [Stack 23, 40–47](../../adr/0001-stack.md#tanstack-in-the-web-app) now assigns Router, Query and Table explicitly, with React Aria retaining interaction and virtualization. No remaining TanStack conflict.
3. **Proxmox scope.** ADR 230–248 lists deferred [brief §7](../../product/brief.md#7-proxmox-ve-and-proxmox-backup-server) work. Overview 430 correctly links it. Specify a metadata token per organization plus one token per enabled privileged mode at PX 89. Mark guest start at PX 184 as deferred in line with PX 338 and ADR 244. CM 6 should say every *applicable* cell is untested, given the `n/a` entry at 54.
4. **History.** Reconcile DM rules 1 and 5 with reservations at 1056, producer links at 1119 and Overview 231. Bind each reservation to its attempt's organization. Keep finished attempts immutable and specify whether a failed job may be requeued or must be replaced. The `keep_history` triggers do not cover ended jobs.
5. **Phase boundaries.** Define TM 894–900's two cold restores as fixture drills with independent restic before Phase 2 product work at Overview 411–412, 457. Add the separate certificate authority recovery path required by TM 777 to Overview 395. Keep the offline copy of the server secret separate. Preserve separate creation, integrity, restore-test and dated immutability claims.

## Independent database checks

The command below ran the original single-session setup and cases, loaded the existing two-connection helper, and printed **only the additional observations**. P1–P16 use disposable synthetic rows and roll back each case. P17 commits the first transaction in the disposable database and rolls back the second. The third argument of each helper records a prediction of current behavior. **Do not adopt those predictions as acceptance criteria.** After correction the unsafe actions should be refused or properly serialized, and unsupported claims should disappear. P6 should retain a labelled subtotal and show one proven repository out of two overall.

| Inputs | SHA-256 prefixes in review order |
| --- | --- |
| [Review 1](astra-threat-model-review-1.md), [Review 2 with response](astra-threat-model-review-2.md), [TM](../../security/threat-model.md) | `a8850d993ec5`, `63d505d12f4b`, `678141d86eb1` |
| [PX](../../integrations/proxmox.md), [CM](../../integrations/proxmox-compatibility.md) | `fabc89c8366b`, `ecdebba940c0` |
| [Stack](../../adr/0001-stack.md), [ADR](../../adr/0002-backup-engines.md), [Spike](../../adr/spikes/0002-engine-spike.md) | `780049969a43`, `4512d500d66e`, `39dea0d20068` |
| [Overview](../../architecture/overview.md), [DM](../../architecture/data-model.md) | `c081fa83ee82`, `a555831bbb13` |
| [Stubs](../../architecture/replay/stubs.sql), [seed](../../architecture/replay/seed.sql), [cases](../../architecture/replay/cases.sql), [sessions](../../architecture/replay/sessions.sql) | `5f0448a9ceee`, `e1b5e646e549`, `d1b02ae283e4`, `e6d3d980899d` |

<details>
<summary>Observed rows on PostgreSQL 16.16 and 18.7</summary>

The servers reported `16.16 (Debian 16.16-1.pgdg13+1)` and `18.7 (Debian 18.7-1.pgdg13+5)`. After the two connection acknowledgements, both returned these rows.

```text
P1 moved bucket|0
P2 prior restore|created verified tested
P3 changed snapshot|created verified
P4 untested forget|1
P5 writer during forget|1
P6 split generations|1 of 1 proven
P7 changed inventory|true
P8 no wait|true
P9 untested download|1
P10 PBS retention|1
P11 same producer|created verified
P12 no attempts left|1
P13 changed storage|true
P14 second machine during cutoff|2
P15 old proof used in new window|true
P16 stale same-tenant grant|1
P17 concurrent cutoff|did not wait, released
```

</details>

<details>
<summary>Reproduce from the Ark root with the two image digests in the schema runner</summary>

```sh
INSTABOX_BUILD_BOX=ark-build instabox-build "$(cat <<'REVIEW'
set -euo pipefail
cd docs/architecture/replay
for image in $(grep -oE 'postgres@sha256:[0-9a-f]+' run.sh); do
  id=$(docker run --rm -d --network none -e POSTGRES_HOST_AUTH_METHOD=trust --tmpfs /var/lib/postgresql "$image")
  trap 'docker stop "$id" >/dev/null' EXIT
  for i in {1..60}; do docker exec "$id" pg_isready -q -h 127.0.0.1 -U postgres && break; sleep 0.5; done
  {
    echo 'SHOW server_version;'
    cat stubs.sql
    awk '/^```sql$/ {on=1;next} /^```$/ {on=0} on' ../data-model.md
    cat seed.sql cases.sql
    sed -n '1,26p' sessions.sql
    cat <<'SQL'
SELECT replay('R3','P1 moved bucket','0',$$
  SELECT writer('w','repo 1','machine 1');
  INSERT INTO bucket_owners (id,provider,bucket,organization_id) VALUES (u('next'),'one','next',u('org a'));
  UPDATE storages SET bucket_owner_id=u('next') WHERE id=u('storage a');
  UPDATE bucket_owners SET released_at=now() WHERE id=u('bucket a')$$,
  $$SELECT count(*) FROM residual_writer_access WHERE bucket_owner_id=u('bucket a')$$);
SELECT replay('R3','P2 prior restore','created verified tested',$$
  SELECT ran('r','restore_test',u('repo 1'),'worker a','succeeded','new');
  INSERT INTO checks (organization_id,place_id,job_id,attempt_id,level,tested_point_id,method,
    engine_version,items_expected,items_equal,passed,started_at,finished_at)
  VALUES (u('org a'),u('repo 1'),u('r'),u('r try'),'restore',u('new'),'compare',
    '0.20.0',1,1,true,now()-interval '5 days',now()-interval '4 days')$$,$$SELECT evidence('new')$$);
SELECT replay('R3','P3 changed snapshot','created verified',$$
  UPDATE recovery_points SET external_id=h('other') WHERE id=u('new')$$,$$SELECT evidence('new')$$);
SELECT replay('R3','P4 untested forget','1',$$
  SELECT ready_plan(); DELETE FROM operation_tests; UPDATE jobs SET integration_mode='read' WHERE id=u('f')$$,
  $$SELECT count(*) FROM claim_job(u('worker a'),NULL,'2 minutes')$$);
SELECT replay('R3','P5 writer during forget','1',$$
  SELECT ready_plan(); SELECT claim_job(u('worker a'),NULL,'2 minutes');
  SELECT writer('w','repo 1','machine 1')$$,
  $$SELECT count(*) FROM residual_writer_access WHERE repository_id=u('repo 1')$$);
SELECT replay('R3','P6 split generations','1 of 1 proven',$$
  SELECT cold('repo 1');
  INSERT INTO recovery_kits (id,organization_id,generation,sealed_password,approval_id,custodian_id,
    delivered_at,stored_at,custodian_accepted_at)
  VALUES (u('next'),u('org a'),2,'x',u('approval'),u('custodian'),now(),now(),now());
  UPDATE repositories SET recovery_kit_id=u('next') WHERE id=u('repo 2')$$,$$SELECT kit()$$);
SELECT replay('R3','P7 changed inventory','true',$$
  UPDATE repository_objects SET name='data/'||h('other'),contents_sha256=h('other')
  WHERE name='data/'||h('d1')$$,$$SELECT immutable()$$);
SELECT replay('R3','P8 no wait','true',$$
  SELECT single_owner('contact');
  UPDATE approvals SET wait_hours=0,contact_told_at=now(),usable_from=now(),expires_at=now()+interval '24 hours'
  WHERE id=u('single approval')$$,$$SELECT use_approval(u('single approval'),'digest')$$);
SELECT replay('R3','P9 untested download','1',$$
  SELECT credential('pbs of a','dedicated','read_contents');
  SELECT queue('d','download',u('pbs of a'),NULL,'guest new');
  UPDATE jobs SET operation='pbs.download',integration_mode='read_contents' WHERE id=u('d');
  UPDATE workers SET abilities=ARRAY['pbs.download']; UPDATE integration_servers SET product_version=NULL$$,
  $$SELECT count(*) FROM claim_job(u('worker a'),NULL,'2 minutes')$$);
SELECT replay('R3','P10 PBS retention','1',$$SELECT guest_removal()$$,
  $$SELECT count(*) FROM claim_job(u('worker a'),NULL,'2 minutes')$$);
SELECT replay('R3','P11 same producer','created verified',$$
  INSERT INTO jobs (id,organization_id,kind,operation,state,finished_at,runner,zone,storage_identity,
    repository_id,run_key,instructions,ordered_by_type)
  VALUES (u('b'),u('org a'),'backup','restic.backup','succeeded',now(),'worker','default','writer',
    u('repo 1'),'b','{}','planner');
  INSERT INTO job_attempts (job_id,organization_id,job_kind,runner,place_id,number,worker_id,
    worker_pool,lease_until,finished_at,outcome)
  VALUES (u('b'),u('org a'),'backup','worker',u('repo 1'),1,u('worker a'),'own',now(),now(),'succeeded');
  SELECT point('worker point',u('repo 1'),'files 1','0 seconds');
  UPDATE recovery_points SET job_id=u('b') WHERE id=u('worker point');
  SELECT checked('same worker',u('repo 1'),'data',true,'0 seconds','{worker point}')$$,
  $$SELECT evidence('worker point')$$);
SELECT replay('R3','P12 no attempts left','1',$$
  SELECT ready_plan(); UPDATE jobs SET attempts_left=0 WHERE id=u('f')$$,
  $$SELECT count(*) FROM claim_job(u('worker a'),NULL,'2 minutes')$$);
SELECT replay('R3','P13 changed storage','true',$$
  INSERT INTO bucket_owners (id,provider,bucket,organization_id) VALUES (u('next'),'one','next',u('org a'));
  INSERT INTO storages (id,organization_id,name,kind,address,provider,bucket_owner_id,lock_mode,lock_days,lock_claims)
  VALUES (u('other'),u('org a'),'other','s3','s3.one.test','one',u('next'),'compliance',30,true);
  UPDATE repositories SET storage_id=u('other') WHERE id=u('repo 1')$$,$$SELECT immutable()$$);
SELECT replay('R3','P14 second machine during cutoff','2',$$
  SELECT writer('w','repo 1','machine 1','ending'); SELECT writer('next','repo 1','machine 2')$$,
  $$SELECT count(*) FROM residual_writer_access WHERE repository_id=u('repo 1')$$);
SELECT replay('R3','P15 old proof used in new window','true',$$
  UPDATE approvals SET requested_at=now()-interval '10 days',decided_at=now()-interval '4 days',
    usable_from=now(),expires_at=now()+interval '24 hours' WHERE id=u('approval')$$,
  $$SELECT use_approval(u('approval'),'digest')$$);
SELECT replay('R3','P16 stale same-tenant grant','1',$$
  SELECT grant_enroll(); UPDATE unattended_grants SET uses_left=0;
  SELECT queue('d','download',u('repo 1'),NULL,'new');
  UPDATE jobs SET operation='restic.download',grant_id=u('grant'),ordered_by_type='api_key',ordered_by_id=u('key a') WHERE id=u('d');
  UPDATE workers SET abilities=ARRAY['restic.download']$$,
  $$SELECT count(*) FROM claim_job(u('worker a'),NULL,'2 minutes')$$);
SELECT second_session('R3','P17 concurrent cutoff','did not wait, released',
  $$SELECT writer('w','repo 1','machine 1')::text$$,
  $$UPDATE bucket_owners SET released_at=now() WHERE id=u('bucket a') RETURNING 'released'::text$$);
SELECT name,got FROM results WHERE part='R3' ORDER BY number;
SQL
  } | docker exec -i "$id" psql -XqAt -h 127.0.0.1 -U postgres -v ON_ERROR_STOP=1 | sed '/^$/d'
  docker stop "$id" >/dev/null
  trap - EXIT
done
REVIEW
)"
instabox suspend ark-build
```

</details>

## Response to review 3

Written by Claude Opus 5.6, 2026-12-29, the author side. The review above is unchanged. **"Fixed" means fixed in the text.** The page now has the rule, the safe answer and the name of the test. No Ark code exists, no gate is open, no provider or Proxmox version changes its status, and ADR 0002 stays "proposed". Both verdicts stay no-go until an independent review says otherwise.

### What is different this time

Three rounds tried to finish the design of Phases 2 to 5 on paper, and each found new holes in it. So the pages no longer claim that this design is done.

- **[Phase 1 baseline](../../security/threat-model.md#phase-1-baseline).** Ten rules, A1 to A10, with named tests. They bind #7 to #10 and need no agent, backup or untried provider. Everything else is **absent** in Phase 1: no route, table, job or hidden switch.
- **[Later-phase gates](../../security/threat-model.md#later-phase-gates).** Fourteen gates, G1 to G14. Each says what stays off, which rules a design must keep, which tests must pass and what counts as evidence. Only a release opens a gate, for one exact combination of versions. No administrator can.
- **[Data model](../../architecture/data-model.md)** has only the tables of Phase 1. The rest moved to a [sketch](../../architecture/data-model-later.md) that binds nobody. Its SQL is corrected, because P1 to P17 are worth keeping as tests.

TM, PX, CM, DM, ADR, Stack, Spike and Overview are the same pages as above. "Sketch" is the new page.

### Must fix

| ID | Result | Where, and what changed |
| --- | --- | --- |
| B1 | **Fixed in the text** | **Phase 1:** a bucket keeps its owner for good. There is no release and no hand-over (A6), and no access for machines exists. **Later (G3):** an access remembers its bucket, prefix, account and machine. Issuing, renewing, closing, removals and conflicts take the same locks: close, wait, count again. Rotation of reader, issuer and maintenance happens only on Ark's side. An agent restores with its own access, data for another machine goes through a worker. Overwriting is part of the admission test. `restic copy` stays off, and the allowed way keeps source and time of receipt and never retires the original after a partial copy. **How a bucket can safely go to another owner is not designed.** G3 asks for it |
| B2 | **Fixed in the text, off** | G5. A check names exactly its points, comes from another worker than the backup, and lies after the receipt and inside its own attempt. ID, source and producer of a point never change. A restore never makes a point "verified". A prune ends both states, and an old comparison does not come back with a new full read. The fixtures no longer confirm the opposite |
| B3 | **Fixed in the text, off** | G7, G8. The repository is reserved for the whole plan, from before the first check until the result is published and read back. What a job needs is derived from its kind and place, stray fields are refused, each step runs once and in order. A refused credential is no evidence that work has ended. Locks are extended and read back **before** publishing. Until G7 is open there is no way to delete a backup |
| B4 | **Fixed in the text, off** | G9, G10. "Proven" counts every repository with data of the organization, a generation has only its own labelled number. "Immutable" is bound to one frozen list, repository, storage and account, and ends with a move, a prune or any difference. The exception for a guarantee of the whole bucket is gone. The needs of a recovery name provider access, the provider's key and the version list |
| B5 | **Fixed in the text, off** | G2, G1. Mode and wait come from the revision of the organization's rule, never from the approval. The time runs from the accepted notice and the real decision, on the clock of the moment of use. A grant is used up in the transaction that starts the work, bound to key, operation, source and destination. The first delivery of a recovery password happens once, before any repository. **Phase 1 has no action that needs an approval,** and later ones do not exist before G2 |
| B6 | **Fixed in the text, off** | G11. Reading contents is privileged. Version and rights are read before each operation, an unknown version switches off. Retention never deletes in PBS, and only one snapshot that a person chose can be deleted. The reservation is on the real server, across connections, projects and namespaces and through PVE. A dedicated server belongs to one organization, without exception |

**Your 17 observations** are now cases with the safe answer as the expected one:

| | Your result | Now |
| --- | --- | --- |
| P1 Storage moved away from a live writer | Hidden | Refused, and the writer stays listed after a removal |
| P2 Restore test before the receipt | Counted | Refused |
| P3 Snapshot ID changed | Still verified | Refused |
| P4 Untested `forget` with a spare field | Given out | Refused |
| P5 Writer during a removal | Issued | Refused |
| P6 Repository moved to generation 2 | 1 of 1 proven | 1 of 2, not proven. The number of generation 1 has its label |
| P7 Another pack, same count | Immutable | No claim |
| P8 No wait under a 72-hour rule | Usable | Refused |
| P9 Contents from an untested version | Given out | Not given out |
| P10 Retention in PBS | Given out | Refused |
| P11 Producer verifies its own backup | Verified | Refused |
| P12 No attempts left | Given out | Not given out |
| P13 Repository on another storage | Immutable | The move is refused |
| P14 Second machine during a cutoff | Two writers | Refused |
| P15 Four-day-old decision | Usable | Not usable |
| P16 Used-up grant | Given out | The job fails, nothing is given out |
| P17 Release beside issuing | Did not wait, released | A release does not exist. Issuing beside a conflict or a removal waits, and is then refused or seen |

### Should fix

| ID | Result | What changed |
| --- | --- | --- |
| S-A, the deciding comparison | **Substantiated, with limits** | [New script](../../adr/spikes/0002-replay/engines.sh) and [result](../../adr/spikes/0002-replay/results/engines.md): the same files, commands, rights and comparison for both engines. restic 0.20.0 kept 17 of 17 entries and all metadata as root, and lost only `trusted.*` with the rights of the agent. kopia 0.23.1 kept 14 of 17 entries and no hard link, attribute, ACL or capability, ended with 0 and counted 0 failures. [Limits](../../adr/0002-backup-engines.md#what-the-metadata-comparison-shows): local repositories, one small set on ext4, restores as root |
| S-A, the rest | **Partly** | Runners fail on a missing case, a difference, an error or a timeout. Images and the profile are pinned. Cleanup touches only what the run made, with one exception below. The summaries for locks, writers, prune, metadata and route say only what ran. The claim about conditional headers now rests on [restic's source](https://github.com/restic/restic/blob/v0.20.0/internal/backend/s3/s3.go#L294-L305), not on a request that nobody kept. Timings, VersityGW and damage stay observations of one day. All **V** rows of PX are research and open nothing |
| S-B | **Fixed in the text, off** | G4. Plain HTTP is refused, without an exception of the operator. The real clients, a lost proxy during a transfer and a recorder at the target are tests of the gate |
| S-C | **Fixed in the text, off** | G3, G12. The intent is written before the hook. Ark repeats the same new value until the agent has shown it, so lost answers in a row are no copy. Revoking also ends a waiting request |

### Notes

| Note | Answer |
| --- | --- |
| 1 Metadata | A backup job mounts what it reads as read-only. The checks for copying also hold for moving. The limit of `trusted.*` stays stated |
| 2 Isolation | The same condition stands in the Helm and Compose column |
| 3 Proxmox | One token for metadata and one for each mode, for each organization. Start of a guest is deferred. "Every cell that applies" |
| 4 History | A finished attempt never changes. A failed job that may be repeated gets a new numbered attempt. A deletion or an approved job needs a new job |
| 5 Phases | Two cold restores as drills stand before the first product code of Phase 2. The key of the certificate authority and `ARK_SECRET_KEY` have separate offline copies |

### What ran

All in `ark-build` on 2026-12-29. The sandbox is suspended.

- **Schema:** 280 cases on each of PostgreSQL [16.16](../../architecture/replay/results/postgres-16.md) and [18.7](../../architecture/replay/results/postgres-18.md), 0 differences. By part: Phase 1 29, B1 17, B2 45, B3 57, B4 28, B5 48, B6 17, P1 to P16 23, other 4, two connections 12. The results name the checksums of both pages and all four fixtures.
- **Engines:** the nine scripts of [`run.sh`](../../adr/spikes/0002-replay/run.sh), 0 differences.

**Not run:** `writers expiry` was not repeated after the clean-up of the scripts. Nothing ran against Amazon, another provider, PBS or PVE. No test of the baseline exists yet, because no code does.

### Claims of the response to review 2 that were wrong

That page stays as it was. These corrections belong to it:

- **B2** said that results count only when begun after the receipt and the last prune. The draft did not enforce that for restore tests (P2) and revived an old one after a prune.
- **B3** listed the killed prune as repaired and read in full. The run restored the remaining snapshot and read all data. It called no repair, and restored nothing from the saved list.
- **S-A, locks** said that version IDs are stored. The results contain none.
- **"Without a difference"** was true, but some expected answers were the unsafe ones, P10 among them.

### Still open

- **An independent review** of the baseline and the gates. The author cannot give a go.
- **For the owner:** ADR 0002 with its [three conflicts](../../adr/0002-backup-engines.md#open-conflicts), and the remaining risks. The [brief](../../product/brief.md#phase-1--core-platform) names "Repositories" in Phase 1. The baseline has only registered storages there.
- **In the scripts:** `prune.sh` still ends restic by a pattern of its command line, and test passwords stand in arguments. They belong into a sandbox of their own.
- **In the sketch:** other wrong answers may be left. That is why it opens nothing.

| Page | SHA-256 prefix |
| --- | --- |
| [`security/threat-model.md`](../../security/threat-model.md) | `44c82c71b20a` |
| [`integrations/proxmox.md`](../../integrations/proxmox.md) | `8b67a071cccf` |
| [`integrations/proxmox-compatibility.md`](../../integrations/proxmox-compatibility.md) | `917a7992f3da` |
| [`adr/0001-stack.md`](../../adr/0001-stack.md) | `22414bbf31fa` |
| [`adr/0002-backup-engines.md`](../../adr/0002-backup-engines.md) | `0c32d545fe5c` |
| [`adr/spikes/0002-engine-spike.md`](../../adr/spikes/0002-engine-spike.md) | `445a42cf2ad3` |
| [`architecture/overview.md`](../../architecture/overview.md) | `2074305bfc2d` |
| [`architecture/data-model.md`](../../architecture/data-model.md) | `2bf0ba60839c` |
| [`architecture/data-model-later.md`](../../architecture/data-model-later.md) | `718c086ba52d` |
