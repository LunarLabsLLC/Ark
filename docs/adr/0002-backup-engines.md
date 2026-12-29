# ADR 0002: Backup engines

- Status: accepted by the owner on 2026-12-29. The choice of a repository format is hard to undo once data exists.
- Date: 2026-12-29
- Issue: #1
- Revised: 2026-12-29, to agree with revision 5 of the [threat model](../security/threat-model.md). [Review 4](../design/reviews/astra-threat-model-review-4.md) says **go with conditions** for accepting this record: the comparison is enough for restic alone, and three claims were too wide. They are narrowed here: the [gateway](#disks-the-gateway), the [isolation of writers](#answers-to-the-threat-model) and the [wait for a prune](#consequences). The decision and the [recommendations](#open-conflicts) for the three conflicts are unchanged.
- **Evidence, by kind:**
  - The deciding row, metadata: a [recorded comparison of both engines](spikes/0002-replay/results/engines.md) with commands, versions and checksums. [What it leaves out](#what-the-metadata-comparison-shows)
  - Rows and rules marked "replay": [scripts](spikes/0002-engine-spike.md#replay) that can be run again
  - Everything else that was measured, such as times and sizes: the [first runs](spikes/0002-engine-spike.md), typed by hand. They are observations of one day, and [not all commands were kept](spikes/0002-engine-spike.md#what-the-first-runs-did-not-record)
  - Rules without a link are **proposals**, not results
- **What the comparison does not show:** that Ark's credentials, deletion or immutability work. Each of those is a [gate](../security/threat-model.md#later-phase-gates) and stays off until its own tests have passed. Accepting this record opens none of them.

## Context

Ark does not invent a backup format or cryptography. It needs an engine for files and streams that restores a Linux machine completely, works on many S3-compatible services, lets a compromised machine add backups but not remove them, and stays readable without Ark.

Virtual machines on Proxmox and databases already have good tools. They need a place beside the engine, not a replacement by it.

## Decision

1. **restic is the only engine for repositories that Ark writes.** Ark starts it as a separate process, in a pinned version, and reads its JSON output.
2. **Ark adds what restic lacks for Object Lock** with ordinary S3 calls: it records the version of each object, reads and extends the lock of exactly that version, and recovers an older state. It does not change restic's format.
3. **One restic repository for each protected machine or source**, with its own password. Never one for several organizations. A bucket belongs to one organization too.
4. **Database tools create the backup, restic stores it.** Continuous archiving stays with the database's own tools and their repositories.
5. **Proxmox Backup Server is an integration, not an engine.** Ark never writes its data into PBS and never reads its chunks.

## restic or kopia

| | restic 0.20.0 | kopia 0.23.1 | Better |
| --- | --- | --- | --- |
| **Linux metadata** ([replay](spikes/0002-replay/results/engines.md)) | Backed up and restored **as root**, everything in the test set came back. [With the rights of Ark's services](#open-conflicts) some of it is not read or not written | As root too: no extended attributes, ACLs, file capabilities, hard links, FIFO, device node, and a changed file name. Exit code 0, 0 failures in its own summary | **restic** |
| **A dump that fails** | `--stdin-from-command` stores nothing | A pipe stores the partial dump as a good snapshot | **restic** |
| **A writer without delete rights** | Cannot remove a snapshot | Removes it from the list, because a deletion is a new object | **restic** |
| **Object Lock** | Prune works. No own support for retention or extension | Prune works. Sets and extends locks, and opens an older state with `--point-in-time` | **kopia** |
| Space after prune | At once | After hours and several cycles, or with a flag that is unsafe beside other clients | restic |
| Maintenance during a backup | Exclusive lock, exit 11, `--retry-lock` waits | Runs at the same time | kopia |
| Full restore, 1 GB, loopback | 2.0 to 2.4 s | 8.8 to 9.4 s | restic |
| Restore of one file | 0.7 to 0.8 s | 0.3 s | kopia |
| First backup | 5.5 to 7.1 s | 4.8 to 10.0 s | Equal |
| Damage: full check, missing object, storage outage | Found, found, survived | Found, found, survived | Equal |
| Passwords for each repository | Several | One | restic |
| Format | [Specified](https://github.com/restic/restic/blob/v0.20.0/doc/design.rst) with versions 1 and 2 | Explained in the [architecture page](https://kopia.io/docs/advanced/architecture/) | restic |
| Use from Ark | Program with [documented JSON](https://github.com/restic/restic/blob/v0.20.0/doc/075_scripting.rst), "intended to remain backwards compatible" | Program, or Go library. [Velero](https://github.com/velero-io/velero/blob/main/site/content/docs/main/file-system-backup.md) uses the library | Equal |
| License, both compatible with LOSL when their notice is included | BSD-2-Clause | Apache-2.0 | Equal |
| Age and latest release | Since 2014, 0.20.0 on 2026-11-19 | Since 2015, 0.23.1 on 2026-06-16 | Equal |
| With Parcel | In Parcel's own [test run](https://github.com/LunarLabsLLC/Parcel/blob/8b12852a3ac5/docs/storage/s3-compatibility.md#tested-clients) with restic 0.20.0 ([commands](https://github.com/LunarLabsLLC/Parcel/blob/8b12852a3ac5/backend/internal/httpapi/testdata/s3-clients/restic.sh)). That is Parcel's evidence, not a test by Ark. It does not show that Ark can use Parcel: versioning is off there, so the [registration test](../security/threat-model.md#a7-registering-a-storage) refuses it | Not tested | restic |

**The first row decides.** Section 8 of the brief asks for extended attributes, ownership and a path to bare-metal recovery. A system restored without file capabilities, ACLs and hard links is not the system that was backed up. An engine that loses them silently would make Ark's "restore tested" untrue.

The Object Lock row is the real price. It can be paid outside the engine, because locks are a property of the objects and not of the format. Missing metadata cannot be added from outside.

### What the metadata comparison shows

[`engines.sh`](spikes/0002-replay/engines.sh) makes one set of files, backs it up and restores it with restic 0.20.0 and kopia 0.23.1, and [`engines.py`](spikes/0002-replay/engines.py) compares each restored entry with the source. Programs were compared with the published checksums. It ran on 2026-12-29 on Debian 13 with kernel 6.18.60 and ext4, each command in a systemd unit without a network.

| Kept of the source | restic, root | kopia, root | restic, rights of the agent | kopia, rights of the agent |
| --- | --- | --- | --- | --- |
| Entries with name and type | 17 of 17 | 14 of 17 | 17 of 17 | 14 of 17 |
| Hard link, device number | All | None | All | None |
| `user.*` attributes, file capability, ACL, default ACL | All | None | All | None |
| `trusted.*` attribute | 1 of 1 | 0 of 1 | **0 of 1** | 0 of 1 |

"Rights of the agent" is a backup as an ordinary user with only `CAP_DAC_READ_SEARCH`. Every restore ran as root.

- kopia ended with 0 each time, counted 0 failures and named nothing that it left out. Its help has no option for attributes, ACLs or hard links. A closed [change](https://github.com/kopia/kopia/pull/3643) would have added attributes.
- **Not covered:** a repository at a storage service, other file systems than ext4, SELinux labels, sparse files, Windows, macOS, a restore without root, larger sets, other versions. The result says what these two versions did with this set, and nothing about kopia in general or later.
- What restic loses when Ark's restricted service **restores** is a different question, [below](#open-conflicts).

**Not both.** Every recovery, attack and upgrade test would run twice, and users would have to choose between formats without a reason they could judge.

Open kopia again if it keeps all metadata of the spike and restic stops being maintained. `rustic`, which reads the same repositories, is the shorter way out in the second case.

## How restic is used

| Topic | Rule |
| --- | --- |
| Start | Argument list, never a shell. Password and access keys through a file descriptor or the environment of that process, never as arguments. The environment starts empty, and `TMPDIR` is the staging directory, because restic writes packs there |
| Isolation | An own user and file system view, and no network except the [proxy of this process](../security/threat-model.md#allowed-origins), which allows one storage. Where the system cannot do that, the job does not start |
| One place for each process | restic has the credentials of one storage and nothing else. A dump or a PBS client runs beside it and writes into a pipe. **`restic copy` holds two places in one process and stays off.** To bring recovery points into another repository, a worker restores with the reader of the old one into staging, and a second process with bounded access backs it up into the new one. That is a new snapshot. Ark keeps the old ID, source and time of receipt with it, and [compares both](../security/threat-model.md#1-compromised-agents) |
| Time | Ark ends restic itself after its own limit. In the replays restic was still trying when it was ended after 8 seconds (writer disabled, proxy gone) and 20 seconds (credential at its end) |
| Version | Pinned. The checksum is checked when the package is built and before every start. Never from `PATH`, never `self-update` |
| Success | Exit code 0 **and** the snapshot found in the repository. Exit code 3 of a backup is **partial**: some files could not be read |
| Deleting | **Off until its [gates](../security/threat-model.md#14-retention-policy-abuse) have passed.** One [deletion check](../security/threat-model.md#14-retention-policy-abuse) decides for every way to delete. restic gets exactly the full snapshot IDs that passed it: `forget <id> …`. Never `--keep-*` or an age, because those rules [can be tricked with forged times](https://restic.readthedocs.io/en/stable/060_forget.html#security-considerations-in-append-only-mode) and choose again at the last moment |
| Prune | **Off until its gates have passed**, above all the false index. Only a worker with the maintenance identity, as a step of the same [plan](../security/threat-model.md#14-retention-policy-abuse) as `forget`. Before it: writers ended, no unknown index, no overwritten object, a way back that was tried. After it: a new inventory and `check --read-data` over everything, every time. When the worker is lost, the repository stays reserved until restic has really ended and the state was looked at |
| Browse, download, restore on a worker | Reader identity and `--no-lock`. Never beside `forget` or `prune`: without a lock restic does not notice them, and a restore failed in the test |
| Restore | Always into the empty staging directory of the job, always with `--overwrite never`, because restic overwrites by default. Ark checks the result and copies it to the target, also when replacing was confirmed |
| Verification | On a worker with the reader identity. In the spike `check` found a missing object and not a changed byte. **Only a complete `check --read-data` makes data "verified".** A restore, also a complete one, never does. A complete comparison of one recovery point makes it "restore tested", which is a separate state. A restore of single files gives neither. Both work with the reader identity and `--no-lock` (replay) |
| Object size | 16 MiB by default. Larger packs mean fewer lock requests. To be measured in Phase 2 |

### One repository for each machine

Whoever has the password of a restic repository can read all of it, and restic cannot take a leaked key back. So a machine gets its own repository, usually a prefix in a bucket of its organization. The access of a machine is [limited to this prefix](../security/threat-model.md#1-compromised-agents) and can be ended without touching the others. The exclusive lock then blocks one machine during a prune, not all of them. The price is that equal files on two machines are stored twice.

Sharing one repository inside a project is possible as a choice that a named person accepts. It is then one disclosure domain: Ark lists the machines before it allows this, and after one of them is compromised all of them need a new repository.

### A second password for recovery

restic allows several passwords for one repository. Ark uses two: one for daily work, and the **recovery password of the organization**.

**There is one recovery kit for each organization, not one for each repository.** It has two parts:

1. The recovery password. It opens every repository of the organization.
2. The [inventory](../security/threat-model.md#20-loss-of-keys-or-of-ark-itself), without secrets, with one entry for each repository: address, ID, restic version, a copy of `config` and `keys/`, and what else is needed:
   - which generation of the recovery password fits which **key file**. A password opens only its own ([restic](https://restic.readthedocs.io/en/stable/070_encryption.html#managing-repository-keys))
   - the storage account and who can sign in to it, and the provider's encryption key if there is one
   - keys of the source with their custodians, such as LUKS or etcd encryption
   - where the checkpoint with the object versions is

With a kit for each repository, someone would have to store a new secret for each new machine before its first backup. The price of one password is its weight: whoever has it and access to the storage reads all backups of the organization, and after a leak every machine needs a new repository.

- **The first recovery password is a bootstrap:** made by the server from 256 random bits, possible once and only while the organization has no repository, delivered to one named custodian who types it again and accepts the duty from their own account. It is generation 1, and no later generation can be made as a bootstrap. No repository exists before that. A password made elsewhere is not accepted, because its form does not show whether it is random.
- Every later delivery, and every new generation, needs the [normal approval](../security/threat-model.md#20-loss-of-keys-or-of-ark-itself). Until [approvals](../security/threat-model.md#g2-approvals-contacts-and-grants) exist, there is no way to do it.
- **Accepted and proven** are two states. The first repository needs "accepted". "Proven" belongs to **each repository**, comes only from a restore of this repository with the kit alone, and ends with a new generation, storage, account, format or source key. The word is said about the whole organization, and only when **every** repository with data was restored this way, also retired ones and those that already use another generation. A count for one generation always names the generation.
- The worker creates the repository and adds both passwords. Ark makes the daily one, also from 256 random bits. An agent never gets the recovery password, but it can read the key files of its repository and try to guess it.
- Whoever has one password can add another. So Ark records the key files that it made and reports any other before each maintenance.

## Append-only and Object Lock

| Level | What it needs | What it stops |
| --- | --- | --- |
| A machine cannot delete, and sees only its repository | An access of its own for one prefix, with an end that the provider enforces and `DeleteObject` only on `locks/*`, or the gateway | A compromised machine removes backups or reads those of others |
| Overwritten data comes back | Versioning, and a list of the good versions. `PutObject` also overwrites. Amazon S3 can [demand conditional writes](https://docs.aws.amazon.com/AmazonS3/latest/userguide/conditional-writes-enforce.html) against that. restic 0.20.0 asks its S3 library for [no condition](https://github.com/restic/restic/blob/v0.20.0/internal/backend/s3/s3.go#L294-L305). That is read in the source, no request was recorded. rest-server refused overwriting (replay) | The same, by overwriting |
| Immutable until a date | Object Lock in compliance mode, and evidence for every version that a recovery point needs | Also a stolen maintenance identity, a stolen storage account, and Ark itself |

Rules for a repository with Object Lock:

1. **The bucket needs versioning and a default retention.** restic does not send a retention. This is needed and proves nothing about a recovery point. In Phase 1 Ark [refuses a bucket with a default retention](../security/threat-model.md#a7-registering-a-storage), because its lock hides what a credential may do. [G9](../security/threat-model.md#g9-immutability) has to solve that first.
2. **Every identity is denied `s3:DeleteObjectVersion` and `s3:BypassGovernanceRetention` with an explicit `Deny`.** Prune needs neither. Leaving the rights out is not enough: on the tested MinIO an identity with only `DeleteObject` [deleted a version](spikes/0002-engine-spike.md#replay) in a bucket without locks. In the bucket with locks, the **lock** refused an identity without the deny, and the **policy** refused one with it, so the answer there does not show which of the two is missing. So Ark tests the refusal on a version that it has just made and that is known to have no lock. Where that is not possible, it [refuses the storage](../security/threat-model.md#a7-registering-a-storage).
3. **Ark extends the version it recorded, never "the current one".**
   - After each backup and each prune, a worker makes an [inventory](../security/threat-model.md#when-ark-may-say-immutable): the version ID of every object except those below `locks/`, as a numbered and complete generation.
   - A version seen for the first time is read and compared with its name before it is recorded, because it may already be a false one.
   - restic [writes a file once and names it after the SHA-256 of its contents](https://github.com/restic/restic/blob/v0.20.0/doc/design.rst), except `config`. So Ark can read a second version of an object and decide. The same contents are harmless. Other contents mean that someone has overwritten it: Ark raises an alert, stops prune, and goes on extending the recorded version.
   - Order of maintenance: [plan](../security/threat-model.md#14-retention-policy-abuse), reserve the repository for the whole plan, end the writers, inventory, tried way back, `forget`, `prune`, new inventory, read all data, extend the locks and read them back, **then** publish outside Ark, let the writers in, give the reservation back. Extending is `PutObjectRetention` with the version ID. **The set of the old inventory stays locked and complete until the new one is published and read back,** so at each moment there is one set that can be recovered. After that the old versions keep their date and end.
4. **Extension comes well before the end.** Proposed: a lock of 30 days, extended when less than 20 are left, with an alert below 10. When it fails, the old date stays and the claim ends with it.
5. **A lifecycle rule** removes old delete markers and versions that are not current, at the earliest 30 days *(proposed)* after they stopped being current. Without a rule the bucket grows for ever. With a shorter one it removes the good version of an overwritten object. A locked version [is safe from the rule](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock-managing.html). In a bucket without Object Lock the 30 days are all the time there is to bring it back. Ark reads the rule and warns when it is missing or shorter.
6. **"Immutable" needs evidence for every version.** The word belongs to a recovery point, not to a repository, and always has a date. Ark has read version ID, mode and end date of **every** object of one complete inventory, which began after the recovery point was received and after the last prune, and whose list was published outside Ark and read back. The date is the earliest among them. From the start of a prune until the next such inventory there is no claim. One object that is missing, unread, unlocked or in governance mode ends the claim. A sample is shown as a sample, and a test object that could not be deleted as a test. Neither leads to the word. Full rules: [threat model](../security/threat-model.md#when-ark-may-say-immutable).
7. **Recovery** copies the recorded versions into a new bucket, without `locks/`, then reads all data. This ran in the [replay](spikes/0002-engine-spike.md#replay) on MinIO with a small repository, with an overwritten pack and after every current object had been deleted. The list came from the same run, not from a checkpoint. The list comes from the [checkpoint outside Ark](../security/threat-model.md#6-backup-tampering). Without it, the newest version before a time T is the second choice, and it can contain overwritten objects. Ark never repairs in place, because the attacker's objects are locked too.

**What this costs.** 1 TiB in packs of 16 MiB is about 65,500 objects, so about 131,000 requests for each extension: one to extend and one to read back. Larger packs reduce it. Between two extensions Ark lists all versions and reads the locks of new objects only, because on Amazon S3 nobody can [shorten a retention period](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html#object-lock-retention-modes) in compliance mode. Another provider has to show that in its tests first.

### What providers offer

| Service | Object Lock | Source |
| --- | --- | --- |
| MinIO (Chainguard build, `RELEASE.2026-12-21T00-09-29Z`) | Prune, refused deletion, and recovery from recorded versions after an overwrite and a deletion of every current object ran. Not run: the end of a lock, the lifecycle rule, a missed extension | Spike and replay |
| VersityGW 1.12.0 | Prune and a refused deletion ran once. Not replayed | Spike |
| Amazon S3, Backblaze B2 | Offered, with default retention and compliance mode | [AWS](https://docs.aws.amazon.com/AmazonS3/latest/userguide/object-lock.html), [Backblaze](https://www.backblaze.com/docs/cloud-storage-object-lock). Not tested |
| Cloudflare R2 | **No** S3 Object Lock and no versioning. It has [bucket locks](https://developers.cloudflare.com/r2/buckets/bucket-locks/) that block deleting and overwriting by prefix. This needs its own design, because `locks/` must stay free and prune would be refused for young objects | [R2 S3 API](https://developers.cloudflare.com/r2/api/s3/api/). Not tested |
| Garage | **No** Object Lock and no versioning | [Garage](https://garagehq.deuxfleurs.fr/documentation/reference-manual/s3-compatibility/). Not tested |
| Parcel | **No**, answers `501 NotImplemented` | Parcel's source |
| Wasabi, Ceph RGW | Not checked | – |

**No provider may show "immutable" today.** This table says what ran. The word needs the [whole list of tests](../security/threat-model.md#when-ark-may-say-immutable) for restic with that provider. The end of a lock, the lifecycle rule, a missed extension and a crash before a new inventory is published have not run anywhere.

The MinIO project itself is archived. Ark keeps compatibility and does not recommend it for new installations. **Planned:** Ark's integration tests run against VersityGW. Parcel does this today, with [version 1.11.0](https://github.com/LunarLabsLLC/Parcel/blob/8b12852a3ac5/deploy/compose/docker-compose.test.yml). Ark has no such test yet. Its one run by hand used 1.12.0.

### Disks: the gateway

For a disk on the Ark server, agents need a way to write that cannot delete. The same way serves S3 storages whose provider cannot [limit a machine](../security/threat-model.md#1-compromised-agents). restic's own answer is rest-server with `--append-only`. In the replay version 0.15.0 refused, on a local disk and over plain HTTP: deleting and overwriting a pack, the repository of another user, and a pack whose name does not fit its contents. It is also a Go package (BSD-2-Clause), so `ark-server` includes it and puts its own authentication by agent certificate in front. The gateway sees only encrypted objects. Maintenance works directly on the directory or bucket. What ran was rest-server on a disk. The part with certificates and the one in front of S3 are work of Phase 2, under [G3](../security/threat-model.md#g3-agents-and-their-access). #9 only registers S3 storages and builds no gateway.

## Beside the engine

### Proxmox

| Tool | Place |
| --- | --- |
| PVE `vzdump` to PBS | Makes the backups of virtual machines and containers. Ark starts them through the PVE API, always with `remove=0`, and reads the inventory from PBS. Off until `remove=0` and the ordinary backup have both passed their test for this version |
| PBS API | Inventory and tasks. Everything else only after [its gate](../security/threat-model.md#g11-proxmox-beyond-metadata): verification, downloads of data that is not encrypted, pull sync without `remove-vanished`, and deleting **one** snapshot that a person has chosen by its ID and that passed the [deletion check](../security/threat-model.md#14-retention-policy-abuse). No batch, and never by retention |
| PBS prune jobs, `remove-vanished`, push sync, remotes | **Shown, not managed.** PBS decides at run time what goes, so holds, minimum and approvals of Ark do not apply |
| `proxmox-backup-client` | Restore and download of encrypted backups, as a process in a worker, never `mount` or `map` |
| Copy to another place | A worker restores to a pipe or directory, and restic stores that as a new recovery point. The PBS datastore is not touched |

Calls, rights and tests: [Proxmox integration](../integrations/proxmox.md). The client is licensed AGPL-3.0-or-later. Ark starts it as a separate program and does not link it. Whether Ark also **ships** it is a question for the owner, see below.

### Databases

The dump runs in its own process with access to the database only, and writes into a pipe. restic reads the pipe with `--stdin-from-command` and a small helper that also passes on how the dump ended. So a dump that fails or is killed should leave no recovery point, and restic never has the password of the database. In the [replay](spikes/0002-engine-spike.md#replay) that was so for one failing and one killed stand-in. No database ran.

| Database | Snapshot stored by restic | Continuous archiving, own repository |
| --- | --- | --- |
| PostgreSQL | `pg_dump`, `pg_dumpall --globals-only` | pgBackRest (MIT) or WAL-G (Apache-2.0) |
| MariaDB, MySQL | `mariadb-dump`, `mysqldump`, or the physical tool of the vendor | Binary log |
| MongoDB | `mongodump` with the oplog, on a replica set | Oplog |
| Redis, Valkey, DragonflyDB | A snapshot file made by the server | – |
| SQLite | The online backup of SQLite | – |

These tools are candidates. None ran in the spike. Phase 4 tests each with a real server and decides between pgBackRest and WAL-G. A tool with its own repository does not write into a restic repository: Ark configures it, watches it, and shows its recovery points beside the others.

### Kubernetes

Velero's [file system backup](https://github.com/velero-io/velero/blob/main/site/content/docs/main/file-system-backup.md) stores volume data with kopia in its own repositories. Whether Ark controls Velero, or copies CSI snapshots with restic, is decided by an ADR in Phase 4. The metadata loss found here counts in that decision.

## Rejected

| Option | Reason |
| --- | --- |
| kopia as the engine | Loses Linux metadata silently, see above |
| Both engines | Twice the tests, and a choice users cannot judge |
| `rustic` / `rustic_core` | Reads restic repositories and promises lock-free work, but the README of `rustic_core` says early development. Not tested. A way out, not a base |
| BorgBackup | Its stable version stores on a disk or over SSH, and version 2 is a beta. Not tested |
| Writing into PBS from Ark | A second engine, and PBS is made for its own clients |
| An own format | No reason that would justify it |

## Answers to the threat model

The [threat model](../security/threat-model.md#what-adr-0002-decides) left these to the spike:

| Question | Answer |
| --- | --- |
| Can agents be kept from deleting, and from each other? | **Not shown yet.** Observed in the [replay](spikes/0002-replay/results/writers.md) on MinIO: machine A, with a permanent policy for its prefix, could not list, read, write or open the intact repository of B, and could not delete its own pack. The other direction has no valid run, because A's `config` was already overwritten when B's temporary credential was tried against it. After a credential was disabled or at its end, the number of objects was the same. rest-server on a disk refused deleting, overwriting and the repository of another user. Overwriting on S3 stays possible and needs versioning and recorded versions to be undone. Isolation in both directions and a proven cutoff are tests of [G3](../security/threat-model.md#g3-agents-and-their-access), for each real provider |
| Does Object Lock work with prune? | It did on MinIO and VersityGW, in runs by hand. The end of a lock and the lifecycle rule were not tested, so every provider stays a gate. Whether prune is safe with a false index was not tested either, so prune stays off |
| Can Ark calculate retention itself? | Yes, `forget <id>` |
| Process or library? | Process. So a network block and a proxy for its connections are required |
| Secrets out of the process list? | `--password-file /dev/fd/3` worked in a run by hand. Access keys go through the environment of the process |
| Overwriting on restore? | restic does it by default. Ark always sets the option and restores into a staging directory |

## Consequences

- Ark must build and test the record of versions, lock extension and recovery of an older state. Until the whole list has passed for a provider, no recovery point stored there is shown as immutable.
- The record of versions is one row for each object, about 65,500 for each TiB, and a copy of it in the checkpoint.
- Someone with the recovery kit, a way into the storage account, the keys of the source and the restic program can restore without Ark. For locked storages the checkpoint is needed too. A recovery test for each release is planned and does not exist yet.
- **Repositories only grow until prune has passed its gates.** The interface shows what retention would remove, and the installation guide says how much space to plan.
- Backups stop for the time of a prune, because the writers are ended. **How long is not known,** with direct access and with the gateway. The end of an access only stops new requests. A prune also waits for evidence that everything admitted before has ended ([G7](../security/threat-model.md#g7-deletion)).
- An interrupted first backup sends data again. In the spike everything was sent twice after a stop at 7 seconds. For large machines Phase 2 must measure how much is lost after a longer run.
- restic has no version 1.0. Ark pins it, and an upgrade needs passed recovery tests with old repositories.

## Open conflicts

Three points have a price that the owner weighed before accepting this record. [Review 2](../design/reviews/astra-threat-model-review-2.md#adr-0002-open-conflicts) recommended an answer to each. The owner accepted these answers on 2026-12-29.

**1. Metadata: keep the extraction without rights**

- Every program that reads backup data runs [without capabilities](../security/threat-model.md#12-unsafe-archive-extraction). As an ordinary user, restic 0.20.0 then loses owner, group, file capabilities and `trusted.*` attributes **and ends with exit code 0** ([measured](spikes/0002-engine-spike.md#11-restic-without-rights), and on purpose in the [source](https://github.com/restic/restic/blob/v0.20.0/internal/fs/node.go)).
- **Decided, as an experiment for #12:**
  1. restic extracts one snapshot, named by its full ID, without rights, and ends.
  2. Ark reads the metadata of the **same** snapshot with `restic cat tree` and checks every path and link.
  3. A separate small program with only the rights for owners and attributes copies to the target, checks each path again at that moment, and sets only allowed kinds of metadata.
  4. Ark compares the target with the snapshot. Whatever was left out is named, and the restore is **partial**.
- **The capture has a limit too.** The spike made its backup as root. [Measured since](spikes/0002-replay/results/engines.md): an ordinary user with `CAP_DAC_READ_SEARCH` captured everything of the test set except the `trusted.*` attribute. The run with `backup -q` printed no message about it, and the run without `-q` ended with 0 and named nothing either. [Linux shows them only with `CAP_SYS_ADMIN`](https://man7.org/linux/man-pages/man7/xattr.7.html).
- **Decided:** state this as a limit of file backups. Do not give `CAP_SYS_ADMIN` to restic. A separate narrow way to read them can come when someone needs it.
- Until the experiment has passed, Ark does not say "restores everything" and does not promise bare-metal recovery.

**2. Isolation under Compose: a separate worker, on a condition**

- Without isolation no job may start, and Docker's default profile [refuses new namespaces](https://docs.docker.com/engine/security/seccomp/).
- **Decided:** the worker is a container of its own with a restricted seccomp profile. The container of the control plane keeps the default. The smallest Compose installation then has two Ark containers.
- **The condition:** the profile is pinned and tested with the real job, its proxy, its child processes and the refused ways. **Until then Ark offers the worker only as a system package,** where a systemd unit isolates it.
- **State of the evidence.** With the default profile of a named version plus the calls for namespaces and mounts, an ordinary user without capabilities could build the isolation in a container and run restic in it. In a systemd unit restic made a small backup and a full check through one test proxy. The ways around it that were tried failed: by name, by address, with `NO_PROXY`, by another name and over UDP. **Not tried:** the proxy inside the container, a host with AppArmor, Podman and Kubernetes. So this is a first result and no profile to ship.

**3. Proxmox: the smaller scope**

- [Section 7](../product/brief.md#7-proxmox-ve-and-proxmox-backup-server) of the brief asks for more than one deletion check can protect.
- **Decided:** Ark **manages** tested verification, tested pull sync with a named owner and without removal, garbage collection on a dedicated PBS, protection, and the deletion of one snapshot at a time that a person has chosen. Each of these only after its [gate](../security/threat-model.md#g11-proxmox-beyond-metadata). It **shows** prune jobs, push sync, sync with `remove-vanished` and remotes, where the token may see them.
- **Deferred from section 7,** and to be written into the roadmap in place of "everything else":

| Deferred | Why |
| --- | --- |
| Managing PBS prune policies and prune jobs | They choose at run time and know no holds, minimum or approval |
| Sync jobs with `remove-vanished`, push sync | The first passes deletions on, the second writes and can delete at another PBS |
| Creating or changing remotes and S3 endpoints | The PBS connects by itself, where Ark's address check does not reach |
| Deleting whole groups or namespaces | Not a list of checked snapshots |
| Changing PVE backup jobs and schedules | Needs `Sys.Modify` on `/`. Ark plans its own "back up now" |
| Export of a whole snapshot as one file or `.vma` | [No call exists](../integrations/proxmox.md#not-supported). Single disks and archives can be downloaded |
| Restore on another node or cluster, file restore from VM disks, start of a restored guest, live restore | Not tested, the sandbox has no KVM |
| Restore of privileged containers | Needs `Sys.Modify` on `/` |
| The shared profile, and moving credentials for an organization | Off until tested with two organizations |

- **Look at it again** when PBS can enforce a deletion for each single object, and can limit on its own side where it connects.

## Decided by the owner

Accepted on 2026-12-29:

1. The choice of restic, and with it the format of all future backups.
2. `proxmox-backup-client` is under the AGPL. It is not included in the normal image. Ark offers a separate worker image with the unmodified Debian package, its license and a link to its source.
3. The three [open conflicts](#open-conflicts), as decided above: extraction without rights and the stated limit, the separate worker under its condition, and the list of what is deferred for Proxmox.
4. The [remaining risks](../security/threat-model.md#threats) of the threat model are known and stay tracked there, above all that the operator is trusted, and that repositories only grow until prune is proven.
