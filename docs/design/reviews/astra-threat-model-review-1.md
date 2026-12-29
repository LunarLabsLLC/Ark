# Ark security review 1

**No-go for accepting #2 and #4 as the security baseline.** All 15 threats in [brief §23](../../product/brief.md#23-security-architecture) have proposed controls, test cases and owner issues. Several controls still permit the loss, disclosure or false assurance they are intended to prevent. Resolve M1–M9 in the design and retain the proposed checks as implementation gates.

Independent review by GPT-6.3 Astra, 2026-12-29. Scope includes brief §§12, 16, 19 and 23 and the acceptance criteria of #2 and #4. Line numbers refer to the reviewed [threat model](../../security/threat-model.md) (TM, SHA-256 prefix `3d90b3644635`), [Proxmox integration](../../integrations/proxmox.md) (PX, `8d7abf40d035`) and [compatibility matrix](../../integrations/proxmox-compatibility.md) (CM, `03aa565f6dc9`).

I inspected the original sandbox commands and results, the official [PBS API schema](https://pbs.proxmox.com/docs/api-viewer/apidoc.js) and [PVE API schema](https://pve.proxmox.com/pve-docs/api-viewer/apidoc.js), the manuals linked below and Parcel’s egress implementation. I did not rerun the lab or test Ark. The priorities assume mutually untrusted organizations, a trusted instance operator, and possible compromise of an organization owner, agent, worker or running control plane.

## Must fix

### M1. A recovery kit can pass confirmation and still leave the backup unreadable

**TM F9–F10, §§4 and 20, Key custody, Phase 1 gates 2 and 4 (86–87, 182–187, 469–505, 561–563). PX Encryption keys (176–193).**

The kit omits how to recover storage access. Its password alone cannot replace missing repository key material, a deleted provider encryption key or the source’s own keys. Conversely, losing one password need not destroy the backup. [Restic supports several keys](https://restic.readthedocs.io/en/stable/070_encryption.html#managing-repository-keys) and [Kopia documents resetting a forgotten password from a connected client](https://kopia.io/docs/faqs/). Losing `ARK_SECRET_KEY` makes stored secrets unreadable. The separately held CA does not inherently cease to work.

Specify independent recovery paths per repository and key generation. Record the repository identity, compatible tool, surviving unlock method, provider account recovery, required [KMS access](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock-managing.html), source keys and their separate custodians. For encrypted PBS require the matching client key and any passphrase, or the matching `rsa-encrypted.key`, private master key and its passphrase if protected. The lab recovered one wrapped key. Creating a master key later cannot supply a missing wrapper. Include [sync key history](https://pbs.proxmox.com/docs/managing-remotes.html#server-side-encryption-decryption-during-sync) and distinguish already encrypted copies. See [PBS master-key recovery](https://pbs.proxmox.com/docs/backup-client.html#using-a-master-key-to-store-and-recover-encryption-keys).

Declare loss final only when every applicable unlock path is gone. Separate ordinary write-only APIs from the approved, single-use, uncached kit delivery. Test a cold restore after rotation without Ark, saved sessions or the original storage credentials, including loss of one required key and use of an alternate key.

### M2. Sampled locks cannot establish an immutable recovery point

**TM §§2, 5, 19 and What ADR 0002 can change (150, 197–218, 453–455, 534–535).**

[S3 Object Lock](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html) protects specific versions. Newer versions and delete markers can hide them. A sampled pack can be locked while a required older shared pack, key file, index or configuration expires tomorrow. A successful prune can also leave retained bytes billable.

Report samples as samples. Require evidence covering every required version through the claimed date, or an equivalent enforceable provider guarantee. Record the earliest expiry, mode and independent recovery inventory. Withhold immutable status and 3-2-1-1-0 credit on gaps. Distinguish governance bypass from compliance protection. [Kopia](https://kopia.io/docs/advanced/ransomware-protection/) requires explicit extension and a full-maintenance interval at least one day shorter than retention. Gate each engine/provider pair on missed renewal, repack, prune, hidden versions, post-expiry cleanup and a cold restore from retained versions after loss of Ark. Keep unsupported pairs disabled.

### M3. Storage ownership conflicts with the PBS exclusion rule

**TM §9 and Phase 1 gate 4 (281–283, 563). PX Rules 5 and PBS datastores on S3 (24, 218–227).**

The operator exception allows two organizations to attach the same storage despite exclusive ownership. Equality misses nested prefixes and aliases. The proposed marker scan itself lists a potentially PBS-owned bucket, contrary to PX 220. An empty or restricted listing cannot establish absence. [PBS needs its own get, put, list and delete access](https://pbs.proxmox.com/docs/storage.html#datastores-with-s3-backend).

Require dedicated Ark buckets, an operator-controlled ownership record keyed by canonical provider and bucket identity, and credentials restricted to those buckets. Reserve PBS buckets from configuration before any probe. Deny conflicting or unknown ownership, including after configuration changes and before maintenance. Test aliases, a different prefix in a PBS bucket, missing inventory rights and concurrent registrations. Require zero generic Ark object requests to PBS buckets. Retain the ban on Ark lifecycle, Object Lock and cleanup there.

### M4. The shared Proxmox profile crosses organization boundaries

**TM §§9 and 18 (279–288, 434–443). PX Read-only mode and Privileged modes → PBS (46–56, 74–95, 108–117).**

The namespace experiment used a separate `DatastoreReader` token. It listed its namespace and received 403 for sibling and root group requests. The task and remote tests used a different token. [PBS ACLs propagate by default](https://pbs.proxmox.com/docs/user-management.html#inheritance), [task audit covers other users](https://pbs.proxmox.com/docs/api-viewer/index.html#/nodes/{node}/tasks), and [datastore GC](https://pbs.proxmox.com/docs/api-viewer/index.html#/admin/datastore/{store}/gc) needs datastore-level rights. PVE’s proposed [root audit grants](https://pve.proxmox.com/pve-docs/chapter-pveum.html#pveum_permission_management) are cluster-wide.

Split dedicated and shared profiles. On shared systems require disjoint subtrees, check effective user and token ACLs including inheritance, reject excess scope and omit global logs, remotes, endpoint inventory and datastore administration. Restrict cluster-wide PVE inventory to one trust domain. Test descendants, siblings, global metadata and ACL changes between listing and execution with two organizations.

Correct the privilege table too. [Remote creation](https://pbs.proxmox.com/docs/api-viewer/index.html#/config/remote) requires `Remote.Modify` on `/remote`. The lab role list includes it in `RemoteAdmin`. A refusal for `DatastoreAdmin` does not establish that `Admin` is required. Limit the token-management refusal to the tested unprivileged token. [PBS token management](https://pbs.proxmox.com/docs/api-viewer/index.html#/access/users/{userid}/token/{token-name}) also defines a privileged path. Label the sync row pull-only and set the owner explicitly. Otherwise document [push rights](https://pbs.proxmox.com/docs/managing-remotes.html#sync-direction-push) separately, including the remote identity and distinct rights to remove groups and namespaces. Disable unverified directions and subject removal to Ark deletion approval.

### M5. The engine proxy lacks an enforceable destination policy

**TM §13, ADR 0002 table and Phase 1 gate 3 (346–355, 539, 562). PX Privileged modes → PBS (112–113).**

The model correctly requires blocking direct engine traffic. [HTTPS CONNECT](https://www.rfc-editor.org/rfc/rfc9110.html#section-9.3.6) forwards opaque bytes. Ark’s HTTP redirect policy cannot govern requests inside that tunnel. Parcel’s `backend/internal/platform/egress/egress.go:51–70,96–116` skips IP filtering for approved private origins. Copying it would lose Ark’s unconditional address exclusions. [PBS proxy support](https://pbs.proxmox.com/docs/backup-client.html#environment-variables) alone proves no confinement. A remote configured on PBS connects from PBS itself.

On workers and agents isolate each engine and its children with only its job proxy reachable. Bind that proxy to approved tenant, host and port, resolve and check the actual dial address every time and enforce hard exclusions even for private exceptions. Require engine-side TLS and redirect controls, deny alternate origins and direct DNS/network fallback, and reject unsupported modes. Restrict PBS remotes to independently approved destinations enforced on PBS or disable their management. Test with real clients, rebinding, a second public origin, private exceptions, proxy bypass settings and a stopped proxy.

### M6. Agent revocation leaves independent repository access

**TM F2–F3, §§1, 2, 4 and 17 (79–80, 124–137, 147–155, 180–189, 418–424).**

Ending mTLS cannot revoke copied writer credentials or erase a repository password. A 14-day schedule limit enforced by a compromised machine does not bound storage access. Local policy names allowed paths and hooks but does not bind the backup destination or protect policy files, hook executables and agent state from privileged restores.

Bind enrollment to the intended machine and get independent fingerprint confirmation before issuing secrets. Pin approved repository identities and destinations locally, exclude the agent’s trust files and hook paths from restore targets, and enforce writer expiry at the provider or gateway. On revocation stop renewal, revoke storage access separately, expose any remaining access window and re-encrypt affected data in a fresh repository per [restic’s threat model](https://restic.readthedocs.io/en/stable/100_references.html#threat-model). Test a disconnected revoked writer, sequential certificate reuse, endpoint replacement and a restore targeting a hook. Treat a shared repository as one disclosure domain.

### M7. An administrator can change who counts as the second person

**TM §§3, 7, 16, 20 and Rights from section 19 (163–170, 245–253, 402–410, 469–474, 510–526).**

The 72-hour rule covers new members only. Granting approval to an existing account or removing other administrators can change the quorum. A timer cannot establish independent control. Initial kit display is also a disclosure. The matrix allows service credentials for actions that require a human sign-in, including enrollment, without defining how those credentials qualify.

Protect approver grants, resets, removal, fallback mode and notification contacts with the existing quorum. Start eligibility at the latest grant or recovery. Never downgrade automatically. Define a separately provisioned single-owner mode, its delay, independent notice and cancellation. Apply export controls to first display. Bind each approval to the exact operation, source, destination, credential version and affected set. [Recheck and consume it once](https://cheatsheetseries.owasp.org/cheatsheets/Transaction_Authorization_Cheat_Sheet.html) with both parties still authorized. Define human-only actions and explicit noninteractive grants. Require content-release authority for any restore to a caller-controlled destination. Test changes to each dependency before dispatch.

### M8. Direct deletion and stale prune plans bypass retention guarantees

**TM §§3, 5, 14 and Rights from section 19 (164, 206–215, 363–373, 520–521). PX Privileged modes → PBS (110–112).**

The last good copy, organizational minimum and recovery-plan dependencies constrain prune. A single ordinary delete has no equivalent check. A hold can also arrive between preview and execution. [Restic forget and prune](https://restic.readthedocs.io/en/stable/060_forget.html) are separate operations. A dry run reserves nothing.

Apply one eligibility check to all deletion paths, including delegated prune, sync removal and repeated small deletions. Bind the decision to exact snapshot IDs, trusted receipt times and current policy. Serialize maintenance, recheck holds, anomalies and authorization under lock and abort on drift. Never pass a time-based engine policy as a substitute for Ark’s approved set. Test a manual last-copy delete, a hold added after approval, concurrent writers and restart between forget and prune. Consume the 24-hour approval when scheduling the change. After the 72-hour delay, revalidate both actors and require fresh approval if the plan changed.

### M9. An empty restore directory does not confine the restoring process

**TM §§7, 11, 12 and 18 (246–247, 312–319, 329–338, 437–438).**

`os.Root` covers Ark’s own calls. External tools do not inherit those checks and [Go documents mount-point limits](https://go.dev/blog/osroot). A new database on a trusted server is also unsafe for an untrusted dump. [PostgreSQL warns that restore runs source-controlled code](https://www.postgresql.org/docs/current/app-pgrestore.html).

Give each extractor an isolated filesystem with only bounded staging writable, no host privileges or unrelated credentials. Validate links, ownership, capabilities and special files before a separate controlled copy into the authorized target. Require isolated disposable targets for untrusted database and [Kubernetes workload restores](https://kubernetes.io/docs/concepts/security/rbac-good-practices/#workload-creation) until reviewed. Test real tools against the §12 corpus and verify unchanged outside files, denied privileged resources and cleanup after interruption.

## Should fix

### S1. Narrow the PVE evidence labels

**PX How to read the evidence, Privileged modes → PVE, Restore and download paths, Restore as a new guest (9–16, 123–137, 146–152, 162–170). TM §18 (435, 443).**

The successful VM overwrite token also held audit grants, `Datastore.AllocateSpace` on the target and bridge access. A missing bridge grant failed inside the task. The successful container fixture showed no NIC and cannot establish its bridge requirement. Label the observed set sufficient for that fixture. Cite [QEMU](https://pve.proxmox.com/pve-docs/api-viewer/index.html#/nodes/{node}/qemu), [LXC](https://pve.proxmox.com/pve-docs/api-viewer/index.html#/nodes/{node}/lxc) and [backup volume deletion](https://pve.proxmox.com/pve-docs/api-viewer/index.html#/nodes/{node}/storage/{storage}/content/{volume}) on the corresponding paths. Keep the conservative warning about destructive power. Test one grant removed at a time. The HTTP decoded image comparison printed only 20 hex characters per digest. Compare the complete files or full digests before claiming SHA-256 equality.

### S2. Handle missing guest identity and ambiguous downloads

**PX Restore as a new guest, Answers that mislead (170, 207). CM Proxmox VE, Which versions are listed (44–45, 64).**

[PVE checks mismatches only when both UIDs exist](https://pve.proxmox.com/pve-docs/chapter-vzdump.html#guest_identity_restore). Add an older backup on 9.3 to the matrix and require new-guest recovery if identity cannot be established. A size check alone cannot distinguish a legitimate empty file from the observed empty 200, or validate a [generated directory archive](https://pve.proxmox.com/pve-docs/chapter-vzdump.html#_single_file_restore). Require independent completion evidence or report unknown. Keep untested privileged operations disabled until their checks pass.

### S3. Define who may attest to recovery

**TM §§1, 6, 19 and Audit log (129, 228–236, 451–461, 547–554). PX Encryption keys (192).**

Require an independently authorized verifier to bind evidence to repository, snapshot, method, scope and time. An agent report or [PBS encrypted-chunk CRC](https://pbs.proxmox.com/docs/technical-overview.html#verification-of-encrypted-chunks) cannot promote content integrity. Store an external inventory checkpoint to detect coordinated database and repository rollback. Record intent before external operations and reconcile missing results after a crash. A database transaction cannot include a remote restore or a disconnected agent.

### S4. Separate untrusted output from logs and privileged credentials

**TM F7–F8, §§2, 8, 15 and 18 (84–85, 147, 261–269, 383–388, 434–441). PX Tasks (197–201).**

Give verification a read-only identity wherever supported. Document unavoidable extra rights per engine. Allowlist structured result fields and bound task logs, decoded bytes, temporary storage and worker memory before parsing. Filtering known secrets cannot exclude unfamiliar backup contents. Test a large unpaged response, an unknown secret in an error and interrupted plaintext cleanup. Require independent worker isolation for mutually untrusted tenants.

### S5. Resolve conflicting update rules

**TM §10 (296–304).** Automatic rollback conflicts with the local downgrade veto. Define a locally recorded, previously authenticated fallback during an incomplete installation, a minimum allowed version and an independent way to replace a lost signing identity. Test interrupted activation and refusal of a withdrawn version.

## Notes

### N1. Proposed time limits

**TM §§1, 3, 14 and 16 (124–131, 164–167, 363, 404–410).** One hour for a single-use enrollment token and 30 days for a renewable certificate are reasonable with M6 and early renewal. Make 14 days offline an explicit availability choice capped by independently enforced credential expiry. A 24-hour approval window and 72-hour cooling periods for approver changes and retention are reasonable with M7–M8. Specify a cancellable single-owner delay, for example 72 hours. Require fresh reauthentication at approval, export and overwrite even within the general one-hour session window.

### N2. Keep the failed and successful observations together

**PX Privileged modes → PVE, Encryption keys, PBS datastores on S3 (136–137, 187–192, 225). CM What a test needs (67–71).** Removing the extra `DatastorePowerUser` role blocked deletion. The remaining `DatastoreBackup` grant still allowed clearing protection on owned snapshots. The master-key restore matched the fixture. After S3 loss, cached restore succeeded and the listing still said `ok`, followed by failed verification and failed restore. Preserve these paired results as sanitized fixtures with exact ACLs and terminal task states. Keep Ark compatibility untested until the matrix’s own integration runs exist.

### N3. Keep all 15 owner mappings

**TM Overview (91–114), §§1–15 (118–393).** The brief’s threats map in order to all 15 entries. Retain the existing owners and denial tests. Add the checks above to the corresponding gates, including secret and dependency scanning evidence under §10. This review supplies design feedback only. It closes no implementation or recovery gate.

## Response to review 1

Written by Claude Opus 5.6, 2026-12-29, the author side of the threat model. The review above is unchanged. "Fixed" means that the design now requires the control and names its tests. **No control is implemented and none of the new tests has run**, so every gate stays open. The result needs a second review by someone else before #2 and #4 close.

I checked the cited documentation, the PBS and PVE API schemas and Parcel's `egress.go` again before changing anything. The lab was not run again. [ADR 0002](../../adr/0002-backup-engines.md) appeared during this work. It chooses restic alone, so the parts about Kopia no longer apply, and the mitigations follow restic and the [spike](../../adr/spikes/0002-engine-spike.md).

TM is the [threat model](../../security/threat-model.md), PX the [Proxmox integration](../../integrations/proxmox.md), CM the [compatibility matrix](../../integrations/proxmox-compatibility.md).

### Must fix

| ID | Result | Where, and what changed |
| --- | --- | --- |
| M1 | **Fixed** | TM §20, key custody, F9 to F11, Phase 1 gates 2 and 4. PX encryption keys. A table of what a restore needs, with the ways to each part. Loss is final only when every way to one part is gone. The kit has a secret part and an inventory: repository ID, version, key files, storage account and who can enter it, provider encryption key, source keys with custodians, PBS keys, wrapped keys and sync keys. Delivery is its own path. "Stored" and "proven" are two states, and only a cold restore with a new storage credential gives the second. Corrected: losing one password is not the end, and losing `ARK_SECRET_KEY` does not stop a separately kept certificate authority |
| M2 | **Partly fixed** | TM §5 "When Ark may say immutable", §19, ADR table. The claim belongs to one recovery point and ends with the earliest lock among all needed versions. A sample is shown as a sample. Governance never counts. A gate for each provider with the proposed tests, all disabled today. Not done: rules 3, 5 and 6 of ADR 0002 still accept a sample and extend whatever version is current. An accepted ADR outranks the threat model, so the ADR has to change first |
| M3 | **Fixed** | TM §9 "Who owns a bucket", Phase 1 gate 4, operator checklist. PX rule 5 and the guard for #9. The exception of the operator and the search for markers are gone. One owner for each real bucket, kept by the operator. PBS buckets are reserved from configuration before the first request. Unknown means refused. The test demands zero requests |
| M4 | **Fixed** | PX read-only mode with a dedicated and a shared profile, privileged modes, PVE for one organization. TM §9 and §18. The namespace evidence now names the `DatastoreReader` token, and `DatastoreAudit` on a namespace is marked D. The claims about `Admin` and about tokens are limited to the tested tokens, with the rights from the API schema. Sync is pull only, with a named owner. Push rights are written down and push is off. The shared profile stays off until its test with two organizations has passed |
| M5 | **Fixed** | TM §13, Phase 1 gate 3, ADR table. PX remotes. Programs have no network of their own, on workers and agents, only the proxy of their job, which knows the approved host and port and checks each dialled address. The forbidden addresses win over private exceptions, and Parcel's shortcut is named as not to be copied. TLS and redirects are the program's part. Without isolation no job starts. Ark does not manage PBS remotes |
| M6 | **Fixed** | TM §1, §17, F1 to F3. Token for one machine, fingerprint compared outside Ark before any secret, pinned repositories and destinations, files that no restore may touch, writer credentials that end at the storage, revocation in five steps that are shown separately, a new repository afterwards, and a value that changes with each connection against certificates used one after the other |
| M7 | **Fixed** | TM §3, §7, §16, §20, rights table. Approvers are a list that only the existing approvers can change. The 72 hours start with the latest grant or reset, for old members too. No automatic downgrade. Single-owner mode with waiting period, independent contact and cancelling. Approvals name one exact operation, are checked again with both people, and work once. Actions for people only, and unattended grants for the rest. A restore to another place needs the right to release contents |
| M8 | **Partly fixed** | TM §14, §3. PX privileged modes. One check for every way to delete, with small deletions added up. Exact snapshot IDs, everything checked again under the lock, abort on any difference, rules for a restart between `forget` and `prune`. The approval is used when the change is planned and checked again after 72 hours. PBS prune jobs and `remove-vanished` are shown and not managed. Not done: ADR 0002 and the overview still plan to manage PBS prune and sync jobs |
| M9 | **Fixed** | TM §12, §11, §7, §18. Every program that reads backup data runs isolated with one staging directory, then Ark checks, then Ark copies. Mount points are refused. Dumps and Kubernetes workloads go to an isolated target until a person has reviewed them. Open for #12: how owners, ACLs and capabilities get to the target without giving the program the right to set them |

### Should fix

| ID | Result | Where, and what changed |
| --- | --- | --- |
| S1 | **Partly fixed** | PX evidence rules, PVE table, restore paths. All labels are narrowed, the API pages are linked, the container without a network card is named, and the claim of equal SHA-256 is withdrawn. Not done: removing one grant at a time and comparing full checksums need the lab. They are now PX open questions 8 and 9 and CM test rules 3 and 5 |
| S2 | **Fixed** | PX overwriting, misleading answer 1, not supported, rule 6. CM has a row for backups without `uid`. Without identity on both sides Ark offers only a new guest. Downloads are complete, failed or unknown |
| S3 | **Fixed** | TM §19 "Who may say that a backup is good", §6 checkpoint, audit log. PX encryption keys. Only an independent verifier raises a state. A checkpoint outside database and repository finds a rollback of both. Intent before and result after each external operation, with a comparison after a crash |
| S4 | **Fixed** | TM §8, §9, §15, F8 and F11. PX tasks. Verification uses the reader identity. Named fields instead of filtered text, limits before parsing, own workers for organizations that do not trust each other. Open: whether `check --read-data` runs with the reader identity was not measured |
| S5 | **Fixed** | TM §10. One fallback that the agent has checked itself, valid only until the new version is confirmed. A lowest version that only rises, a list of withdrawn versions, and an offline key that names a new release identity |

### Notes

| ID | Result | Where |
| --- | --- | --- |
| N1 | **Fixed** | TM proposed limits, §16. All values with their conditions in one table. Approval, export and overwriting need a new sign-in each time |
| N2 | **Partly fixed** | PX account of the PVE storage and PBS on S3 show the results together. CM test rule 4 describes the fixtures. They can only be saved when the lab runs again. All cells stay untested |
| N3 | **Fixed** | TM overview and all owners are unchanged. Secret and dependency scanning are evidence of each release in §10 |

### Disagreements

None. I looked for evidence against each finding and found none. Two remarks:

- **M2, Kopia's maintenance interval.** The rule is [documented as described](https://kopia.io/docs/advanced/ransomware-protection/), but Kopia is not used. For restic the interval comes from ADR 0002: 30 days of lock, extended below 20.
- **M7, controls for the first display.** They are applied in full. Because a waiting period of 72 hours would leave a new single-owner organization without any backup for three days, the first password is made on the device of that person. Ark then has nothing to disclose, and the rule needs no exception.

### Found in addition

Three problems that the review does not name, found while checking the sources:

1. **Extending a lock can lock the wrong data.** A writer can overwrite a pack, measured in the spike. Extending every current object, as in rule 3 of ADR 0002, then locks the false version, while the good one runs out and the lifecycle rule removes it. TM §5, rule 6.
2. **PVE's "back up now" can delete.** `remove` is [on by default](https://pve.proxmox.com/pve-docs/api-viewer/index.html#/nodes/{node}/vzdump) and prunes by the rules of the storage. Ark always sends `remove=0`. From the documentation, not run. TM §14, PX.
3. **A false index as a way around append-only.** Whoever has the password can write index files, and restic's prune [chooses between duplicate copies by the index](https://github.com/restic/restic/blob/v0.20.0/internal/repository/prune.go). Whether this can remove good data was not tested. TM §14 has a gate and a precaution.

### Conflicts that remain in other pages

ADR 0002, the architecture overview and the data model were written at the same time by others and are outside this task. TM [conflicts with other pages](../../security/threat-model.md#conflicts-with-other-pages) lists eleven points where they still contradict these fixes. The most important: rules 3, 5 and 6 of ADR 0002 about locks, PBS prune and sync jobs under "Administer", storage tests that send requests before the owner is checked, and skipping the acceptance of a new agent.
