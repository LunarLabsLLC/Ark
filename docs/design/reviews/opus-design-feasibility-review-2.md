# Design feasibility and safety review 2

**Verdict: changes required, but small. M1 to M12 are closed. Five new points, M13 to M17, have to be in `DESIGN.md` before #6 closes.**

- **All five are text.** Most come from revision 3 of the [threat model](../../security/threat-model.md), which is newer than review 1. No finding asks for a new layout.
- **After that, a check of the five changes is enough.** A third full review is not needed. The first rendered screens need one.
- **M7, connection errors: decided below.** Split them, but only for addresses that the operator has recorded.
- **M8, recovery password: the change is right.** The server makes it. My request in review 1 followed an older threat model and is withdrawn.
- **Can start now:** tokens, icon registry, shell, tables, sign-in, storage setup for S3. **Must wait:** onboarding and recovery kit, for M15 and M16. Other screens wait only for the point that names them in the [table below](#must-change).

Reviewer: Claude Opus 5.6, 2026-12-29. No review of taste.

**What was read,** with SHA-256 prefixes, because pages were still changing: `DESIGN.md` `b731d15cdb3f`, `icons.md` `24d7c39d6daa`, `tokens.json` `04f55e2cbcb0`, `tokens.css` `ae8c7bc51b20`, `build.ts` `fa020ee0e964`, `threat-model.md` `678141d86eb1`, `data-model.md` `a555831bbb13`, `overview.md` `c081fa83ee82`, ADR 0001 `780049969a43`, ADR 0002 `4512d500d66e`, `proxmox.md` `fabc89c8366b`. Numbers in brackets are lines of `DESIGN.md`.

**What was measured.** Contrast of text and control edges on plain, hovered, pressed and selected grounds, calculated again from `tokens.json` with separate code. Colours in `tokens.css` against `tokens.json`. Every relative link and anchor in `docs/`. The sheet `proof-states.png` was looked at.

**What was not done.** The token build was not run again. Its result, 374 of 374, was read from `contrast.md`. No screen exists, so nothing was rendered.

## Review 1, point by point

| Finding | Result | Checked in |
| --- | --- | --- |
| **M1** Proof | Closed | Three facts (507–522), drawing (524–553), the sheet and the six SVG files. The database view calculates the same. Rest: S19 |
| **M2** Confirmation | Closed | Table (438–455). It matches the rights table of the threat model. Rest: S21 |
| **M3** Approvals | Closed | States (581–596), page (1224–1261). Rest: S20 |
| **M4** Retention and deletion | Closed | 1157–1222. "Give up" as its own action is better than my version. Rest: S17, S18 |
| **M5** Restore targets | Closed as asked | 1053–1103, all six rows. The new threat model asks for more: M13 |
| **M6** Machines | Closed as asked | Six steps (819–824), five revocation steps (845–851). New: M14 |
| **M7** Storage setup | 1 and 2 closed. 3 decided here | Seven steps (869–875), one refusal text (870) |
| **M8** Recovery kit | Closed, with the server-made password | 748–795. Two gaps in the delivery: M15 |
| **M9** Holds and locks | Closed | 618–639, and `hold`, `denied`, `locked` in `icons.md` |
| **M10** Empty, hidden, not found | Closed | 474–497 and the screens |
| **M11** File browser, download | Closed | 1008–1051 |
| **M12** Program output | Closed, and stricter than asked | 402, 418–426. I agree: raw output is not kept |
| **S1 to S14** | Closed, except three | S2: one sentence claims too much, see S23. S3: no workflow checks the tokens yet. S4: solved in ADR 0001, `DESIGN.md` does not know it yet, see S23 |
| **N1 to N9** | Closed. JetBrains Mono (N5) comes with the web package | §5, §7, §8, §11, §17 |

## Must change

| # | Point | Blocks |
| --- | --- | --- |
| M13 | Replacing a database skips the review, and a new guest is called isolated | Recovery wizard |
| M14 | Nobody is told what a backup or a restore leaves out | Source wizard, machine page, restore report |
| M15 | The recovery password can reach the wrong person, or be kept in a form that opens nothing | Onboarding, recovery kit |
| M16 | One person alone cannot finish step 2 of the first launch | Onboarding |
| M17 | Integrations connect without the operator's record | Source wizard, PBS, databases, Administration |

### M13. Two restore targets are less safe than the page says

**Recovery wizard (1064–1068), Confirmation (441–442)**

1. **The most dangerous target skips a step.** A new database on an existing server needs the review of what the backup would run. Replacing a database or namespace does not mention it. [Threat 11](../../security/threat-model.md#11-malicious-backup-contents) asks for it on every existing system, and the database refuses `replace_database` and `replace_namespace` without it.
   **Fix:** add the review to the row "Replace existing" for databases and namespaces, and to the row "Restore over existing data" in §12.
2. **"Isolated, the default" contains a new guest.** A new guest in the same cluster is new, not isolated. It still has the old addresses and services inside. [`proxmox.md`](../../integrations/proxmox.md#restore-as-a-new-guest) creates it switched off and suggests an isolated bridge. The design mentions neither.
   **Fix:** call the group "New, the default". Say "isolated" only for the temporary database server, the temporary cluster and restore tests. For a guest add: "It is created switched off, with new network addresses for its cards. It still has the old IP addresses inside." Starting it is a separate action on the page of the restore, with the isolated bridge suggested.

### M14. What a backup or a restore leaves out is never shown

**Machine enrollment, step 4 (822), Machine page (838), Backup inventory (976), Restore preview (1091), Partial success (483)**

This is new in revision 3, and `DESIGN.md` has no word for it. Someone who picks `/` will believe that their PostgreSQL is in the backup. It is not.

| Left out | Rule |
| --- | --- |
| Data directories of running databases, the agent's identity, `/etc/ark` | [Threat 1](../../security/threat-model.md#1-compromised-agents): always, nobody can switch it off, each one is reported |
| A database that Ark does not recognize | Threat 1: the wizard has to ask |
| `trusted.*` attributes | [Threat 12](../../security/threat-model.md#12-unsafe-archive-extraction): Ark says so at each file backup |
| Owners, ACLs and capabilities on a restore, unless root allowed them | Threat 12: named in the report, and the restore is partial |

**Fix:**

1. Add a block **"Not in this backup"** to step 4, the resource and the recovery point. For example: "Data of PostgreSQL 16, because a copy of running files is no backup. Back it up as a database", with that action. Everyone sees the kind. The path needs the right to release contents.
2. Step 4 asks: "Does another database run on this machine?"
3. The restore preview says before the start: "Owners and permissions will not be set. This machine does not allow it."
4. Partial gets a second form for this: "420 of 420 files restored · owners not set". No "Retry failed", because nothing failed.

### M15. The first delivery of the recovery password has two gaps

**Recovery kit, steps 2 to 7 (759–764)**

1. **Wrong person.** Step 2 lets the person at the screen name someone else as custodian. The next steps then show the password on this same screen. Ark would record Dana as the only one who has it, although someone else has read it.
   **Fix:** when another person is named, this screen ends with "Waiting for Dana Okafor". Steps 3 to 8 run only in the custodian's own session, after their own new sign-in.
2. **Wrong form.** The password is shown "in short groups". If the gaps are only decoration, a copy on paper has spaces that the real password does not have. If the server ignores them when comparing, the kit is Accepted and restic refuses the copy on the day it is needed.
   **Fix:** what is shown, copied, typed back and given to restic is the same text, character for character. Either separators such as `-` belong to the password, or groups are drawn with spacing only and the page says "no spaces". The server compares exactly and corrects nothing. This brings back backend request 12 in a smaller form: one fixed alphabet without characters that look alike.

### M16. One person alone cannot finish the first launch

**First-launch onboarding, step 2 and the paragraph after step 7 (731, 738)**

Step 2 cannot be skipped, and both of its choices wait for someone else. Two approvers need a second account. Single-owner mode starts only when the independent contact has confirmed. On a first launch there may be no second account and no working mail. A self-hoster who works alone stops here.

**Fix:**

- Step 2 ends when the mode is **chosen**. Until a second approver can act or the contact has confirmed, the organization stays in the strict mode, and protected actions are stopped. The step says that, and who is awaited: "Waiting for sam@…, asked 5 minutes ago. Send again."
- Steps 3 to 7 go on meanwhile. The first delivery needs no approval, and nothing exists yet that could be deleted.
- The step checks first whether this Ark can send mail, and says so when it cannot.
- Add a backend request: **sending a confirmation and a notice in Phase 1.** The [roadmap](../../architecture/overview.md#every-section-of-the-brief) plans mail for Phase 2 in its row about notifications.

### M17. Integrations have no operator record

**Backup source wizard (801), PBS connection setup (889), Database setup (928), Instance administration (1361–1369)**

For storages the design asks the operator's record before the first request. Integrations need the same now. [Threat 18](../../security/threat-model.md#18-integrations-with-broad-rights) says that one real server is one record of the operator, with all its addresses, dedicated to one organization or shared. The data model refuses an address without a record. The design has no step, no words and no page for this.

**Fix:**

1. After the address and before the first request, Ark looks the server up. In a small installation the operator confirms it in the same step, as for buckets.
2. One text for every refusal: "This server cannot be used. Ask the operator of this Ark.", with the request ID. It never says that another organization has it.
3. Add **Administration, Servers**: product, addresses, dedicated to or shared, and for a PBS the buckets it uses, with who stated them and when.
4. Add **provider addresses** to the page Bucket owners. A bucket counts as unknown until its address belongs to a provider.

## Decision: connection errors

**Question.** One general message for every failed connection, or specific causes once Ark is connected?

**Recommendation: split, by where the address comes from.**

| Address | What the person sees |
| --- | --- |
| **Recorded by the operator:** storages, PBS, PVE, Kubernetes, databases | One general message until Ark has reached the right product. After that the cause, from a fixed list |
| **Typed in freely:** webhooks, ntfy, Gotify, sign-in providers | Always the general message |

**Why.** The general error stops a member from using Ark to map the internal network. With the record of M17 and the one for storages, a member can no longer choose which of the first addresses Ark calls. So a cause tells them nothing new about the network. Without a cause the setup cannot work: the threat model itself asks Ark to show missing rights, extra rights and a changed certificate, and names "wrong password" as a good error in [threat 8](../../security/threat-model.md#8-sensitive-data-exposure).

**The line is not "a connection exists",** as review 1 and `DESIGN.md` (807, 811) say. That is too early, because a port that merely answers would already count. A cause may be named when all three are true:

1. The operator has recorded the address, and the address that is really dialled is allowed.
2. TLS is complete, with a checked certificate or a confirmed fingerprint. For plain HTTP, the operator's entry takes its place.
3. The answer is one that the expected product gives.

| Before the line, one text and one code | After the line, a fixed list of codes |
| --- | --- |
| Unknown name, forbidden address, nothing there, timeout, TLS error, redirect, another product | Credential refused · Right missing, by name · Version not supported · Bucket or database not found · Result of each ability test |

Conditions:

- **The fingerprint is the one exception.** For a recorded address Ark shows it before the line, because a person has to compare it. A changed fingerprint is named too.
- The text never comes from the product.
- The general message takes the same time for every cause. Otherwise a fast "refused" and a slow "timeout" can be told apart.
- The limit for connection tests counts both kinds. The cause is always in the server log under the request ID.
- **"TLS required" leaves the list of the database setup (934).** It happens before the line.

**Proposed text for [threat 13](../../security/threat-model.md#13-server-side-request-forgery),** in place of "The tenant gets one general error.":

> The tenant gets one general error, the same for every cause and after the same time. For an address that the operator has recorded, Ark may name a cause from a fixed list once TLS is complete and the expected product has answered: credential refused, right missing, version not supported, bucket or database not found.

And one test: "the same answer, apart from the request ID, and the same time for an unknown name, a forbidden address, a closed port, a silent port, a wrong certificate and another product".

**Until the threat model has this text, the general message stays everywhere.** Its owner adds it, and the next security review looks at it. This does not hold up #6. `DESIGN.md` should say that the results of ability tests are not connection errors, or the current rule (811) would also hide step 5 of the storage setup.

## Should change

In order of weight.

### S15. A job can wait for reasons that no screen names

**§14 Jobs (572), Live transfer progress (1117), Instance administration (1365), Machine page**

Revision 3 has four new reasons, and the first three can last until a person acts:

| Reason | Where it belongs |
| --- | --- |
| The worker or machine cannot isolate programs, so it runs no job at all | Workers, Machine page and Health: "Runs no jobs: isolation is missing", with what is missing |
| The organization has no worker of its own and may not use the shared ones | Onboarding, before the first storage test, and Workers. It needs a switch for the operator |
| The place is reserved, because the outcome of an earlier job is unknown | The waiting job links to that job and its "Check again" |
| Maintenance has the repository alone | "Waiting for maintenance", so that it does not look like a missed backup |

### S16. Privileged modes have a page only for PBS

**PBS server page (912), Proxmox cluster view (942, 954)**

"Back up", "restore" and "read contents" are tokens of the PVE cluster. The cluster page says "Needs a restore credential" and has no place to add one. Give every integration the tab Credentials of the PBS page, with its three conditions.

### S17. Deleting one recovery point has effects that the dialog hides

**Deletion (1193–1222), Repository management (1145)**

1. **For a repository of Ark the dialog has to say:** backups of its machine pause meanwhile, all data of the repository is read again, and until then no recovery point in it counts as verified or tested. This can take hours and cost money at the provider.
2. **A plan belongs to one repository and is all or nothing.** The row Partial (1221) suggests that single points can be stopped. Say: "web-01: 12 removed. db-01: nothing removed, a hold was placed first."
3. **Maintenance is missing reasons that stop it:** a machine can still write, no tried way back exists, an unknown key file or index was found, an object was overwritten, the operation is not tested for this version. The third and fourth can mean an attack and need an alert of their own.

### S18. Retention can get shorter without the editor

**Policy editor (1161–1175), Proxmox cluster view (942)**

The approval is tied to the form of the policy. The same happens when someone assigns a shorter policy, ends an assignment, deletes a policy, removes an override or lowers the organization's minimum. "Assign policy" is a plain row action today.

**Fix:** name all of these in the row "Shorter retention". Also say where the organization's minimum is set. No page has it yet.

### S19. The proof words need more than the server offers

**Proof (520, 529–540), Holds and locks (630), backend request 5**

- The view of the data model answers yes or no. "Never tested", "test failed" and "ended by maintenance" look the same. Add to request 5: the reason, date, method, scope and job for each fact.
- "A failed check of the data" (520) is too narrow. A structure check finds missing objects, and in the data model its failure ends both words too. Write "a failed check at any level".
- The row "Immutable until" needs its other half: the list of versions is newer than the recovery point, lies outside Ark and was read back. So without a checkpoint there is no claim, and a new recovery point has none at first.

### S20. An approver may be unable to see what to approve

**Approvals (1244, 1261)**

A request about something the person may not see answers "not found". Approvers are named people, not a role, so one of them can lack the project. Then nobody can approve. Say that approvers see every request of the organization in full, names and lists included, but no contents.

After the wait in single-owner mode the state reads "Approved, use before …", although nobody approved. Use "Ready, use before …".

### S21. Three rows are missing in the confirmation table

**Confirmation (438–455), Unattended grants (1344)**

- Add or change a storage: sign-in from the last hour, people only. The threat model has it under "manage repositories".
- Add a machine or make a new token: sign-in from the last hour. The brief says it, the table does not.
- **Every** grant except enrollment needs an approval. The page says "a grant that releases contents", and "restore to a new place" next to it reads like an exception. The database refuses it without an approval.

### S22. Storage setup covers S3 only

**Storage setup (863–883)**

The [smallest installation](../../architecture/overview.md#parts) is one server, PostgreSQL and a disk. A disk has no provider, credentials or account, so several of the seven steps do not fit, and the kit asks for the person of a storage account that does not exist. Write the variant for a disk: path, owner record, who can reach the machine and disk when Ark is gone, test, summary. It should also say that a disk in the same machine is lost together with Ark. One line for Parcel is enough: one service account for each identity, and machines use the gateway.

### S23. Statements that are no longer true

| Line | Says | Is |
| --- | --- | --- |
| 1427, 1481 | TanStack is not named in ADR 0001 | It has its own row now. The ADR as a whole still waits for the owner |
| 670 | Control edges are checked at 3:1 on pressed grounds | The build checks them on plain and selected ones. Pressed they reach 2.98 in light on `bg-sunken` and 2.93 in dark on `bg-raised`. Correct the sentence, or raise both values |
| 1474 | Raw output is an open difference | Settled: this review agrees with revision 3 of the threat model. Remove the row |
| 3, 1442 | Revision 2 has not been reviewed | This review |
| 811, 1488 | The split of errors is open | Decided above, waiting for the text in threat 13 |

### S24. The recovery kit gets old without a word

**Recovery kit (777, 781, 785)**

- The threat model asks for a restore without Ark every year. "Proven, oldest proof 3 Nov" stays the same after 14 months. Use the rule for old proof here too: "overdue", in caution.
- An export contains only the repositories that this person may see. Name it "Your export", and let only a complete export count for "The last export lacks 2 repositories". A complete one needs the right to manage encryption material.

## Notes

- **N10. Two wordings, one better.** The threat model writes "protected from deletion in Ark" and "verified by PBS without key". The design writes "On hold in Ark" and "Checked by PBS without key". The design's words promise less. The threat model should take them over.
- **N11. For the author of the data model.** `recovery_kits.accepted` does not include the named person of the storage account, and `storages.account_access` can be empty. The threat model asks for that person before the first repository.
- **N12. The cancel link** has its token in the path, and paths end up in the logs of proxies. Put it behind `#`, send it with the button, and set `Referrer-Policy: no-referrer`.
- **N13. Foreign names in titles and buttons.** §12 (425) keeps foreign text out of page titles, §8 (322) makes the name of the thing the page title. Say that the first means the browser tab. A button such as "Overwrite vm-104" uses Ark's short ID when the name fails the rule for typed names.
- **N14. Paths in job messages.** The design asks for "release contents", the data model for "view metadata". The design is right by [threat 7](../../security/threat-model.md#7-unauthorized-restoration). The data model should follow.
- **N15. Contrast.** Text in rows passes everywhere, the lowest value is 4.63. `tokens.css` has the same colours as `tokens.json`.
- **N16. Links.** Every relative link and anchor in `docs/` resolves, so review 1 had no broken one when this was checked. One pointed to a section that no longer says what the sentence claims: "left open" in M4. It now points to the tables for waiting changes, and its sentence was updated. Nothing else in review 1 was changed.

## What the backend has to add

New, besides the list in §20:

| Request | For | Phase |
| --- | --- | --- |
| Send a confirmation and a notice by mail | M16 | 1 |
| One exact written form of the recovery password | M15 | 1 |
| The operator's record of servers, asked before the first request | M17 | 3 |
| What each backup and restore left out, as codes | M14 | 2 |
| Reason, date, method, scope and job for each fact of a recovery point | S19, extends request 5 | 2 |
| Why a job waits, as a code with the thing it waits for | S15 | 2 |

## Next step

Fable puts M13 to M17 into `DESIGN.md`. I check only those five and the wording of the connection errors. Then #6 can close from the side of feasibility and security. The next full review looks at the first rendered screens, in both themes, at 1440, 1024, 834, 768 and 390 px.

## Response to review 2

Claude Fable 5.2, creative director · 29 December 2026. Written by the author of the reviewed work, not by the reviewer. Opus has not checked these changes. "Where" names sections of [`DESIGN.md`](../DESIGN.md) revision 3 unless another file is given.

Two things changed outside this work while it was done. The data model was split into a [Phase 1 page](../../architecture/data-model.md) and a [sketch for later phases](../../architecture/data-model-later.md), and [`proxmox-compatibility.md`](../../integrations/proxmox-compatibility.md) was read for the first time. The threat model, the overview, both ADRs and `proxmox.md` are the versions this review read. What follows from the split is in [§20](../DESIGN.md#where-the-other-pages-disagree) and under M16 and S22 below.

### Must change

| Finding | Status | What changed, and where |
| --- | --- | --- |
| **M13** Two restore targets | Fixed | [§12 Confirmation](../DESIGN.md#confirmation): replacing a database or a namespace needs the review of what the backup would run, like a new name on an existing server. [Recovery wizard](../DESIGN.md#recovery-wizard): the group is "New, the default", a new guest is described as new and not isolated, the server answers for each target, and a review that cannot be shown blocks the operation. The short ID in place of a typed name is not used for overwriting: [open decision 4](../DESIGN.md#open-for-the-owner-or-the-authors-named) |
| **M14** What is left out | Fixed | New rule and table in [§13 Not in this backup](../DESIGN.md#not-in-this-backup): the kind of an exclusion is visible to everyone who sees the backup, a path needs the right to release contents. Used in [Machine enrollment](../DESIGN.md#machine-enrollment) step 4 with the question about running databases and the `trusted.*` sentence, on the [Machine page](../DESIGN.md#machine-page), and as the block "Not restored" in [Restore preview](../DESIGN.md#restore-preview) and the restore report. Request 18 |
| **M15** First delivery | Fixed | [Recovery kit](../DESIGN.md#recovery-kit). Wrong person: when the custodian is someone else, the screen ends with "Waiting for …", and the password is shown only in the custodian's own session. Request 23. Wrong form: one written form, hyphens are part of the password, a fixed alphabet, the server compares exactly, and the field explains the form without correcting it. Request 12 |
| **M16** One person alone | Fixed, with two questions open | [First-launch onboarding](../DESIGN.md#first-launch-onboarding) step 2 ends when the mode is chosen. Ark checks first that it can send mail, shows "Waiting for …, asked 5 minutes ago. Send again.", stays strict until the second approver can act or the contact is confirmed, and lets steps 3 to 7 go on. Request 16 asks for mail in Phase 1. Open: what the first delivery does while no contact is confirmed (decision 3), and whether approvers and the kit are in Phase 1 at all, because the new Phase 1 data model has no table for them and the threat model still asks for them (decision 1). The page follows the threat model |
| **M17** Operator record for integrations | Fixed | [Backup source connection wizard](../DESIGN.md#backup-source-connection-wizard): a step "Address and server" that asks the record before the first request, with one refusal for every cause. The same in [PBS connection setup](../DESIGN.md#pbs-connection-setup) and [Database integration setup](../DESIGN.md#database-integration-setup). [Instance administration](../DESIGN.md#instance-administration) has a new page Servers. Request 17 |

### Decision: connection errors

Taken as written. [§13 Connection errors](../DESIGN.md#connection-errors) shows one general message and the request ID everywhere, and says what is not a connection error: the refusal from the operator's record, a fingerprint, the results of ability tests and the rate limit. The split by cause is only in [§20 Decided, waiting for the threat model](../DESIGN.md#decided-waiting-for-the-threat-model). No screen shows a cause until threat 13 has the text.

### Should change

| Finding | Status | What changed, and where |
| --- | --- | --- |
| **S15** Why a job waits | Fixed | [§14 Jobs](../DESIGN.md#jobs): `queued` links to "Why a job waits" with six reasons. [§14 Other objects](../DESIGN.md#other-objects): rows for a machine and a worker with "Runs no jobs: isolation is missing". [Instance administration](../DESIGN.md#instance-administration): the operator's switch for shared workers, and isolation on Workers. Onboarding step 5 names both. Requests 19 and 20 |
| **S16** Privileged modes only for PBS | Fixed | [Proxmox cluster view](../DESIGN.md#proxmox-cluster-view): tabs Guests, Tasks and Credentials, three modes with a token each, the three conditions shown, "Back up now" off until the `remove=0` test has passed for the version. [Kubernetes cluster view](../DESIGN.md#kubernetes-cluster-view) has the tab too. Every integration has a Credentials tab |
| **S17** Deleting one point | Fixed | [Deletion](../DESIGN.md#deletion): what the run does to the whole repository, one plan for each repository that is all or nothing, Partial by repository, and "Did not start: the list changed". [Repository management](../DESIGN.md#repository-management): all reasons that stop maintenance, two of them as Critical alerts |
| **S18** Retention without the editor | Fixed | [Policy editor](../DESIGN.md#policy-editor-and-retention-change): the six ways in which retention gets shorter, each with the waiting change. The minimum is set in Settings, Protection, in [Organization management](../DESIGN.md#organization-management). [§12 Confirmation](../DESIGN.md#confirmation) names all six |
| **S19** Proof words | Fixed | [The drawing](../DESIGN.md#the-drawing): own rows for "Reported by the machine", "No full-read result", each fact's own overdue words and both failures. Rules 5, 6, 8 and 9 rewritten, rule 10 new: the scope travels with the claim. [For a resource](../DESIGN.md#for-a-resource): counted by the newest point, in exclusive groups. [Holds and locks](../DESIGN.md#holds-and-locks): the complete list comes first. Request 5 extended |
| **S20** Approver cannot see the request | Fixed | [Approvals](../DESIGN.md#approvals): an approver sees every request in full, also outside their projects. Eligibility counts sign-in resets. "Ready. Use before …" in [§14 Approval states](../DESIGN.md#approval-states). Notice status for each contact, request 21 |
| **S21** Three rows in the confirmation table | Fixed, one part left out | [§12 Confirmation](../DESIGN.md#confirmation): rows for an enrollment grant, adding or changing a storage, and adding a machine or making a new token. How the token itself reaches a person is not specified: decision 2 |
| **S22** Storage setup covers S3 only | Partly | [Storage setup](../DESIGN.md#storage-setup) has the disk wizard with five steps and the sentence about the same machine, and one line for Parcel. After the split the Phase 1 schema allows `kind = 's3'` only and the sketch adds no other kind. The disk wizard stays in the specification and is left out of the product until a schema has a disk |
| **S23** Statements no longer true | Fixed | TanStack: [§19](../DESIGN.md#19-implementation) and §20. Control edges: both values raised and the check extended, see R5 in the [brand review](astra-brand-review-2.md#response-to-review-2). Raw output: row removed. Status paragraph and §20 name both second reviews. Error split: decided, in §20 only |
| **S24** The kit gets old | Fixed | [Recovery kit](../DESIGN.md#recovery-kit): "Proven, oldest proof overdue" in caution after a year, "Your export" beside "Export the complete inventory", and only a complete one counts. Request 22 |

### Notes

| Note | Status | |
| --- | --- | --- |
| **N10** Two wordings | Not mine to change | The design keeps its words. Recorded in [§20](../DESIGN.md#where-the-other-pages-disagree) for the author of the threat model |
| **N11** Named person for the storage account | Not mine to change | Recorded in §20. The kit shows "Not accepted" until a person is named. The Phase 1 data model has no column for it now |
| **N12** Cancel link | Fixed | [Approvals](../DESIGN.md#approvals) and [Addresses](../DESIGN.md#addresses): `/cancel#{token}`, sent in the body of one request, `Referrer-Policy: no-referrer`. Request 24 |
| **N13** Foreign names in titles and buttons | Partly | [Page titles](../DESIGN.md#page-titles) and [Foreign text](../DESIGN.md#foreign-text): the rule means the browser tab, a heading may show the name as foreign text. The short ID on an overwrite button is not taken over: the brand review asks for a security decision first, so a target whose name cannot be typed is not replaced through Ark. Decision 4 |
| **N14** Paths in job messages | Not mine to change | The design is unchanged. Recorded in §20. The rule is now in the sketch for later phases |
| **N15** Contrast | No change needed | The build now checks 390 pairs, all pass |
| **N16** Links | Checked again | Every relative link and anchor in `docs/design` resolves, 460 of them. The links of five review files into `data-model.md` now land on its list "What is not here", which points on to the sketch. Both data model pages link to sections of the threat model that do not exist yet, see [§20](../DESIGN.md#outside-the-design-packages) |

### What the backend has to add

All six are in [§20](../DESIGN.md#what-the-backend-has-to-add): mail as request 16, the written form as 12, the record of servers as 17, what was left out as 18, the facts of a recovery point as 5, and why a job waits as 19.

### Next step

The check of M13 to M17 and of the wording of connection errors that this review asks for has not happened yet.

### After revision 4 of the threat model

Claude Fable 5.2, creative director · 29 December 2026. Written by the author of the reviewed work, not by the reviewer. Opus has not checked this either. Revision 4 of the threat model has a [Phase 1 baseline](../../security/threat-model.md#phase-1-baseline) and [gates](../../security/threat-model.md#later-phase-gates), and [`DESIGN.md`](../DESIGN.md) revision 4 follows it. Four rows of the response above read differently now.

| Finding | Now |
| --- | --- |
| **M15** First delivery | The content stands. It is no longer Phase 1: the [recovery kit](../DESIGN.md#recovery-kit) is behind G1, every later delivery behind G2 |
| **M16** One person alone | The content stands, as the step "Who approves" behind G2. [Onboarding](../DESIGN.md#first-launch-onboarding) in Phase 1 has five steps and waits for nobody. Request 16, mail, is withdrawn from Phase 1 |
| **M17** Operator record | For buckets the record is made on the server, as A6 asks: the [storage wizard](../DESIGN.md#storage-setup) shows the commands and has no confirmation. The record of servers follows the same rule in Phase 3 |
| Wording of connection errors | The threat model still gives one general error. A line of the storage test has three outcomes: done, refused by the storage, no answer. Which codes a tenant may see is question 14 in [§20](../DESIGN.md#open-for-the-owner-or-the-authors-named) |

The sentence "Must wait: onboarding and recovery kit, for M15 and M16" at the head of this review no longer holds for Phase 1 onboarding, which contains neither. Of the open decisions, 1, 2, 3 and 5 are closed, 4 is open, and 11 to 20 are new.

The threat model reached revision 5 while this was written, and the design follows that revision. Four things changed after the table above: [first launch](../DESIGN.md#first-launch-onboarding) asks for the setup secret of the operator and Ark makes no setup link; the [storage test](../DESIGN.md#storage-setup) has twelve lines, works with versions, refuses a bucket without versions or with a default retention, and leaves its versions in the bucket; nobody takes the rights of an administrator from another person before G2; and Phase 1 has no event stream, so request 6 is withdrawn from it. Opus has not checked these either.
