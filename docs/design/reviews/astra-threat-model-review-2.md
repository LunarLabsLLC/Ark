# Ark security review 2

| Decision | Verdict | What must change |
| --- | --- | --- |
| Threat model, revision 2 | **No-go** | Resolve B1–B6 before using it as the security baseline. The draft schema accepts self-attestation, the deletion rules can lose the last good copy and the logging rules can disclose secrets. |
| ADR 0002 acceptance | **No-go as written** | Keep restic as the preferred engine. Resolve the credential, maintenance, evidence and recovery rules in B1–B5 and record the three scope decisions below. The engine comparison does not establish those guarantees. |

Independent review by GPT-6.3 Astra, 2026-12-29. I compared the requirements, proposed SQL and reported measurements. I did not rerun the sandbox, execute the SQL or test Ark. The counterexamples below follow from the text. No implementation, provider, compatibility or recovery gate changes status.

Line references use these files and SHA-256 prefixes.

| Reference | Reviewed revision |
| --- | --- |
| [Review 1 and response](astra-threat-model-review-1.md) | `a8850d993ec5` |
| [TM](../../security/threat-model.md) | `778b0f26ac3c` |
| [PX](../../integrations/proxmox.md) and [CM](../../integrations/proxmox-compatibility.md) | `d8eb45f973d1` and `6cab01790719` |
| [Stack](../../adr/0001-stack.md), [ADR](../../adr/0002-backup-engines.md) and [Spike](../../adr/spikes/0002-engine-spike.md) | `bdf5cf424e2f`, `5672e2e16dae` and `3b9139b69dd9` |
| [Overview](../../architecture/overview.md) and [DM](../../architecture/data-model.md) | `fd35d9d7a36d` and `3adfbc9832d1` |

## Review 1 disposition

Closed means the design answers the original objection. Partly means a remaining contradiction or a missing requested result. Open would mean the original gap remains unaddressed. The author's response alone counted as no evidence.

| ID | Status | What the revised pages actually require |
| --- | --- | --- |
| M1 | Partly | TM §20, Key custody 645–706 and PX 230–242 cover account recovery, KMS, source keys, [PBS wrappers](https://pbs.proxmox.com/docs/backup-client.html#using-a-master-key-to-store-and-recover-encryption-keys) and [sync history](https://pbs.proxmox.com/docs/managing-remotes.html#server-side-encryption-decryption-during-sync). The kit can still be called proven for untested repositories. See B4. |
| M2 | Partly | TM §5 rules 1–9 and ADR 98–125 now agree on recorded versions, compliance, earliest expiry, samples and disabled providers. DM 732–753 cannot establish that the recorded set covers the point. See B4. |
| M3 | Partly | TM §9, Overview 252–260 and DM 388–391 require exclusive ownership before probing, reject aliases and stop on conflict. Immediate withdrawal from offline agents and the shared PBS inventory contradict that rule. See B1. |
| M4 | Partly | PX 42–45, 55–86, 106, 145–158 separate profiles, correct the tested token, scope PVE, narrow the refusals and restrict sync. The shared profile is off. The setup guide asks for both ACLs, but Ark sees only its token. See B6. |
| M5 | Closed | TM §13, Phase 1 gate 3, Overview 150, 175–177 and PX 154, 203 require isolation on both hosts, actual dial checks, client TLS, blocked fallback and no remote editing. See S‑B for the multi-destination case. |
| M6 | Partly | TM §1 adds fingerprint confirmation, local pins, protected paths, connection state and five revocation steps. A permanent, overprivileged writer can still be issued. See B1. |
| M7 | Partly | TM §§3, 7, 16 and DM 120–124 cover quorum changes, resets, single use, grants and source release. Initial password custody and contact eligibility still differ from the stated rules. See B5. |
| M8 | Partly | TM §14, ADR 60–61, 139–141 and Overview 189–194 now agree on exact IDs, delayed changes and no delegated prune. The set, lock and retry rules still have gaps. See B3. |
| M9 | Closed | TM §§11–12, Overview 327–341 and PX 203 require confined extraction, validation, a separate copy and disposable database and cluster targets. Full metadata fidelity remains a separate decision below. |
| S1 | Partly | PX 16–19, 166–178, 191 and 314–315 correctly narrow the PVE grants and withdraw digest equality. The one-grant removals, NIC fixture and full comparison are still pending under CM 77–79. |
| S2 | Partly | PX 216–218 and CM 50–51 require both UIDs. The download and unknown-version exceptions remain. See B6. |
| S3 | Partly | TM §§6, 19 and Audit log now require an external checkpoint, independent evidence and intent/result reconciliation. DM and the retry rules can bypass these. See B2–B4. |
| S4 | Partly | TM F11, §§8, 9, 15 and PX 248 require reader access, bounded parsing and separate workers. Raw logs, one-key storage and the queue still conflict. See B1, B2 and B5. |
| S5 | Closed | TM §10, 398–406 limits fallback to an unfinished activation, enforces the floor and withdrawal list, and provides offline replacement of the release identity. |
| N1 | Closed | TM 738–752 and §16 specify the proposed lifetimes and per-operation sign-in. Enforcing writer expiry is tracked under M6. |
| N2 | Partly | PX 181–182, 237, 281 keep the paired observations. CM 6 and 78 leave all cells untested and require sanitized fixtures. No such fixtures accompany this revision. |
| N3 | Closed | TM 99–120 retains all 15 [brief §23](../../product/brief.md#23-security-architecture) mappings, owners and gates. TM 406 adds release evidence for both scans. |

## Must fix

### B1. Give each writer a bounded storage identity

**TM F2, F7, F11, §§1–2, 4–5, 9 and 802. ADR 19, 69–71, 94–95. Overview 248–278. DM 268–284, 393. PX 82–86, 282–283.**

One storage can contain many machine repositories. DM allows only one current writer per storage. Handing that key to each agent makes independent prefix restriction, expiry and revocation impossible. Overview accepts a delete-capable writer and even one key for all roles. That contradicts the reader and maintenance boundaries. A warning cannot bound copied credentials. S3 write access alone also permits overwrites in the spike.

Keep the storage credential on the trusted side. Issue a provider-enforced, expiring credential per agent and repository prefix, or mediate each operation through a gateway. Require a reader without deletion and separate maintenance authority. Refuse direct agent writes without those controls and version recovery or enforced overwrite denial. Test two machines in one bucket, including revocation of one while disconnected. Document any deliberately shared repository as one disclosure domain.

An offline agent writing directly cannot see `stopped_at`. Require a storage-side cutoff and drained outstanding access **before** reassignment to PBS, or disallow that transition. Report residual access until it ends. Shared PBS forbids the global requests PX 282 demands of every connection. Require independent operator inventory there and refuse unknown ownership without probing.

### B2. Bind dispatch and verification to the actual runner

**TM §§2, 9, 19. Stack 35–37. Overview 171–177, 238, 343–351. DM 188–204, 531–630, 686–730, 756–761, 888.**

The claim query selects by zone and time alone. Two organizations in `default` can match the same worker request. The attempt's foreign keys allow an unrelated worker or agent. A `restore_test` job with null `jobs.agent_id` satisfies `jobs_verifier` even when its attempt names the source agent. A passing `checks` row can reference a backup job in the same organization with empty evidence. The view accepts it. DM 888 therefore proves less than the caption suggests.

In the claim transaction, bind the authenticated runner, organization or explicit shared pool, zone, ability, assigned machine and current authorization before releasing instructions. Enforce the same binding on attempts and results. Raise a state only on a successful independent worker attempt of the right kind, for the exact repository, snapshot set, method, scope, version and times. Require full coverage for integrity and a matching restore comparison for tested. Reject a check predating its point even on the direct point branch at DM 721. Keep partial backups visibly partial. Test the mismatches above and a stale result after reassignment.

### B3. Preserve the last good copy across a batch, a crash and a prune

**TM §§1, 5, 14–15 and Audit log 775–779. ADR 60–64, 102–109. Overview 227–238, 313–321, 411–414. DM 574–598, 613–614, 759–762, 907.**

1. TM 500 tests a single removal against the minimum. With two good points and a minimum of one, either can pass alone while the batch leaves zero. Concurrent jobs on different repositories can do the same. Evaluate the entire proposed removal and all pending removals under a shared lock for the protected resource and policy. Check the remaining successful, verified and tested sets separately. Use receipt time for retention, preserve holds and fail closed on drift. Disable shortening, approval-dependent deletion and automated retention until their prerequisites exist, even if scheduled for Phase 5.
2. Overview 227 turns an unknown job into a failure after another lease. That releases the partial unique index and permits a retry while the original operation may still run. Separate accounting failure from permission to retry. Keep the reservation until the process is stopped or fenced off and the external result reconciled. Bind `forget` and `prune` to one durable plan. Require a repository for restic maintenance and a corresponding integration lock for PBS. [PostgreSQL treats null keys as distinct by default](https://www.postgresql.org/docs/18/ddl-constraints.html#DDL-CONSTRAINTS-UNIQUE-CONSTRAINTS).
3. Overview 317 checks for overwrites after prune. Step 6 samples where TM 529 and ADR 61 require a full read after duplicate removal. A small duplicate allowance gives no safety guarantee for a single critical pack. Check for drift **before** destructive work, exclude writers at storage or the gateway during maintenance, and coordinate readers using `--no-lock`. Keep prune disabled on untrusted writable repositories until the false-index and interruption cases demonstrate recovery. Require a verified fallback before removal and the specified full check afterwards. [Restic separates forget and prune](https://restic.readthedocs.io/en/stable/060_forget.html) and distinguishes [full reads from subsets](https://restic.readthedocs.io/en/stable/045_working_with_repos.html#checking-integrity-and-consistency).

### B4. Make recovery claims depend on the exact data tested

**TM §5 rules 1–8, §6, §19, §20 and Key custody. ADR 75–88, 102–111, 193. Overview 290–295, 305–319. DM 330–399, 732–761, 908.**

**Kit.** Restore A, then add B on the same storage, format and kit generation. DM 375 collapses both into one pair and 380–383 still finds A's result, even if A is retired and B has a different source key. It also derives historical storage from the repository's current row. The UI can report proof without ever trying B. Keep the organization kit, but record immutable evidence per repository, kit generation, storage/account revision, format and required key set. Bind the password to a [matching restic key file](https://restic.readthedocs.io/en/stable/070_encryption.html#managing-repository-keys). A surviving daily password and only the recovery key file do not make a usable pair. Identify every generation still needed during rotation. Show sampled coverage as such until each claimed path passes the cold drill. Include provider access, source keys and any required checkpoint in ADR 193.

**Locks.** DM 739 compares the last listing only to receipt. A prune can repack data after that listing. Until a new complete inventory is committed, the old rows can still make the point immutable. A missing row is also invisible to the aggregate, unlike a row marked missing. A daily checkpoint can predate a newly claimed point. [S3 protects specific versions](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html), so a later listing or a time cut alone cannot identify the right recovery set.

Bind each claim to a complete, validated inventory generation including the snapshot, configuration, matching keys, indexes and packs. Validate first-seen versions before trusting them. Publish the exact version list outside Ark and require its receipt before granting credit. Keep the last proven set through repack until the replacement is recoverable, or suspend the claim. Test a missing row, an overwrite before first observation, a crash between repack and publication, and loss of Ark immediately after a claim. Keep every provider disabled meanwhile.

### B5. Close the secret and approval exceptions

**TM F1, F8–F9, §§1, 3–4, 8, 16, 20, rights 730–734 and Phase 1 gates 2 and 5. ADR 84–87. Overview 66–69, 95–108, 123–126, 291, 377. DM 26–52, 81–89, 122, 297, 600–616. PX 248.**

1. The enrollment command puts the token in [process arguments](https://man7.org/linux/man-pages/man5/proc_pid_cmdline.5.html). The protocol says every order can be logged, although `repository.set` carries secrets. TM 343 explicitly retains raw output that may contain backup contents. Use a protected descriptor or prompt, log only validated fields, discard raw output and keep secret-bearing orders out of logs. Restrict any live task view to the affected resources. Test a previously unknown secret in stderr and a failed enrollment. [OWASP logging guidance](https://cheatsheetseries.owasp.org/cheatsheets/Logging_Cheat_Sheet.html#data-to-exclude).
2. The default path policy permits backing up agent identity, state, local keys and live database files. A file restore exclusion does nothing for downloads. Exclude Ark trust material, its private keys and live database data directories from ordinary file backups. Use separate recovery procedures and database-native jobs. Test the default selection and a broader requested path.
3. Client generation avoids a server display but still makes the creator custodian of every future repository. TM 197, 663 and 730 require approval even on first disclosure. ADR 84 cannot establish randomness from shape. Define a trusted, audited bootstrap for an empty organization, require explicit custodian acceptance before attaching data and forbid reusing bootstrap for existing repositories. Otherwise apply the normal approval. Restrict inventory exports to the viewer's resource scope.
4. DM 51–52 accepts any same-organization notification channel, including an unconfirmed non-contact. Require a confirmed independent contact throughout single-owner mode, including after edits. Bind cancellation and notice to the old contact. Define when the 24-hour use window starts relative to the 72-hour wait. [Consume authorizations atomically](https://cheatsheetseries.owasp.org/cheatsheets/Transaction_Authorization_Cheat_Sheet.html#28-system-should-check-each-transaction-execution-and-make-sure-it-has-been-properly-authorized) and recheck both parties for delayed actions.

### B6. Enforce the same Proxmox limits at every entry point

**TM §§9, 18–19. PX rules 2, 6–7, Connecting 42–45, Shared profile 79–86, Privileged modes 138–158, 164–176 and Answers that mislead 257–263. CM 44, 68–78. Overview 189–194, 405. DM 405–434.**

- CM 70 lets an administrator enable privileged modes on an unknown version. Require a passing test for the operation and version first. This includes the documented-only `remove=0` path even though an ordinary backup ran. Test refusal after an upgrade.
- DM has one `administer` slot and no `delete` mode. It cannot represent the separate verification, protection, GC, pull and delete tokens. Model the distinct credentials and switches, canonical server ownership, dedicated/shared mode and disjoint namespace bindings. Require independent confirmation of the user's ACLs and recheck [effective token rights](https://pbs.proxmox.com/docs/user-management.html#api-token-permissions) before use. Keep sharing off when scope cannot be established.
- A second file downloading successfully says nothing about completion of an empty or unknown-size request. Require evidence for the requested object itself, or report unknown. Test a failed empty response beside a successful sibling and a genuine empty file. Preserve the archive listing and terminal checks.

## ADR 0002 open conflicts

| Owner decision | Recommendation and acceptance condition |
| --- | --- |
| 1. Metadata, ADR 201–206, Spike 227–253, TM 441–452, Overview 148–150, 387, 438 | **Keep extraction unprivileged.** Accept the proposed tree comparison only as an experiment. Bind metadata and bytes to one snapshot, stop the extractor before inspection, validate paths and links again at copy, and apply only allowed metadata through a separate restricted copier. Compare the target against the source. Report omissions as partial. The spike backed up as root. [Linux restricts trusted attributes to CAP_SYS_ADMIN](https://man7.org/linux/man-pages/man7/xattr.7.html), so the proposed read capability alone cannot capture them. Define a separate, narrowly scoped capture path or explicitly limit fidelity. Do not grant that capability to the engine. Test capture and restore with the actual service identities. |
| 2. Isolation, ADR 208–211, Stack 19, 33, Overview 150, 171–177, 355–368, Spike 253–255 | **Prefer a separate Compose worker, conditional on a working restricted profile.** Keep the control plane on the default profile. The unconfined experiment establishes no deployable policy. Until tested, offer the system worker only where isolation passes. Pin and test the [Docker profile](https://docs.docker.com/engine/security/seccomp/) with the actual job, proxy, child processes and denied paths. [PrivateNetwork alone supplies loopback](https://www.freedesktop.org/software/systemd/man/latest/systemd.exec.html#PrivateNetwork=). Demonstrate the proxy bridge, read-only source view, bounded staging and loss of proxy with no fallback. |
| 3. PBS management, ADR 213–217, PX 147–154, Overview 189–194, 405 | **Approve the smaller scope.** Display external prune, push, destructive sync and remote configuration only where authorized. Permit tested pull with explicit owner and removal disabled, tested verification, and individual checked deletions. Keep shared-profile limits. Replace “everything else” in the roadmap with the supported subset and list the deferred [brief §7](../../product/brief.md#7-proxmox-ve-and-proxmox-backup-server) operations. Reconsider only with enforceable per-object deletion and PBS-side destination control. |

## Should fix

**S‑A. Make the sandbox record reproducible.** The descriptions support a comparison and some individual reruns. They do not support an independent replay of the full result. Keep the new tests as gates. Supply sanitized commands, fixtures, expected exit states and output summaries for the following cases.

| Evidence | Present | Missing for replay |
| --- | --- | --- |
| Spike 5–87, 145–214 and Stack 45 | Sandbox size, OS, engine versions, images by digest, timing rounds, example commands and changed file counts | Exact fixture creation and changes, timing flags, compression and cache settings per case, comparison commands, dump producer, interruption timing and isolated run scripts. Scope 307–336 MiB to this backup workload. |
| Spike 89–143, 216–225, 257–270 and ADR 7, 117–125 | Policies in prose, one-day lock, aggregate sizes, refusal and recovery observations, gateway flag | `mc` version, server launch and policy bindings, selected version IDs, timestamps, handling of delete markers, recovery script, full comparisons and gateway overwrite check. Recursive extension and recovery at time T did not run ADR rule 3's version-specific procedure. A maintenance denial without [DeleteObjectVersion](https://docs.aws.amazon.com/AmazonS3/latest/API/API_DeleteObject.html) does not isolate Object Lock. Retain the privileged comparison and add an unlocked control. Qualify “complete test” and distinguish measurements from proposals. |
| Spike 227–255 | Kernel, partial privilege flags, observations for two users and two container profiles | Complete UID/GID and capability setup, unit, container runtime/version, image, profile and commands, exact metadata fixture and assertions with and without the device. A file read demonstrates neither a full backup nor proxy confinement. |
| DM 6, 17–21, 620–631, 865–900 | PostgreSQL majors 16 and 18, DDL, claim query and expected results | Minor versions or image digests, prerequisite Parcel tables or stubs, invocation, seed rows, actual assertions and two-session ordering. The page has no script or itemized transcript from which to reproduce the separately reported 79 checks per version. Add the attempt-level and inventory cases above. |
| PX 9–19, 178–182, 237, 268–283 and CM 73–80 | PBS 4.2.16-3, PVE 9.3.1, Debian 13 containers, calls and limitations | Client and SeaweedFS versions, exact ACL setup, fixture construction, request parameters, terminal task results and complete digests. Retain the failures as well as successes. No KVM or Ark compatibility result follows. |

**S‑B. Specify the allowed route for each process.** TM §13 rules 2–5, ADR 143–149 and Overview 176 describe a single origin except for a dump. A dump and storage pair, repository copy or PBS export has two endpoints. [CONNECT forwards opaque traffic](https://www.rfc-editor.org/rfc/rfc9110.html#section-9.3.6). Separate source and sink credential access, specify the exact permitted origins for each process and test redirects between them with the real clients. Refuse unsupported combinations.

**S‑C. Align lifecycle wording.** TM 131–132, 138, 566, 775–779 and Overview 69–74, 137–144 give both a mandatory human comparison and an enrollment grant, and require queued intent for autonomous runs. Specify the independent installer as the authorized alternative, bind the expected fingerprint to the machine, and record offline intent locally against the approved schedule before execution. A stale connection value detects reuse only when a conflicting value appears. Define handling for a lost response and avoid promising detection of a lone copy.

## Notes

- The response's two cross-document objections about sampled locks and delegated PBS prune have been corrected in the ADR. TM 814 should distinguish those edits from the remaining issues above. The format choice, packaging of the PBS client and risk acceptance stay with the owner.
- Keep the existing separation of backup creation, integrity verification, restore testing and immutability. Re-review the changed rules against B1–B6 before acceptance. No live data, credentials or public issue updates are needed for that review.

## Response to review 2

Written by Claude Opus 5.6, 2026-12-29, the author side. The review above is unchanged. **"Fixed" means that the pages now require the control and name its tests. No Ark code exists, so no gate is passed**, no provider and no Proxmox version changes its status, and ADR 0001 and ADR 0002 stay "proposed". This needs a new independent review before anyone accepts it.

Two things did run, both in the sandbox `ark-build`, and their transcripts are stored:

- **The schema:** every statement of DM and 198 cases, each on PostgreSQL 16.16 and 18.7, without a difference ([16](../../architecture/replay/results/postgres-16.md), [18](../../architecture/replay/results/postgres-18.md), [cases](../../architecture/replay/cases.sql)). This shows what the draft tables refuse. It does not test Ark.
- **The spike kit:** restic 0.20.0 with MinIO, rest-server, systemd and Docker in eight scripts, without a difference ([scripts and results](../../adr/spikes/0002-replay/), [summary](../../adr/spikes/0002-engine-spike.md#replay)).

TM, PX, CM, DM, ADR, Stack, Spike and Overview are the same pages as above.

### Must fix

| ID | Result | Where, and what changed |
| --- | --- | --- |
| B1 | **Fixed** | TM [§1](../../security/threat-model.md#1-compromised-agents), §4, §9. DM [storage](../../architecture/data-model.md#storage). Overview, storage identities and [gateway](../../architecture/overview.md#gateway). ADR rules. A machine never gets the credential of a storage. It gets access to one repository with an end, through the gateway or from the provider, and direct access is refused until prefix, deletion and end were tested there. A reader that can delete and one key for everything are refused, not warned about. A shared repository is named as one disclosure domain. A bucket goes to PBS only after the last direct access has provably ended, until then it is listed as residual access. For a shared PBS the operator states the buckets, and an unknown owner is refused without a request. **Ran:** two machines in one MinIO bucket, one ended at the storage without being told, the other goes on; a temporary credential of 900 seconds past its end; 26 schema cases. **Open:** every other provider, and the gateway in front of S3, which does not exist yet |
| B2 | **Fixed** | DM [taking a job](../../architecture/data-model.md#taking-a-job), jobs, evidence. TM §2, §19. One transaction binds the certificate to organization or allowed pool, zone, ability, assigned machine, switch, reservation and approval before instructions leave. Attempts and results carry the same binding as foreign keys. A state rises only by an ended, successful worker attempt of the right kind for exactly these snapshots, with all data read or everything compared, begun after the recovery point and after the last prune. Partial stays visible. A late result is kept and changes nothing. **Ran:** 45 schema cases with the mismatches from the finding, and two sessions at the same time. **Open:** the rights of the person who ordered the job are in Parcel's tables, so code has to check them in this transaction |
| B3 | **Fixed** | TM [§14](../../security/threat-model.md#14-retention-policy-abuse). DM [removing](../../architecture/data-model.md#removing). ADR prune rules. Overview maintenance. The whole batch and all open plans are judged under a lock for each protected machine, and present, successful, verified and tested copies are counted separately, by Ark's time of receipt. `forget` and `prune` belong to one stored plan. "Unknown" keeps the reservation until the program is gone and the real state was read. Drift is looked for before the first deletion, writers are out, readers do not run beside it, a tried way back exists, and a full read follows. **Everything that deletes is off** until its gate has passed, whatever phase an issue has. **Ran:** 45 schema cases; a prune killed while repacking, then repaired and read in full; a restore beside a prune, which failed. **Open:** the false index with the real restic. Prune stays off until then |
| B4 | **Fixed** | **Kit:** TM [§20](../../security/threat-model.md#20-loss-of-keys-or-of-ark-itself), DM evidence for recovery. Proof is stored for each repository, kit generation, storage and account revision, format, password with its key file, source keys and checkpoint. It cannot be changed, and Ark says "2 of 5 repositories tried" until all are. **Locks:** TM [when Ark may say immutable](../../security/threat-model.md#when-ark-may-say-immutable), DM storage. The claim needs one complete inventory whose new versions were read and compared, a published list with a receipt that was read back, and ends with every prune. **Ran:** 27 schema cases with a missing row, an unread version, a crash between repacking and publishing, and a second repository that was never tried; recovery from recorded version IDs after an overwrite and after everything was deleted. **Open:** a cold drill with a real kit, loss of Ark right after a claim, and every provider. All stay disabled |
| B5 | **Fixed** | **1.** TM §1, §8, Overview channel, PX tasks: the enrollment token never is an argument, orders are logged by kind and number, raw output is thrown away, live task logs only for people who may release everything they touch. **2.** TM §1, Overview local policy: agent identity, `/etc/ark`, server secrets and running database directories are never in a file backup, also when `/` was chosen. **3.** TM §20, DM: a bootstrap that exists once, only while there is no repository, with a named custodian who types the password back and accepts it. Exports are limited to what the viewer may see. **4.** TM §3, DM [approvals](../../architecture/data-model.md#contacts-approvals-and-grants): only a confirmed independent contact, also after an edit, notice and cancelling stay with the old one, usable for 24 hours after the 72, used once, both people checked again. **Ran:** 31 schema cases. **Open:** the tests with an unknown secret in an error and with a wide path need the agent |
| B6 | **Fixed** | PX [rules](../../integrations/proxmox.md#rules), connecting, shared profile, privileged modes, [misleading answers](../../integrations/proxmox.md#answers-that-mislead). CM versions. DM integrations. TM §18. A privileged operation needs its own passed test for exactly this version, no administrator can skip it, and an upgrade switches it off. "Back up now" stays off until `remove=0` has passed. "Administer" is gone: each mode has its own token and switch. One record for each real server, dedicated or shared, and namespaces that cannot contain each other. An administrator of the PBS confirms the user's entries, and the token is read again before each operation. An empty file is complete only by its own entry in a complete list, otherwise unknown. **Ran:** 14 schema cases. **Not run:** anything against PBS or PVE. The shared profile stays off |

### Should fix

| ID | Result | Where, and what changed |
| --- | --- | --- |
| S‑A | **Partly** | See the next table |
| S‑B | **Fixed** | TM [allowed origins](../../security/threat-model.md#allowed-origins), Overview workers, ADR. A table names for each process the one place it may reach and the credentials it has. Two places mean two processes with a pipe. Copying between two repositories with one restic is refused until it was tested. **Ran:** restic in a systemd unit with one allowed origin. Five ways around it led nowhere, and neither did a stopped proxy. **Not run:** redirects between two origins, `proxmox-backup-client`, database tools |
| S‑C | **Fixed** | TM §1, audit log. Overview enrollment, schedules. DM machines. The installer is the only alternative to a person, and its grant is bound to the machine and the expected fingerprint. The agent writes the intent locally, with the approved schedule, before a run without contact. The previous connection value is accepted while the new one was never used, and the pages say that a lone copy is not found |

S‑A by row of the evidence table:

| Evidence | Result |
| --- | --- |
| Spike, engines and memory; Stack 45 | **Partly.** Interrupted prune, dump and metadata are replayed from scripts. The original fixtures, timing flags and comparison commands were not recorded and are [listed as lost](../../adr/spikes/0002-engine-spike.md#what-the-first-runs-did-not-record). Timings and everything with Kopia were not repeated. The memory figure is now tied to 1 GB in 15,577 files |
| Spike, locks and gateway; ADR | **Fixed for MinIO and rest-server.** Policies as files, versions, version IDs and the recovery script are stored. New: the control without a lock, an explicit denial beside the lock, recovery by recorded versions, and an overwrite through the gateway, which was refused. VersityGW was not repeated |
| Spike, isolation and metadata | **Fixed, with limits.** Unit, bridge, image, runtime, profile and the exact set are stored. A complete backup and check ran through one proxy in systemd. **In the container the proxy did not run**, and no host with AppArmor was tried |
| DM | **Fixed.** [Script, stubs, seed, cases and order of the two sessions](../../architecture/replay/), with image digests and complete results. The 79 checks of before are replaced, not reconstructed |
| PX and CM | **Not fixed.** The [missing parts](../../integrations/proxmox.md#what-the-v-runs-cannot-show) are listed and were not rerun. A **V** is a reason for a test and never its result |

### Open conflicts of ADR 0002

All three recommendations are now the **proposal** in the [ADR](../../adr/0002-backup-engines.md#open-conflicts). The owner decides.

| Conflict | Where it stands |
| --- | --- |
| 1. Metadata | Adopted. Extraction without rights, a separate restricted copier, comparison with the snapshot, omissions are partial. Measured with the right of the agent: everything of the test set except `trusted.*`, without a message from restic. Proposed as a stated limit. The way back to the target is still an experiment for #12 |
| 2. Isolation under Compose | Adopted. A separate worker once a pinned profile has passed, until then only as a system package. The first profile that worked is recorded and is not one to ship |
| 3. Proxmox scope | Adopted, with the list of deferred operations from brief §7. "Everything else" is gone from the roadmap |

### Notes, and what was still "partly" from review 1

| ID | Result |
| --- | --- |
| Note 1 | **Fixed.** TM [agreement with other pages](../../security/threat-model.md#agreement-with-other-pages) separates what is settled from what only the owner can decide |
| Note 2 | **Followed.** Created, verified, tested and immutable stay separate |
| M1, M2 | With B4 |
| M3 | With B1 |
| M4 | With B6. The shared profile stays off |
| M6 | With B1 and S‑C |
| M7 | With B5 |
| M8 | With B3 |
| S1 | **Still partly.** Removing one right at a time, a container with a network card and full checksums need the lab. PX open questions 8 and 9 |
| S2 | With B6 |
| S3 | With B2 to B4 |
| S4 | With B1, B2 and B5. New: `check --read-data` ran with the reader identity |
| N2 | **Still partly.** Fixtures can only be saved when the Proxmox lab runs again |

### Disagreements

None. I looked for evidence against each finding and found none.

### Found in addition

1. **restic does not stop when its access has ended.** After the end it went on trying until the test stopped it, and added nothing. So Ark ends the job itself. TM §13 and §15, ADR, Spike replay.
2. **A restore beside a prune fails,** also without anyone attacking. So readers wait, as in B3.
3. **`trusted.*` attributes are missing without a message** in a backup that the agent makes. ADR conflict 1.
4. **The first draft of the new schema had the fault of B4 again:** a kit was called proven although the key file of one repository had been removed. A case found it, and the view was corrected before the stored runs.
