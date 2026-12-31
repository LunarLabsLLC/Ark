# Architecture overview

Ark plans backups of machines, virtual machines, clusters and databases, runs them, proves that they can be restored, and restores them. This page explains the parts, how they talk, and in which order they are built. The reasons are in the [decision records](../adr/0001-stack.md), the tables of Phase 1 in the [data model](data-model.md), a [sketch of later tables](data-model-later.md) beside it, the attacks in the [threat model](../security/threat-model.md).

**Of `ark-server`, only the skeleton (#7), the accounts, organizations and permissions (#8) and the registration of S3 storages (#9) are implemented.** The [readiness page](../readiness.md) says what works. Values marked *(proposed)* are settled in the phase that builds them.

**This page shows the whole product, so most of it is a plan.** What the code of Phase 1 must keep is the [Phase 1 baseline](../security/threat-model.md#phase-1-baseline). Agents, jobs, the gateway, repositories, restores, deletion, locks and every change in Proxmox do not exist in Phase 1. Each stays off until its [gate](../security/threat-model.md#later-phase-gates) is open, and where this page and a gate differ, the gate is right.

## Parts

| Part | What it does | Phase |
| --- | --- | --- |
| `ark-server` | API, web app, permissions, registering storages | 1 |
| | Planning, job queue, agent endpoint, [gateway](#gateway) for storages, built-in worker | 2 |
| PostgreSQL | Everything except backup contents | 1 |
| `ark-agent` | Runs on a protected Linux machine. Backs it up and restores to it | 2 |
| `ark-worker` | The worker as its own process: under Compose, near the storage, or in another network | 2 |
| `ark` | Command line for people and scripts, uses the public API only | 2 |
| restic | The [engine](../adr/0002-backup-engines.md), started by agents and workers for each job | 2 |
| Integrations | Packages inside the worker for PBS, PVE, Kubernetes, databases and containers | 3, 4 |
| Valkey | Shared limits for several servers, optional | 6 |

The smallest installation from the system package is one `ark-server` process, PostgreSQL and a disk. restic lies beside `ark-server` in the same package. Under Compose the worker is a [second container](#deployment).

```text
 browser, ark, CI                                    protected machine
        │ HTTPS                                      ┌───────────────────────┐
        ▼                                            │ ark-agent ──▶ restic  │
 ┌──────────────────────────────┐   mTLS, opened     │   │  local policy     │
 │          ark-server          │◀──by the agent─────┤   ▼  (root only)      │
 │ API · web app · planner      │                    └───┼───────────────────┘
 │ agent endpoint · gateway     │                        │ encrypted objects,
 │ built-in worker ──▶ restic   │                        │ access of this machine
 └───┬───────────┬──────────┬───┘                        ▼
     ▼           │          │  maintenance, reader  ┌─────────────────────┐
 PostgreSQL      │          └──────────────────────▶│ S3, Parcel, or the  │
 plans, state,   │                                  │ disk behind the     │
 sealed secrets  ▼                                  │ gateway             │
        PBS, PVE, Kubernetes, databases             └─────────────────────┘
```

Backup data goes from the machine to the storage. It passes `ark-server` only when it goes through the [gateway](#gateway), and then it is already encrypted.

## Code

| Path | Content | May import |
| --- | --- | --- |
| `backend/cmd/ark-server`, `backend/internal` | Control plane | `worker`, `packages` |
| `agent` | Agent | `packages` |
| `worker` | Job runners, maintenance, integrations through their interface | `integrations`, `packages` |
| `integrations/<name>` | Client and restore paths of one product | `packages` |
| `cli` | `ark` | `packages` |
| `packages/contracts` | OpenAPI for the public API and for agents, generated types | – |
| `packages/engine` | The restic wrapper: arguments, secrets, JSON, exit codes | – |
| `packages/schedule` | Cron with time zones, retention calculation | – |
| `web`, `packages/ui`, `packages/tokens`, `packages/brand` | Web app, components, design tokens, brand | – |
| `sdk` | Clients generated from the public contract | – |
| `deploy`, `tests` | Images, Compose, Helm; integration, security and recovery tests | – |

Go stops `agent`, `worker` and `cli` from importing `backend/internal`. Schedules and retention are calculated by the same package on the server and on the agent, so both always mean the same thing.

These packages of Parcel are adapted before anything new is written: `authz`, `identity`, `access`, `tenancy`, `apikeys`, `audit`, and from `platform` `config`, `database`, `sealing`, `egress`, `background`, `idempotency`, `problem`, `ratelimit` and `telemetry`. `egress` is taken without its shortcut for private origins, which [skips the address check](../security/threat-model.md#13-server-side-request-forgery).

## Agent

**Enrollment, the channel and one order exist since #29,** the scan of the inventory. The [guide](../operations/agents.md) says how to use them, and [their tables](data-model.md#machines-in-the-migration) have what that needs. [G3](../security/threat-model.md#g3-agents-and-their-access) is closed, so no release enrolls a machine. Everything about repositories, backups, restores, schedules, hooks and updates in this section is the plan.

### Enrollment

1. Someone with the right "manage agents" creates the machine in a project. Ark makes a token that belongs to **this one machine**. It works once and for one hour.
2. The administrator runs `ark-agent enroll <address>` and enters the token at the prompt. Scripts pass it as a file or descriptor, `--token-file`. **It is never an argument,** because other users of the machine can read those. The token contains the fingerprint of Ark's own certificate authority, so the agent knows the right server from the first connection.
3. The agent makes an Ed25519 key on the machine, sends a certificate request with the token, and shows the fingerprint of its key. The key never leaves the machine.
4. Ark issues a certificate for 30 days that contains only the ID of the agent. The machine is now "waiting": it may send a heartbeat and gets no order, repository, password or storage credential.
5. **The fingerprint is confirmed outside Ark.** Only then is the machine active, and no organization can skip this step. Either a person reads it on the machine, or over their own access to it, and confirms it in Ark. Or the tool that installs the machine reports the fingerprint it has read there, for this one machine, with an [unattended grant](../security/threat-model.md#16-stolen-accounts-and-keys). Then only a key with exactly this fingerprint is accepted.
6. After 10 days the agent renews over the existing connection. So at least 20 days are left whenever contact is lost.

Every request looks up the agent in the database, so there is no revocation list to distribute. With each request for orders the agent shows two random values: the one of its last step and a new one that it makes itself and stores first. Ark accepts the pair when its first value is the newest that Ark knows, or when it is the same pair again. Every other pair means that two holders exist, and Ark stops the identity until a person decides. Answers can get lost, also several in a row: the agent then sends the same pair again, and Ark has nothing to send that could get lost. Reports and renewals show the pair too and do not change it. This finds a copied certificate only when both holders connect. An agent whose certificate has ended enrolls again under the same identity with a new token and a new comparison, and keeps its history.

**Revoking** takes effect at the next request. A request that is waiting for an order is ended at once and gets none. It ends access through the gateway in the same moment, and does not end a copied credential for direct access. So it has [five steps](../security/threat-model.md#1-compromised-agents), from the connection to a new repository, and Ark shows each one separately.

### The channel

The agent opens every connection. No port is open on the machine, so it works behind NAT and through Tailscale, Headscale or NetBird without special support.

| Call | Purpose |
| --- | --- |
| `POST /agent/v1/enroll` | Token and certificate request. The only call without a certificate |
| `POST /agent/v1/renew` | New certificate |
| `GET /agent/v1/orders?after=<number>` | Waits up to 50 seconds for orders after this number |
| `POST /agent/v1/reports` | Heartbeat, results, progress, codes with fields, inventory, refusals. No text that a program printed. In batches with a running number |

Orders form a numbered list for each agent. The agent stores an order on disk, then confirms its number with the next request. After a break it continues at its last number. A report with a number that was already received is ignored, so sending again is always safe.

The agent endpoint has its own port, `8443`, where `ark-server` itself ends TLS. A reverse proxy must pass this port through unopened, because it cannot show the agent's certificate to Ark in a way that others could not forge.

### Why this protocol

| Option | Decision |
| --- | --- |
| **HTTPS with JSON, long poll, mutual TLS** | **Chosen.** Go's standard library is enough on both sides, the contract is OpenAPI like the public API, and the kind and number of every order can be read in a log. The numbered list gives resuming for free. Parcel's edge is designed in the same way |
| gRPC streams | Adds a second contract language, a code generator and a large dependency. Its advantage is many small messages. An agent has few |
| WebSocket | The same connection as a long poll, but with own rules for resuming and confirming |
| Message broker such as NATS | One more service with its own accounts for every self-hoster |
| SSH from the server | Needs an open port, and is a remote shell |

### Orders

This is the complete list. A new kind of order is a security change and needs a review.

| Order | Content |
| --- | --- |
| `schedule.set`, `schedule.remove` | What, when, into which repository, until when it is valid without contact |
| `repository.set`, `repository.remove` | Repository ID, address, password, and the access of this machine: the gateway, or a credential with an end. Refused when the local policy does not list the repository |
| `backup.run` | One backup of a schedule now |
| `restore.run` | Recovery point, paths, destination, what to do with existing files |
| `job.cancel` | End a running job |
| `inventory.scan` | List file systems, containers and databases for the wizard |
| `update.offer` | A newer version is ready |

**Orders with secrets are never logged.** A log, a trace or an error has the kind and number of the order and nothing of its content.

**No order contains a command.** Hooks are files on the machine that only root can write. An order names a hook, and the local policy has to allow it.

### Local policy

`/etc/ark/agent.toml` can be written only by root. The agent refuses everything outside it and reports the refusal. Ark shows the policy and cannot change it.

| Setting | Default |
| --- | --- |
| Paths that may be backed up | All, except virtual file systems and the list below |
| **Never part of a file backup,** also when a wider path is chosen: the agent's identity, keys and state, `/etc/ark`, files with the server secret or the key of the certificate authority, and the data directories of running databases | Always left out, cannot be turned off |
| **Repositories and destinations:** restic's repository ID, host, port, bucket and prefix | None. Root adds each one, also after a change |
| Directories a restore may write to | `/var/lib/ark/restores` only |
| **Files that no restore may touch:** `ark-agent`, restic, the service unit, the agent's key and state, this file, hooks, and the directories above them | Always protected, cannot be turned off |
| Overwriting existing files | No |
| Allowed hooks | None |
| Limits for memory, CPU, I/O and bandwidth | systemd limits of the unit |

**Why some files are never in a file backup.** Whoever may download a backup could otherwise take the identity of the machine or the secrets of Ark out of it. A copy of a running database's files is also no backup of the database. The agent leaves them out by their real path, reports each one it left out, and names the right way: enroll again for its own identity, [Ark's own backup](#deployment) for the server, a [database job](#integrations) for databases. A database that Ark does not recognize is a gap that the inventory cannot close, so the wizard asks.

The lines about restores matter most. Whoever can write any file as root can take over the machine, for example through a cron job. With the default, a stolen `ark-server` cannot do that. The check runs on the real path, after links and mounts.

The line about destinations stops a stolen `ark-server` from sending the backups somewhere else. Before each backup the agent compares the ID in the repository with this list. Ark shows the lines that root has to add when it sets up a machine.

### Schedules without contact

**The agent runs its own schedules, always, not only when contact is lost.** So there is one way for a backup to happen, and each planned run uses it.

- The control plane sends the schedule. The agent calculates the times, runs restic and reports.
- A run is named by schedule and planned time. If both sides know it, it is still one run.
- Without contact the agent continues for 14 days *(proposed)*, at most, set for each machine and never longer than its access to the storage lives. With direct access by AWS roles that is 12 hours. Then it stops and says so locally.
- **Before each run, and before the hook,** the agent writes on the machine which order of which schedule it follows. This is the intent of the run. It reports it later, and a run without an approved order raises an alert.
- Reports wait on the disk, up to a limit.
- After a sleep or a restart, missed runs are made up once, not one by one.
- Only backups run without contact. Restores, deletions, new hooks and changed paths need a fresh order.
- The control plane knows the times too. When a report is missing, it raises "missed", and later "agent offline".

### Rights on the machine

The agent runs as its own user. The unit gives it `CAP_DAC_READ_SEARCH`, which [lets it read files without having the right to](https://man7.org/linux/man-pages/man7/capabilities.7.html). It takes nothing away: what this user may write already, it still may write. So the unit of a backup job also mounts everything it reads as read-only. A restore with original owners needs more. It is off until root enables an additional unit file. [Measured](../adr/spikes/0002-engine-spike.md#replay): with this right a backup contains the same as one made by root, except `trusted.*` attributes, and restic does not say that they are missing. Ark states this limit and does not give the agent more.

restic runs in a network namespace whose only way out is the proxy of its job, and the proxy knows only the destinations of the local policy. The agent cannot make this namespace itself: without a user namespace it lacks the right, and inside one it [can no longer read all files](../adr/spikes/0002-engine-spike.md#11-restic-without-rights). So systemd makes it, in a unit for jobs with `PrivateNetwork=yes`. A complete backup ran this way with a test proxy ([replay](../adr/spikes/0002-engine-spike.md#replay)). A machine without this isolation runs no job.

The state directory is readable only by the agent and root. Passwords in it are encrypted with a key on the same machine. This protects a copy of the directory, not against root.

### Updates

The agent never downloads a program because the server says so. Packages come from a repository signed with the release key, which no Ark server has. `update.offer` only tells the agent that a version exists. The agent checks the signature and refuses older versions. Until that is built, updates come through the package manager of the system.

## Worker

A worker does what no agent can or should do:

| Job | Identity at the storage |
| --- | --- |
| Create a repository, add the recovery password | Maintenance |
| Forget, prune, extend locks | Maintenance |
| List all objects, check structure or all data | Reader |
| Browse, download, compare recovery points | Reader |
| Test a restore | Reader |
| Backups through integrations | An access for one repository and one job, made on Ark's side |
| Restores through integrations | Reader |

- Each job is its own process group with its own directory, an unprivileged user and the secrets of this job only. It never gets the database password.
- The built-in worker of `ark-server` calls the planner in the same process, through the same checks. A separate `ark-worker` uses the same channel as an agent, with its own certificate and its own list of orders. So a worker in another network opens no port either.
- **A worker belongs to one organization or to the shared pool.** An organization uses the shared pool only after someone has allowed it. Without that and without its own worker a job waits and says why.
- A worker has a **zone**, such as `berlin` or `cluster-a`, and a list of **abilities**, such as `restic.check`. Storages and integrations name the zone that can reach them.
- Ark's own connections go through the address check of `platform/egress`.
- **restic and every other program run isolated.** They have an own user, one staging directory as the only place to write, and a network namespace without a route or DNS. The only way out is the proxy of this process. It knows the [one place](../security/threat-model.md#allowed-origins) that this process may reach, resolves the name itself, and checks the address for each connection.
- **A job with two places has two processes** with a pipe between them, for example a dump and restic. None has the credentials of both. **Copying between two repositories with one restic process is off,** because that process would hold the passwords and credentials of both. Until it was tested there is one way: a worker restores with the reader into its staging directory, ends, and a second process backs that up with an access for the new repository only. The copy is a new snapshot. It keeps a link to its source and the time of receipt of the original, is compared with it, and does not replace it when anything is missing.
- **No isolation, no job.** The worker tests this when it starts and says what is missing. There is no weaker mode. What this means for containers is an [open conflict](../adr/0002-backup-engines.md#open-conflicts) of ADR 0002 with a proposal.

## Integrations

An integration is a package that implements the parts it supports:

| Part | Meaning | Examples |
| --- | --- | --- |
| Discover | List what exists and what is protected | PBS, PVE, Kubernetes, Docker |
| Back up | Start the product's own backup, or stream a dump into restic | `vzdump`, `pg_dump`, CSI snapshot |
| Recovery points | List recovery points Ark did not make | PBS snapshots, pgBackRest |
| Restore | Restore as something new and isolated, or replace after confirmation | New VM ID, isolated cluster, isolated database server |
| Change | Each kind of change by itself: verify, verification jobs, protection, garbage collection, pull sync | PBS verification jobs, pull sync without `remove-vanished` |
| Delete | Delete one recovery point that passed the [deletion check](../security/threat-model.md#14-retention-policy-abuse) | One PBS snapshot |

Each part, and each kind of change, needs its own stored credential with its own switch. A new connection has only the read-only one, and that one shows **metadata only**. Reading the contents of a backup has its own switch like every change. The others are off until an administrator adds a credential, someone who administers the product has confirmed the rights of the user behind it, **and this Ark release has a passed test for this operation and this version**. Version and rights are read again before **each** operation. An upgrade of the product to a version without tests switches them off again. No administrator can skip that. Reading metadata goes on.

**Ark shows jobs of a product that delete by their own rules, and does not manage them.** Examples are PBS prune jobs and sync jobs with `remove-vanished`. They choose at run time and know neither holds nor approvals of Ark. Details for Proxmox: [Proxmox integration](../integrations/proxmox.md).

## Public API and CLI

- REST under `/api/v1`, described in `packages/contracts/openapi.yaml`. A test compares routes, rights and answers with the contract, as in Parcel. The server does not start when a route has no access rule.
- Long work answers with a job. Progress comes by asking again, from Phase 2 also as server-sent events. Phase 1 [has no event stream](../security/threat-model.md#a10-nothing-else-exists-and-everything-has-a-limit).
- `ark` signs in with an API key or through the browser. Every command has `--json`, defined exit codes and works without questions.
- `ark` contains no restic. It asks Ark for a restore. `ark restore --offline <kit>` prints the restic commands for a restore without Ark.

## Jobs

**Only the storage test is a job today.** #27 built the queue with the servers themselves as workers, and [its tables](data-model.md#jobs-in-the-migration) have what that needs. Several `ark-server serve` can share one database. Each takes two jobs at a time and keeps a third slot for restores, an organization has at most two running, and a job that waits longer than 30 minutes ends as **expired** *(all proposed)*. A job runs once and is never repeated. Everything else in this section is the plan for later kinds.

### Kinds

| Kind | Made by | Runs on |
| --- | --- | --- |
| `backup` | Schedule on the agent, planner for integrations, a person | Agent or worker |
| `restore`, `download` | A person, recovery plan | Agent or worker |
| `restore_test` | A person, planner, recovery plan | Worker. A machine cannot attest to its own backup |
| `create_repository`, `inventory`, `check`, `extend_locks`, `replicate` | Planner | Worker |
| `forget`, `prune` | A [removal plan](#what-happens-in-maintenance), never by themselves | Worker |
| `operate` | A person or the planner: one change in a product | Worker |
| `discover` | Planner, a person | Worker |

### States

```text
planned ──▶ queued ──▶ running ──▶ succeeded
                │          ├─────▶ partial
                │          ├─────▶ failed ──▶ queued, with a new attempt
                │          ├─────▶ cancelled
                │          └─────▶ unknown ──▶ the result, or failed after a look
                └──▶ expired
```

- **partial** has a list of what is missing. It is never counted as success.
- **unknown** means that the lease ended without a result. Nobody knows whether the program still runs. **The place stays reserved,** however long it takes. The state ends only when Ark has evidence that the work itself has ended, **and** has looked at the real state: the snapshots, the task in PBS or PVE, the target. Evidence is the report of the runner that its process group is gone, or the end of the task in the product. **A refused credential is no evidence:** a program can still write to a local target, and a task that PBS has accepted goes on without it. Only then is the place free and a new attempt possible.
- **A result that comes after the attempt was closed** is kept to read and changes nothing.
- **An attempt that has ended never changes.** Its number, runner, times and result stay. A failed job that may be repeated gets a new attempt with the next number. A deletion, and everything with an approval, is not repeated: it needs a new job and a new approval.
- **expired** means nobody took the job in its time. A restore order ends after 10 minutes *(proposed)*, so that nothing is overwritten hours later.

### Rules

1. **Taking a job** is [one transaction](data-model-later.md#taking-a-job). It checks who asks by the certificate: the organization or the allowed shared pool, the zone, the ability, for an agent the named machine. It derives from the kind of job and its real places what the job needs: the switch, the passed test, the credential. A field that does not belong there is refused. It checks the reservations and the rights of this moment. Only then are the instructions sent. The runner gets a lease of two minutes *(proposed)* and renews it with each report.
2. **One change at a time.** A [removal plan](#what-happens-in-maintenance) has its repository alone **from its first check to its publication**, also between its steps. Nothing else runs there meanwhile, and no access for a writer is made. Creating a repository has it alone too. For a PBS the reservation is for the real server, whatever address, connection, project or namespace leads to it, and also for work that reaches it through PVE. Backups, checks and restores share a place.
3. **Priorities.** Restores go before backups, backups before checks. Some slots are kept free for restores.
4. **Limits** for running jobs exist for the instance, organization, worker, repository and policy.
5. **Repeating** follows the policy: number of attempts and growing pauses. A wrong password or a missing right is not repeated. A deletion and everything with an approval has one attempt, and no job without attempts left is given out.
6. **A job stores what it was told**, not a link to the policy. A policy changed later does not change history.
7. **Rights are checked again** when a restore or deletion starts, not only when it was ordered. In the same transaction Ark checks the approval against the rule of the organization that was valid at the request, that both people may still ask and approve, and that nothing it names has changed. Then the approval, or one use of the grant, is used up.

## Repositories and credentials

| Word | Meaning |
| --- | --- |
| **Storage** | A place: a prefix in one bucket, from Phase 2 also one directory. Has credentials, limits and tested abilities. Each bucket or directory belongs to one organization |
| **Repository** | One restic repository inside a storage. Has its own password and belongs to one organization |
| **Recovery point** | One snapshot in a repository, or one that a product such as PBS keeps |

A person adds a storage once. From Phase 2 Ark then creates one repository for each protected machine, at `<prefix>/<repository>`. The credentials of the storage stay on Ark's side. A machine gets an access of its own for its own repository.

### Adding a storage

This is Phase 1, with the rules [A6 and A7](../security/threat-model.md#a6-one-owner-for-each-bucket) of the baseline.

1. **The operator records the bucket first,** with [commands on the server](../integrations/s3.md#what-the-operator-does-first): which provider is behind an address, to whom the real bucket belongs, and which buckets a PBS uses, or that none does. No page of the web app can do this. The wizard shows the command.
2. A person enters address, bucket and two credentials, reader and maintenance. **Ark sends nothing yet.**
3. **Ark looks up the owner.** Unknown, another organization, reserved or in conflict means refused, with zero requests to the bucket. The person does not learn which of these it was.
4. From Phase 2 the person names who can sign in to the storage account when Ark is gone. That belongs to the [recovery kit](../security/threat-model.md#g1-first-repository-and-recovery-kit), and Phase 1 does not ask for it.
5. Ark connects through the one client that [checks the address](../security/threat-model.md#a8-one-way-out-to-the-network) at each connection.
6. **Ark tests with objects that it has just made itself,** below a random name in the prefix: write, read, overwrite, delete, multipart and versioning. It does not list the bucket and sets no lock. It tests each identity on these objects. A reader that can write or delete, any identity that can delete versions, and one key for everything are **refused**. The test of deleting versions needs a version that is known to have no lock, so a storage without versions and a bucket with a default retention are [refused too](../security/threat-model.md#a7-registering-a-storage).
7. The result is saved as the abilities of this storage. The [list of tested providers](../integrations/s3.md#what-was-tried) comes from the same test. **It is no statement about backups or locks.**

**Later, each behind its gate:** the access of machines with its refusals outside its prefix, for a deletion, for overwriting and after its end ([G3](../security/threat-model.md#g3-agents-and-their-access)), and a real deletion that a lock refuses ([G9](../security/threat-model.md#g9-immutability)). Where a provider cannot limit a machine in this way, machines use the [gateway](#gateway).

Ark never searches a bucket for traces of PBS, because that is already a request to it. For an attached dedicated PBS it will also reserve the buckets that it reads there. A shared PBS does not show them, so the operator's statement counts. The owner is checked again [before each request](../security/threat-model.md#a6-one-owner-for-each-bucket) and whenever the record, the storage or an attached PBS changes. If PBS turns out to use a bucket of Ark, all requests of Ark to it stop until the operator decides.

**A bucket keeps its owner.** Ark cannot give one to PBS or to another organization before [G3](../security/threat-model.md#g3-agents-and-their-access) is open, because a machine that writes directly may still have its access. Until then the answer is a new bucket. Reasons: [who owns a bucket](../security/threat-model.md#9-cross-tenant-access).

### Identities

| Identity | Rights at the storage | Who has it |
| --- | --- | --- |
| Reader | Read, list, also versions and their locks | Worker for browsing, restore, checks, recording versions |
| Maintenance | Read, list, write, delete, read and extend locks | Worker for maintenance only |
| Issuer, from Phase 2 | Make an access for one repository, end it | `ark-server` |
| **Access of one machine,** from Phase 2 | Read, list, write below one repository, delete only below its `locks/`. With an end | This agent only, and only for direct writing |

**Reader, maintenance and issuer never leave Ark's side,** also not for a restore. An agent restores with its own access. Data for another machine goes through a worker, and that machine gets neither the password nor a reader of the source.

Every identity is **denied** the deletion of versions and the bypass of locks, in the policy and not only by leaving the rights out.

A provider that has only one key for everything cannot be used, and neither can one that keeps no versions. **Parcel** keeps none today, so Ark cannot register it. When it does, one service account for each identity gives the separation: Parcel can already limit a key to one bucket and prefix, with an end date.

**How an access ends:** through the gateway with the next request. Directly at its end, or earlier when the provider refuses it, for example after a [revocation of all older sessions](https://docs.aws.amazon.com/IAM/latest/UserGuide/id_roles_use_revoke-sessions.html) of an AWS role. Ark tries the old one and shows "can still write until …" as long as it is not refused. The entry remembers the bucket, prefix, account and machine it was made for, so moving or removing the storage does not hide it.

**Rotation** has two kinds. Reader, maintenance and issuer change **only on Ark's side**: enter the new one, test it, use it, remove the old one at the provider, and see that it is refused. No agent gets one of them or learns of it. The access of a machine is renewed by itself, long before its end: Ark makes a new one for the same repository, the agent confirms it, and the old one is closed. restic [takes temporary credentials](https://restic.readthedocs.io/en/stable/030_preparing_a_new_repo.html#amazon-s3). This ran with MinIO, and not with AWS.

<a id="gateway-for-disks"></a>

### Gateway

`ark-server` offers restic's REST protocol on the agent port, for storages on its own disk and for S3 storages whose provider cannot limit a machine. At **every request** the certificate of the agent decides which repository it reaches and whether its access has ended. Writing works, deleting outside `locks/` and overwriting do not, and a file whose name does not fit its contents is refused. Quotas are applied here.

The price for S3 is that the data passes `ark-server`, encrypted. The part for S3 does not exist in rest-server. It is built in Phase 2 and has not been tried.

## Who holds which key

| Key | Kept by | Opens |
| --- | --- | --- |
| Password of a repository | PostgreSQL (sealed), its agent | This repository |
| Recovery password of an organization | PostgreSQL (sealed), recovery kit. **Never an agent** | All repositories of the organization |
| `ARK_SECRET_KEY` | File or secret store of the operator | All sealed values in PostgreSQL |
| Key of the agent certificate authority | File or secret store of the operator | Trust between agents and Ark |

- Sealing is AES-256-GCM bound to the row, taken from Parcel's `platform/sealing`.
- **Each organization has one recovery kit.** It is the recovery password and an [inventory](../security/threat-model.md#20-loss-of-keys-or-of-ark-itself) without secrets, with an entry for each repository. The reasons are in [ADR 0002](../adr/0002-backup-engines.md#a-second-password-for-recovery).
- The first recovery password is delivered once, before any repository exists, to a named custodian. Every later delivery needs an [approval](../security/threat-model.md#g2-approvals-contacts-and-grants), and has no route before approvals exist.
- **No repository before the kit is "accepted":** the custodian has typed the password again from their copy, has accepted that it opens every later backup, and has named who can enter the storage account.
- **"Proven" is a second state, for each repository.** It needs a restore of this repository with the kit alone, and ends with a new generation, storage, account, format or source key. It is said about the organization only when **every** repository with data is proven, also retired ones and those in the middle of a change of password. Until then Ark says "2 of 5 repositories tried without Ark".
- The inventory names which password generation fits which key file, and every generation that is still needed.
- A new storage or machine changes the inventory, not the password. Ark writes the inventory to the checkpoint and says when the last exported one is too old.
- Ark holds the passwords because it checks, prunes, browses and tests restores. A mode in which only the owner holds them would lose all four, or move them to the agent. It is not planned before Phase 6 and needs its own ADR.

What happens when a key is lost or stolen: [key custody](../security/threat-model.md#key-custody).

## What happens in a backup

1. The agent reaches the planned time, checks the local policy and **writes the intent on its own disk**. So a crash in the next step still leaves a record.
2. It runs the hook "before", if one is allowed, and starts restic with its own access. The password goes through a file descriptor.
3. It reports progress every few seconds, and runs the hook "after" also when the backup failed.
4. It reports the snapshot ID, sizes, files that could not be read, and the exit code.
5. Ark stores the recovery point as **reported**. A worker reads the snapshot from the repository with the reader identity. Only then is it **created**. The word of a machine alone is not enough.
6. The same worker makes a new inventory of all versions. It reads each new object and compares it with its name before it records the [version](../adr/0002-backup-engines.md#append-only-and-object-lock) and its lock. It raises an alert when a recorded object has other contents now or when a key file is there that Ark did not make. For a locked storage the list goes outside Ark and is read back.
7. Policy decides about replication and checks.

## What happens in maintenance

**Off until its gates are open:** [G7](../security/threat-model.md#g7-deletion) for every deletion, [G8](../security/threat-model.md#g8-retention-that-runs-by-itself) for one that no person ordered. Until then there is no way to delete a backup, and Ark only reports what it would remove. When the phase of an issue comes earlier than its gate, the gate wins.

One [deletion check](../security/threat-model.md#14-retention-policy-abuse) decides which recovery points may go. Retention uses it, and so do a click on one recovery point, a repository that is given up, and a deletion in PBS. In PBS it is always one snapshot that a person has chosen, never retention and never a batch. **One plan** goes from the first step to the last, one plan at a time for each repository, and **the repository is reserved for the plan**, not for each step:

1. **Propose.** The planner names the recovery points that the policy no longer keeps, by Ark's time of receipt. The check judges the whole batch together with all other open plans: holds, recovery plans, anomalies, and how many present, successful, verified and tested copies of each machine stay. When the newest good recovery point is older than planned, nothing is removed.
2. **Store** the full snapshot IDs, the time of receipt of each and the version of the policy.
3. **Reserve and close.** The repository is reserved for this plan. Ark makes no new access, ends the writers in the gateway or at the storage, and waits until there is evidence that everything admitted before has ended.
4. **Look first.** A new inventory is compared with the last one. Other contents, an unknown index or key file, or an unexpected snapshot ends the plan. The recorded versions are copied to another place and checked there, or a verified replica exists.
5. **Check everything again** under the lock: owner of the bucket, batch, holds, anomalies, rights, approval, policy version. Any difference ends the run before the first deletion. The command is built from the locked list.
6. **`forget`** with exactly these IDs. **`prune`** only when the missing snapshots are exactly the ones of the plan. No reader runs meanwhile.
7. **New inventory, then `check --read-data` over all data** of exactly this inventory. Not a sample.
8. **Extend the locks and read them back,** where the storage has them. Then **publish** the inventory with these end dates outside Ark and read it back. Only then does the reservation end and the writers come in again.

The last set that could be restored stays complete and locked through all steps. When the worker is lost at any step, the plan stays open and the repository reserved until the real state is known. Each step runs once.

An anomaly stops deleting, not extending. Shortening the retention of a policy needs an approval and takes effect 72 hours later *(proposed)*, after everything was checked again.

Low space never deletes anything. It raises an alert.

## What happens in a restore

1. The person chooses resource, recovery point, files and destination. "View metadata", "release contents" and "restore" are three rights. A restore to any place other than the original needs "release contents" on the source and "restore" on the target.
2. A preview compares the recovery point with the destination and lists new, changed and conflicting files.
3. **The default destination is new, and isolated where the backup can run code:**

   | Backup | Default | Also possible |
   | --- | --- | --- |
   | Files | An empty directory | The original place |
   | VM, container | A new guest | An existing guest |
   | Database | **A database server of its own,** thrown away afterwards, without other credentials or network | An existing server, as a new or replaced database |
   | Kubernetes | **A cluster of its own,** in the same way | An existing cluster, in a new or existing namespace |

   A new database on an existing server and a new namespace in an existing cluster are not isolated. Both need a review first: Ark lists what the backup would run, and someone with the right to restore over the target confirms it for this recovery point and this target.
4. Replacing something needs its own right, a new sign-in, the typed name of the target and, where the organization asks for it, a second person.
5. The restore runs on the agent with its own access, or on a worker with the reader. Restoring the backup of one machine to **another** always goes through a worker. The program writes only into an isolated staging directory, always with `--overwrite never`, and ends. Ark checks the result. A separate small program copies what passed, checks each path again, sets only allowed metadata, and compares the target with the snapshot. When something was left out, the restore is **partial**. How owners and attributes get there is an [open conflict](../adr/0002-backup-engines.md#open-conflicts) with a proposal.
6. The report lists what was restored, what was not, the time it took and who did it.

## Three states of a recovery point

| State | Evidence |
| --- | --- |
| **Backup created** | A worker found the snapshot in the repository |
| **Integrity verified** | A worker has read **all** data after this recovery point was received and after the last prune, without errors |
| **Restore tested** | A worker has restored exactly this recovery point after it was received and after the last prune, and everything that was expected was equal. For databases and VMs, the service started and answered |

Each has its own time, method and job, and names the exact recovery points. **The worker that checks is never the one that made the backup.** A restore never makes a point "verified", and reading all data never makes it "tested". After a prune both have to be done again, and old results stay as history with their date. A later failure replaces an earlier success. A partial backup stays marked as partial beside all three. A structure check alone never counts as verified, because it [does not find changed bytes](../adr/spikes/0002-engine-spike.md#7-damaged-and-missing-objects).

"Immutable until" is a separate statement with a date, and needs [one complete inventory with evidence for every object version](../security/threat-model.md#when-ark-may-say-immutable), published outside Ark. It belongs to one repository on one storage. Moving, a prune or any difference between the list and the present state ends it. No provider has passed the tests for it yet.

## Deployment

| | Single node | Distributed |
| --- | --- | --- |
| Processes | One `ark-server`. Under Compose also one `ark-worker` | Several `ark-server` behind a load balancer, several `ark-worker` |
| PostgreSQL | On the same machine | External, with its own replication |
| Worker | Built in. Under Compose a container of its own | Separate, in zones |
| Storage | Disk through the gateway, or S3 | S3. A disk gateway stays on its one server |
| Limits | In the process. The wrong guesses of a day at a sign-in are in PostgreSQL | Valkey |
| Installation | System package. Compose for all of Ark when the profile of the worker has passed | Helm or Compose for the control plane. A worker in Kubernetes or Compose only when the profile for exactly this platform has passed, otherwise as a system package |

- Several servers share work through PostgreSQL. Each planning round takes a lock in the database, so nothing is planned twice.
- Moving from one node to several needs no conversion.
- **Under Compose the worker is a container of its own** with a restricted profile, because its jobs have to be isolated. The control plane keeps Docker's default profile. Until that profile has passed its tests, the worker is offered only as a system package: [decided in ADR 0002](../adr/0002-backup-engines.md#open-conflicts).
- **When Ark is down,** agents continue with their schedules. When PostgreSQL is lost, backups can still be read without Ark. That needs [more than the kit](../security/threat-model.md#20-loss-of-keys-or-of-ark-itself): restic, a new credential from the storage account and someone who can sign in there, the provider's encryption key where the bucket uses one, and after an attack the list of good object versions from outside Ark.
- **Ark backs up itself** from Phase 2: PostgreSQL dump and configuration, daily, into a repository of its own with its own kit. A new Ark starts with `ark-server recover`. This path is planned as a recovery test of every release and has never run.
- **Two keys are never in that backup,** and each has an offline copy of its own, kept apart from the backup and from each other: `ARK_SECRET_KEY`, and the key of the agent certificate authority. Without the first, stored passwords and credentials have to be entered again. Without the second, all agents enroll again.

| Signal | Where |
| --- | --- |
| Is it alive, is it ready | `/healthz`, `/readyz` |
| Metrics | `/metrics` on its own address |
| Traces | OTLP |
| Logs | JSON, with request and job ID. No secrets, contents or file lists |

## Roadmap

### Phases

| Phase | Result | Done when | Issues |
| --- | --- | --- | --- |
| **0** Discovery and design | Decisions, threat model, brand, design system | ADRs accepted, design and Phase 1 baseline reviewed | #1 to #6 |
| **1** Core platform | Sign in, organizations, add and test a storage | Every test of the [Phase 1 baseline](../security/threat-model.md#phase-1-baseline) passes | #7 to #10 |
| **2** Backups and restores | A Linux machine is backed up on schedule and files come back | Before the first product code: [two cold restores](../security/threat-model.md#g1-first-repository-and-recovery-kit) as drills, with fixtures and a restic that Ark did not install. At the end: the gates of Phase 2 are open, a machine restores equal, with Ark and with only the kit, except for the [stated limits](../adr/0002-backup-engines.md#open-conflicts). An agent works without contact until its access ends | #12 |
| **3** Proxmox | See, start and restore backups of VMs and containers | Restore as a new guest on a real PVE with KVM, for each supported version | #13 |
| **4** Infrastructure integrations | Kubernetes, databases, containers, Parcel, Halo | Each restore path tested against the real product | #11, #14 |
| **5** Disaster recovery | Replication, immutability, plans, drills, ransomware protection | A drill with a stolen agent and a stolen administrator restores. A lock ends and space comes back | #15 |
| **6** Production readiness | Signed releases, load tests, outside review | Every row of the readiness page has its evidence | #16 |

### Every section of the brief

"Start" is the phase where the first usable part appears, "complete" where the last one does.

| # | Section | Start | Complete | Plane module | What comes when |
| --- | --- | --- | --- | --- | --- |
| 1 | Product mission | 0 | 6 | Core platform | Measured by all others |
| 2 | AI model collaboration | 0 | 6 | Branding and UI/UX | Working group in 0, reviews in every phase |
| 3 | Branding | 0 | 0 | Branding and UI/UX | #5. Icon license checked before the first public build |
| 4 | Architecture | 0 | 1 | Core platform | This page and ADRs in 0, skeleton in 1 |
| 5 | S3-compatible storage | 1 | 5 | Storage and S3 | 1: connect, test, identities, matrix. 2: limits for bandwidth and transfers, usage, access of machines. 5: replication, storage classes |
| 6 | Parcel integration | 1 | 4 | Parcel integration | 1: the ordinary [registration test](../security/threat-model.md#a7-registering-a-storage) for S3, and Parcel does not pass it today: it [answers that versioning is off](https://github.com/LunarLabsLLC/Parcel/blob/8b12852a3ac5/docs/storage/s3-compatibility.md). Its own run with restic says nothing about that test. It can be registered when it keeps versions and refuses to delete one. 4: service accounts, quotas, creating buckets. Object Lock only after Parcel has it |
| 7 | Proxmox VE and PBS | 0 | 3 | Proxmox VE, Proxmox Backup Server | 0: research #4. 3: the supported part: inventory, tasks, "back up now", restore as a new guest, downloads, tested verification, pull sync, garbage collection, and deletion of single checked snapshots. Prune jobs, push, destructive sync and remotes are shown. The rest is [deferred](../adr/0002-backup-engines.md#open-conflicts) if the owner agrees |
| 8 | Bare-metal and server backups | 2 | 6 | Agents and workers, Backup engine | 2: files with their metadata, within the [stated limits](../adr/0002-backup-engines.md#open-conflicts). 5: tested recovery of a complete system on real hardware. 6: decision about boot media, Windows and macOS |
| 9 | Kubernetes, K3s, Talos | 4 | 4 | Kubernetes and Talos | ADR about Velero first. etcd snapshots separate from volume data |
| 10 | Databases | 4 | 5 | Database backups | 4: dumps, archiving, restore. 5: automatic restore tests |
| 11 | Containers and applications | 4 | 4 | Agents and workers | Volumes, Compose files, hooks, templates |
| 12 | Agents and remote management | 2 | 6 | Agents and workers | 2: everything except updates. 6: signed updates from Ark |
| 13 | Policies and scheduling | 2 | 5 | Backup engine | 2: schedules, time zones, windows, retries, retention as a report. 4: continuous archiving. 5: rules an organization enforces, replication, restore tests |
| 14 | Restore experience | 2 | 5 | Recovery and disaster recovery | 2: files, timeline, preview, comparison, archives. 3: VMs. 4: databases, Kubernetes. 5: temporary environments |
| 15 | Disaster recovery | 5 | 5 | Recovery and disaster recovery | Plans, RPO and RTO, drills, 3-2-1-1-0 report. RPO of a policy is already measured in 2 |
| 16 | Ransomware protection | 1 | 5 | Security and compliance | 1: separate identities, refusals tested at registration. 2: bounded access of each machine, record of versions, the deletion check as a report. 5: anomalies, lock extension and evidence, recovery of an older state. **Deleting starts only when its gates have passed,** whatever the phase |
| 17 | Verification and recovery tests | 2 | 5 | Recovery and disaster recovery | 2: checks, three states, test of files. 3 and 4: tests for guests, databases and clusters by hand. 5: automatic |
| 18 | Repositories and storage management | 1 | 5 | Storage and S3 | 1: storages on S3. 2: repositories, storages on disk through the gateway, health, capacity, statistics. 3: PBS datastores in the same view. 5: replication, moving |
| 19 | Organizations and access control | 1 | 4 | Core platform | 1: roles, teams, service accounts, keys, audit, passkeys, sign-in with OIDC. 4: Halo and Astra |
| 20 | Premium UI/UX | 0 | 6 | Branding and UI/UX | 0: design system. 1: shell and storage wizard. Then the screens of each phase with its backend. 6: final accessibility and visual review |
| 21 | Notifications and observability | 1 | 5 | Observability | 1: health, metrics, logs, traces. 2: failed, missed and offline by email and webhook. 5: other channels, RPO alerts, digest |
| 22 | API and CLI | 1 | 6 | Core platform | 1: API and contract. 2: `ark`. 4: Jenkins, GitHub and Forgejo Actions. 6: SDK |
| 23 | Security architecture | 0 | 6 | Security and compliance | 0: threat model. Each phase passes its gates. 6: review from outside |
| 24 | Deployment | 1 | 6 | Release engineering | 1: system package, and Compose for a control plane without jobs. 2: separate workers, Ark's own backup, the worker under Compose when its profile has passed. 4: Helm. 6: several servers |
| 25 | Engineering and testing | 1 | 6 | Testing | 1: CI, unit, integration and security tests. 2: recovery and interruption tests. 6: load tests, signed releases, SBOM |
| 26 | Development phases | 0 | 6 | Core platform | The table above |
| 27 | Autonomous execution | 0 | 6 | Core platform | Rules in `AGENTS.md` |
| 28 | Project management | 0 | 6 | Documentation | Plane and GitHub in every phase |

### Order inside the next two phases

**Phase 1:** #7 skeleton → #8 accounts and rights → #9 storages → #10 web app. #10 can start against the contract when #7 is done.

**Phase 2**, inside #12: the two cold restores as drills → isolation of restic with its proxy → `packages/engine` with the metadata test of the spike → enrollment and channel → schedules on the agent → worker for creating, listing and checking → browse and restore → the tests that prune needs → `ark` and Ark's own backup. The first three steps are the ones that everything else needs.

## Open points

| Point | Until |
| --- | --- |
| Whether anyone needs `trusted.*` attributes. In the test set they were the one thing that `CAP_DAC_READ_SEARCH` did not read, and the backup said nothing about them | Phase 2 |
| Whether a false index can make prune drop good data. Prune stays off until then | Before [G7](../security/threat-model.md#g7-deletion) |
| Which providers can limit an access to one prefix with an end. Only MinIO was tried | Phase 2, before [G3](../security/threat-model.md#g3-agents-and-their-access) |
| How much an interrupted first backup of a large machine sends again | Phase 2 |
| How the agent starts the isolated unit for jobs without getting more rights itself | Phase 2 |
| How a worker in a container isolates its jobs, and how metadata reaches the target. Both are [open conflicts](../adr/0002-backup-engines.md#open-conflicts) | Before Phase 2 |
| R2 bucket locks as a second kind of immutability | Phase 5 |
| A test bed with KVM for restoring real VMs. The sandbox has none | Before Phase 3 |
