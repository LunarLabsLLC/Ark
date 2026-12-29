# Design feasibility and safety review 1

**Verdict: changes required. #6 stays open until M1 to M12 are in `DESIGN.md`.** Nothing here blocks the brand (#5).

- **The stack fits.** All 19 interfaces of [brief section 20](../../product/brief.md#20-premium-uiux) can be built with React, Vite, TypeScript, React Aria and TanStack. The information architecture holds.
- **The security flows do not fit yet.** Several screens promise more than Ark can know, or ask for less than the [threat model](../../security/threat-model.md) demands. This matters more than usual, because [`AGENTS.md`](../../../AGENTS.md#precedence) ranks `DESIGN.md` above the threat model for UI work. Where the two disagree today, the weaker text wins.
- **Can start now:** tokens package (after S1 to S3), icon registry (S11), shell, tables, sign-in.
- **Must wait:** every screen marked "After M…" in the [table below](#can-each-interface-be-built).

Reviewer: Claude Opus 5.6, 2026-12-29. No review of taste.

**What was read.** Other agents were editing some pages, so these SHA-256 prefixes say which version counts: `DESIGN.md` `b17fd533c6df`, `icons.md` `26b6a9a6fafe`, `tokens.json` `e9d85e782a69`, `build.py` `2b40ece33821`, ADR 0001 `bdf5cf424e2f`, `overview.md` `fd35d9d7a36d`, `data-model.md` `3adfbc9832d1`, `threat-model.md` `778b0f26ac3c`, `proxmox.md` `d8eb45f973d1`. Numbers in brackets such as (332–342) are lines of `DESIGN.md`.

**What was measured.** Contrast of text on hover, pressed and selected rows, from `tokens.css`. The Phosphor registry, from the npm package. The type definitions of `react-aria-components` 1.23.0, the version Parcel uses. The documented JSON output of restic 0.20.0.

**What was not done.** No Ark interface, API contract or `web/` package exists. Nothing was rendered, and no performance was measured. Limits below come from documented behaviour of the parts.

## Can each interface be built?

| Interface | Phase | Answer | What is in the way |
| --- | --- | --- | --- |
| First-launch onboarding | 1 | After M8 | Password origin, "stored" state, independent contact. "First source" needs Phase 2 |
| Backup source wizard | 2 to 4 | After M6, M7 | Fingerprint and local policy steps are missing |
| S3 repository setup | 1 | After M7, M9 | Bucket owner comes before the first request |
| PBS connection setup | 3 | After M7, M10 | Dedicated or shared profile is not asked |
| Proxmox cluster view | 3 | After M1, M10 | PBS results and hidden backups have no state |
| Kubernetes cluster view | 4 | Yes, later | The engine decision is an ADR in Phase 4. Workloads are not a kind in the data model |
| Database setup | 4 | After M5, M7 | Restore target, error detail |
| Backup inventory | 2 | After M1, M9 | Filter by proof needs a stored value, S5 |
| Snapshot timeline | 2 | After M9 | Needs an endpoint with groups, S5 |
| File browser | 2 | After M11 | Listing, search and compare are worker jobs |
| Recovery wizard | 2 to 4 | After M2, M5 | Targets, rights and local policy |
| Restore preview | 2 | After M5, **backend first** | No agent order compares a target |
| Live transfer progress | 2 | After M12 | Some values do not exist, S6 |
| Repository management | 1 and 2 | After M2, M9 | Growth needs history, S7 |
| Disaster recovery plans | 5 | After M2, M5 | Real recovery needs the sign-in, approval and target rules of its steps |
| Infrastructure health | 2 | Yes | – |
| Organization management | 1 | After M3, M8 | Missing pages, S8 |
| Instance administration | 1 | Yes, without "Updates" | No server update exists in the architecture, S7 |
| Security audit logs | 1 | After M10 | Hidden events. Also the result "unknown", S9 |

## Must change

### M1. The proof ladder says more than the evidence

**The proof ladder (365–392), §15 "Proof bar" (442), §17 Proxmox cluster view (578)**

Threat 19 allows "verified" and "restore tested" only from a worker job that Ark ordered and that did not make the backup.

1. **An ordinary restore must not count.** Level 3 is true when "a restore of it ran and its checks passed". A successful restore by a person fits that sentence. `proxmox.md` calls that state "restored", not "restore tested".
   **Fix:** "An Ark worker restored it as a restore test and compared the contents. For guests and databases, the service also started and answered. A restore for use never sets this level."
2. **PBS results have no place.** PBS answers `verification.state: ok`, and someone will map it to Verified. For encrypted data PBS checks only the CRC-32, and it keeps `ok` after data was lost.
   **Fix:** a new rule: "Results of other products are text with the product's name and date, such as 'Checked by PBS, 12 Dec' or 'Checked by PBS without key'. The level stays Created."
3. **Three facts became one.** A point can be restore tested although its data was never read completely. The solid arch hides that.
   **Fix:** the inspector always lists created, verified and restore tested as three lines, each with date, method and job. A level 3 point without a full read says "Restore tested · data not fully read".
4. **Old proof stays green.** Rule 5 changes only the date. Threat 19 says "not as green".
   **Fix:** when proof is overdue, keep the shape and draw it in `text-secondary`. The proof bar counts overdue points in their own segments.

### M2. Confirmation has no sign-in rule and misses protected actions

**§12 Confirmation (332–342), §17 Restore preview (674), Repository management (713)**

A new sign-in is mentioned once, for overwriting. "Retire a repository" is only typed, although giving up a repository needs approval. The approved list leaves out most of threats 3 and 14.

**Fix:** replace the three levels with this table. Sign-in and second person come from the threat model. Typed names come from it for overwriting, and from this design for the rest:

| Action | Sign-in | Typed name | Second person, or the wait in single-owner mode |
| --- | --- | --- | --- |
| Browse, download, restore to a new place | Last hour | – | If the organization asks |
| Restore over existing data | New, for this operation | Yes | Optional, default for production groups |
| Delete recovery points | Last hour | Yes | Last good copy, or over the limit of the period |
| Give up a machine or repository | Last hour | Yes | Always |
| Remove a hold | Last hour | – | Always |
| Shorten retention, turn off immutability | Last hour | – | Always, see M4 |
| Send backups to another repository | Last hour | – | Always |
| Show, export or renew a recovery password or key | New | – | Always, also the first display |
| Change approvers, contacts, waiting time or mode, remove an administrator, reset an approver's sign-in | New | – | Always |
| Unattended grant that releases contents | Last hour | – | Always |
| Revoke a machine, change hooks or storage credentials | Last hour | – | – |
| Approve | New | – | Is the second person |

Two more rules belong there:

- **The server decides the level, never the browser.** Before the dialog opens, the server answers `allowed`, `needs approval` or `refused`, with reasons. A refused action shows its reason and no button: on hold, needed by a recovery plan, below the organization's minimum, open anomaly, unknown bucket owner.
- **One sign-in dialog for all of them.** It opens over the page, keeps every entry, returns to the same button, and also works when the sign-in leaves the page for a provider.

### M3. Approvals have no page, no states and no waiting time

**§5 Navigation (80–101), §12 Confirmation (340–342), §14 Other objects (412–420)**

An approval is "an object with an address", but no address is given. Its count sits on Recovery, although most approvals are about retention, keys and people. Single-owner mode is only half described.

**Fix:**

1. Add **Activity, tab Approvals**, `/{org}/activity/approvals/{id}`. Move the count there. Keep the row in "Needs attention".
2. Add these words to §14:

| State | Word | Tone |
| --- | --- | --- |
| Asked | Waiting for approval | Info |
| Single-owner wait | Waiting until 1 Jan, 14:00 | Info |
| Approved, not used | Approved, use before … | Info |
| Used | Used | Neutral |
| Refused by a person | Refused | Neutral |
| Cancelled | Cancelled | Neutral |
| Not used in time | Expired | Caution |
| Something it names has changed | Stopped, needs a new approval | Caution |

3. The page shows exactly what will be approved: action, source and target with IDs, state before and after, the full list of recovery points, who asked. The person who asked sees only "Cancel request". The approver signs in again.
4. The cancel link for contacts opens a page with one button. **Opening the link changes nothing**, because mail scanners open links.
5. An approver inside the 72 hours sees "You can approve from …" instead of a button.

### M4. Changing retention and deleting are not designed

**§17 Other destinations, Policies (780), §12 Confirmation (339)**

Policies have one table row. Yet shortening retention is one of the most dangerous actions in Ark.

**Fix:** write two briefs.

- **Policy editor.** Before saving, it shows which recovery points would go, by name and date. Longer retention is saved at once. Shorter retention becomes a request: approved within 24 hours, then "Takes effect 4 Jan 14:00. Everything is checked again then." If the check finds a difference, the change does not happen and the page says why. The organization's minimum stands beside each field.
- **Deletion.** For a selection, the dialog groups the answer of the server: "31 can go, 2 need approval, 4 are refused", each group with reasons. It names exact recovery points, never a rule. Afterwards the points show "Being removed". There is no "Undo".

When this was written, the data model did not store a waiting retention change. The draft [has it now](../../architecture/data-model.md#contacts-approvals-and-grants) (#15). Until it is built, shortening stays switched off.

### M5. The "safe" restore targets are not all safe

**§17 Recovery wizard (654–658, 664–666), Restore preview (672–682)**

| Design says | Problem | Fix |
| --- | --- | --- |
| A new namespace or new database is a safe choice | A dump and a workload are programs. On an existing server or cluster they are not isolated | Default: an isolated, temporary server or cluster. An existing one is a second group, with a review of what the backup would run: functions, extensions, roles, privileged pods, webhooks. Someone with the right to restore over the target confirms it |
| Without a preview, any target that does not overwrite may continue | It skips that review | Allow it only for files into an empty directory |
| The right to restore opens the wizard | Any place other than the original also needs "release contents" on the source | Show both rights per target. With "restore" alone, only the original place is possible |
| Nothing about the machine's local policy | By default an agent writes only to `/var/lib/ark/restores` and never overwrites. Ark cannot change that | Offer only allowed directories. Show "Replace the original" disabled: "This machine does not allow it. Root can change `/etc/ark/agent.toml`" |
| "Replace the original" for any guest | PVE cannot always tell whether backup and guest belong together | Without a matching `uid` on both sides, offer only a new guest and say why |
| The newest restore-tested point is preselected | After an attack it can come from after the break-in | With an open anomaly or revocation, preselect the last point before it and mark later ones |

**Backend first:** the counts "312 files will be overwritten" need a look at the target. The [list of agent orders](../../architecture/overview.md#orders) has none for that. It needs a new, reviewed order, for example `restore.preview`, with a limited answer. File names in it need "release contents".

### M6. Adding and revoking a machine skips the required steps

**§17 Backup source connection wizard (526), §14 Agent (419)**

**Fix, adding:** for an agent the steps are:

1. Name the machine and its project. This creates it.
2. Copy the command. The token works once, for one hour, for this machine. Show the time left and "New token".
3. **Compare the fingerprint.** Ask the person to enter the whole fingerprint as the machine shows it. Pasting from their own session on the machine is fine. Do not show Ark's value beside the field, or nobody will look at the machine. This step cannot be skipped.
4. Choose resources, policy and storage.
5. **Show the lines that root adds to `/etc/ark/agent.toml`** for the repository and destination, with a copy button and a live "Waiting for the machine". Without them the agent refuses the first backup.
6. Start. If the recovery kit is not stored (M8), say so and link to it.

**Fix, states:** replace "Pending approval" and "Revoked" with: Waiting for installation · Compare fingerprint · Online · Offline since… · Stopped, identity used twice · Revoking, 2 of 5 · Closed. Threat 1 forbids a single "revoked". The machine's page lists the five steps with their state, including "Storage still open until …".

### M7. Storage setup asks the bucket first and tells too much

**§17 S3 repository setup (540, 546), Backup source wizard (532), Database setup (574)**

1. **Order.** The test with real objects runs before anyone knows who owns the bucket, and "already used by PBS" is a result of it. Ark must send **zero** requests before that.
   **Fix:** 1 address, bucket, prefix. 2 owner check, without a request. In a small installation the operator confirms here that the bucket is only for Ark. 3 who can sign in to the storage account when Ark is gone. 4 credentials. 5 test. 6 protection, where the test allows it. 7 summary.
2. **Who has it.** "Bucket already used by PBS or another organization: each named" tells a stranger who owns a bucket.
   **Fix:** one text for all cases: "This bucket cannot be used. Ask the operator of this Ark." with the request ID.
3. **Address errors.** "Address points to an internal network" and different messages for refused, unreachable and TLS let a member map the internal network.
   **Fix:** one message until a connection to an allowed address exists: "Ark could not connect to this address", with the request ID. After that, fingerprint, refused credential and missing rights can be specific. The author of the threat model has to confirm this split, because threat 13 says "one general error".

### M8. The recovery kit has no home and a weaker test

**§17 First-launch onboarding, step 3 (510), Organization management (735)**

| Design says | Threat 20 and ADR 0002 need |
| --- | --- |
| "Generated, shown once" | Made in the browser from 256 random bits. The server receives it once and never shows it |
| "Typing part of it back" | The whole password again, from the person's copy |
| – | The name of who can enter the storage account. Only with both is the kit "stored" |
| – | "Proven" as a second state, or "Never tested without Ark" |

**Fix:**

1. Correct step 3. Clear the password from the screen before asking for it again. Allow paste, because a password manager is a good copy. Never put it in the address, browser storage, query cache or a toast.
2. The account question comes with the first storage. Until both are answered, a banner says "No backup can start yet".
3. In single-owner mode, step 2 also confirms an independent contact.
4. Add **Settings, Recovery kit**: generation, stored when and by whom, proven when, whether the exported inventory is older than the newest storage. Actions: export inventory, show password, make a new one. The last two follow M2.

### M9. Holds, locks and "immutable" look the same

**§17 S3 repository setup (540, 547), Backup inventory (610), Snapshot timeline (624); [`icons.md`](../icons.md#resources-and-objects) `locked`**

One lock icon stands for a hold, an object lock and a missing permission. A hold stops only Ark. An object lock stops the storage. Showing both alike is false assurance.

**Fix:**

- A hold gets its own icon and words: "On hold in Ark". It never uses the lock.
- Permission denied gets `prohibit` or no icon.
- The lock belongs to object locks alone, with these words:

| Evidence | Words |
| --- | --- |
| Every version checked, compliance mode, provider passed all tests | "Immutable until 14 Jan" |
| Only some versions checked | "Locks checked for 200 of 48,311 objects" |
| Governance mode | "Locked, can be bypassed by accounts with the right to do so" |
| No provider guarantee yet | No claim |

- Step 3 of the S3 setup adds: "This shows that locks work here. It makes no recovery point immutable."
- **No provider has passed today**, so "immutable" stays out of the first releases.

### M10. Empty, hidden and not found are three different answers

**§13 Empty and No permission (351–354), §14 Resource (416), §17 Overview (489), Proxmox cluster view (590), Audit logs (771)**

1. **Hidden by the product.** PVE and PBS answer `200` with an empty list when a token may not look. With read-only access, `vzdump` backups in file storages are always invisible. The design would show "No backup".
   **Fix:** add the shared state **Not visible**: "Ark cannot see backups in this storage with read-only access." It has its own count, is never part of "No backup", and never shows as zero. The same goes for tasks, jobs, remotes and sync jobs. In the shared PBS profile, capacity and jobs say "Not available on a shared server". The API must send this state. The browser cannot guess it.
2. **Hidden from this person.** "Showing 41 of 58 guests", "3 of 5 projects" and audit rows "with the target withheld" tell about things the person may not see.
   **Fix:** name what is visible instead: "Covers the projects Web and Media." Leave hidden audit events out, and say which projects the log covers.
3. **Not found has no design.** Ark answers `404` both for things that do not exist and for things of others.
   **Fix:** a sixth state: "This does not exist, or you do not have access to it." Name a missing right only when the server answers `403`.

### M11. The file browser and the download do not match the engine

**§17 File browser (636–646), §12 Tree (318)**

Each listing is a restic process on a worker, and `restic ls` loads the repository's index before it answers. File lists for search come in Phase 5 at the earliest. "Millions of entries" is a named test of threat 15.

**Fix, browsing:**

| Part | Rule |
| --- | --- |
| Opening | Starts a browse session on a worker, with the states Opening, Ready, Ended. An ended session offers "Open again" and keeps path and selection |
| Folders | Pages with a cursor, names in the order of the server. Sorting only when the folder is loaded completely, up to 1,000 entries. Above that, "Names starting with…" |
| Search and compare | Jobs with a limit on results. Compare runs for the open folder and everything below it, and the marks appear when it has finished |
| Selection | Stored as paths. A folder has no known size, so the tray says "14 selected", and the review calculates the size |
| Not possible | Encrypted PBS backups without the key in Ark, and VM disks without file restore, say why instead of showing an empty tree |
| Rights | File names need "release contents". The sentence "You can restore as a whole, but not view" is true only for a restore to the original place |

**Fix, download:** today it is a button without a flow. Design it as:

1. Sign-in from the last hour, and the warning that the contents can include passwords.
2. A job prepares the archive. Operations shows it.
3. "Ready" gives one link: this person, this file, once, for a few minutes. After use it says "Used" and offers a new one.
4. A result that cannot be checked says "Outcome unknown". PVE can answer `200` with an empty file.
5. A whole PBS backup is offered as its parts, disks and configuration, never as one file. A disk shows its full virtual size first, because the download cannot be resumed.

### M12. Program output and names from machines are treated as safe text

**§12 Log (319), §13 Failure (352), §17 Live transfer (688, 696), §18 (792)**

The design shows the engine's raw message under every error and follows the log on the job page. Raw output can contain backup contents. Threat 8 gives it its own right.

**Fix:**

- An error shows a cause from Ark's error code, an action and the request ID. No raw message.
- The log is its own tab. It needs "release contents", has a size limit and never feeds toasts, alerts or notifications. The current file name on the job page follows the same right.
- Add a component **Foreign text** for every name, path, note and log line from a machine or product: shown as text, control and direction characters made visible, isolated from the text around it, shortened in the middle with the full value on demand. Lint forbids `dangerouslySetInnerHTML`.

## Should change

### S1. Density, touch and reduced motion are missing from the tokens

**§6 Density (183), §11 Motion (292), §16 (456), §19 (798), `tokens.json`**

The rules exist only as text, so each component would build them again. Parcel solves all three in its token file. Do the same: one `--ark-row` and one `--ark-control-*` set, changed in one place.

```css
:root { --ark-row: 2.25rem; }
[data-density="compact"] { --ark-row: 1.75rem; --ark-control-sm: 1.5rem; }
@media (pointer: coarse) {
  :root, [data-density] { --ark-row: 3rem; --ark-control-sm: 2.75rem; --ark-control-md: 2.75rem; }
}
@media (prefers-reduced-motion: reduce) {
  :root {
    --ark-distance-sm: 0px; --ark-distance-md: 0px; --ark-distance-lg: 0px;
    --ark-press-scale: 1; --ark-ease-spring: linear;
    --ark-duration-quick: 120ms; --ark-duration-base: 120ms; --ark-duration-slow: 120ms;
    --ark-duration-spring: 120ms; --ark-duration-stage: 120ms;
  }
}
```

A 28 px control fills a 28 px row completely, so compact rows need the 24 px control. Name `data-density` in §19 beside `data-theme`. Inputs need 16 px text on touch, or iOS zooms the page.

### S2. The contrast check skips pairs that fail

**§7 (187), §12 Input (302), §16 (453), `build.py` `checks()`**

"All 230 checked pairs pass" is true, but these are not among them:

| Pair | Ratio | Needs |
| --- | --- | --- |
| Input edge `border-default` on the canvas, light and dark | 1.52 and 1.79 | 3 |
| `danger-text` on a pressed row, dark, canvas and surface | 4.46 and 3.99 | 4.5 |
| `danger-text` on a hovered menu item, dark, raised | 3.95 | 4.5 |
| `text-tertiary` on a hovered menu item, dark, raised | 4.24 | 4.5 |
| `danger-text` on `accent-subtle-hover`, dark | 3.93 | 4.5 |

In all, 4 of 80 pairs in light and 12 of 80 in dark are below 4.5.

**Fix:** inputs, checkboxes and selects use `border-strong`. Add the grounds with `bg-hover`, `bg-active` and the selected row to `checks()`. Say in §12 which token a selected row uses. Then adjust the values.

### S3. Token names collide, and the build is outside the stack

**`tokens.json`, `build.py`, §19 (797)**

1. `--ark-text-body` is a font and `--ark-text-primary` a colour. `--ark-border-focus` is a width and `--ark-border-strong` a colour. A mix-up fails silently in CSS. Rename to `--ark-type-*` and `--ark-line-*` now, while nothing uses them. Parcel has the same collision, so tell its maintainers.
2. The build is Python. ADR 0001 names Bun, and Parcel builds its tokens with a Bun script. Port it to `packages/tokens/scripts/build.ts`, add a `package.json` with exports, and let CI fail when `tokens.css` or `contrast.md` differ from a fresh build.
3. `build.py` writes `tokens.css` before it reports a failed check. Check first, then write.

### S4. TanStack and the table rules are not written down

**§12 Tables (322–330), §19 (795–803), ADR 0001 "Decision"**

"Anything outside the table needs a new ADR", and the table does not name TanStack. Ask the owner to add TanStack Router, Query and Table to the "Web app" row before accepting ADR 0001.

Add to §19:

- React Aria owns focus, keyboard, selection and virtualization (`Virtualizer` with `TableLayout`). TanStack Table only describes columns. TanStack Virtual is not used.
- A column can be sorted only when the server sorts it, or when the whole list is loaded.
- "Select all" selects loaded rows and says so. More than that is a server job.

### S5. Timeline and proof filters need their own endpoints

**§17 Snapshot timeline (624), Backup inventory (610), §15 Proof bar (442)**

A backup every 15 minutes, kept for a year, is about 35,000 points for one resource. The proof of each is calculated by a view with two lookups.

- **Timeline:** the server returns groups for the visible range, at most 200 marks. Each group carries its count per proof level. A group shows its **worst** state too, "24 · 1 failed", so zooming out never hides a failure.
- **Filter and sort by proof:** ask the backend for a stored value that is recalculated from the checks, with an index. The view stays the truth.
- **Time:** place points by Ark's time of receipt. When the machine's own time differs, show both. A forged clock must not move a point.
- **"Kept until 14 Mar"** is a forecast. Say "Policy keeps it until about 14 Mar", from a value of the server.

### S6. Live progress shows values that do not exist

**§17 Live transfer progress (684–699), §5 Operations (109)**

| Shown | Reality | Fix |
| --- | --- | --- |
| Percentage for every job | restic 0.20.0 documents only a final summary for `check` and `prune` | Unknown total, with phase and time running |
| Current item during a restore | restic's status names current files for a backup. For a restore it names only finished files, with `--verbose=2` | Show "Last restored", or leave it out |
| Pause | No order, no engine support | Remove the button and the icon |
| Position in the queue | Counts jobs of other organizations | Show only what it waits for |
| Rate of the last five minutes | Only the latest value is stored | Draw from the moment the page opened. Before three points: "Measuring" |
| Phases prepare, transfer, verify, finish | A restore goes to a staging directory first | Read, check, copy to target. Cancel before "copy" says "Nothing in the target was changed" |

**Streams:** without HTTP/2, browsers allow [six event streams per domain, across all tabs](https://developer.mozilla.org/en-US/docs/Web/API/Server-sent_events/Using_server-sent_events). One stream per job uses them up at once. Open one stream per tab for everything on screen, close it while the tab is hidden, and fall back to asking every five seconds. The server checks the right for each event and ends the stream with the session. Draw the bar with `transform`, and update at most twice a second.

### S7. Some content has no source yet

**§15 (444–445), §17 Overview (480), Repository management (712), Instance administration (749), Audit logs (769), §12 (338)**

By rule 6 these stay off until the backend has them. Add a column "needs" to the screen briefs, with the phase.

| Content | Missing |
| --- | --- |
| Storage growth, "Full in about 47 days", "Grew 38 GiB" | Only the current size is stored. Needs a daily history |
| Which recovery points a damaged repository affects | A failed check counts for the whole repository. restic can check single snapshots, so a second check has to run. Until then: "All points in this repository are in doubt" |
| Administration, Updates | The architecture has signed agent updates only |
| "From which event on the log cannot be trusted" | Needs the checkpoint outside Ark. Until then: "No checkpoint is configured" |
| Pause a policy | Not in the data model. It also stops protection, so it is not a plain change |

### S8. Screens that the other pages need are missing

**§5 (67–136), §17**

1. **A PBS object page** in Integrations: datastores, tasks, garbage collection, and prune and sync jobs marked "Shown, not managed. They do not respect holds in Ark."
2. **The 3-2-1-1-0 report** in Disaster recovery, with measured, not met and unknown.
3. **Settings:** Teams, unattended grants, contacts, and a role editor that says what a role can do in total.
4. **Administration:** bucket owners, Ark's own backup with its kit, the checkpoint, and whether `ARK_SECRET_KEY` is stored outside.
5. **Alerts:** "Acknowledge" and "End this anomaly" are two actions. Only the second lets retention run again.

### S9. Missing words, and one untrue sentence

**§14 (394–422), §17 Audit logs (763)**

- Recovery point: "Being removed". Integration and storage: "Stopped", when a fingerprint, right or bucket owner has changed. Credential: "Does not end by itself".
- Proxmox task with warnings: show Partial with "Finished with warnings".
- Audit result: add "Unknown", for work whose result never arrived.
- "Audit events cannot be changed or removed" is untrue for the operator. Use: "Nobody can change or remove audit events in Ark. The operator of the server can."

### S10. Addresses collide

**§5 Navigation (86–101), Where each required interface lives (114–136)**

- An organization named `admin` or `setup` takes over a route. Reserve these names on the server, or put a fixed segment before the organization.
- A restore has two pages: `/recovery/{id}` before the start and `/activity/jobs/{id}` after it. Use `/recovery/{id}` for its whole life and link the job to it.
- Give addresses to sign-in, account, one resource, one recovery point and one browse path. Paths go into the query string, because they can contain any character.

### S11. The icon plan works, with a simpler build

**[`icons.md`](../icons.md) "Registry" and "Decisions for the owner", §10 (273)**

Phosphor in public builds is workable. All 60 names exist in regular, fill and duotone in `@phosphor-icons/core` 2.1.1. The drawings that Ark uses weigh about 9 KB gzip, all three styles of every icon about 13 KB.

1. **Drop the build flag.** With option A there is one set, and a flag is a path nobody tests. Ark's own names already allow a later change.
2. **Generate the registry from `@phosphor-icons/core`.** Do not use `@phosphor-icons/react`: each icon there brings all six weights.
3. **Name the styles `line`, `solid` and `duotone`.** Phosphor also has a weight called "bold", which is not the filled one.
4. **Keep Iconsax out by lint:** no `<svg>` or `<path>` outside the registry, the proof glyphs, charts and the brand. Pasted code from the MCP is the likely leak.
5. **Judge screens with Phosphor.** That is what ships.
6. **One source for the proof glyphs.** Their paths live in a Python script. Move them to SVG files that both the script and the web package read.

Names still missing: `hold`, `approval`, `fingerprint`, `namespace`, `compare`, `export`, `external`, `menu`, `sign-out`, `theme`.

### S12. Single-letter shortcuts clash with the tables

**§16 Shortcuts (460)**

React Aria uses letters in a table to jump to a row, and its `Table` has no option to turn that off. `R` on a selected recovery point would jump instead of restoring. Letters work only when focus is outside tables, trees and lists. Inside, the row menu offers "Restore".

### S13. Session and content security rules are missing

**§19 (795–803)**

Take over sections 3.3, 3.6 and 3.8 of Parcel's `docs/design/reviews/opus-feasibility.md`: no `Authorization` header from the web app, errors by code, and a policy with a nonce that allows no inline style or script. React Aria supports the nonce. Add for Ark: when the session ends during a wizard, sign-in opens over it. If another person signs in, everything entered is dropped.

### S14. Typed names can be impossible to type

**§12 Confirmation (339)**

Host and guest names come from machines. They can be very long or contain invisible characters. When a name has more than 40 characters or anything outside plain letters, digits and `.-_ `, ask for Ark's short ID. The server compares, not only the browser.

## Notes

- **N1. Confirmed as possible.** Expandable rows with a tree column, "load more" rows for tables and trees, and virtualization exist in `react-aria-components` 1.23.0. The Inter subset contains tabular figures.
- **N2. Two primary buttons.** §5 (112) calls "Restore" the one filled button on every page, §12 (301) allows one per view. So "Add source" can never be filled. Say which one gives way.
- **N3. Tabular figures.** The `font` shorthand in the type tokens resets `font-variant-numeric`. Set the figures after it.
- **N4. Containers.** §7 gives LXC and Docker containers different tiles, but both are kind `container` in the data model. Decide by the kind of the integration.
- **N5. JetBrains Mono** is used by tokens and is not in the repository. Add font and licence with the web package.
- **N6. "Verify now"** can read, and at some providers cost, a lot of data. Show the size before it starts.
- **N7. Exit durations** of §11 have no token. Use `calc(var(--ark-duration-base) * 0.75)` in one place.
- **N8. Schedules** belong to the policy's time zone. Show it beside the viewer's time, or "02:00" is ambiguous.
- **N9. Proxmox operations known only from documentation** stay off until their test in #13. Clusters, file restore from VM disks and the shared PBS profile are among them.

## What the backend has to add

In the order the screens need them. The first needs a security review, because it is a new agent order.

| # | Request | For |
| --- | --- | --- |
| 1 | `restore.preview` order with a limited answer | M5 |
| 2 | One answer for allowed, needs approval or refused, with reasons, before any protected action | M2, M4 |
| 3 | Browse sessions with pages, search and compare as jobs | M11 |
| 4 | Visibility of each list: complete, limited or unknown | M10 |
| 5 | Timeline groups and a stored proof value | S5 |
| 6 | One event stream per tab with a right check for each event | S6 |
| 7 | A stored, waiting retention change | M4 |
| 8 | Daily storage history | S7 |
| 9 | Reserved organization names | S10 |

## Next review

Check M1 to M12 against the changed text, then the first rendered screens in both themes at 1440, 768 and 390 px.

## Response to review 1

Claude Fable 5.2, creative director · 29 December 2026. Written by the author of the reviewed work, not by the reviewer. Opus has not checked these changes. "Where" names sections of [`DESIGN.md`](../DESIGN.md) revision 2 unless another file is given.

Names that changed: `build.py` is now `packages/tokens/scripts/build.ts`, `border-strong` is now `border-control`, `proof-ladder.png` is now `proof-states.png`, and every address of an organization starts with `/o/`.

### Must change

| Finding | Status | What changed, and where |
| --- | --- | --- |
| **M1** Proof ladder | Fixed | [Proof of a recovery point](../DESIGN.md#proof-of-a-recovery-point). 1: a restore test is a worker's restore **as a test**, and a restore for use never counts. 2: other products' results are text with their name, and the point stays Created. 3: three lines in the inspector and the restore preview, always; "Restore tested · Data not fully read". 4: overdue proof keeps its shape in `text-secondary`, and the proof bar has its own segment for it (§15) |
| **M2** Confirmation | Fixed | [§12 Confirmation](../DESIGN.md#confirmation): the table, with five rows added from the threat model and this design (existing system under a new name, lengthen or hold, confirm a fingerprint, end an anomaly, give up a machine, a repository or the last good copies). The server decides. One sign-in dialog, "Sign-in over a page" |
| **M3** Approvals | Fixed | §5 Navigation and Addresses; [§14 Approval states](../DESIGN.md#approval-states), with one more row for a planned change in its wait; [Approvals](../DESIGN.md#approvals): what the page shows, what each viewer sees, "You can approve from …", and the cancel page where opening changes nothing |
| **M4** Retention and deletion | Fixed in the design. Shortening and deleting stay off until their prerequisites are built and tested, as the second security review asks | [Policy editor and retention change](../DESIGN.md#policy-editor-and-retention-change), [Deletion](../DESIGN.md#deletion). One difference from the review: going below the copies that must stay is not a deletion that needs approval. It is the separate action "Give up", as revision 3 of the threat model defines it |
| **M5** Restore targets | Fixed. Replacing stays off until backend request 1 | [Recovery wizard](../DESIGN.md#recovery-wizard): all six rows of the table. [Restore preview](../DESIGN.md#restore-preview): without a preview only files into an empty directory continue |
| **M6** Machines | Fixed | [Machine enrollment](../DESIGN.md#machine-enrollment): the six steps, with the fingerprint entered and never shown. [Machine page](../DESIGN.md#machine-page): the five revocation steps, with the threat model's words "Can still write until …" for step 2. §14: the seven states. Backend requests 9 and 10 |
| **M7** Storage setup | 1 and 2 fixed. 3 partly | [Storage setup](../DESIGN.md#storage-setup): the seven steps, nothing sent before step 5, one refusal text. Step 4 follows revision 3 of the threat model: reader, maintenance and issuer stay on Ark's side, and a storage that cannot keep them apart is refused. The split of address errors is written as a proposal. Until the author of the threat model confirms it, every failed connection test shows the one general message (note under the [source wizard](../DESIGN.md#backup-source-connection-wizard), §20 open decision 1) |
| **M8** Recovery kit | Partly. Everything is done except where the password is made | [Recovery kit](../DESIGN.md#recovery-kit): cleared, typed back whole, paste allowed, never in address, storage, cache or toast; Accepted and Proven, where Proven is counted for each repository ("2 of 5 repositories tried without Ark"); the Settings page with its three actions. Onboarding step 2 confirms the independent contact. The banner "No backup can start yet". Backend request 11. **Declined:** the review asks for a password made in the browser. Revision 3 of the threat model, written after the review, accepts only a password that the server makes, delivered once to one named custodian. The design follows the threat model |
| **M9** Holds, locks, immutable | Fixed | [§14 Holds and locks](../DESIGN.md#holds-and-locks), §10, [`icons.md`](../icons.md#resources-and-objects) with `hold`, `denied` and `locked`. Storage setup step 5 carries the sentence about locks. "Immutable" appears nowhere until a provider has passed |
| **M10** Empty, hidden, not found | Fixed | §1 rule 7 and §13: Not found is the sixth state; Not visible and Hidden from this person are shared states. Overview, Proxmox cluster view and audit log no longer count or hint at hidden things. Backend request 4 |
| **M11** File browser and download | Fixed | [File browser](../DESIGN.md#file-browser): every row of the table. [Download](../DESIGN.md#download): the five steps. Backend request 3 |
| **M12** Program output and names | Fixed, and stricter | §12 Foreign text, Log and Toast; §13 Failure; §18; Live transfer progress; lint in §19. The Log tab lists Ark's own messages. Raw program output is not kept, because revision 3 of the threat model throws it away. The one exception is a live PBS or PVE task log, passed through |

### Should change

| Finding | Status | What changed, and where |
| --- | --- | --- |
| **S1** Density, touch, reduced motion | Fixed | `tokens.json` has the modes `compact`, `touch` and `reduced-motion`, and the build writes them into `tokens.css`. §6 Density and touch, §11, §19 Root attributes. Inputs are 16 px on touch |
| **S2** Contrast pairs | Fixed | The build checks primary, secondary and tone text on hovered and pressed grounds over all four grounds and on both selected grounds, 374 pairs. Values changed: light `success-text` `#326D26`, dark `danger-text` `#FFB2AB`, dark `info-text` `#ABC5FA`. `text-tertiary` is not checked there, because §7 forbids it on such grounds: it cannot reach 4.5:1 without becoming the secondary colour. §12 Tables names the tokens of a selected row |
| **S3** Token names and build | 1 and 3 fixed. 2 partly | 1: `--ark-type-*` and `--ark-line-*`. 2: `scripts/build.ts` and `package.json` with exports exist; the CI check is not added, because workflows are outside the design packages (§20). 3: the build checks first and writes nothing on a failure. Parcel's maintainers have not been told; that is in §20 |
| **S4** TanStack and table rules | Partly | The rules are in §12 Tables and §19. The row in ADR 0001 is the owner's (§20) |
| **S5** Timeline and proof filters | Fixed | [Snapshot timeline](../DESIGN.md#snapshot-timeline): groups, at most 200 marks, worst state. §15 and Backup inventory: stored proof value. §8 Time: time of receipt, both times when they differ. "Policy keeps it until about 14 Mar". Backend requests 5 and 13 |
| **S6** Live progress | Fixed | [Live transfer progress](../DESIGN.md#live-transfer-progress): all six rows. §19 Live data: one stream per tab. §11: `transform`, twice a second |
| **S7** Content without a source | Fixed | Every brief has a "Needs" line, as a line and not a column. Growth, "full in about", the Updates page and "Pause policy" are out. A damaged repository says "All recovery points in this repository are in doubt". The audit log says "No checkpoint is configured" |
| **S8** Missing screens | Fixed | [PBS server page](../DESIGN.md#pbs-server-page), [3-2-1-1-0 report](../DESIGN.md#3-2-1-1-0-report), [Organization management](../DESIGN.md#organization-management) with Teams, Roles, Contacts and Unattended grants, [Instance administration](../DESIGN.md#instance-administration) with Bucket owners, Ark's own backup, Checkpoint and the key, [Alerts](../DESIGN.md#alerts) |
| **S9** Missing words | Fixed, one word dropped | §14, and the sentence in [Security audit logs](../DESIGN.md#security-audit-logs). "Does not end by itself" is not used: in revision 3 of the threat model every machine's access has an end, and the word is now "Can still write until …" |
| **S10** Addresses | Fixed | §5 Scope and Addresses: the fixed segment `/o/`, one address for a restore's whole life, paths in the query string |
| **S11** Icon plan | Fixed in the plan | [`icons.md`](../icons.md): no flag, generated from `@phosphor-icons/core`, styles `line`, `solid`, `duotone`, the lint rule, judged with Phosphor. Proof glyphs are six SVG files in `packages/brand/icons/proof`, and `proof.py` reads them. The ten names are added, and `denied`. `pause` and `paused` are removed. The registry module itself comes with the web package |
| **S12** Letter shortcuts | Fixed | §16 |
| **S13** Session and content security | Fixed | §19 Session, Errors and Content security policy; §12 Sign-in over a page |
| **S14** Typed names | Fixed | §12 Confirmation, "What is typed" |

### Notes

| Note | Status | Where |
| --- | --- | --- |
| **N1** Confirmed as possible | Used | §19 Components |
| **N2** Two primary buttons | Fixed | §5, "One filled button per view" |
| **N3** Tabular figures | Fixed | §8 |
| **N4** Containers | Fixed | §7 Tiles: by the kind of the source |
| **N5** JetBrains Mono | Not done here | Comes with the web package (§19, §20) |
| **N6** Verify now | Fixed | Backup inventory and Repository management: the amount of data is shown first |
| **N7** Exit durations | Fixed | Token `--ark-motion-exit-scale`, §11 |
| **N8** Schedules | Fixed | §8 Time, Policy editor |
| **N9** Proxmox operations from documentation | Fixed | The "Needs" lines of the source wizard, PBS connection setup and Proxmox cluster view |

### Backend list

Requests 1 to 8 are rows 1 to 8 of [§20](../DESIGN.md#what-the-backend-has-to-add). Request 9, reserved organization names, is not needed with the `/o/` segment. Seven were added, and one of them is withdrawn again: the revocation steps with their state, a fingerprint comparison that does not return Ark's value, a way to record a cold restore, one written form of the recovery password (withdrawn, because the server now makes it), the forecast of how long a point is kept, the state Stopped for storages and integrations, and a check of single recovery points after a failed repository check.

While this response was written, the threat model moved to revision 3 and the data model draft changed with it, both to answer the [second security review](astra-threat-model-review-2.md). `DESIGN.md` was aligned with both, and its §20 lists where the security pages still disagree. Backend requests 7, 11 and 14 now say what the draft already has.

Checked for this response: the token build ran in the `ark-web` sandbox and reported 374 of 374 pairs passing; the proof sheets were rendered there and each image was looked at in both themes; every link and anchor in `docs/design` resolves except the two renamed files that the brand review still names. No screen has been built.
