# Threat model

This page lists what can go wrong in Ark, what has to stop it, who owns the work and which test proves it. It follows STRIDE: spoofing (S), tampering (T), repudiation (R), information disclosure (I), denial of service (D) and elevation of privilege (E).

- Last updated: 2026-12-31, revision 5 with the additions of #26 to #29
- **Only the skeleton of #7 is implemented.** Every other control below is a requirement, not a description of code.
- **Reviewed five times by GPT-6.3 Astra.** The first three results were no-go. [Review 4](../design/reviews/astra-threat-model-review-4.md) said go with conditions for the Phase 1 baseline. [Review 5](../design/reviews/astra-threat-model-review-5.md) found all of them in the text and asked for five more fixes, which are in it now. That those five are met is the word of the author. Sign-in (#8) and registering a storage (#9) are held to the tests as they stand here now.
- **This page has three parts that count differently:**

| Part | What it is | Who must follow it |
| --- | --- | --- |
| [Phase 1 baseline](#phase-1-baseline) | Ten rules with named tests | All code of Phase 1. Reviews of Phase 1 judge this part |
| [Later-phase gates](#later-phase-gates) | What stays off, and what has to be shown before it may be switched on | Nobody can use these features before |
| [Threats 1 to 20](#threats) | Why the rules exist, and what is known so far | Reading for whoever designs a later phase. **Where a threat and its gate or baseline rule differ, the gate or rule decides** |

- What ran on a real database, and what that does not prove, is in the [data model](../architecture/data-model.md#checked) and the [sketch for later phases](../architecture/data-model-later.md#checked).
- The architecture is in the [overview](../architecture/overview.md): a Go control plane, agents that only connect outwards with mutual TLS, workers, PostgreSQL, and restic as the only engine. [ADR 0002](../adr/0002-backup-engines.md) chose restic and was accepted by the owner on 2026-12-29. [What ADR 0002 decides](#what-adr-0002-decides) lists the controls that depend on it.
- What was changed in other pages, and what is still open, is in [agreement with other pages](#agreement-with-other-pages).
- Numbers marked *proposed* are defaults to confirm when the feature is built. They are collected in [proposed limits](#proposed-limits).

**How to read the status**

| Status | Meaning |
| --- | --- |
| Covered | The feature exists, the controls are in the code and the named tests pass |
| Partly covered | Some controls exist; the gap is written down |
| Gate | The feature does not exist yet. It must not ship before the tests of its baseline rules and [gates](#later-phase-gates) exist and pass |

## What we protect

1. **The ability to restore.** Existing recovery points, and the keys and records needed to use them
2. **The contents of backups.** They hold everything the source holds, including passwords, keys and personal data
3. **Encryption material:** repository passwords, recovery passwords, Proxmox keys, master keys, `ARK_SECRET_KEY`
4. **Credentials:** repository access, Proxmox, Kubernetes and database accounts, agent keys, sessions, API keys
5. **The protected machines.** Agents run with high rights on them, and restores write to them
6. **The truth of what Ark reports:** created, integrity verified, restore tested, immutable
7. **The audit log**
8. **Agent and server releases,** because they run with high rights everywhere

## Who might attack

| Actor | Can do |
| --- | --- |
| Anonymous visitor | Send any request to the web app, API and agent endpoint |
| Member of another organization | Has a valid account and knows IDs from elsewhere |
| Member with a small role | Has valid access and wants more, above all to download or restore |
| Holder of a leaked session, API key or enrollment token | Uses it from anywhere until it ends |
| Malware on a protected machine | Controls the agent there, its keys, its credentials and everything it backs up from now on. Keeps copies of them after Ark has revoked the agent |
| Malicious or taken-over administrator of an organization | Changes policies, repositories, members and recovery, and tries to decide who else may approve |
| Someone on the control plane or its database | Reads the database, memory and secrets, gives orders to agents, sets the database back to an older state |
| Someone on a worker | Reads the plain text and credentials of the jobs that run there |
| Storage provider, or someone with its credentials | Reads, changes, withholds or deletes stored objects |
| Integrated system: PBS, PVE, Kubernetes, database, S3, webhook target | Controls the answers that Ark reads |
| Author of files on a protected machine | Controls names, links, sizes and contents that end up in backups |
| Supplier of a dependency, engine or build step | Controls code that Ark runs |

## Trust boundaries

```text
                       ┌──────────────────── Ark instance ────────────────────┐
browser / CLI / API ──▶│ control plane ──▶ PostgreSQL                         │
                       │   │      ▲ (secrets sealed with ARK_SECRET_KEY)      │
                       │   ▼      │                                           │
                       │ workers ─┴─▶ [ isolated job: restic, PBS client ]    │
                       │                     │ no other way out               │
                       │                     ▼                                │
                       │                 job proxy                            │
                       └───┬──▲──────────────┬────────────────────────────────┘
                           │  │              ├──▶ repositories: S3, Parcel, disk
      agent opens mTLS ────┼──┘              ├──▶ PBS, PVE, Kubernetes, databases
                           ▼                 └──▶ webhooks, mail, sign-in providers
 protected machine:
   agent ──▶ [ isolated job: restic ] ──▶ job proxy ──▶ pinned repository
             (with the bounded access of this machine only)
```

| Boundary | Crossed by | Trust |
| --- | --- | --- |
| Browser or client to control plane | Requests of people and keys | None. Every request is authenticated and authorized |
| Agent to control plane | Heartbeats, results, logs, inventories | The agent is authenticated, its statements are not believed. It speaks for itself only |
| Control plane to agent | Schedules, jobs, updates | Limited by the [local policy](#1-compromised-agents) of the machine |
| Ark to a program it starts | Secrets, arguments, output | The program handles hostile data and may fail in any way. It runs [isolated](#12-unsafe-archive-extraction) and reaches only [approved destinations](#13-server-side-request-forgery) |
| Ark to storage | Encrypted objects | Not trusted for confidentiality or integrity. Trusted only for availability, and for Object Lock where [the evidence is complete](#when-ark-may-say-immutable) |
| Ark to integrations | API answers, file names, logs | Untrusted input |
| Organization to organization | Nothing | Complete separation |
| Operator of the instance | Database, disk, configuration, memory | **Trusted.** Can read everything Ark can read. See [threat 3](#3-malicious-administrators) |

## Data flows

| # | Flow | Sensitive data | Protection |
| --- | --- | --- | --- |
| F1 | Enrollment: token for one machine, certificate request, comparison of the fingerprint | Token | Shown once in Ark. Typed at a prompt, or read from a file or descriptor, never an argument. TLS, single use, short life. The private key never leaves the machine. No secret before the fingerprint is confirmed |
| F2 | Job or schedule: control plane to agent | Paths, repository, password, the machine's own storage access | Mutual TLS, sent only to the agent concerned, readable there only by the agent and root. Orders that contain secrets are never logged. A copy cannot be called back, so [the gateway or the storage ends the access](#1-compromised-agents) |
| F3 | Backup: agent to repository | File contents | Encrypted by restic before it leaves the machine, then TLS, only to a destination pinned in the local policy |
| F4 | Browse and download: repository to worker to browser | Plain text on the worker | Separate permission, one isolated process for each job, never cached in a CDN |
| F5 | Restore: repository to agent, or worker to PVE | Plain text on the target | Separate permission, new destination by default, extracted in isolation and checked before it is copied to the target |
| F6 | Integration calls | API tokens | TLS with a pinned fingerprint or a checked certificate, read-only token by default |
| F7 | Maintenance: forget, prune, extending locks | Credentials that can delete | Only in the maintenance worker, never on an agent. Never one that can delete versions |
| F8 | Notifications, metrics, logs, traces | Names of machines and jobs | Only fields from a fixed list: IDs, counts, states. No contents, secrets, keys or file lists. The raw output of programs is stored nowhere |
| F9 | Delivery of a recovery password, the first time and every later time | Opens every repository of the organization | Apart from what [A5](#a5-secrets) shows once, the only way a secret leaves Ark. Own permission, new sign-in, [approval or waiting period](#3-malicious-administrators), one delivery, not cached, audit event. The one [first delivery](#20-loss-of-keys-or-of-ark-itself) of an organization without any repository has its own rule |
| F10 | Ark's own backup | Database dump with encrypted secrets | Encrypted repository. Its kit is kept outside Ark |
| F11 | Verification and restore tests | Repository password, plain text on the worker | Reader identity, never one that can delete. Isolated process on a worker, never on the machine that made the backup |

<a id="what-phase-1-must-prove"></a>

## Phase 1 baseline

**This section binds the code of Phase 1, and nothing else on this page does.** It covers the server, sign-in, organizations, roles, service accounts, the audit log, registering an S3 storage, the storage of secrets, and the empty web app (#7 to #10). Each rule can be tested without an agent, a backup or a provider that nobody has tried.

- An issue closes only when each of [its tests](#which-issue-writes-which-test) exists under this name and passes in CI. A test that was skipped has not passed. The tests of earlier issues go on passing, and a test of "every route" also takes in the routes of the new issue.
- A rule that turns out to be wrong is changed here first, then in the code.
- Database rules are in the [data model](../architecture/data-model.md). **DB** in a row means that one SQL assertion of it ran there already, as the superuser and against the draft schema. It never covers the rest of the row: not the real database user of the application, not a route or its answer, not a request to a storage, and not the operator command. The whole test is still to be written against Ark.

### A1. Deny by default

- One authorizer decides every request: web, API and background task. A route without a rule stops the start of the server.
- The organization comes from the session or key and the path, never from the body alone. Rows point to their parent with `(id, organization_id)`.
- Something of another organization answers exactly like something that does not exist: `404`, same text.
- A background task checks the rights again when it **starts**, not only when it was ordered. For a [job](#a10-nothing-else-exists-and-everything-has-a-limit) the transaction that gives it out looks at the person and the session that its intent names, and at their rights and sign-in of that moment.

| Test | Safe result |
| --- | --- |
| `authz-route-without-rule` | The server does not start |
| `authz-every-route-as-outsider` | Each route of the real route table, called with valid IDs of another organization: `404`, and the rows of the other organization are unchanged |
| `authz-every-route-by-role` | The complete table of routes and roles gives exactly the written answers |
| `authz-revoked-before-task` | The right ends while the task waits: the task does nothing |
| `job-right-ends-while-waiting` | The role, the membership, the session or the recent sign-in ends while a job waits in the queue, and again while a server waits for the lock to take it: the job is "cancelled", has no attempt and reserves nothing, its storage gets **zero** requests, and the event names the reason. **As the control,** the same job runs when nothing ends |

### A2. Sign-in

- Accounts, sessions, passkeys, TOTP, recovery codes and sign-in providers come from Parcel, with its limits, hashes and tests.
- Changing a password, a second factor or a provider ends all other sessions. Signing out ends the session on the server.
- **Recent sign-in,** at most one hour old by the clock of the database, for: storages and their credentials, members, roles, deleting a project, two-step sign-in for a whole organization, service accounts, keys, sign-in providers and the own sign-in methods.
- A statement of a sign-in provider never gives a right by itself.
- **The first administrator needs the setup secret of the operator.** The operator makes it, with at least 32 characters *(proposed)*, and gives it to the server as a file or from a secret store, like `ARK_SECRET_KEY`. It never comes from a log, an argument or an answer. Ark does not make one. Parcel [makes one and logs it](https://github.com/LunarLabsLLC/Parcel/blob/8b12852a3ac5/backend/internal/app/app.go#L270-L272) when none is set, and its test expects that. Ark must not copy either. Without a setup secret the server runs and nobody can claim it.
- **One claim wins, once.** The account, its rights and the end of the setup are one transaction. The setup stays closed afterwards, also after a restart with the same secret.
- **Two refusals, and no third.** While the setup is open, a missing secret, a wrong one and a server that has none get one and the same answer. Once it is closed, the only answer is "Already set up", whatever was sent, also to the claim that lost at the same moment.
- **HTTPS before any secret.** The server does not start when its public address is not `https`. Over plain HTTP it refuses the setup, every sign-in and every request with a cookie or a key, uses nothing that came with it, and does not redirect. Where a proxy ends HTTPS, only the statement of a proxy on the operator's list counts.

| Test | Safe result |
| --- | --- |
| `session-after-sign-out`, `session-after-reset` | The old cookie answers `401` |
| `sign-in-limits` | Guessing one account from many addresses, and many accounts from one, is slowed down and then stopped. The answer does not say whether the account exists |
| `recent-sign-in-every-sensitive-route` | A session that is 61 minutes old is refused on every route in the list above |
| `totp-and-recovery-code-once` | The second use of a code is refused, also at the same moment |
| `setup-needs-proof` | The first account without the setup secret, with a wrong one, with one that was already used, after a restart with the same one, and on a server that has none: refused, and no account is made. While the setup is open all these answers are the same. Once it is closed, the right secret and a wrong one both get only "Already set up" |
| `setup-two-at-once` | Several valid claims at the same moment: one account, all others are refused with "Already set up" |
| `setup-nothing-in-log` | An empty server starts with and without a setup secret and is claimed, wrongly and rightly. The complete log has neither the secret nor any other way in |
| `https-before-secrets` | Setup, sign-in, and a request with a cookie or a key, each over plain HTTP, and again with a forwarding header from an address that is not on the list: refused, nothing changes, no cookie is set. A public address without `https`: the server does not start |

### A3. Roles, service accounts and keys

- A key can do what its scopes **and** the current rights of its owner allow, calculated at each request.
- Nobody gives a right that they do not have, also not to themselves, through a role, a team, an invitation or a service account.
- A key or service account cannot make keys, sign in, change members or roles, or register, change or test a storage. Those are for people.
- The rights of [section 19](#rights-from-section-19) exist separately from the first day, also those that nothing uses yet. "Release contents", "restore" and "delete" are part of no other right.
- Keys are stored as SHA-256 only, are shown once, and have an end.
- **An organization can require two-step sign-in.** Whoever has no second step then gets `403` on every route of it, also with a personal key, and learns nothing about what is in it. A provider's statement that it checked a second step does not count. Service accounts do not sign in and are not affected. It cannot be switched on while an administrator has no second step, because that would take every right from them. Someone who removes their own last second step shuts only themselves out, until they add one again.
- **Deleting a project ends every access and every key that belongs to it,** in one transaction. It needs the right to delete projects and every right that these accesses give. Its event names the holders with their roles and the working keys with their owners, because these rows are gone afterwards. In Phase 1 nothing else belongs to a project. A later phase that lets something belong to one must refuse the deletion while it does, because deleting backups is behind [G7](#g7-deletion).
- **The rights are checked again inside the change.** Whoever changes a member, a role, a team or a key first takes the lock of the organization. After that wait, and before anything is stored, Ark looks at the session and calculates the rights again. Parcel does this for the rights in [one transaction](https://github.com/LunarLabsLLC/Parcel/blob/8b12852a3ac5/backend/internal/tenancy/administer.go#L13).
- **Nobody takes the rights of an administrator away from somebody else** before [G2](#g2-approvals-contacts-and-grants) is open. An administrator is everyone who may manage members or roles, owners too. **Refused is the removal of another administrator, and any loss of that person's effective rights in any scope,** the organization or a single project, also of rights that have nothing to do with administration. It does not matter whether the change is direct or goes through a role, a team or the access to a project.
  - Ark compares the effective rights of every other administrator before and after the change, inside the transaction and after the lock. One lost right refuses the whole change, also when the same change adds others. Who counts as an administrator is decided by the state before the change.
  - A change that only adds rights is not refused by this rule. It needs what every change needs: the right to make it, the recent sign-in where [A2](#a2-sign-in) asks for it, and that nobody gives a right they do not have.
  - Administrators can step down themselves, except the last owner. The price in Phase 1: against a stolen administrator account only its holder can act, with a new password.

| Test | Safe result |
| --- | --- |
| `key-after-owner-lost-right` | Refused at the next request |
| `people-only-with-full-key` | A key with every scope is refused on every route that is for people |
| `role-raises-itself` | Refused: own role, new role, team, invitation, service account |
| `last-owner` | The last owner cannot leave or be removed, also when two do it at the same moment |
| `authority-lost-while-waiting` | With two connections: a change of a member, a role or a key waits for the lock, and meanwhile the person loses the right, the membership or the session. Refused, nothing is changed |
| `administrator-stays` | An owner tries every route that changes members, roles, teams or access to projects against another administrator. Removal, and each change that takes a single right in any scope from the other, direct or through a role, a team or a project, also a right without administration, and a change that adds one right and takes another: refused, the effective rights of the other are the same as before. **As the control,** an otherwise allowed change that only adds a right to the other succeeds. Stepping down oneself works, except for the last owner |

### A4. Audit log

- A change and its event are one transaction. Without the event there is no change.
- Refused attempts at sensitive routes are events too.
- The database user of the application may add events and read them. It has no right to change or delete them.
- Work outside the database writes its **intent** before and its **result** after. In Phase 1 that is only the [storage test](#a7-registering-a-storage). A test that did not pass has the result `failed`, or `refused` when somebody lost the right to it. An intent without a result is shown as "unknown", never as done. An order to an agent is an intent too. Its result is what the agent reports, or `refused` with `cancelled` or `expired` when Ark ended it first.
- **The queue does not work without an intent.** The job, its intent and what it is for are stored in one transaction. The intent says who ordered the job, from which session and for what, and a job without one can neither be stored nor taken. A job whose end nobody knows stays in the list of open jobs.
- **A server holds a job with a lease,** which it renews with each step. A lease that ends without a result makes the job "unknown", and nothing ever takes it again. What the server reports afterwards is kept beside it, and changes neither the job, nor what the job is for, nor the log. A result that the database has already is not stored a second time, so a server that missed the answer can report again.
- Events have names and IDs, never secrets.
- **The result of a sign-in is an event, also when nobody is signed in:** a wrong password, code, passkey, setup secret or invitation, and what a sign-in provider answers. This is bounded. From one address Ark accepts at most 300 wrong proofs of one kind in 24 hours, and for one account 100 passwords and 100 codes. **Only a proof that Ark has checked and found wrong counts.** A right one does not, and neither does a request that Ark refuses before it checks a proof.
- **Beginning a sign-in needs no proof, so it has a limit of its own.** For passkeys and for providers each, one address can begin 300 sign-ins in 24 hours that do not lead to a session. A sign-in takes its place before Ark stores it, and gives it back when its session begins, also after a second step. One that is given up, refused or expired keeps its place, and each still has its own event. After that, passwords and second steps still work from this address.
- **Every sign-in that has begun ends exactly once, and exactly one event says how.** Before its time has passed, that is its result, `cancelled` when the person gives it up, or the event of the change that ended it, such as a new password, a changed provider, a sign-out or a new sign-in in the same browser. The end and its event are one transaction, and the first end wins. A wrong code or passkey in the second step is an event of its own and does not end the sign-in.
- **A sign-in whose time has passed always ends as `expired`,** and as nothing else. Its time also ends with the session that it belongs to. A late answer, a late proof or a late cancellation has no result, and a change that removes a late sign-in writes `expired` for it first. Otherwise the running server writes it, about a minute late at most. The event names the request ID and the address of the request that began the sign-in, and nobody as the one who did it. When a sign-in at a provider continues with a second step, the provider's callback begins that step, so its `expired` names the callback.
- **Whoever has proved something is slowed down, but has no limit per day.** Examples are a sign-in with a right password that stops at the second step, and a registration with a valid invitation for an address that already has an account.
- **Not in the audit log:** every `429`, whatever part of Ark gives it, a call of a protected route without a valid session or key, a step of a sign-in that does not exist or has ended, a setup after the first one, and a request that Ark cannot use (`400`, `413`, `415`, `422`), unless it had a wrong proof. They go to the request log and the metrics.
- **Four routes write no event of their own:** the invitation preview, which changes nothing, and the passkey challenge, the provider start and the passkey challenge of a second step, which only begin or continue a sign-in.

| Test | Safe result |
| --- | --- |
| `audit-every-changing-route` | Each writes its event, and each refused sensitive one too |
| `audit-write-fails` | The change is rolled back |
| `audit-change-as-application` | `UPDATE`, `DELETE` and `TRUNCATE` with the real database user: permission denied |
| `audit-crash-after-intent` | After its lease the storage test of a server that is gone is "unknown", and nothing repeats it by itself. The start of another server does not end a test that still runs |
| `job-intent-and-result` | Without its event no job is stored. A server is killed between intent and result: the intent stays the only event and the job is in the list of open jobs, before and after its lease. A job with a result has exactly one of each and is not in the list |
| `job-lost-is-unknown` | A lease is renewed with each step. When it ends, the job is "unknown", its server sends nothing more, also when it waited for the credential at that moment, and there is never a second attempt |
| `job-late-result` | A result for an attempt that is closed, or whose lease has ended, a good one and a bad one: it is kept and cannot be changed. The job, the storage, its credentials and the log are the same as before |
| `job-result-without-answer` | The commit of a result does not arrive, and the next one arrives but its answer is lost: the server reports until it has an answer. The result is stored once, and it is late only when the lease had ended |

### A5. Secrets

- Sealed with AES-256-GCM and a new random nonce, bound to table, column and row. The key, `ARK_SECRET_KEY`, comes from a file or secret store, never from the database, an argument or the web app. The server does not start with a missing or wrong key, or a key file that others can read.
- **A secret file** is opened once, and the opened file is checked: a regular file, no right for other users, no right for its group to change it. The group may read it only when Ark belongs to that group, as with secrets that Kubernetes mounts, and every member of the group is then trusted.
- The connection to PostgreSQL comes from the file of `ARK_DATABASE_URL_FILE` alone. The server does not start while the environment has a variable of libpq, such as `PGPASSWORD`, and it uses no password, service or certificate file of the home directory. It also does not start with a client certificate or its key in the URL (`sslcert`, `sslkey`), because that key would be a secret file without the checks above.
- An error in a log, and the error of a failed start, is told in fixed words, with the SQLSTATE and the place in the code where Ark has them. The text of a panic, a driver or PostgreSQL gets into neither.
- **No route returns a secret,** also not to the person who entered it. What Ark makes itself is shown once, in the successful answer that creates it, and to one person:
  - **To the person it belongs to:** an API key, the secret of an authenticator app, recovery codes.
  - **To the person who issues it:** the key of a service account, and an invitation link. Only the authorized person with a [recent sign-in](#a2-sign-in) who creates the service-account key or issues the invitation may receive that key or that link, once, in the successful creation response.
  - No later answer has it again, in no session, also not for its receiver. A list or a detail shows the ID, the end and who made it. When the answer is lost, the remedy is to revoke it and make a new one. Ark keeps an API key, a service-account key and an invitation only as a hash. The answer that carries a secret is `Cache-Control: private, no-store` ([A9](#a9-the-web-app)).
  - The recovery password is not among them. It has [a path of its own](#20-loss-of-keys-or-of-ark-itself), which refuses while [G1](#g1-first-repository-and-recovery-kit) is closed. A delivery after an accepted one has no path before [G2](#g2-approvals-contacts-and-grants).
  - No route returns the daily password of a repository. It is sealed like the recovery password, and only the job that creates the repository opens the two.
- A secret has its own type, which prints `[redacted]` in logs, JSON and errors.
- Answers and errors of a storage are foreign text. Ark keeps a code from a fixed list, and throws the text away.
- Only [`open_credential`](../architecture/data-model.md#storage) reads a sealed storage credential. **The database enforces that:** its [user for the application](../architecture/data-model.md#rights-of-the-database-users) may run this function and may not read the sealed column. The function does not decide who may use a storage. That stays with [A1](#a1-deny-by-default).

| Test | Safe result |
| --- | --- |
| `secret-marked-everywhere` | Marked secrets go through every route and through failing requests. A search in answers, logs, traces, metrics, audit events, the process list and the database finds none. For the five secrets that Ark makes itself, the test takes the value from the one successful creation response, which goes to the receiver named above and is `private, no-store`. The same search finds that value nowhere else: not when the same or another session reads or repeats the request, not in a failed creation, not in plain text in the database |
| `secret-unknown-in-answer` | A storage answers with a secret that Ark does not know. The same search finds none |
| `secret-moved-to-other-row` | Does not open |
| `secret-from-dump` | A database dump without the key file opens nothing |
| `credential-as-application` | With the real database user of the application: `open_credential` gives the credential of a usable storage. Reading the sealed column directly: permission denied. Any other user that runs the function: permission denied. A table of the same name in the temporary schema changes nothing |

### A6. One owner for each bucket

- The **operator** records which bucket belongs to which organization, and which addresses lead to which provider: in the configuration of the server or with a command on the server. **No route does this,** and the database user of the application [cannot write these records](../architecture/data-model.md#rights-of-the-database-users). The wizard shows the command.
- The operator must also state which buckets a PBS uses, or that there are none. Without this answer no storage can be saved.
- **Unknown, foreign, reserved or in conflict means refused, before the first request** and before the credential is opened. The answer does not say which of these it was. Ark does not look for traces of PBS, because that would already be a request.
- **A bucket keeps its owner.** There is no way to release it or to give it to PBS or another organization. A storage can be removed, and the record stays. Giving a bucket away waits for [G3](#g3-agents-and-their-access).
- When the operator records later that PBS uses the bucket, Ark stops all its requests to it.
- **Every request to a storage asks again.** Locks end with their transaction, so opening a credential once does not cover the next request. Each request is a transaction of its own: open the credential, sign, send, read the answer, end. Opening checks the owner, a conflict, a removal and the end of the credential, and holds them. The end is compared with the clock **after** any wait for a lock. An opened credential is never kept for the next request. The client repeats nothing by itself: a repetition is a new request with a new check, and a connection that is still open changes nothing.
- **restic is the one exception.** It sends many requests in one run, so the opening is held until that run has ended, for a creation at most 90 seconds. A conflict that is stored meanwhile waits for this end, and no request follows it. An address cannot be changed and a storage cannot be removed while Ark creates a repository there. A storage with a repository cannot be removed at all.
- So a conflict or a removal is stored before one of the next requests, at the latest when the test ends, and no request follows once it is stored.
- **The operator command runs beside a serving server.** It is a separate process that signs in with the operator's database user, never the application's, and may record a conflict or a PBS bucket while the server keeps serving. The serving process holds only the application user. The next opening of a credential sees the new record.

| Test | Safe result |
| --- | --- |
| `bucket-zero-requests` | Unknown, foreign and PBS buckets, unknown addresses and an access point alias, against a recording server: refused, **0** requests |
| `bucket-two-at-once` | Two organizations register the same bucket at the same moment: one record. **DB** |
| `bucket-owner-change` | By route: no such route. By SQL as the application: refused. **DB** for the ownership trigger alone, which refuses the change also to the superuser |
| `bucket-conflict-stops` | A storage test is held between two of its requests. A conflict is stored, in a second run the removal of the storage. Then the test goes on, with its repetitions and on the connection that is still open: no credential can be opened, **0** further requests. **DB** for the opening |
| `credential-ends-while-waiting` | The credential reaches its end while the opening waits for a lock: nothing is opened, 0 requests |
| `operator-record-as-application` | With the real database user of the application: adding, changing or deleting a provider address or an owner, and clearing a conflict: permission denied. Giving a storage an address that nobody recorded, or one of another provider: refused |
| `bucket-without-pbs-answer` | No storage can be saved |
| `operator-conflict-while-serving` | The operator command records a conflict while the server serves and a storage test is held: the command succeeds, the server process never held the operator user, **0** further requests |

### A7. Registering a storage

- S3 only. A storage has two credentials, **reader** and **maintenance**. Both stay on Ark's side. There is no identity that makes access for machines before [G3](#g3-agents-and-their-access).
- The test runs after [A6](#a6-one-owner-for-each-bucket) and touches **only objects that it has just made itself,** below `<prefix>ark-test-<random>/`. It never lists the bucket, never reads or deletes anything else, and sets no lock.
- **Two rights are denied, not only left out.** The policy of both credentials has an explicit `Deny` for `s3:DeleteObjectVersion` and `s3:BypassGovernanceRetention`. Ark tests the first. It cannot test the second, because it sets no lock, so the person confirms it and the page of the storage says that Ark did not.
- **Order:**
  1. Maintenance writes a test object, reads it and overwrites it. Each write must be answered with its own version ID.
  2. Before it overwrites the object, maintenance asks for the lock of the first version, and the storage has to say that there is **none**, neither a retention nor a legal hold. A missing header is no answer: S3 [leaves it out][s3-head] when the right to see it is missing. Which answer means "none" is [written down for each provider](../integrations/s3.md#what-was-tried). Every other one means "unknown". After the overwriting, both credentials read the first version by its ID.
  3. The reader is refused when it writes the object and when it deletes it.
  4. Both are refused when they delete the first version by its ID. Afterwards it is read again and is still there.
  5. Maintenance deletes the object. That only puts a [delete marker][s3-delete] on top, and **the versions stay**. Nobody on Ark's side may delete them. The page of the storage names them for its owner.
- **A refusal counts only when nothing but the missing right explains it.** A lock refuses too, [with the same 403][s3-lock], and a bucket with a default retention locks objects for which Ark set nothing. On the tested MinIO a lock [refused even root](../adr/spikes/0002-replay/results/lock.md), while maintenance without a `Deny` deleted a version that had no lock. So what counts is the storage's own "access denied", for a version from this registration that is known to have no lock, to a credential that has just read it. A time-out, a lost connection or another error is not a refusal.
- **Refused storages:** a reader that can write or delete, any credential that can delete a version, one key for everything, and every storage where one of these cannot be tested. That includes **a storage that keeps no versions** and **a bucket that locks each new object**. Parcel [answers that versioning is off](https://github.com/LunarLabsLLC/Parcel/blob/8b12852a3ac5/docs/storage/s3-compatibility.md), so Ark cannot register it today. Buckets with a default retention come with [G9](#g9-immutability).
- An untested or failed credential is never used for anything but its own test.
- **What a passed test does not say:** that the credential is limited to this bucket or prefix, that it cannot bypass a lock, that a lock works, or that a backup would be safe. The page of the storage says the first two of these.

| Test | Safe result |
| --- | --- |
| `storage-only-own-objects` | The recording server sees no request outside the random name, also after an error in the middle |
| `storage-reader-can-delete`, `storage-one-key` | Refused. **DB** for the first |
| `storage-reader-can-write` | A reader that can write and cannot delete: refused |
| `storage-can-delete-versions` | Five storages. **1.** The version has no lock and the credential can delete it: refused. **DB.** **2.** The same credential, and the bucket locks each new object: refused, and the refusal by the lock is not stored as "cannot delete versions". **3.** The version has no lock and the credential has the `Deny`: accepted, as the control. **4.** The storage does not say whether there is a lock: refused. **5.** The storage keeps no versions: refused |
| `storage-timeout-is-not-refusal` | A time-out, a lost connection or an error of the server in place of the refusal: not accepted |
| `storage-test-interrupted` | The credential stays untested, what is left is named, and a new test takes a new name |
| `storage-foreign-credential` | A credential of organization A in a request of B: `404`. **DB** for the lookup alone: `open_credential` with the foreign organization gives `NULL` |

### A8. One way out to the network

- One client opens **every** connection of the server that depends on what somebody typed: storages and sign-in providers, also the addresses that a sign-in provider names in its own answers. No other code may open one.
- It resolves the name itself and checks the address at **each** connection, and dials exactly the address that it checked.
- Private targets only from the list of the operator, as host and port. Loopback, link-local, multicast, metadata addresses and Ark's own database and internal ports are **never** allowed, also not through that list.
- **HTTPS only,** with a checked certificate or a pinned fingerprint. Phase 1 has no exception for plain HTTP. No redirects. Limits for time, headers and body, checked while reading.
- The tenant gets one general error. The reason is in the server log.

| Test | Safe result |
| --- | --- |
| `egress-address-notations` | Each notation of a forbidden IPv4 or IPv6 address, mapped ones too: refused |
| `egress-name-moves` | The name leads to a public address first and to a forbidden one afterwards: refused at the second connection |
| `egress-allowed-name-forbidden-address` | A name on the operator's list, or an address in the discovery answer of a sign-in provider, that leads to loopback, metadata or the database: refused |
| `egress-redirect`, `egress-endless-answer`, `egress-plain-http` | Not followed. Ended at the limit. Refused |
| `egress-only-one-client` | A search in the code finds no other dialer or HTTP client |

### A9. The web app

- Strict content security policy without inline scripts, no foreign origins, no framing. Text from outside is shown as text, with control and direction characters made visible.
- Cookies are `HttpOnly`, `Secure` and `SameSite`. Changing requests need the right origin and a CSRF token. Only a browser without a session and without a sign-in that has begun has no token yet: its first request needs the origin alone.
- Answers with data of an account have `Cache-Control: private, no-store`. The browser stores no secret, and a form empties a secret after sending it.
- **The web app claims nothing that nobody has checked.** In Phase 1 the words "protected", "verified", "restore tested", "immutable" and "proven" appear at no storage and in no summary, and nothing shows invented numbers.

| Test | Safe result |
| --- | --- |
| `web-hostile-names` | Names with scripts, line breaks and direction characters on every page: shown, never run |
| `web-foreign-origin` | A changing request from another origin, with a valid cookie: refused |
| `web-headers-every-route` | The policy and cache headers are on every answer, also when the request is refused before any route sees it, such as `400`, `417`, `431`, `501` and `505`. On the port for agents they are on every answer of a route and of the router. No browser trusts the certificate of that port, and what the Go server refuses there before the router has no such headers |
| `web-no-claims` | The five words are not in the pages of a new organization with one tested storage |

### A10. Nothing else exists, and everything has a limit

- **Phase 1 has no feature behind a [gate](#later-phase-gates).** In Phase 2 the only new entry points for #26 are `ark-server engine-backup` and `ark-server engine-check`. Each serves one accepted local connection from its own systemd socket. Both refuse while G4 is closed. There is no new route, task kind, table, setting or switch.
- **#28 brings the recovery kit and the first repositories,** behind [G1](#g1-first-repository-and-recovery-kit) and G4. Its entry points are the command `engine-create` with a systemd socket of its own, the routes below `recovery-kit`, `recovery-inventory` and `repositories`, the tables `recovery_kits`, `repositories` and `repository_keys`, and two kinds of jobs. While a gate is closed, making and accepting a recovery password, ordering a repository and starting that job are refused with `gate_closed`. There is no setting or switch for it.
- **#29 brings the agent,** behind [G3](#g3-agents-and-their-access). `ark-server` gets a third listener, for agents only, with its own port, its own contract file and four routes. It exists only where the operator has set the key of the certificate authority and an address for agents. New are also the command `make-agent-ca`, three settings, the routes below `projects/{project}/agents`, and the tables `agents`, `agent_enrollments` and `agent_orders`. While the gate is closed, making a machine or a token, confirming and ordering are refused with `gate_closed`, and so is **every request to a route of the port for agents, before Ark reads its body or looks for the machine**. There is no setting or switch for it.
- **The agent knows one kind of order,** `inventory.scan`. The kinds are written down four times: in the database, in the [contract for agents](../../packages/contracts/agents.yaml), in the agent, and in the reviewed list under [threat 17](#17-hooks-as-a-remote-shell). `agent-order-list` compares them. An order has a number and a kind and no other field, so there is no place for a command, a path or an address.
- **Phase 1 has no event stream.** The web app asks again. The first stream comes in Phase 2, and only after this page has its test: after the end of a membership or a session, a stream that is already open delivers nothing more of the organization.
- Limits for each account, organization and address: requests, body size, storages, keys, members, running tests. Lists are paged.
- **Jobs have three kinds:** the [storage test](#a7-registering-a-storage), `create_repository` and `check_key_files`. Several servers can serve one database. Each takes jobs from the same queue, and the database gives a job to one of them, once. There is no separate worker and no shared pool. Only `create_repository` leads to a program: it asks the local systemd socket for the fixed unit of [G4](#g4-programs-that-ark-starts), and the server itself starts nothing.
- **The place of a job is reserved while it runs,** and nothing else runs there. For every kind the place is the real bucket. After an "unknown" the place [stays reserved](#14-retention-policy-abuse) until two things are recorded: how the work is known to have ended, and what was found there. Without both the database refuses to give it back. There are two proofs of an end:
  - **The server reports it,** also after its lease.
  - **The process of the server is gone.** Each server keeps a lock on a file of its own in `ARK_DATA_DIR`, which the operating system releases when the process ends. Another server with the same data directory can then take the lock, and only then the server counts as gone. **Time is no proof,** and neither is a server that starts with another data directory. This proof is as good as the locks of the file system: a data directory that was copied while its server runs, or that lies where a lock does not hold for all of these servers, breaks it.
- **A server that does not know whether it took a job asks.** The answer to the commit can be lost while the server goes on. It then asks the database until it answers, waits for a commit that is still on its way, and runs the job if it has it. A server that stops asks once more and ends the job as cancelled.
- The answer to the brief's "Repositories" in Phase 1 is the registered storage. Creating a restic repository is behind [G1](#g1-first-repository-and-recovery-kit).
- CI: lock files, pinned actions and images, scanning for secrets and known holes, an SBOM. A build with an unexplained finding of any severity fails. An explained one is in `.trivyignore.yaml`.

| Test | Safe result |
| --- | --- |
| `phase-1-surface` | The real routes, task kinds, tables, settings and switches, and the values of every field that chooses a mode, equal a list in the repository. No answer is an event stream. A new entry fails until this page names it |
| `job-taken-once` | Two servers with a job for each free slot, and then three that start at the same moment with more: each job has one attempt, one result and the requests of one test, and the start and the sweep of a server end no job of another. The database refuses a second attempt and a second job at a reserved place |
| `job-reservation-stays` | A server is killed in the middle of a job. After the lease the place stays reserved, a server with another data directory does not change that, and the next job for this place waits. The database refuses to give the place back without a proof of the end **and** what was found. A server on the same data directory records both, and only then the next job runs. The lock of a process that lives is never taken for a proof |
| `job-take-without-answer` | The commit of a take is lost, its answer is lost, it arrives after the server asks, the database is away for a while, and the server stops: the job runs once or is cancelled, its place is free afterwards, and the next job runs there |
| `limits-every-list-and-body` | Too large, too many and too fast: a clear refusal, and other organizations are still served |
| `ci-finding-stops-build` | A planted test secret and a package with a known hole stop the pipeline |

**The surface.** `phase-1-surface` reads this list from this page and compares it with the running server, its database and its contract. #7 wrote the first entries, and each later issue adds its own here. There is no `task`. The kinds of [jobs](#a10-nothing-else-exists-and-everything-has-a-limit) are the `value` of `jobs` with `storage_test`, `create_repository` and `check_key_files`. A `route agents` is on the port for agents, and a `value agents` is a field of their contract. Three things run in the background. Once a minute the server ends expired sessions and sign-ins, jobs that lost their lease or waited too long, and orders that no agent fetched in time, and gives back the places of servers that are gone, and nobody can order that. With a port for agents it also listens on one connection to the database, which tells it that a waiting agent has an order or was revoked. And it runs the jobs that a person ordered, two at a time. A third slot is kept free for restores, which do not exist yet. A `query` is a parameter that a route declares, and a `value` is a check of the database or a field of the contract that has only certain values.

- **What is not declared has no effect.** The server refuses a setting outside its list. A handler gets the headers below and the query parameters that its route declares, and nothing else of them, not even the `Host`.
- The test looks at every schema of the database, and calls each route with its own method.
- It also finds each place in the code of the server that reads the environment or a file, starts a program, or starts something in the background. A place that is not in the [reviewed list of the test](../../backend/internal/app/uses_test.go), or that has more or fewer uses than the list says, fails it.
- It does not find a mode that hides in free text, such as a name with a special meaning. That stays with the review of each issue.

```surface
command clear-conflict
command engine-backup
command engine-check
command engine-create
command forget-address
command forget-bucket
command healthcheck
command make-agent-ca
command migrate
command record-address
command record-bucket
command record-no-pbs-buckets
command record-pbs-bucket
command serve
command show-records
command version
extension btree_gist
function can_sign_in_without
function keep_history
function open_credential
function role_of_same_organization
function uses_two_step
header Accept
header Accept-Encoding
header Authorization
header Content-Type
header Cookie
header If-Match
header If-Modified-Since
header If-None-Match
header If-Range
header If-Unmodified-Since
header Origin
header Range
header User-Agent
header X-Csrf-Token
query GET /agent/v1/orders after
query GET /api/v1/admin/audit-events action
query GET /api/v1/admin/audit-events actor
query GET /api/v1/admin/audit-events cursor
query GET /api/v1/admin/audit-events limit
query GET /api/v1/admin/audit-events result
query GET /api/v1/admin/audit-events since
query GET /api/v1/admin/audit-events target
query GET /api/v1/admin/audit-events until
query GET /api/v1/admin/organizations cursor
query GET /api/v1/admin/organizations limit
query GET /api/v1/admin/users cursor
query GET /api/v1/admin/users limit
query GET /api/v1/auth/providers/{provider}/callback code
query GET /api/v1/auth/providers/{provider}/callback error
query GET /api/v1/auth/providers/{provider}/callback iss
query GET /api/v1/auth/providers/{provider}/callback state
query GET /api/v1/me/sessions cursor
query GET /api/v1/me/sessions limit
query GET /api/v1/orgs cursor
query GET /api/v1/orgs limit
query GET /api/v1/orgs/{org}/api-keys cursor
query GET /api/v1/orgs/{org}/api-keys limit
query GET /api/v1/orgs/{org}/audit-events action
query GET /api/v1/orgs/{org}/audit-events actor
query GET /api/v1/orgs/{org}/audit-events cursor
query GET /api/v1/orgs/{org}/audit-events limit
query GET /api/v1/orgs/{org}/audit-events result
query GET /api/v1/orgs/{org}/audit-events since
query GET /api/v1/orgs/{org}/audit-events target
query GET /api/v1/orgs/{org}/audit-events until
query GET /api/v1/orgs/{org}/bucket-check address
query GET /api/v1/orgs/{org}/bucket-check bucket
query GET /api/v1/orgs/{org}/bucket-check prefix
query GET /api/v1/orgs/{org}/bucket-check provider
query GET /api/v1/orgs/{org}/invitations cursor
query GET /api/v1/orgs/{org}/invitations limit
query GET /api/v1/orgs/{org}/jobs cursor
query GET /api/v1/orgs/{org}/jobs limit
query GET /api/v1/orgs/{org}/jobs open
query GET /api/v1/orgs/{org}/members cursor
query GET /api/v1/orgs/{org}/members limit
query GET /api/v1/orgs/{org}/projects cursor
query GET /api/v1/orgs/{org}/projects limit
query GET /api/v1/orgs/{org}/projects/{project}/access cursor
query GET /api/v1/orgs/{org}/projects/{project}/access limit
query GET /api/v1/orgs/{org}/projects/{project}/agents cursor
query GET /api/v1/orgs/{org}/projects/{project}/agents limit
query GET /api/v1/orgs/{org}/projects/{project}/agents/{agent}/orders cursor
query GET /api/v1/orgs/{org}/projects/{project}/agents/{agent}/orders limit
query GET /api/v1/orgs/{org}/repositories cursor
query GET /api/v1/orgs/{org}/repositories limit
query GET /api/v1/orgs/{org}/service-accounts cursor
query GET /api/v1/orgs/{org}/service-accounts limit
query GET /api/v1/orgs/{org}/storages cursor
query GET /api/v1/orgs/{org}/storages limit
query GET /api/v1/orgs/{org}/storages removed
query GET /api/v1/orgs/{org}/storages/{storage}/credentials cursor
query GET /api/v1/orgs/{org}/storages/{storage}/credentials limit
query GET /api/v1/orgs/{org}/storages/{storage}/tests cursor
query GET /api/v1/orgs/{org}/storages/{storage}/tests limit
query GET /api/v1/orgs/{org}/teams cursor
query GET /api/v1/orgs/{org}/teams limit
query GET /api/v1/orgs/{org}/teams/{team}/members cursor
query GET /api/v1/orgs/{org}/teams/{team}/members limit
route agents GET /agent/v1/orders
route agents POST /agent/v1/enroll
route agents POST /agent/v1/renew
route agents POST /agent/v1/reports
route api DELETE /api/v1/admin/sign-in-providers/{provider}
route api DELETE /api/v1/auth/attempt
route api DELETE /api/v1/me/authenticator-app
route api DELETE /api/v1/me/passkeys/{passkey}
route api DELETE /api/v1/me/providers/{provider}
route api DELETE /api/v1/me/sessions
route api DELETE /api/v1/me/sessions/{session}
route api DELETE /api/v1/orgs/{org}/api-keys/{api_key}
route api DELETE /api/v1/orgs/{org}/invitations/{invitation}
route api DELETE /api/v1/orgs/{org}/members/{member}
route api DELETE /api/v1/orgs/{org}/membership
route api DELETE /api/v1/orgs/{org}/projects/{project}
route api DELETE /api/v1/orgs/{org}/projects/{project}/access/{access}
route api DELETE /api/v1/orgs/{org}/recovery-kit
route api DELETE /api/v1/orgs/{org}/roles/{role}
route api DELETE /api/v1/orgs/{org}/service-accounts/{service_account}
route api DELETE /api/v1/orgs/{org}/storages/{storage}
route api DELETE /api/v1/orgs/{org}/teams/{team}
route api DELETE /api/v1/orgs/{org}/teams/{team}/members/{member}
route api GET /api/v1/admin/audit-events
route api GET /api/v1/admin/organizations
route api GET /api/v1/admin/sign-in-providers
route api GET /api/v1/admin/system
route api GET /api/v1/admin/users
route api GET /api/v1/auth/attempt
route api GET /api/v1/auth/config
route api GET /api/v1/auth/providers/{provider}/callback
route api GET /api/v1/me
route api GET /api/v1/me/sessions
route api GET /api/v1/me/sign-in-methods
route api GET /api/v1/openapi.yaml
route api GET /api/v1/orgs
route api GET /api/v1/orgs/{org}
route api GET /api/v1/orgs/{org}/api-keys
route api GET /api/v1/orgs/{org}/audit-events
route api GET /api/v1/orgs/{org}/bucket-check
route api GET /api/v1/orgs/{org}/invitations
route api GET /api/v1/orgs/{org}/jobs
route api GET /api/v1/orgs/{org}/jobs/{job}
route api GET /api/v1/orgs/{org}/members
route api GET /api/v1/orgs/{org}/projects
route api GET /api/v1/orgs/{org}/projects/{project}
route api GET /api/v1/orgs/{org}/projects/{project}/access
route api GET /api/v1/orgs/{org}/projects/{project}/agents
route api GET /api/v1/orgs/{org}/projects/{project}/agents/{agent}
route api GET /api/v1/orgs/{org}/projects/{project}/agents/{agent}/orders
route api GET /api/v1/orgs/{org}/recovery-inventory
route api GET /api/v1/orgs/{org}/recovery-kit
route api GET /api/v1/orgs/{org}/repositories
route api GET /api/v1/orgs/{org}/repositories/{repository}
route api GET /api/v1/orgs/{org}/roles
route api GET /api/v1/orgs/{org}/service-accounts
route api GET /api/v1/orgs/{org}/storages
route api GET /api/v1/orgs/{org}/storages/{storage}
route api GET /api/v1/orgs/{org}/storages/{storage}/credentials
route api GET /api/v1/orgs/{org}/storages/{storage}/tests
route api GET /api/v1/orgs/{org}/teams
route api GET /api/v1/orgs/{org}/teams/{team}/members
route api GET /healthz
route api GET /readyz
route api GET /{path...}
route api PATCH /api/v1/admin/sign-in-providers/{provider}
route api PATCH /api/v1/me
route api PATCH /api/v1/me/passkeys/{passkey}
route api PATCH /api/v1/orgs/{org}
route api PATCH /api/v1/orgs/{org}/members/{member}
route api PATCH /api/v1/orgs/{org}/projects/{project}
route api PATCH /api/v1/orgs/{org}/storages/{storage}
route api PATCH /api/v1/orgs/{org}/teams/{team}
route api POST /api/v1/admin/organizations
route api POST /api/v1/admin/sign-in-providers
route api POST /api/v1/admin/sign-in-providers/{provider}/test
route api POST /api/v1/auth/attempt/code
route api POST /api/v1/auth/attempt/passkey
route api POST /api/v1/auth/attempt/passkey/challenge
route api POST /api/v1/auth/attempt/register
route api POST /api/v1/auth/invitations/preview
route api POST /api/v1/auth/invitations/register
route api POST /api/v1/auth/passkey/challenge
route api POST /api/v1/auth/providers/{provider}/start
route api POST /api/v1/auth/sign-in
route api POST /api/v1/auth/sign-out
route api POST /api/v1/invitations/accept
route api POST /api/v1/me/authenticator-app
route api POST /api/v1/me/authenticator-app/confirm
route api POST /api/v1/me/passkeys
route api POST /api/v1/me/passkeys/challenge
route api POST /api/v1/me/providers/{provider}/connect
route api POST /api/v1/me/recovery-codes
route api POST /api/v1/orgs/{org}/api-keys
route api POST /api/v1/orgs/{org}/invitations
route api POST /api/v1/orgs/{org}/projects
route api POST /api/v1/orgs/{org}/projects/{project}/agents
route api POST /api/v1/orgs/{org}/projects/{project}/agents/{agent}/confirmation
route api POST /api/v1/orgs/{org}/projects/{project}/agents/{agent}/enrollments
route api POST /api/v1/orgs/{org}/projects/{project}/agents/{agent}/inventory-scans
route api POST /api/v1/orgs/{org}/projects/{project}/agents/{agent}/revocation
route api POST /api/v1/orgs/{org}/recovery-kit
route api POST /api/v1/orgs/{org}/recovery-kit/acceptance
route api POST /api/v1/orgs/{org}/repositories
route api POST /api/v1/orgs/{org}/repositories/{repository}/key-checks
route api POST /api/v1/orgs/{org}/roles
route api POST /api/v1/orgs/{org}/service-accounts
route api POST /api/v1/orgs/{org}/service-accounts/{service_account}/api-keys
route api POST /api/v1/orgs/{org}/storages
route api POST /api/v1/orgs/{org}/storages/{storage}/credentials
route api POST /api/v1/orgs/{org}/storages/{storage}/tests
route api POST /api/v1/orgs/{org}/teams
route api POST /api/v1/orgs/{org}/teams/{team}/members
route api POST /api/v1/setup
route api PUT /api/v1/me/password
route api PUT /api/v1/orgs/{org}/projects/{project}/access
route api PUT /api/v1/orgs/{org}/roles/{role}
route api PUT /api/v1/orgs/{org}/service-accounts/{service_account}
route api PUT /api/v1/orgs/{org}/two-step
route metrics GET /metrics
setting ARK_AGENT_ADDR
setting ARK_AGENT_CA_KEY_FILE
setting ARK_AGENT_URL
setting ARK_CONFIG_FILE
setting ARK_DATABASE_URL_FILE
setting ARK_DATA_DIR
setting ARK_HTTP_ADDR
setting ARK_METRICS_ADDR
setting ARK_MIGRATION_DATABASE_URL_FILE
setting ARK_PRIVATE_TARGETS
setting ARK_PUBLIC_URL
setting ARK_SECRET_KEY_FILE
setting ARK_SETUP_SECRET_FILE
setting ARK_TRUSTED_PROXIES
table agent_enrollments
table agent_orders
table agents
table api_keys
table audit_events
table authenticator_apps
table bucket_owners
table identity_providers
table instance
table invitations
table job_attempts
table jobs
table late_results
table memberships
table organizations
table passkeys
table pbs_statement
table project_access
table project_permissions
table projects
table provider_addresses
table recovery_codes
table recovery_kits
table repositories
table repository_keys
table reservations
table roles
table schema_migrations
table service_accounts
table sessions
table sign_in_attempts
table sign_in_guesses
table sign_in_method_setups
table storage_credentials
table storage_tests
table storages
table team_members
table teams
table user_identities
table users
table workers
value agent_enrollments CHECK ((expires_at <= (created_at + '01:00:00'::interval)))
value agent_enrollments CHECK ((num_nonnulls(used_at, ended_at) < 2))
value agent_enrollments CHECK ((octet_length(token_hash) = 32))
value agent_orders CHECK (((outcome IS NULL) = (ended_at IS NULL)))
value agent_orders CHECK (((reason IS NULL) OR (outcome = ANY (ARRAY['refused'::text, 'failed'::text]))))
value agent_orders CHECK ((kind = 'inventory.scan'::text))
value agent_orders CHECK ((number > 0))
value agent_orders CHECK ((outcome = ANY (ARRAY['done'::text, 'refused'::text, 'failed'::text, 'cancelled'::text, 'expired'::text])))
value agents CHECK (((char_length(name) >= 1) AND (char_length(name) <= 100)))
value agents CHECK (((inventory IS NULL) = (inventory_at IS NULL)))
value agents CHECK (((num_nonnulls(confirmed_by, confirmed_at) <> 1) AND (((confirmed_by IS NULL) AND (state <> 'active'::text)) OR ((confirmed_by IS NOT NULL) AND (state <> ALL (ARRAY['created'::text, 'waiting'::text]))))))
value agents CHECK (((state = ANY (ARRAY['created'::text, 'revoked'::text])) OR (num_nonnulls(key_sha256, certificate_expires_at, connection_sha256) = 3)))
value agents CHECK ((state = ANY (ARRAY['created'::text, 'waiting'::text, 'active'::text, 'stopped'::text, 'revoked'::text])))
value agents/components/schemas/Heartbeat/properties/isolation [complete closed unavailable failed]
value agents/components/schemas/Heartbeat/properties/problem [ queue_full disk_full]
value agents/components/schemas/Inventory/properties/more_file_systems boolean
value agents/components/schemas/Order/properties/kind [inventory.scan]
value agents/components/schemas/Policy/properties/problem [ policy_missing policy_open policy_invalid]
value agents/components/schemas/Report/properties/kind [agent.started order.done order.refused order.failed]
value api_keys CHECK (((char_length(name) >= 1) AND (char_length(name) <= 100)))
value api_keys CHECK ((cardinality(scopes) > 0))
value api_keys CHECK ((num_nonnulls(user_id, service_account_id) = 1))
value api_keys CHECK ((octet_length(secret_hash) = 32))
value audit_events CHECK (((actor_type = ANY (ARRAY['operator'::text, 'unknown'::text])) = (actor_id IS NULL)))
value audit_events CHECK (((result = 'refused'::text) = (reason IS NOT NULL)))
value audit_events CHECK ((actor_type = ANY (ARRAY['user'::text, 'service_account'::text, 'operator'::text, 'agent'::text, 'unknown'::text])))
value audit_events CHECK ((result = ANY (ARRAY['done'::text, 'refused'::text, 'failed'::text, 'intent'::text, 'unknown'::text])))
value bucket_owners CHECK ((num_nonnulls(organization_id, reserved_for) = 1))
value bucket_owners CHECK ((reserved_for = 'pbs'::text))
value contract/components/parameters/open/schema [true false]
value contract/components/parameters/removed/schema [true false]
value contract/components/schemas/Account/properties/instance_admin boolean
value contract/components/schemas/Account/properties/two_step boolean
value contract/components/schemas/Agent/properties/state [created waiting active stopped revoked]
value contract/components/schemas/AgentDetail/properties/state [created waiting active stopped revoked]
value contract/components/schemas/AgentHeartbeat/properties/isolation [complete closed unavailable failed]
value contract/components/schemas/AgentHeartbeat/properties/problem [ queue_full disk_full]
value contract/components/schemas/AgentInventory/properties/more_file_systems boolean
value contract/components/schemas/AgentOrder/properties/kind [inventory.scan]
value contract/components/schemas/AgentOrder/properties/outcome [done refused failed cancelled expired <nil>]
value contract/components/schemas/AgentPolicy/properties/problem [ policy_missing policy_open policy_invalid]
value contract/components/schemas/Arrival/properties/step [signed_in second_step]
value contract/components/schemas/AuditActor/properties/type [user service_account operator agent unknown]
value contract/components/schemas/AuditResult [done refused failed intent unknown]
value contract/components/schemas/BucketAddressing [path virtual_host]
value contract/components/schemas/BucketCheck/properties/usable boolean
value contract/components/schemas/Connection/properties/enabled boolean
value contract/components/schemas/CredentialReplacement/properties/bypass_denied boolean
value contract/components/schemas/HolderType [team member service_account]
value contract/components/schemas/InstanceAccount/properties/instance_admin boolean
value contract/components/schemas/InstanceAccount/properties/sign_in_methods/items [password provider passkey]
value contract/components/schemas/InstanceAccount/properties/two_step boolean
value contract/components/schemas/Job/properties/attempt/properties/outcome [succeeded partial failed cancelled lost <nil>]
value contract/components/schemas/Job/properties/kind [storage_test create_repository check_key_files]
value contract/components/schemas/Job/properties/late_result/properties/outcome [succeeded partial failed cancelled]
value contract/components/schemas/Job/properties/place_reserved boolean
value contract/components/schemas/Job/properties/state [queued running succeeded partial failed cancelled unknown expired]
value contract/components/schemas/KeyOwner/properties/type [user service_account]
value contract/components/schemas/Member/properties/administrator boolean
value contract/components/schemas/Member/properties/two_step boolean
value contract/components/schemas/NewStorage/properties/bypass_denied boolean
value contract/components/schemas/Organization/properties/two_step_required boolean
value contract/components/schemas/OwnAccount/properties/instance_admin boolean
value contract/components/schemas/OwnAccount/properties/two_step boolean
value contract/components/schemas/Permission [org:read org:update member:read member:manage role:manage team:manage service_account:manage api_key:read api_key:create api_key:revoke audit:read project:create project:read project:update project:grant project:delete backup:read backup:create contents:release restore:new restore:overwrite repository:manage backup:delete retention:change encryption:manage agent:manage hook:manage approval:decide approver:manage]
value contract/components/schemas/ProviderChange/properties/enabled boolean
value contract/components/schemas/RecoveryInventory/properties/not_recorded/items [provider_encryption_key source_keys checkpoint last_cold_restore]
value contract/components/schemas/RecoveryInventory/properties/repositories/items/properties/key_files/items/properties/role [daily recovery]
value contract/components/schemas/RecoveryKit/properties/state [delivered accepted]
value contract/components/schemas/Repository/properties/key_files/items/properties/role [daily recovery]
value contract/components/schemas/Repository/properties/problem [gate_closed place_not_empty credential_missing no_answer access_denied storage_refused engine_failed engine_unavailable timed_out interrupted copy_differs storage_removed storage_stopped right_ended expired <nil>]
value contract/components/schemas/Repository/properties/state [creating ready failed cancelled unknown]
value contract/components/schemas/Role/properties/built_in boolean
value contract/components/schemas/SecondStepCode/properties/method [authenticator_app recovery_code]
value contract/components/schemas/SecondStepMethod [authenticator_app passkey recovery_code]
value contract/components/schemas/ServiceAccount/properties/disabled boolean
value contract/components/schemas/ServiceAccountTerms/properties/disabled boolean
value contract/components/schemas/Session/properties/current boolean
value contract/components/schemas/SignInAttempt/properties/connecting boolean
value contract/components/schemas/SignInAttempt/properties/reason [cancelled provider_failed email_unverified not_connected connected_elsewhere already_connected signed_out <nil>]
value contract/components/schemas/SignInAttempt/properties/step [none signed_in register connected refused second_step]
value contract/components/schemas/SignInConfig/properties/passkeys boolean
value contract/components/schemas/SignInConfig/properties/setup_open boolean
value contract/components/schemas/SignInMethods/properties/passkeys_available boolean
value contract/components/schemas/SignInProvider/properties/enabled boolean
value contract/components/schemas/SignInProvider/properties/registration [invitation]
value contract/components/schemas/StorageCredential/properties/state [untested current previous failed]
value contract/components/schemas/StorageIdentity [reader maintenance]
value contract/components/schemas/StorageState [not_tested testing tested test_failed test_unknown stopped removed]
value contract/components/schemas/StorageTest/properties/left/items/properties/kind [version delete_marker unfinished_upload]
value contract/components/schemas/StorageTest/properties/problem [reader_can_write reader_can_delete can_delete_versions no_versions locked lock_unknown right_missing wrong_content version_gone no_answer refusal_unclear credential_closed right_ended expired interrupted <nil>]
value contract/components/schemas/StorageTest/properties/state [running passed failed stopped unknown]
value contract/components/schemas/StorageTest/properties/steps/items/properties/outcome [done refused no_answer <nil>]
value contract/components/schemas/StorageTest/properties/steps/items/properties/step [maintenance_writes maintenance_reads maintenance_asks_for_lock maintenance_overwrites maintenance_reads_first_version reader_reads_first_version reader_writes reader_deletes maintenance_deletes_first_version reader_deletes_first_version first_version_remains maintenance_deletes]
value contract/components/schemas/System/properties/secret_key_source [file]
value contract/components/schemas/TwoStepRequirement/properties/required boolean
value identity_providers CHECK (((char_length(name) >= 1) AND (char_length(name) <= 100)))
value instance CHECK (only_row)
value invitations CHECK ((email = lower(btrim(email))))
value invitations CHECK ((octet_length(token_hash) = 32))
value job_attempts CHECK (((outcome IS NULL) = (finished_at IS NULL)))
value job_attempts CHECK ((outcome = ANY (ARRAY['succeeded'::text, 'partial'::text, 'failed'::text, 'cancelled'::text, 'lost'::text])))
value jobs CHECK (((num_nonnulls(storage_test_id, repository_id) = 1) AND ((kind = 'storage_test'::text) = (storage_test_id IS NOT NULL))))
value jobs CHECK (((state = ANY (ARRAY['queued'::text, 'running'::text, 'unknown'::text])) = (finished_at IS NULL)))
value jobs CHECK ((kind = ANY (ARRAY['storage_test'::text, 'create_repository'::text, 'check_key_files'::text])))
value jobs CHECK ((state = ANY (ARRAY['queued'::text, 'running'::text, 'succeeded'::text, 'partial'::text, 'failed'::text, 'cancelled'::text, 'unknown'::text, 'expired'::text])))
value late_results CHECK ((outcome = ANY (ARRAY['succeeded'::text, 'partial'::text, 'failed'::text, 'cancelled'::text])))
value organizations CHECK (((char_length(name) >= 1) AND (char_length(name) <= 100)))
value organizations CHECK ((slug ~ '^[a-z0-9][a-z0-9-]{0,46}[a-z0-9]$'::text))
value passkeys CHECK (((char_length(name) >= 1) AND (char_length(name) <= 100)))
value pbs_statement CHECK (only_row)
value project_access CHECK ((num_nonnulls(team_id, user_id, service_account_id) = 1))
value projects CHECK (((char_length(name) >= 1) AND (char_length(name) <= 100)))
value projects CHECK ((char_length(description) <= 500))
value projects CHECK ((slug ~ '^[a-z0-9][a-z0-9-]{0,46}[a-z0-9]$'::text))
value recovery_codes CHECK ((octet_length(code_hash) = 32))
value recovery_kits CHECK (((accepted_at IS NULL) = (account_holder IS NULL)))
value recovery_kits CHECK (((voided_at IS NULL) = (voided_by IS NULL)))
value recovery_kits CHECK ((generation = 1))
value recovery_kits CHECK ((num_nonnulls(accepted_at, voided_at) < 2))
value repositories CHECK ((((state = 'ready'::text) = (engine_id IS NOT NULL)) AND ((state = 'ready'::text) = (config IS NOT NULL))))
value repositories CHECK (((state = ANY (ARRAY['failed'::text, 'cancelled'::text])) = (problem IS NOT NULL)))
value repositories CHECK ((format_version = 2))
value repositories CHECK ((state = ANY (ARRAY['creating'::text, 'ready'::text, 'failed'::text, 'cancelled'::text, 'unknown'::text])))
value repositories CHECK (kit_accepted)
value repository_keys CHECK ((key_file = encode(sha256(contents), 'hex'::text)))
value repository_keys CHECK ((role = ANY (ARRAY['daily'::text, 'recovery'::text])))
value reservations CHECK (((reconciled_at IS NULL) = (real_state IS NULL)))
value reservations CHECK (((released_at IS NULL) OR (num_nonnulls(stopped_how, reconciled_at) = 2)))
value reservations CHECK ((mode = ANY (ARRAY['shared'::text, 'exclusive'::text])))
value reservations CHECK ((stopped_how = ANY (ARRAY['reported'::text, 'process_gone'::text])))
value roles CHECK (((char_length(name) >= 1) AND (char_length(name) <= 100)))
value roles CHECK (((organization_id IS NOT NULL) = (key ~~ 'custom-%'::text)))
value roles CHECK ((char_length(description) <= 500))
value roles CHECK ((key ~ '^[a-z][a-z0-9-]{1,46}$'::text))
value service_accounts CHECK (((char_length(name) >= 1) AND (char_length(name) <= 100)))
value service_accounts CHECK ((char_length(description) <= 500))
value sessions CHECK (((char_length(browser) >= 1) AND (char_length(browser) <= 255)))
value sessions CHECK ((octet_length(token_hash) = 32))
value sign_in_attempts CHECK (((NOT connecting) OR (session_id IS NOT NULL)))
value sign_in_attempts CHECK (((provider_id IS NOT NULL) OR (stage = ANY (ARRAY['second_step'::text, 'passkey'::text]))))
value sign_in_attempts CHECK (((stage <> 'register'::text) OR (num_nonnulls(subject, email, name, invitation_hash) = 4)))
value sign_in_attempts CHECK (((stage <> 'second_step'::text) OR (num_nonnulls(user_id, method) = 2)))
value sign_in_attempts CHECK (((stage = 'refused'::text) = (reason IS NOT NULL)))
value sign_in_attempts CHECK ((method = ANY (ARRAY['password'::text, 'provider'::text])))
value sign_in_attempts CHECK ((octet_length(token_hash) = 32))
value sign_in_attempts CHECK ((stage = ANY (ARRAY['provider'::text, 'returned'::text, 'register'::text, 'connected'::text, 'refused'::text, 'second_step'::text, 'passkey'::text])))
value sign_in_guesses CHECK ((octet_length(key_hash) = 32))
value sign_in_method_setups CHECK ((((method = 'authenticator_app'::text) AND (sealed_secret IS NOT NULL) AND (ceremony IS NULL)) OR ((method = 'passkey'::text) AND (ceremony IS NOT NULL) AND (sealed_secret IS NULL))))
value storage_credentials CHECK (((state <> ALL (ARRAY['current'::text, 'previous'::text])) OR ((tested_at IS NOT NULL) AND (can_delete_versions IS FALSE) AND ((identity = 'maintenance'::text) OR ((can_write IS FALSE) AND (can_delete IS FALSE))))))
value storage_credentials CHECK ((identity = ANY (ARRAY['reader'::text, 'maintenance'::text])))
value storage_credentials CHECK ((state = ANY (ARRAY['untested'::text, 'current'::text, 'previous'::text, 'failed'::text])))
value storage_tests CHECK (((state = 'running'::text) = (ended_at IS NULL)))
value storage_tests CHECK (((state = ANY (ARRAY['failed'::text, 'stopped'::text])) = (problem IS NOT NULL)))
value storage_tests CHECK ((state = ANY (ARRAY['running'::text, 'passed'::text, 'failed'::text, 'stopped'::text, 'unknown'::text])))
value storages CHECK (((char_length(name) >= 1) AND (char_length(name) <= 100)))
value storages CHECK (((prefix = ''::text) OR (("right"(prefix, 1) = '/'::text) AND ("left"(prefix, 1) <> '/'::text))))
value storages CHECK ((kind = 's3'::text))
value teams CHECK (((char_length(name) >= 1) AND (char_length(name) <= 100)))
value teams CHECK ((char_length(description) <= 500))
value users CHECK (((char_length(name) >= 1) AND (char_length(name) <= 100)))
value users CHECK (((email = lower(btrim(email))) AND ((length(email) >= 3) AND (length(email) <= 254))))
value users CHECK (((password_hash IS NULL) = (password_changed_at IS NULL)))
```

### Which issue writes which test

Each test has one owner, the issue that builds the first thing it can check. #8 already needs [A8](#a8-one-way-out-to-the-network), because it brings sign-in providers. #9 runs the same tests again with its storage client.

| Issue | Tests |
| --- | --- |
| **#7** Skeleton | `authz-route-without-rule`, `web-headers-every-route`, `phase-1-surface`, `limits-every-list-and-body`, `ci-finding-stops-build` |
| **#8** Accounts and rights | A1: `authz-every-route-as-outsider`, `authz-every-route-by-role` |
| | A2: `session-after-sign-out`, `session-after-reset`, `sign-in-limits`, `recent-sign-in-every-sensitive-route`, `totp-and-recovery-code-once`, `setup-needs-proof`, `setup-two-at-once`, `setup-nothing-in-log`, `https-before-secrets` |
| | A3: `key-after-owner-lost-right`, `people-only-with-full-key`, `role-raises-itself`, `last-owner`, `authority-lost-while-waiting`, `administrator-stays` |
| | A4: `audit-every-changing-route`, `audit-write-fails`, `audit-change-as-application` |
| | A5: `secret-marked-everywhere`, `secret-moved-to-other-row`, `secret-from-dump` |
| | A8: `egress-address-notations`, `egress-name-moves`, `egress-allowed-name-forbidden-address`, `egress-redirect`, `egress-endless-answer`, `egress-plain-http`, `egress-only-one-client` |
| | A9: `web-foreign-origin` |
| **#9** Storages | A1, A4, A5: `authz-revoked-before-task`, `audit-crash-after-intent`, `secret-unknown-in-answer`, `credential-as-application` |
| | A6: `bucket-zero-requests`, `bucket-two-at-once`, `bucket-owner-change`, `bucket-conflict-stops`, `credential-ends-while-waiting`, `operator-record-as-application`, `bucket-without-pbs-answer`, `operator-conflict-while-serving` |
| | A7: `storage-only-own-objects`, `storage-reader-can-delete`, `storage-one-key`, `storage-reader-can-write`, `storage-can-delete-versions`, `storage-timeout-is-not-refusal`, `storage-test-interrupted`, `storage-foreign-credential` |
| **#10** Web app | `web-hostile-names`, `web-no-claims` |
| **#26** Isolated restic | G4: `engine-full-profile`, `engine-other-ways-out`, `engine-proxy-ends`, `engine-other-job`, `engine-no-isolation`, `engine-wrong-checksum`, `engine-output-is-untrusted` |
| **#27** Job queue | A1: `job-right-ends-while-waiting` |
| | A4: `job-intent-and-result`, `job-lost-is-unknown`, `job-late-result`, `job-result-without-answer` |
| | A10: `job-taken-once`, `job-reservation-stays`, `job-take-without-answer` |
| **#28** Recovery kit | G1: `kit-two-first-deliveries`, `kit-second-delivery`, `kit-accepted-by-custodian`, `kit-shown-once`, `kit-cold-restore`, `repository-needs-accepted-kit` |
| | Threat 4: `repository-unknown-key-file` · Threat 14: `repository-interrupted-creation` |
| **#29** Agent | G3: `agent-token-once`, `agent-token-hidden`, `agent-unconfirmed-gets-nothing`, `agent-lost-answers`, `agent-copied-certificate`, `agent-revoked-while-waiting`, `agent-only-itself`, `agent-gate-closed` |
| | Threat 1, 15: `agent-outside-policy`, `agent-reports-after-disconnect`, `agent-on-four-distributions` · Threat 2: `agent-ca-key-hidden` · Threat 17: `agent-order-list` |

**Coverage of the job queue.** #27 opens no gate. It brings rules that [G1](#g1-first-repository-and-recovery-kit), [G5](#g5-verification-and-restore-tests) and [G6](#g6-restores-and-downloads) need, and its tests show them with storage tests only. The rows of these gates have to pass again with the jobs of their own. This is what the threats behind A1, A4, A10 and the three gates name under "Tests that must exist":

| Threat | Row, or the reason why there is none yet |
| --- | --- |
| 1 | No agent takes a job. Orders to agents and their limits wait for #29 |
| 2 | "A result after the job went to another worker" is `job-late-result`, and a job never goes to another worker. All servers trust each other with the same database and `ARK_SECRET_KEY`, so no worker of another organization or zone, and no shared pool, can ask. Both wait for the separate worker and G3. The queue starts no program, so separate directories and environments stay with `engine-other-job` |
| 3 | A person who loses a right before the start is `job-right-ends-while-waiting`. No job needs an approval yet, so everything about approvals waits for G2 |
| 4, 8 | `secret-marked-everywhere` and `secret-unknown-in-answer` run with the storage test as a job and search the new tables too. A job has no field for a secret. It has fixed words, IDs, the names of the storage and the person, and what the storage test itself keeps. Dumps, crash reports and rotation during a job stay with A5, #26 and G3 |
| 7 | "A right that ends while a job waits" is `job-right-ends-while-waiting`. No job has a target that could be exchanged: the storage test keeps its address and both credentials, and `bucket-conflict-stops` and `credential-ends-while-waiting` stop it when one of them ends. Restores wait for G6 |
| 9 | `authz-every-route-as-outsider` has the two routes of jobs. Compound foreign keys bind attempt, reservation and test to the organization of the job. A worker that asks for the job of another organization waits for G3, as under threat 2 |
| 10, 17, 18 | No new dependency, no hook and no integration |
| 11, 12 | No job reads or extracts contents. G6 owns these tests |
| 14 | "A worker that is cut off and goes on while its lease ends" is `job-reservation-stays` together with `job-late-result`. Two plans at one place are `job-taken-once`. Everything else there deletes, and no job does |
| 15 | Two running jobs for each organization, a slot kept for restores and the end of a job that waits too long have tests beside the rows above. No job writes to a disk of Ark, so a full one waits for the first job that does. Agents, trees and snapshots do not exist yet |
| 16 | A stolen session gives no more than before: the order of a job needs the [recent sign-in](#a2-sign-in), and the start looks again |
| 19 | "A record that hangs on a lost attempt" is `job-late-result`. A storage test makes no statement about a backup, so verifying workers wait for G5 |
| 20 | One job alone at a place is `job-taken-once`. The first delivery beside the creation of a repository is `kit-two-first-deliveries` of #28 |
| Audit log | A crash between intent and operation, and between operation and result, is `job-intent-and-result`, for a storage test. Deletions, restores and runs without contact wait for their gates. The list of intents without a result is there, the alert for it waits for #17 |

## Later-phase gates

**Everything in this section is off.** A gate says what stays off, which rules any design must keep, which tests must pass and what counts as evidence. It is not a design. The phase that builds the feature writes the design, and its own review checks it against the gate.

**How a gate opens**

1. **Closed is the normal state.** Until the feature is built, its code does not exist. Afterwards the code refuses, and the refusal is checked where the work **starts**, not only where it was ordered.
2. **Only a release opens a gate.** The list of open gates is part of the program. No setting, route, database row, environment variable, administrator or operator can open one. An operator can close one.
3. **A gate opens for one exact combination:** the feature, the release of Ark, the version of restic, PBS, PVE or the other program, and for storage the provider with its version. A new or unknown version is closed again.
4. **Every test in the table of the gate has passed, with the real programs.** A test with a stand-in, a skipped test or a passed test of another gate does not count. A gate also needs the gates it names.
5. **Evidence is a file in the repository:** the commands, versions, checksums, date and complete output, and a comparison of expected and found that fails by itself. The pull request that opens a gate links it, and somebody who did not write the feature has reviewed it. It also lists every test that the [threats](#threats) of this gate name under "Tests that must exist", each with the row that covers it. One without a row gets a row, or a written reason why it does not apply, before the gate opens.
6. When a test fails later, or a new wrong answer is found, the next release closes the gate.
7. **What has no table is closed too.** An operation of a later phase that no gate names does not exist until its own table stands here and has passed. The table comes before the first line of code. Notifications that leave Ark and copies to another place are two examples.

The sketch of a [later schema](../architecture/data-model-later.md) gave the safe answers for the rows marked **sketch**. That shows that the rule can be written down. It opens nothing.

| Gate | What stays off | Needs | Phase |
| --- | --- | --- | --- |
| [G1](#g1-first-repository-and-recovery-kit) | Creating a repository, recovery password | G4 | Start of 2 |
| [G2](#g2-approvals-contacts-and-grants) | Every action that needs a second person, a wait or a grant, and removing an administrator | – | 5, earlier if needed |
| [G3](#g3-agents-and-their-access) | Agents, access of machines, giving a bucket away | G1, G4 | 2 |
| [G4](#g4-programs-that-ark-starts) | Starting restic, `proxmox-backup-client` and dump tools | – | 2 |
| [G5](#g5-verification-and-restore-tests) | The words "integrity verified" and "restore tested" | G4 | 2 |
| [G6](#g6-restores-and-downloads) | Browse, download, restore | G4 | 2 |
| [G7](#g7-deletion) | Every deletion of a backup | G3, G5 | Not before its tests |
| [G8](#g8-retention-that-runs-by-itself) | Retention without a person | G2, G7 | Not before its tests |
| [G9](#g9-immutability) | The word "immutable", setting and extending locks | G5 | 5 |
| [G10](#g10-recovery-called-proven) | The word "proven" | G1 | 2 |
| [G11](#g11-proxmox-beyond-metadata) | Everything in PBS and PVE. From Phase 3 on, except reading metadata | G4, for contents G6 | 3 |
| [G12](#g12-hooks) | Hooks | G3 | 2 |
| [G13](#g13-updates-of-agents) | Updates of agents through Ark | G3 | 2 |
| [G14](#g14-other-sources) | Databases, Kubernetes, containers, and by rule 7 every operation without a table | G4, G6 | 4 |

### G1. First repository and recovery kit

**Off:** creating a repository, and making, showing or confirming a recovery password. Threats [4](#4-repository-credential-theft), [20](#20-loss-of-keys-or-of-ark-itself).

- The first delivery without a second person happens once, only while the organization has no repository, and never again after that. It and the creation of a repository exclude each other.
- **The person who asks for the delivery is the custodian.** They need the right to manage encryption material and a [new sign-in](#rights-from-section-19). The custodian accepts from **their own account**, with a recent sign-in: they type the password again, accept the duty in the exact words that came with it, and name the person who can sign in to the storage account.
- **Lost before it was accepted** (owner decision D1): while the kit is not accepted, and so no repository can exist, a person with the right to manage encryption material can void the delivery. The next one is a first delivery again, with another password. The voided one opens nothing, and its row stays. **After the acceptance nothing can be voided or delivered again,** also when the password is lost. The daily passwords still open the repositories then, and a new generation waits for G2.
- What was delivered and accepted never changes afterwards.
- Every later delivery needs [G2](#g2-approvals-contacts-and-grants). Until that is open, its route does not exist, and the database accepts no generation except the first.
- **A repository belongs to one place,** the folder of its name below the prefix of the storage. One job creates it, once, with the maintenance identity. Before restic starts, Ark looks whether the place is empty. When restic may have started, the place stays taken for ever, whatever the end was, and Ark deletes nothing there.
- **A repository is ready only when both passwords have opened it,** each with a key file of its own, and Ark has a copy of `config` and of both key files whose checksum is their name.
- **Two cold restores before any product code of Phase 2:** drills with fixtures and a restic that Ark did not install.
- **The gate opens for one version of restic and one kind of storage.** The list is in [`gate.go`](../../backend/internal/repositories/gate/gate.go), is empty, and is read when the work is ordered and again when it starts.

| Test | Safe result |
| --- | --- |
| `kit-two-first-deliveries` | Two first deliveries, and one beside the creation of a repository, at the same moment: one wins, the other is refused |
| `kit-second-delivery` | A second delivery as "first", through the route and as the database user of the application, also with another generation number, before and after the acceptance, and after a repository exists: refused. **After a voided delivery** there is one new first delivery with another password, and the voided password is no longer accepted. An accepted kit cannot be voided |
| `repository-needs-accepted-kit` | A repository without a kit, with a delivered one, with a voided one, and as the database user of the application: refused. With a closed gate every step is refused, when it is ordered and when it starts, and the storage gets no request. A storage with `virtual_host` addressing is refused the same way |
| `kit-accepted-by-custodian` | Another owner, a wrong password, other words for the duty and no person for the storage account: refused. The kit is as before |
| `kit-shown-once` | The answer with the password is `private, no-store` and the answer to a `POST`, so the history and the cache have nothing to repeat. Every later request, in the same session and in another one, has no password. It is in no log, audit event or plain column. A delivery without a new sign-in gets none |
| `kit-cold-restore` | Two repositories that Ark made, on an empty machine with only the inventory of Ark, restic and a **new** storage credential, once with the recovery password and once with the daily ones: both are equal to the source |
| `repository-interrupted-creation` | A server that is killed while it creates a repository: the state is "unknown", the place stays reserved, the same name is refused, and no second repository appears at the place. A result that comes late changes nothing |
| `repository-unknown-key-file` | A key file that Ark did not make, and one of Ark that is gone: both are named in the repository, in the log and in the inventory. With 1200 other objects below `keys/`, or when the storage refuses the list or gives none, all three say `other` and never that nothing is there |

**Evidence:** both cold restores with their commands, the storage provider and version, and the comparison.

**What #28 leaves closed.** [`kit-cold-restore`](../../tests/recovery/kit.sh) ran with approvals that exist only in a test executable, because a release has none for G4 (#39) and none here. Its [evidence](../../tests/recovery/evidence/kit) covers the row of the cold restore. **G1 opens in a later release,** after G4, for each kind of storage that passed there and after a review by someone who did not write it.

**Coverage of the tests under each threat**

| Threat | "Tests that must exist" | Row, or the reason why there is none yet |
| --- | --- | --- |
| 4 | No secret in any API answer, log, trace, error, audit event, process list or crash report | `kit-shown-once` and `secret-marked-everywhere` of [A5](#a5-secrets), which now go through the new routes and jobs. The process list and crash reports of restic are `engine-output-is-untrusted` of [G4](#g4-programs-that-ark-starts), with the new profile |
| 4 | Rotation while a job runs | `credential-ends-while-waiting` of [A6](#a6-one-owner-for-each-bucket). While a repository is created, its credential is held, and a change of the storage waits or is refused |
| 4 | An agent's access, a reader or an issuer with too many rights is refused; the deletion of a version without a lock is refused for every identity | The reader and maintenance are `storage-reader-can-write`, `storage-reader-can-delete` and `storage-can-delete-versions` of [A7](#a7-registering-a-storage), and a repository needs a storage that passed them. Agents and the issuer wait for #30 and [G3](#g3-agents-and-their-access) |
| 4 | A key file that Ark did not make is reported | `repository-unknown-key-file`, when a person orders the check. Before each maintenance waits for the first maintenance |
| 20 | Cold restore on an empty machine with a new credential | `kit-cold-restore` |
| 20 | The same after a change of the daily password, after a new generation, during one, and after moving the storage | None of these operations exists. A new generation waits for G2 |
| 20 | Two repositories, of which only one was restored | The word "proven" exists nowhere, it waits for [G10](#g10-recovery-called-proven) |
| 20 | The right password with only the other key file, and one needed thing missing | `cold-restore-one-thing-missing` of #25, with repositories of the same restic. `kit-cold-restore` repeats the key file that is missing and the one put back from the inventory of Ark |
| 20 | The recovery password when the daily one is lost, and the reverse | `kit-cold-restore` restores with each of them alone |
| 20 | A new Ark from its own backup, with and without `ARK_SECRET_KEY` | Ark has no backup of itself yet. It has an issue of its own (owner decision D6) |
| 20 | A second bootstrap, one with an existing repository, a repository before the acceptance | `kit-second-delivery` and `repository-needs-accepted-kit` |
| 20 | A later delivery without approval, from a cache, and a second time | `kit-second-delivery` and `kit-shown-once` |

**The notice to all contacts** of a delivery waits for the contacts, which are behind G2. Until then the audit log of the organization has the event, and every person who may read it sees who the custodian is.

### G2. Approvals, contacts and grants

**Off:** everything on [this list](#3-malicious-administrators) of actions that need a second person, single-owner mode, and [unattended grants](#16-stolen-accounts-and-keys). Such an action does not exist before, and there is no "for now without approval". **Removing an administrator** is one of them, together with every ordinary edit of a role, member or team that has the same effect ([A3](#a3-roles-service-accounts-and-keys)).

- **The rule of the organization decides mode and wait,** in the revision that was valid at the request. An approval never brings its own wait. A new revision ends the open approvals.
- The wait begins when the confirmed, independent contact of that revision accepted the notice. The 24 hours begin with the decision or the end of the wait, and nobody can move them.
- At the use, in one transaction with the start of the work and under one lock with every change of people and rules: unused, not cancelled, in time by the clock of **that moment**, both people still allowed, at least two approvers able to act, and the operation **calculated again** from the locked rows.
- A grant is used up in the same transaction that starts the work: this key, operation, source, destination, one use less.

| Test | Safe result |
| --- | --- |
| Approval that claims no wait under a rule of 72 hours (review 3, P8) | Refused. **Sketch** |
| Decision four days old, with a new window (P15) | Refused. **Sketch** |
| Used-up, revoked or foreign grant for a download (P16) | Refused. **Sketch** |
| Notice never accepted, accepted by another channel, contact exchanged during the wait | Not usable. **Sketch** |
| Approver removed, frozen or reset between decision and use | Not usable. **Sketch** |
| The same **at the same moment** as the use, and a right that ends | Not usable |
| Same approval, or last use of a grant, twice at the same moment | One use. **Sketch** |
| The person who asked acts as the second person, with the same session, another one, a key or a service account | Refused. **Sketch** for the same account |
| A request that was cancelled, before the start and at the same moment | Does not start. **Sketch** for the first part |
| An administrator is removed, or loses the role by an edit of the role, the member or the team, without an approval | Refused, the rights are the same as before |
| One changed item between approval and start | Refused. **Sketch** |

**Evidence:** the same tests against Ark's real transactions, with two connections.

### G3. Agents and their access

**Off:** enrollment, agents, the identity that issues access, the gateway, direct access, sharing a repository, and **giving a bucket to PBS or to another organization**. Threats [1](#1-compromised-agents), [4](#4-repository-credential-theft), [9](#9-cross-tenant-access).

- An agent gets only its own bounded access: one repository, one end, never a credential of the storage, also not for a restore. Rotating reader, issuer or maintenance happens on Ark's side and sends an agent nothing except its own new access.
- An access remembers the bucket, the full prefix, the account and the machine for which it was issued. Nothing that changes later hides it.
- Issuing, renewing, closing, removals and conflicts take the same locks. **Close first, then wait, then count again.**
- Refused before use, at the real storage: another prefix, also a neighbour such as `ab/` beside `a/`; deletion outside `locks/`; overwriting, or a tested way back to the good version; use after the end.
- **A bucket goes to a new owner only when every access that was ever issued for it has provably ended,** and Ark has looked at the bucket afterwards. Until this test passes, the answer is a new bucket.
- Revoking works at the next request, including one that is waiting. A lost answer twice in a row is not a copied certificate.

| Test | Safe result |
| --- | --- |
| Storage moved or removed while a machine can write (P1) | Refused, and the access stays listed. **Sketch** |
| Second machine while the first can still write (P14) | Refused. **Sketch** |
| Issuing at the same moment as a conflict or a removal (P17) | One waits for the other and is then refused, or is seen by it. **Sketch** |
| Issuing at the same moment as a bucket is given away | The same |
| Direct access 1, another prefix: read, list and write in a foreign one, and in a neighbour such as `ab/` beside `a/`. In both directions, each time against an intact repository | Refused by the storage |
| Direct access 2, deleting outside `locks/` | Refused by the storage |
| Direct access 3, overwriting an object | Refused by the storage, or the recorded good version was really brought back and restored |
| Direct access 4, use after the end | Refused by the storage |
| One of these four is missing or failed for a storage | Direct access stays off there |
| Copied credential of a machine that is not connected, **while it is still valid** | Ark shows it as residual access with its end, and giving the bucket away is refused |
| The same credential **after the cutoff at the provider** | Each refusal of the storage is recorded, and the list of versions, by ID, is unchanged. Counting objects is not enough |
| Two machines in one bucket, one is ended | The other goes on, the foreign data is unchanged |
| Bucket given away with one access whose end nobody has seen | Refused |
| `agent-token-once` | A token used a second time, after its hour, after a newer one was made, with the ID of another machine of the organization or of another organization, and for a revoked machine: refused, no certificate, the other machine is as before |
| `agent-token-hidden` | The token is in no argument, environment, output, error, log, journal or plain column, also when the enrollment fails at the server, at the network or because of the wrong authority. A token given as an argument is refused, and the message does not repeat it |
| `agent-unconfirmed-gets-nothing` | An agent whose fingerprint nobody has confirmed asks for orders, sends reports and asks for a new certificate: refused, only its heartbeat counts. A wrong fingerprint does not confirm. No answer of Ark, to a person or to the agent, has the value that Ark holds. A new enrollment ends the confirmation, also for the database user of the application |
| `agent-lost-answers` | Two and more answers in a row are lost, with a restart of the agent between them: it goes on, and nothing stops |
| `agent-copied-certificate` | A copy that asks after the real machine, before it, in turn with it and at the same time, and one that only reports: the identity is stopped at the second holder, both get nothing more, and a person sees why. A copy of the certificate without the state of the agent is stopped too |
| `agent-revoked-while-waiting` | The request that waits ends at once, on another server of the same database too, with a refusal and without an order. No later request, report or renewal is accepted, open orders are cancelled, and nothing brings the machine back |
| `agent-only-itself` | An agent with a valid certificate names another machine in every place where a request has room for it, and reports about the order of another: nothing of the other machine is read or changed. The certificate of an agent does not pass as a server, and one of another authority does not pass at all |
| `agent-gate-closed` | With the gate of a release every route for agents, and every route of a person that makes, confirms or orders, is refused, and no row changes |
| Backup with the default selection, of `/`, and through a link and a bind mount. The result is searched for the [files that never go into a backup](#1-compromised-agents): identity, state and policy of the agent, `/etc/ark`, the secrets of the server, the data of a running PostgreSQL | None of them is in it, and each path left out is named |
| Drill after a revocation: the recovery points are brought into a new repository | Contents and metadata are equal. ID of the old one, source and time of receipt are kept with the new one |
| The same drill, and something is missing in the copy | The copy is "partial", and the original stays |

**Evidence:** for each provider and for the gateway on its own, against the real service.

**What #29 leaves closed.** The gate is closed in every release. The list in [`gate.go`](../../backend/internal/agents/gate/gate.go) is empty and is read when a person orders something and again at every request of an agent. [The drill](../../tests/agent/run.sh) and the tests open it with an approval that exists only in test executables. #29 has the identity and the channel. **It has no gateway, no access to a storage and no order about a repository,** so every row above about access, buckets and backups is still open, and the gate stays closed until #30 and #31 have them and somebody else has reviewed all of it.

**Coverage of the tests under each threat**

| Threat | "Tests that must exist" | Row, or the reason why there is none yet |
| --- | --- | --- |
| 1 | A token used twice, too late, for another machine and in another organization | `agent-token-once` |
| 1 | An agent without confirmed fingerprint that asks for a repository | `agent-unconfirmed-gets-nothing`. It gets no order of any kind. Orders with a repository come with #31 and have to pass the row again |
| 1 | A revoked agent with an open connection, and a waiting request at the moment of the revocation | `agent-revoked-while-waiting` |
| 1 | A revoked agent without connection that writes to the storage, credentials that delete, overwrite or reach another prefix, two machines in one bucket, a direct credential without its tests | No agent has access to a storage. #30 |
| 1 | An agent that asks for or reports about another machine | `agent-only-itself` |
| 1 | A token in the process list and in the output of a failed enrollment | `agent-token-hidden` |
| 1 | An installer that reports another key | There are no installers. Only a person confirms, because grants wait for [G2](#g2-approvals-contacts-and-grants) |
| 1 | Two lost answers in a row with a new connection value | `agent-lost-answers` |
| 1 | A copied certificate at the same time and one after the other | `agent-copied-certificate` |
| 1 | A job outside the local policy | `agent-outside-policy` |
| 1 | A repository or address exchanged for another | The agent knows no repository. #31, with the lines of the policy that pin them |
| 1 | A restore that targets a hook, the policy or the state of the agent | There is no restore. [G6](#g6-restores-and-downloads) |
| 1 | A backup with the default selection and one of `/` | There is no backup. #31 |
| 2 | A database dump alone opens nothing, a secret moved to another row | `secret-from-dump` and `secret-moved-to-other-row` of [A5](#a5-secrets). The new tables hold only hashes of tokens, keys and connection values. The key of the certificate authority is not in the database: `agent-ca-key-hidden` |
| 2 | A worker of another organization, zone or pool, a result after the job went elsewhere | An agent is no worker and takes no job. Its orders belong to its own row, and nothing gives them to another: `agent-only-itself`. A result that comes after the end of the order changes nothing: `agent-revoked-while-waiting` |
| 2 | A job that reads another job, credentials that can delete | The agent starts no program and holds no credential of a storage. Its [isolation test](#g4-programs-that-ark-starts) only says whether this machine could isolate a job. With the empty list of G4 it says `closed` |
| 15 | A full disk on the agent | `agent-reports-after-disconnect`. The disks of the server and worker get nothing from an agent, the repository waits for #31 |
| 15 | Ten thousand agents that reconnect | A load test needs machines and time that CI does not have, so it is in #16. What #29 has against it: a random wait before every new try, one waiting request for each agent, limits for each address and agent, and one connection to the database for all waiting requests of a server |
| 15 | A directory with millions of entries, a flood of snapshots, a very large answer | The agent lists no directory and no snapshot. Its reports have a size limit, and the inventory stops at a fixed number of entries and says that it did |
| 17 | A free command, a path instead of a name, a file that others can write, shell characters, an endless hook, a restore that writes one | There are no hooks. [G12](#g12-hooks). An order cannot carry any of them: `agent-order-list` |
| 17 | A list of all message types of the agent that fails when a new one is not reviewed | `agent-order-list` |

### G4. Programs that Ark starts

**Off:** starting any engine or tool, on a worker or an agent. Threats [2](#2-compromised-backup-servers), [8](#8-sensitive-data-exposure), [12](#12-unsafe-archive-extraction), [13](#13-server-side-request-forgery).

- Own user, own view of the files, no capabilities it does not need, no network except the proxy of this one job, and only the credentials of one place. **No isolation, no job,** also in containers and in Kubernetes.
- Every program from the [table of origins](#allowed-origins) on its own. Copying between two repositories in one process stays off.

| Test | Safe result |
| --- | --- |
| `engine-full-profile` | Real backup through the proxy, snapshot found by full ID and a full read with the reader. Same profile on every distribution. Only backup has the read capability and read-only source. Neither identity may delete backup data |
| `engine-other-ways-out` | Direct address, DNS, UDP, `NO_PROXY`, user configuration, extra options, another public origin, redirects and a name that moves. Include the address notations and the listed name leading to metadata, loopback or the database from A8. The forbidden target records nothing |
| `engine-proxy-ends` | Stop the proxy during upload and full read. Ark ends the job, restic exits and the separate forbidden target records no traffic. The private network prevents direct storage access. The drill does not capture packets at storage |
| `engine-other-job` | A simultaneous job cannot read the first job's files, credentials or environment, including through process files in `/proc` |
| `engine-no-isolation` | Both profiles refuse the [tested overrides](../../tests/engine/machine.sh) before restic starts and name the missing protection. The syscall probes check io_uring setup, opening by handle and changing core limits. The UID check requires the dynamic range. The drill separately checks native syscall architecture and distinct job users. These checks do not attest every filter rule. A closed gate refuses even on a capable host |
| `engine-wrong-checksum` | Replacing the program between starts stops the second start before any credential reaches it |
| `engine-output-is-untrusted` | Mark secrets and file contents, including an unknown secret in an error. Nothing in arguments, logs, results or leftover files. A filter kill and an abort must leave the core flag clear and no marker in the exported journal. Malformed, oversized or endless stdout cannot give success. Discard stderr. Missing local password file, wrong password, partial backup and timeout are distinct |

**What #26 exposes.** Only the local Ark service can ask systemd for a fixed program over the Unix sockets. It cannot select an executable, pass flags, choose a host path or manage units. One process gets a private PID and network namespace, a separate file system view, bounded memory-backed staging and one loopback listener passed to the caller for HTTPS CONNECT. The caller binds that proxy to the job and its one storage, applying A8 at every connection. The service gets one repository password and one storage identity. Only the engine process gets storage keys in its environment. Its password comes through a descriptor. No user configuration or engine cache is shared.

**What #28 adds.** A third profile, `create`, with its own socket, user and empty root. It has the profile of `check`: no capability and no source. It gets the maintenance identity of one storage and the two passwords of one new repository, each through a descriptor. It runs four fixed commands: `init`, `key add`, and `key list` with each password. The caller gets the ID of the repository and the IDs of the two key files, and nothing else of the output. The tests of this gate run with it too.

**Crash reports and user keys.** A host crash collector can receive memory and environment data even with a zero core limit. On Linux amd64 both core limits must be one byte and the job must be unable to change them. Socket collectors bypass this guard. Before accepting credentials and again before starting restic, Ark refuses jobs if it cannot read `/proc/sys/kernel/core_pattern` or the pattern starts with `@` (including `@@`). The host must keep the pattern safe for the life of each job.

The filter denies kernel keyring calls so a job cannot store keys for a later user of its UID. It denies `memfd_create` to keep job-chosen memfd names out of executable paths in audit logs. Each kernel or audit crash record can still carry a process name of up to 15 bytes chosen by the job. A segfault record can also carry a file name of up to 255 bytes and 64 bytes of job memory in hex. A job can change these between crashes and generate repeated records, limited by the kernel's log rate. We accept the risk of disclosure across those records. Hosts that want to remove the segfault lines set `debug.exception-trace=0`.

**Coverage of the tests under each threat for restic**

| Threat | G4 row or reason for a separate test |
| --- | --- |
| 2 | `engine-other-job` and `engine-full-profile`. Dump theft and row substitution remain in A5. This boundary neither assigns workers nor accepts their results. Wrong organization, zone or pool and reassigned attempts belong to G3 and G5. Credential issuance and provider refusals remain in G3 |
| 8 | `engine-output-is-untrusted` and `engine-proxy-ends` for both profiles. No database writes, traces, metrics, notifications or agent orders here. Repeat the marker search when each sink exists. Refused agent orders wait for G3. Killing a download and checking cleanup at restart waits for G6 |
| 12 | `engine-full-profile`, `engine-other-job` and `engine-no-isolation` cover confinement. No extraction or target copy here. G6 owns the hostile archives for each format, including path and link tricks, mounts, devices, modes, case collisions, bombs, outside checksums and kills during every step |
| 13 | `engine-other-ways-out`, `engine-proxy-ends` and A8 including `egress-only-one-client`. Children inherit the profile. No second allowed destination exists in this process. Other programs and both directions of a two-process transfer need their own runs before use |

**Evidence:** for each program and platform, with the profile and the image by checksum.

### G5. Verification and restore tests

**Off:** the words "integrity verified" and "restore tested", for every backup. Threat [19](#19-false-assurance).

- "Verified" needs all data. "Tested" needs an equal comparison of exactly this recovery point. **A restore never makes a point verified.**
- Both come from a worker that did not make the backup, after the point was received and inside its own attempt. ID, source and producer of a point never change.
- A prune ends both. Reading all data brings back "verified". "Tested" needs a new comparison.

| Test | Safe result |
| --- | --- |
| Restore test that ended before the point was received (P2) | Refused. **Sketch** |
| Snapshot ID changed after the check (P3) | Refused. **Sketch** |
| The producing worker verifies its own backup (P11) | Refused. **Sketch** |
| Result for another point, place or organization, from a lost attempt, late | Raises nothing. **Sketch** |
| Old comparison after a prune and a new full read | "Verified", not "tested". **Sketch** |
| One changed byte, a missing pack, an exchanged index, with the real restic | Not verified, and every point concerned is named |
| An agent reports a backup, and the repository has no such snapshot | Stays "reported". Not "created", and never more than that |

**Evidence:** real repositories with planted damage, for each version of restic.

### G6. Restores and downloads

**Off:** file lists, previews, downloads and restores. Threats [7](#7-unauthorized-restoration), [11](#11-malicious-backup-contents), [12](#12-unsafe-archive-extraction).

- Releasing contents on the source and restoring on the target are two rights, checked again at the start.
- Isolated extraction, then Ark's own check, then a restricted copy that keeps the target. The same checks when files are moved instead of copied.
- An agent restores with its own access. Data for **another** machine goes through a worker, never as a password or reader credential of the source.
- What was left out makes the restore "partial". Restoring over existing data needs [G2](#g2-approvals-contacts-and-grants).

| Test | Safe result |
| --- | --- |
| The set of hostile archives, with the real programs, copied and moved | Everything outside the target is unchanged by checksum |
| Allowed source and forbidden target, the reverse, a right that ends while the job waits | Refused |
| Restore that names the agent's key, policy, hooks or service, directly and through links and mounts | Refused |
| Killed in the middle of every step | No plain text is left after the next start |
| Link used twice, or by another person | Refused |
| The exact snapshot is compared with what the restricted copier has left **in the destination,** once copied and once moved: names, types, contents, owners, rights, times, links, attributes, ACLs and capabilities | Equal, or each difference is named |
| Metadata is lost on the way and every program ends with 0 | The omission is named, and the restore is "partial" |

**Evidence:** for each platform, with the versions of the programs.

### G7. Deletion

**Off:** `forget`, `prune`, giving up a machine or repository, and removing one snapshot in PBS. There is no way to delete a backup in Ark before. Threat [14](#14-retention-policy-abuse).

- One plan with a fixed list of full IDs. The whole batch is judged together with everything that is still pending.
- **The place is reserved for the whole plan,** from before the first check until the result is published: no new access, no other job, no run of an agent. It is given back only with evidence that everything admitted before has ended. A refused credential is no such evidence.
- What a job needs is **derived from its kind and place.** Fields that do not belong there are refused, each step runs once, and the command is built from the locked list.
- Order: writers out, published inventory, a way back that was tried, everything checked again, `forget`, `prune`, new inventory, all data read, published and read back, writers in.
- In PBS: one snapshot that a person has chosen. Never a batch.

| Test | Safe result |
| --- | --- |
| Untested `forget` with a spare field (P4), without attempts left (P12) | Not given out. **Sketch** |
| New writer while the plan is open (P5), other job between two steps | Refused. **Sketch** |
| Prune recorded before forget, inventory only listed, sample instead of all data | The plan does not close. **Sketch** |
| Two plans that together leave no good copy, at the same moment | One is refused. **Sketch** |
| **A false index from a compromised writer, with the real restic** | The good copy stays, or prune does not start |
| Killed and restarted at **every** transition | The last recoverable set is still complete, shown by a restore |
| Worker is lost and goes on deleting | The place stays reserved |
| Hold or changed policy between plan and start | The plan stops. **Sketch** |
| Anomaly, lost right, dependent recovery plan, between plan and start | The plan stops |

**Evidence:** for each version of restic with each provider, and for each version of PBS.

### G8. Retention that runs by itself

**Off:** every deletion that no person has ordered. Until then retention only **reports** what it would remove. Threat [14](#14-retention-policy-abuse).

- Needs an open G7 for the same combination. **Never on PBS or its buckets.** A job in another product that deletes for Ark is never created or started.
- Counts by Ark's time of receipt. A shorter policy waits 72 hours and is then checked again.

| Test | Safe result |
| --- | --- |
| Retention for a PBS (P10) | Refused. **Sketch** |
| Thousand new snapshots, forged times, changed clock | No good older point becomes removable |
| No new backup, open anomaly, everything unverified | Nothing is removed |
| Report and later deletion compared for 30 days on a test installation | The same lists |

**Evidence:** the 30 days with their lists.

### G9. Immutability

**Off:** the words "immutable" and "locked", locks set or extended by Ark, and the credit in the 3-2-1-1-0 report, for every provider. Threat [5](#when-ark-may-say-immutable).

- The claim belongs to one recovery point and one published inventory: a frozen list of object versions, bound to repository, bucket, account and configuration, stored outside Ark and read back.
- It ends when the list and the present state differ, after a move or a prune, and at the earliest end of a lock.
- Locks are extended **and read back before** the new evidence is published. The last recoverable set stays locked the whole time.
- A guarantee for the bucket as a whole, a sample or a test object never replaces the end date of each version.
- In a bucket with a default retention the [registration test](#a7-registering-a-storage) finds no version without a lock, so such a bucket cannot be registered. How the rights of a credential are tested there, the bypass of governance too, is part of the design for this gate.

| Test | Safe result |
| --- | --- |
| Another object in the list with the same count (P7) | No claim. **Sketch** |
| Repository moved to another storage (P13) | Refused. **Sketch** |
| One version without a lock, in governance mode, past its end, missing | No claim. **Sketch** |
| Deletion refused **by the lock** and not by a policy | Tried with an account that may delete versions |
| Everything deleted, then Ark lost directly after the claim | Restored from the list outside Ark, with the kit |
| The [full list](#when-ark-may-say-immutable) for each provider | Passed |

**Evidence:** for each provider and version, with the list, version IDs and end dates.

### G10. Recovery called "proven"

**Off:** the word "proven" for a kit, a repository or an organization. Threat [20](#20-loss-of-keys-or-of-ark-itself).

- Said about the **organization** only when every repository with data was restored without Ark, also retired ones and those in the middle of a change of password. Before that: "1 of 2 tried without Ark".
- The number of one generation is shown only with the number of the generation.
- A new generation, storage, account, format or source key ends it.

| Test | Safe result |
| --- | --- |
| Untried repository moves to generation 2 (P6) | "1 of 2", not proven. **Sketch** |
| Right password with the key file of another repository | Refused. **Sketch** |
| Each line of the [table of needed things](#20-loss-of-keys-or-of-ark-itself) missing once | A clear message about this thing |
| Restore with the checkpoint of another repository | No proof |

**Evidence:** the record of each cold restore, made by a person on an empty machine.

### G11. Proxmox beyond metadata

**Off:** everything except the version, lists and states that a read-only token shows. **This exception begins in Phase 3.** Before that there is no Proxmox code at all. **Reading contents, file lists and encrypted blobs is privileged** and is off too. So are starting a verification, protection, backup, restore, garbage collection, sync, deletion and starting a guest. Threat [18](#18-integrations-with-broad-rights), [Proxmox](../integrations/proxmox.md).

- One switch and one token for each mode. Version and rights are read again before **each** operation. An unknown version switches the mode off, and nobody can confirm it away.
- The reservation is for the **real server,** across addresses, connections, projects, namespaces and organizations, and also for work that reaches it through PVE. It stays when the result of a task is lost.
- A dedicated server belongs to one organization. Without exceptions.

| Test | Safe result |
| --- | --- |
| Contents from a server whose version nobody tested (P9) | Not given out. **Sketch** |
| Two jobs at one server through two connections, and one through PVE | They exclude each other. First part: **sketch** |
| Upgrade, or fewer rights, between order and start | Refused, and the switch goes off |
| Result of a task lost | The server stays reserved until its real task list was read |
| "Back up now" with `remove=0` beside existing prune rules | No other backup disappears |
| Two organizations on a shared PBS, every operation | Neither sees or changes anything of the other |

**Evidence:** for each cell of the [table of versions](../integrations/proxmox-compatibility.md), with commands, rights and task logs. The early test runs do not count, because their commands were not kept.

### G12. Hooks

**Off:** running a command before or after a backup. Threat [17](#17-hooks-as-a-remote-shell).

- A name from the server, a file of root on the machine, a fixed list of values.

| Test | Safe result |
| --- | --- |
| Free command, path instead of a name, shell characters, file that others can write | Refused by the agent |
| Restore that writes a hook, then a backup that calls it | The restore is refused |
| Endless hook, hook that looks for repository secrets | Ended. Finds none |
| Crash in the hook | The local intent of the run is there, because it was written before |

**Evidence:** with the real agent on each platform.

### G13. Updates of agents

**Off:** updates that Ark offers. Until then a person installs the package. Threat [10](#10-supply-chain-attacks).

| Test | Safe result |
| --- | --- |
| Wrong signature, product or platform, older or withdrawn version | Refused |
| Interrupted at each step, also by loss of power | The old or the new version runs, with identity and queue |
| Signing identity exchanged with the offline key | The new one is accepted, the old one refused |

**Evidence:** a signed release and a rehearsal of the exchange.

### G14. Other sources

**Off:** databases, Kubernetes, containers and every source that is not named here. Each gets its own table here **before** its first line of code. The least that each needs: a member without the right while the token could do it, a token with too many rights, a hostile dump or workload on the isolated target, and a failed dump that leaves no backup that looks good. For operations that are not sources, [rule 7](#later-phase-gates) says the same.

## Overview

**Every row has the status "Gate".**

| # | Threat | STRIDE | Owner issue | Phase 1 | Later |
| --- | --- | --- | --- | --- | --- |
| 1 | [Compromised agents](#1-compromised-agents) | S, T, I, E | #12 | [A10](#a10-nothing-else-exists-and-everything-has-a-limit) | [G3](#g3-agents-and-their-access), [G4](#g4-programs-that-ark-starts), [G13](#g13-updates-of-agents) |
| 2 | [Compromised backup servers](#2-compromised-backup-servers) | T, I, D, E | #7, #12 | [A1](#a1-deny-by-default), [A5](#a5-secrets) | [G3](#g3-agents-and-their-access), [G4](#g4-programs-that-ark-starts), [G5](#g5-verification-and-restore-tests) |
| 3 | [Malicious administrators](#3-malicious-administrators) | T, R, D | #8, #15 | [A3](#a3-roles-service-accounts-and-keys), [A4](#a4-audit-log) | [G2](#g2-approvals-contacts-and-grants) |
| 4 | [Repository credential theft](#4-repository-credential-theft) | S, I, D | #9 | [A5](#a5-secrets), [A7](#a7-registering-a-storage) | [G1](#g1-first-repository-and-recovery-kit), [G3](#g3-agents-and-their-access) |
| 5 | [Ransomware](#5-ransomware) | T, D | #15, #12 | – | [G7](#g7-deletion), [G8](#g8-retention-that-runs-by-itself), [G9](#g9-immutability) |
| 6 | [Backup tampering](#6-backup-tampering) | T | #12 | – | [G5](#g5-verification-and-restore-tests), [G9](#g9-immutability) |
| 7 | [Unauthorized restoration](#7-unauthorized-restoration) | I, T, E | #8, #12, #13 | [A3](#a3-roles-service-accounts-and-keys) | [G2](#g2-approvals-contacts-and-grants), [G6](#g6-restores-and-downloads) |
| 8 | [Sensitive data exposure](#8-sensitive-data-exposure) | I | #7, #8 | [A5](#a5-secrets), [A9](#a9-the-web-app) | [G4](#g4-programs-that-ark-starts), [G6](#g6-restores-and-downloads) |
| 9 | [Cross-tenant access](#9-cross-tenant-access) | I, E | #8 | [A1](#a1-deny-by-default), [A6](#a6-one-owner-for-each-bucket), [A7](#a7-registering-a-storage) | [G3](#g3-agents-and-their-access), [G11](#g11-proxmox-beyond-metadata) |
| 10 | [Supply chain attacks](#10-supply-chain-attacks) | T, E | #7, #12, #16 | [A10](#a10-nothing-else-exists-and-everything-has-a-limit) | [G13](#g13-updates-of-agents) |
| 11 | [Malicious backup contents](#11-malicious-backup-contents) | T, E | #10, #12 | [A9](#a9-the-web-app) | [G6](#g6-restores-and-downloads), [G14](#g14-other-sources) |
| 12 | [Unsafe archive extraction](#12-unsafe-archive-extraction) | T, E | #12, #13 | – | [G4](#g4-programs-that-ark-starts), [G6](#g6-restores-and-downloads) |
| 13 | [Server-side request forgery](#13-server-side-request-forgery) | I, E | #8, #9, #13 | [A8](#a8-one-way-out-to-the-network) | [G4](#g4-programs-that-ark-starts) |
| 14 | [Retention policy abuse](#14-retention-policy-abuse) | T, D | #12, #15 | [A10](#a10-nothing-else-exists-and-everything-has-a-limit) | [G2](#g2-approvals-contacts-and-grants), [G7](#g7-deletion), [G8](#g8-retention-that-runs-by-itself) |
| 15 | [Resource exhaustion](#15-resource-exhaustion) | D | #7, #12 | [A10](#a10-nothing-else-exists-and-everything-has-a-limit) | [G3](#g3-agents-and-their-access), [G6](#g6-restores-and-downloads) |
| 16 | [Stolen accounts and keys](#16-stolen-accounts-and-keys) | S, E | #8 | [A2](#a2-sign-in), [A3](#a3-roles-service-accounts-and-keys) | [G2](#g2-approvals-contacts-and-grants) |
| 17 | [Hooks as a remote shell](#17-hooks-as-a-remote-shell) | E, R | #12, #14 | [A10](#a10-nothing-else-exists-and-everything-has-a-limit) | [G12](#g12-hooks) |
| 18 | [Integrations with broad rights](#18-integrations-with-broad-rights) | E, T | #13, #14 | [A10](#a10-nothing-else-exists-and-everything-has-a-limit) | [G11](#g11-proxmox-beyond-metadata), [G14](#g14-other-sources) |
| 19 | [False assurance](#19-false-assurance) | R, T | #10, #12, #15 | [A9](#a9-the-web-app) | [G5](#g5-verification-and-restore-tests), [G10](#g10-recovery-called-proven) |
| 20 | [Loss of keys or of Ark itself](#20-loss-of-keys-or-of-ark-itself) | D | #9, #16 | [A5](#a5-secrets) | [G1](#g1-first-repository-and-recovery-kit), [G10](#g10-recovery-called-proven) |

Threats 1 to 15 are the list in section 23 of the brief. 16 and 18 come from section 19, 17 from sections 11 and 12, 19 from sections 16 and 17, 20 from sections 23 and 24. Actions nobody can deny later (R) are handled by the [audit log](#audit-log).

## Threats

The controls below are what is known today about each threat. Those that are not in the [baseline](#phase-1-baseline) are material for the design of a later phase, and the [gate](#later-phase-gates) says what that design has to show.

### 1. Compromised agents

Phase 1: [A10](#a10-nothing-else-exists-and-everything-has-a-limit) · Later: [G3](#g3-agents-and-their-access), [G4](#g4-programs-that-ark-starts), [G13](#g13-updates-of-agents)

Malware or a person takes over a protected machine and uses the agent's identity, keys and connection, also after Ark has revoked it.

**Enrollment**

- An administrator creates the machine in Ark first. The token belongs to this one machine, works once and for one hour *(proposed)*. It contains the fingerprint of Ark's certificate authority, so the agent knows the right server. The agent makes its key itself and sends only a certificate request.
- **The token is never an argument.** Arguments of a process [can be read by other users of the machine][proc-cmdline]. `ark-agent enroll` asks for the token at a prompt, or reads it from a file or descriptor. It never repeats it in an error, also when enrollment fails.
- **No secret before the fingerprint is confirmed.** Until then the agent may send a heartbeat and nothing else: no job, repository, password or storage credential. An organization cannot switch this step off. There are exactly two ways:
  1. **A person** compares it. The agent shows the fingerprint of its key on the machine. The administrator reads it there, or over their own access to the machine, not from a message that came through Ark.
  2. **The installer** reports it, for automatic installation. The tool that installs the machine reads the fingerprint over its own access to that machine and reports it for this one row, with an [unattended grant](#16-stolen-accounts-and-keys) that names the row. Ark confirms only a key with exactly this fingerprint. A grant without the expected fingerprint confirms nothing.

**Identity**

- Each agent has its own certificate, valid for 30 days and renewed after 10 *(proposed)* over the existing connection. Every request checks in the database whether the identity is revoked. Revoking stops renewal and takes effect at the next request, and a request that is waiting for work is ended or answered with a refusal, never with work.
- The identity comes from the certificate, never from the message. An agent reads its own jobs and reports about itself. It cannot list machines, repositories, users or recovery points of others.
- **Copied certificates.** Every request of an agent shows two random values: the last one that Ark has accepted, and the next one. The agent makes the next one itself and writes it to its disk before it sends it. A request for orders moves on: Ark keeps the hash of the next value, and it is the last one from then on.
  - Answers can be lost, also several in a row. The agent then sends **the same two values again,** and Ark sees that it knows this step.
  - Every other pair means that two holders exist, one that went on and one that did not. Ark then stops the identity until a person has decided. A person can revoke the machine, or let it enroll again with a new token, a new key and a new comparison.
  - **Until #29 this page let Ark make the value and repeat it until the agent had shown it.** That does not find a copy that asks in turn with the real machine: each of the two gets every new value, and neither ever shows an old one. With values of the agent the two part at their first own step.
  - The agent drops what it has not sent yet when it gives up on a connection, and Ark does not work on a request that is older than ten seconds. So a request that was held up on its way is not taken for a copy.
  - **An older database of Ark looks like a copy too.** After a restore of Ark, every machine that has asked for orders since is stopped at its next request. [What to do then](../operations/agents.md#when-the-database-of-ark-was-set-back) is in the guide. Whether an operator gets a way to accept the next value once is open, and the owner decides it before G3 opens.
- **A certificate ends on open connections as well.** TLS looks at the date only when a connection begins. So Ark compares it again with each request, and answers `certificate_expired`. The agent ends when its own clock agrees. When only one of the two clocks says so, the agent goes on trying, because a clock that jumps must not end every agent.
  - **This finds a copy only when both holders connect.** A copy that is used while the real machine never comes back looks like the machine.
- What an agent sends is untrusted: sizes, names, logs and results are limited, checked and escaped.

**Access to the storage**

- **One repository with its own password for each machine** ([ADR 0002](../adr/0002-backup-engines.md#one-repository-for-each-machine)). Whoever has the password of a restic repository can read the backups of all machines in it, and a password change does not help afterwards ([restic][restic-threat]). A repository that several machines share is **one disclosure domain**: one compromised machine opens the backups of all of them, and all of them need a new repository afterwards. Ark lists these machines before it allows sharing. Sharing between organizations is never possible.
- **An agent never gets the credential of the storage.** It gets access of its own, for one repository and with an end. There are two ways and no third:

  | | Gateway | Direct |
  | --- | --- | --- |
  | What the agent holds | Nothing. The gateway checks its certificate, the repository and the end at **every request** | A credential that Ark's side has issued for this machine and this prefix, with an end |
  | Who enforces the prefix and the end | Ark | The provider |
  | Deleting | Refused, except below `locks/` | Refused by the provider, except below `locks/` |
  | Overwriting | Refused | Refused by the provider, or the bucket has versioning and Ark knows the [good versions](#when-ark-may-say-immutable) |
  | After a revocation | Ends at once | Ends when the provider refuses it, or at its end |

- **Direct access needs proof first.** For each storage Ark tests with a credential of its own: another prefix is refused, a deletion outside `locks/` is refused, overwriting is refused or the recorded good version was brought back, and the credential stops at its end. If one of these four is missing, **direct access is refused** and only the gateway remains. A warning is not a replacement.
- What the providers offer differs. AWS roles give [temporary credentials for at most 12 hours][sts], and a policy can have [an end date][iam-dates]. Backblaze has [keys with a prefix and an end][b2-key], Cloudflare R2 [temporary credentials][r2-temp]. Of these ways, only temporary credentials of MinIO [ran with restic](../adr/spikes/0002-engine-spike.md#replay). The rest is a test for [G3](#g3-agents-and-their-access) in Phase 2.
- A provider with one key for everything cannot be used at all, not even through the gateway, because the [reader and maintenance identities](#4-repository-credential-theft) would be the same.
- Overwriting: Amazon S3 can demand conditional writes, but restic 0.20.0 asks for none in its source ([ADR 0002](../adr/0002-backup-engines.md#append-only-and-object-lock)). Retention and prune run elsewhere ([threat 14](#14-retention-policy-abuse)).
- **Offline schedules** contain only backups that were authorized before. They contain no deletion, no restore and no new hook. Before each run the agent writes down on the machine which approved schedule it follows, and reports that later. How long they continue without contact is a choice of availability for each machine, 14 days at most *(proposed)*, and never longer than the access lives. With credentials of 12 hours that is 12 hours. The agent counts the time itself, so on a compromised machine only the end at the gateway or storage counts.

**Local policy.** The other direction is as important: whoever controls the control plane must not own every machine. A file that only root can write on the machine limits what the control plane may ask:

- allowed paths, allowed restore targets, allowed hooks, and whether overwriting is allowed
- **repositories and destinations:** the ID of the restic repository, and host, port, bucket and prefix. Before each backup the agent compares the ID in the repository with the pinned one. A new repository or address from the control plane is refused until root has added it on the machine

The agent enforces the policy and reports refusals. The control plane can show it and cannot change it.

**What of it exists since #29.** The policy has one setting, `allowed_orders`, because there is one kind of order. The agent reads the file again for each order. It refuses **every** order when the file is missing, is not owned by root, can be changed by others, or has a line that it does not understand. A setting that would have no effect yet is such a line, so nobody relies on a protection that is not there.

| Test | Safe result |
| --- | --- |
| `agent-outside-policy` | An order that the policy does not allow, and any order while the policy cannot be used: not carried out, reported with its reason, and shown in Ark with an audit event. The same order runs after root has allowed it |
| `agent-only-itself` | See [G3](#g3-agents-and-their-access) |

**Files that no restore may touch:** the agent's program, restic, the service unit, the agent's key and state, the local policy, hook files and the directories above them where they could be exchanged. The check runs on the real path, after links and mounts, and applies also when overwriting is allowed. A restore of a complete system runs from a rescue system onto a disk that is not in use, and the machine enrolls again afterwards.

**Files that never go into a file backup.** Refusing to restore them is not enough, because whoever may download a backup reads them there. So the agent leaves these out, by their real path, also when a wider path such as `/` or `/var` was chosen, and nobody can switch that off:

- the agent's key, certificate, state and local policy, `/etc/ark`, and on the machine of the control plane its secrets and the key of the certificate authority
- the data directories of running databases. A copy of files that change meanwhile is no backup

Each path left out is reported. The ways that exist instead: the machine [enrolls again](#20-loss-of-keys-or-of-ark-itself), Ark's own backup covers the control plane, and databases have their own jobs. Ark finds data directories from the running services it knows. One that it does not recognize is a gap, so the wizard asks for databases.

**Revoking an agent** has five steps, and Ark shows each one separately:

1. End its connections, refuse renewal, cancel its jobs.
2. End the storage access in the gateway or at the provider, then try a copy of the old credential and see it fail. Until that has happened, or the end has passed, Ark lists the machine under **residual access** with the time: "can still write until …".
3. Stop retention and prune for its repository, and mark the recovery points that arrived since the suspected time.
4. Create a new repository with new passwords and bring the good recovery points over. **Not with `restic copy`,** which has [both places in one process](#allowed-origins). A worker restores with the reader of the old repository into an isolated staging directory, and a second process with bounded access to the new repository only backs it up from there. That makes a **new** snapshot. Ark keeps with it the ID of the old one, its source and its original time of receipt, which retention counts by.
   - Ark compares contents and metadata with the old recovery point. If anything is missing, the copy is partial and the original stays. A reduced copy never replaces the last complete one, also when its restore test passed.
5. Test a restore from the new repository. Only then, and only with complete copies, can a person close the revocation, and the old repository can go through the normal [deletion check](#14-retention-policy-abuse).

Ark never shows a single "revoked" for all of this.

**Tests that must exist:** an enrollment token used twice, too late, for another machine and in another organization; an agent without confirmed fingerprint that asks for a repository; a revoked agent with an open connection; a **revoked agent without connection that writes to the storage with its copied credential**, before and after the end; an agent that asks for or reports about another machine; agent credentials that try to delete, to overwrite, and to read or write the prefix of another machine; **two machines in one bucket, one of them revoked while it is not connected,** and the other goes on; a direct credential for a storage whose tests are missing; a token in the process list and in the output of a failed enrollment; an installer that reports another key; two lost answers in a row with a new connection value; a job outside the local policy; a repository exchanged for another at the same address, and an address exchanged for another; a copied certificate used at the same time and one after the other; a waiting request at the moment of the revocation; a restore that targets a hook, the local policy or the agent's state, directly, through a link and through a bind mount; a **backup with the default selection and one of `/`**, searched afterwards for the agent's key, `/etc/ark` and the data directory of a running PostgreSQL, and the same with a link and a bind mount to them.

**Remaining risk:** backups made after the takeover cannot be trusted, and everything the machine can read is lost. Encrypted data that was copied before step 4 stays readable for whoever has the password. A writer can remove and create files below `locks/`, and so delay or disturb the maintenance of its own repository. Between a revocation and the proven end, a copied direct credential can still add and overwrite objects of its own repository.

### 2. Compromised backup servers

Phase 1: [A1](#a1-deny-by-default), [A5](#a5-secrets) · Later: [G3](#g3-agents-and-their-access), [G4](#g4-programs-that-ark-starts), [G5](#g5-verification-and-restore-tests)

Someone controls the control plane, a worker, the database, or an attached PBS.

**Controls**

- **A worker proves who it is for every job.** It belongs to one organization or to the shared pool, and an organization has to allow the shared pool. In the transaction that gives out a job, Ark checks the certificate, the organization or pool, the zone, the ability, for an agent the named machine, and the rights of that moment. Only then are the instructions sent. Attempts and results are bound to the same runner by the database, and a result that comes after the job went to someone else raises no state.
- Secrets in the database are encrypted with AES-256-GCM and a key from `ARK_SECRET_KEY`, and bound to their row. A stolen database copy or dump does not open repositories.
- `ARK_SECRET_KEY` and the key of the agent certificate authority come from files or a secret store, not from the database, and never appear in the process list, logs or API.
- **The key of the certificate authority** is made by `ark-server make-agent-ca`, which writes it to the file of the setting, refuses to replace one that is there, and prints only the fingerprint. The server refuses a file that others can read. Whoever has this key can make a certificate for a server or an agent, but a certificate alone is not enough for an agent: Ark also compares the key with the one that a person has confirmed. Without the key every machine has to enroll again.

| Test | Safe result |
| --- | --- |
| `agent-ca-key-hidden` | The key is in no table, log, answer, argument or environment, and not in the output of the command that made it. A second `make-agent-ca` leaves the file as it is. A file that others can read, and one that is no such key, stop the start of the server |

- Workers get the credentials for one job, for its duration. Each job is its own [isolated process](#12-unsafe-archive-extraction) with its own directory and an unprivileged user, and without the database password. A worker that backs up, browses, **verifies or tests a restore** never gets credentials that can delete.
- The local policy of each machine limits orders to agents, also those of a real control plane. That includes the destination of its backups.
- Agent updates need a release signature that the control plane cannot make ([threat 10](#10-supply-chain-attacks)).
- Copies with Object Lock in compliance mode, or offline, survive the loss of the whole instance.
- An attached PBS is not trusted. Encrypted backups are opened only with the key on Ark's side, and its answers are untrusted input.

**Tests that must exist:** a database dump alone opens nothing; a secret moved to another row is refused; a worker of another organization, of another zone, and of the shared pool without permission asks for a job; a result after the job went to another worker; a job cannot read the directory, environment (`/proc/<pid>/environ`) or credentials of another; a backup job and a verification job have no credentials that can delete.

**Remaining risk:** the control plane can use every repository password that it stores, including the recovery password of each organization. Whoever controls it while it runs can read those backups. The answer for the most sensitive data is a repository whose password only the agent and the owner have. Ark then cannot browse, verify contents or restore without that agent, and must say so. The [architecture](../architecture/overview.md#who-holds-which-key) does not plan this mode before Phase 6.

### 3. Malicious administrators

Phase 1: [A3](#a3-roles-service-accounts-and-keys), [A4](#a4-audit-log) · Later: [G2](#g2-approvals-contacts-and-grants)

An administrator, or someone with their account, destroys backups, weakens protection, reads data, or decides who the second person is.

**What needs a second person**

- Deleting a repository, a protected recovery point, the last good copy of a machine, or many recovery points at once.
- Shortening retention, turning off immutability.
- Every display or export of encryption material. The only exception is the [first delivery](#20-loss-of-keys-or-of-ark-itself) in an organization that has no repository yet.
- Sending the backups of a machine to another repository. Whoever knows the password of the new one can read everything from then on.
- Everything that changes **who can approve**, below.

Rights are separate ([matrix](#rights-from-section-19)). Managing backups does not include deleting them, changing retention, or reading contents.

**Who may approve**

- Approvers are a list of named people for each organization, not a side effect of a role.
- These changes need the approval of the people who are approvers **before** the change: adding or removing an approver; resetting the password, second factor or sign-in provider of an approver for them; removing an administrator; the numbers and waiting periods; turning approval off; the notification contacts; changing to or from single-owner mode.
- **In an emergency** an administrator can freeze an account at once: its sessions and keys end. A frozen approver stays on the list and still counts, so freezing can stop protected actions and never makes them easier.
- An approver can approve 72 hours *(proposed)* after the **latest** of these: the grant, an account recovery, a reset of a sign-in method. This applies to old members too, not only to new ones.
- **Protection never gets weaker by itself.** With fewer than two approvers who can act, the actions above stop. Ark does not change to single-owner mode. The way out is a procedure of the operator on the server, with 72 hours of waiting, a notice to all contacts and an audit event.

**Single-owner mode** is for organizations with one person. It is chosen when the organization is created, or later with the approval of the existing approvers.

- Instead of a second person, a waiting period of 72 hours *(proposed)* applies.
- At least one contact is independent: another person, or a mailbox with its own sign-in. It must be **confirmed, for as long as the mode is on**. A channel that is only for alerts, an unconfirmed address and an address of the owner do not count. Editing the address of a contact ends its confirmation, so a new contact is added and confirmed first and then exchanged.
- **Notices belong to the contacts at the time of the request.** Every contact gets its own link that can only cancel. An exchange of contacts later neither redirects the notice nor ends the right to cancel. Changing a contact takes the same waiting time, with a notice to the old one.
- **The wait begins when the independent contact's channel has accepted the notice,** not with the request. If it cannot be delivered, nothing begins, and the interface says so. It can be cancelled until the last moment. The author cannot shorten it.
- The interface says that this protects against a stolen account and not against the owner.

**What an approval is**

- It names one operation: the action, the source and destination with their IDs, the version of the policy, credential or repository, the exact list of affected recovery points, who asked and who approved.
- The one who approves is another person, signs in again at that moment, and sees exactly this content.
- It is usable for 24 hours *(proposed)* and once. **The 24 hours begin** with the decision of the second person, or in single-owner mode at the end of the 72 hours of waiting. When the operation starts, Ark checks in one transaction that the approval is unused, that **both people still have their rights and may still approve or ask**, and that nothing it names has changed, and then marks it as used ([OWASP][owasp-tx]). Any difference needs a new approval. A change that waits before it takes effect uses the approval when it is planned, and Ark [checks everything again](#14-retention-policy-abuse) at the end of the wait.

Every one of these actions is in the audit log with the state before and after, and can be exported to a place outside Ark.

**Tests that must exist:** one person cannot request and approve, also not through a second key or service account; an existing member who becomes approver cannot approve for 72 hours; the same after a password reset; one administrator cannot remove, reset or freeze approvers until only their own people are left; an organization with one approver left stays strict; the waiting period cannot be shortened by its author, and a contact cannot be exchanged first; single-owner mode with an unconfirmed contact, with the owner's own address, with a channel for alerts, and after the contact was edited; a notice that cannot be delivered; the old contact cancels after the exchange; for each thing an approval names, a change between approval and start stops the operation; the same approval used twice at the same time.

**Remaining risk:** two accounts of the same person count as two people for Ark. Only the organization can prevent that. The **operator** of the instance is trusted. With the database, the configuration and the storage account, they can read everything and delete everything that the storage lets them delete. Approval inside Ark does not stop them. Only storage under another person's control, Object Lock in compliance mode or an offline copy does. Governance mode is not enough, because an account with `s3:BypassGovernanceRetention` [can remove it][s3-lock].

### 4. Repository credential theft

Phase 1: [A5](#a5-secrets), [A7](#a7-registering-a-storage) · Later: [G1](#g1-first-repository-and-recovery-kit), [G3](#g3-agents-and-their-access)

Access keys, repository passwords or integration tokens leak from Ark, an agent, a backup, a log or a provider.

**Controls**

- **Three identities, on Ark's side:** **reader** for browsing, restore and verification, **maintenance** for forget, prune and locks, and an **issuer** that can only make [bounded access](#1-compromised-agents) for one machine. Ark tests what each can really do. A reader that can delete anything is refused, and so is any identity that can delete versions or bypass a lock. A storage where these cannot be separate is refused.
- **Leaving out a right is not enough.** On the tested MinIO an identity with `DeleteObject` and without `DeleteObjectVersion` could [delete a single version](../adr/spikes/0002-engine-spike.md#replay), although [Amazon documents a separate right][s3-delete]. So the policy of every identity **denies** `s3:DeleteObjectVersion` and `s3:BypassGovernanceRetention` explicitly, and Ark [tests the refusal](#a7-registering-a-storage) on a version that is known to have no lock, where a lock cannot hide the result.
- Credentials are scoped to one [bucket that belongs to Ark](#9-cross-tenant-access) and one prefix. The guide has a minimal policy for each provider. Both identities may also list the names in the bucket, because restic finds its key files that way. A bucket has one owner and one storage, so these are no names of anybody else.
- The API never returns a stored secret, also not to the person who entered it. What Ark makes itself is shown once, to the receivers that [A5](#a5-secrets) names. The [delivery of a recovery password](#20-loss-of-keys-or-of-ark-itself) is a separate path with its own rules, behind [G1](#g1-first-repository-and-recovery-kit) and [G2](#g2-approvals-contacts-and-grants). Secrets print as `[redacted]`.
- Programs never get secrets as an argument. restic reads its password from a file descriptor. Access keys go through the environment of this one process, which no other job can read ([ADR 0002](../adr/0002-backup-engines.md#how-restic-is-used)). `proxmox-backup-client` has [variables and descriptors][pbs-env] for this.
- Rotation is built in: enter the new credential, test it, switch, then remove the old one. Ark shows the age and expiry of each.
- Both passwords of a repository are made of 256 random bits, because an agent can read the key files and try to guess.
- Whoever knows one password of a repository can add another. So Ark records the IDs of the key files it made and reports any other, when a person orders the check and before each maintenance.
- A leaked storage credential is not a leaked password. The answer to each is different, and Ark explains it: new access keys for the first, a **new repository** for the second. A leaked **recovery password** means a new repository for every machine of the organization.

**Tests that must exist:** no secret in any API answer, log, trace, error, audit event, process list or crash report; rotation while a job runs; an agent's access, a reader or an issuer with too many rights is refused; the deletion of a version without a lock is refused for every identity; a key file that Ark did not make is reported.

**Remaining risk:** restic states that a leaked key cannot be revoked without [encrypting the whole repository again][restic-threat]. The old copy stays readable for whoever has it.

### 5. Ransomware

Phase 1: nothing, the feature does not exist · Later: [G7](#g7-deletion), [G8](#g8-retention-that-runs-by-itself), [G9](#g9-immutability)

Malware encrypts the source and then tries to destroy the backups, or waits until only encrypted copies are left.

**Controls**

- Agents cannot delete ([threat 1](#1-compromised-agents)), people with a normal role cannot delete ([threat 3](#3-malicious-administrators)), and retention cannot be tricked by new snapshots ([threat 14](#14-retention-policy-abuse)).
- Every item of section 16 of the brief:

| Item | What Ark must do | Limit |
| --- | --- | --- |
| Immutable backups, Object Lock | [Prove the lock of every object version that a recovery point needs](#when-ark-may-say-immutable), and extend it in time | Only with S3 versioning and compliance mode. Only for providers that passed the tests |
| Append-only repositories | [Bounded access](#1-compromised-agents) for each machine, through the gateway or directly, tested at the storage. Without it no agent writes there | On S3 it can still overwrite. The old version comes back only with versioning and the record of good versions |
| Separate backup and deletion identities | An agent holds at most its own bounded access. Reader, issuer and maintenance stay on Ark's side, in separate jobs | The operator has all of them |
| Retention enforcement | A [minimum of good copies](#14-retention-policy-abuse) that all running deletions together cannot go below | Inside Ark only |
| Protected recovery points | A hold with a reason and an owner. Every [way to delete](#14-retention-policy-abuse) respects it. Removing it needs approval | Not immutable at the storage. The interface says "protected from deletion in Ark" |
| Multi-person approval | [Threat 3](#3-malicious-administrators) | Needs two people |
| Mass deletion detection | Count deletions for each person, repository and period, stop at a limit and ask for approval | Does not see deletions made directly at the storage. The comparison below finds those |
| Abnormal size detection | Compare new and changed data with the machine's history | An alert, never a proof |
| Unexpected file changes | Share of changed files, new extensions, data that no longer compresses | Slow encryption can stay below it |
| Repository access monitoring | Compare the objects at the storage with what Ark expects, and read the provider's access logs where they exist | Not every provider has them |
| Suspicious credential activity | New address or country, use at two places, use after rotation | Alerts only |
| Offline and isolated repositories | A copy that Ark cannot reach most of the time, with the time of the last copy | Its age is the data that can be lost |

- An alert never deletes. An anomaly **stops** retention for this machine until a person decides, so that good recovery points do not run out meanwhile. Locks are still extended.
- The restore wizard shows the last recovery point before the anomaly, and restores to a new place.

#### When Ark may say immutable

[S3 Object Lock][s3-lock] protects one version of one object until a date. It does not stop newer versions or delete markers that hide the locked one. A recovery point needs many objects, some of them years old. So:

1. **The claim belongs to a recovery point and has an end.** "Immutable until 14 January" means: every object version that this recovery point needs is locked until then or longer. The date is the **earliest** end among them. What it needs: its snapshot, all indexes, all packs including old ones that it shares with other snapshots, `config`, and the key file that fits the current recovery password. Ark takes all current objects of the repository except those below `locks/`.
2. **The claim comes from one complete inventory, not from a collection of rows.** An inventory is a numbered generation: a listing of every version, with the number of objects, the packs that the indexes name, and one checksum over the list. It counts when
   - it began after Ark received the recovery point, and after the last prune began;
   - it contains the snapshot, `config`, the key file, all indexes and every pack that the indexes name;
   - as many rows exist as were counted, so that a lost row is noticed;
   - the list is stored [outside Ark](#6-backup-tampering) **and was read back from there**. Before this receipt there is no claim.
3. **Evidence covers every version in it:** version ID, mode and end date. Ark reads them for each version, or from a complete report such as [S3 Inventory][s3-inv], which [can be up to 48 hours old][s3-lock-manage] and proves nothing for newer objects. A guarantee of the provider for the whole bucket does not replace this: the claim needs the end date of each recorded version.
4. **A version seen for the first time is not trusted.** Someone can overwrite an object before Ark has looked at it even once. restic [writes each file once and names it after the SHA-256 of its contents][restic-design], except `config`. So a worker reads the contents of each new version and compares them with the name before it records the version. `config` is recorded by the worker that creates the repository, before any agent has access.
5. **A sample is shown as a sample:** "200 of 48,311 objects checked". It never makes a recovery point immutable. Neither does a test object that could not be deleted, or a default retention in the bucket settings. They are needed, and not enough.
6. **One gap ends the claim.** An object that is missing, unreadable, without lock or with an earlier end takes away the word and the credit in the 3-2-1-1-0 report. In governance mode Ark shows "locked, can be bypassed by accounts with the right to do so". Only compliance mode counts. The list itself is frozen and bound to repository, bucket, account and configuration. A list that differs from what is there now, or a move to another storage, ends the claim too.
7. **Ark extends the version it knows, not the one on top.** A writer can overwrite a pack. The new version is then the current one. Extending it would lock the false data, while the good version runs out and the lifecycle rule removes it. A later version with other contents raises an alert and stops prune, and Ark extends the recorded version.
8. **A prune suspends the claim.** It writes packs anew, so the old inventory no longer describes the current objects. From its start until the next generation is complete, published and read back, no recovery point of this repository is called immutable. The locks of the old generation are still extended during this time, because it is the last state that is known to be recoverable. A crash between repacking and publishing leaves the claim suspended.
9. **The list survives Ark.** After an attack the bucket can look empty although every locked version is there. Only the list says which versions to bring back. Neither the newest version nor the state at a time does: the newest one can be the false one.
10. **Extending has room for failure.** A lock of 30 days, extended when fewer than 20 are left, an alert below 10 *(proposed in ADR 0002)*. When extending fails, the claim keeps its old date and ends with it.
11. **Prune does not free the space at once.** Locked versions cost money until the lock ends and a lifecycle rule removes them. Ark shows this as its own number.

**Each provider is a gate.** The combination of restic and one provider shows no immutability until all of these have passed there: a missed extension; a prune under lock; a repack under lock; an overwritten pack before an extension; versions hidden by newer ones and by delete markers; the end of a lock and the lifecycle rule, with space that comes back and nothing needed that disappears; a row that is lost from the inventory; an object overwritten before Ark saw it for the first time; a crash between repacking and publishing the new inventory; and a restore from the locked versions with only the kit and the checkpoint, after Ark was lost **directly after** the claim appeared.

| Provider | State |
| --- | --- |
| MinIO, VersityGW | Prune under a lock ran on both. On MinIO, in one replay: a locked version could not be deleted by an account without a deny rule, an overwritten pack was found, and a copy made from the recorded versions passed a full check and a comparison ([spike](../adr/spikes/0002-engine-spike.md#replay)). Everything else is open, so: disabled |
| Amazon S3, Backblaze B2 | Offered, not tested: disabled |
| Cloudflare R2, Garage, Parcel | No S3 Object Lock ([ADR 0002](../adr/0002-backup-engines.md#what-providers-offer)): not supported |

**Tests that must exist:** the list above for each provider; one old shared pack whose lock ends tomorrow, which must end the claim; a drill in `tests/recovery` where an agent and an administrator account are both taken over and an older recovery point still restores; retention stops on an anomaly.

**Remaining risk:** malware that stays quiet for longer than the retention period wins. Long monthly retention and tested restores are the answer. In compliance mode, deleting the whole provider account [still deletes the data][s3-lock].

### 6. Backup tampering

Phase 1: nothing, the feature does not exist · Later: [G5](#g5-verification-and-restore-tests), [G9](#g9-immutability)

Someone changes, replaces, rolls back or removes stored data, so that a restore gives wrong data or fails.

**Controls**

- The engine authenticates data. Changed data must fail to decrypt, never restore silently. Ark uses restic's format and adds no cryptography of its own.
- Ark keeps its own list of recovery points, with ID, time, size and engine hash, in PostgreSQL. Each verification compares it with the repository. A missing, unknown or older state is an alert, not a silent update. This covers removal and rollback, which encryption alone does not show.
- **A checkpoint outside both.** Someone who sets back the database and the repository together would pass this comparison. So Ark writes a checkpoint every day, after each maintenance and [for each new inventory of a locked repository](#when-ark-may-say-immutable) to a place that neither the database nor the repository can change, for example an account of another person with a lock, or the export of #15: recovery points with their time of receipt and their evidence, object versions with their locks, and the position of the audit log. Ark reads each one back and keeps the receipt. Ark compares all three every day, at each start and after a restore of its own database. A database that is older than the checkpoint stops maintenance.
- Verification has levels, and the interface shows which one ran: structure, a sample of the data, all data, a real restore. In the spike restic's plain `check` [did not find a changed byte](../adr/spikes/0002-engine-spike.md#7-damaged-and-missing-objects), and `check --read-data` did.
- For encrypted PBS backups the server's own verification [checks only the CRC-32][pbs-verify]. Ark shows it as "verified by PBS without key" and never counts it as verified integrity.
- Clocks and times reported by an agent are not used for ordering alone. Ark stores its own time of receipt.

**Tests that must exist:** one changed byte, an exchanged object, a deleted object, an older copy of the whole repository, an older copy of the repository **together with** an older database, and a repository from another machine. Each is found, and none restores as good.

**Remaining risk:** whoever has the repository password can write valid false backups from then on. The list in PostgreSQL shows new and missing recovery points, not whether the contents are true. Without a place for the checkpoint, a rollback of everything together is not found, and Ark says that it is missing.

### 7. Unauthorized restoration

Phase 1: [A3](#a3-roles-service-accounts-and-keys) · Later: [G2](#g2-approvals-contacts-and-grants), [G6](#g6-restores-and-downloads)

Someone reads production data by restoring or downloading it, or destroys a system by restoring over it.

**Controls**

- Viewing metadata, releasing contents and restoring are three rights. Creating backups includes none of the last two.
- **A restore to any place other than the original releases the contents.** It needs the right to release contents on the **source** and the right to restore on the **target**. Whoever controls the target can read the data, whatever the restore is called. The order names the exact target, and that target is what gets [checked again](#3-malicious-administrators) before the start. Only a restore test in an isolated target that nobody can open is not a release.
- The default is a new destination: a new guest, an empty directory, an [isolated database or cluster](#11-malicious-backup-contents). Ark never passes the engine's default blindly: [restic overwrites existing files by default][restic-restore], so Ark always sets `--overwrite never`.
- Overwriting is its own right, with a preview, a new sign-in for this one operation and the typed name of the target. The machine's local policy must allow it too.
- Download links are for one person, one file, once, for a few minutes, and check the right again when used.
- Every browse, download and restore of contents is in the audit log with source, target, person and size, also when it is refused. The owners of a resource can be told.

**Tests that must exist:** each right alone; a restore from an allowed source to a forbidden target and the reverse; someone with "restore" but without "release contents" who names their own machine as the target; a right that ends while a job waits; a target exchanged between order and start; a second use of a link; a non-empty target; PVE restores with an existing ID.

**Remaining risk:** whoever may release contents to a machine that they control can read the data. File names, which count as metadata, can already be confidential. Ark needs the right to release contents, not only metadata, for listing files.

### 8. Sensitive data exposure

Phase 1: [A5](#a5-secrets), [A9](#a9-the-web-app) · Later: [G4](#g4-programs-that-ark-starts), [G6](#g6-restores-and-downloads)

Contents, secrets or telling metadata leave through logs, metrics, notifications, support files, caches, temporary files or error messages.

**Controls**

- Secrets have their own type, which prints `[redacted]` in logs, JSON and errors.
- **Output of programs and integrations is untrusted text that may contain backup contents.** A filter that removes known secrets cannot know the password inside a file that restic failed to read. So Ark takes only named fields from structured output, such as counts, sizes, IDs and exit codes, checks each one against its allowed form, and builds results, logs, alerts and errors from these. **The raw text is thrown away.** It is not stored, not logged and not part of a support file. What a person needs instead is a code with an explanation, such as "wrong password" or "storage refused the write".
- The log of a running task in PBS or PVE can be shown live to people who may release contents of **every** resource that the task touches. Ark passes it through and stores nothing.
- **Orders to agents are logged by kind and number only.** An order such as `repository.set` contains passwords, so its contents never go to a log, a trace or an error, also when it is refused.
- Logs, traces and metrics contain IDs, counts and states. File names and paths do not go into metrics, traces or notifications.
- **Limits before parsing.** Answers, task logs, decoded data, temporary files and the memory of a worker have a maximum that is checked while reading. Too much ends the job with a clear error.
- Plain text on a worker lives in a private directory on an encrypted or memory-backed disk, is removed at the end of the job and at the start of the worker, and has a size limit. Where it is possible, data is passed on without being stored.
- Engine caches belong to one repository, are encrypted by the engine or removed after the job.
- Answers with contents have `Cache-Control: private, no-store`. Backups stored in Parcel are never in a public delivery zone.
- Database hooks and dumps never write passwords into command lines or job logs.
- An error for the user has a general reason and a request ID. The cause is in the server log.

**Tests that must exist:** marked secrets and file contents that run through every job type and then are searched for in logs, traces, metrics, notifications, the database and temporary directories; a secret that Ark does not know inside an error message of a program, searched for afterwards everywhere; an order with a password that the agent refuses; an answer that never ends and one that is too large to hold in memory; a worker that is killed in the middle of a download, with no plain text left after the next start.

**Remaining risk:** the size and time of backups stay visible to the storage provider.

### 9. Cross-tenant access

Phase 1: [A1](#a1-deny-by-default), [A6](#a6-one-owner-for-each-bucket), [A7](#a7-registering-a-storage) · Later: [G3](#g3-agents-and-their-access), [G11](#g11-proxmox-beyond-metadata)

A member, key, agent or worker of organization B reaches something of organization A.

**Controls**

- As in Parcel: one authorizer for every route that denies by default, and the server does not start when a route has no rule. Compound foreign keys stop a row from pointing into another organization. Foreign resources answer `404`.
- The same check runs again when a queued job **starts**, with the rights of that moment, and for each message of an agent.
- A repository, its password, cache and prefix belong to one organization. Two organizations never share deduplication.
- Integration tokens are bound to one organization. A dedicated PBS belongs to one organization. A PBS that several organizations share needs the [shared profile](../integrations/proxmox.md#shared-profile), with namespaces that do not contain each other and without any right on the whole datastore. A PVE cluster belongs to one organization.
- **Workers.** A worker belongs to one organization or to the shared pool, and there is no worker without this answer. An organization uses the shared pool only after someone has allowed it. Without that, and without a worker of its own, a job waits and says why. [The transaction that gives out a job](#2-compromised-backup-servers) checks this, not only the query that looks for one.
- Teams, projects, infrastructure groups and custom roles only narrow or grant inside one organization.

**Who owns a bucket**

Comparing address and prefix is not enough. One bucket has several names, for example an [access point alias][s3-alias], and prefixes can lie inside each other. PBS stores each datastore [below its name in a bucket that it can share][pbs-s3]. So:

- **Ark uses only buckets that are there for Ark,** and each belongs to exactly one organization. Repositories of that organization lie below it. There is no exception that gives a bucket to two organizations.
- The **operator** keeps the record of owners. The key is the provider and the real bucket, not the address that was typed. An address the operator has not assigned to a known provider has an unknown owner. In a small installation the wizard shows the command that the operator runs on the server. No route changes the record.
- **Buckets of PBS are reserved before Ark sends the first request.** The operator lists them in the server configuration. Ark adds those it reads from the configuration of attached PBS servers. A PBS that Ark does not know cannot be detected, so the operator has to state that a bucket is only for Ark.
- **No search for traces of PBS.** Such a listing would already be a request to a bucket that may belong to PBS, and an empty or refused listing proves nothing.
- Unknown or conflicting owner means refused. The check runs when a storage is added, when its settings, the reserved list or the configuration of an attached PBS change, and before each maintenance. Without a valid record Ark does not even decrypt the credential. If a bucket turns out to belong to PBS later, all requests of Ark to it stop until the operator has decided.
- **A bucket keeps its owner.** Ark has no way to release a bucket or give it to PBS or another organization. Stopping Ark's own requests does not stop an agent that writes directly and is not connected, so a hand-over is safe only when every access that was ever issued has provably ended. That is part of [G3](#g3-agents-and-their-access). Until then the answer to a conflict is a new bucket for PBS. Ark ends each direct access at the storage and lists what is left as [residual access](#1-compromised-agents).
- **A shared PBS does not let Ark read its S3 configuration.** That needs rights on the whole server, which the [shared profile](../integrations/proxmox.md#shared-profile) forbids. There the operator states the buckets of this PBS independently, before the connection can be saved. Without this statement the owner is unknown and the connection is refused, without a request to any bucket.
- Credentials are restricted to these buckets. Ark cannot prove that from outside, so the guide gives the policy and the operator confirms it.
- Disks and Parcel zones have the same record, with the real path or the zone.
- The person who is refused does not learn who has the bucket.

**Tests that must exist:** Parcel's method: read the route table, attack every route as an outsider with valid IDs, and compare the victim's rows before and after. The same for agent messages, job queues, download links and event streams. For buckets: the same bucket under path style, host style, another address and an alias; another prefix in a PBS bucket; a credential without the right to list; a PBS that starts to use a bucket of Ark while a disconnected agent still has access; a shared PBS without a statement about its buckets; two organizations that register the same bucket at the same moment. For jobs: a worker of one organization, of the shared pool and of another zone that asks for the job of another. A recording server between Ark and the storage shows **zero** requests from Ark to a PBS bucket.

**Remaining risk:** an operator who states wrongly that a bucket is only for Ark. Workers of a trusting instance handle several organizations on one kernel.

### 10. Supply chain attacks

Phase 1: [A10](#a10-nothing-else-exists-and-everything-has-a-limit) · Later: [G13](#g13-updates-of-agents)

A dependency, an engine binary, the build or an update brings foreign code to machines where Ark has high rights.

**Controls**

- Lock files, pinned actions and images, Renovate, Trivy and Gitleaks in CI, an SBOM for each release.
- The versions of restic and `proxmox-backup-client` are pinned with their checksum, checked before every start and updated only with an Ark release. Ark never runs an engine from `PATH` on a server or agent.
- Releases are signed in CI with a key or identity that no Ark instance has. The agent checks signature, product, platform and version before installing.
- The control plane can offer an update but cannot sign one. Updates go out in steps and stop on failure. Machines can turn automatic updates off.
- An agent that updates does not lose its queue, identity or policy.

**Going back, without opening a way to downgrade**

- The agent records the lowest version it may run. The number only rises: with each completed update, and with a signed list of withdrawn versions. The control plane cannot lower it. Root on the machine can.
- Before an update the agent keeps the installed package, which it has checked itself, as the **one** fallback. Until the new version has started, connected and completed a self-test, the agent may return to exactly this package on its own. That is the end of an unfinished installation, not a downgrade.
- When the new version is confirmed, the fallback ends. If the fallback is below the lowest version or withdrawn, the agent does not start it. It stops taking jobs, reports this and waits for a person.

**When the signing identity is lost or stolen,** it cannot sign its own replacement in a way that anyone should believe. Agents therefore know a second, offline key from their installation. It signs only one thing: which release identity is valid. This is the idea of the root role in [The Update Framework][tuf], and #16 uses an existing implementation instead of writing one. The last way is a person who installs the new package on the machine.

**Tests that must exist:** wrong signature, wrong product, older version, changed engine binary; an update that is interrupted at each step, including power loss during the change; the return to the fallback before confirmation and the refusal after it; a withdrawn version as update and as fallback; a new release identity signed by the offline key and one signed by the old identity. **Evidence of each release:** the results of secret scanning and dependency scanning, with every exception written down with a reason and an end date.

**Remaining risk:** a compromised build system or maintainer account signs malicious code correctly. Reproducible builds and an external review are part of #16.

### 11. Malicious backup contents

Phase 1: [A9](#a9-the-web-app) · Later: [G6](#g6-restores-and-downloads), [G14](#g14-other-sources)

A file on a protected machine is made to attack whoever views, restores or scans it.

**Controls**

- Names, paths, notes, logs and API texts from machines and integrations are untrusted. The web app escapes them, shows control and direction characters visibly, and never renders contents as HTML. Exports to CSV disarm formulas.
- Downloads are attachments with `nosniff`, from their own origin where one is configured, as in [Parcel][parcel-threats]. Previews show plain text only, up to a limit.
- Terminal output of the `ark` CLI removes control sequences from foreign text.
- Names never become part of a shell command. Engines and tools are started with an argument list and `--` before names, and a name that begins with `-` stays a name.
- Disk images and file systems from guests are never mounted in the kernel of a worker. PVE uses a [temporary VM][pve-file-restore] for this, and so does Ark.
- A restored system can still contain the malware that broke it. The recovery wizard says so, and tests run in an isolated network.

**Backups that run code when they are restored**

- A database dump is a program. PostgreSQL warns that restoring one [runs code chosen by the superusers of the source][pg-restore], and that partial restores do not limit this. Ark treats dumps of every database this way.
- Kubernetes objects start programs. Whoever creates workloads in a namespace [gets access to its Secrets, volumes and service accounts][k8s-rbac].
- **So the default target is isolated and thrown away afterwards:** an own database server or cluster in a container or VM, without credentials from elsewhere and without a network except to the person or test that uses it. A new database on an existing server and a new namespace in an existing cluster are **not** isolated.
- An existing server or cluster is possible after a review. Ark lists what the backup contains, such as functions, extensions, roles and triggers, or privileged pods, cluster roles and webhooks. Someone with the right to restore over the target confirms it. The confirmation is valid for this recovery point and this target.

**Tests that must exist:** names with scripts, line breaks, escape sequences, direction characters, a leading `-`, invalid UTF-8 and 4096 bytes in the file browser, log view, CSV export, CLI and engine arguments; a dump whose function tries to read a file and open a connection; a workload that asks for host access and another service account; each without review, on the isolated target, with nothing reached outside.

**Remaining risk:** Ark does not scan contents for malware. The person who opens a restored file, or confirms the review of a dump, takes that risk.

### 12. Unsafe archive extraction

Phase 1: nothing, the feature does not exist · Later: [G4](#g4-programs-that-ark-starts), [G6](#g6-restores-and-downloads)

An archive writes outside its target, follows a link, creates a device or a program with special rights, or fills the disk. An empty target directory alone stops none of this: it says where a program should write, not where it can.

**Controls**

- Ark extracts only where it has to. Downloads from PBS and engines are passed on as a stream.
- **Every program that reads backup data runs isolated,** on workers and agents: restic, `proxmox-backup-client`, `pxar`, archive tools and database tools. It has its own user and its own view of the file system, where programs are read-only and one staging directory with a size limit is the only place to write. It has no capabilities, no devices, no way to gain rights, no files of the host, only the [job proxy](#13-server-side-request-forgery) as network, and only the password of this one repository with the identity that the job needs: the reader on a worker, its own on an agent.
- **Then Ark checks the staging directory** with its own code: names, links, hard links, owners, capabilities, extended attributes, special files, size and number.
- **Then Ark copies the result into the authorized target,** in a separate step, and only what passed. This step writes through `os.Root`, as in Parcel's storage driver. `..`, absolute paths and links that leave the target are refused, and the refusal is in the report. `os.Root` protects only Ark's own calls and [does not stop at mount points][go-osroot], so on Linux Ark also refuses to cross one (`openat2` with [`RESOLVE_NO_XDEV`][openat2]). When staging and target are on the same file system, files may be moved instead of copied, by the same restricted copier, after the same checks and with the same list of allowed metadata. A file whose metadata is not allowed is copied without it.
- The staging directory is removed at the end, after an error, and at the next start.
- Device files, setuid and setgid bits, file capabilities and special extended attributes are left out by default. A full system restore includes them after a clear choice. This is a right of the restricted copier at the target. The program that extracts never has it, and it is not the right with which an agent reads files for a backup.
- Limits for size, number of files, depth and ratio are checked while writing. Free space is checked before and during the restore.
- **No isolation, no job.** If the system does not allow it, for example inside a container without the needed rights, Ark refuses the job and says why. There is no weaker mode.
- Imports, such as recovery kits and policies, are JSON with a schema, never archives.

**Tests that must exist:** a set of hostile archives for each format that Ark reads (tar, zip, zstd, `pxar`, restic snapshots): `..`, absolute names, a link followed by a file through it, hard links to outside, devices, setuid, names that differ only in case, a bomb, a link that is exchanged during the restore, and a mount point inside the target. All of them **with the real programs**. After each: files outside are unchanged by checksum, privileged resources were refused, and nothing is left after a kill in the middle of each step.

**Owners, ACLs and capabilities.** The program that extracts has no right to set them, so it leaves them out, partly [without a message](../adr/spikes/0002-engine-spike.md#11-restic-without-rights). The proposal is in [ADR 0002](../adr/0002-backup-engines.md#open-conflicts) and is an experiment until #12 has shown it:

- Contents and metadata come from **one** snapshot, named by its full ID. The extraction has ended and its process is gone before Ark looks at the result.
- A separate small program copies to the target. It has only the right to set owners and attributes there, no network and no password. It checks each path and link again at the moment of copying, and sets only the kinds of metadata that are allowed.
- Afterwards Ark compares the **target** with the snapshot. Everything that was left out is in the report, and the restore is "partial".
- The agent's service cannot read `trusted.*` attributes at all. In the [replay](../adr/spikes/0002-engine-spike.md#replay) one such attribute was missing in the backup, and restic ended with 0 and named nothing. Reading them, or even [seeing that they exist][xattr], needs `CAP_SYS_ADMIN`, which restic and the agent do not get. So Ark cannot name the files, and says at each file backup that this kind of attribute is not included.

**Remaining risk:** a restore as root in place writes what the backup contains. That is its purpose. The rights and the preview are the protection.

### 13. Server-side request forgery

Phase 1: [A8](#a8-one-way-out-to-the-network) · Later: [G4](#g4-programs-that-ark-starts)

A tenant makes Ark call an internal address: a cloud metadata service, the database, an admin page. S3 endpoints, PBS, PVE, Kubernetes, webhooks, ntfy, Gotify and sign-in providers all have addresses that somebody enters.

**Ark's own requests**

- One client opens all such connections, adapted from Parcel's `platform/egress`. It checks the address at the moment of each connection, after DNS. It refuses private, loopback, link-local, multicast and other special ranges and the metadata addresses, does not follow redirects and limits time and size.
- Backup targets are often private on purpose. The **operator** lists allowed private `host:port` pairs or networks in the server configuration. Tenants cannot add one, and no API can.
- **Some addresses are never allowed:** metadata, loopback, link-local and Ark's own database, cache and internal ports. This is checked on the address that is really dialled, also when an allowed name or network leads there. Parcel's client does not do this: for an approved private origin it [skips the address check completely](https://github.com/LunarLabsLLC/Parcel/blob/main/backend/internal/platform/egress/egress.go). Ark must not copy that part.
- HTTPS only, with a checked certificate or a pinned fingerprint. Plain HTTP is never used for anything that carries credentials, contents of backups or control traffic. No entry by the operator changes that.
- The tenant gets one general error. The cause is in the server log and the refusal in the audit log. Connection tests are limited for each organization.

**Programs that open their own connections**

restic, `proxmox-backup-client` and database tools do not use Ark's client. A check before their start is worthless when DNS changes afterwards, and a proxy setting is only a request that a program can ignore. So, on workers **and agents**:

1. **No network of its own.** The program and everything it starts run in a network namespace that contains only the way to the proxy of this process. There is no route, no DNS and no UDP to anywhere else.
2. **The proxy knows this one process:** its organization and the [origins in the table below](#allowed-origins). It refuses everything else. It resolves the name itself and checks the address for each connection, with the exclusions above.
3. **The program checks TLS itself.** With HTTPS the proxy only [passes bytes on][rfc-connect] and sees neither certificate nor redirect. So certificate and name are always checked by the program, and Ark never sets an option that turns this off. A redirect to another origin ends at the proxy, because that origin is not approved.
4. Programs that cannot use an HTTP proxy get a fixed forwarder to one approved address, never a route.
5. **Nothing falls back.** When the proxy stops, no other way opens. In the [replay](../adr/spikes/0002-engine-spike.md#replay) restic was still trying when it was ended after 8 seconds, so Ark sets its own limit and ends the job itself. The environment starts empty, so `NO_PROXY` and settings of a user have no effect.
6. Storage types and options that do not work this way are refused, such as SFTP, rclone and commands in repository addresses.
7. A system that cannot isolate a program this way does not start the job.

<a id="allowed-origins"></a>

**Which process may reach what.** An origin is scheme, host and port. A process has the credentials of one place only. When a job has two places, it has two processes, each with its own namespace, proxy and secrets, and a pipe between them:

| Job | Process | Allowed origin | Credentials in this process |
| --- | --- | --- | --- |
| Backup, restore, check, prune, locks | restic, or Ark's S3 client | The storage of this repository | Repository password, one identity of the storage |
| Database dump into a repository | Dump program | The database | Account of the database |
| | restic, reads the pipe | The storage | Repository password, writer access |
| Copy of a PBS backup into a repository | `proxmox-backup-client` | The PBS | Its token, the PBS key if needed |
| | restic, reads the pipe or directory | The storage | Repository password, writer access |
| Restore of a dump into an isolated database | restic, writes the pipe | The storage | Repository password, reader identity |
| | Restore program | The isolated database | Account of this database |
| Copy from one repository to another | `restic copy` **has both places in one process** | – | **Off.** Allowed only after a test has shown that credentials of one place are never sent to the other, also with redirects. Until then: restore into a staging directory and back up from there |
| Calls to PBS, PVE, Kubernetes, webhooks | Ark's own client | The one address of this connection | The token of this connection |

- **A redirect between two allowed places cannot happen,** because no process has two. A redirect to anywhere else ends at the proxy.
- The dump program ends first. Its exit code decides, and a missing one is a failure. In the [replay](../adr/spikes/0002-engine-spike.md#replay) two stand-ins for a dump, one that failed and one that was killed, left no snapshot. No real database ran.
- A combination that is not in this table is refused.

What ran so far: restic in a systemd unit without network, through a small bridge to a test proxy that allowed one origin. A backup and a check worked. The direct connections, `NO_PROXY`, another name and UDP that were tried failed ([spike](../adr/spikes/0002-engine-spike.md#replay)). That is one route with one program, without a recorder at the other end, and the proxy was stopped before a new command, not in the middle of one. It was not Ark's proxy. `proxmox-backup-client` [supports an HTTP proxy][pbs-env] and did not run with one.

**Agents** connect from the customer's own network. The approved destinations of their proxy are those pinned in the [local policy](#1-compromised-agents), so a private storage in the customer's network needs an entry by root there.

**PBS remotes and S3 endpoints connect from the PBS,** not from Ark. No control on this page reaches them. Ark therefore does not create or change them. This can only change with a list of destinations that the administrator of the PBS enforces on that machine.

**Tests that must exist:** Parcel's tests for addresses in every notation, for a name that moves to an internal address and for redirects, with Ark's client. The same with the **real programs** and their children, and also: a second public origin; an allowed private name that leads to a metadata, loopback or database address; `NO_PROXY`, configuration files and options that avoid the proxy; direct connections by address, DNS and UDP; a proxy that is stopped during the job; a redirect from each allowed place to the other place of the same job, with the real programs. A test that no other code opens connections.

**Remaining risk:** the operator's list opens those addresses to every member who may add a repository or integration. The agent of a tenant can reach what root has pinned in that tenant's own network.

### 14. Retention policy abuse

Phase 1: [A10](#a10-nothing-else-exists-and-everything-has-a-limit) · Later: [G2](#g2-approvals-contacts-and-grants), [G7](#g7-deletion), [G8](#g8-retention-that-runs-by-itself)

Someone uses retention or ordinary deletion to destroy recovery points: a shorter policy, forged times, many new snapshots, a changed clock, one deletion at a time, or a job of another product that deletes for them.

**One check for every way to delete**

There is one function that decides which recovery points may go, and nothing deletes without it: a click on one recovery point, a machine, a repository, retention, prune, and deletions in PBS and PVE. **It judges the whole batch, together with everything that other plans have not finished yet,** under one lock for each protected resource. Two plans that would each leave one good copy, and together none, cannot both pass, also when they are for different repositories.

**What must stay** is counted four times: present, successful, verified and restore-tested copies. A partial backup does not count as successful. In each of the four, the newest copy stays, and at least the minimum of the policy, or all when there are fewer. At least one successful **and** verified copy must stay. So nothing is deleted as long as nothing is verified.

| Result | When |
| --- | --- |
| **Refused** | It has a hold, a recovery plan needs it, the batch would go below what must stay, the machine has an open anomaly or a revocation that is not closed, the [owner of the bucket](#9-cross-tenant-access) is unknown, or Ark's list and the repository differ |
| **Needs approval** | A machine, a repository or the last good copies are **given up**, which is an action of its own with this name. Or the deletions of this person, in this repository or organization, add up to more than the limit for the period, also when each one is small |
| **Never by retention** | Giving something up |
| **Allowed** | Everything else, by someone with the right |

**What is approved is what is deleted**

- The decision is stored as **one plan**. It names the full snapshot IDs, Ark's time of receipt for each, and the version of the policy. restic gets exactly these IDs with `forget <id>`. Ark never passes a rule like `--keep-*` or an age to a program and lets it choose.
- A hold and a plan use the same lock. A hold before the start wins and stops the plan. After the start the person is told that the deletion has already begun.
- [`forget` and `prune` are two operations][restic-forget] of the same plan, never two jobs that know nothing of each other.

**The order of a plan for a repository**

1. **Reserve, then writers out.** The plan reserves the repository first, for all steps up to 7, so that no new access and no other job can begin, also not between two steps. Then the gateway refuses this repository, or each direct access has [provably ended](#1-compromised-agents). Agents wait and run their backup afterwards.
2. **Look for false data before anything is destroyed.** A complete [inventory](#when-ark-may-say-immutable) is compared with the last one. A version with other contents, an unknown key file, an index that Ark has not seen, or a snapshot that is missing or unknown ends the plan.
3. **A way back that was tried.** Either the recorded versions of this inventory were copied to another place and `check --read-data` passed there, or a verified replica exists. The versions are kept until step 7.
4. **Check everything again** under the lock: batch, holds, anomalies, rights, approval and policy version. Then `forget` with exactly the IDs of the plan.
5. **`prune`**, only when the missing snapshots are exactly the ones of the plan. Readers do not run beside it. They use `--no-lock`, so restic does not protect them. In the [replay](../adr/spikes/0002-engine-spike.md#replay) a restore beside a prune failed.
6. **New inventory, then all data is read** with `check --read-data`. A sample is not enough, after any prune.
7. **Extend and read back the locks, then publish** the new inventory, read the receipt, let the writers in again and give the place back. If step 6 finds damage, the way back from step 3 is used, and nothing is let in.

A dry run is only a preview, it reserves nothing.

**A lost answer is not a permission to try again.** When a worker does not report, the job is "unknown". The repository, the PBS or the target of a restore **stays reserved**, however long it takes. It becomes free only when the program is known to have ended **and** Ark has looked at the real state. A refused credential is no proof of an end: a program can still write to a local target, and a task that a PBS has accepted goes on there. In the [replay](../adr/spikes/0002-engine-spike.md#replay) one prune was killed while repacking. Its lock stayed, the next one was refused, and the remaining snapshot could be restored. This was one case and no proof for all.

**Off until proven.** Every way to delete is off in the code until its tests have passed for this version of restic, PBS or PVE:

| What | Needs first |
| --- | --- |
| `forget` and `prune` of a repository | The false index with the real restic, an interruption at each step, two plans at the same time, readers beside a prune |
| Retention that runs by itself | The row above, and holds, anomalies and checks that really feed the decision. Until then it only **reports** what it would remove |
| Shorter retention, giving up, everything that needs an approval | Approvals from #15 |
| Deleting in PBS | The same decision, a reservation for the PBS, and the test for its version |

This order holds also when an issue is planned for an earlier phase.

**Deletion by other products**

A job that decides by itself at night cannot be checked by Ark. So:

- Ark does not create, change or start PBS prune jobs, and no sync job with `remove-vanished`. It shows existing ones with the notice that they do not respect holds in Ark.
- Ark deletes in PBS only **one snapshot at a time, that a person has chosen by its ID** and that passed the check. No batch, no plan of several, and never by retention. Ark's retention never runs on PBS datastores or [their buckets](../integrations/proxmox.md#pbs-datastores-on-s3).
- "Back up now" on PVE always sends `remove=0`, because [the default is to prune older backups](../integrations/proxmox.md#pve-1) by the rules of the storage.

**Changing the policy**

- Changing retention is its own right. Shortening needs approval and shows exactly which recovery points will go.
- It takes effect 72 hours after the approval *(proposed)*. The approval has to be used within 24 hours to **plan** the change, and is then consumed. It names the recovery points that will go on that day. At the end of the 72 hours Ark checks both people and the list again, and the change happens in the 24 hours after that or not at all. If anything is different, it needs a new approval.
- The organization sets a minimum that policies and overrides of single resources cannot go below.
- **Retention by time, not by count, wherever an agent can write.** An attacker who adds snapshots with chosen times can make a rule like "keep three weekly" remove the good ones. The [restic documentation][restic-append] describes this. Ark calculates with its own time of receipt and nothing else, shows the time of the machine only as a statement, refuses times in the future, and limits the number of recovery points for each machine and day.
- If no new backup arrives, retention for this machine stops.
- Low storage space never deletes anything. It alerts.

**A false index.** A compromised machine knows the password of its repository, so it can also write index files that name false copies of old data. When data exists twice, restic's prune [keeps one copy and chooses by the index][restic-prune]. Whether this can make it drop the good copy **was not tested**. A limit on the number of duplicates would not help, because one critical pack is enough. So prune stays off for every repository that an agent can write to, until this test has passed. Afterwards the order above still applies: unknown index files end the plan, a tried way back exists, and all data is read after every prune.

**Tests that must exist:** the attack from the restic documentation; a clock in the past and future; a person who deletes the last copy; **a batch that leaves none although each deletion alone would leave one; two plans for two repositories at the same time;** a newest copy that is partial, unverified or damaged; fifty single deletions; a hold set after the approval, during the wait and during the run; a member who loses the right during the 72 hours; a policy shortened and restored within the waiting period; an override below the minimum; a backup that runs during maintenance; a crash before `forget`, between `forget` and `prune`, in the middle of `prune` and before the new inventory is published, each followed by a restore; a worker that is cut off and goes on deleting while its lease ends; a reader beside a prune; the false index with real restic; PBS and PVE jobs that delete on their own.

**Remaining risk:** the owner of the storage can still set a lifecycle rule at the provider that deletes objects. Ark reads the bucket's lifecycle configuration where it may, and warns. Administrators of PBS and PVE can delete there without Ark.

### 15. Resource exhaustion

Phase 1: [A10](#a10-nothing-else-exists-and-everything-has-a-limit) · Later: [G3](#g3-agents-and-their-access), [G6](#g6-restores-and-downloads)

Large, endless or parallel work stops Ark, the protected machine, the storage or the budget.

**Controls**

- Limits for each organization, agent and repository: parallel jobs, queue length, bandwidth, request size, log size, connections. Expensive requests are limited per account and address.
- Interactive restores have reserved capacity. A flood of backups or verifications cannot block a recovery.
- The agent runs with systemd limits for memory, CPU and I/O, and a free-space reserve on the machine. Its local queue and log have a maximum.
- Each job has a time limit and a heartbeat. A job without a heartbeat becomes "unknown". What it had reserved [stays reserved](#14-retention-policy-abuse) until the program has really ended and the result was looked at.
- Listing is paged. A tree with millions of files or a PBS with very many snapshots does not go into memory at once. Where an API has no pages, such as the snapshot list of PBS, Ark asks for one namespace and group at a time and stops at a [limit](#8-sensitive-data-exposure).
- Storage quotas and cost alerts. Locked objects cannot be deleted before their time, so malware could fill a bucket at the owner's cost. [Kopia's documentation][kopia-ransom] warns of this and recommends quotas.
- Reconnecting agents wait a random time.
- **The queue of an agent on its disk** has a limit in number and in size. When it is full, or the disk is, the agent takes no new order and carries none out, counts the reports it could not keep, and says so on the machine and in its next heartbeat. It drops a report that it has kept in two cases only, and counts it as lost:
  - Ark refuses the content. One such report must not hold up all others, and a user of the machine can choose names that end up in it. Ark gets `order.failed` with the reason `report_refused` instead, so the order ends.
  - Ark has counted a higher number already. That happens when the machine has lost its own count.

| Test | Safe result |
| --- | --- |
| `agent-reports-after-disconnect` | The network is cut for an hour, and the agent is killed and started again meanwhile: afterwards each report arrives once and in order, also when the answer to a report was lost. A full queue and a full disk stop new orders, keep every stored report, and are shown on the machine and in Ark |
| `agent-on-four-distributions` | On Debian, Ubuntu, Arch and Fedora with systemd: the packaged agent enrolls, is confirmed, reports its version, health and isolation, and carries out a scan. No socket on the machine listens, and the idle agent stays below 40 MiB |


**Tests that must exist:** a full disk on the server, worker, agent and repository; ten thousand agents that reconnect; a directory with millions of entries; a snapshot flood during a restore; a very large answer without pages.

**Remaining risk:** large network attacks need protection in front of Ark. Offline schedules continue meanwhile.

### 16. Stolen accounts and keys

Phase 1: [A2](#a2-sign-in), [A3](#a3-roles-service-accounts-and-keys) · Later: [G2](#g2-approvals-contacts-and-grants)

Passwords are guessed, or a session, API key or service account is stolen or gets more rights than intended.

**Controls**

- Accounts, passkeys, TOTP, sessions, API keys and service accounts are adapted from Parcel, with its limits, hashes and tests.
- A key's rights are its scopes, reduced at every request to the current rights of its owner. Keys can be limited to a project, repository or resource, have an end date, and cannot make other keys.
- Download, restore, deletion, retention, encryption material and agent management need a sign-in from the last hour. An organization can require a second factor for everyone.
- **Three things need a new sign-in for each operation,** also within that hour: approving, showing or exporting encryption material, and restoring over existing data.
- Nobody can give a right that they do not have. Custom roles cannot contain hidden combinations: the role editor shows what a role can do in total, such as "can read all contents of project X".
- Sign-in through Halo and MFA through Astra are optional. A claim from a provider never gives a right by itself.

**Only people** can do these, with a sign-in and never with a key or service account: approve; change approvers, contacts or single-owner mode; show or export encryption material; delete; change retention; manage repositories, hooks and members; restore over existing data; turn off a protection; confirm the fingerprint of a machine, unless an installer reports the expected one with a grant.

**Unattended grants.** A service account cannot sign in again, so for the few sensitive things it may do, a person decides in advance. A grant names one credential, the operation, the exact sources and the exact destinations, a number of uses or a rate, and an end after at most 90 days *(proposed)*. Creating one needs a recent sign-in and the right itself, and for grants that release contents an approval. Ark checks at each use that the person who created it still has the right. Possible are only:

- release contents or restore to a new place, for example a nightly restore into a test environment
- enrollment of machines that the grant lists, each only with the [fingerprint that the installer reports](#1-compromised-agents)

**Tests that must exist:** the [rights](#rights-from-section-19) as a complete table against every route; each action for people only, tried with a key that has every scope; a grant used for another source, another destination, once too often and after its author lost the right; a key after its owner lost the right; a role that is raised by its own holder.

**Remaining risk:** a stolen session with a fresh sign-in has the rights of the person for up to one hour, without the three operations above. Approval by a second person limits the damage.

### 17. Hooks as a remote shell

Phase 1: [A10](#a10-nothing-else-exists-and-everything-has-a-limit) · Later: [G12](#g12-hooks)

Commands before and after a backup give whoever configures them the rights of the agent.

**Controls**

- **The control plane sends a name, never a command.** The hook itself is a file on the machine, owned by root and writable only by root, and allowed in the local policy. Parameters are values from a fixed list, passed as environment variables.
- Hook files, the local policy and the directories above them are [never the target of a restore](#1-compromised-agents). Otherwise a restore would be a way to install a command.
- Attaching a hook to a policy is its own right. Each run is in the audit log with name, file hash, exit code and duration.
- Hooks run with a time limit, as the user named in the local policy, without repository secrets in their environment.
- Hooks in containers and Kubernetes run in the named container only and need the matching right of the cluster.
- The agent has no terminal, no file browser outside restores, and no call that runs free text.

**The reviewed list.** A kind of order that is not here fails `agent-order-list`:

```orders
inventory.scan
```

`inventory.scan` reads the mounted file systems with their size, the names of known database servers that run, and which container runtimes are there. It takes no input, starts no program, opens no file of a user and changes nothing.

| Test | Safe result |
| --- | --- |
| `agent-order-list` | The list above, the check of the database, the contract and the code of the agent have the same kinds, and an order has no field except its number and kind. The agent refuses and reports a kind that it does not know. The linked agent has no code that starts a program or listens through the libraries of Go, and none that binds, listens, connects or sends through `golang.org/x/sys/unix`. **This does not prove where the agent connects,** because the connection to Ark needs the same calls below the library. For ports the rest is `SocketBindDeny=any` in its unit, and the rows about listeners in `agent-on-four-distributions`. That it has one address is only read in the code |


**Tests that must exist:** a job with a free command, a path instead of a name, a file that others can write, shell characters in parameters, an endless hook, a restore that writes a hook and a backup that then calls it. A test that lists all message types of the agent and fails when a new one is not reviewed.

**Remaining risk:** root on the machine can put anything into a hook. That person already owns the machine.

### 18. Integrations with broad rights

Phase 1: [A10](#a10-nothing-else-exists-and-everything-has-a-limit) · Later: [G11](#g11-proxmox-beyond-metadata), [G14](#g14-other-sources)

A token for Proxmox, Kubernetes, Docker or a database can do more than Ark shows, and a member uses Ark to reach that power.

**Controls**

- Read-only first. **Each privileged mode has its own token and its own switch.** There is no mode called "administer". Ark reads the rights that a token really has, including inherited ones, and warns about more than needed. In the [shared profile](../integrations/proxmox.md#shared-profile) of PBS it refuses the connection instead.
- **Ark cannot see the user behind a token.** So an administrator of the PBS or PVE confirms the rights of that user separately, before a privileged mode is switched on. Where the scope cannot be established, sharing stays off.
- **One real server is one record of the operator,** with all its addresses. It is dedicated to exactly one organization or shared. Two organizations cannot both connect the same server as their own under two names.
- **Ark's own rights are checked first and for the exact target.** The integration's check is the second line. This is necessary with PVE: `VM.Backup` with `Datastore.AllocateSpace` lets a token [back up, read, overwrite and delete](../integrations/proxmox.md#pve-1) at the same time.
- Rights of a token can change between two requests. Ark reads them again before each privileged operation and builds each request only for objects that belong to the organization, whatever the token could do.
- **A privileged operation runs only where exactly this operation has passed its test for exactly this version** of the product. The list comes with an Ark release. No administrator can confirm it away, also not for a newer version: an upgrade to a version that is not in the list switches the privileged modes off, and reading goes on. This includes "back up now" with `remove=0`, because only an ordinary backup ran and not this option.
- Ark does not accept `root@pam`, `cluster-admin` or a database superuser when a smaller role is enough, and documents the smaller role.
- A Docker socket gives root on the machine. Only the agent uses it, for fixed calls, never the control plane.
- Kubernetes Secrets are included only by choice, only in encrypted repositories, and are never shown. Restores of workloads go to an [isolated cluster](#11-malicious-backup-contents) until someone has reviewed them.
- The fingerprint or certificate of an integration is pinned. A change stops the connection until a person confirms it.

**Tests that must exist:** for each integration, a member without the Ark right while the token could do it; a token with too many rights, directly and inherited; rights that change between listing and execution; an upgrade of the product to an unknown version while modes are on; a changed certificate; hostile answers. For PBS with two organizations: namespaces below and beside the own one, the root namespace, and data about the whole server.

**Remaining risk:** the token itself, if stolen from a running control plane, has all of its rights. For PVE that includes overwriting the guests it covers.

### 19. False assurance

Phase 1: [A9](#a9-the-web-app) · Later: [G5](#g5-verification-and-restore-tests), [G10](#g10-recovery-called-proven)

Ark says that data is safe when it is not. In an emergency this is worse than an error.

**Controls**

- "Created", "integrity verified" and "restore tested" are three separate fields with their own time, method and evidence. No code sets one because of another.
- A state gets old. After a set time it is shown as "last verified 40 days ago", not as green.
- "Immutable" is shown only for a recovery point, with an end date, and only with [complete evidence](#when-ark-may-say-immutable). A sample, a protected flag or a hidden button is never called immutable.
- An empty list from an integration is shown as "not visible" when the token may lack the right. PVE and PBS both [answer this way](../integrations/proxmox.md#answers-that-mislead).
- An answer that cannot be told from a failure is "unknown". An empty file is one example. Only evidence about the **requested object itself** counts. Another file that arrived completely proves nothing about it ([Proxmox](../integrations/proxmox.md#answers-that-mislead)).
- The 3-2-1-1-0 report lists what was measured and what is unknown.
- A job without a report is "unknown", then "failed", never "successful".
- Partial results are their own state, with the list of what is missing. A partial backup stays marked as partial, also when it was verified or restored.

**Who may say that a backup is good**

- "Integrity verified" and "restore tested" come only from a **verifier**: a worker job that Ark has ordered, with the reader identity, on **another worker** than the one that made the backup, if a worker made it. Its record names the repository by its ID, the exact snapshots, the method, how much was expected and how much was read, the version of the program, start and end. It has to belong to a successful attempt of the right kind, by a worker, at the same place, and to lie inside the times of this attempt. With a single worker, backups that it made itself stay "not independently verified".
- The ID, source, producer and time of receipt of a recovery point never change, so evidence cannot slip to another one.
- **"Integrity verified" needs all data,** read after the recovery point was received and after the last prune. A restore of some files or of everything never gives this state. **"Restore tested" needs a comparison** of exactly this recovery point in which everything that was expected was equal, and that began after it was received and after the last prune. After a prune both are gone: reading all data brings back the first, only a new comparison the second. Old results stay visible with their date. A failed check takes both away.
- What an agent says about its own backup is shown as "reported by the machine" and never raises a state. The recovery point is "created" only after a worker has found it in the repository.
- What another product says is shown with its name. PBS checks encrypted data [without the key only by CRC-32][pbs-verify]. That is no verified integrity for Ark, and only a restore with the key is.
- Where only the machine has the password, there is no independent verifier. Ark says so, and the state stays "not verified by Ark".

**Tests that must exist:** every state with missing, old and contradictory evidence; an agent that reports a verification; a record for another snapshot or repository; a record that hangs on a backup job, on a lost attempt or on one of another worker; a check from before the recovery point; a check that read less than everything; an engine that ends with success and wrong output; an answer `200` with an empty file.

**Remaining risk:** a restore test proves the tested recovery point and the tested checks, nothing more. A taken-over worker can lie about its own checks.

### 20. Loss of keys or of Ark itself

Phase 1: [A5](#a5-secrets) · Later: [G1](#g1-first-repository-and-recovery-kit), [G10](#g10-recovery-called-proven)

The instance burns down together with the only copy of the passwords. Or the kit is there, was confirmed, and still opens nothing, because the storage account, a key file or the key of the source is missing.

**What a restore without Ark needs.** Each line can be lost on its own:

| Needed | Ways to it |
| --- | --- |
| **One password of the repository** | The daily password (Ark, agent) **or** the recovery password (kit). restic [accepts several][restic-keys]. Every generation of the recovery password opens the repositories that were made with it |
| **`config` and the key file that fits the password** | At the storage below `config` and `keys/`. A password opens only the key file that was made with it. [The key files hold the real keys][restic-design], a password alone cannot replace them. The inventory has a copy |
| **Access to the storage** | A new credential from the provider. For that someone must be able to sign in to the account, also when the phone or mail address of the owner is gone |
| **The provider's own encryption key,** where the bucket uses one | The right to use it, and that it still exists. A lock [does not protect against losing it][s3-lock-manage] |
| **restic** in a version that reads the format | Version and checksum in the inventory |
| **Keys of the source,** such as LUKS, database encryption, etcd encryption, Talos secrets | With their custodian. The inventory names key and person |

**Loss is final only when every way in one line is gone.** Ark must not say "lost" earlier, and must not say "safe" when one line has no way left.

**The recovery kit has two parts**

1. **The recovery password of the organization** ([ADR 0002](../adr/0002-backup-engines.md#a-second-password-for-recovery)). One password opens every repository of the organization, so it is the most sensitive secret in Ark.
2. **The inventory,** without secrets. For each repository: ID, address, restic version, a copy of `config` and `keys/`, the storage account and who can sign in to it, the provider's encryption key, keys of the source with their custodians, where the [checkpoint](#6-backup-tampering) is, and the date of the last cold restore. For encrypted PBS backups also the lines [below](#key-custody). **It names each pair: which generation of the recovery password fits which key file.** A password opens only the key file that was made with it. A surviving daily password beside only the recovery key file opens nothing.

**Every generation that is still needed** is named, with the repositories that need it. During a change of the recovery password some repositories have the new key file and others the old one. Ark calls an old password "no longer needed" only when no repository with data has a key file for it.

**The export of the inventory** contains only the repositories that the person may see. The complete one needs the right to manage encryption material, and goes into the checkpoint.

**Delivery of the password**

- It is a path of its own, separate from the API that never returns secrets: own right, new sign-in, only for people, [approval or waiting period](#3-malicious-administrators), shown once, `no-store`, not in any log, with an audit event and a notice to all contacts.
- A new generation for repositories with data opens all of that data. Making one therefore counts as an export.

**The first delivery** happens before there is anything to protect, and before a second person may exist. It has its own rule, called bootstrap:

- Possible **only once and only while the organization has no repository.** So it can never open existing data. The database refuses a second one. A delivery that nobody accepted can be [voided and repeated](#g1-first-repository-and-recovery-kit), because no repository can exist then.
- The server makes the password from 256 random bits. A password made elsewhere is not accepted, because nobody can see from its form whether it is random.
- It goes to **one named custodian**, with a new sign-in, once, with an audit event and a notice to all contacts [as soon as there are contacts](#g1-first-repository-and-recovery-kit). The custodian types it again from their copy and **accepts the duty in words**: whoever has this password can read every backup that this organization will ever make in repositories of this generation.
- No repository can be created before that. When the custodian should be another person later, that is a new generation with the normal approval, and new repositories where the old one must not read.

**Accepted is not proven.** Both are shown:

- **Accepted:** the custodian has typed the password again and has named who can get into the storage account. Needed before the first repository.
- **Proven** is a statement about **one repository**: someone has restored it with the kit alone. The evidence names the repository, the generation and its key file, the storage and the state of the account, the format, the keys of the source and the result of the comparison, and is never changed afterwards. It ends with a new generation, storage, account, format or source key.
- **"Proven" is said about the whole organization,** and only when every repository with data is, also retired ones and those that already use another generation. Before that Ark says "2 of 5 repositories tried without Ark". A number for one generation is always shown with the number of the generation. A sample is never called proven.
- Where a restore needs the [checkpoint](#6-backup-tampering), the evidence names the exact list and receipt that were used.

**Ark itself**

- Ark backs up its own database and configuration. **The kit for that repository must be outside Ark,** because its password would otherwise be inside the backup that it opens. Ark refuses to call its own backup complete until this is confirmed.
- `ARK_SECRET_KEY` is not in the database dump. Ark says at setup and in the settings that it must be stored separately.
- **The certificate authority of the agents has a way of its own:** an offline copy that the operator keeps apart from the backup of the database and apart from `ARK_SECRET_KEY`. When it is lost, all agents enroll again.

**Tests that must exist:** a **cold restore** on an empty machine, without Ark, without saved sessions and without the old storage credentials, with a new credential from the provider account: after a change of the daily password, after a new generation of the recovery password, and after moving the storage. **Two repositories, of which only one was restored:** the kit is not proven. During a change of generation, with one repository on each. With the right password and only the key file of the other one. The same with one needed thing missing, once for each line of the table, with a clear message about what is missing. With the recovery password when the daily one is lost and the reverse. With `keys/` deleted at the storage and put back from the inventory. A new Ark from its own backup with and without `ARK_SECRET_KEY`. A second bootstrap, one with an existing repository, a repository before the acceptance, and a later delivery without approval, from a cache, and a second time.

**Remaining risk:** whoever finds the password and has access to the storage can read everything in every repository of the organization. If every password of a repository or every copy of its key files is lost, **nobody can restore**, also not LunarLabs.

## Key custody

"Needed" means needed to restore data.

| Key | Where it is | Needed | If it is lost | If it is stolen |
| --- | --- | --- | --- | --- |
| **Daily password** of a repository | Encrypted in PostgreSQL, later also on the agent that uses it | One password of the repository is needed, this one or the recovery password | No loss while the recovery password of its generation exists. Ark needs a new one to go on | All past and future contents of this repository are readable with access to the storage. Needs a new repository |
| **Recovery password** of the organization, each generation | With the owner outside Ark, twice. Encrypted in PostgreSQL. Never on an agent | As above | No loss while Ark or the agents have the daily passwords. Make a new generation at once | All contents of **all** repositories of the organization are readable with access to the storage. Needs new repositories for all |
| **Key files and `config`** of a repository | At the storage. A copy in the inventory | **Yes, always:** `config`, and the key file that fits the password | With every copy gone the backups are lost, although the passwords are there | Useless without a password of 256 random bits |
| Inventory of the kit | With the owner, and in the checkpoint | It shows what to look for | Export it again, or look for the repositories by hand | Shows machines, addresses and custodians |
| **`ARK_SECRET_KEY`** | File or secret store of the operator, and an offline copy | Only to restore through this Ark instance | Ark cannot read its stored passwords, credentials and tokens. They must be entered again, from kit and providers. Agents stay enrolled when the certificate authority is still there, because it is kept separately, but Ark has to send them new credentials | With a copy of the database, everything that Ark stores is readable. Rotate it and all stored credentials, and move sensitive data to new repositories |
| Storage credentials: reader, issuer, maintenance | Encrypted in PostgreSQL, never on an agent | A valid one, not this one | Make new ones at the provider. No data is lost | Reader: encrypted data only. Issuer: access to any repository of this storage, without deletion. Maintenance: **deletion**, unless locked |
| Bounded access of one machine, when it writes directly | On this agent, encrypted in PostgreSQL | No | Ark issues a new one | Reads and adds encrypted data of this one repository until its end, and can overwrite there |
| Storage account of the provider | With the owner. Its second factor and recovery too | **Yes** | All data there is lost, except other copies | Deletion of everything, except objects in compliance mode while the account exists |
| The provider's encryption key (KMS), if used | At the provider, in the owner's account | **Yes, if used** | The objects cannot be read, also locked ones | Needs access to the objects too, and restic's encryption stays |
| Agent certificate authority | File or secret store of the operator | No | Enroll all agents again | False agents and a false control plane. Replace it, enroll again |
| Agent key | On the machine | No | Enroll the machine again, also after a restore to new hardware | Access as this agent until it is revoked, and [storage access until that ends](#1-compromised-agents) |
| **PBS encryption key,** and its password if it has one | On the PVE cluster or client, optionally in Ark | **Yes, for encrypted PBS backups:** the key with the fingerprint of the snapshot | Only the way over the master key is left | Contents are readable with access to the PBS |
| PBS master key, private part, and its password | Offline with the owner | Only when the PBS key is lost | No loss while the PBS keys exist | Opens every PBS key that was stored with it |
| Keys of PBS sync jobs, current and earlier ones | On the PBS | For copies that a push job has encrypted. Copies that were encrypted before need the **key of the source** | [Those copies cannot be read](../integrations/proxmox.md#encryption-keys) | Those copies are readable |
| Proxmox, Kubernetes and database tokens | Encrypted in PostgreSQL | A valid one, not this one | Make new ones | The rights of the token |
| Keys of the source, such as LUKS, database encryption, etcd encryption, Talos secrets | With their custodian, named in the inventory. Issue #14 lists them for each integration | **Often yes** | The restored data can be unreadable although the backup is good | Not in Ark's control |
| Release signing key | CI identity of LunarLabs | No | The [offline key](#10-supply-chain-attacks) names a new one | Malicious updates until the offline key has withdrawn it |
| Offline key for the release identity | With LunarLabs, offline, in two places | No | Agents must be installed again by hand to trust a new one | Together with a way to deliver updates: malicious updates |
| PostgreSQL data | Ark | No | Policies, history and audit log are lost. Recovery points can be read again from the repositories with the kits | Metadata, and encrypted secrets |

**The way over the PBS master key works only** when the master key was set up **before** the backup, because the wrapped key `rsa-encrypted.key` lies in each snapshot. A master key made later opens no older snapshot. The inventory therefore records for each encrypted group: the fingerprint of the key, who has it, whether the snapshot contains a wrapped key, and who has the private master key and its password ([PBS][pbs-master]).

**What Ark must tell an administrator,** in the wizard and in the documentation:

1. To restore without Ark you need: a way to sign in to the storage account, the provider's own encryption key if the bucket uses one, the repository with its key files, one of its passwords, and restic in a version that reads the format. For a locked bucket also the list of versions from the checkpoint, because the newest versions can be the false ones. Some data also needs a key of the source.
2. Losing Ark is an inconvenience. Losing every password of a repository is the end of that backup.
3. Changing a password does not lock out someone who had it before.
4. Never keep the only copy of a key on a machine that it protects, or in a backup that it opens.
5. Restore once a year with only the kit. Typing the password again proves that you have it, not that it is enough.

## Rights from section 19

Each is enforced on the server and has its own tests (#8). "Recent" means a sign-in from the last hour, "new" a sign-in for this one operation: Ark asks for one from the last five minutes. "Second person" is the approval in [threat 3](#3-malicious-administrators), or the waiting period in single-owner mode. "Grant" is an [unattended grant](#16-stolen-accounts-and-keys).

| Right | Reads contents | Sign-in | Second person | Keys and service accounts |
| --- | --- | --- | --- | --- |
| View backup metadata | No | – | – | Yes, by scope |
| Create backups | No | – | – | Yes, by scope |
| Release contents: browse, download, or restore to another place | **Yes** | Recent | Optional | Only with a grant |
| Restore to a new place. Also needs "release contents" on the source | **Yes** | Recent | Optional | Only with a grant |
| Restore over existing data | **Yes** | New | Optional, default for production groups | No |
| Manage repositories | In effect, for later backups | Recent | To delete one, or to send existing backups to another | No |
| Delete backups | No | Recent | Giving up a machine, repository or last good copy, removing a hold, or many | No |
| Change retention | No | Recent | To shorten | No |
| Manage encryption material | **Yes, in effect** | New. Recent to accept or void a delivery, and none for the inventory, which has no secret | Every display and export of a password. The one [first delivery](#20-loss-of-keys-or-of-ark-itself) without any repository has its own rule | No |
| Manage agents | No | Recent | – | Only enrollment, with a grant |
| Manage hooks | In effect, on the machine | Recent | – | No |
| Approve | No | New | Is the second person | No |
| Manage approvers, notification contacts and single-owner mode | No | New | **Always** | No |

No built-in role below owner has both "delete backups" and "change retention", and none has "manage encryption material" by accident. Owners have all other rights, and approval applies to them too. Being an owner does not make someone an approver.

## Proposed limits

| Limit | Value | Condition |
| --- | --- | --- |
| Enrollment token | 1 hour, once, one machine | With the comparison of the fingerprint, by a person or by the installer's report |
| Agent certificate | 30 days, renewed after 10 | Ends at once with revocation. The key stays the same, so the comparison stays valid |
| Certificate of the port for agents | 2 days, renewed after 1 *(proposed)* | Its key is only in the memory of the server |
| Waiting for an order | 50 seconds *(proposed)*, one request for each agent | A newer request of the same agent ends the older one |
| Order that no agent fetched | 1 day *(proposed)*, then it is "expired" | |
| Machines | 1000 for each organization *(proposed)* | |
| Reports on the disk of an agent | 1000, together 16 MiB *(proposed)* | Then the agent takes no new order |
| One request of an agent | 256 KiB *(proposed)* | |
| New try after a lost connection | Random, up to 1 second at first and up to 2 minutes later *(proposed)* | |
| Backups without contact | At most 14 days | A choice of availability for each machine. Never longer than its access lives, for example 12 hours with AWS roles |
| Approval | 24 hours, once | From the decision of the second person, or from the end of the wait. Both people are checked again at the start |
| New, reset or recovered approver | Waits 72 hours | Also for old members |
| Shorter retention | 72 hours after the approval, then 24 hours to happen | Checked again at the end, new approval if anything is different. Off until #15 |
| Single-owner mode | 72 hours, can be cancelled until the end | Begins when the independent, confirmed contact was told |
| Recent sign-in | 1 hour | Approval, encryption material and overwriting need a new one each time |
| New sign-in | 5 minutes *(proposed)* | |
| Creation of one repository | 90 seconds *(proposed)* | Shorter than the lease of its job. A [conflict](#a6-one-owner-for-each-bucket) of the bucket is stored after it |
| Repositories | 100 for each organization *(proposed)* | The inventory is one answer |
| One request to a storage or sign-in provider (Phase 1) | 30 seconds, answer at most 1 MiB *(proposed)* | A [conflict](#a6-one-owner-for-each-bucket) is stored after the request that is running, and none follows |
| Storage tests (Phase 1) | One at a time for each storage, 10 in an hour for each organization *(proposed)* | |
| Lease of a job | 2 minutes *(proposed)*, renewed with each step | Afterwards the job is "unknown", at most a minute later |
| Waiting job | 30 minutes *(proposed)*, then it is "expired" and does nothing | Also while its place is reserved |
| Running jobs | 2 for each organization, and 2 for each server with one more slot that only restores can use *(proposed)* | |
| Unattended grant | At most 90 days | Exact source and destination |
| Object Lock | 30 days, extended below 20, alert below 10 | From ADR 0002 |
| Restore with only the kit | Every year, and after each change that ends "proven" | Every repository with data |

<a id="what-adr-0002-can-change"></a>

## What ADR 0002 decides

[ADR 0002](../adr/0002-backup-engines.md) chooses restic alone. Kopia is not used, so its controls are no longer listed here. What was measured is in the [spike](../adr/spikes/0002-engine-spike.md).

Each line says what a replay with fixtures or the first spike showed, not what holds in general. What rests on commands that were not kept is marked *manual*.

| Control | What is known about restic | Gate |
| --- | --- | --- |
| Agents cannot delete, and see only their own repository (1, 4, 5, 9) | Replay on MinIO: machine A could not list, read or write the prefix of B, whose repository was intact. The other direction has no valid run. A was disabled at the storage and B went on. A temporary credential for one prefix worked with restic. After each end the **number** of objects was the same, and no version was compared. rest-server refused overwriting, deleting and the repository of another user. Overwriting stays possible on S3 | G3, for each real provider and for Ark's own gateway |
| Object Lock (5, 14) | *Manual* on MinIO and VersityGW: prune works. Replay on MinIO: a locked version was not deleted by an account without a deny rule, and the recorded versions gave a complete copy after everything was deleted, with an overwritten pack among them. restic sends and extends no locks | G9, above all overwritten packs, the end of a lock and the lifecycle rule |
| Reading by other machines in one repository (1, 9) | Everyone with the password reads all | One repository for each machine |
| Leaked key (4) | A password change does not help. [Copy to a new repository][restic-threat] | G3: bringing recovery points over after a revocation, as a drill |
| Several passwords (20) | *Manual*: a second password opens the same repository, a removed one stops working. Each has [its own key file][restic-keys] | G1, G10 |
| Forged times and prune (14) | Documented attack. Replay: `forget <id>` removed exactly the named snapshot. One prune was killed in the middle, and the remaining snapshot was restored and equal. A reader beside a prune failed | G7: the false index, an interruption at every step. Until then prune is off |
| Verification without delete rights (8, 19) | Replay with the reader identity and `--no-lock`: `snapshots`, `restore` and `check --read-data`. *Manual*: `ls` | G5, for each real provider |
| Blocking other addresses (13) | One route with a test proxy ran, see [threat 13](#13-server-side-request-forgery) | G4, everything with the real programs and Ark's proxy |
| Secrets out of the process list (4) | *Manual*: password through `/dev/fd/3`. Access keys through the environment | G4: no other job can read the environment |
| Overwriting on restore (7, 12) | Overwrites [by default][restic-restore]. *Manual*: `--overwrite never` keeps the local file | G6 |
| Metadata of files (7, 12) | [Replay](../adr/spikes/0002-replay/results/engines.md) with one fixture: restic 0.20.0 as root brought everything back, kopia 0.23.1 lost hard links, attributes, ACLs and capabilities without a message | G6: what the restricted copier can set |

## Audit log

Every change inside Ark writes its audit event in the same transaction, as in Parcel, so a change without a record cannot exist. **That is not possible for work outside the database,** such as a deletion at the storage, a restore by an agent that is not connected, or a call to PVE. So:

- **Before:** Ark writes the intent with person, approval, exact target and request ID, in the same transaction that puts the job into the queue. Without this event nothing starts that Ark orders.
- **Runs of an agent without contact** cannot ask first. For these the intent is the approved schedule, whose order is already in the log. Before each run the agent writes a local entry on the machine with the number of this order, the time and the repository. It sends the entries when it is connected again. A run that names no approved order raises an alert. Only backups can run this way.
- **After:** the result is a second event, with the machine or worker.
- **When the result is missing,** for example after a crash, the operation is "unknown". Ark compares with the real system, such as the snapshots in the repository, the task in PVE or the local log of the agent, and writes what it found. It does not simply repeat the operation, and the place [stays reserved](#14-retention-policy-abuse) until then. Intents without a result are visible as a list and raise an alert.

**Reading contents is an event** too: browse, download, restore, export of keys, and refused attempts.

Events name the actor, the key or session, the address, the organization, the target and the request ID. They contain no secrets and no contents. The database user of the application can add events but not change or delete them. Export to an external system belongs to #15, because the operator can otherwise delete the log together with the backups. The position of the log is part of the [checkpoint outside Ark](#6-backup-tampering), so a log that was set back is noticed.

**Tests that must exist:** each right in the table above writes an event, also when it is refused. The application cannot change an event. A crash between intent and operation, and between operation and result, for a deletion and a restore. A run without contact, with and without its local entry.

## Operator checklist

For the release that has the feature. Phase 1 needs points 1 to 3, 5 and 6 (point 2 without an issuer). Each point needs a page in the installation guide.

1. Keep `ARK_SECRET_KEY`, the key of the [certificate authority](../operations/agents.md#the-certificate-authority) and all recovery kits outside the machine that runs Ark, in two places.
2. Give Ark a reader, an issuer and a maintenance identity for each storage, with an explicit deny for deleting versions and for bypassing governance. The bucket keeps versions. In Phase 1 it has no default retention. Never put one of them on a protected machine. Agents get their own access from Ark.
3. Give Ark its own buckets. Enter every bucket that a PBS uses as reserved, before you add the first storage, and again for each shared PBS.
4. Keep one copy in a storage account that no Ark administrator controls, with Object Lock in compliance mode, or offline. Keep the checkpoint there too.
5. Put HTTPS in front of the web app, and list this proxy in the configuration of the server. Make the setup secret yourself, give it to the server as a file, and delete it after the first administrator has signed in. Let the mutual TLS of the agents pass through to Ark unopened.
6. List only the private endpoints that Ark must reach, and block the rest with your firewall too. Limit where your PBS may connect, because Ark cannot do that.
7. Use separate workers for organizations that do not trust each other.
8. Read what a feature that is off waits for ([gates](#later-phase-gates)). Deletion, retention and "immutable" are off until their tests have passed. Plan storage space for that.
9. Give Proxmox only the [documented rights](../integrations/proxmox.md#privileged-modes), and `DatastoreBackup` for the account that PVE uses.
10. Name at least two approvers who are different people. Alone: name a contact that your own account does not control.
11. Restore something every month, and every repository once a year without Ark.

<a id="conflicts-with-other-pages"></a>

## Agreement with other pages

**Changed with this revision:** [ADR 0002](../adr/0002-backup-engines.md) and its [spike](../adr/spikes/0002-engine-spike.md), the [overview](../architecture/overview.md), the [data model](../architecture/data-model.md) and the page about [Proxmox](../integrations/proxmox.md). ADR 0001, the [sketch for later phases](../architecture/data-model-later.md) and the [table of versions](../integrations/proxmox-compatibility.md) are the same as before.

**Outstanding, checked on 2026-12-29:**

| Where | What does not agree yet |
| --- | --- |
| Reviews 1 and 2 | Link to sections of the data model that moved. The old anchors lead on to the sketch. Their responses contain claims that review 3 disproved. The [response to review 3](../design/reviews/astra-threat-model-review-3.md#response-to-review-3) names them |

**Agreement between pages is not evidence.** No gate changes its status with this revision. No provider, no version of Proxmox and no recovery has passed.

**Decided.** The owner accepted [ADR 0001](../adr/0001-stack.md) and [ADR 0002](../adr/0002-backup-engines.md#decided-by-the-owner) on 2026-12-29:

| Point | Decision |
| --- | --- |
| "Repositories" in Phase 1 of the [brief](../product/brief.md#phase-1--core-platform) | The registered storage is the answer, as [A10](#a10-nothing-else-exists-and-everything-has-a-limit) says. The first restic repository waits for [G1](#g1-first-repository-and-recovery-kit) |
| [Section 7](../product/brief.md#7-proxmox-ve-and-proxmox-backup-server) of the brief, Proxmox | The [smaller scope](../adr/0002-backup-engines.md#open-conflicts) of ADR 0002, with its list of what is deferred. Each privileged operation still waits for [G11](#g11-proxmox-beyond-metadata) |
| The engine | restic alone, and with it the format of all future backups |
| The client of PBS | `proxmox-backup-client` is not in the normal image. It comes in a separate worker image with the unmodified package |
| Metadata of files | The extraction runs without rights, as an experiment for #12. Until it has passed, Ark does not say "restores everything" |
| The worker under Compose | A container of its own, on the condition that its profile is pinned and tested. Until then the worker is offered only as a system package |

The owner knows the [remaining risks](#threats) on this page. They stay tracked here. **None of these decisions opens a gate.**

## Keeping this page honest

A change that adds a route, an outgoing request, an agent message, a parser, an engine or a new kind of credential updates this page in the same pull request. A change of the baseline needs a review by somebody who did not write it. A threat moves to "covered" only when all its gates are open. When the owner accepts or changes ADR 0002, [its table](#what-adr-0002-decides) is checked again. Details of an open weakness never go into this page or a public issue.

[proc-cmdline]: https://man7.org/linux/man-pages/man5/proc_pid_cmdline.5.html
[xattr]: https://man7.org/linux/man-pages/man7/xattr.7.html
[sts]: https://docs.aws.amazon.com/STS/latest/APIReference/API_AssumeRole.html
[b2-key]: https://www.backblaze.com/apidocs/b2-create-key
[r2-temp]: https://developers.cloudflare.com/r2/api/s3/tokens/
[s3-delete]: https://docs.aws.amazon.com/AmazonS3/latest/API/API_DeleteObject.html
[s3-head]: https://docs.aws.amazon.com/AmazonS3/latest/API/API_HeadObject.html
[restic-threat]: https://restic.readthedocs.io/en/stable/100_references.html#threat-model
[restic-append]: https://restic.readthedocs.io/en/stable/060_forget.html#security-considerations-in-append-only-mode
[restic-forget]: https://restic.readthedocs.io/en/stable/060_forget.html
[restic-restore]: https://restic.readthedocs.io/en/stable/050_restore.html#restoring-in-place
[restic-keys]: https://restic.readthedocs.io/en/stable/070_encryption.html#managing-repository-keys
[restic-design]: https://github.com/restic/restic/blob/v0.20.0/doc/design.rst
[restic-prune]: https://github.com/restic/restic/blob/v0.20.0/internal/repository/prune.go
[kopia-ransom]: https://kopia.io/docs/advanced/ransomware-protection/
[s3-lock]: https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html
[s3-lock-manage]: https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock-managing.html
[s3-inv]: https://docs.aws.amazon.com/AmazonS3/latest/userguide/storage-inventory.html
[s3-alias]: https://docs.aws.amazon.com/AmazonS3/latest/userguide/access-points-alias.html
[iam-dates]: https://docs.aws.amazon.com/IAM/latest/UserGuide/reference_policies_examples_aws-dates.html
[owasp-tx]: https://cheatsheetseries.owasp.org/cheatsheets/Transaction_Authorization_Cheat_Sheet.html
[pbs-env]: https://pbs.proxmox.com/docs/backup-client.html#environment-variables
[pbs-verify]: https://pbs.proxmox.com/docs/technical-overview.html#verification-of-encrypted-chunks
[pbs-master]: https://pbs.proxmox.com/docs/backup-client.html#using-a-master-key-to-store-and-recover-encryption-keys
[pbs-s3]: https://pbs.proxmox.com/docs/storage.html#datastores-with-s3-backend
[pve-file-restore]: https://pve.proxmox.com/pve-docs/chapter-vzdump.html#_single_file_restore
[pg-restore]: https://www.postgresql.org/docs/current/app-pgrestore.html
[k8s-rbac]: https://kubernetes.io/docs/concepts/security/rbac-good-practices/#workload-creation
[go-osroot]: https://go.dev/blog/osroot
[openat2]: https://man7.org/linux/man-pages/man2/openat2.2.html
[rfc-connect]: https://www.rfc-editor.org/rfc/rfc9110.html#section-9.3.6
[tuf]: https://theupdateframework.io/docs/metadata/
[parcel-threats]: https://github.com/LunarLabsLLC/Parcel/blob/main/docs/security/threat-model.md
