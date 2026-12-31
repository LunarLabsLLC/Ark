# Ark design system

Status: **proposed**, revision 4, 2026-12-29. Revision 2 was reviewed twice: [feasibility and safety](reviews/opus-design-feasibility-review-2.md) by Claude Opus 5.6, changes required, and [brand and design system](reviews/astra-brand-review-2.md) by GPT-6.3 Astra, approve with changes. Revision 3 answered both, and each review file ends with a "Response to review 2" that lists every finding.

**Revision 4 changes no look and no token.** It brings this page in line with revision 5 of the [threat model](../security/threat-model.md), which now has a [Phase 1 baseline](../security/threat-model.md#phase-1-baseline), rules A1 to A10, and [gates](../security/threat-model.md#later-phase-gates) G1 to G14 for everything later, and with the [Phase 1 data model](../architecture/data-model.md). What changed:

- Every screen and flow names its phase and its gate, in [phases and gates](#phases-and-gates) and in a line **Ships** at the head of each brief in section 17.
- [Onboarding](#first-launch-onboarding), [storage setup](#storage-setup), [Storage](#storage), [organization management](#organization-management) and [instance administration](#instance-administration) are cut to what the baseline and the Phase 1 schema contain. What left Phase 1 is kept, marked with its gate.
- The five points that revision 3 left open are settled against the new threat model or asked again in [section 20](#20-requests-and-open-decisions).
- The threat model went from revision 4 to revision 5 while this page was written. Taken from revision 5: the first administrator needs the setup secret of the operator and Ark makes none, the storage test works with versions and leaves them in the bucket, nobody takes the rights of an administrator from another person before G2, and Phase 1 has no event stream.

[Review 3](reviews/astra-design-system-review-3.md) by GPT-6.3 Astra read revision 4 and asked for five fixes, which are in the text now. Nobody else has checked them yet, and no screen has been rendered. The threat model and the Phase 1 data model were read again at revision 5. The overview, both ADRs and the Proxmox pages were read on 2026-12-29 before revision 5 changed them, and only the overview was searched again afterwards. Where those pages differ from each other, this page takes the stricter one and names the difference in section 20.

This page decides how Ark looks, how it is organized and how it behaves. After existing code and `AGENTS.md` it is the first source for any interface decision. Related pages: [`brand.md`](brand.md), [`icons.md`](icons.md), [`contrast.md`](contrast.md), tokens in [`packages/tokens`](../../packages/tokens/tokens.json).

## 1. Rules that do not bend

1. **The threat model wins.** `AGENTS.md` ranks this page above the [threat model](../security/threat-model.md) for interface work. That order is about look and layout. This page may add a step, a sign-in, an approval or a wait. It never removes one that the threat model asks for, and it never states more certainty than the threat model allows. Where the two differ, this page is wrong and the stricter text applies until it is corrected.
2. **Created, integrity verified and restore tested are three separate facts**, each with its own date, method and job. None of them implies another. See [proof](#proof-of-a-recovery-point).
3. **A finished job is not a proven backup.** "Succeeded" describes a job. Only its evidence describes a recovery point.
4. **Ark says only what it can know.** "Not visible" is not "No backup". "Connection lost" is not "still running". A lock test is not "immutable". A restore for use is not a restore test.
5. **Status is never colour alone.** Every status is an icon, a word and a tone.
6. **The brand colour never means health.** Patina is for actions, selection, focus and links. Green, amber and red are for status and nothing else.
7. **Every screen has six designed states besides its normal one**: loading, empty, failure, partial success, no permission and not found.
8. **No invented content.** No placeholder charts, sample numbers, dead buttons or filler text. A feature whose data the backend does not have yet is not shown. Each screen brief names what it needs.
9. **Secrets are never displayed again.** A credential field shows that a value is stored, never the value. A secret that Ark itself has made is [shown once](#shown-once), in the answer that creates it. Rule [A5](../security/threat-model.md#a5-secrets) names these for Phase 1. The person it belongs to sees an API key, the secret of an authenticator app and recovery codes. The person who issues it, with a sign-in from the last hour, sees the key of a service account and an invitation link. The [recovery password](#recovery-kit) follows behind its gate, with rules of its own.
10. **The server decides what an action needs**, never the browser: allowed, needs approval or refused, with reasons. See [confirmation](#confirmation).
11. **Text from machines and other products is foreign text.** Names, paths, notes and log lines are shown as text, never run, never trusted. See [foreign text](#foreign-text).
12. **Tables before cards.** A card exists only when its content is a self-contained object that can stand alone.
13. **Dark mode is tinted teal in four layers.** Never black, never near-black.
14. **What a release cannot do is not on the screen.** A feature behind a closed [gate](#phases-and-gates) has no navigation item, no address, no button, no empty state and no "coming soon". It is absent, not disabled.

## 2. What the interface is for

Ark exists for the day something is lost. The person at the screen is then under stress, possibly at night, possibly on a phone, and has one question: **what can I get back, from when, and has anyone proven that it works?**

Every decision follows from that:

- **Recovery first.** From any resource, its recovery points with their evidence and the restore action are at most two steps away.
- **Honest by construction.** The interface would rather say "created, nothing else known" than look reassuring.
- **Dense and calm.** Administrators scan hundreds of rows. Small type, tight rows, hairlines, little colour. Colour appears where something needs a person.
- **Same on a bad day.** Failure states get the same care as the normal state, because that is when the product is judged.
- **Slow where it is dangerous.** Deleting, overwriting, shortening retention and showing a key take longer than everything else, on purpose.

References, for specific things only: Linear for density, keyboard use and type; Vercel for surfaces and borders; Sentry for making a problem actionable; Cloudflare for navigation across many objects. Nothing is copied from them.

## 3. Family

| | LunarLabs | Parcel | Ark |
| --- | --- | --- | --- |
| Hue | Blue on a night ground | Berry | Patina, verdigris to deep teal |
| Shape | | Folder tab | Rook with a rising cut and an arched gate |
| Headings | Archivo | Archivo | Archivo |
| Text | Inter | Inter | Inter |
| Mono | JetBrains Mono | JetBrains Mono | JetBrains Mono |
| Spacing | 4 pt | 4 pt | 4 pt |
| Motion | `cubic-bezier(0.22, 1, 0.36, 1)`, press 0.98 | Same | Same |

Type, spacing, radius steps and motion are shared, so the products feel related. Hue and shape are each product's own. Ark's token names follow Parcel's with the prefix `--ark-`, except that type styles are `--ark-type-*` and line widths are `--ark-line-*`, so that neither can be mistaken for a colour.

## 4. Words

One word per thing, in the interface, the API and the documentation.

| Word | Meaning |
| --- | --- |
| **Resource** | Something that can be protected: a host's files, a VM, a container, a namespace, a database, a volume |
| **Source** | Where resources are found: a machine with an agent, or an integration |
| **Machine** | A protected host that runs the Ark agent |
| **Recovery point** | One restorable state of a resource at a moment in time. The engine's word "snapshot" appears only where a product's own object is named |
| **Storage** | A place that holds data: a bucket and prefix, a directory, a PBS datastore |
| **Repository** | One encrypted store inside a storage, for one machine or source, belonging to one organization |
| **Policy** | Schedule, retention, copies and checks, assigned to resources |
| **Job** | One run of something: backup, restore, download, check, restore test, prune, replication, discovery |
| **Check** | An examination of stored data, at the level structure, sample, all data, or restore |
| **Integrity verified** | A worker read all data of the recovery point back after it was made, without errors |
| **Restore tested** | A worker restored the recovery point as a test and compared the contents. A restore for use never counts |
| **Hold** | A recovery point that Ark will not delete, with a reason and an owner. It stops Ark, not the storage |
| **Locked**, **Immutable** | States of object versions at the storage. See [holds and locks](#holds-and-locks) |
| **Approval** | A second person's agreement to one exact operation, or the waiting period that stands in for it in single-owner mode |
| **Recovery kit** | The recovery password of the organization and an inventory without secrets. What a restore without Ark needs |
| **Recovery plan** | An ordered set of restores with a time goal, run for real or as a drill |
| **Not visible** | Ark cannot see something with the rights it has. Never the same as "none" |

Write "back up" as the verb and "backup" as the noun. Sizes use binary units with their correct names: KiB, MiB, GiB, TiB.

## Phases and gates

The threat model binds an interface in two ways. The [Phase 1 baseline](../security/threat-model.md#phase-1-baseline), rules A1 to A10, says what the first release must keep. The [gates](../security/threat-model.md#later-phase-gates), G1 to G14, say what stays off until named tests have passed with the real programs. This section says what both mean on screen. Where it and a rule or gate differ, the rule or gate is right.

### The rule

- **Not in this release means absent.** [A10][a10] gives a feature behind a closed gate no route, no task and no table. The web app follows: no navigation item, no address, no button, no column, no filter value, no empty state that names it, no "coming soon". A page of Phase 1 is built as if the feature had never been planned.
- **Only a release opens a gate.** The interface has no setting and no switch for one, for anybody. The web app of a release holds the screens of the gates which that release opens, and no others.
- **Open in the release can still be closed here.** A gate opens for one exact combination of feature, release, program version and provider, and an operator can close one. From Phase 2 on the server answers for the combination of this installation. The screen then exists and the action does not: its place carries one line with the server's reason, such as "Off: not tested with restic 0.21." Never a greyed control without a reason, and never a guess by the browser.
- **A brief with a gate describes a screen that does not exist yet.** Section 17 keeps those briefs so that Phase 1 is built toward them. The phase that builds a feature writes its design, and its own review checks it against the gate. Until then nothing of it is built.
- **How to read the marks.** "Phase 1" with rule numbers: the baseline covers it, and it ships with #10. "G6": absent until that gate is open. "G6 + G2": needs both. A phase beside a gate is the roadmap's plan. The gate decides, also when the phase comes first. "No table yet": the threat model names no gate for it. By rule 7 of the gates it does not exist until it has a table of its own there, which comes before the first line of code.

### Words that Phase 1 does not use

[A9][a9]: the web app claims nothing that nobody has checked. In Phase 1 five words appear on no page: **protected, verified, restore tested, immutable, proven**. Not as a state, not in a summary, not in help text, and not in a sentence that says they are missing. "Nothing has been verified yet" still puts the word beside a storage, and the test `web-no-claims` finds it.

| Tempting | Phase 1 says |
| --- | --- |
| "Ready", for a storage | "Tested 29 Dec, 14:02", and what the test covers |
| "Nothing is protected yet" | "This Ark makes no backups yet." |
| "Locks work here" | Nothing. The test sets no lock |
| "Not yet verified" | Nothing. There is no recovery point to speak about |
| A capacity bar, a count of backups | Nothing. Ark has measured neither |

The proof glyphs, the tick inside the proof arch and the success tone for evidence stay out of Phase 1 with the words. The check circle of a finished step and the tick of a checkbox are [other signs](icons.md#status) with other meanings, and they stay. Success in Phase 1 means one thing: a step of a storage test passed.

### Phase 1

What exists: the server, sign-in, organizations, roles, teams, projects, service accounts and API keys, the audit log, registering and testing an S3 storage, and this web app around them. No agent, job, repository, recovery point, approval, contact, integration or mail exists, so no screen names one.

**Navigation.** Five destinations instead of twelve. Hidden items leave no gap.

| Item | Address | In Phase 1 |
| --- | --- | --- |
| **Overview** | `/o/{org}/overview` | What needs a person: storages and their credentials |
| **Storage** | `/o/{org}/storages` | The registered storages. [A10][a10]: this is Phase 1's answer to the brief's "Repositories" |
| **Activity** | `/o/{org}/activity/audit` | The audit log. With one tab there is no tab bar |
| **Settings** | `/o/{org}/settings/{page}` | General, Members, Invitations, Teams, Roles, Projects, Service accounts and API keys, Security |
| **Administration** | `/admin/{page}` | Organizations, Users, Sign-in, System, Audit. Bucket owners [on a condition](#instance-administration). Instance administrators only |

The header has the organization switcher, the command palette and the account menu. Operations, Alerts, the Restore button and the project filter are absent: nothing runs, nothing alerts, nothing can be restored, and nothing in Phase 1 belongs to a project except access.

**Screens.** These twelve are the whole of Phase 1. Each has the six states of [section 13](#13-states).

| # | Screen | Rules | Brief |
| --- | --- | --- | --- |
| 1 | Sign-in, second step, sign-in provider | A2 | [Sign-in and own account](#sign-in-and-own-account) |
| 2 | Accepting an invitation | A2, A3 | Same |
| 3 | Own account: profile, sign-in methods, sessions | A2, A5 | Same |
| 4 | Sign-in over a page, for "last hour" | A2 | [Sign-in over a page](#sign-in-over-a-page) |
| 5 | First launch: administrator, organization, instance key, first storage, done | A2, A5, A6, A7 | [First-launch onboarding](#first-launch-onboarding) |
| 6 | Shell: navigation, switcher, palette, account | A9, A10 | [Section 5](#5-information-architecture) |
| 7 | Overview, reduced | A7, A9 | [Overview](#overview) |
| 8 | Storage list and storage page | A5, A6, A7 | [Storage](#storage) |
| 9 | Storage setup, five steps | A6, A7, A8 | [Storage setup](#storage-setup) |
| 10 | Organization settings, eight pages | A2, A3, A5 | [Organization management](#organization-management) |
| 11 | Instance administration, five pages, and Bucket owners [on a condition](#instance-administration) | A2, A5, A6 | [Instance administration](#instance-administration) |
| 12 | Audit log, for the organization and for the instance | A4 | [Security audit logs](#security-audit-logs) |

**Shared parts that Phase 1 uses:** [foreign text](#foreign-text) for every name a person typed ([A9][a9]), [connection errors](#connection-errors) for storages and sign-in providers ([A8][a8]), [shown once](#shown-once) ([A5][a5]), the first four rows of the [confirmation table](#confirmation) ([A2][a2], [A3][a3]), and of the shared states Stale, Disconnected, Read-only, Stopped for a storage, and Unknown for a storage test ([A4][a4]). Not found is in every release: by [A1][a1] a thing of another organization answers exactly as a thing that does not exist, and the page says the same sentence for both.

### Every screen and flow

"Absent" in the last column means rule 14: nothing of it is on a Phase 1 screen.

| Screen or flow | Ships | Of it in Phase 1 |
| --- | --- | --- |
| [Sign-in, invitation, own account](#sign-in-and-own-account) | Phase 1 · [A2][a2], [A5][a5] | All |
| [Sign-in over a page](#sign-in-over-a-page) | Phase 1 · [A2][a2] | "Last hour". "New, for this operation" has no user before [G1][g1], [G2][g2] and [G6][g6] |
| [First-launch onboarding](#first-launch-onboarding) | Phase 1 · [A2][a2], [A5][a5], [A6][a6], [A7][a7] | Five steps |
| – its step "Who approves" | [G2][g2] | Absent |
| – its step "Recovery kit" | [G1][g1] | Absent |
| – its step "First source" | [G3][g3] | Absent |
| Shell | Phase 1 · [A9][a9], [A10][a10] | Five destinations |
| – Operations in the header, [live transfer progress](#live-transfer-progress) | [G4][g4] | Absent |
| – Restore in the header | [G6][g6] | Absent |
| [Overview](#overview) | Phase 1, reduced · [A7][a7], [A9][a9] | Needs attention, for storages and credentials |
| – Protection, Running now, Next 24 hours | [G3][g3] + [G4][g4] | Absent |
| – Proof, Freshness | [G5][g5] | Absent |
| – Storage capacity and growth | [G1][g1] | Absent. The storage test lists no bucket, so Ark knows no usage |
| [Infrastructure health](#infrastructure-health) | [G3][g3] + [G4][g4] | Absent |
| [Storage](#storage), list and page | Phase 1 · [A5][a5], [A6][a6], [A7][a7] | All |
| [Storage setup](#storage-setup), S3 | Phase 1 · [A6][a6], [A7][a7], [A8][a8] | Five steps |
| – the named person for the storage account | [G1][g1] | Absent. Phase 1 has no column for it |
| – the issuer, access of machines, the gateway, a disk, giving a bucket to PBS or to another organization | [G3][g3] | Absent |
| – a bucket with a default retention | [G9][g9] | Absent. The test refuses such a bucket |
| – lock test, lock mode, "Held by locks" | [G9][g9] | Absent |
| [Repository management](#repository-management) | [G1][g1] · checks [G5][g5], maintenance [G7][g7], access of machines [G3][g3] | Absent |
| [Recovery kit](#recovery-kit): first delivery, Accepted, inventory | [G1][g1] | Absent |
| – "Tried without Ark" and "Proven" | [G10][g10] | Absent, and the word too |
| – Show password, make a new generation | [G2][g2] | Absent |
| [Approvals](#approvals), approvers, contacts, single-owner mode, the cancel link, unattended grants, freezing an account | [G2][g2] | Absent |
| [Backup source connection wizard](#backup-source-connection-wizard) | [G3][g3] for a machine, Phase 3 for Proxmox, [G14][g14] for the others | Absent |
| [Machine enrollment](#machine-enrollment) | [G3][g3] · the first backup also [G1][g1] and [G4][g4] | Absent |
| [Machine page](#machine-page) | [G3][g3] · hooks [G12][g12], updates [G13][g13] | Absent |
| [PBS connection setup](#pbs-connection-setup), [PBS server page](#pbs-server-page), [Proxmox cluster view](#proxmox-cluster-view) | Phase 3 for versions, lists and states · every mode beyond that [G11][g11] | Absent |
| [Database integration setup](#database-integration-setup), [Kubernetes cluster view](#kubernetes-cluster-view) | [G14][g14] | Absent |
| [Backup inventory](#backup-inventory), [snapshot timeline](#snapshot-timeline) | [G3][g3] + [G4][g4] | Absent |
| [Proof](#proof-of-a-recovery-point): "Reported" and "Created" | [G3][g3] + [G4][g4] | Absent |
| – "Integrity verified", "Restore tested", the fill and the tick | [G5][g5] | Absent, and the words too |
| [Holds](#holds-and-locks) | [G7][g7] | Absent |
| [Locks](#holds-and-locks) and "immutable" | [G9][g9] | Absent, and the word too |
| [Not in this backup](#not-in-this-backup) | [G3][g3] + [G4][g4] · the restore lines [G6][g6] | Absent |
| [File browser](#file-browser), [download](#download) | [G6][g6] | Absent |
| [Recovery wizard](#recovery-wizard), [restore preview](#restore-preview): new places | [G6][g6] · guests [G11][g11], databases and namespaces [G14][g14] | Absent |
| – replacing existing data | [G6][g6] + [G2][g2] | Absent |
| [Policy editor](#policy-editor-and-retention-change): schedule, longer retention, retention as a report | [G3][g3] + [G4][g4] · check intervals [G5][g5] | Absent |
| – retention that removes, and shortening it | [G8][g8] + [G2][g2] | Absent |
| – a new place for copies | [G2][g2] | Absent |
| – hooks | [G12][g12] | Absent |
| [Deletion](#deletion) | [G7][g7] · "Need approval" and "Give up" [G2][g2] · in PBS [G11][g11] | Absent |
| [Disaster recovery plans](#disaster-recovery-plans) | Phase 5 · each step [G6][g6], drills [G5][g5] | Absent |
| [3-2-1-1-0 report](#3-2-1-1-0-report) | Phase 5 · [G5][g5] · the lock column [G9][g9] | Absent |
| [Alerts](#alerts) | [G3][g3] + [G4][g4] · anomalies Phase 5, ending one [G8][g8] | Absent |
| [Organization management](#organization-management): General, Members, Invitations, Teams, Roles, Projects, Service accounts and API keys, Security | Phase 1 · [A2][a2], [A3][a3], [A5][a5] | All eight |
| – removing another administrator, and every change with the same effect | [G2][g2] · [A3][a3] | Absent |
| – Approvers, Contacts, Unattended grants | [G2][g2] | Absent |
| – Protection | [G8][g8] | Absent |
| – Recovery kit | [G1][g1] | Absent |
| – Notifications | Phase 2, no table yet | Absent |
| [Instance administration](#instance-administration): Organizations, Users, Sign-in, System, Audit | Phase 1 · [A2][a2], [A5][a5] | All five |
| – Bucket owners | Phase 1, on a condition · [A1][a1], [A6][a6], [A10][a10] | Only when #9 declares and authorizes the instance-administrator read in A1, A6 and A10. Otherwise omit it and its route |
| – Workers | [G4][g4] | Absent |
| – Servers | Phase 3 · [G11][g11] | Absent |
| – Ark's own backup | [G1][g1] + [G4][g4] | Absent |
| – Checkpoint | Phase 2 at the earliest, no table yet | Absent |
| [Security audit logs](#security-audit-logs) | Phase 1 · [A4][a4] | The log and its filters |
| – export, and the comparison with a checkpoint | #15, no table yet | Absent |
| [Other destinations](#other-destinations): Protected resources, Policies, Agents | [G3][g3] | Absent |
| – Recovery | [G6][g6] | Absent |
| – Integrations | Phase 3 · [G11][g11] | Absent |
| – Activity: Jobs · Alerts · Approvals | [G4][g4] · [G3][g3] + [G4][g4] · [G2][g2] | Absent. Audit is the one tab |

Four rows have a phase and no gate: notices by mail and webhook, the checkpoint outside Ark, the export of the audit log, and alerts as such. [A10][a10] keeps them out of Phase 1 either way. Which gate each one waits for is a question in [section 20](#open-for-the-owner-or-the-authors-named).

## 5. Information architecture

### Scope

```
Instance
└─ Organization          switcher at the top of the sidebar
   └─ Project            filter in the page header, kept across pages
      └─ Resources, policies, jobs, recovery points
```

Every address of an organization starts with the fixed segment `/o/`, so an organization named `admin`, `setup` or `account` cannot take over a route. The project filter is the query parameter `project`, which follows the person from page to page until cleared. Administration is the one area outside an organization.

### Navigation

Twelve destinations in five groups, once every gate is open. Groups are separated by space and a hairline, without group titles. **An item appears with the release that opens its gate**, and [Phase 1](#phase-1) has five of them.

| Group | Item | Answers | Address | Ships |
| --- | --- | --- | --- | --- |
| | **Overview** | What needs me now? Am I protected? | `/o/{org}/overview` | Phase 1, reduced |
| Protect | **Protected resources** | What exists, and what covers it? | `/o/{org}/resources` | [G3][g3] |
| | **Backups** | Which recovery points do I have? | `/o/{org}/backups` | [G3][g3] + [G4][g4] |
| | **Policies** | What is the rule, and where does it apply? | `/o/{org}/policies` | [G3][g3] + [G4][g4] |
| Recover | **Recovery** | Get something back. What is being restored? | `/o/{org}/recovery` | [G6][g6] |
| | **Disaster recovery** | Can we rebuild everything, in what order, how fast? | `/o/{org}/disaster-recovery` | Phase 5 · [G6][g6] |
| Infrastructure | **Storage**, from [G1][g1] **Repositories** | Where is the data, how full, how healthy? | `/o/{org}/storages`, from G1 also `/o/{org}/repositories` | Phase 1 for storages |
| | **Agents** | Which machines report in? | `/o/{org}/agents` | [G3][g3] |
| | **Integrations** | Which products are connected, with which rights? | `/o/{org}/integrations` | Phase 3 · [G11][g11] |
| Observe | **Activity** | What ran, what alerted, what waits for approval, who did what? | `/o/{org}/activity` | Phase 1 for the audit log |
| Foot | **Settings** | This organization: people, roles, approvers, recovery kit, notifications | `/o/{org}/settings` | Phase 1 for eight pages |
| | **Administration** | This instance: organizations, sign-in, workers, system | `/admin` | Phase 1 for five pages, and Bucket owners [on a condition](#instance-administration) |

- **The item for storage is called "Storage" while storages are all it holds.** A list named "Repositories" without one repository would name a thing that does not exist. With G1 it takes the brief's name, and the list gets its second level.
- With one group left of a pair, the hairline between them goes too: Phase 1 shows Overview, Storage and Activity as one block, and Settings and Administration at the foot.
- Administration is visible only to instance administrators. Hidden items leave no gap.
- A count sits beside an item only when it needs a person, and **it counts exactly the rows its link opens**: requests waiting for me on Activity, which opens Approvals with that filter, and resources without backup on Protected resources. Failed jobs are rows of "Needs attention" on the Overview and have no count in the navigation. Counts are plain numbers in the caution or danger text tone, with no pill around them. Phase 1 has one such count: storages that need a person, on Storage.
- **Approvals have one home**, from [G2][g2]: Activity, tab Approvals. Every link to a request, from Overview, a notification or the page that asked, opens the same address and keeps organization and project.

### Addresses

The spellings are a proposal for the web package. The structure is binding: one address for one thing, for its whole life. **An address exists from the release that opens its gate.** Before that the web app has no such route and answers as for any unknown address.

| Thing | Address | Ships |
| --- | --- | --- |
| Sign-in, first launch, own account | `/sign-in`, `/setup`, `/account` | Phase 1 |
| Accepting an invitation | `/invite#{token}` | Phase 1 |
| The storages, one storage | `/o/{org}/storages`, `/o/{org}/storages/{id}` | Phase 1 |
| The audit log | `/o/{org}/activity/audit` | Phase 1 |
| Settings and administration pages | `/o/{org}/settings/{page}`, `/admin/{page}` | Phase 1 for the pages of [Phase 1](#phase-1) |
| The repositories, one repository | `/o/{org}/repositories`, `/o/{org}/repositories/{id}` | [G1][g1] |
| One resource, with tabs | `/o/{org}/resources/{id}`, `…/{id}/timeline` | [G3][g3] |
| One source | `/o/{org}/sources/{id}` | [G3][g3] |
| One machine | `/o/{org}/agents/{id}` | [G3][g3] |
| One recovery point | `/o/{org}/backups/{id}` | [G3][g3] + [G4][g4] |
| One policy | `/o/{org}/policies/{id}` | [G3][g3] + [G4][g4] |
| Jobs, one job | `/o/{org}/activity/jobs`, `…/jobs/{id}` | [G4][g4] |
| Alerts, one alert | `/o/{org}/activity/alerts`, `…/alerts/{id}` | [G3][g3] + [G4][g4] |
| Browsing a recovery point | `/o/{org}/backups/{id}/browse/{session}?at={entry}` | [G6][g6] |
| One restore, from prepared to report | `/o/{org}/recovery/{id}` | [G6][g6] |
| Approvals, one approval | `/o/{org}/activity/approvals`, `…/approvals/{id}` | [G2][g2] |
| Cancel link of a contact | `/cancel#{token}` | [G2][g2] |
| One integration | `/o/{org}/integrations/{id}` | Phase 3 · [G11][g11] |
| One plan, one run, the 3-2-1-1-0 report | `/o/{org}/disaster-recovery/{id}`, `…/runs/{id}`, `…/report` | Phase 5 |

- **A storage keeps `/o/{org}/storages/{id}` for good.** Revision 3 put it below `/repositories/`. Phase 1 has storages and no repository, so the storage gets an address of its own, and a repository gets its own when G1 opens.
- The invitation link carries its token behind the `#`, as the cancel link does and as Parcel does, so the token is not sent when the page is requested.
- A restore keeps `/o/{org}/recovery/{id}` before it starts, while it runs and as its report. Its job page links there.
- **No name and no path from a machine goes into an address**, neither into its path nor into its query string. Both end up in the browser's history, in the logs of proxies and in referrers. An address holds Ark's own IDs and fixed words. A position inside a recovery point is an entry ID that the browse session gives out, and it means nothing outside that session. Text typed into a search field is sent in the body of the request and is not part of the address.
- IDs in addresses are Ark's own. A machine's or guest's name never appears in an address.
- The cancel link carries its token behind the `#`, so the token is not sent when the page is requested. See [approvals](#approvals).

### Always present

| Element | Where | What | Ships |
| --- | --- | --- | --- |
| Organization switcher | Sidebar top, beside the mark | Organizations by name, search when more than seven. On the rail and on a phone the organization stays readable in the header, and from G3 the project too | Phase 1 |
| Command palette | `Ctrl K` or `⌘ K`, and the search field in the header | Go to any page or object by name or ID; run actions the person may run. It offers only what the release has: in Phase 1 pages, storages, members and settings | Phase 1 |
| Account | Header, far right | Profile, theme, density, sign out | Phase 1 |
| Project filter | Page header | Kept across pages. Appears with the first thing that belongs to a project | [G3][g3] |
| Operations | Header, right | Count of running jobs the person may see. Opens a list with live progress. Stays across navigation, so a restore is never lost by leaving a page | [G4][g4] |
| Alerts | Header, right | Open alerts by severity. Opens Activity, Alerts | [G3][g3] + [G4][g4] |
| Restore | Header, right | Starts the recovery wizard from anywhere | [G6][g6] |

**One filled button per view.** The header's Restore is filled on Recovery, and wherever a recovery point is selected or open. On every other page it is a secondary button and the page's own primary action is the filled one. A destructive confirmation is the only other filled button, and it lives in its dialog. In Phase 1 the header has no button, so the page's own primary action is the only filled one.

### Where each required interface lives

| Required interface | Place | Ships |
| --- | --- | --- |
| First-launch onboarding | `/setup`, before any shell exists | Phase 1, five steps |
| S3 repository setup | Storage, "Add storage". In Phase 1 it registers and tests the storage. The repository follows with G1 | Phase 1 for the storage |
| Organization management | Settings | Phase 1, eight pages |
| Instance administration | Administration | Phase 1, five pages, and Bucket owners [on a condition](#instance-administration) |
| Security audit logs | Activity, tab Audit; Administration, Audit for the instance | Phase 1 |
| Repository management | Repositories | [G1][g1] |
| Backup source connection wizard | Protected resources, "Add source" | [G3][g3] |
| Backup inventory | Backups | [G3][g3] + [G4][g4] |
| Snapshot timeline | A resource, tab Timeline | [G3][g3] + [G4][g4] |
| Live transfer progress | The page of a running job or restore, and the Operations list | [G4][g4] |
| Infrastructure health | Overview, tab Health | [G3][g3] + [G4][g4] |
| File browser | A recovery point, "Browse" | [G6][g6] |
| Recovery wizard | Recovery, "Restore" and the header button | [G6][g6] |
| Restore preview | Last step of the wizard, and the page of a restore not yet started | [G6][g6] |
| PBS connection setup | Integrations, "Add", Proxmox Backup Server | Phase 3 · [G11][g11] |
| Proxmox cluster view | A source of kind Proxmox VE | Phase 3 · [G11][g11] |
| Kubernetes cluster view | A source of kind Kubernetes | [G14][g14] |
| Database integration setup | Integrations, "Add", a database kind | [G14][g14] |
| Disaster recovery plans | Disaster recovery | Phase 5 · [G6][g6] |

Interfaces the first revision lacked, each with a brief in [section 17](#17-screens): approvals, policy editor and retention change, deletion, download, recovery kit, machine page with revocation, PBS server page, the 3-2-1-1-0 report, alerts, sign-in over a page. Revision 3 added the operator's record of servers in Administration. Revision 4 adds briefs for [sign-in and own account](#sign-in-and-own-account) and for [Storage](#storage), which Phase 1 needs and no earlier revision described.

### Page titles

`Page · Organization · Ark`, for example `Backups · Northwind · Ark`. The separator is the middle dot. A vertical bar is never used in a title. The page part is Ark's own word for the place, such as "Backups" or "Recovery point". It is never a name that came from a machine.

## 6. Layout

### Shell

```
┌────────────┬──────────────────────────────────────────────────┐
│ Mark  Org ▾│ Breadcrumb        Search   Operations Alerts  Me │ 48
│            ├──────────────────────────────────┬───────────────┤
│ Navigation │ Page header: title, filters,     │               │
│ 248        │ primary action                   │  Inspector    │
│            ├──────────────────────────────────┤  360          │
│            │ Content                          │  on demand    │
│            │                                  │               │
└────────────┴──────────────────────────────────┴───────────────┘
```

- Sidebar 248 px on the sunken ground. Content on the canvas. No shadow between them, one hairline.
- The inspector opens for a selected row and keeps the list visible. It never replaces a page that has its own address: "Open" in the inspector goes there.
- Tables use the full content width. Forms stop at 720 px. Running text stops at 680 px.

### Three page kinds

| Kind | For | Shape |
| --- | --- | --- |
| **List** | Resources, backups, jobs, audit | Header with filters, one table, inspector |
| **Object** | One resource, repository, plan, approval | Header with name, state and actions; tabs; sections divided by hairlines |
| **Stage** | Onboarding, wizards, sign-in | One centred column, one step at a time, progress as named steps, the shell reduced to a close button |

### Breakpoints

| Width | Behaviour |
| --- | --- |
| 1280 and up | Full shell |
| 1024 to 1279 | Sidebar becomes a 56 px rail with tooltips. With the inspector open, a list has about 608 px: it keeps name, point time and proof, and the other columns move into the inspector |
| 768 to 1023 | Rail. The inspector covers the content as a sheet, so the list keeps its width |
| Under 768 | One column. Navigation in a sheet. Tables become two-line rows: name and state on the first line, point time and proof words on the second. Stages go full screen |

- **Name, point time and proof never leave a list.** When the three do not fit beside an inspector, the inspector becomes a sheet first.
- The proof words stay visible on touch. A glyph alone is never the only carrier on a phone.
- Two-line rows have a minimum height, `--ark-row-two-line`, and grow with their content.

Everything that matters on a bad day works on a phone: seeing what failed, finding a recovery point, starting and watching a restore, approving a request.

### Density and touch

Sizes come from tokens, so no component decides them again.

| Token | Default | Compact, `data-density="compact"` | Touch, `pointer: coarse` |
| --- | --- | --- | --- |
| `--ark-row` | 36 px | 28 px | 48 px |
| `--ark-row-two-line`, a minimum | 56 px | 44 px | 64 px |
| `--ark-control-sm`, in tables and toolbars | 28 px | 24 px | 44 px |
| `--ark-control-md`, the default control | 32 px | 32 px | 44 px |
| `--ark-control-lg`, on stages | 40 px | 40 px | 48 px |
| `--ark-target-min`, smallest pointer target | 24 px | 24 px | 44 px |
| `--ark-type-input`, text in fields | 14 px | 14 px | 16 px, so that iOS does not zoom the page |

Density is a personal setting. Touch overrides it. Spacing uses the 4 pt scale only: 4, 8, 12, 16, 20, 24, 32, 40, 48, 64.

## 7. Colour

Values and measured contrast are in the tokens and in [`contrast.md`](contrast.md). The token build fails, and writes nothing, when one checked pair misses its target.

### Grounds

| Token | Use |
| --- | --- |
| `--ark-bg-sunken` | Sidebar, table header, wells |
| `--ark-bg-canvas` | The page |
| `--ark-bg-surface` | Panels that group: inspector, cards where a card is justified |
| `--ark-bg-raised` | Menus, popovers, dialogs, toasts |
| `--ark-bg-hover`, `--ark-bg-active` | Translucent layers over any of the four, for a hovered and a pressed row, menu item or quiet button |
| `--ark-bg-selected`, `--ark-bg-selected-hover` | A selected row, and the same row hovered. Nothing else |

In light mode the grounds are white with one pale sunken tone, and layers are told apart by hairlines. In dark mode each layer is one step lighter than the one under it, all in teal.

**Text on hovered, pressed and selected grounds** is `text-primary`, `text-secondary` or a tone's `text` colour. All of these are checked at 4.5:1 on every such ground in both themes. `text-tertiary` is for captions and help text on the four plain grounds only. It never sits inside a row, a menu item or anything else that can be hovered, pressed or selected, because it cannot hold 4.5:1 there.

### Lines

| Token | Use |
| --- | --- |
| `--ark-border-subtle` | Hairlines between rows and sections |
| `--ark-border-default` | The edge of a panel or a group. Never the only edge of a control |
| `--ark-border-control` | The edge that identifies a control: input, select, checkbox, radio, switch track, secondary button. At least 3:1 on all four grounds, on each of them hovered and pressed, and on a selected row, in both themes |

### Tones

Five tones, each with the same parts: `solid`, `solid-hover`, `solid-active`, `on-solid`, `text`, `subtle`, `subtle-hover`, `border`.

| Tone | Means | Never |
| --- | --- | --- |
| `accent` | Primary action, selection, focus, link | Health, success, "protected" |
| `success` | Evidence that passed and is not overdue, a job that finished well | A backup that merely exists, proof that is overdue |
| `caution` | Needs a look: at risk, overdue, partial, unknown, degraded | Decoration |
| `danger` | Failed, missing, destructive action | Emphasis |
| `info` | In progress, waiting, neutral notice | Success |

A solid tone is used for at most one thing per view: the primary button, or a destructive confirmation. Status in tables uses the `text` tone on the row's ground, with its icon. Subtle fills are for banners and for the one row that needs attention.

### Tiles and series

Type tiles and chart series must not look like status, so they avoid green, amber and red entirely.

| Tile | Resource kinds |
| --- | --- |
| `neutral` | Files of a host, volume |
| `sky` | Container or application found by an agent or a Docker source |
| `indigo` | VM or container found by a Proxmox source |
| `violet` | Kubernetes namespace, volume and etcd |
| `orchid` | Database |

The data model has one kind `container` for LXC and Docker. The tile follows the kind of the source that found it, so a Proxmox guest is always indigo.

Series 1 to 5 are cool hues for categories in charts, with `series-other` for the remainder. A chart with more than five categories groups the rest as "Other".

`--ark-fold-1` to `-4` are four Patina steps for the large folded shapes on stages. They are not used inside the application.

### Colour vision

Danger fills are darker than the accent in light mode and lighter in dark mode. Success and caution still look similar under simulated red-green deficiency. Under simulated tritanopia, accent and success can look alike, as can caution and danger in dark mode. See the [measured distances](contrast.md#colour-vision). Pair each status with words and a distinct shape, such as a circle with a tick, a triangle or a circle with a cross. Failed marks in charts and the proof glyphs also differ in shape.

## 8. Typography

| Token | Size / line | Face | Use |
| --- | --- | --- | --- |
| `--ark-type-display` | 32 / 40 | Archivo 700 | Stages only |
| `--ark-type-title-1` | 24 / 32 | Archivo 700 | Page title |
| `--ark-type-title-2` | 18 / 24 | Archivo 700 | Section |
| `--ark-type-title-3` | 15 / 20 | Archivo 700 | Subsection, dialog title |
| `--ark-type-body` | 14 / 20 | Inter 400 | Default text, table cells |
| `--ark-type-small` | 13 / 20 | Inter 400 | Secondary text, dense tables |
| `--ark-type-caption` | 12 / 16 | Inter 500 | Labels, column headers, metadata |
| `--ark-type-micro` | 11 / 16 | Inter 600 | Counts, key hints |
| `--ark-type-code` | 13 / 20 | JetBrains Mono 400 | IDs, paths, hashes, sizes in logs, commands |
| `--ark-type-input` | 14 / 20, 16 / 24 on touch | Inter 400 | Text typed into a field |

- Each type token is a `font` shorthand. The shorthand resets `font-variant-numeric`, so tabular figures are set after it, in the same rule, wherever numbers align.
- Numbers in tables use tabular figures and align right. Units stay in the same column as their number.
- Sentence case everywhere, including buttons, headers and menu items. No all-caps labels.
- The heading of a page is the name of the thing, not a greeting or a sentence. A name that came from a machine is shown there as [foreign text](#foreign-text). The title of the browser tab never carries one, see [page titles](#page-titles).
- Machine values are monospace and copyable: recovery point IDs, paths, fingerprints, addresses.

**Time**

- Relative in lists ("12 min ago"), absolute on hover and focus, absolute with zone in details and audit ("2026-12-29 02:14:07 UTC"). Durations as "2 h 14 min". The viewer's time zone, named once per page.
- **A recovery point has two kinds of time**: when it was made, and when each piece of evidence was checked. They are never merged into one date. "Made 12 Dec, 02:14 · Integrity verified 14 Dec" names both.
- The time of a recovery point is Ark's time of receipt. When the machine's own clock says something else, both are shown: "Received 02:14 · machine says 01:58". A machine's clock never moves a point on a timeline.
- A schedule belongs to its policy's time zone. It is shown there with the zone, and beside it in the viewer's zone when they differ: "02:00 Europe/Berlin · 01:00 your time".

## 9. Shape

| Thing | Radius |
| --- | --- |
| Tags, key hints, checkboxes | 4 |
| Buttons, inputs, selects, toasts, the selected navigation item | 8 |
| Menus, popovers, dialogs, the inspector | 12 |
| Stage panels, the app icon in about dialogs | 16 |
| Avatars, switches, progress rings | Full |
| Resource type tiles | Arch: `--ark-radius-arch`, round top, square foot |

- **Borders do the work.** One hairline. The three line tokens of section 7 have one job each. No double borders, no border plus shadow on the same edge.
- **Shadows only on things that float**: menus, popovers, dialogs, toasts. Three steps, `--ark-shadow-1` to `-3`. Nothing on the page itself has a shadow.
- **No pills** for buttons or status. Status is icon and word on the ground, not a coloured capsule.
- **No gradients, glows or glass** in the application. The Patina gradient lives on the app icon and on stages.
- **The arch** marks a resource's type, the evidence of a recovery point, or a stage. Nowhere else.

## 10. Icons

Decided in [`icons.md`](icons.md). In short: every build ships Phosphor, and screens are judged with Phosphor's drawings. Iconsax is a design aid and never enters the repository. Code refers to icons by Ark's own names through one registry with three styles: `line` for controls, `solid` for the selected navigation item, `duotone` inside arch tiles. Sizes 16, 20, 24.

Three meanings that revision 1 drew with one lock now have three drawings: `locked` for an object lock at the storage, `hold` for a hold in Ark, `denied` for a missing right. See [holds and locks](#holds-and-locks).

## 11. Motion

Motion shows where something came from and that an input was received. It never decorates.

| What | Duration | Easing |
| --- | --- | --- |
| Press | `--ark-duration-press`, scale `--ark-press-scale` | `ease-out` |
| Hover, focus, colour | `--ark-duration-fade` | `ease-out` |
| Menu, popover, tooltip | `--ark-duration-quick`, `--ark-distance-sm` travel | `ease-out` |
| Dialog, toast | `--ark-duration-base`, `--ark-distance-md` travel | `ease-out` |
| Inspector, sheet | `--ark-duration-slow` | `ease-out` |
| Stage step, the mark on stages | `--ark-duration-spring` to `--ark-duration-stage` | `spring` |
| A proof glyph changing | `--ark-duration-slow` | `ease-out` |

- Live values move at the pace of their data: a progress bar animates linearly over the reporting interval, so it never jumps and never pretends. It is drawn with `transform` and updates at most twice a second.
- **Rows do not move under the pointer.** New rows in a live list wait behind a "3 new" bar at the top until the person asks for them.
- No count-up numbers, no confetti, no success animation. A restore that finished shows its report.
- **Reduced motion lives in the tokens.** Under `prefers-reduced-motion` the token file sets every distance to zero, the press scale to one, the springs to linear and every duration to 120 ms. Components that use the tokens need no rule of their own. Progress still updates.
- Exits are faster than entrances: the entrance duration times `--ark-motion-exit-scale`, with `ease-in`, written once in the shared transition helper.

## 12. Components

Built on React Aria Components, styled only with tokens.

| Component | Decision |
| --- | --- |
| **Button** | Primary: accent solid, one per view. Secondary: `border-control`, no fill. Quiet: text only, for toolbars and rows. Danger: danger solid, only inside a confirmation. A button that starts work shows a spinner in place of its icon and keeps its width |
| **Input** | `--ark-control-md` high, edge `border-control`, text `--ark-type-input`, label above, help below, error below in danger text with an icon. No placeholder used as a label |
| **Checkbox, radio, select, switch** | Edge `border-control`. A checked box is accent solid |
| **Secret input** | Write-only. After saving it shows "Stored", when, and by whom, with "Replace". There is no reveal control. The field is emptied when its form is sent |
| **Secret shown once** | For a secret that Ark has made. See [shown once](#shown-once) |
| **Select, combobox, menu** | Raised ground, radius 12, items `--ark-control-md` high, type-ahead |
| **Table** | See below |
| **Tabs** | Text with a 2 px accent underline for the selected one. Tabs change the address |
| **Status** | Icon 16 and word, in the tone's text colour. No background |
| **Proof** | The glyph and its words. See [proof](#proof-of-a-recovery-point) |
| **Foreign text** | See below |
| **Progress bar** | 4 px, accent while running, with the percentage and the rate in text beside it. Unknown total: an indeterminate bar, the phase and the time running, never a guessed percentage |
| **Banner** | Full width at the top of the content, subtle fill of its tone, icon, one sentence, one action. For states of the whole page |
| **Toast** | For the result of an action the person just took. Bottom right, one line, optional "View". Never for failures that need reading: those stay on the page. Never carries a secret, a file name, a log line or any other foreign text |
| **Dialog** | Small 400, medium 560, large 800. For decisions, not for pages |
| **Confirmation** | See below |
| **Sign-in dialog** | See below |
| **Inspector** | Right panel, 360 px: name, state, the eight most useful facts, actions |
| **Stepper** | Named steps in a row on stages. Finished steps are links back |
| **Key hint** | 11 px in a 4 px-radius box, beside menu items and in tooltips |
| **Tile** | Arch, tile colour by kind, duotone icon. 20, 24, 32, 40 or 56 px |
| **Tree** | Indent 16 px, disclosure chevron, for clusters and file browsing. Children load in pages with a "Load more" row. Sorted by the server, see the file browser |
| **Log** | Its own tab, never part of a summary. It lists the job's messages. Each is a code with fields from the threat model's fixed list: IDs, counts, sizes, states and exit codes. Ark writes it as a sentence. Monospace, numbered, a size limit, follows the tail until the person scrolls. **No path and no file name is in a message**, whoever reads it: a right to see contents is not a permission to record them. Items that failed or were left out are a list in the job's report, which needs the right to release contents. **Raw output of a program is not kept and not shown.** The threat model allows one exception: the log of a task that is running in PBS or PVE can be shown live, passed through and never stored, to people who may release contents of every resource that task touches |
| **Code** | Monospace on the sunken ground, with a copy button |

### Tables

- Header `--ark-row-header` high on the sunken ground, caption type, sticky. Rows `--ark-row` high, hairline between rows, no zebra, no vertical lines.
- First column is the name with its tile, and is the link. Status and proof come next. Numbers and times right. One quiet "more" button last.
- **A selected row** uses `--ark-bg-selected`, and `--ark-bg-selected-hover` when hovered. A hovered row uses `--ark-bg-hover`, a pressed one `--ark-bg-active`. Text in rows is primary, secondary or a tone's text colour, never tertiary.
- **The fill is never the only sign of selection**, because it differs from the canvas by less than 1.3:1. A row chosen by its checkbox shows the checked box. The row whose inspector is open carries a bar at its leading edge, as wide as `--ark-line-focus` and in `--ark-accent-text`, which is checked at 4.5:1 on both selected grounds.
- Filters live in the page header as removable tokens and are part of the address, so a filtered list can be shared. A filter is stored as Ark's IDs and fixed values. Free text typed into a search field is not part of the address.
- **A column can be sorted only when the server sorts it**, or when the whole list is loaded. A header that cannot sort is not a button.
- Selection by checkbox column; bulk actions replace the filter bar while something is selected. **"Select all" selects the loaded rows and says so**: "50 selected, of the rows loaded". Acting on more than that is a job on the server, started with its own confirmation.
- Keyboard: arrows move, `Enter` opens, `Space` selects, `Esc` closes the inspector. Letters jump to a row, see [shortcuts](#16-accessibility-and-keyboard).
- Long lists are virtualized and paginated by cursor. The count is exact when cheap and "1,000+" when not, never a guess.
- A cell with no value shows nothing, or "Never" where never is information. No dash walls.
- A list says what it covers, never what it leaves out: "Covers the projects Web and Media." See [hidden from this person](#13-states).

### Foreign text

Every name, path, note, task message and log line that comes from a machine, a backup or another product goes through one component. No screen renders such a value any other way.

- Shown as text. Never as HTML, never as a link target, never as part of a command.
- Control characters and direction-changing characters are made visible as small marks. The value is isolated from the text around it, so it cannot reorder a sentence.
- Long values are shortened in the middle. The full value is one action away, as text that can be copied.
- It never goes into a toast, an alert title, a notification, the title of the browser tab or an address. The heading of a page may show a name, through this component.
- Lint forbids `dangerouslySetInnerHTML` everywhere, and forbids `<svg>` and `<path>` outside the icon registry, the proof glyphs, charts and the brand.

### Confirmation

**The server decides the level, never the browser.** Before any dialog opens, the server answers for the exact operation: `allowed`, `needs approval` or `refused`, each with reasons. The dialog is drawn from that answer.

- **Refused** shows the reason and no button: on hold in Ark, needed by a recovery plan, one of the copies that must stay, open anomaly, revocation not closed, unknown bucket owner, Ark's list and the repository differ, this machine does not allow it.
- **Needs approval** turns the button into "Request approval". The request is an object with an address, see [approvals](#approvals).
- **Allowed** shows the dialog of the row below.

**Phase 1 knows two of the three answers.** Until [G2][g2] is open the server never answers `needs approval`, because no action that needs a second person exists. There is no "for now without approval": every row below that names a second person is absent as a whole, with its button, until its gates are open.

Sign-in and second person come from [A2][a2] and [A3][a3] for the first four rows, and from the [rights of section 19](../security/threat-model.md#rights-from-section-19) for the rest. A typed name is asked by the threat model for overwriting, and by this design for the rest.

| Action | Sign-in | Typed | Second person, or the wait in single-owner mode | Ships |
| --- | --- | --- | --- | --- |
| Add, change, test or remove a storage; replace one of its credentials | Last hour | – | – | Phase 1 |
| Invite or remove a member; change a role, a team or what a role contains. Not where it takes rights from another administrator: that is the row "remove an administrator" below | Last hour | – | – | Phase 1 |
| Make or revoke a service account or an API key | Last hour | – | – | Phase 1 |
| Change a sign-in provider; change one's own sign-in methods | Last hour | – | – | Phase 1 |
| Browse, download, restore to a new place | Last hour | – | If the organization asks, from G2 | [G6][g6] |
| Restore onto an existing server or cluster under a new name | Last hour | – | A [review of what the backup would run](#recovery-wizard), confirmed by someone who may restore over that target, for this recovery point and this target | [G6][g6] + [G14][g14] |
| Restore over existing data | New, for this operation | Target | Optional, the default for production groups. **For a database or a namespace also the review of the row above**, because replacing runs the backup's code on a system that is in use | [G6][g6] + [G2][g2] |
| Delete recovery points | Last hour | Yes | Over the limit of the period. A point on hold, and every copy that must stay, is refused | [G7][g7] |
| **Give up** a machine, a repository or the last good copies of a resource | Last hour | Name | Always. Never done by retention | [G7][g7] + [G2][g2] |
| Remove a hold | Last hour | – | Always | [G7][g7] + [G2][g2] |
| Shorten retention in any of its [six forms](#policy-editor-and-retention-change), turn off a lock | Last hour | – | Always, then 72 hours before it takes effect | [G8][g8] + [G2][g2], a lock also [G9][g9] |
| Lengthen retention, place a hold | Last hour | – | – | [G3][g3] + [G4][g4], a hold [G7][g7] |
| Send a machine's backups to another repository, also as a new place for copies in a policy | Last hour | – | Always | [G3][g3] + [G2][g2] |
| The first delivery of the recovery password, once, to its named custodian | New | The password, typed back | –. Possible only while the organization has no repository | [G1][g1] |
| Show, export or renew a recovery password or a key afterwards | New | – | Always | [G2][g2] |
| Change approvers, contacts, waiting time or mode; remove an administrator; reset an approver's sign-in | New | – | Always, by the approvers as they were before the change | [G2][g2] |
| Create an unattended grant, except one for enrollment | Last hour | – | Always. Releasing contents and restoring to a new place both release contents | [G2][g2] + [G6][g6] |
| Create an unattended grant for the enrollment of listed machines | Last hour | – | – | [G2][g2] + [G3][g3] |
| Add a machine, make a new enrollment token | Last hour | – | – | [G3][g3] |
| Confirm a machine's fingerprint | Last hour | The fingerprint | – | [G3][g3] |
| Revoke a machine | Last hour | – | – | [G3][g3] |
| Change hooks | Last hour | – | – | [G12][g12] |
| End an anomaly, so that retention runs again | Last hour | – | – | [G8][g8] |
| Approve | New | – | Is the second person | [G2][g2] |

- The times are the threat model's proposed values. The interface shows the dates the server gives and never computes one.
- **Only a signed-in person** can do the four rows of Phase 1 and the rows from "Restore over existing data" down. No dialog offers them to a key or a service account. For Phase 1, [A3][a3] names what a key with every scope is still refused: making keys, changing members or roles, and adding, changing or testing a storage. The rest of the four rows follows from [A2][a2]: each asks for a sign-in from the last hour, which a key cannot have. The exceptions are the threat model's, behind G2 and G3: an installation tool may enroll the machines that its unattended grant lists, and report each one's fingerprint.
- **Removing a storage** is the one Phase 1 action with a dialog of its own, see [Storage](#storage). It deletes nothing, so it asks for no typed name.
- Ending an anomaly has no rule in the threat model. The sign-in from the last hour is this design's choice, because the action lets retention delete again.
- The danger button carries the exact verb and object: "Overwrite vm-104", never "Confirm" or "Yes". When the name fails the rule for typed names below, the button carries Ark's short ID and the name stands above it as foreign text. The dialog names the organization and the project in its header at every width.
- **What is typed.** The name of the target, when it has at most 40 characters and only plain letters, digits, `. - _` and space. For several recovery points of one resource it is the resource; for several resources it is the number of recovery points. The server compares what was typed. The browser's comparison only enables the button.
- **A name that cannot be typed.** For the rows where this design added the typed name, the dialog asks for Ark's short ID instead and shows the name as foreign text above the field. For overwriting, the threat model asks for the name itself. Whether the short ID may stand in there is an [open decision](#open-for-the-owner-or-the-authors-named) for its author. Until it is made, a target whose name cannot be typed is not replaced through Ark: the dialog says so and offers the restore to a new place.
- Plain changes that lose nothing, such as cancelling a queued job or acknowledging an alert, are one dialog with the verb as its button.
- There is no "Undo" for anything in the table.

### Sign-in over a page

**Ships** Phase 1, by [A2][a2], for "last hour". "New, for this operation" has no user before [G1][g1], [G2][g2] and [G6][g6].

One dialog serves every row above and every ended session.

- It opens over the page, keeps every entry behind it **except secrets**, and returns focus to the button that asked. It works the same when sign-in leaves the page for a provider and comes back: what was entered is there again, and every secret field is empty.
- "Last hour" opens it only when the last sign-in is older. The server decides that, on every route of the list in A2: a session that is 61 minutes old is refused there, and the refusal opens this dialog. "New" opens it every time, also minutes after the last one.
- When the session ends in the middle of a wizard, the dialog opens over the wizard. **If a different person signs in, everything entered is dropped** and the page loads again from the server.
- **A secret does not survive a sign-in.** Before this dialog opens, and before the page leaves for a provider, a secret on screen is cleared and a secret typed into a field is emptied. A secret that was [shown once](#shown-once) and cleared this way counts as shown and does not come back; the page says so.

### Shown once

**Ships** Phase 1, by [A5][a5], for the first five rows.

Ark shows a secret that it has made one time: in the successful answer that creates it, and only to the receiver that [A5][a5] names. That is the person it belongs to, or for a service-account key and an invitation link the signed-in person who issues it. No route returns it afterwards, also not to that person. One component does this for every such secret.

| Secret | Shown to | Ships |
| --- | --- | --- |
| An API key | The person it belongs to, who has just made it | Phase 1 · [A3][a3], [A5][a5] |
| The secret of an authenticator app, as a code to scan and as text | The owner of the account | Phase 1 · [A5][a5] |
| Recovery codes | The owner of the account | Phase 1 · [A5][a5] |
| The key of a service account | The authorized person who has just made it, with a sign-in from the last hour | Phase 1 · [A3][a3], [A5][a5] |
| An invitation link | The authorized person who has just issued it, with a sign-in from the last hour. Not the invited person, because Phase 1 sends no mail | Phase 1 · [A3][a3], [A5][a5] |
| An enrollment token | The administrator who made the machine, once G3 says how | [G3][g3], with a question |
| A recovery password | Its custodian, in their own session, by the stricter rules of the [recovery kit](#recovery-kit) | [G1][g1] |

- **Said before it appears:** "Ark shows this one time. It cannot be shown again." And what to do when it is lost: revoke it and make a new one. For a recovery password the remedy is harder, and its own screen says so.
- **One form.** Monospace on the sunken ground, with "Copy". No download and no print. Only the authenticator secret is also a code to scan.
- **It lives in the component's own memory** while it is on screen, and nowhere else: not in the address, browser storage, the query cache, a toast, a log or an error report. The answer that carries it is `private, no-store`.
- **It leaves by one button**, "I have stored it". `Esc` and a click outside ask once: "Close? This cannot be shown again." Closing clears it. So does a sign-in dialog, or leaving for a provider.
- **An answer that is lost on the way is not sent again.** The thing exists and its secret is gone: "This key was made, and Ark cannot show it. Revoke it and make a new one."
- **Afterwards the list shows a name and Ark's ID**, when it was made, by whom, its last use and its end. Never a part of the secret.

## 13. States

Every screen designs these six besides its normal state. The screen briefs give the specifics.

| State | Rule |
| --- | --- |
| **Loading** | The real layout as a skeleton: header, column titles and filters are present at once, rows are grey bars of realistic width. No full-page spinner. If nothing arrives in 10 s, the skeleton gains the line "Still loading" and a retry |
| **Empty** | Says what would be here, why it is empty, and gives the one action that fills it. A filter that matches nothing is a different state: "No results for these filters", with "Clear filters". No illustrations larger than a 56 px tile. **Empty is shown only when the server says the list is complete.** Otherwise it is "Not visible", below |
| **Failure** | A cause in plain words from Ark's error code, what it affects, what to do, and the request ID in monospace with a copy button. Keeps everything that did load. Never a bare "Something went wrong", and never the raw message of a program, which is not shown anywhere |
| **Partial success** | States the numbers first: "412 of 420 items restored". Lists what failed, with the reason for each. The names in that list need the right to release contents, the numbers do not. Uses the caution tone, never success. **Retrying the failed items is a new operation**, with its own check of rights and its own confirmation, and it is offered only under the rule for Unknown below. A second form has nothing to retry: "420 of 420 files restored · owners not set", when everything arrived and something was left out by rule, see [not in this backup](#not-in-this-backup) |
| **No permission** | Only when the server answers `403`: names the missing right and who can grant it. Actions the person may not take are hidden if they could never have them, and disabled with a reason if a role change would grant them |
| **Not found** | When the server answers `404`: "This does not exist, or you do not have access to it." It never says which, and offers the way back to the list |

More states that many screens share. Phase 1 uses five of them: Stale, Disconnected, Read-only, Stopped for a storage, and Unknown for a storage test. Phase 1 has no event stream, so Disconnected there means that the page asked again and got no answer. Not visible arrives with the first integration, and Hidden from this person with the first thing that belongs to a project.

| State | Rule |
| --- | --- |
| **Not visible** | The product hides something from Ark's own credential. PVE and PBS answer with an empty list when a token may not look. The API says for each list whether it is complete, limited or unknown, and the interface shows a limited one in words: "Ark cannot see backups in this storage with read-only access." It has its own count, is never part of "No backup", and never shows as zero. The same holds for tasks, jobs, remotes and sync jobs. On a shared PBS, capacity and jobs say "Not available on a shared server" |
| **Hidden from this person** | Things the person may not see leave no trace: no "41 of 58", no "3 of 5 projects", no row with a withheld name. A page names what it covers instead: "Covers the projects Web and Media." |
| **Stale** | Data older than its refresh interval shows "Updated 4 min ago" in caution text and a refresh control. The values stay visible |
| **Disconnected** | A banner: "Connection lost · Last report 02:14 UTC", with the real time of the last report. Live values freeze, lose their animation and carry that time. It says nothing about what the server or the machine is doing now. It reconnects by itself |
| **Unknown** | A job whose runner stopped reporting is "Outcome unknown", in the caution tone. It is never shown as running, and never as failed until that is known. A report that arrives late is shown with its time; whether it changes the outcome is the server's decision, and a report for an attempt that was already replaced is history only. **No retry is offered until the server reports two findings:** the program has ended or the storage has refused its credential, and Ark has looked at the real state of the repository, the product or the target. A comparison alone does not free the place. Until both are true the place stays reserved, and jobs that wait for it [say so](#why-a-job-waits). **In Phase 1 the one work of this kind is the storage test** ([A4][a4]): when the server stopped between its intent and its result, the test reads "Outcome unknown", nothing repeats it by itself, and the page names the test object that may be left. "Test again" is a person's action and uses a new name |
| **Read-only** | During maintenance or a degraded database, write actions are disabled with one banner that says why and until when, if known |
| **Stopped** | A storage, integration or machine that Ark has stopped using because a fingerprint, a right or a bucket owner changed, or an identity was used twice. Caution tone, the reason, and who has to decide |

### Connection errors

Every screen that asks for an address follows this, and none words it differently.

- **One message for every failed connection**, whatever the cause: "Ark could not connect to this address", with the request ID. It does not say whether the name is unknown, the address forbidden, the port closed, the certificate wrong, the credential refused, the version too old, a bucket or database missing, or the product another one. The cause is in the server log under that ID. The interface shows the message when the server answers and adds no timing of its own, so causes cannot be told apart by how fast they appear.
- It holds for every address in Ark. In Phase 1 these are two kinds, by [A8][a8]: storages and sign-in providers. PBS, PVE, Kubernetes, databases, webhooks, ntfy and Gotify follow with their gates and keep the same message.
- **A refusal by the operator's record is not a connection error.** It has one text of its own, for [buckets](#storage-setup) and, from Phase 3, for [servers](#backup-source-connection-wizard), and it is shown before any request is sent.
- **A fingerprint is not an error.** For an address in the operator's record, Ark shows the fingerprint that the product presents, because a person has to compare it, and it names a fingerprint that changed.
- **A line of a test is not a connection error.** The [storage test](#storage-setup) of Phase 1 is a fixed list of steps, and each step shows what the storage did with Ark's own test object: it did it, or it refused. That is the whole point of the test, and [A7][a7] itself tells a refusal by the storage from a missing answer. A step that got no answer shows the one message above and nothing more precise. Later tests list abilities and rights the same way, as threats 4 and 18 ask: "Right missing: Datastore.Audit".
- **What a line may say when the storage answers with an error** is not settled. [A5][a5] keeps a code from a fixed list and throws the storage's text away, and A8 gives the tenant one general error. Until the threat model says which codes a tenant may see, a step has three outcomes and no fourth: done, refused by the storage, no answer. See [section 20](#decided-waiting-for-the-threat-model).
- **Tests are limited.** In Phase 1 one test runs at a time for a storage, and each organization has a number of them in an hour. At the limit: "Too many storage tests. The next one can run at 14:05.", with the time the server gives.
- A split that names more causes is decided and waits for its text in the threat model, see [section 20](#decided-waiting-for-the-threat-model). Until that text exists, nothing above changes.

### Not in this backup

**Ships** [G3][g3] + [G4][g4], with the first file backup. The restore lines [G6][g6].

A file backup leaves some things out by rule, and a restore can leave metadata out. Nobody can switch these rules off, so the interface says them wherever a person could believe otherwise: in the wizard before the first backup, on the resource, on every recovery point, and in the restore preview and report. Someone who selects `/` must not believe that their PostgreSQL is in the backup.

| Left out | Words | Where |
| --- | --- | --- |
| Data directories of running databases | "Data of PostgreSQL 16: a copy of files that change while they are read is no backup. Back it up as a database.", with that action | Wizard, resource, recovery point |
| A database that Ark does not recognize | The wizard asks: "Does another database run on this machine?" A yes asks where its data lies, leaves that directory out like the others, and offers "Back it up as a database" | Wizard, and the resource's settings |
| The agent's key, certificate, state and local policy, and `/etc/ark` | "Ark's own files on this machine. After a full restore the machine enrolls again." | Wizard, resource, recovery point |
| Extended attributes of the kind `trusted.*` | "Attributes of the kind `trusted.*` are not included. Ark cannot read them and cannot name the files that have them." | Once on every file backup: wizard, resource, recovery point |
| Owners, ACLs and capabilities on a restore, unless root on the target allowed them | Before the start: "Owners and permissions will not be set. This machine does not allow it." Afterwards: "420 of 420 files restored · owners not set" | Restore preview, report |

- **Everyone who may see the resource sees the kind** of each thing left out, and how many. **A path needs the right to release contents.**
- The block on a recovery point shows what the agent reported for that backup, not a general list. Before a backup has run, the wizard shows what the rules will leave out for the services Ark found.
- It is never worded as a failure and has no "Retry", because nothing failed. A restore that left metadata out is still Partial, in caution: the target is not equal to the recovery point.
- A database whose directory was left out is a resource of its own, with "No backup" until it has a job of its own. The file backup never counts for it.

<a id="the-proof-ladder"></a>

## Proof of a recovery point

[`packages/brand/proof/proof-states.png`](../../packages/brand/proof/proof-states.png)

**Ships** [G3][g3] + [G4][g4] for "Reported" and "Created". [G5][g5] for "Integrity verified", "Restore tested", the fill and the tick, for each version of restic on its own. Phase 1 has no recovery point, so it shows no glyph and none of these words, see [words that Phase 1 does not use](#words-that-phase-1-does-not-use).

This is the most important piece of the system. It answers "has anyone proven this can be restored?" for one recovery point. Revision 1 drew it as a ladder of levels. Evidence is not a ladder: a restore test can pass on a point whose data was never read in full, and a full read can pass after a restore test has failed without clearing that failure. So there are three facts, and a drawing that keeps two of them apart.

### Three facts

| Fact | True when | Shown with |
| --- | --- | --- |
| **Created** | A worker found the recovery point in the repository. What a machine says about its own backup is "Reported" until then | Date, the worker's job |
| **Integrity verified** | A worker that did not make the backup read all of its data back, in a check that began after the point existed, without errors | Date, method, how much was read, job. A check covers the recovery points it found when it began, never one that arrived later |
| **Restore tested** | An Ark worker restored it **as a restore test** and compared the contents, and everything that was expected was equal. For guests and databases the service also started and answered | Date, the tested scope, job. The scope is what the test restored and compared: the whole recovery point, or a named part of it |

- **A restore for use never counts.** A person's successful restore leaves the point "restored" in its history, not "restore tested".
- **Only a verifier counts**: a worker job that Ark ordered, with the reader identity, that did not make the backup. What a machine reports about itself never raises a fact.
- **Lesser checks are text.** A structure check or a sample check that passed is a line in the history ("Structure checked 02:10") and changes nothing above.
- **Other products are quoted, with their name.** "Checked by PBS, 12 Dec", or "Checked by PBS without key" for encrypted data, where PBS can compare only a CRC-32 and keeps saying `ok` after data was lost. The point stays Created.
- **Where only the machine has the password**, Ark has no verifier, and the point says "Not verified by Ark".
- **A failed check ends both words**, Integrity verified and Restore tested, at whatever level it failed: structure, sample, all data or a restore test. For a repository it counts for every recovery point in it, for PBS only for the snapshots it names, for a restore test for the point that was tested. Integrity verified comes back only with a full read that passed **after** the failure, Restore tested only with a restore test that passed after it.
- **A check that stopped before its end is not a sample.** A sample is a check that was ordered as one. A full read that broke off has no result: its job is Failed or Outcome unknown, the page says how far it read, and nothing is shown as passed.
- **A prune ends both words for the whole repository** until all data was read again, because it writes data anew. The points then read "Created", with the reason: "Checks from before the maintenance of 20 Dec no longer count."
- **The interface cannot set a fact.** The server calculates all three from checks and stores none of them. The interface displays the result. There is no control that marks something verified.

### The drawing

One arch, with two independent features. **The fill says all data was read back. The tick says a restore test passed.**

| Evidence | Drawing | Words | Tone |
| --- | --- | --- | --- |
| Nothing exists | Dashed outline | **No backup** | Neutral |
| Only a machine's report, which no worker has found yet | Dashed outline | **Reported by the machine** | Neutral |
| Created, nothing else | Hollow arch | **Created** | Neutral |
| Created, another product's check | Hollow arch | **Created · Checked by PBS, 12 Dec** | Neutral |
| Integrity verified, no restore test | Outline with a filled core | **Integrity verified · Restore untested** | Success |
| Restore tested, and no full read is on record | Outline with a tick | **Restore tested · No full-read result**. When the test covered a part: "Restore tested, in part" | Success |
| Both | Solid arch with a tick cut out | **Integrity verified · Restore tested** | Success |
| A fact older than its own interval in the policy | Same shape, drawn in `text-secondary` | Each fact has its own age and its own words. A full read: **Last verified 40 d ago · overdue**. A restore test: **Last restore test passed 40 d ago · overdue**. Both shown: "Integrity verified 3 d ago · last restore test passed 40 d ago, overdue" | Neutral, the word "overdue" in caution |
| After a prune, before all data was read again | Hollow arch | **Created · Earlier checks ended by maintenance, 20 Dec** | Neutral |
| The newest check failed, at any level below a restore test | Outline with a cross | **Integrity check failed**, with the level. Earlier passes of both kinds no longer count and are dated lines in the history | Danger |
| The newest restore test failed | Outline with a cross | **Restore test failed**, with its date. Earlier passes of both kinds no longer count. A full read that passed after the failure stands beside it: "Restore test failed 27 Dec · Integrity verified 28 Dec" | Danger |
| Ark's list has it and the repository does not | Outline with a cross | **Missing** | Danger |

Rules:

1. **The words are always there.** In a row the glyph and its words share a cell. The glyph stands alone only on the timeline, and there the selected point shows its words below the axis. A lone glyph has an accessible name with the words and the dates.
2. **Created is neutral, never green.** A backup that only exists has proven nothing.
3. **The tick inside the proof arch means a passed restore test and nothing else**, anywhere in the product. The check circle `succeeded` of a job and the tick of a checkbox are [separate signs](icons.md#status). Neither is ever drawn inside an arch or used for a recovery point.
4. **Each failure has its own words**: Integrity check failed, Restore test failed, Missing. None of them is called "verification failed".
5. **A failure leads.** Any failed check ends both words. What passed before it is history, shown with its date and never as a present claim. What passed after it counts again for its own fact only: a later full read gives Integrity verified back and leaves "Restore test failed" standing until a restore test passes.
6. **Old proof is not green.** Each fact has its own interval in the policy and its own age. The glyph is green only while every fact it draws is inside its interval. Otherwise the shape stays, because the fact stays true, and the colour goes. The words say which fact is overdue, and a restore test is never called a verification.
7. **Point time and check time are separate**, in every place that shows both.
8. **The inspector and the restore preview always list the three facts as three lines**, each with its date, method, scope and job, also when a line says "Never". The row's cell is the summary of those lines, never more than them.
9. **A partial recovery point** carries "Partial" in caution before its words, also when it was verified or restore tested. It can never be restore tested for the parts it lacks, and it is never shown or counted as a complete point.
10. **The scope travels with the claim.** A restore test that covered a part reads "Restore tested, in part" in the row. The inspector names the part, as foreign text, and with the right to release contents where it is a path. The recovery wizard says when the chosen parts lie outside what was tested.
11. **The Ark mark is never used as a proof or status sign.**

### For a resource

- **A resource is shown and counted by its newest recovery point, whatever its state.** When today's backup was partial, the resource leads with "Partial, 2 h ago". A machine's report that no worker has found yet is not a point: it stands above the newest real point as "Reported by the machine 10 min ago".
- **An older point never lends its evidence to a newer one.** When an older complete point has stronger evidence, it stands beside the newest with its own date: "Partial 2 h ago · last complete point 1 d ago, restore tested". An old proof does not vouch for a new backup.
- **Freshness is measured from the last complete point**, the last success, never from a partial or a reported one.
- **Counts take each resource in scope once, in exactly one group**, by its newest point and in this order: failed or missing, partial, overdue, both facts, restore tested only, integrity verified only, created only. A resource without a point is "No backup", "Reported only" or "Not visible". A resource whose last job has an unknown outcome is counted by the newest point Ark knows, and its row carries "Last job: outcome unknown". A partial point is never in a green group. Each count links to exactly the rows it counted, and every group is a value of the proof filter.
- **Nothing failed, missing or partial is ever preselected as the proven choice.** With an open anomaly or a revocation that is not closed, the [recovery wizard](#recovery-wizard) preselects the last complete point from before it or nothing at all, marks later points "After the anomaly of 12 Dec", and offers only new places.

The glyphs are Ark's own drawings on a 24-unit grid with a 1.5 stroke, the same in every build. Their one source is [`packages/brand/icons/proof`](../../packages/brand/icons/proof): the proof sheet and the web package both read those files.

## 14. Status language

One word per state, the same everywhere. A word ships with its object: Phase 1 has the words marked so in [other objects](#other-objects), and no job, approval, hold or lock.

### Jobs

**Ships** [G4][g4]. Phase 1 starts no program and has no job. Its one piece of running work, the storage test, shows its steps in place and has the outcomes of [storage setup](#storage-setup).

| State | Word | Tone | Icon |
| --- | --- | --- | --- |
| `planned` | Scheduled | Neutral | `queued` |
| `queued` | Queued, with [what it waits for](#why-a-job-waits) | Neutral | `queued` |
| `running` | Running | Info | Progress ring |
| `succeeded` | Succeeded | Success | `succeeded` |
| `partial` | Partial, with "n of m". A Proxmox task that ended with warnings is Partial with "Finished with warnings" | Caution | `at-risk` |
| `failed` | Failed | Danger | `failed` |
| `cancelled` | Cancelled | Neutral | `skipped` |
| `expired` | Missed for a backup. "Not started in time, nothing was changed" for a restore | Caution | `at-risk` |
| `unknown` | Outcome unknown | Caution | `at-risk` |

<a id="why-a-job-waits"></a>

**Why a job waits.** A queued job names its reason and the thing it waits for, with a link to it. Some reasons last until a person acts, so they also appear where that person looks.

| Reason | Words | Also shown |
| --- | --- | --- |
| No worker is free | "Waiting for a free worker" | – |
| An approval | "Waiting for approval" | Approvals |
| The place is reserved, because the outcome of an earlier job is unknown | "Waiting: the outcome of an earlier job is not known", with a link to that job and its "Check again" | Needs attention |
| Maintenance has the repository alone | "Waiting for maintenance, since 02:10". Not a missed backup while it waits | The repository, tab Maintenance |
| The organization has no worker of its own and may not use the shared ones | "No worker may run this. Ask the operator of this Ark." | Administration, Organizations and Workers. Not the storage test of Phase 1: the server runs that itself, through its one client |
| The worker or the machine cannot isolate programs, so it runs no job at all | "Runs no jobs: isolation is missing", with what is missing | Administration, Workers; the machine page; Health |

### Approval states

**Ships** [G2][g2].

| State | Word | Tone |
| --- | --- | --- |
| Asked | Waiting for approval | Info |
| Single-owner, the contact could not be told | Not started, the contact could not be reached | Caution |
| Single-owner wait | Waiting until 1 Jan, 14:00 | Info |
| Approved, not used | Approved, use before 2 Jan, 14:00 | Info |
| Single-owner wait over, not used | Ready, use before 2 Jan, 14:00. Nobody approved, so it is not called approved | Info |
| Planned change in its wait | Takes effect 4 Jan, 14:00 | Info |
| Planned change stopped by its second check | Did not happen, with what differed | Caution |
| Planned change not carried out in its time | Lapsed | Caution |
| Used | Used | Neutral |
| Refused by a person | Refused | Neutral |
| Cancelled | Cancelled | Neutral |
| Not used in time | Expired | Caution |
| Something it names has changed | Stopped, needs a new approval | Caution |

### Other objects

| Object | States and words | Ships |
| --- | --- | --- |
| Storage, in Phase 1 | **Not tested** (neutral) · **Tested 29 Dec, 14:02** (neutral, with the date) · **Test failed** (danger, with the step) · **Test outcome unknown** (caution) · **Stopped** (caution: "Ark has stopped every request to this bucket until the operator decides") · Removed (history only) | Phase 1 |
| Credential of the storage, in Phase 1 | Not tested · Current, with its age · Previous, after a replacement · Test failed (danger) · Ends 14 Mar · Expired (danger) | Phase 1 |
| Member | Active · Invited, link ends 14 Jan · Invitation ended (muted) | Phase 1 |
| API key | Active, with its last use · Ends 14 Mar · Expired (muted) · Revoked (muted) | Phase 1 |
| Audit result | Allowed · Refused · Failed · Unknown, for work whose result never arrived | Phase 1 |
| Storage, later | Ready · Unreachable (danger), in place of "Tested" once Ark uses the storage | [G1][g1] |
| Repository | Ready · Creating (info) · Unreachable (danger) · Damaged (danger, with the failed check) · Retired (muted, still holds data) · Removed (history only) | [G1][g1], Damaged [G5][g5] |
| Recovery kit | Not accepted, with what is missing (danger, no repository can be created) · Accepted | [G1][g1] |
| Recovery kit, how far it was tried | 2 of 5 repositories tried without Ark (caution) · Proven · Proven, oldest proof overdue (caution, after a year) · Never tested without Ark (caution) | [G10][g10] |
| Resource | Protected (neutral text, the proof carries the meaning) · No backup (caution) · Not visible (neutral, with the reason) · Ignored (neutral, muted) · Gone (neutral, muted, struck from counts) | [G3][g3] |
| Recovery point | Reported · Created · Missing (danger) | [G3][g3] + [G4][g4] |
| Recovery point, while it goes | Being removed (neutral, no actions) · Removed (history only) | [G7][g7] |
| A machine's access to the storage | Through the gateway · Direct, ends 14 Mar · **Can still write until 14 Mar** (caution, after a revocation or a stop, until one of the next two is true) · Refused by the storage on 3 Mar (a copy of the old credential was tried and failed) · Ended by its date on 14 Mar (nobody saw the storage refuse it) | [G3][g3] |
| Machine | Waiting for installation · Compare fingerprint (info, needs a person) · Online · Offline since… (caution after one missed interval, danger after the policy's limit) · Runs no jobs: isolation is missing (caution) · Stopped, identity used twice (danger) · Revoking, 2 of 5 (caution) · Closed (muted) | [G3][g3] |
| Worker | Ready · Runs no jobs: isolation is missing (caution, with what is missing) · Offline since… | [G4][g4] |
| Integration | Ready · Not tested (neutral) · Limited (caution, with the missing right named) · Unreachable (danger) · Stopped (caution, with what changed) | Phase 3 · [G11][g11] |
| Alert | Notice (info) · Warning (caution) · Critical (danger). Acknowledged is a mark on an open alert, not an end | [G3][g3] + [G4][g4] |

**A storage in Phase 1 is "Tested", never "Ready".** Nothing uses it yet, and a passed test says what two credentials did with one test object, no more. The date is part of the state, because a test is a moment and not a condition. Ark sends a storage no request between two tests, so Phase 1 has no "Unreachable": a test that got no answer is "Test failed", with the one message of [connection errors](#connection-errors).

"Tested", "Current", "Active", and later "Ready", "Online" and "Protected", are the normal case and are written in the secondary text colour without an icon. A table where everything is fine is quiet, and the rows that need someone stand out without competition.

**A machine is never just "revoked".** Revoking has five steps and the machine's page shows each with its state, including "Can still write until 14 Mar".

### Holds and locks

**Ships** a hold with [G7][g7], because before deletion exists there is nothing for a hold to stop. Locks and the word "immutable" with [G9][g9], for each provider and version on its own. The missing right is Phase 1.

A hold stops only Ark. An object lock stops the storage. A missing right stops this person. Three meanings, three drawings, three sets of words.

| Meaning | Icon | Words |
| --- | --- | --- |
| A hold in Ark | `hold` | "On hold in Ark", with the reason and the owner. Never the lock, never "immutable", never "protected" on its own |
| A missing right | `denied`, or no icon | "Needs the right to …" |
| An object lock at the storage | `locked` | One of the four lines below, and nothing stronger |

| Evidence for the object versions a recovery point needs | Words |
| --- | --- |
| One complete list of the repository's object versions that is newer than the recovery point and newer than the last prune, stored outside Ark and read back from there; every version in it read and in compliance mode; and the provider passed every one of Ark's tests | "Immutable until 14 Jan", the earliest end among them |
| Only some versions read | "Locks checked for 200 of 48,311 objects" |
| Governance mode | "Locked, can be bypassed by accounts with the right to do so" |
| Anything else: a lock test that passed, a default retention on the bucket, a provider that has not passed | No claim |

- **No provider has passed today.** Until one has, the word "immutable" appears nowhere in Ark, for any recovery point.
- **The list comes first.** The claim rests on the server's one complete, current list of versions, published outside Ark and read back, before the first claim and again after every prune. Locked versions and a tested provider are not enough without it. So a recovery point that has just arrived has no claim yet, and an installation without a checkpoint outside Ark has none at all: "No lock claim: no checkpoint outside Ark is configured."
- One gap ends the claim: an object that is missing, unread, unlocked or ends earlier takes the word away.
- **Maintenance suspends the claim.** From the start of a prune until a new complete list of the repository's objects has been stored outside Ark and read back, no recovery point of that repository carries the word. The row then says "Lock evidence is being renewed after maintenance". When extending a lock fails, the claim keeps its old date and ends with it.
- The lock test of a storage is described as what it is: "This shows that locks work here. It makes no recovery point immutable."
- Locked versions that prune has dropped still cost space until their lock ends. That number is shown as its own line, "Held by locks", never as free space.

## 15. Data visualization

1. **A chart must answer a question the page asks.** If a sentence or one number answers it, use the sentence or the number.
2. **Every chart has a headline that states the finding**, and a table view of the same data.
3. **Three encodings, never mixed:**
   - Outcome uses the status tones, plus form: failed marks are hatched or notched.
   - Categories use `series-1` to `series-5` and `series-other`.
   - Proof uses the glyphs' fills, and neutral ink for anything overdue.
4. **No status hue for a category, no series hue for a status.**
5. Bars start at zero. Time runs left to right. Axes carry units. Gridlines are hairlines in `border-subtle`. No 3D, no pie with more than three parts, no dual axes.
6. Labels sit on or beside the marks. A legend is used only when direct labelling would collide.
7. Hover and keyboard focus show exact values in a tooltip; arrow keys walk the points.
8. **Too little data is said, not drawn.** Under three points there is a number and "Not enough history yet", never an invented line.
9. Charts do not animate when data refreshes. The live transfer rate is the one exception.

| Question | Form | Needs |
| --- | --- | --- |
| How fresh is each resource against its goal? | **Freshness strip**: one row per resource, a bar from the newest **complete** recovery point to now on a shared time scale, with a tick at the RPO. Past the tick the bar turns caution, with the overrun in text. A newer partial point is named beside the bar and does not shorten it. Sorted worst first | [G3][g3] + [G4][g4] |
| How proven is the estate? | **Proof bar**: one segmented bar, one resource counted once by its newest point, in the groups and the order of [proof for a resource](#for-a-resource): failed or missing, partial, overdue, both, restore tested only, integrity verified only, created only, reported only, no backup, not visible. Each with its glyph, its count and a link to exactly those rows | [G5][g5]. A stored proof value with an index, recalculated from the checks. The evidence view stays the truth |
| How did this policy run lately? | **Run strip**: one cell per run, oldest left. **Each outcome has a form of its own, so the strip reads without colour.** Succeeded: a full-height solid cell in neutral ink. Partial: a half-height solid cell in caution. Failed: a short hatched cell in danger. Missed: an empty cell with a continuous outline. Unknown: an empty cell with a dashed outline in caution. The accessible label of each cell and its row in the table view name the outcome in words, with the time of the run | [G4][g4] |
| How full is this storage? | **Capacity bar**: used, then held by locks, on a track to the limit, or "No limit reported" when the storage gives none | [G1][g1]. Not Phase 1: the storage test lists no bucket, so Ark knows no usage before it keeps repositories there. "Held by locks" needs [G9][g9]. "Full in about 47 days" needs a daily history and stays off until it exists |
| How is storage growing? | **Area chart**, 30 or 90 days, stacked by repository up to five and Other | [G1][g1], and a daily storage history. Off until it exists |
| What is this transfer doing? | **Rate sparkline**, drawn from the moment the page opened. Before three values: "Measuring" | [G4][g4] |
| What recovery points exist over time? | **Timeline**, see the screen brief | [G3][g3] + [G4][g4]. Groups from the server |

RPO violations, failed jobs and missing backups are lists, not charts. A person has to act on each one.

**Phase 1 has no chart.** Nothing in it is measured over time or counted across objects, and rule 8 forbids drawing what was not measured.

## 16. Accessibility and keyboard

- WCAG 2.2 AA. Text 4.5:1, marks and control edges 3:1. The token build checks row text and `border-control` on every plain, hovered, pressed and selected ground, compares the ratios before rounding, and writes nothing when a pair fails. Other marks are checked on the four plain grounds.
- Focus is a ring `--ark-line-focus` wide in `--ark-focus`, `--ark-line-focus-offset` away from the element, always visible for keyboard use.
- Everything works by keyboard. Order follows the reading order. Dialogs trap focus and return it.
- Pointer targets are at least `--ark-target-min`: 24 px with a mouse, 44 px on touch.
- Status and proof have text. Icons without a label have an accessible name. Live changes (job finished, connection lost) are announced politely; failures of the person's own action are announced assertively.
- No information by hover alone. Tooltips repeat, never replace.
- Zoom to 200 percent and 320 px width without loss of function.
- Shortcuts: `Ctrl/⌘ K` palette, `G` then a letter to go (`G O` overview, `G B` backups, `G R` recovery), `/` focus filter, `?` the shortcut list.
- **Letters do nothing while focus is inside a table, tree or list.** React Aria uses letters there to jump to a row, and that cannot be turned off. So there is no `R` for restore on a selected recovery point: the row's menu offers "Restore", and `Enter` opens the point. Single-key shortcuts are also off while a field has focus, and can be turned off entirely.

## 17. Screens

Each brief gives the place, when it ships, the job of the screen, what it needs before it can be built, its layout and its states. **Ships** names the phase and the rules of the [baseline](#phases-and-gates) that cover the screen, or the gates that must be open before anything of it is built. A brief behind a gate is kept as the direction, and is checked again by the review of the phase that builds it. The phases are those of the [roadmap](../architecture/overview.md#phases). **Not found** and **Hidden from this person** are the same on every screen and are defined once in [section 13](#13-states); a brief lists them only where the screen adds something. A part whose need is not met is left out of the screen, not shown empty.

### Sign-in and own account

**Place** `/sign-in`, `/invite#{token}`, `/account`. **Ships** Phase 1, by [A2][a2] and [A5][a5]. Accounts, sessions, passkeys, authenticator apps, recovery codes and sign-in providers come from Parcel with its limits and its tests. This brief says how they look in Ark. **Job** let the right person in quickly, and tell a wrong one nothing. **Needs** the baseline.

Sign-in is a stage: the mark, one column, one step at a time.

1. **Who.** Address and password, a passkey, or one button for each sign-in provider the operator has set up.
2. **Second step**, when the account has one: a code from the authenticator app, a passkey, or a recovery code. Each code works once.

- **One answer for every failure**: "This address and password do not match." It never says whether the account exists. After too many attempts: "Too many attempts. Try again at 14:05.", with the time the server gives.
- **A provider's statement gives no right by itself.** Someone who arrives from a provider without an account or an invitation reads "No account in this Ark belongs to this sign-in. Ask for an invitation."
- **Plain HTTP** has no form and no field, see [first-launch onboarding](#first-launch-onboarding).
- **An invitation** opens `/invite#{token}`. The page names the organization and the role, both as [foreign text](#foreign-text), and asks the person to sign in, or to make the account for the invited address. A link that is used, ended, revoked, or whose sender may no longer invite reads "This invitation no longer works" and nothing else.

**Own account** is one page, three sections divided by hairlines.

| Section | Content |
| --- | --- |
| **Profile** | Name, address, theme, density |
| **Sign-in methods** | Password with the date it was set, passkeys by name with their last use, the authenticator app, recovery codes as "6 of 10 left", connected providers. Adding an authenticator app and making recovery codes show their secret [once](#shown-once). Every change here asks for a sign-in from the last hour and says before it is saved: "This ends your other sessions." |
| **Sessions** | This session and the others: the browser as it named itself, as foreign text, the address and the last activity. "Sign out" ends a session on the server. "Sign out everywhere else" ends the rest |

| State | |
| --- | --- |
| Loading | The stage shows the mark and the form at once. A sent form keeps its width and shows a spinner in its button |
| Empty | Own account with a password only: the section names what is missing, "No second step. Add a passkey or an authenticator app." |
| Failure | The one answer above. When the server cannot be reached: "Ark cannot be reached", with retry |
| Partial | A first step that passed while the second is missing: the stage stays on the second step and opens no session |
| No permission | Signed in with an ordinary account and a member of no organization: "No organization has you as a member. Ask for an invitation.", with "Sign out". An instance administrator without an organization does not see this. They go on at ["Create organization"](#first-launch-onboarding) |

### Overview

**Place** `/o/{org}/overview`. **Ships** Phase 1 in a reduced form, by [A7][a7] and [A9][a9]: the section Needs attention, for storages and their credentials. Every other section waits for its gate, as the table says. **Job** show what needs a person, then, from G5, whether the estate is protected and proven. **Needs** in Phase 1 the list of storages. Later the stored proof value and the visibility of each list.

Two columns from 1280 px, one below. Sections are divided by hairlines, no card grid. Order is by urgency.

| Section | Content | Ships |
| --- | --- | --- |
| **Needs attention** | One table of things to act on, worst first. Each row: what, since when, one action. **In Phase 1:** no storage yet; a storage that is not tested, whose test failed or whose test has an unknown outcome; a storage that Ark has stopped; a credential that ends soon or has ended. **Joining with their gates:** the recovery kit when it is not accepted (G1) or its proof is overdue (G10); failed and missed jobs, jobs with an unknown outcome, jobs that wait for a person (G4); RPO violations, resources with no backup, missing recovery points, machines that wait for a fingerprint, are stopped or run no jobs, revocations that are not closed (G3); open anomalies (Phase 5); approvals waiting for me and "Protected actions are stopped", with who is awaited (G2) | Phase 1 |
| **Protection** | One sentence and one segmented bar: "214 resources: 196 with a recovery point, 12 with no backup, 2 not visible, 4 ignored." Each part links to its rows. "Not visible" is never added to another part | [G3][g3] + [G4][g4] |
| **Proof** | The proof bar of section 15 | [G5][g5] |
| **Freshness** | Freshness strip of the ten worst resources, measured from the last complete recovery point, with its time | [G3][g3] + [G4][g4] |
| **Running now** | Live rows: job, resource, progress or phase, rate | [G4][g4] |
| **Next 24 hours** | Scheduled runs as a time-ordered list, grouped by hour, in the viewer's time | [G3][g3] + [G4][g4] |
| **Storage** | A capacity bar per storage. The growth chart only when a daily history exists | [G1][g1] |

**The Phase 1 page** is that one table and one sentence under it: "This Ark makes no backups yet. This release registers and tests storage." It has one column, no chart, no bar and no number that Ark did not measure. The sentence stays until the release that opens G3 and G4 replaces it with the sections above.

No counters without a consequence: no "total jobs run", no "data protected all time".

| State | |
| --- | --- |
| Loading | Section titles at once, skeleton rows; sections fill independently |
| Empty | A new organization: the page is the list of what is missing, with its state. In Phase 1 that is one row, "Add a storage". Later releases add "Accept the recovery kit" (G1), "Connect a source" and "Assign a policy" (G3). With nothing needing attention, the section says "Nothing needs you right now" and when that was last evaluated |
| Failure | A section that cannot load says so in place, with retry and the request ID. The others stay |
| Partial | A section whose list is limited says what Ark cannot see, in words, beside its numbers |
| No permission | Sections whose data needs a missing right are not shown. From G3 the page names what it covers: "Covers the projects Web and Media." If no section remains, it names the role that includes the overview |

### Infrastructure health

**Place** Overview, tab Health. **Ships** [G3][g3] + [G4][g4]. In Phase 1 the overview has no tabs: the one thing that could be unhealthy is a storage, and it is a row of Needs attention. **Job** is the machinery that makes backups healthy? **Needs** machines, workers and jobs.

One table per kind, in this order: storages and repositories (reachable, last test, capacity, credential state), machines (state, last report, version, clock offset, and "Runs no jobs: isolation is missing" where it applies), integrations (state, rights found), and waiting work (what waits, since when, and for what, by the reasons of [section 14](#why-a-job-waits)). Rows in a normal state are quiet; the header of each table carries the count that is not normal. Workers and the database belong to the instance: here they appear only as "Ark is degraded", with a link for administrators.

| State | |
| --- | --- |
| Loading | Four table skeletons |
| Empty | "Nothing connected yet", with the same list as the overview |
| Failure | Per table. If health itself cannot be read, a banner says the values are the last known ones and from when |
| Partial | A kind where some members do not report: "8 of 9 machines reporting", counted over the machines this person may see |
| No permission | Tables of kinds the person may not read are left out |

### First-launch onboarding

**Place** `/setup`. Step 1 is public and exists only while the instance has no administrator. The steps after it need a session of an instance administrator. **Ships** Phase 1 with five steps, by [A2][a2], [A5][a5], [A6][a6] and [A7][a7]. Three more steps join the same stage later, each behind its gate. **Job** from an empty instance to an administrator, an organization and one tested storage, and one honest sentence about what this Ark cannot do yet. **Needs** the baseline, and the setup secret that the operator has made and given to the server. Ark makes no setup secret and no setup link. Revision 3 followed Parcel here, which makes one and logs it, and [A2][a2] forbids both.

A stage: one centred column, the Ark mark travelling from step to step, one large arch as the only decoration.

**The five steps of Phase 1**

1. **Administrator.** First the **setup secret**, in a write-only field, under one sentence: "The operator of this server made a setup secret and gave it to the server. Enter it here. Ark does not make one and never shows one." It is never part of an address, so no link carries it, and the field is empty again after every sending. Then the account: address, name and password. The secret travels with the request that makes the account, and the server makes the administrator and closes the setup in one step, or changes nothing. The person is then signed in, and **the setup is closed for good**. Now the stage asks for a passkey or an authenticator app, with the forms and routes of the [own account](#sign-in-and-own-account), because the setup itself takes a password only. The secret of an authenticator app and the recovery codes are [shown once](#shown-once).
2. **Create organization.** Its name, and nothing else. The request is an ordinary one of a signed-in instance administrator, and it makes that person the owner. Phase 1 has no approvers, no mode and no contact. The step asks for none and mentions none.
3. **Instance key.** One screen for the operator. It says where `ARK_SECRET_KEY` is loaded from, a file or a secret store, and never its value. It says that the key is in no database dump, that Ark cannot read its stored credentials without it, and that it belongs in two places outside this machine. **Phase 1 records no statement about it**, because its schema has no place for one. The step informs, and its button reads "Continue".
4. **First storage**, the [storage wizard](#storage-setup), with its five steps inside this one. The person at a first launch is usually the operator, so the commands for the operator's record appear where they are needed.
5. **Done.** What exists, each with its date: the administrator, the organization, and the storage with "Tested 29 Dec, 14:02" or whatever state it has. Then one sentence: "This Ark makes no backups yet. This release registers and tests storage." It promises nothing about a later release and uses none of the [five words](#words-that-phase-1-does-not-use).

**When the stage is left between steps 1 and 2,** nobody is stranded. An instance administrator who signs in and has no organization arrives at "Create organization" on this stage, on any device and as often as needed. The account menu stays in reach, with Administration and "Sign out". The public claim never opens again for this. A passkey or second step that was not added is named in the own account, and the stage does not go back to it.

Steps 1 and 2 cannot be skipped. Steps 3 and 4 can be left, and the stage can be closed after step 2. The overview then has the row "Add a storage". Nothing else is missing in Phase 1, so no banner follows the person through the app.

| State | |
| --- | --- |
| Loading | The mark alone, centred, while the instance reports its state |
| Empty | This screen is the empty state of the instance |
| Failure | A step that fails keeps its entries, except secrets, and says what failed next to the field or the test. While the setup is open, a setup secret that the server does not accept has one text for both causes, wrong or not set on the server: "Ark did not accept this setup secret." Under it, for the operator: "Check on the server that a setup secret of at least 32 characters is set, as a file or from a secret store." The page does not say which cause it was, by [A2][a2]. When two people claim the instance at the same moment, one wins and the other sees "Already set up" |
| Partial | Leaving after step 1 is picked up again at step 2, as above. Leaving after step 2 is allowed, and the overview lists what is left. A storage whose test did not pass is saved with that state, and Done shows it as it is: "Test failed 29 Dec, 14:02" |
| No permission | With an administrator already present, `/setup` shows everyone without a session "Already set up" and a link to sign in, whatever secret they have. It reveals nothing else, and it has no field. Somebody signed in who opens it and is not an instance administrator, or already has an organization, goes to their start page, and what was left of steps 3 and 4 is on the overview. The setup stays closed for good, also after a restart with the same secret |

**Plain HTTP.** [A2][a2] refuses the setup, every sign-in and every request with a cookie or a key over plain HTTP, and does not redirect. The web app follows: a page that was not loaded over HTTPS draws no form and no field for a secret, on `/setup` and on sign-in. It shows one sentence, "Ark answers only over HTTPS.", if the server serves a page there at all.

**Steps that join later.** Each is absent until its gate is open. It is not a disabled step in the stepper. An organization that was set up before a gate opened finds the step as the first row of Needs attention on its overview.

| Step | Place in the order | Gate |
| --- | --- | --- |
| **Who approves** | After Organization | [G2][g2] |
| **Recovery kit**, the first delivery | Before First storage | [G1][g1] |
| **First source** | After First storage | [G3][g3] |

**Who approves**, behind G2. Revision 3 had this inside step 2 of Phase 1, and the feasibility review asked in M16 that one person alone can finish it. Phase 1 has no approvals, so the step left it. Behind its gate everything of M16 holds:

- At least two named approvers, or single-owner mode. **The step ends when the mode is chosen.** It waits for nobody, because a first launch may have no second account.
- **Mail first.** Before it asks for anyone, the step checks whether this Ark can send mail, and says so when it cannot: "This Ark cannot send mail yet. Nobody can be asked to confirm until the operator has set it up." Setup goes on either way.
- **Two approvers.** The second person is named and invited. The step shows who is awaited, "Waiting for Sam Ito, asked 5 minutes ago. Send again.", and afterwards the date the server gives: "Sam Ito can approve from 1 Jan, 09:10."
- **Single-owner mode** says in one sentence that it protects against a stolen account and not against the owner, and asks for **an independent contact**: another person, or a mailbox with its own sign-in. The contact confirms from their side: "Waiting for sam@example.org, asked 5 minutes ago. Send again." An address of the owner and a channel that is only for alerts are refused at the field.
- **Until a second approver can act, or the contact has confirmed, the organization is strict.** Every action that needs an approval or the waiting period is stopped, and the step says it in these words: "Protected actions are stopped until then: deleting, shortening retention, showing the recovery password again, changing who approves. Nothing that a first backup needs is among them." The sentence names only actions whose own gates are open in that release. Ark never counts an unconfirmed contact as confirmed and never changes the mode by itself. The line stays on the overview and in Settings until it is over.

**Recovery kit**, behind G1. Ark makes the [recovery password](#recovery-kit) and shows it once to one named custodian, in that person's own session, who types it back in full and accepts the duty of keeping it. G1 lets this first delivery happen without a second person, once, while the organization has no repository. So the step needs neither G2 nor a contact, and it is the one step that must not be left half done: it says so before it shows anything. Until the kit is accepted, every page carries the banner "No backup can start yet", with what is missing.

**First source**, behind G3: the [source wizard](#backup-source-connection-wizard). With it the last step changes. It then says what will be backed up and when the first backup runs, and "No recovery point exists yet." A release with G5 adds "Nothing has been verified or restore tested.", and one with G10 adds "The kit has never been tested without Ark." Each sentence appears with the gate whose word it uses, and not before.

### Recovery kit

**Place** the step "Recovery kit" of onboarding, and `/o/{org}/settings/recovery-kit`. **Ships** [G1][g1] for the first delivery, the Accepted state and the inventory. [G10][g10] for "Tried without Ark" and "Proven". [G2][g2] for every later delivery and for a new generation. Nothing of it is in Phase 1: the Phase 1 schema has no kit and no repository, and revision 3 was wrong to keep the first delivery there. **Job** make sure the organization can restore without Ark, and say honestly how far that is proven. **Needs** the two cold restores that G1 asks for before any product code of Phase 2. The record of a cold restore exists in the sketch for later phases; how one is reported to Ark is an open backend request.

One recovery password of a generation opens every repository that has a key file made with that generation. In a new organization that is every repository. It is the most sensitive secret in Ark. Its delivery follows the pattern of [shown once](#shown-once) and adds the rules below.

Revision 1 of this page let the browser make the password, as revision 2 of the threat model did. Revision 3 of the threat model refuses a password made elsewhere, because nobody can see from its form whether it is random. So the server makes it, and the interface delivers it once.

**The first delivery** happens once, and only while the organization has no repository. It can never open data that already exists. G1 lets it happen without a second person, so it needs no approval, no waiting period and no contact, and it works while G2 is closed.

1. **Say what it is**, in the words the threat model asks for: to restore without Ark you need a way into the storage account, the repository with its key files, one of its passwords, and restic. Some data also needs a key of the source. Losing Ark is an inconvenience. Losing every password of a repository is the end of that backup. Changing a password does not lock out someone who had it.
2. **Name the custodian.** One named person keeps the password. By default it is the person at the screen. **When someone else is named, this screen ends here**: "Waiting for Dana Okafor. The password will be shown to Dana only, in Dana's own session." Steps 3 to 8 then run only in the custodian's own session, after their own new sign-in, and on no other screen. The person who named them never sees the password, so Ark records as custodian only someone who really received it. Until then the kit reads "Not accepted: waiting for Dana Okafor", with "Send again" and, as long as nothing was shown, "Name someone else". Making someone else the custodian after a delivery is a new generation with its approval, behind G2, and new repositories where the old custodian must not read.
3. **Say that it happens once**, before anything is shown: "Ark shows this password one time. If it is lost before you have typed it back, Ark cannot show it again." What follows depends on the release, and the step says the true one. With G2 open: "A new one then needs an approval or the waiting period." With G2 closed: "This release of Ark cannot make a new one either. Without this password no repository can be created." That second sentence describes a dead end, and it is a [question](#open-for-the-owner-or-the-authors-named) for the author of the gate.
4. **Sign in again.** A new sign-in by the custodian, for this one delivery. The delivery is in the audit log. **Who else is told depends on G2.** While it is closed there are no contacts, and the step says so before it goes on: "Nobody else is told about this delivery. It is recorded in the audit log." With G2 open a notice goes to every confirmed contact, and the step names them.
5. **Show it once**, in monospace, with "Copy". **The password has one exact written form**: one line of text, groups of characters joined by hyphens, from one fixed alphabet without characters that look alike. **The hyphens are part of the password.** What is shown, what "Copy" copies, what is typed back and what restic is given are the same text, character for character. Beside it: "Write it down exactly as shown, with the hyphens and without spaces. Capital and small letters matter." And: "Keep two copies in two places outside Ark, for example a password manager and paper in a safe. Never on a machine that these backups protect, and never inside a backup that it opens." There is no download and no print button.
6. **Clear it.** "I have stored it" removes the password from the screen and from the page's memory.
7. **Type it back, whole**, from the custodian's copy. Pasting is allowed, because a password manager is a good copy. **The server compares exactly and corrects nothing**: it trims nothing, changes no letter to a capital or a small one, and adds or removes no space and no hyphen. Before sending, the field checks the form alone and names what is wrong with it: "There is a space in it", "It is 3 characters short", "`O` is not a character of this password". A difference in content says "This is not the password. Check your copy."
8. **Accept the duty, in words.** The custodian confirms this sentence: "Whoever has this password can read every backup that this organization will ever make in repositories of this generation."

- While it is on screen, the password lives in the component's own memory. It is never in the address, browser storage, the query cache, a toast, a log or an error report. The answer that carries it is not cached. It does not survive a sign-in or a provider redirect, see [sign-in over a page](#sign-in-over-a-page).
- If the answer is lost on the way, Ark does not send it again. The page says that the password exists and cannot be shown, and that a new generation is needed.
- No repository can be created, and so no backup can start, before steps 7 and 8 are done and the storage account has a named person. **That person is named here, with the kit.** Phase 1 registers a storage without one, because its schema has no column for it. With G1 the [storage wizard](#storage-setup) gains the step "Account", and for a storage from before, this page asks.

**Accepted is not proven.** The page shows both, always:

| State | True when | Words |
| --- | --- | --- |
| **Accepted** | The custodian has typed the password back in full and accepted the duty, **and** a person is named who can sign in to the storage account when Ark is gone. Earlier revisions called this "Stored" | "Accepted 12 Dec, kept by Dana Okafor", or "Not accepted", with exactly what is missing |
| **Proven**, for one repository, from [G10][g10] | Someone restored that repository with the kit alone, without Ark, and all contents compared equal. It ends for the repositories that a new generation, storage, storage account, format or key of the source touches | In the table of repositories: "Tried without Ark, 3 Nov", or "Never". After a year: "Tried without Ark, 3 Nov 2025 · overdue", with "overdue" in caution, because the threat model asks for this restore every year |
| **Proven**, for the kit, from [G10][g10] | **Every** repository that still holds data is proven, counted across every generation that a repository still needs. A restore of one says nothing about another | "Proven, oldest proof 3 Nov" only when all are, and "Proven, oldest proof 3 Nov 2025 · overdue" when the oldest is past a year. Otherwise **"2 of 5 repositories tried without Ark"**, also when one of them is retired or on an older generation, or "Never tested without Ark", in caution. A sample is never called proven |

**Who sees the state of the kit.** The two states of the whole kit and the count "2 of 5" cover every repository of the organization, so they are shown only to people who may manage encryption material. Everyone else sees the rows of the repositories they may see, under the line "Covers the repositories of the projects Web and Media. This says nothing about the kit as a whole." No total and no "Proven" appears there, so one visible pass cannot be read as proof for the organization, and the number of hidden repositories cannot be worked out.

The interface has no control that sets Proven. A cold restore is a record of what was really used: repository, generation, key file, storage, account, format, keys of the source and the comparison. **Between G1 and G10 the page has the Accepted state only.** It shows no row "Tried without Ark", no count and no "Never", because the word is off. It says how to restore without Ark and that this release cannot record the result. From G10, until a record has reached Ark, the page shows "Never tested without Ark" and how to run the test. It adds the threat model's sentence: "Typing the password again proves that you have it, not that it is enough. Restore once a year with only the kit."

**The page in Settings** shows, in this order: the two states; the generation in use, its custodian and when it was accepted; older generations that a repository still needs, which are never called old; for each storage the account and its named person; the inventory with the date of the last **complete** export, and "The last complete export lacks 2 repositories" in caution when that is so; then a table of repositories with **the pair that opens each**, which is the generation and its key file by short ID, the restic version, the provider's own encryption key where one is used, keys of the source with their custodians, and the date of the last cold restore. A password is only ever said to open the repositories whose key file was made with its generation.

| Action | Rule | Ships |
| --- | --- | --- |
| Your export | Anyone who may view metadata, for the repositories they may see and no others. It holds no secret. A JSON file, recorded in the audit log. It is named "Your export", says inside what it covers, and never counts as the inventory of the organization | [G1][g1] |
| Export the complete inventory | Needs the right to manage encryption material, with what the server asks for that right. Every repository of every generation that is still needed, with each pair of generation and key file. It holds no secret. This is the export that goes into the checkpoint, and the only one the date and the warning above refer to | [G1][g1] |
| Show password | The [delivery](#confirmation): own right, new sign-in, approval or waiting period, people only. Shown once, then gone. A notice is sent to every contact. **Until G2 is open this action is not on the page**, and the page says once, in its own words, that this release cannot show the password again | [G2][g2] |
| Make a new generation | For repositories with data it opens all of that data, so it follows the same rule as showing. It ends Proven for the repositories it touches | [G2][g2] |

| State | |
| --- | --- |
| Loading | The two states first, then the table |
| Empty | Before the first delivery: the page is step 1 |
| Failure | A delivery that fails after its sign-in or approval says whether it was used up. It never shows a part of the password |
| Partial | Accepted by the custodian but a storage without a named person: "Not accepted: nobody is named for the account of eu-archive" |
| No permission | Without the right to manage encryption material the page shows the rows of the repositories this person may see and "Your export", and neither the state of the whole kit, nor a total, nor an action that shows or renews. Without the right to view metadata the page is absent |

### Backup source connection wizard

**Place** Protected resources, "Add source". **Ships** [G3][g3] for a machine. Phase 3 for Proxmox: reading versions, lists and states is all that a connection may do, and every mode beyond it waits for [G11][g11]. [G14][g14] for Kubernetes, databases and containers, each with a table of its own in the threat model before its first line of code. **Job** connect a place where resources live, see what was found, and choose what to protect. **Needs** the operator's record of servers. A kind whose gate is closed is not in the list of step 1.

A stage. 1 **Kind**, as a list with tiles: a machine, Proxmox VE, Proxmox Backup Server, Kubernetes, a database, containers. A machine continues with [machine enrollment](#machine-enrollment). For an integration: 2 **Address and server**: the address, and nothing else yet. Before any request is sent, Ark looks the address up in the operator's record of servers. One real server is one record with all its addresses, dedicated to one organization or shared. The record is made on the server, as for buckets: the step shows the commands for the operator and has no button that records anything. A server that cannot be used has one text for every cause: **"This server cannot be used. Ask the operator of this Ark."**, with the request ID. It never says whether the server is unknown, belongs to another organization or is recorded under another name. 3 **Certificate**: the fingerprint the product presents, in monospace, to compare with the product's own screen before it is pinned. 4 **Credential**: the exact rights Ark needs, as text to copy, before the field; then a read-only credential. 5 **Test**: each ability tested and listed with its result, and the rights the credential really has, with a warning for more than needed. 6 **Found**: a tree of what was discovered with tick boxes, nothing selected by force, and a line for everything Ark cannot see. 7 **Policy and storage** for the selection. 8 **Summary** and "Start protecting".

| State | |
| --- | --- |
| Loading | The test shows each ability as it runs, one line each, no single spinner |
| Empty | Discovery found nothing: says what was looked for and with which rights. When the product may be hiding things, it says "Not visible with these rights" instead of "nothing found" |
| Failure | A failed connection has the one message of [connection errors](#connection-errors), whatever the cause, with the request ID. A server that cannot be used has the one refusal of step 2. A fingerprint that differs from the pinned one stops the integration, says that it changed, and is never accepted by one click |
| Partial | Some abilities passed. The source is saved as Limited, the missing rights are named, and those functions are shown as unavailable later instead of failing |
| No permission | The person can view sources but not add them: the button is disabled with the role that allows it. Step 2 records nothing for anybody: the operator's record is made on the server |

Every integration's page has a tab **Credentials**, as the [PBS server page](#pbs-server-page) has: one row for each privileged mode, with its own token, its own switch and the three conditions that switch it on.

### Machine enrollment

**Place** the source wizard, kind "A machine", and Agents, "Add machine". **Ships** [G3][g3]. The first backup also needs [G1][g1], for the repository and the accepted kit, and [G4][g4], for the program that runs it. **Job** bring one machine under protection so that neither a false machine nor a false Ark can slip in. **Needs** a comparison of the fingerprint on the server that does not return Ark's value.

A stage with six steps.

1. **Name and project.** This creates the machine in Ark. State: Waiting for installation.
2. **Install.** The command to copy, `ark-agent enroll` with the address. The token is its own value: the agent asks for it at a prompt, because a token is never an argument of a command, and a script passes it as a file, with `--token-file`. Beside it: "Works once, for this machine, until 15:02", with the time left and "New token". **The token is [shown once](#shown-once)** to the administrator who made the machine, as A5 does for an API key. A5 lists the secrets of Phase 1 and G3 does not say how this one is handed out, so the step waits for one sentence in G3, see [section 20](#open-for-the-owner-or-the-authors-named).
3. **Compare the fingerprint.** The agent shows the fingerprint of its key on the machine. The step asks the person to read it **there**, or over their own access to the machine, and to enter all of it. Pasting from their own session on the machine is fine. **Ark does not show its own value**, so nobody can agree without looking. The step says: "Do not use a fingerprint that someone sent you." It cannot be skipped, by anyone, in any organization. Until it matches, the machine gets no job, repository, password or credential.
4. **What to protect.** Resources found on the machine, policy and storage. Before anything runs, the step shows the block [not in this backup](#not-in-this-backup) for the chosen paths, asks "Does another database run on this machine?", and says once that attributes of the kind `trusted.*` are not included.
5. **Lines for root.** The lines that root adds to `/etc/ark/agent.toml` for this repository and destination, with a copy button and a live "Waiting for the machine". Ark shows the local policy and cannot change it. Without these lines the agent refuses the first backup, and the page says that this is the protection working.
6. **Start.** Summary, and when the first backup runs. If the recovery kit is not accepted, the button is off and links there.

| State | |
| --- | --- |
| Loading | Step 2 waits for the first heartbeat with a line, not a spinner: "Waiting for the agent. Nothing received yet." |
| Empty | No resources found on the machine: what was looked for, and which paths the local policy allows |
| Failure | A token that has ended or was used: "This token no longer works", with "New token". A fingerprint that does not match: "Does not match. Nothing was sent to this machine." The attempt is recorded, and the entry stays for correction |
| Partial | Leaving after any step keeps the machine in its state, and its page continues from there |
| No permission | "Add machine" needs the right to manage agents and a sign-in from the last hour |

### Machine page

**Place** `/o/{org}/agents/{id}`. **Ships** [G3][g3]. Hooks in the local policy with [G12][g12], and an update offered by Ark with [G13][g13]: until then the page shows the version and says that a person installs the package. **Job** know whether this machine reports, what it may do, and how far a revocation has come. **Needs** the five revocation steps with their state.

Header: name, state, last report with its time, version, clock offset. Tabs: Summary, Resources, Jobs, Local policy, Credentials. **Resources** shows for each file resource the block [not in this backup](#not-in-this-backup), as the last backup reported it. **Local policy** shows what the machine reported: paths, repositories and destinations, restore directories, overwriting, hooks. It is read-only, and says "Only root on this machine can change this". **Credentials** shows how the machine writes, through Ark's gateway or with its own direct access, and when that access ends. A machine that cannot isolate programs reads "Runs no jobs: isolation is missing", with what is missing, and gets no job.

States and their words are in [section 14](#14-status-language). Two of them need a person:

- **Stopped, identity used twice.** A second connection showed an old value, so one of the two is a copy. The page says which connections were seen and from where, and offers "Start revocation" and "Enroll again". It never offers "Continue". The page also says what this check cannot see: "Ark notices a copy only when both connect."
- **Revoking.** Ark never shows one "revoked". The page lists five steps, each with its own state, time and job:

| Step | Shown as |
| --- | --- |
| 1 Connections ended, renewal refused, jobs cancelled | Done, with the time |
| 2 Storage access ended | One of three, never merged. **"Can still write until 14 Mar"**, until one of the other two is true. "Refused by the storage on 3 Mar: a copy of the old credential was tried and failed." "Ended by its date on 14 Mar. Ark did not see the storage refuse it." A date that has passed is not a refusal that was seen |
| 3 Retention and prune stopped, later recovery points marked | Done, with "Marked: 14 recovery points since 2 Dec, 03:10" |
| 4 New repository, good recovery points copied | Progress, then counts |
| 5 Restore tested from the new repository | The restore test, with its result |

"Close revocation" appears only after step 5 has passed. Until then the header reads "Revoking, 2 of 5", deleting from the old repository is refused, and the recovery wizard offers the last point from before the suspected time first.

| State | |
| --- | --- |
| Loading | Header from the record at once, tabs when they arrive |
| Empty | A machine without resources: "Nothing is protected on this machine", with the action |
| Failure | A step of the revocation that failed stays open with its reason, and the following steps wait |
| Partial | Offline since a time: the last known values stay, marked with that time |
| No permission | Revoking needs the right to manage agents. Local policy needs only the right to view |

### Storage setup

**Place** Storage, "Add storage", and step 4 of onboarding. **Ships** Phase 1 for S3, by [A6][a6], [A7][a7] and [A8][a8]: the five steps below. Four parts of revision 3 left it and wait for their gates, see the table at the end. **Job** add a place Ark may use, without touching a bucket that is not Ark's, and learn what its two credentials can and cannot do. **Needs** the operator's record of buckets and provider addresses, which is made on the server.

A stage with five steps. **Ark sends nothing to the storage before step 4**, and opens no credential before the record has answered.

1. **Where.** A name, the provider, the address, the bucket and a prefix. No credential yet. A prefix is empty or ends with `/`, and the field says why: `a` would also open `ab/`. One bucket holds one storage, so a bucket that this organization already uses is named at the field: "The storage eu-archive already uses this bucket." Under the fields, before anything is sent: "Ark can use a bucket that keeps versions and has no default retention. It refuses every other." Both show only in the test of step 4, because Ark asks the storage nothing before it.
2. **Owner.** Ark looks the address and the bucket up in the operator's record, without a request to either. A bucket that cannot be used has one text for every cause: **"This bucket cannot be used. Ask the operator of this Ark."**, with the request ID. It never says whether the address or the bucket is unknown, reserved or someone else's, whether there is a conflict, or whether the operator has not yet said which buckets a PBS uses.
   - **The record is made on the server.** [A6][a6] gives it no route, so this step has no button that records anything and no confirmation to tick. Revision 3 let the operator confirm here. That is gone.
   - **The step shows the commands.** Under the refusal, for the operator: the commands that make the record, as text to copy, as the server gives them for what was entered. They name the address with its provider, the bucket with this organization, and the statement about the buckets of PBS, which has to exist before any storage can be saved. "Run these on the server that runs Ark. They cannot be run from here." Then "Check again".
3. **Credentials.** Two, each in a write-only field, with one sentence on why they are separate: a **reader**, which must not be able to write or delete, and **maintenance**, which can. Both stay on Ark's side. Before the fields, as text to copy: the policy each one needs at this provider. Both policies carry two explicit denies, `s3:DeleteObjectVersion` and `s3:BypassGovernanceRetention`: denied, not only left out. **Ark tests the first and cannot test the second**, because it sets no lock. So the step asks the person for it, with one box that has no default: "Both policies deny `s3:BypassGovernanceRetention`. Ark cannot test this." Without it the step does not go on, and the page of the storage keeps the sentence "Stated by Dana Okafor on 29 Dec. Not tested by Ark." Each credential can have an end date. A storage with one key for everything **cannot be used**, and the step says so: "This storage cannot give Ark separate credentials, so Ark cannot use it." A warning is not offered in its place. Sending this step saves the storage, with both credentials "Not tested".
4. **Test**, with one object that the test has just made. The step says so before it starts: "Ark writes one test object below `ark-test-…/` in your prefix, overwrites it and deletes it. Its versions stay in the bucket, because Ark may not delete a version. It lists nothing, reads nothing else and sets no lock." Then the lines appear as they run, in the order of [A7][a7]:

| Line | Passes when the storage |
| --- | --- |
| Maintenance writes the test object | Does it, and answers with a version ID |
| Maintenance reads it | Returns the same object |
| Maintenance overwrites it | Does it, with a version ID of its own |
| Maintenance reads the first version | Returns it |
| Reader reads the first version | Returns it |
| Maintenance asks for the lock of the first version | **Says that there is none**, neither a retention nor a legal hold. A missing answer is no answer |
| Reader writes the object | **Refuses** |
| Reader deletes the object | **Refuses** |
| Maintenance deletes the first version | **Refuses** |
| Reader deletes the first version | **Refuses** |
| The first version is read again | It is still there |
| Maintenance deletes the object | Does it. The versions stay under a delete marker |

A line reads "Passed", or "Refused, as it should be", or what went wrong: "Allowed. A reader must not be able to delete." **A refusal counts only when nothing but the missing right explains it**: the storage's own "access denied", for a version that is known to have no lock, to a credential that has just read it. Under the list stands what the test found on the way, as plain facts and without a tone: versioning, multipart, addressing style. **None of it is a statement about a backup.**

5. **Summary.** The result, the facts, [what the test left](#storage) in the bucket by name and version ID, and the sentence that stays on the storage for good: "This test shows what these two credentials did with one test object. It does not show that they are limited to this bucket or this prefix, or that they cannot bypass a lock." Then: "This Ark makes no backups yet." The button reads "Done".

**How a test can end.** Each outcome has its own words, and only the first makes a credential current.

| Outcome | Words | The storage then reads |
| --- | --- | --- |
| Every line passed | "Passed 29 Dec, 14:02", and what was left in the bucket | Tested 29 Dec, 14:02 |
| The reader can write or delete, a credential can delete a version, or the provider cannot show one of these | "Ark cannot use this storage", with the line that decided it. There is no "Use anyway" | Test failed |
| The bucket keeps no versions | "This bucket keeps no versions. Ark cannot use it." | Test failed |
| The first version has a lock, or the storage does not say whether it has one | "This bucket locks new objects, or does not say whether it does. Ark cannot use it." It is not stored as a credential that can delete versions | Test failed |
| A refusal that something other than the missing right could explain | "Refused, but not clearly because the right is missing. This test does not count." | Test failed |
| A line got no answer in time | The one message of [connection errors](#connection-errors). Under a line that expected a refusal: "No answer is not a refusal. This test does not count." | Test failed |
| The test was cut off | "The test did not finish. A test object and its versions may be left. Ark does not remove them. The next test uses a new name." Under it the name of the test object and every version ID that arrived. What did not arrive reads "Unknown" | Not tested |
| The test waited too long for its turn | "The test waited too long and did not start. Ark sent nothing." | Not tested |
| The server stopped between the start and the result | "Outcome unknown. Ark does not repeat a test by itself." | Test outcome unknown |
| Too many tests | "Too many storage tests. The next one can run at 14:05." | Unchanged |

**What a test leaves.** Also a test that passed leaves something: the versions of its test object and a delete marker, below a name that no other test uses. Nobody on Ark's side may delete a version, so they stay until the owner of the bucket removes them with an account of their own. **The Summary, the History and the [page of the storage](#storage) identify them for that person:** the full name of the test object, each version ID that the storage returned, and the delete marker, with its version ID when it is known. A count alone is not enough to find them. After an interruption each missing answer reads "Unknown", never as nothing left. Ark shows only what the answers of the test itself said. It does not list the bucket to find out more, and deletes nothing. Names and version IDs come from outside and are [foreign text](#foreign-text), each with "Copy".

A credential that is not tested, or whose test failed, is used for nothing except its own next test.

| State | |
| --- | --- |
| Loading | Each line appears as it runs, with its own spinner, then its result. No single spinner for the test. Phase 1 has no event stream, so the step asks again every two seconds while a test runs |
| Empty | Does not apply; the Storage list has the empty state |
| Failure | Step 2 has the one refusal above. A step without an answer has the one message of connection errors, whatever the cause, with the request ID. The lines of the test are results, not connection errors. Nothing is retried automatically |
| Partial | Leaving after step 3 keeps the storage as "Not tested", and its page continues from there. A test has no partial pass: one line that did not pass fails the test |
| No permission | Without the right to manage storages, "Add storage" is disabled with the role that allows it. A key or a service account cannot do any of this, whatever its scopes |

**What joins this wizard later.** Each part is absent until its gate is open.

| Part | Gate |
| --- | --- |
| **Account**: who can sign in to the storage account when Ark is gone, a named person, and how they sign in. A step after Owner. The kit is not Accepted without it | [G1][g1] |
| **Issuer**: a third credential that can only make access for one machine. No machine gets a credential of the storage. With it the result "Machines write through Ark's gateway here", when the storage does not pass all three tests for direct access: another prefix refused, a deletion refused, and an access that really stops at its end | [G3][g3] |
| **Lock test**: whether a locked version can really not be deleted, with the sentence "This shows that locks work here. It makes no recovery point immutable." And the step **Protection**: lock mode and duration, offered only where the test allows them. No option promises immutability | [G9][g9] |
| **More abilities**: listing, and what maintenance needs for prune | [G1][g1], [G7][g7] |
| **A bucket with a default retention.** The test finds no version without a lock there, so it refuses the bucket. How the rights of a credential are tested in such a bucket, the bypass of governance too, belongs to the design of the gate | [G9][g9] |
| **Giving a bucket** to PBS or to another organization. Until then the answer is a new bucket | [G3][g3] |
| **A disk**, below | [G3][g3], and a schema that has a disk |

**A disk.** The smallest installation is one server, PostgreSQL and a disk. Machines reach a disk only through the gateway, so this wizard comes with the gateway and is left out until a schema has a disk: Phase 1 stores `kind = 's3'` and nothing else. A disk has no provider, no credentials and no account, so its wizard has five steps:

1. **Path** on the server.
2. **Owner.** The operator's record holds the real path of a disk as it holds buckets, with the same single refusal and the same commands.
3. **Who can reach it when Ark is gone**: a named person who can get to this machine and this disk, and how. This takes the place of the storage account, and the kit is not Accepted without it.
4. **Test** with real files: write, read, list, delete, free space. Machines write to a disk through Ark's gateway, so there is no identity to test and no lock to offer.
5. **Summary**, with one sentence that stays on the storage for good when the disk is in the machine that runs Ark: "This disk is in the same machine as Ark. If that machine is lost, these backups are lost with it. Keep a second copy somewhere else."

**Parcel** cannot be registered today. The threat model records that it answers that versioning is off, and [A7][a7] refuses a storage that keeps no versions. Revision 3 called Parcel a storage like any other, and that is withdrawn. When Parcel keeps versions it takes the same test: the operator records its address, and step 3 takes one service account for the reader and one for maintenance.

### Storage

**Place** `/o/{org}/storages` and `/o/{org}/storages/{id}`. **Ships** Phase 1, by [A5][a5], [A6][a6] and [A7][a7]. From [G1][g1] the list is the first level of [repository management](#repository-management), and the page of a storage stays where it is. **Job** know which places this organization has registered, what their last test showed, and keep their credentials current. **Needs** the baseline.

**List.** One row per storage: name, provider, bucket and prefix in monospace, state with the date of the last test, the next end of a credential, added when and by whom. No capacity, no usage and no count of anything inside: the test lists no bucket, so Ark knows none of it. Rows that need a person come first: Stopped, Test failed, Test outcome unknown, Not tested, a credential that has ended. Removed storages are behind the filter "Removed", because their record stays. Primary action: "Add storage".

**The page of a storage.** Header: name, state, provider, address, bucket, prefix. Three tabs.

| Tab | Content |
| --- | --- |
| **Summary** | The last test, line by line, with its date and who ran it. The facts it found: versioning, multipart, addressing style. The standing sentence of step 5, which names the two things a passed test does not show. The statement about `s3:BypassGovernanceRetention` with who made it and when, and "Not tested by Ark". **Left by tests**, below. Actions: Test again, Change, Remove |
| **Credentials** | Reader and maintenance, each with its state in the words of [section 14](#other-objects), "Stored 12 Dec by Dana Okafor", tested when, ends when. Never the value. **Replace** is a short stepper for one credential, and all of it happens inside Ark: enter the new one, test it, switch. The old one reads "Previous" until it is taken away |
| **History** | The audit events of this storage: added, tested with intent and result, changed, credential replaced, removed. The result of a test carries the same names and version IDs as "Left by tests". A test whose result never arrived reads "Outcome unknown", with the name of its test object and "Unknown" for each missing version |

- **Change** covers the name and the address. Provider, bucket and prefix cannot be changed: "To use another bucket or prefix, add a new storage." After a new address the storage reads "Not tested" until a test has passed.
- **Remove** has a plain dialog with its verb, "Remove eu-archive", and three sentences: "Ark stops using this storage. Its record stays, and the bucket stays recorded for this organization. Ark deletes nothing in the bucket." It cannot be taken back: a removed storage is history, and the same bucket can be added again as a new storage.
- **Stopped.** When the operator's record says that PBS uses the bucket, or the record is in conflict, Ark stops: "Ark has stopped every request to this bucket until the operator decides." The page gives no reason that names another owner, offers no test and no replacement, and says who decides.
- **Left by tests.** One row for each test that may have written something: the date, the full name of its test object below `ark-test-…/`, each version ID that the storage returned, and the delete marker, with its version ID when it is known. A result that is missing after an interruption reads "Unknown" in its place. Above the rows: "Ark cannot delete these. Whoever owns the bucket can, with an account of their own." The list grows with every test, and the page says so beside "Test again".
- **A bucket keeps its owner.** There is no action that releases a bucket or gives it to another organization, and the page says so where someone would look for it, under Remove.
- **All of this is for people.** Adding, changing, testing and removing a storage, and replacing a credential, need a sign-in from the last hour and are refused to every key and service account.

| State | |
| --- | --- |
| Loading | Header and column titles at once, skeleton rows. On the page of a storage the header comes from the record, the tabs when they arrive |
| Empty | "No storage yet. Add a place where this Ark may keep data.", with "Add storage". With the filter "Removed" and no match: "No removed storages" |
| Failure | The list cannot load: message with retry and request ID. A test that failed stays on the Summary with its lines, and the storage keeps that state until a test passes |
| Partial | One credential is current and the other is not: the header names the one that is missing, "Reader: test failed", and the storage is not "Tested" |
| No permission | Without the right to see storages the destination is absent. With it and without the right to manage them, the tab Credentials and the actions are absent |

### PBS connection setup

**Place** Integrations, "Add", Proxmox Backup Server. **Ships** Phase 3, for a read-only token and what it shows: the version, lists and states. Every mode of step 6 waits for [G11][g11], one cell of the compatibility table at a time. **Job** connect an existing PBS so its recovery points appear in Ark, read-only first. **Needs** the operator's record of servers. The shared profile stays off until its test with two organizations has passed.

A stage. 1 **Profile**: dedicated, for a PBS that serves this organization alone, or shared, with namespaces that do not contain each other. The step says what a shared server cannot show. 2 **Address, server and fingerprint.** Before any request, Ark looks the address up in the operator's record of servers, with the one refusal of the [source wizard](#backup-source-connection-wizard). Then the fingerprint, compared before it is pinned. 3 **A read-only token.** The guide creates a user only for Ark and a token, and gives both the same entries, shown as text to copy: PBS needs the entry on both. 4 **Test**: what the token may really do, including inherited rights, compared with what Ark needs. More than needed is a warning in the dedicated profile and a refusal in the shared one. 5 **Datastores and namespaces** found, with counts, which to list in Ark, and for encrypted groups whether Ark holds the key. 6 **Summary.** It names the buckets this PBS uses: "Ark has reserved these and will never send a request to them." Ark cannot read that list from a shared server, so there the operator states the buckets before the connection can be saved. Without that statement the connection is refused. Every privileged mode is listed as off, each with its own token for later: read contents, verify, protect and delete single snapshots, and on a dedicated server also verification jobs, garbage collection and pull sync. Backing up a guest and restoring one are modes of the PVE cluster, not of the PBS. There is no general "administer".

| State | |
| --- | --- |
| Loading | Tests and discovery listed line by line |
| Empty | Nothing listed: "Not visible with this token", with the entry that is missing. Never "No datastores" unless the rights show that the list is complete |
| Failure | The one message of [connection errors](#connection-errors), whatever the cause, and the one refusal for a server that cannot be used. A fingerprint that differs from the pinned one stops everything and says that it changed |
| Partial | Some datastores readable, some not: the readable ones are added, the others listed as not visible with the reason |
| No permission | Disabled entry point with the role that allows it |

### PBS server page

**Place** `/o/{org}/integrations/{id}` for a Proxmox Backup Server. **Ships** Phase 3 for what a read-only token shows. The modes of the tab Credentials wait for [G11][g11], and so does everything that reads contents, file lists or encrypted blobs. **Job** see what the PBS holds and what it does on its own, without mistaking its work for Ark's. **Needs** visibility of each list.

Header: name, version, profile, state, rights found. Tabs:

| Tab | Content |
| --- | --- |
| **Datastores** | Namespaces and groups with counts, usage, garbage collection with its last run. A group shows PBS's own result as text: "Checked by PBS, 12 Dec" or "Checked by PBS without key" |
| **Tasks** | Running and finished tasks. Only `OK` is success. A task with warnings is Partial, "Finished with warnings" |
| **Jobs** | Prune, sync and verification jobs of the PBS, under one notice: **"Shown, not managed. These jobs run on the PBS and do not respect holds, minimums or approvals in Ark."** A sync job that removes vanished snapshots carries its own caution line. Ark has no button to create, change or start them |
| **Remotes and S3 endpoints** | Listed. "The PBS connects to these itself. Ark does not create or change them." |
| **Keys** | For each encrypted group: the fingerprint of its key, who has it, whether Ark holds a copy, whether the snapshots contain a wrapped key, and who has the master key. Never a key |
| **Credentials** | One row per mode, each on or off, stored when and by whom. A mode goes on only when three things hold, and the row shows each: Ark has read the token's rights, an administrator of the PBS has confirmed the rights of the user behind the token, and the operation has passed its test for this version of the server. Ark reads the rights again before each privileged operation. When they have changed, the operation does not start and the row says what changed. After an upgrade to an untested version the privileged modes are off, and the row says why. Nobody can switch a mode on by hand: the [compatibility table](../integrations/proxmox-compatibility.md) of the release decides, and on a version without a passed test Ark is read-only and says so |

On a shared server the parts PBS does not show to a namespace token say **"Not available on a shared server"**: tasks of others, usage, garbage collection, jobs, remotes, S3 endpoints and host load. They are not shown as empty.

| State | |
| --- | --- |
| Loading | Header at once, a table skeleton per tab |
| Empty | A list is "None" only when the rights show it is complete. Otherwise "Not visible with this token" |
| Failure | Unreachable: banner with the time of the last contact; the last known lists stay, marked stale. Stopped: the fingerprint or the rights changed, with what changed and who decides |
| Partial | Limited: the missing rights by name, and the tabs they affect |
| No permission | Tabs that need a missing right are absent. Keys needs the right to manage encryption material |

### Database integration setup

**Place** Integrations, "Add", a database kind. **Ships** [G14][g14], with [G4][g4] for the dump tool and [G6][g6] for its restore. **Job** connect a database server and choose what is dumped, how, and from where. **Needs** the tool for each engine, decided, and the gate's own table for it.

A stage. 1 **Engine**, and where the dump runs: an agent on the host, or a worker over the network. 2 **Address, server and account**: the address is looked up in the operator's record of servers first, as in the [source wizard](#backup-source-connection-wizard). Then a least-privilege account, with the statements to create it shown for copying. A superuser is refused when a smaller role is enough. 3 **Test**: connect, version, rights, replica or primary, size estimate. 4 **Databases found**, with tick boxes and "all, including new ones". 5 **Method** and consistency options that this engine and version support, nothing else. 6 **Policy and storage.** 7 **Summary**, with one line on restores: "A dump runs code when it is restored. By default Ark restores it to a temporary server of its own."

| State | |
| --- | --- |
| Loading | Tests line by line |
| Empty | No databases listed: "Not visible to this account", with the missing right |
| Failure | The one message of [connection errors](#connection-errors), whatever the cause, with the request ID. The results of the tests in step 3 are listed one by one |
| Partial | Some databases cannot be read by this account: they are listed unticked with the reason, the rest proceed |
| No permission | Disabled entry point with the role that allows it |

### Proxmox cluster view

**Place** `/o/{org}/sources/{id}` for Proxmox VE. **Ships** Phase 3 for the tree, the lists and the states. "Back up now", every restore and every reading of contents wait for [G11][g11], and their buttons are absent before. **Job** see a cluster as it is built, and what protects each guest. **Needs** visibility of each list. Clusters with several nodes stay off until tested.

Object page. Header: cluster name, version, state, rights of the connection. Tabs: Guests, Tasks, Credentials. Guests: left, a tree: cluster, nodes, then guests grouped as VMs and containers. Right, a table for the selected node or the whole cluster: guest ID and name with its tile, node, power state as text, policy, newest recovery point, proof, next run. Filters: no backup, not visible, at risk, by node, by tag. Row actions: back up now, restore, assign policy. Assigning a policy that keeps for a shorter time is a [request for approval](#policy-editor-and-retention-change), not a row action that saves at once.

**Credentials** has one row for each privileged mode of the cluster, each with a token of its own: **back up** ("Back up now"), **restore** (new guest, overwrite, start) and **read contents** (browse, download, the configuration of a backup). The rows follow the [PBS server page](#pbs-server-page): on or off, stored when and by whom, and the three conditions, each shown. Ark has read the token's rights. An administrator of the cluster has confirmed the rights of the user behind the token. Exactly this operation has passed its test for exactly this version of PVE. Ark reads the rights again before each action. Every token with `VM.Backup` carries the sentence "PVE lets this token also overwrite and delete the guests it covers. Ark does not use it for that."

- A guest that Proxmox backs up to a PBS shows those recovery points, with PBS's result as text: "Created · Checked by PBS, 12 Dec". That is never Integrity verified.
- Backups in a storage that a read-only token cannot list are **"Not visible with read-only access"**, with their own count in the header. The guest is not counted as "No backup".
- **"Back up now" is off** until this release of Ark has passed the test of exactly `remove=0` for the connected version of PVE: every older backup is still there afterwards, on a storage that has prune rules. An ordinary backup that worked does not count. The disabled button says so. Once it is on, the dialog says "This run does not prune older backups", and not before.

| State | |
| --- | --- |
| Loading | Tree skeleton and table skeleton; the tree fills first |
| Empty | A cluster without guests says so only when the list is complete. A filter without matches offers to clear |
| Failure | Cluster unreachable: banner with the time of the last contact; the last known inventory stays, marked stale |
| Partial | One node offline: its guests stay listed under it, muted, with "Node offline since 01:52". Cluster without quorum: a banner, and actions that need quorum are disabled with that reason. A task that ended with warnings is Partial |
| No permission | Guests of projects the person may not see are not listed and not counted. The header names what the view covers. Actions the connection has no credential for are disabled with "Needs a restore credential" and a link to the tab Credentials |

### Kubernetes cluster view

**Place** `/o/{org}/sources/{id}` for Kubernetes. **Ships** [G14][g14]. **Job** see what in a cluster is protected, by namespace. **Needs** the engine, decided, and the gate's own table for it. A Workloads tab needs workloads in the data model and is left out until then.

Object page. Header: cluster name, version, distribution if reported, connection state. Tabs: Namespaces, Volumes, Cluster resources, Credentials. Namespaces is a table with its tile, volume count, policy, newest recovery point, proof. Opening a namespace shows what a recovery point of it contains, in two clearly separated parts: resource definitions, and volume data. A volume whose driver cannot take snapshots is marked "Data not included" in caution, so a namespace is never shown as protected when only its definitions are. Secrets are included only by choice and are never shown. Credentials follows the [Proxmox cluster view](#proxmox-cluster-view), with the modes this integration has.

| State | |
| --- | --- |
| Loading | Table skeleton per tab |
| Empty | No namespaces match the selection rules: shows the rules and "Edit selection" |
| Failure | API unreachable or credential expired: banner with the last contact; last known inventory, marked stale |
| Partial | Namespaces with definitions but without volume data are counted separately in the header: "32 namespaces: 27 complete, 5 without volume data" |
| No permission | The service account lacks a right: the affected kinds are "Not visible", with the missing verb. Namespaces of projects the person may not see are not listed and not counted |

### Backup inventory

**Place** `/o/{org}/backups`, and `/o/{org}/backups/{id}` for one recovery point. **Ships** [G3][g3] + [G4][g4] for the list. Each action comes with its own gate: Verify now and Test restore [G5][g5]; Restore, Browse and Download [G6][g6]; Place a hold and Delete [G7][g7]. The proof filter has only the values whose words are open. **Job** find a recovery point by resource, time, kind or proof, and act on it. **Needs** the stored proof value for filtering and sorting by proof; the "kept until" forecast.

List page. One row per recovery point: resource with its tile; point time, by Ark's time of receipt; proof, glyph and words, led by "Partial" for a partial point; size stored and logical; repository; how it was made (policy name, "Manual", or the product it was found in); kept ("Policy keeps it until about 14 Mar", or "On hold in Ark" with the hold icon). Lock words appear only by the table in [holds and locks](#holds-and-locks). Filters in the header: resource, project, kind, time range, proof by the groups of [proof for a resource](#for-a-resource), repository, on hold, made by Ark or found in a connected product. A switch groups by resource: one row per resource with its newest recovery point and count, expanding in place.

The inspector, and the page of one recovery point, show the three evidence lines with date, method, scope and job; below them the history as text, such as "Structure checked 02:10" and "Restored for use 4 Dec by Dana Okafor"; for a file backup the block [not in this backup](#not-in-this-backup); then the actions: Restore, Browse, Download, Verify now, Test restore, Place a hold, Delete. **Verify now** shows how much data will be read before it starts, since some providers charge for it. **Place a hold** asks for a reason and an owner.

| State | |
| --- | --- |
| Loading | Header and filters at once, skeleton rows |
| Empty | Only when the list is complete: "No recovery points yet. The first backup of 12 resources is scheduled for 02:00 Europe/Berlin." Filters without matches: "No recovery points for these filters" |
| Failure | List cannot load: message with retry and request ID. A repository that is unreachable: its rows stay, marked "Repository unreachable", with restore disabled and the reason given |
| Partial | A recovery point made by a partial job carries "Partial" in caution before its proof, and its details say how much is missing. The list of what is missing needs the right to release contents. A source whose backups Ark cannot see adds a line above the table that says so |
| No permission | Rows of other projects do not appear and are not counted. Without the right to release contents, Browse and Download are disabled with that right named. Restore opens the wizard, where each target carries the server's answer for this person. No text here promises a restore |

### Snapshot timeline

**Place** `/o/{org}/resources/{id}/timeline`. **Ships** [G3][g3] + [G4][g4]. The glyphs carry a fill or a tick from [G5][g5], holds appear with [G7][g7], and the line of an anomaly with Phase 5. **Job** see every recovery point of one resource through time, and pick the right one. **Needs** groups from the server for the visible range.

A horizontal time axis with zoom from one day to all time. The server returns at most 200 marks for the visible range. A single recovery point is its proof glyph at its time. A dense span is a group with its count **and its worst state**, "24 · 1 failed", so zooming out never hides a failure.

- Points are placed by Ark's time of receipt. When the machine's own time differs, the selected point shows both. A forged clock cannot move a point.
- Behind the marks, shaded bands show where the policy's rules keep points, labelled as a forecast.
- Gaps longer than the RPO are marked on the axis in caution with their length.
- A hold carries the hold icon, never the lock.
- An open anomaly or a revocation is a marked line on the axis, and everything after it is labelled "After the anomaly of 12 Dec".
- Below the axis: the selected point's words, its three evidence lines and its actions. Left and right arrows step through points, `Enter` opens the selected one.
- A table view of the same data is one action away and is the default on a phone.

| State | |
| --- | --- |
| Loading | Axis and bands at once, marks fade in |
| Empty | "No recovery points yet. First run: today 02:00." Or "Not visible", when the product may be hiding them |
| Failure | Cannot load: retry. Points whose repository is unreachable are drawn muted with that reason |
| Partial | Partial recovery points carry a caution dot on their glyph. A span where the inventory could not be read is hatched and labelled "Not known" |
| No permission | With the right to view metadata the marks are shown, and actions that need another right are disabled with it named |

### File browser

**Place** `/o/{org}/backups/{id}/browse/{session}`. **Ships** [G6][g6]. For a PBS backup also [G11][g11], because reading its file list is a privileged mode. **Job** find files inside a recovery point and restore or download exactly those. **Needs** browse sessions with pages and entry IDs; search and compare as jobs. Search over all recovery points is Phase 5 and is not shown before.

Every listing is work on a worker, so the browser is a session, not a file manager.

| Part | Rule |
| --- | --- |
| **Opening** | Starts a browse session with the states Opening, Ready and Ended. Opening says what it does: "Reading the index". An ended session offers "Open again" and keeps path and selection |
| **Header** | Which recovery point is open, its time and its proof, always visible. Once: "Opening a recovery point is recorded in the audit log." |
| **Folders** | Left a tree, right a table: name, size, modified, mode and owner. Both load in pages, in the server's order. Sorting is offered only when a folder is loaded completely, up to 1,000 entries. Above that there is a field "Names starting with", whose text is sent in the body of the request |
| **Path** | A breadcrumb in monospace, editable for pasting. **The path is never in the address.** It lives in the browse session on the server. The address carries the session and an entry ID that the session gave out. A link to a folder works for the same person while the session lives, and afterwards opens the recovery point with "Open again" |
| **Answers** | Every listing is contents. It is sent `private, no-store`, kept out of any cache that outlives the tab, and never written to a log |
| **Search and compare** | Each is a job with a limit on results, shown in Operations. Compare runs for the open folder and everything below it against a second recovery point. Its marks, in words and with a sign, appear when it has finished |
| **Selection** | Stored as paths. A folder has no known size, so the tray says "14 selected", with "Restore" and "Download". The review calculates the size |
| **Names** | Every name and path is [foreign text](#foreign-text) |

| State | |
| --- | --- |
| Loading | "Opening" with its phase. Folders load one page at a time, each with its own skeleton and a "Load more" row |
| Empty | An empty folder says "Empty folder". A search without matches says so and names the folder searched |
| Failure | Index unreadable, repository unreachable, session lost: the cause from Ark's code, and whether other recovery points of the resource are affected |
| Partial | Unreadable entries are listed in place with "Cannot be read" and are left out of any selection, with a count. A search that hit its limit says "First 500 matches" |
| Not possible | An encrypted PBS backup whose key Ark does not hold, and a VM disk without file restore, say why. They never show an empty tree |
| No permission | File names are contents. Without the right to release contents the page shows the recovery point's facts and "You may not view the contents of this recovery point", with that right named. Whether this person may restore it, and where, is the server's answer in the [recovery wizard](#recovery-wizard). The page promises nothing |

### Download

**Place** the tray of the file browser, and a recovery point's actions. **Ships** [G6][g6]. Parts of a PBS backup also [G11][g11]. **Job** hand contents to one person without leaving a link that works for anyone else. **Needs** nothing beyond the gate.

1. **Ask.** A sign-in from the last hour, and one warning: "These files can contain passwords and personal data. This download is recorded."
2. **Prepare.** A job builds the file. Operations shows it, and the person can leave the page.
3. **Ready.** One link: for this person, this file, once, for a few minutes. The page shows the time left. The right is checked again when the link is used, and the file is sent `private, no-store`.
4. **Used.** The link says "Used" and offers "Prepare a new link". An ended one says "Ended".
5. **Checked.** Ark compares what arrived with what was listed. A result it cannot check is "Outcome unknown", never "Downloaded": some products answer with an empty file and no error.

A whole PBS backup is offered as its parts, disks and configuration, never as one file. A disk shows its full virtual size before the download starts, with "This download cannot be resumed". The file arrives as an attachment and is never opened in the page.

| State | |
| --- | --- |
| Loading | Step 2 with the phase and the time running |
| Empty | A selection with nothing readable: says so and returns to the browser |
| Failure | The cause from Ark's code. A link used twice or by another person answers "This link no longer works" and is recorded |
| Partial | "412 of 420 files are in the archive", with the list of the rest. Preparing those again is a new download with its own sign-in check |
| No permission | Needs the right to release contents. Without it the action is disabled with that right named |

### Recovery wizard

**Place** Recovery, "Restore", the header button, and any recovery point. **Ships** [G6][g6] for files to a new place. Guests also [G11][g11], databases and namespaces [G14][g14]. **The group "Replace existing" needs [G2][g2] as well**, because G6 puts every restore over existing data behind it: until then the wizard has two groups, and the third is absent. **Job** restore the right thing to the right place without destroying anything by accident, and without running a backup's code where it can do harm. **Needs** the server's answer for each target.

A stage with five named steps. Started from a recovery point it opens at step 3.

1. **What**: search or browse to a resource. Recent and failing resources first.
2. **When**: the timeline. The newest complete recovery point that is restore tested is preselected and labelled as such, with its tested scope. If a newer point exists with less evidence, both are offered with their evidence and age. Nothing failed, missing or partial is ever preselected. **With an open anomaly or a revocation that is not closed**, the last complete point from before it is preselected when it is neither failed nor missing. When no such point exists, nothing is preselected. Later points are marked "After the anomaly of 12 Dec" and are chosen only on purpose.
3. **Which parts**: everything, or a selection in the file browser, or databases, or namespaces. When the chosen parts lie outside what the restore test covered, the step says so.
4. **Where**, in three groups, in this order:

| Group | Targets | What it takes |
| --- | --- | --- |
| **New**, the default | An empty directory the machine allows. A new guest. A temporary, isolated database server of its own. A temporary, isolated cluster of its own | "Release contents" on the source and "restore" on the target. A sign-in from the last hour |
| **Existing system, new name** | A new database on an existing server. A new namespace in an existing cluster | The same, and **a review**: Ark lists what the backup would run there, such as functions, extensions, roles and triggers, or privileged pods, cluster roles and webhooks. Someone who may restore over that system confirms it, for this recovery point and this target |
| **Replace existing** | The original path, guest, database or namespace | Its own right, a complete preview that this person may see in full, a new sign-in, the typed name of the target, a second person where the organization asks, and the machine's local policy. **For a database or a namespace also the review of the row above**, confirmed for this recovery point and this target: replacing runs the backup's code on a system that is in use |

5. **Review**: the restore preview.

- **New is not isolated.** Only three things are called isolated: the temporary database server, the temporary cluster and a restore test. They have no credentials from elsewhere and no network except to the person or test that uses them, and they are thrown away afterwards. A new directory or a new guest is new and nothing more.
- **A new guest** carries this text: "It is created switched off, with new network addresses for its cards. It still has the old IP addresses and services inside." **Starting it is a separate action** on the page of the restore, never part of the restore itself, and it suggests an isolated bridge first.
- **A new name is not a safe place.** The step shows the parent of every target: "New database `orders_check` on **db-prod-2**". The same parent is repeated in the review.
- **Download is not a target.** "Download instead" leaves the wizard for [Download](#download), which asks for the right to release contents and a sign-in from the last hour, and for no right on any target.
- **The server answers for each target.** Every target carries the server's answer for this person, this recovery point and this place: allowed, needs approval, or refused with the missing right. The interface never works out from a role what may be offered, and no page promises a target before the server has said so.
- **A review that cannot be shown blocks the operation.** The review of what a backup would run, and the lists of the preview, are contents. A person who may not see them cannot start an operation that needs them, and is told which right is missing.
- **With an open anomaly or a revocation that is not closed, only the group New is offered**, for every recovery point of that machine, also when the wizard was opened from a recovery point and starts at step 3. The other groups say: "This machine has an open anomaly. Restore to a new place and check the result." Ending the anomaly is its own action, in [alerts](#alerts).
- **The machine decides too.** Only directories that the local policy allows are offered. Where it forbids overwriting, "Replace existing" is disabled: "This machine does not allow it. Root can change `/etc/ark/agent.toml`."
- **A guest is replaced only when Ark can tell it is the same guest.** Without a matching identity on the backup and on the guest, only "New guest" is offered, with that reason.
- One sentence stands above the targets: "A restored system can still contain what broke it."
- A **restore test** is started from a recovery point, not from here. It goes to an isolated target that nobody can open, and it is the only restore that counts as proof.

| State | |
| --- | --- |
| Loading | Each step loads its own data; earlier choices stay visible in the stepper |
| Empty | A resource with no recovery point: "Nothing to restore from", with the reason if known. "Not visible" where the product may be hiding them |
| Failure | A step whose data cannot load keeps the wizard and offers retry. A target that fails its checks (too little space, name in use, machine offline) says so at the field and blocks only "Start" |
| Partial | Some selected items cannot go to the chosen target: they are listed, and the person continues without them or changes the target |
| No permission | The wizard opens for anyone who may see the resource, and each target says what the server answered for this person. A person for whom every target is refused sees the reasons and no "Start" |

### Restore preview

**Place** the last step of the wizard, and `/o/{org}/recovery/{id}` for the whole life of a restore: prepared, waiting, running, report. **Ships** [G6][g6]. The lines "will be overwritten" and "will be deleted" belong to replacing and come with [G2][g2]. **Job** show exactly what will happen, before it does. **Needs** a new agent order that compares a recovery point with a target, which needs a security review first. Until it exists, nothing can be replaced through the wizard.

One page, four blocks. **From**: resource, recovery point time, the three evidence lines with their scope, repository. **To**: the target in full, in monospace, with its parent system and who controls it. **Effect**: "1,204 files, 18.2 GiB will be written", then "312 files will be overwritten" and "0 files will be deleted"; the checks that passed on the target; an estimate of duration with its basis, or "No estimate". The numbers are shown to whoever may prepare this restore. Each one expands to its list only with the right to release contents, because file names are contents. **Not restored**: what this restore will leave out by rule, said before the start, from [not in this backup](#not-in-this-backup): "Owners and permissions will not be set. This machine does not allow it."

A warning block appears when it applies: the recovery point is not restore tested, or its data was never read in full; the chosen parts lie outside what the restore test covered; it is partial; it is from after an anomaly; the target is in production; services will stop; "Whoever controls this target can read the data."

The start button names the action: "Restore to new directory", "Overwrite vm-104". What it asks for comes from the [confirmation table](#confirmation) and from the server's answer for this exact target. Rights, target and approval are checked again when the restore starts. If the target changed in between, the restore does not start and says why.

**The report.** After the restore Ark compares the target with the recovery point. Everything that was left out is named, and the restore is then Partial: "420 of 420 files restored · owners not set". A new guest is reported as created and switched off; "Start guest" is its own action on this page, with the isolated bridge suggested.

| State | |
| --- | --- |
| Loading | The preview is calculated: a line says so. Start is disabled until it is complete |
| Empty | A selection that restores nothing ("0 files match") says so and returns to step 3 |
| Failure | The preview cannot be calculated: the reason. **Only files into an empty directory may continue**, labelled "Without preview". Nothing else starts |
| Partial | A preview complete for some parts gives counts as "at least" and names the unknown parts. **An incomplete preview never allows replacing** |
| No permission | A person may prepare a restore they cannot start: the button becomes "Request approval" or names the missing right. A waiting approval links to its page. An operation whose preview or review this person may not see in full cannot be started by them |

### Live transfer progress

**Place** `/o/{org}/recovery/{id}` for a restore, `/o/{org}/activity/jobs/{id}` for other jobs, and the Operations list. **Ships** [G4][g4], with the first job. A restore's page with [G6][g6]. Phase 1 has no event stream ([A10][a10]). The lines of a storage test are shown in the wizard, which asks again. **Job** show that work is progressing, how fast, and what went wrong so far, without showing values that do not exist. **Needs** one event stream per tab.

Header: what, from, to, started by whom, state. Tabs: Summary, Log.

| Part | Rule |
| --- | --- |
| **Progress** | A percentage, bytes and items only when the engine reports a total. Otherwise an indeterminate bar, the phase and the time running. Checks and prunes are of this kind |
| **Phases** | A restore: Read, Check, Copy to target. Other kinds use the phases their engine reports |
| **Current item** | **Not shown.** Revision 3 left this open. Revision 4 of the threat model settles it: Ark takes named fields from a program's output, which are counts, sizes, IDs and exit codes, and throws the rest away. It allows one live text, the log of a PBS or PVE task. A file name from a running restic job is neither, so the page shows counts and the phase. Showing one would be a new rule in G4, not a choice of this page |
| **Rate** | The sparkline starts when the page opens. Before three values it says "Measuring". A stalled rate replaces the time left with "No progress for 40 s" |
| **Waiting** | A queued job shows its reason from [why a job waits](#why-a-job-waits), with the thing it waits for and a link to it. Never a position in a queue |
| **Issues so far** | Counts of skipped and failed items while the job runs, with reasons from Ark's codes, and no names |
| **Cancel** | Says what it leaves behind. Before "Copy to target": "Nothing in the target was changed". After: what was written so far |
| **Log** | Its own tab: the job's messages, each a code with fields from the fixed list of [section 12](#12-components). No paths and no names. Raw program output is not kept. A running PBS or PVE task can show its own log live, by the rule in section 12 |

There is no pause. On completion the page becomes the report in place: no redirect, no celebration. The bar is drawn with `transform` and updates at most twice a second.

| State | |
| --- | --- |
| Loading | Header from the job record at once, live values when the stream connects |
| Empty | A planned job shows when it will run and in which time zone |
| Failure | The bar stops where it was, in danger. The reason is at the top, in plain words from Ark's error code, with the request ID. For a failed restore the page states what the target contains now. "Retry" appears only when the server reports both findings of the rule for [Unknown](#13-states), and it starts a new operation |
| Partial | "412 of 420 items restored", in caution. The list of the eight and the reason for each is part of the report and needs the right to release contents. Without it the page shows the numbers, and the reasons by count. "Retry failed items" starts a **new** restore of those items, with its own check of rights and its own confirmation. The second form, "420 of 420 files restored · owners not set", has no retry |
| No permission | A person who may see the job but not its contents sees progress, counts and messages. Messages hold no item names for anyone, and the lists of the report stay closed. Cancel is disabled with the reason |
| Disconnected | "Connection lost · Last report 02:14 UTC". Values freeze with that time. The banner does not say that the job continues |
| Unknown | "Outcome unknown", in caution, with the time of the last report. A late report is shown with its time when it arrives, and one for an attempt that was already replaced is history only. "Check again" asks the server to look at the real system. The target stays reserved meanwhile, and jobs that wait for it link here. No retry is offered until the server reports both findings of [section 13](#13-states) |

### Repository management

**Place** `/o/{org}/repositories` and `…/{id}`. A storage keeps its own page, see [Storage](#storage). **Ships** [G1][g1], which also needs [G4][g4]: creating a repository is the first time Ark starts restic. Checks [G5][g5]. Maintenance, prune and "Give up" [G7][g7]. A machine's access, the issuer and "Send this machine's backups to another repository" [G3][g3]. Locks and "Held by locks" [G9][g9]. Phase 1 has the storages alone, under the name Storage. **Job** know where the data is, how full and healthy each place is, and maintain it. **Needs** growth needs a daily storage history. Which recovery points a failed check affects needs a second check per snapshot.

List page with two levels: storages, each expanding to its repositories.

- **Storage row**: the row of [Storage](#storage), and with their gates a capacity bar, with "Held by locks" as its own part from G9, and abilities as words ("Versioning", and from G9 "Locks work here", or their absence in caution), the lasting warnings from its setup, credential state, state, last test.
- **Repository row**: the machine or source it serves, size stored and logical, recovery points, last check with its level and date, state. A repository that several machines share says so: "Shared by 3 machines. One compromised machine opens the backups of all."

Object page of a repository, tabs: Summary, Recovery points, Checks (history with level, result, duration, how much was read), Maintenance, Credentials, Settings.

- **Maintenance** shows prune runs and what stops them, in words: an open anomaly, a revocation that is not closed, a bucket whose owner is in doubt, a difference between Ark's list and the repository, a machine that can still write, no way back that was tried, no new backup since the last run, and an operation that is not tested for this version of restic. Two more can mean an attack, so each raises a Critical alert of its own and the row links to it: **an unknown key file or index was found**, and **an object was overwritten**. While maintenance runs, the tab says since when, that machines wait, and that checks from before it stop counting once data was rewritten. Where locks are in use it shows until when they are extended, and an alert when extending failed.
- **Credentials** shows the reader, the issuer and the maintenance identity, each stored when and by whom and last used, and one row for each machine's access with its way and its end, in the words of [section 14](#14-status-language). Never the values. **Rotate** is a short stepper for one identity, and all of it happens inside Ark: enter the new credential, test it for what it must and must not be able to do, switch, remove the old one. Both work until the last step. **No credential of the storage is ever sent to a machine.** A machine that writes directly holds only its own access, for its own repository and with an end. Ark issues a new one before the old one ends, and the row reads "Renewed 2 Mar, ends 14 Mar" or "Not renewed: machine offline since 1 Mar". A machine that writes through the gateway holds nothing, so it has nothing to renew.
- Actions: Check now, with a choice of level and the amount of data it will read; Test credentials; Rotate a credential; Send this machine's backups to another repository; Give up. The last two always need a second person, see the [confirmation table](#confirmation). "Retired" is a state the server reports for a repository that is no longer written to and still holds data.

| State | |
| --- | --- |
| Loading | Storage rows first, repository rows when expanded |
| Empty | "No storage yet. Ark needs a place to keep backups." with "Add storage" |
| Failure | Unreachable storage: danger row with the time of last contact and what is affected ("14 resources cannot back up"). **Stopped**: "Ark has stopped every request to this bucket until the operator decides", with no reason that names another owner. Ark stopping does not stop a machine's own credential, so the row lists every machine that can still write there, each until its end. **Damaged**: the failed check, and "All recovery points in this repository are in doubt" until a check of each one has run |
| Partial | A check that was ordered as a sample says how much it read and changes no proof: "Sample checked, 5 % read". A full read that stopped before its end is not a sample: its job is Failed or Outcome unknown, the page says how far it read, and nothing is shown as passed |
| No permission | Credentials tab absent without the right to manage repositories. Give up for a person without the right is absent, not disabled |

### Policy editor and retention change

**Place** `/o/{org}/policies/{id}`. **Ships** [G3][g3] + [G4][g4] for the schedule, longer retention and retention as a report. Intervals for checks and restore tests [G5][g5]. **Retention that removes, and every way to shorten it, [G8][g8] + [G2][g2].** A new place for copies [G2][g2]. Hooks [G12][g12]. **Job** set the rule, see what a change does before it happens, and make shortening slow. **Needs** the gates above. Until G8 is open for this combination the editor cannot shorten and retention removes nothing: the group says "Retention reports only", and the row "Shorter retention" of the table below is absent.

Tabs: Rule, Assigned to, Runs, History. The rule is one form in four groups.

| Group | Fields |
| --- | --- |
| **Schedule** | When it runs, in words, with the policy's time zone. Beside it the same time for the viewer when the zones differ |
| **Retention** | How long recovery points are kept, by age: "Hourly for 2 days, daily for 14 days, weekly for 8 weeks, monthly for 12 months". Wherever an agent writes, rules are by time only. "Keep the last n" is not offered there, because new backups with chosen times could push the good ones out. A second field sets how many good copies always stay, whatever their age; lowering it counts as shortening. **The organization's minimum stands beside each field**, and a value below it cannot be entered. The minimum is set in Settings, [Protection](#organization-management) |
| **Copies and checks** | Second copies, the interval for reading all data back, the interval for restore tests |
| **Hooks** | Names of hooks the machine allows. Its own right. Never a command |

**What changes** is a panel beside the form, calculated by the server before saving. It names recovery points, never a rule: "Nothing will be removed", or "37 recovery points would go", listed by resource and time, each with its proof.

| Change | What happens |
| --- | --- |
| Schedule, checks, longer retention, how often copies are made | Saved at once, as a new version of the policy |
| **A new or a different place for copies** | The button reads "Request approval". Whoever can read the new repository can read everything that is sent there, so this is the row "Send a machine's backups to another repository" of the [confirmation table](#confirmation) |
| **Shorter retention** | The button reads "Request approval". The request names the exact recovery points that would go. It has to be approved and then **planned** by the person who asked within 24 hours. From then: "Takes effect 4 Jan, 14:00. Everything is checked again then." |

- **Retention gets shorter in six ways, and each of them is this one change:** a shorter rule in this editor; assigning a policy that keeps for a shorter time, from any page; ending an assignment; deleting a policy; removing an override that kept longer; and lowering the organization's minimum. None of them is a plain row action. Each opens the same panel with the exact recovery points that would go, and the same request. "Assign policy" on a list saves at once only when the server says that nothing would go sooner.
- While a change waits, the policy page carries a banner with both rules, the one in force and the one waiting, the date, and "Cancel planned change".
- At the end of the wait Ark checks both people and the list again. If anything differs, the change does not happen. The page then says "Did not happen", with what differed, and that a new approval is needed. A change that is not carried out within its time after the wait reads "Lapsed".
- A change to the policy while one waits ends the waiting one. The editor says so before saving.
- The dates come from the server. In single-owner mode the request waits first and the change waits afterwards. The interface shows the dates it is given and computes none.
- Retention of a PBS datastore is PBS's own. For those resources the group reads "Kept by the rules of the PBS. Ark shows them and does not run them."
- **Until retention is switched on it only reports.** The policy page then shows "Retention would remove 37 recovery points" with the list, and removes nothing. Prune stays off for every repository that a machine can write to until its tests have passed.
- There is no "Pause policy". Stopping protection is not a plain change, and the data model has no such state.

| State | |
| --- | --- |
| Loading | The form at once with its saved values, the panel when the server has calculated |
| Empty | A policy assigned to nothing says so, with "Assign" |
| Failure | A save that is refused keeps the form and says which field or rule refused it. A panel that cannot be calculated blocks "Request approval" |
| Partial | A policy that applies to some resources with an override shows them: "3 resources keep longer than this policy" |
| No permission | Changing retention is its own right. Without it the group is read-only with that right named. No built-in role below owner has it together with deleting |

### Deletion

**Place** a selection in Backups, a recovery point, a machine, a repository. **Ships** [G7][g7], which opens for one version of restic with one provider at a time. The group "Need approval" and the action "Give up" also need [G2][g2]. A single snapshot in PBS also [G11][g11]. **Before G7 is in a release there is no way to delete a backup in Ark, and no "Delete" on any page.** **Job** remove exactly what was chosen, and nothing that must stay. **Needs** the server's answer for each recovery point.

Every way to delete asks the same check on the server. The dialog shows its answer, grouped:

| Group | Shown | Action |
| --- | --- | --- |
| **Can go** | "31 recovery points", each with resource, time and proof | "Delete 31 recovery points", in danger, after typing what the [confirmation](#confirmation) asks |
| **Need approval** | "2 recovery points", with the reason: more deletions by this person, in this repository or organization, than the limit of the period | "Request approval for 2", as its own request |
| **Refused** | "4 recovery points", each with the server's reason: on hold in Ark, needed by a recovery plan, one of the copies that must stay, nothing here has been verified yet, open anomaly, revocation not closed, owner of the bucket in doubt, Ark's list and the repository differ, deleting is not tested for this version | None |

- The dialog names exact recovery points. It never deletes by a rule or an age.
- **In a repository of Ark, deleting is maintenance of the whole repository**, and the dialog says so above its button: "While this runs, backups of web-01 wait. Afterwards Ark reads all data of this repository again. Until that has passed, no recovery point in it counts as integrity verified or restore tested. This can take hours, and your storage provider may charge for the reading.", with the amount of data the server gives.
- **A plan belongs to one repository and happens whole or not at all.** A selection across several repositories becomes one plan for each, and the dialog groups it that way.
- Afterwards the rows read **"Being removed"** and have no actions, until they are history. There is no "Undo".
- A hold and a deletion cannot both win. Whoever comes second is told: "A hold was placed first. Nothing was removed", or, for the hold, "Removal has already begun".
- The dialog says when the space comes back: "Space returns after the next maintenance. Locked versions keep their space until their lock ends."
- In PBS, Ark deletes single snapshots that passed this check, and nothing else.
- **The whole selection is judged together**, with everything other plans will still remove. Two deletions that would each leave one good copy and together none are not both allowed.
- **Deleting is off until its operation has passed its tests** for the version of restic, PBS or PVE in use. This is the second kind of closed from [phases and gates](#the-rule): the release has G7, and this installation's combination has not passed. Then the dialog shows only refusals with that reason. A release without G7 has no dialog at all.
- A removal that has started cannot be called off as if nothing happened. Its rows stay "Being removed" until the result is known.
- **What must stay** is counted four times: present, successful, integrity verified and restore tested copies. In each, the newest stays, and at least the policy's number of good copies. One copy that is both successful and verified always stays, so nothing can be deleted while nothing is verified. A partial backup does not count as successful.
- **Give up** is an action of its own with this name, for a machine, a repository or the last good copies of a resource. It is the only way below what must stay, always needs a second person, and never happens through retention or an ordinary deletion. It uses this dialog with one group and its own danger button, "Give up web-01".

| State | |
| --- | --- |
| Loading | "Checking 37 recovery points", then the groups |
| Empty | A selection where nothing can go shows only the other two groups, and no danger button |
| Failure | The check cannot run: nothing is deleted, with the reason and the request ID |
| Partial | By repository, never by recovery point: "web-01: 12 removed. db-01: nothing removed, a hold was placed first." A plan whose list changed before it began did not start at all: "Did not start: the list changed", with what changed, and it needs a new request. That is not the same as a plan that began and whose result is not known yet, whose rows stay "Being removed" |
| No permission | Without the right to delete, the action is absent |

### Approvals

**Place** `/o/{org}/activity/approvals` and `…/approvals/{id}`. **Ships** [G2][g2], which the roadmap plans for Phase 5 and "earlier if needed". Revision 3 put the objects into Phase 1. The baseline has none of them: no approver, no contact, no mode, no grant and no cancel link. Before G2 no action that needs a second person exists, so nothing is missing. **Job** let a second person see exactly what they agree to, and let anyone follow a request to its end. **Needs** mail, for the notices and the cancel link. Each kind of request arrives with its feature.

**List.** One row per request: what, in a sentence ("Shorten retention of Daily 14"), asked by, when, state, and the date that matters next. Filters: waiting for me, asked by me, state. The count on Activity is "waiting for me". States and words are in [section 14](#approval-states).

**The page of a request** shows exactly what is approved, and nothing is summarized away:

- the action, in a sentence
- source and target, by name as foreign text, and by ID
- the state before and after
- the version of the policy, credential or repository it names
- **the full list of affected recovery points**, as a paged table with resource, time and proof
- who asked, when, and until when it can be used

What a person can do there depends on who they are:

| Viewer | Sees |
| --- | --- |
| The person who asked | "Cancel request". Never "Approve", also not through a key or a second account of the same sign-in |
| An approver who may act | "Approve" and "Refuse". Approve opens a new sign-in, for this one decision |
| An approver in the wait after being named, after an account recovery, or after a reset of one of their sign-in methods | **"You can approve from 3 Jan, 09:10."** No button |
| Anyone else who may view | The request, read-only |

- **Approvers see every request of the organization in full**, also for projects they are not in: the action, the names, the IDs and the full list of recovery points, and never contents. Approvers are named people and not a role, so without this a request could reach nobody who may read it. The page says it to them: "You see this because you are an approver. You have no other access to this project."
- **After approval** the person who asked sees "Approved by Sam Ito. Use before 2 Jan, 14:00" and the action itself, such as "Delete 2 recovery points" or "Plan the change". It works once. Ark then checks that both people still have their rights and that nothing named has changed. After the wait of single-owner mode nobody has approved, so the words are "Ready. Use before 2 Jan, 14:00".
- **A list that changed ends the approval before anything runs.** The request reads "Stopped, needs a new approval", and nothing was removed. A result of "some removed" can only come from a plan that had begun, see [deletion](#deletion).
- **Stopped, needs a new approval** says what changed: "A hold was placed on 1 of these recovery points on 1 Jan."
- **Single-owner mode** has no "Approve". The wait starts when the channel of the independent contact has accepted the notice, and a notice that cannot be delivered starts nothing. The page lists every contact with what Ark knows about its notice, and no more: "Accepted for delivery 29 Dec, 14:00", "Sent, no answer from the mail server yet", "Not delivered". It never says that a person has read it, and one receipt never stands for all contacts. Above the list: "Waiting until 1 Jan, 14:00. Each contact can cancel until then." Nobody can shorten the wait, the author included. The contacts are those of the moment of the request, also when a contact is changed later.
- **Fewer than two approvers who can act** is a banner on this tab and in Settings: "Protected actions are stopped. Ark does not change to single-owner mode by itself. The operator of this Ark has a procedure for this, with 72 hours of waiting and a notice to every contact."

**The cancel link of a contact** opens `/cancel#{token}`, outside the shell and without a sign-in. The token is behind the `#`, so it is not sent when the page is requested and reaches no log of a proxy. The page is served with `Referrer-Policy: no-referrer`. Only the button sends the token, in the body of its request, and the server keeps it out of its request log. The page shows what the notice said: the organization, the kind of action, when it was asked and when it would take effect. It carries no names from machines. **Opening the page changes nothing**, because mail scanners open links. One button, "Cancel this request", does. Afterwards: "Cancelled 30 Dec, 08:12. A notice of this was sent to every contact." A link that is used, ended or unknown says "This link no longer works" and nothing else.

| State | |
| --- | --- |
| Loading | The header of a request at once, the list of recovery points in pages |
| Empty | "No requests." With the filter "waiting for me": "Nothing is waiting for you" |
| Failure | An approval that cannot be recorded changes nothing and says so, with the request ID |
| Partial | Does not apply: an approval covers all it names or nothing |
| No permission | A request for something the person may not see answers as not found, unless the person is an approver of the organization |

### Disaster recovery plans

**Place** `/o/{org}/disaster-recovery`, `…/{id}`, `…/runs/{id}`. **Ships** Phase 5. Every step is a restore and keeps [G6][g6], a drill is a restore test and needs [G5][g5], and a step that replaces something needs [G2][g2]. No gate names plans as such. **Job** prepare to rebuild a whole service in order, and prove by drill that the plan works and how long it takes. **Needs** the gates of its steps.

List: plan, what it covers, time goal, last drill with its result and measured duration against the goal, next drill due. A plan whose drill is overdue or failed is in caution or danger; a plan never drilled says "Never drilled" in caution.

Object page, tabs: Plan, Runs, Runbook. Plan is an ordered list of steps with their dependencies drawn as a simple left-to-right graph: the restore of each resource, its target, and the test that shows it works. Steps without a usable recovery point are flagged before any run. A recovery point that a plan needs cannot be deleted, and its row says "Needed by the plan Web shop". A run's page is a live checklist: each step with its state, its duration against its budget, and a total clock against the time goal.

- **Start drill** restores into isolated targets that nobody can open, and removes them afterwards.
- **Start recovery** is the real thing and is set apart. Before it starts, the page lists what each step will ask for: which steps replace something, which need a new sign-in and a typed name, which need a second person. Every step keeps the rules of the [recovery wizard](#recovery-wizard). A plan is no way around them: the run stops at a step that needs a person and says what it waits for.

| State | |
| --- | --- |
| Loading | List skeleton; the graph draws when steps arrive |
| Empty | "No recovery plans. A plan restores several resources in order and measures how long it takes." with "Create plan" |
| Failure | A run that failed: which step, why, what was restored before it, and what state the targets are in |
| Partial | A run where some steps passed: outcome "Partial" in caution, the total time is not reported as meeting the goal, and the plan is not counted as drilled |
| No permission | Viewing plans, starting drills and starting a real recovery are separate rights. Each disabled action names its right |

### 3-2-1-1-0 report

**Place** `/o/{org}/disaster-recovery/report`. **Ships** Phase 5. The column "zero errors" needs [G5][g5]. The credit for a lock needs [G9][g9] for that provider, and until then the column can be Met only by an offline copy. **Job** say for each resource how far it meets the rule, and never round up. **Needs** the same evidence as proof and locks.

A table, one row per resource or group, with five columns: three copies, two kinds of storage, one copy elsewhere, one copy offline or immutable, zero errors when read back. Each cell is one of three words, with an icon:

| Word | Meaning |
| --- | --- |
| **Met** | Measured, with what was measured and when |
| **Not met** | Measured, and it falls short, with what is missing |
| **Unknown** | Ark could not measure it. Never counted as met |

- The page opens with one sentence of counts: "Of 214 resources: 61 meet all five, 140 do not, 13 are unknown."
- "Immutable" follows the table in [holds and locks](#holds-and-locks). No storage provider has passed Ark's lock tests yet, so today no cell is Met because of a lock, and the page says why once. **The column can still be Met by an offline copy** that Ark has measured: a copy that Ark cannot reach most of the time, with the time of its last copy.
- "Zero errors" needs Integrity verified within the policy's interval. A check by another product does not count.
- A copy that Ark cannot reach most of the time shows the age of its last copy.

| State | |
| --- | --- |
| Loading | Header sentence last, when every row is in |
| Empty | No resources: the same steps as the overview |
| Failure | A column that cannot be calculated is Unknown for every row, with the reason above the table |
| Partial | Does not apply beyond Unknown |
| No permission | Covers only what the person may see, and names it |

### Alerts

**Place** `/o/{org}/activity/alerts` and `…/alerts/{id}`. **Ships** [G3][g3] + [G4][g4], with the first things that can fail by themselves: a job, a machine that stops reporting. Anomalies are Phase 5, and "End this anomaly" needs [G8][g8], because before it retention removes nothing. Notices by mail and webhook have no table yet. Phase 1 has no alert: what needs a person there is a row of the overview. **Job** tell a person that something needs them, and keep "I have seen it" apart from "it is over". **Needs** the gates above.

List: severity, what, the resource or object, since when, acknowledged by. Open alerts first. The title of an alert is written by Ark and never contains foreign text.

Two actions that must not be confused:

| Action | Does | Does not |
| --- | --- | --- |
| **Acknowledge** | Marks the alert as seen, with the person and the time | End anything. The alert stays open |
| **End this anomaly** | Lets retention and prune run again for this machine. Asks for a sign-in from the last hour and states the effect: "Retention for web-01 runs again. The 14 recovery points made since 12 Dec stay marked." | Remove the marks from those recovery points |

The page of an anomaly shows what was measured against the machine's history, in numbers, with the sentence "This is a warning, not proof of an attack." It names the last recovery point from before it and offers "Restore from before", which opens the wizard with that point and with new places only.

| State | |
| --- | --- |
| Loading | Skeleton rows |
| Empty | "No open alerts", and when the rules last ran |
| Failure | Cannot load: retry and request ID |
| Partial | An alert whose object is gone keeps its row, with "No longer exists" |
| No permission | Alerts of projects the person may not see are not listed and not counted |

### Organization management

**Place** `/o/{org}/settings/{page}`. **Ships** Phase 1 with eight pages, by [A2][a2], [A3][a3] and [A5][a5], taken over from Parcel with its rules. Six more pages wait for their gates. **Job** decide who may do what in this organization, and from G2 who is asked when it matters. **Needs** the baseline.

Settings uses a second-level list at the left. In Phase 1: General, Members, Invitations, Teams, Roles, Projects, Service accounts and API keys, Security. A later page takes its place in the list when its gate opens: Approvers, Contacts, Protection, Unattended grants, Recovery kit, Notifications.

| Page | Content | Ships |
| --- | --- | --- |
| **General** | The name of the organization | Phase 1 |
| **Members** | Person, whether a second step is set, roles by project, last active, state. **The last owner cannot leave or be removed**: "This organization needs an owner. Make someone else an owner first." **Another administrator stays.** By [A3][a3] an administrator is everyone who may manage members or roles, owners too, and before G2 nobody takes any right in any scope from another administrator. A change that only adds is allowed. The row of another administrator has no "Remove" and no change that leaves them with fewer rights, and reads "Administrator. Only this person can give these rights up." The own row has "Step down", except for the last owner. Where someone looks for a way to lock another administrator out, the page says what this release has: "If this account may be in the wrong hands, only its holder can act, with a new password. That ends their other sessions." | Phase 1 |
| **Invitations** | The invitations that nobody has accepted yet: address, role, who invited, state. **Invite** names an address and a role, and is for a signed-in person with the right to it and a sign-in from the last hour. Phase 1 sends no mail, so an invitation is a link, [shown once](#shown-once) to that person by [A5][a5], who passes it on by a way of their own, as in Parcel. The row then reads "Invited, link ends 14 Jan", with "Make a new link", which ends the old one and asks for the same sign-in, and "Revoke". The list never has the link. Nobody invites to a role with a right they do not have themselves | Phase 1 |
| **Teams** | Groups of members that roles are given to. A team only narrows or grants inside this organization. A team through which someone else is an administrator cannot be deleted, cannot lose that role and cannot lose that member by another person's hand | Phase 1 |
| **Roles** | The role editor states **what a role can do in total**, in sentences: "Can add and test storages." "Can read all contents of the project Web." **Every right of section 19 is in the editor from the first day**, as A3 asks, also those that nothing uses yet. They stand in a group of their own, under the line "No function of this release uses these rights", so that nobody reads a right as a feature. A right that the person does not have cannot be given: its box is off, with "You do not have this right yourself". Nobody can raise their own role. A role through which someone else is an administrator cannot be deleted, and the rights that make an administrator cannot be taken out of it: those boxes are off, with "Other people are administrators through this role." No built-in role below owner combines deleting with changing retention | Phase 1 |
| **Projects** | Projects with their members, roles and service accounts. The brief's "infrastructure groups" are projects. In Phase 1 nothing but access belongs to a project, and the page says so in its empty state. Deleting one asks for a sign-in from the last hour and says how many accesses and keys end with it. The controls of a project follow the rights that the person has in it, not those in the organization | Phase 1 |
| **Service accounts and API keys** | Service accounts with their roles by project. Keys: name, scopes, owner, last use, end, and "Revoke". **Making a key** is for a signed-in person with a sign-in from the last hour: a name, scopes that the maker has, and an end, which every key has. The key of a service account also needs the right to manage service accounts. The key is then [shown once](#shown-once) to the person who made it, by [A5][a5]. The dialog says: "This key can never do more than its owner. When the owner loses a right, the key loses it at the next request." A key cannot make keys, sign in, change members or roles, or add, change or test a storage, and the list of scopes does not offer these | Phase 1 |
| **Security** | Second factor for everyone, on or off, with a sign-in from the last hour. Before it is switched on, the page says how many members have none: they stay members and open nothing here until they add one. While an administrator has none it stays off, and the page names who that is | Phase 1 |
| **Approvers** | Its own page, not a role: the named list, for each person "May approve from …", who can act right now, and the mode with what each mode protects against. Being an owner does not make someone an approver. With it, Members gains "Freeze account", which ends the person's sessions and keys at once. A frozen approver stays on the list and still counts, and the dialog says so | [G2][g2] |
| **Contacts** | Who gets a notice of every request, each with the date it was confirmed. The independent contact of single-owner mode is marked and cannot be removed while the mode is on. **A contact is replaced, never edited**, because a changed address is no longer confirmed: the new one is added and confirmed first, and only then exchanged for the old one. The exchange takes the waiting time, with a notice to the old contact | [G2][g2] |
| **Unattended grants** | One row per grant: the key, the operation (release contents, restore to a new place, enroll listed machines), the exact sources, the exact destinations, uses left or rate, its end after at most 90 days, who created it, and whether that person still has the right. Every grant except one for enrollment releases contents and is created through an approval | [G2][g2], and [G6][g6] or [G3][g3] for what the grant allows |
| **Protection** | The organization's minimum: the shortest time a policy or an override may keep recovery points, and the smallest number of good copies. Raising it is saved at once. Lowering it is [shorter retention](#policy-editor-and-retention-change), with its approval and its wait | [G8][g8] |
| **Recovery kit** | See [recovery kit](#recovery-kit) | [G1][g1] |
| **Notifications** | The channels and who gets what | Phase 2, no table yet |

From G2, every change to approvers, contacts, waiting times or the mode, the removal of an administrator, and a reset of an approver's sign-in become a request that the approvers **as they were before the change** decide. Phase 1 has none of these. In it a change to members, roles and keys needs a sign-in from the last hour and nothing more, and a change that takes rights from another administrator does not exist at all.

| State | |
| --- | --- |
| Loading | Table skeletons per page |
| Empty | Projects: "Everything is in the default project. In this release a project holds access and nothing else." Teams and service accounts: "None." Each with its add action |
| Failure | A save that fails keeps the form and its entries, and says which field or rule refused it. A change that had to wait, and whose author lost the right, the membership or the session meanwhile, is refused and changes nothing: "You can no longer do this." A limit of A10 that is reached, for members or keys, names the limit |
| Partial | Several invitations made at once where some were refused: the list with a result for each address |
| No permission | Pages the person may not open are not in the list. A member sees their own access and who to ask |

### Instance administration

**Place** `/admin/{page}`. **Ships** Phase 1 with five pages, by [A2][a2] and [A5][a5], and with a sixth, Bucket owners, on the condition below. Four more wait for their gates. **Job** operate the Ark installation itself. **Needs** the baseline. There is no Updates page: until [G13][g13] a person installs the package of an agent, and Ark offers nothing.

**Bucket owners is conditional.** Only when #9 declares and authorizes the instance-administrator read in A1, A6 and A10. Otherwise omit it and its route. The right of the database user to read the table is not that permission. Today no rule grants the read, so the page is absent, with its item, its address and its strings. The refusal for members in [storage setup](#storage-setup) stays the same either way, and the record is changed only on the server.

Second-level list. In Phase 1: Organizations, Users, Sign-in, System, Audit, and Bucket owners after Sign-in when its condition is met. Later: Workers, Servers, Ark's own backup, Checkpoint. The area carries a persistent label "Instance" in the header so it is never mistaken for an organization's settings.

| Page | Content | Ships |
| --- | --- | --- |
| **Organizations** | Each organization with its name, its owners and the date it was made. From G2 its mode. From G4 whether it may use the shared workers: a switch for the operator, off until someone allows it. Without it and without a worker of its own, the organization's jobs wait and say why | Phase 1 |
| **Users** | Every account of the instance: name, address, the kinds of its sign-in methods, last active, and the organizations it belongs to | Phase 1 |
| **Sign-in** | The sign-in providers: name, address, state, and who may register. Adding or changing one is for people, with a sign-in from the last hour. Its secret is a write-only field. Its connection goes through the one client of A8 and fails with the one message of [connection errors](#connection-errors) | Phase 1 |
| **Bucket owners** | **Read-only.** The operator's record as the server holds it, in two parts. **Provider addresses**: which provider is behind an address. A bucket counts as unknown until its address belongs to a provider. **Buckets**: provider, the real bucket, and its owner, an organization or "Reserved for PBS", with when it was recorded and by whom. Above both, the operator's statement about the buckets of PBS with its date, or "Not stated yet. No storage can be saved." Buckets where Ark has stopped all requests are listed first and wait for a decision. **The page has no add, change or delete**, because A6 gives the record no route. It shows the commands that do these on the server. From G3 the real path of a disk and the zone in Parcel join the second part | Phase 1, on the condition above |
| **System** | The parts of the installation with state and version: the server and the database. `ARK_SECRET_KEY`: where it is loaded from, never the value, and the sentence of onboarding step 3. From G4 the workers and the backup engine join. "Kept outside Ark: stated by … on …" joins when a schema can store the statement | Phase 1 |
| **Audit** | The [audit log](#security-audit-logs) of the instance | Phase 1 |
| **Workers** | Zone, version, running and waiting jobs, last contact, the organization a worker is reserved for or "Shared", and whether it can isolate programs. A worker that cannot reads "Runs no jobs: isolation is missing", with what is missing, and takes nothing | [G4][g4] |
| **Servers** | The operator's record of connected products: product, every address of the one real server, "Dedicated to Northwind" or "Shared", and for a PBS the buckets it uses, each with who stated it and when. An address without a record cannot be connected by anyone, and two organizations cannot hold the same server as their own under two names | Phase 3 · [G11][g11] |
| **Ark's own backup** | Last run, proof, where it is kept. The kit for this repository must be outside Ark. Until the operator states that it is, the page reads "Not complete: the kit for Ark's own backup is not confirmed to be outside Ark" | [G1][g1] + [G4][g4] |
| **Checkpoint** | Where the checkpoint outside Ark is kept and its last position, or "No checkpoint is configured", with what Ark cannot say without one | Phase 2 at the earliest, no table yet |

| State | |
| --- | --- |
| Loading | Skeleton per page |
| Empty | One organization and one user after setup: the tables show them. Bucket owners, where it exists, without a record: "No bucket is recorded. Nobody can add a storage yet.", with the commands |
| Failure | Database unreachable: the system page still renders from what the server knows, and marks the rest "Not known" with the time |
| Partial | A sign-in provider whose check failed keeps its row with that result, and the other ways to sign in stay. From G4: workers on different versions, with which run which and what is blocked until they match |
| No permission | The whole area is absent from navigation for others, and its addresses answer as not found |

### Security audit logs

**Place** Activity, tab Audit, for the organization; Administration, Audit, for the instance. **Ships** Phase 1, by [A4][a4]. The export, and the comparison with a checkpoint outside Ark, come with #15 and have no table yet. **Job** answer who did what, to what, when, from where, and whether it was allowed. **Needs** the baseline.

A dense table, newest first: time with seconds and zone, actor, action as a stable verb, target, result, source address. An actor is a person or an API key in Phase 1, and a machine or a worker from their gates, each with its icon. Results are **Allowed, Refused, Failed** and **Unknown**, for work whose result never arrived. Refused, failed and unknown rows carry their status mark; allowed rows are quiet. Filters: actor, action, target, result, time range.

- The header says, once: **"Nobody can change or remove audit events in Ark. The operator of the server can."** There is no edit and no delete.
- **A refused attempt is a row.** A try at a sensitive route that the server refused is in the log with the result Refused, as A4 asks, and the filter "Refused" is the fastest way to see who tried what.
- **Work outside the database is two events, shown as one row**: the intent before and the result after, each with its time. In Phase 1 the one such work is the storage test. An intent without a result reads "Unknown", never as done, and the row says that nothing repeats it.
- From G3 the header also says what the log covers: "Covers the projects Web and Media." Events of other projects are left out, not shown with parts withheld.
- The inspector shows the event as labelled fields and as JSON in monospace, with the related storage, and later the related job or approval, as links. Every name is foreign text. An event holds names and IDs and never a secret.
- With #15: export as CSV or JSON for the current filter, itself an audited action. CSV cells cannot start a formula.

| State | |
| --- | --- |
| Loading | Header and filters at once, skeleton rows; older pages load on scroll with a visible "Loading older events" |
| Empty | Filters without matches: "No events for these filters." An audit log is never empty without filters |
| Failure | Cannot load: retry and request ID. With #15 and a checkpoint, a failed comparison is a danger banner that says from which event on the record cannot be trusted, and without one the header adds: "No checkpoint is configured. Ark cannot show that this log is complete." |
| Partial | A time range that reaches past the retention of the log says where the record begins. With #15: an export too large for one file is split and listed as parts |
| No permission | Reading the audit log is its own right. Without it the tab is absent, and in Phase 1 the destination Activity with it |

### Other destinations

The remaining navigation items are list pages built from the same parts. Each has the six states by the rules of section 13. None of them is in Phase 1 except the audit tab of Activity. [Storage](#storage) has its own brief.

| Page | Rows | Columns that matter | Primary action | Ships |
| --- | --- | --- | --- | --- |
| Protected resources | Resources, grouped by source or flat | Kind tile, source, policy, newest recovery point, proof, next run, state | Add source | [G3][g3] |
| Policies | Policies | Schedule in words with its time zone, retention, copies, check and restore-test intervals, assigned to, a waiting change, run strip | Create policy | [G3][g3] + [G4][g4] |
| Recovery | Restores and restore tests: prepared, waiting for approval, running, finished | What, from when, to where, who, state, duration | Restore | [G6][g6] |
| Agents | Machines | State, last report, version, clock offset, resources, running job | Add machine | [G3][g3] |
| Integrations | Connected products | Kind, address, state, which modes are on, rights found. Each product's page has the tab Credentials | Add integration | Phase 3 · [G11][g11] |
| Activity | Tabs: Jobs, Alerts, Approvals, Audit. A tab is there when its gate is open | Jobs: kind, resource, state, started, duration, size, by whom. A failed or missed backup links to its resource's timeline, where the last good recovery point is | None; rows are the content | Audit: Phase 1. Jobs [G4][g4], Alerts [G3][g3] + [G4][g4], Approvals [G2][g2] |

## 18. Writing

- Say what happened, then what to do. "The storage refused the credential. Replace it or test again."
- Name the thing. "Delete recovery point", "Overwrite vm-104". Never "Confirm", "Submit", "OK".
- No exclamation marks, no "Oops", no "successfully". "Restored 420 items" is enough.
- Numbers before adjectives: "3 failed", not "some failures".
- **An error has a cause in plain words from Ark's error code, what it affects, an action, and the request ID.** It never contains the raw message of a program. Raw program output is thrown away by Ark and is not there to show.
- **Say what is known and when.** "Last report 02:14 UTC", not "still running". "Not visible with these rights", not "none".
- **Say what Ark did, not what a person received.** "A notice was sent", or "Accepted for delivery 29 Dec, 14:00" when a mail server answered. Never "told", "reached" or "read".
- **Never promise what is not proven.** "Protected" means a policy applies and a recovery point exists. It does not mean restorable; that is what the evidence says. "Safe", "secure" and "guaranteed" are not used for backups. "Immutable" is used only by the table in [holds and locks](#holds-and-locks).
- **A word waits for its gate.** "Integrity verified" and "restore tested" with G5, "immutable" and "locked" with G9, "proven" with G10, each for the exact combination that passed. Before that the word is not written, also not with "not" in front of it. **Phase 1 writes none of the five**, see [words that Phase 1 does not use](#words-that-phase-1-does-not-use).
- **Never announce a later release.** No "coming soon", no "not available yet", no "in a future version". The one sentence of Phase 1 about what is missing says what this Ark does: "This Ark makes no backups yet. This release registers and tests storage."
- A statement by a person is written as one: "Stated by Dana Okafor on 12 Dec", never as a check that passed.
- Proposed limits from the threat model, such as 72 hours and 24 hours, are never written into fixed text. The interface shows the dates and periods the server gives.

## 19. Implementation

- **Tokens**: `packages/tokens/tokens.css`, generated from `tokens.json` by `bun run build` in `packages/tokens`. The script checks contrast first and writes nothing when a pair fails. No colour, size or duration is written by hand in a component. CI should fail when `tokens.css` or `contrast.md` differ from a fresh build; that workflow is outside the design packages and is requested in section 20.
- **Root attributes**: `data-theme="light"` or `"dark"`; without it the system setting decides. `data-density="compact"` for the compact rows. Touch sizes and reduced motion come from media queries inside the tokens, so components need no branches for them.
- **Components**: React Aria Components for behaviour, styled with tokens. No second component library beside it. As the feasibility review confirmed for `react-aria-components` 1.23.0: React Aria owns focus, keyboard, selection and virtualization, with `Virtualizer` and `TableLayout`. TanStack Table only describes columns. TanStack Virtual is not used. ADR 0001, accepted on 29 December 2026, names TanStack Router, Query and Table in a row of their own.
- **Tables**: the rules of section 12 are part of the component, not of each page: sorting only by the server, "select all" means loaded rows.
- **Live data**, from Phase 2: one event stream per tab for everything on screen, closed while the tab is hidden, with a fallback that asks every five seconds. The server checks the right for each event, and after the end of a session or a membership an open stream delivers nothing more of the organization.
- **Phase 1 has no event stream** ([A10][a10]). No answer is one, and the web app asks again: a page with a running storage test every two seconds *(proposed)*, every other page when it is opened, when its tab comes back and by its refresh control. A hidden tab asks nothing. Every asking counts against the limits of A10.
- **Session**, as in Parcel: the session is an `HttpOnly`, `Secure` and `SameSite` cookie, the app never reads, stores or logs a token, and it never sends an `Authorization` header. Every changing request carries the CSRF token and comes from the right origin ([A9][a9]). An answer `401` opens the sign-in dialog over the page and keeps the entries. If a different person signs in, all cached data and everything entered is dropped and the page loads again. An answer `403` reads the person's rights again.
- **Errors**: mapped by Ark's error code, never by text. The request ID can always be copied.
- **Content security policy**, as in Parcel: sent with a new nonce each time, with no inline script or style allowed, no foreign origin and no framing. Fonts and icons are served by Ark itself. The web package follows Parcel's review, section 3.8, for how Vite and React Aria receive the nonce.
- **Secrets shown once** follow [shown once](#shown-once): in component state only, the answer not cached, cleared when the dialog closes and before a sign-in dialog opens or the page leaves for a provider. In Phase 1 these are an API key, the secret of an authenticator app, recovery codes, the key of a service account and an invitation link. A form empties a secret field when it is sent, and the browser stores no secret ([A9][a9]).
- **Every answer with data of an account is `private, no-store`** ([A9][a9]), from Phase 1 on. From G6 that includes answers with contents: browse listings, previews and reports with names, and downloads. The app keeps them out of any cache that outlives the tab and out of error reports.
- **Surface.** The web app of a release has no address, navigation item, component or string for a feature whose gate is closed in that release. The list of its addresses lives in the repository beside the server's list, and a test compares the two with the real router, as `phase-1-surface` does for routes, task kinds and tables. A new address fails the build until [phases and gates](#phases-and-gates) names it.
- **Claims.** `web-no-claims` renders the pages of a new organization with one tested storage and searches them for the five words. The web package runs the same search over every string of a Phase 1 build, so that a word cannot hide in a state the rendered test does not reach.
- **Hostile names.** `web-hostile-names` puts names with scripts, line breaks and direction characters on every page. The one component for [foreign text](#foreign-text) is what makes that test pass, so no page renders a name another way.
- **Open gates come from the server.** From Phase 2 one answer lists what this installation can do, for its exact versions and providers, with the reason for each thing that is closed here. The app draws from it and holds no list of its own.
- **Addresses** hold Ark's IDs and fixed words only. No route has a parameter that takes a name or a path from a machine. The cancel page reads its token from the part behind the `#` and is served with `Referrer-Policy: no-referrer`.
- **Lint**: no `dangerouslySetInnerHTML`. No `<svg>` or `<path>` outside the icon registry, the proof glyphs, charts and the brand. No colour, size or duration literal in a component.
- **Icons**: one registry module generated from `@phosphor-icons/core`, see [`icons.md`](icons.md). The proof glyphs are read from `packages/brand/icons/proof`.
- **Fonts**: self-hosted WOFF2 with their licence files, `font-display: swap`. JetBrains Mono and its licence are not in the repository yet and arrive with the web package.
- **Review of every screen**: its six states and the shared states that apply, in light and dark, at 1440, 1024, 834, 768 and 390 px wide, with a mouse and by touch, judged with the icons that ship. It is looked at before it is called done.
- Onboarding, sign-in and the wizards are stages. Whoever builds them loads the `premium-onboarding` skill first.

## 20. Requests and open decisions

Per `AGENTS.md`, a review counts when its output is in `docs/design/reviews/`. Two exist for revision 1 and two for revision 2, and each ends with a response that lists every finding with what was done. [Review 3](reviews/astra-design-system-review-3.md) read revision 4, and its response lists what was done. Revision 4 was written against revision 5 of the threat model, which has its own [review 5](reviews/astra-threat-model-review-5.md). The feasibility review asks only for a check of M13 to M17 and of the wording of connection errors before #6 can close from its side. **Revision 4 moved M15 and M16 behind G1 and G2**, so that check now reads them as briefs for a later phase, and reads Phase 1 against the baseline. The next full review is of the first rendered screens, in both themes, at 1440, 1024, 834, 768 and 390 px.

### Settled by the threat model

The five points that revision 3 left for the author of the threat model, read against its revision 5.

| Point of revision 3 | Answer | From |
| --- | --- | --- |
| **How Ark hands out a secret that it has made** | **Settled for Phase 1.** A secret is shown once, in the answer that creates it. The person it belongs to sees an API key, the secret of an authenticator app and recovery codes. The authorized person who issues it, with a sign-in from the last hour, sees the key of a service account and an invitation link. A key is stored as a hash, has an end, and only a person makes one. This page has one component for it, [shown once](#shown-once), and making an API key is specified in [organization management](#organization-management). One smaller thing is still asked, 12 below | [A3][a3], [A5][a5] |
| **Mail in Phase 1** | **Settled: none.** The baseline has no contact, no confirmation and no notice, and it names two kinds of outgoing connection, storages and sign-in providers. An invitation is a link that is passed on by hand, as in Parcel. Request 16 is withdrawn from Phase 1 and belongs to G2 | [A8][a8], [A10][a10], [G2][g2] |
| **The first delivery before any contact is confirmed** | **Settled.** The gate lets the first delivery happen without a second person, once, while the organization has no repository. It asks for no contact, and contacts exist only from G2. Threat 20 still asks for a notice to all contacts, and the gate decides. The screen says who is told: with G2 closed, nobody, and the audit log. The whole delivery left Phase 1 with its gate. One new question came out of it, 13 below | [G1][g1] |
| **A short ID in place of a name that cannot be typed** | **Not answered.** Threat 7 asks for the typed name of the target, and G6 puts every restore over existing data behind G2 without a word about this. It stays as 4 below and blocks nothing before G6 and G2 | [G6][g6] |
| **A live file name from a running restic job** | **Settled: not shown.** Ark takes named fields from a program's output, which are counts, sizes, IDs and exit codes, and throws the rest away. It allows one live text, the task log of PBS or PVE. [Live progress](#live-transfer-progress) shows counts and phases. Whoever wants the name later asks for a rule in G4 | Threat 8, [G4][g4] |

### What the backend has to add

Until a row exists, the part of the interface that needs it is left out. The numbers are stable, because reviews cite them. Rows 25 to 33 are new in revision 4. Rows 6, 16 and 20 were asked for Phase 1 in revision 3 and are withdrawn from it.

**For Phase 1**

| # | Request | For |
| --- | --- | --- |
| 14 | A state for a storage where Ark has stopped all requests, given to the organization without the reason | Storage, status language |
| 25 | The storage test as lines that the page can ask for again while it runs: each of the twelve lines with its outcome, the facts it found, and for every test the full name of its test object, each version ID that the storage returned, and the delete marker with its version ID when it is known. Each answer that is missing after an interruption is given as unknown. The same fields are in the result event for the History. This needs no other request to the storage | Storage setup, Storage |
| 26 | The commands for the operator's record as text, for the address, the bucket and the organization that were entered | Storage setup. Bucket owners, where it exists |
| 27 | A read-only view of the operator's record for instance administrators, with the statement about the buckets of PBS. Only when #9 declares and authorizes the instance-administrator read in A1, A6 and A10. Otherwise omit it and its route. Question 15 below | Bucket owners |
| 28 | For each right of section 19, whether a function of this release uses it | Role editor |
| 29 | The kind of place `ARK_SECRET_KEY` is loaded from, never a value | Onboarding, System |
| 30 | A storage whose address was changed counts as not tested until a test has passed | Storage |
| 32 | Who stated that both policies deny `s3:BypassGovernanceRetention`, and when, kept with the storage. The Phase 1 schema has no column for it | Storage setup, Storage |
| 33 | For each member, whether they are an administrator in the sense of A3, and for each role and team, whether someone else is one through it. The page then offers no action that A3 refuses | Members, Teams, Roles |

**Behind gates**

| # | Request | For | Gate |
| --- | --- | --- | --- |
| 1 | An agent order that compares a recovery point with a target, with a limited answer. It needs a security review, because it is a new order | Restore preview, replacing | [G6][g6] + [G2][g2] |
| 2 | One answer for allowed, needs approval or refused, with reasons, before any protected action, for each recovery point or target and for the person who asks. It also says whether a retry may be offered: the program has ended or its credential was refused, and the real state was looked at | Confirmation, deletion, recovery wizard, retry | [G6][g6], [G7][g7]. "Needs approval" [G2][g2] |
| 3 | Browse sessions with pages, entry IDs that stand for a position so that no path is in an address, and search and compare as jobs | File browser | [G6][g6] |
| 4 | For each list: complete, limited or unknown | Not visible | Phase 3 |
| 5 | Timeline groups with a count and a worst state, and a stored proof value with an index. **And for each of the three facts its reason, date, method, scope and job**, so that "never tested", "test failed" and "ended by maintenance" can be told apart. The view of the sketch answers only yes or no | Timeline, proof bar, filters, the three evidence lines | [G3][g3] + [G4][g4], the facts [G5][g5] |
| 6 | One event stream per tab, with a right check for each event, which delivers nothing more of an organization after a membership or a session has ended. Withdrawn from Phase 1, which has none | Live progress, every live value | Phase 2, with the test that A10 asks for |
| 7 | A waiting retention change with the recovery points it names, for all six ways in which retention gets shorter. The sketch for later phases has it | Policy editor | [G8][g8] + [G2][g2] |
| 8 | A daily storage history | Growth, "full in about" | [G1][g1] |
| 9 | The five revocation steps with a state each, and for step 2 whether the end was a refusal that was seen or a date that passed | Machine page | [G3][g3] |
| 10 | A comparison of a machine's fingerprint on the server that does not return Ark's value | Machine enrollment | [G3][g3] |
| 11 | A way to report a cold restore to Ark. The sketch for later phases has the record | Recovery kit | [G10][g10] |
| 12 | **One exact written form of the recovery password**: one fixed alphabet without characters that look alike, separators that are part of the password, and a comparison that corrects nothing | Recovery kit | [G1][g1] |
| 13 | The date until which the policy keeps a recovery point, as a forecast | Backups, timeline | [G3][g3] + [G4][g4] |
| 15 | A check of single recovery points after a repository check failed | Repository management | [G5][g5] |
| 16 | **Mail**: sending a confirmation to a contact, an invitation and a notice, and an answer to "can this Ark send mail?". Withdrawn from Phase 1 | Onboarding step "Who approves", approvals | [G2][g2] |
| 17 | The operator's record of servers, asked before the first request, with one refusal for every cause. The sketch for later phases has the table `integration_servers` | Source wizard, PBS, databases, Administration | Phase 3 |
| 18 | What each backup and each restore left out, as codes with counts, and paths only for people who may release contents | Not in this backup | [G3][g3] + [G4][g4], restores [G6][g6] |
| 19 | Why a job waits, as a code with the thing it waits for | Jobs, live progress, health | [G4][g4] |
| 20 | Whether a worker or a machine can isolate programs, with what is missing, and the operator's switch that lets an organization use the shared workers. Withdrawn from Phase 1, which has no worker | Workers, machine page | [G4][g4] |
| 21 | For each contact of a request, what is known about its notice: sent, accepted for delivery, not delivered | Approvals | [G2][g2] |
| 22 | For the kit: counts across all generations that are still needed, given only with the right to manage encryption material, and the scoped and the complete export as two operations | Recovery kit | Exports [G1][g1], counts [G10][g10] |
| 23 | The first delivery as a task of the named custodian, done in that person's own session | Onboarding step "Recovery kit", recovery kit | [G1][g1] |
| 24 | The cancel page takes its token from the body of one request, and that request is kept out of the request log | Approvals | [G2][g2] |
| 31 | One answer that lists what this installation can do, for its exact versions and providers, with the reason for each thing that is closed here | Every screen behind a gate | With the first gate that opens |

The fixed segment `/o/` makes the review's request for reserved organization names unnecessary.

### Decided, waiting for the threat model

[Feasibility review 2](reviews/opus-design-feasibility-review-2.md#decision-connection-errors) decided how connection errors should be split. Both reviews ask that the screens show only today's rule until the threat model carries the new text, so the decision is written here and nowhere else on this page. **Revision 5 of the threat model does not carry it.** A8 and threat 13 still give the tenant one general error, so the decision keeps waiting.

| Address | What the person would see |
| --- | --- |
| **Recorded by the operator:** storages, and from their gates PBS, PVE, Kubernetes, databases | The one general message until three things are true. The operator has recorded the address, and the address that is really dialled is allowed. TLS is complete, with a checked certificate or a pinned fingerprint. The answer is one that the expected product gives. After that, a cause from a fixed list: credential refused, right missing by name, version not supported, bucket or database not found |
| **Typed in freely:** sign-in providers, and from their gates webhooks, ntfy, Gotify | Always the general message |

- "TLS required" is not in the list. It happens before the line. Revision 3 let an entry of the operator stand in for TLS on plain HTTP. A8 has no exception for plain HTTP, so that clause is gone.
- The text never comes from the product. The general message takes the same time for every cause, and the limit for tests counts both kinds.
- The review holds the proposed sentence for threat 13 and its test. The author of the threat model adds it, and the next security review looks at it.
- **Phase 1 meets this question in one place**, the [storage test](#storage-setup). Until the text exists, a line of the test says what the storage did: it did it, it refused, or it gave no answer, with the general message. A7 adds what Ark asked for itself, a version ID and the state of a lock. It never says "credential refused" or "bucket not found". Question 14 below asks which codes a tenant may see.
- Until then [connection errors](#connection-errors) applies everywhere, unchanged.

### Where the other pages disagree

The threat model has the baseline and the gates that the data model already linked to. That closes the largest difference of revision 3, what Phase 1 contains: this page now follows the baseline, and the approvers, the bootstrap and the accepted kit are behind G2 and G1. Two more are closed. The overview now rotates a storage credential on Ark's side only, and it names a directory as a storage "from Phase 2", which agrees with `kind = 's3'` in Phase 1.

**Revision 5 of the threat model listed two rows against this page** under "Outstanding": that first launch lets the server make a setup link, and that storage setup lacks the new parts of A7. Both were answered here, and review 5 of the threat model confirmed it. [First launch](#first-launch-onboarding) asks for the setup secret of the operator, and Ark makes none. [Storage setup](#storage-setup) has the refusal of a bucket without versions and of one with a default retention, the question about the lock, the second deny with its confirmation, and the versions that stay, and it no longer says "removes it again" or that Parcel is a storage like any other. The threat model has removed the two rows.

Five differences are left. Each line names what this page does until they are settled. In all of them it follows the stricter text and takes the result from the server.

| Question | One page says | Another says | This page |
| --- | --- | --- | --- |
| **A notice at the first delivery** | Threat 20: a notice to all contacts | G1: the first delivery needs no second person. Contacts exist from G2 | Follows the gate, as the threat model says it should. Tells nobody while G2 is closed, and says so on screen |
| The named person for the storage account | Threat 20: named before the first repository, as a part of Accepted | G1 does not name it. Phase 1 has no column for it. In the sketch `recovery_kits.accepted` does not include it, and `storages.account_access` can be empty | Asks for the person with the kit, behind G1, and shows the kit as "Not accepted" until one is named |
| Paths of the source in job messages | Sketch for later phases: a field for people with "view backup metadata" | Threat model: logs hold IDs, counts and states, and listing file names needs the right to release contents | Puts no path into a message. Lists of items are part of a report and need the right to release contents |
| A failed restore test and an earlier full read | Sketch for later phases: its view keeps `integrity_verified` after a failed restore test | Threat 19: a failed check takes both away | Shows the earlier pass as history only. A full read that passed after the failure counts again |
| Words for a hold and for a check by PBS | Threat model: "protected from deletion in Ark", "verified by PBS without key" | This page: "On hold in Ark", "Checked by PBS without key" | Keeps its own words, which promise less. The feasibility review asks the threat model to take them over |

### Outside the design packages

These were found in review and cannot be done from `packages/brand`, `packages/tokens` or `docs/design`:

1. **ADR 0001** names TanStack Router, Query and Table now, and was accepted on 29 December 2026. Nothing is left here.
2. **CI** should rebuild the tokens and fail on a difference. No workflow does it yet.
3. **Parcel** has the same clash between type and colour token names that Ark has removed. Its maintainers should be told.
4. **Third-party notices.** [`THIRD_PARTY_NOTICES.md`](../../THIRD_PARTY_NOTICES.md) at the root of the repository now carries Phosphor's MIT notice and names the two fonts that are in the repository. JetBrains Mono and its licence come with the web package, which adds its line to that file in the same change.
5. **The brief** names "Repositories" for Phase 1. The baseline answers with registered storages, and this page calls the destination "Storage" until G1. The threat model records this as decided.
6. **The web package** needs a list of its addresses in the repository and a test that compares it with the router, see [section 19](#19-implementation). That belongs to #10.

### Open, for the owner or the authors named

Points 1 to 10 keep their numbers from revision 3, because the responses in the review files cite them. Points 11 to 20 are new.

1. **What Phase 1 contains.** *Closed.* The baseline decides, and this page follows it.
2. **How Ark hands out a secret that it has made.** *Closed for Phase 1* by A5. What is left is 12.
3. **The first delivery before any contact is confirmed.** *Closed* by G1. What is left is 13.
4. **A short ID in place of a name that cannot be typed**, for the author of the threat model. Threat 7 asks for the typed name of the target before overwriting. Until decided, a target whose name cannot be typed is not replaced through Ark. Nothing before G6 and G2 depends on it.
5. **A live file name from a running restic job.** *Closed:* not shown.
6. **Shape and colour of the brand.** The owner selected [Rook and Patina](brand.md). Trademark clearance remains open.
7. **Stage styling.** How far the arch and the Patina gradient go on onboarding and sign-in, and whether stage buttons take the arch's curve, is left to the visual lead. This page fixes the structure of stages only.
8. **Navigation order and names**, for the owner. The brief's twelve items are all planned, regrouped by task, and each appears with its gate. In Phase 1 the item for storage reads "Storage", and with G1 it takes the brief's name "Repositories". If one name for good is preferred, "Storage" is the one that is true in every release.
9. **Words.** "Recovery point" replaces the brief's "snapshot", "machine" stands for a host with an agent, and the navigation item keeps the brief's name "Agents".
10. **Shortcuts** with a single key need testing with screen-reader users before they ship.
11. **The key of a service account and an invitation link.** *Closed* by A5, which names both. Each is shown once, in the successful answer that creates it, to the authorized person who issues it with a sign-in from the last hour. `secret-marked-everywhere` covers them.
12. **The enrollment token**, for whoever designs G3. The gate does not say how the token reaches the administrator. This page shows it once, as A5 does for a key. One sentence in G3 closes it. Nothing before G3 depends on it.
13. **A recovery password that is lost, or never typed back, while G2 is closed**, for the owner and the author of the threat model. G1 allows one first delivery and refuses a second, also under another generation number. Every later delivery and every new generation is behind G2, which the roadmap plans for Phase 5, "earlier if needed". So between G1 and G2 an organization whose custodian loses the password cannot get another, and an organization whose custodian never typed it back can never create a repository. The screen says this before the delivery. Whether G2 has to open together with G1 for this one action, or whether a delivery that was never accepted can be made void, is not answered. **This should be decided before Phase 2 builds the kit.**
14. **Which answers of a storage a tenant may see**, for the author of the threat model. A8 gives the tenant one general error, A5 keeps a code from a fixed list, and A7 tells a refusal by the storage from a missing answer. This page shows three outcomes for each line of the test. May a line say "credential refused" or "bucket not found" once TLS is complete and the storage has answered? The [decision](#decided-waiting-for-the-threat-model) of the feasibility review says yes and still waits for its text. Without it a person with a mistyped key sees only "refused".
15. **The operator's record in the web app**, for the author of the threat model. A6 gives the record no route that writes it. May instance administrators read it under Administration, Bucket owners? And may the wizard tell a member that the operator has not yet said which buckets a PBS uses, which names no bucket and no organization? *Answered for now:* no rule grants the read, so the page is [conditional](#instance-administration), and the refusal for members stays one text. If #9 brings the read, A10 has to name the one GET for instance administrators in the same change, and A1 has to check its roles.
16. **Things with a phase and no table**, for the author of the threat model. *Answered in part* by rule 7 of the gates in revision 5: an operation that no gate names does not exist until its own table stands in the threat model, before the first line of code. This page marks these "no table yet", and each still needs its table before its phase designs it: notices by mail and webhook, which the rule names itself; alerts as such; connecting a Proxmox server, where G11 says when the exception for versions, lists and states begins and not what the connection needs; the checkpoint outside Ark; the export of the audit log; recovery plans; and freezing an account, which threat 3 describes beside the approvers.
17. **The operator's statement about `ARK_SECRET_KEY`**, for the author of the data model. Revision 3 recorded it as "Stated by … on …". Phase 1 has no place to store it, so onboarding and the System page inform and record nothing. If the statement should exist in Phase 1, it needs a column or an audit event.
18. **What `/setup` may say**, for the author of the threat model. A2 refuses a claim with a wrong setup secret, with a used one and on a server that has none. May the page tell these apart, at least "This server has no setup secret"? And over plain HTTP: does the server serve a page that says so, or nothing? *Closed* by A2: one refusal for a wrong and an unset secret while the setup is open, and only "Already set up" once it is closed. Over plain HTTP the server refuses, and a page that says so need not exist.
19. **How far "an administrator stays" reaches**, for the author of the threat model. A3 forbids taking the rights of an administrator away from somebody else, and `administrator-stays` expects every route that changes members, roles or teams to be refused against another administrator. Is a change that only adds refused too, and does the rule cover rights that have nothing to do with managing members or roles? *Closed* by A3: every loss of a right in any scope is refused, also of rights without administration, and a change that only adds is not. This page leaves out the actions that reduce, and takes the rest from the server with request 33.
20. **What a storage test leaves, and the second deny**, for the authors of the threat model and the data model. A7 wants the page of a storage to name the versions that tests left, and to say that Ark did not test `s3:BypassGovernanceRetention`. The Phase 1 schema has a column for neither, so this page asks for both with requests 25 and 32. Every test adds versions that only the owner of the bucket can remove. Is there a limit, and may the page give that person the command to remove them?

[a1]: ../security/threat-model.md#a1-deny-by-default
[a2]: ../security/threat-model.md#a2-sign-in
[a3]: ../security/threat-model.md#a3-roles-service-accounts-and-keys
[a4]: ../security/threat-model.md#a4-audit-log
[a5]: ../security/threat-model.md#a5-secrets
[a6]: ../security/threat-model.md#a6-one-owner-for-each-bucket
[a7]: ../security/threat-model.md#a7-registering-a-storage
[a8]: ../security/threat-model.md#a8-one-way-out-to-the-network
[a9]: ../security/threat-model.md#a9-the-web-app
[a10]: ../security/threat-model.md#a10-nothing-else-exists-and-everything-has-a-limit
[g1]: ../security/threat-model.md#g1-first-repository-and-recovery-kit
[g2]: ../security/threat-model.md#g2-approvals-contacts-and-grants
[g3]: ../security/threat-model.md#g3-agents-and-their-access
[g4]: ../security/threat-model.md#g4-programs-that-ark-starts
[g5]: ../security/threat-model.md#g5-verification-and-restore-tests
[g6]: ../security/threat-model.md#g6-restores-and-downloads
[g7]: ../security/threat-model.md#g7-deletion
[g8]: ../security/threat-model.md#g8-retention-that-runs-by-itself
[g9]: ../security/threat-model.md#g9-immutability
[g10]: ../security/threat-model.md#g10-recovery-called-proven
[g11]: ../security/threat-model.md#g11-proxmox-beyond-metadata
[g12]: ../security/threat-model.md#g12-hooks
[g13]: ../security/threat-model.md#g13-updates-of-agents
[g14]: ../security/threat-model.md#g14-other-sources
