# Proxmox integration

This page says which Proxmox Backup Server (PBS) and Proxmox VE (PVE) calls Ark uses, which rights each one needs, which restore and download paths exist, and which do not. It is the result of issue #4 and the input for issue #13. Nothing here is implemented yet.

- Last updated: 2026-12-29, revision 5 after [review 4](../design/reviews/astra-threat-model-review-4.md). New is only that reading metadata begins in Phase 3
- Tested versions: [compatibility matrix](proxmox-compatibility.md)
- Threats and key custody: [threat model](../security/threat-model.md)
- **Everything except reading metadata is off,** until [gate G11](../security/threat-model.md#g11-proxmox-beyond-metadata) is open for exactly this operation, this version of PBS and PVE, and this release of Ark. Reading metadata begins in Phase 3. Before that Ark contains no Proxmox code at all

## How to read the evidence

| Mark | Meaning |
| --- | --- |
| **V** | Done on a real system on 2026-12-29: PBS 4.2.16-3 and PVE 9.3.1, single node, installed from the official `pbs-no-subscription` and `pve-no-subscription` repositories |
| **D** | Taken from the official documentation or API viewer only. Not run |

Limits of the **V** runs: both products ran in privileged Debian 13 containers inside a disposable sandbox, not in nested VMs, because the sandbox has no `/dev/kvm`. Data was small (at most 64 MiB for each disk), the guests were stopped, and there was no cluster. So a **V** says what these two versions answered in this setup, and nothing about performance, clusters or the recovery of a real workload. The compatibility matrix stays "untested".

- **V for a set of rights means "enough for this test",** not "the smallest set". The tokens often had more rights than the operation needed, and only a few were removed one at a time. Where the API viewer names the requirement, the table links to it.
- **V for a refusal means "refused for this token".** It does not show which other role would be allowed.

### What the V runs cannot show

**The V runs cannot be repeated from this page,** and none was repeated for revisions 3 to 5. The record has the versions of both products, the calls, the roles and what was seen. It does not have:

- the version of `proxmox-backup-client` and of the SeaweedFS server
- the exact ACL entries of each token, in the order in which they were made
- how the guests, archives and disks were made
- all request parameters, the last state of each task, and complete checksums

So a **V** is research: a reason to write a test and never the result of one. That includes the recovery with a master key, the rights in PVE, the cache and everything about S3. **No V opens a switch.** [What a test needs](proxmox-compatibility.md#what-a-test-needs) says how #13 records it. Failures are kept there like successes.

## Rules

1. Ark uses the official API and `proxmox-backup-client`. It never reads or writes chunks, indexes or files inside a datastore.
2. A new connection reads **metadata only**: versions, lists, states, sizes and tasks. Each privileged mode is a separate token with its own switch that an administrator adds on purpose. One token is never used for two modes. **Reading the contents of a backup is a privileged mode,** also a file list or an encrypted blob.
3. Ark never asks for `root@pam`, a password, or a role that contains `Permissions.Modify`, `Sys.Modify` on `/`, `Datastore.Allocate` on PBS or `Sys.PowerManagement`.
4. A restore creates a new guest. Overwriting is a different action with its own permission and confirmation.
5. Ark never sends a request to a bucket that PBS uses, not even a listing.
6. **A privileged operation is off until its own test has passed for exactly this version** of PBS or PVE, with this release of Ark. Where both products take part, the test is for this pair. In the shared profile it also needs the tests of that profile. That holds for **V** and **D** alike, for an unknown newer version, and after each upgrade of the product. **No administrator can skip it.** A test of a similar operation does not count: an ordinary "back up now" says nothing about `remove=0`.
7. Nothing in Ark lets another product delete by its own rules. Ark deletes in PBS only **one snapshot that a person has chosen**, after the [deletion check](../security/threat-model.md#14-retention-policy-abuse). Retention of Ark never deletes there, and there is no deletion of several at once. Ark deletes nothing in PVE.

## Connecting

| | PBS | PVE |
| --- | --- | --- |
| Address | `https://host:8007/api2/json` | `https://host:8006/api2/json` |
| Header **V** | `Authorization: PBSAPIToken=user@realm!name:secret` | `Authorization: PVEAPIToken=user@realm!name=secret` |
| Reference | [API tokens][pbs-tokens] | [PVE API wiki][pve-api] |
| Token rights | Intersection of the token's ACL and its user's ACL | The same with privilege separation, which Ark requires |
| Custom roles | No, built-in roles only ([access roles][pbs-roles]) | Yes ([roles][pve-perm]) |
| Expiry | `expire` on the token. An expired token gets `401` **V** | `expire` on the token **D** |

- **Both the user and the token need the ACL entry.** A token with an entry whose user has none sees an empty list or `403` **V**. The setup guide must create both.
- **PBS ACL updates add roles, they do not replace them.** Giving a token `DatastoreBackup` after `DatastorePowerUser` leaves both, so it can still prune **V**. Lowering rights needs `acl update … --delete`. Ark reads `GET /access/permissions` after connecting and every day, and shows the rights that are really in force.
- **Rights are inherited.** An entry applies to everything below its path unless someone turns off `propagate`, and a deeper entry replaces it ([inheritance][pbs-inherit]). Ark therefore judges the effective rights, not the entries.
- **Ark sees only its token, not the user behind it.** A user can give more rights to their own tokens, up to their own. The setup guide creates a user only for Ark, without a password, with the same entries as the token.
- **Someone who administers the PBS or PVE confirms the user's entries,** separately from Ark: they print them on that system and enter what they saw, with name and time. Ark compares this with the token. Without the confirmation there are no privileged modes and no shared profile. It has to be given again when the user or the rights of the token change.
- **Version and effective rights are read again right before each privileged operation,** in the job itself. More or fewer rights than recorded end the job before the first change. A version without a passed test ends it too and switches the mode off, and what the last connection test saw does not count.
- **One server is one record in Ark,** with all of its names and addresses and with the fingerprint, and it is either dedicated or shared for everyone. Every connection to it, of whichever project, namespace or organization, points to this record, and [reservations](#pbs-1) are made on it. Otherwise two organizations could add the same PBS under two names, each as "dedicated".
- Certificates are usually self-signed. Ark shows the SHA-256 fingerprint for confirmation and pins it. There is no "skip verification" switch.
- `GET /version` works with any valid token on both products **V**. Ark uses it for the connection test and the compatibility check.

## Read-only mode

### PBS

There are two profiles. The administrator chooses one when connecting, and Ark checks that the token fits.

| | Dedicated | Shared |
| --- | --- | --- |
| For | A PBS that belongs to **one** organization | A PBS with data of more than one organization |
| Scope | Whole datastores and data about the server | One namespace and what is below it |
| Too many rights | A warning, and refusal of the rights in rule 3 | **The connection is refused** |

#### Dedicated profile

Give each entry to the user and to the token.

| Path | Role | What it opens | Evidence |
| --- | --- | --- | --- |
| `/datastore`, or `/datastore/{store}` | `DatastoreAudit` | Datastores, namespaces, groups, snapshots, usage, GC state, prune and verification jobs | V |
| `/system/tasks` | `Audit` | Task history of **all** users. Without it the list is empty and gives no error | V |
| `/remote` | `RemoteAudit` | Remotes and sync jobs. Without it both lists are empty and give no error. Passwords are not returned | V |
| `/system/status` | `Audit` | Optional: load, memory and versions of the host | V |
| `/system/s3-endpoint` | `Audit` | Endpoint, region and access key ID of S3 backends. Needed to [reserve their buckets](#pbs-datastores-on-s3). The secret is not returned | V |

#### Shared profile

One user for each organization. It has one token for metadata, and one more for each privileged mode that is switched on.

| Path | Role | What it opens | Evidence |
| --- | --- | --- | --- |
| `/datastore/{store}/{ns}` | `DatastoreAudit` | Namespaces, groups and snapshots in and below this namespace | D. In the test a token with `DatastoreReader` on one namespace listed it and got `403` for a namespace beside it and for the root namespace |

- **Namespaces of two organizations never contain each other,** and nobody gets the root namespace. Ark compares them part by part, so `a/b` does not contain `a/bc`. The database refuses a second connection to the same server whose namespace is above, below or equal.
- **The operator states the buckets of this PBS** before the connection can be saved, or states that it has none. Ark cannot read `GET /config/s3` here, because that needs a right on `/system`. Without the statement the connection is refused, and Ark does **not** look at any bucket to find out.
- **No right on a whole datastore, on `/system`, `/remote` or `/access`.** They show or change data of everyone: the task list shows the work of [other users][pbs-tasks], and garbage collection needs [rights on the datastore][pbs-gc].
- So these are missing, and the interface says "not available on a shared server": tasks of others, usage and GC of the datastore, prune, verification and sync jobs, remotes, S3 endpoints, load of the host. Tasks that Ark's own token has started are visible.
- When the effective rights reach outside the namespace, also later, Ark stops the connection and says which right is too much.
- Ark adds the namespace to each request itself and refuses any other. It does not rely on the `403`.
- Privileged modes that can exist here, each with its own token and its own test in this profile: read contents, verify now, protect, and delete one chosen snapshot, each inside the namespace only. Garbage collection, verification jobs and pull sync act on more than one namespace or need rights outside it, so they never exist here.
- **This profile is off.** Not tested yet: namespaces below the own one, data about the whole server, and rights that change between listing and execution, with two organizations. It also stays off for a single connection whenever its scope cannot be established.

The dedicated set was refused, as it should be, for `catalog`, `download`, `pxar-file-download`, starting verification, GC, prune and sync jobs, deleting snapshots, changing protection and `s3-refresh` **V**.

| Inventory | Call ([API viewer][pbs-api]) | Evidence |
| --- | --- | --- |
| Datastores | `GET /admin/datastore`, with `backend-type` `filesystem` or `s3` | V |
| Capacity | `GET /admin/datastore/{store}/status?verbose=true`, `GET /status/datastore-usage` | V |
| Namespaces | `GET /admin/datastore/{store}/namespace` | V |
| Groups | `GET /admin/datastore/{store}/groups?ns=` | V |
| Snapshots | `GET /admin/datastore/{store}/snapshots?ns=&backup-type=&backup-id=` with time, size, owner, files, `protected`, `verification.state` and key `fingerprint` | V |
| Encryption of each file | `crypt-mode` in the snapshot's files: `none`, `encrypt` or `sign-only` | V |
| Notes, protection | `GET /admin/datastore/{store}/notes`, `…/protected` | V |
| Garbage collection | `GET /admin/gc`, `GET /admin/datastore/{store}/gc` | V |
| Prune and verification jobs with last result | `GET /admin/prune`, `GET /admin/verify`, `GET /config/prune`, `GET /config/verify` | V |
| Sync jobs, remotes | `GET /admin/sync`, `GET /config/sync`, `GET /config/remote` | V |
| Tasks | `GET /nodes/localhost/tasks`, `…/{upid}/status`, `…/{upid}/log` | V |

### PVE

**A PVE cluster belongs to one organization.** The rights below are for the [whole cluster][pve-perm] and show every guest, node and storage. There is no shared profile. Organizations that share a cluster can only use the shared profile of its PBS.

A custom role on `/`, given to the user and to the token:

```text
ArkRead = Sys.Audit VM.Audit Datastore.Audit Pool.Audit
```

It was refused for backup, restore, file restore, reading a backup's configuration and deleting **V**. The built-in `PVEAuditor` role also works but opens more than Ark needs **D**.

| Inventory | Call ([API viewer][pve-api-viewer]) | Evidence |
| --- | --- | --- |
| Cluster and quorum | `GET /cluster/status`, `GET /cluster/ha/status/current` | V |
| Guests | `GET /cluster/resources?type=vm`, with `uid` since PVE 9.3 | V |
| Guest configuration | `GET /nodes/{node}/qemu/{vmid}/config`, `…/lxc/{vmid}/config` | V for QEMU |
| Nodes, storage | `GET /nodes`, `GET /nodes/{node}/status`, `GET /nodes/{node}/storage` | V |
| Which storages are PBS | `GET /storage`, with server, datastore, fingerprint and PBS user name. `GET /storage/{id}` needs `Datastore.Allocate` and is refused | V |
| Backup jobs | `GET /cluster/backup` | V |
| Guests without a job | `GET /cluster/backup-info/not-backed-up` | V |
| Tasks | `GET /cluster/tasks`, `GET /nodes/{node}/tasks` | V |

**PVE hides backups from a read-only token without an error.** `GET /nodes/{node}/storage/{storage}/content?content=backup` answers `200` with an empty list unless the token has both `VM.Backup` on the guest and `Datastore.AllocateSpace` on the storage. With only one of the two it is still empty **V**. So:

- The read-only inventory of snapshots comes from PBS, never from PVE.
- The test used a PBS storage. Ark assumes the same for backups in file storages (`vzdump` files on a directory or NFS) until it is tested, so they have no read-only inventory. The interface must say "not visible with read-only access", not "no backups".

## Privileged modes

Each mode is a separate token with its own switch in Ark. Ark's own permission is checked first, then Proxmox checks the token. **All of them are off** until [G11](../security/threat-model.md#g11-proxmox-beyond-metadata) is open for the operation and the version.

### PBS

Every mode starts switched off, whatever its evidence. "Shared" says whether the mode can exist in the shared profile.

| Mode | Operations | Calls | Privilege, smallest built-in role | Shared | Evidence |
| --- | --- | --- | --- | --- | --- |
| Read contents | Browse, download, restore with the client | `catalog`, `pxar-file-download`, `download-decoded`, `GET /reader` | `Datastore.Read`: `DatastoreReader` | Yes | V |
| Verify | Verify now | `POST /admin/datastore/{store}/verify` | `Datastore.Verify`: `DatastoreReader` | Yes | V |
| Verification jobs | Create, change, start | `/config/verify`, `POST /admin/verify/{id}/run` | `Datastore.Verify`: `DatastoreReader` | No | V with `DatastoreAdmin` only |
| Protect | Protection, notes | `PUT …/protected`, `PUT …/notes` | `Datastore.Modify`: `DatastoreAdmin`, or `Datastore.Backup` as the owner | Yes | V, notes D |
| Collect garbage | GC and its schedule | `POST …/gc`, `PUT /config/datastore/{store}` | `Datastore.Modify` on the datastore: `DatastoreAdmin` | No | V |
| Delete | One snapshot that a person has chosen and that passed the [deletion check](../security/threat-model.md#14-retention-policy-abuse). Never by retention, never several | `DELETE …/snapshots` | `Datastore.Modify`, or `Datastore.Prune` as the owner: `DatastorePowerUser` | Yes | Direct deletion D. Refusals V, deletion through PVE V |
| Pull sync | Create and run jobs that copy **from** a remote, always with `sync-direction=pull`, a named `owner` and `remove-vanished=0` | [`/config/sync`][pbs-sync-api], `POST /admin/sync/{id}/run` | `Datastore.Backup` on the target and `Remote.Read` on the source. An owner other than the token itself also needs `Datastore.Modify` | No | D |

- **The token of a mode can often do more than its mode.** `DatastoreAdmin`, for "protect" and "collect garbage", can also delete. Ark therefore checks its own switch and right first, and a stolen token counts as able to delete.
- **A deletion has the PBS alone.** Ark reserves the **real server** for it, not the connection, the project, the namespace or the snapshot. Nothing else that Ark starts there runs beside it, not even garbage collection or a restore, whichever connection or organization it belongs to. That includes work that reaches this PBS **through PVE**: a backup or restore there reserves the PBS behind the storage too, and when Ark cannot tell which PBS that is, it does not start. The reservation stays when the answer is lost, until the task in PBS has ended and Ark has read the list of snapshots again. A refused token does not end it, because the accepted task goes on. Work that PBS or its administrator starts is outside this reservation.

**What Ark shows and does not manage**

| Operation | Why |
| --- | --- |
| Prune jobs, `prune` by a rule, deletion of whole groups and namespaces | PBS decides at run time what goes. Ark's holds, minimum and approvals do not apply there. Ark shows existing jobs with this notice. The tests ran a prune job **V** and a dry run **V** |
| `remove-vanished` | A deletion on the source becomes a deletion here. Ark warns about existing jobs that use it |
| Push sync | Not tested, and it needs [other rights][pbs-push]: `Remote.Audit` on the remote, `Remote.DatastoreBackup` on the remote datastore and namespace, and `Datastore.Audit` on the source, with `Datastore.Read` or `Datastore.Modify` when the job has another owner. What it writes belongs to the user in the remote's settings, so each job needs its own remote with its own user. Removing snapshots and groups there needs `Remote.DatastorePrune`, removing whole namespaces `Remote.DatastoreModify`, independent of the owner. All **D** |
| Remotes and S3 endpoints | [Creating a remote][pbs-remote-api] needs `Remote.Modify` on `/remote`, which `RemoteAdmin` has. Ark does not ask for it: the PBS itself connects to the address, so [Ark's protection against internal addresses](../security/threat-model.md#13-server-side-request-forgery) does not reach it |

- `DatastoreReader` contains `Datastore.Verify`, so the token for reading can also start verification tasks **V**. PBS has no role with `Datastore.Read` alone.
- The tested token with `DatastoreAdmin` could not create or delete datastores and could not create remotes **V**. The first needs `Datastore.Allocate`, the second `Remote.Modify` **D**. Neither shows that `Admin` is necessary. Ark asks for none of them.
- The tested token, without rights on `/access`, could not create tokens, renew the secret of another token or change ACLs **V**. A token with `Permissions.Modify` on `/access/users` [can manage tokens][pbs-token-api], and for the secret of another user's token it also needs that right on `/access/acl` **D**. A token does not count as its owning user **D**. Rule 3 forbids `Permissions.Modify`, so Ark does not rotate its own token. Rotation is: the administrator creates a new token, Ark tests it, then the old one is deleted.

### PVE

Three modes have a token of their own: **back up** ("back up now"), **restore** (new guest, overwrite) and **read contents** (browse, download, configuration of a backup). The rows for backup jobs, for deletion and for starting a guest are here to show what they would need. Ark offers none of the three. **Starting a restored guest is deferred** until it was tested on a host with KVM, so a restore ends with a guest that is off.

| Operation | Call | Privileges | Evidence |
| --- | --- | --- | --- |
| Back up now | `POST /nodes/{node}/vzdump`, always with `remove=0` | `VM.Backup` on `/vms/{vmid}`, `Datastore.AllocateSpace` on the storage. `bwlimit` also needs `Sys.Modify` on `/`. `script`, `tmpdir` and `dumpdir` are for `root@pam` only | V, `tmpdir`, `dumpdir` and `remove` D |
| Manage backup jobs | `/cluster/backup` | `Sys.Modify` on `/` | D |
| Restore as a new VM | [`POST /nodes/{node}/qemu`][pve-qemu] with `archive` | `VM.Allocate` on `/vms/{newid}`; `VM.Backup` on `/vms/{sourceid}`; `Datastore.AllocateSpace` on the backup storage and the target storage; `SDN.Use` on `/sdn/zones/localnetwork/{bridge}` for each network card | V, enough for the tested VM. Without `SDN.Use` the task failed after an accepted request |
| Restore as a new container | [`POST /nodes/{node}/lxc`][pve-lxc] with `restore=1` | `VM.Allocate`, `VM.Backup` and `Datastore.AllocateSpace` as above. A privileged container also needs `Sys.Modify` on `/` | V, for a container **without** a network card. Whether a bridge needs `SDN.Use` here was not tested, and the API viewer does not mention it. The setup guide includes it |
| Overwrite a guest | The same calls with `force=1` | [`VM.Backup` on the existing guest is enough instead of `VM.Allocate`][pve-qemu], with the storage and bridge as above | V for a VM. The token also had audit rights, `Datastore.AllocateSpace` on the target and the right to use the bridge |
| Delete a backup | [`DELETE …/storage/{storage}/content/{volume}`][pve-delete] | `VM.Backup` on the guest and `Datastore.AllocateSpace` on the storage, or `Datastore.Allocate` | V. Ark does not offer it and deletes in PBS |
| Browse and download files | `GET …/file-restore/list`, `…/file-restore/download` | `VM.Backup` on the source guest, `Datastore.AllocateSpace` on the backup storage | V for containers |
| Read a backup's configuration | `GET /nodes/{node}/vzdump/extractconfig` | The same | V |
| Start the restored guest | `POST …/status/start` | `VM.PowerMgmt` | D |

`Sys.Modify` on `/` is too broad for Ark. Ark shows PVE backup jobs but does not change them, does not send `bwlimit`, and does not restore privileged containers. It runs its own schedules through "back up now".

**`remove=0` is not optional.** Without it PVE [prunes older backups][pve-vzdump] by the rules of the storage, because `remove` is on by default. That would be a deletion that nobody in Ark has checked. An ordinary backup ran **V**, but `remove=0` itself is **D**. **So "back up now" stays off** until two tests have passed for this version: the backup itself, and one on a storage with prune rules that finds every older backup still there afterwards.

**One pair of PVE rights opens four actions.** A token with `VM.Backup` and `Datastore.AllocateSpace` started a backup, read every file in it, overwrote the existing VM with `force=1` (without `VM.Allocate`, with the additional rights in the table), and asked for the deletion of the backup **V**. PVE has no right that allows only one of these actions, so:

- Ark enforces the separation itself, and each PVE token with `VM.Backup` counts as able to destroy the guests it covers, also the ones for "back up" and "read contents".
- The account that PVE uses for its PBS storage must have `DatastoreBackup` only. Then PBS refuses the deletion: `missing Datastore.Modify|Datastore.Prune` **V**. With a pruning role the same call deleted the backup **V**. Both results belong together: the entry for `DatastorePowerUser` had to be removed, giving `DatastoreBackup` in addition changed nothing. Ark warns when it finds more. [Proxmox recommends the same][pbs-ransomware]: no delete rights for clients, pruning on the PBS.
- **With `DatastoreBackup` alone** that account can still remove the `protected` flag of its own snapshots **V**. Protection guards against mistakes, not against a stolen token.

## Restore and download paths

| What the user wants | Path | Not encrypted, or `sign-only` | Encrypted | Evidence |
| --- | --- | --- | --- | --- |
| Browse a container or host backup | PBS [`catalog`][pbs-catalog] | Yes | No, `400 … is encrypted` | V |
| One file | PBS [`pxar-file-download`][pbs-pxar] | Yes, the file itself | No | V |
| A directory | The same call | Yes, as `.zip`, or `.tar.zst` with `tar=1` | No | V |
| A VM disk as raw image | PBS [`download-decoded`][pbs-decoded] on `{drive}.img.fidx` | Yes, at the full virtual size | No | V for the size of a VM disk. For a disk image of a host backup the first 20 hexadecimal digits of the SHA-256 were equal. The full checksums were not compared, so equality is **not proven** |
| A container or host archive | `download-decoded` on `{name}.pxar.didx` | Yes, a `.pxar` file for the [`pxar` tool][pbs-pxar-tool] | No | V |
| Guest configuration | `download-decoded` on `qemu-server.conf.blob` or `pct.conf.blob` | Yes | No, use PVE `extractconfig` or the client | V for QEMU |
| Any of the above, encrypted | [`proxmox-backup-client restore`][pbs-restore] in an Ark worker, with the key | Yes | Yes: archive, single paths with `--pattern`, disk image to standard output | V |
| Files in a container backup, through PVE | PVE [`file-restore`][pve-file-restore] | Yes | Yes, when the PVE host has the key | V |
| Files inside a VM disk | PVE `file-restore`, or [`proxmox-file-restore`][pbs-file-restore] | Yes, for supported file systems | Yes, with the key | D. The list of disks is V. Opening a disk failed because the sandbox has no KVM |
| A whole guest | PVE restore, [below](#restore-as-a-new-guest) | Yes | Yes, when the PVE host has the key | V. Encrypted: the refusal without the key is V, the restore with it is D |

- **Two archive formats.** Backups made with change detection mode `metadata` have `{name}.mpxar.didx` and `{name}.ppxar.didx` and no `catalog.pcat1.didx`. The calls then need `archive-name={name}.mpxar.didx`, and `filepath` starts inside the archive. For the older format `filepath` starts with the archive name **V**. `filepath` is Base64 in both. See [change detection mode][pbs-cdm].
- **`download` is not a restore path.** It returns the stored index of a few kilobytes, not the data **V**. Ark never offers it.
- Reading a VM's disk through the PBS API gives a raw image without a VM around it. To run it again, the user imports it or restores through PVE.
- Files from a guest are untrusted. PVE opens VM disks in a temporary VM for this reason, and [says][pve-file-restore] that the downloaded data is not safe because of it. Ark never mounts a guest's disk image or file system in its own kernel, and does not use `proxmox-backup-client mount` or `map`.
- Every restore by a program in Ark, such as `proxmox-backup-client` or `pxar`, runs [isolated, is checked, and is then copied](../security/threat-model.md#12-unsafe-archive-extraction) to the target. The client reaches only the approved PBS, through the [proxy of its job](../security/threat-model.md#13-server-side-request-forgery).
- Before sending a download, Ark warns that it may contain credentials, checks the separate download permission and writes an audit event.

### Restore as a new guest

1. **Choose the snapshot** in the PBS inventory. Ark finds the PVE storage with the same server, datastore and namespace. The volume is `{storage}:backup/{vm|ct}/{id}/{time}`.
2. **Read its configuration** with `extractconfig` and compare: bridges, storages, CPU type, passed-through devices, free space on the target, and for PVE 9.3 the guest `uid`. Problems are shown before anything is written.
3. **Choose the ID** with `GET /cluster/nextid`. It is free only at the time of the check, so "already exists" means a new ID, never `force`.
4. **Create the guest** on the target node with `storage={target}`, `unique=1` and `start=0`. `unique` gives new MAC addresses and a new `uid` **V**. Ark does not send `force` or `allow-identity-mismatch`.
5. **Follow the task** until it has stopped, and read `exitstatus`.
6. **Report**: new ID, node, storage, `exitstatus` and time. The state is "restored". It becomes "restore tested" only after a test has checked the guest.
7. **Starting is a separate step.** The copy still has the old addresses and services inside, so Ark suggests an isolated bridge.

**Overwriting** needs its own Ark permission, a new sign-in and the typed guest name. PVE refuses to overwrite without `force`. Since 9.3 it also refuses a backup of another guest that had the same ID, unless `allow-identity-mismatch` is set **V** ([guest identity][pve-identity]). Ark shows that refusal and does not offer to skip it.

**PVE compares only when both sides have a `uid`.** A backup made before 9.3 has none and [is not refused][pve-identity-restore] **D**, and older versions do not compare at all. The same number can then belong to a completely different guest. So Ark compares first: when the backup or the guest has no `uid`, or they differ, Ark offers only the restore as a new guest.

**Failed restores** can leave a locked guest or volumes behind ([failed restores][pve-failed]) **D**. Ark names what is left and does not delete it by itself.

**Another node or cluster:** any node that can use the backup storage can be the target **D**. Another cluster needs the PBS storage added there, and for encrypted backups the [same key][pve-pbs-key] **D**.

## Encryption keys

PBS encrypts on the client with AES-256-GCM. The server never has the key of a normal encrypted backup ([encryption][pbs-encryption]).

| Key | Where it is | Needed for | Lost |
| --- | --- | --- | --- |
| Encryption key of a PVE storage | `/etc/pve/priv/storage/{storage}.enc` on the PVE cluster, without a password, readable by root **V** | Every restore and file download from the encrypted backups of this storage | The backups cannot be read, unless a master key was set before |
| Encryption key of a host client | `~/.config/proxmox-backup/encryption-key.json` by default, with an optional password | The same, for this host | The same. If only the password is lost, this copy of the key is useless, and another copy or the master key is needed |
| Master key (RSA, private part), with an optional password | With the administrator, offline | Recovering the encryption key from `rsa-encrypted.key` in the snapshot. Only for snapshots made **after** the master key was set up | No loss while the encryption keys exist. Together with them, everything is lost |
| Server-side sync keys, the active one and all earlier ones | On the PBS, `/config/encryption-keys` ([sync encryption][pbs-sync-enc]) | Reading what a push job encrypted for a less trusted remote. After a change of the key, older copies still need the older key. Snapshots that were encrypted before are pushed unchanged and need the **key of the source** | The copies made with this key cannot be read. The source is not affected |

- Without the key the client stops with `missing key`, with another key it stops with `wrong key`, and nothing is written **V**.
- The manifest `index.json` is signed, not encrypted. File names of archives, sizes, times and the key fingerprint are visible without the key **V**. File names inside an archive are not.
- Recovery with a master key was run from start to end for **one** snapshot: restore `rsa-encrypted.key` without a key, decrypt it with the private key, restore the data, which was equal to the source **V**. A 2048-bit RSA key failed with `data too large for key size`, a 4096-bit key worked **V**.
- **A master key made later does not help older snapshots,** because the wrapped key lies in each snapshot. Ark reads the file list of each encrypted group and shows whether `rsa-encrypted.key` is there. The [recovery kit](../security/threat-model.md#20-loss-of-keys-or-of-ark-itself) records it, with the fingerprint, the custodians of key, master key and passwords, and the sync keys.
- Removing a PBS storage from PVE [also deletes its key file][pve-pbs-key] **D**. Ark says so and never removes a storage.
- PVE decrypts for whoever may read the volume. A PVE token with `VM.Backup` and `Datastore.AllocateSpace` got the plain text of an encrypted backup **V**. Encryption protects against the PBS and its storage, not against a PVE token.
- PBS cannot fully verify encrypted data: without the key the server [checks only the CRC-32][pbs-verify-enc] **D**. A damaged encrypted chunk was still found by verification, marked `.bad`, and the restore then failed instead of returning wrong data **V**. A server that wants to deceive can write a matching CRC, so only a restore with the key proves an encrypted backup. Ark shows such a result as "checked by PBS without key" and never as [verified integrity](../security/threat-model.md#19-false-assurance).
- Ark can store a PBS key only when the user chooses "decrypt in Ark" for that connection. It is then encryption material with its own permission. Without it, Ark shows the fingerprint of the needed key and the client command.

## Tasks

- Long calls answer with a `UPID`. Neither API viewer lists a push channel for tasks, so Ark polls `…/tasks/{upid}/status` until `status` is `stopped`, then reads `exitstatus` **V**. The log is read in pages with `start` and `limit` **V**.
- **`200` with a `UPID` is not success.** Missing rights on a bridge or for a privileged container appeared only in the task's `exitstatus`, after an accepted request **V**.
- **Task logs are untrusted text and may contain backup contents.** Ark takes only `status`, `exitstatus` and known fields for results and alerts. The text is **never stored, logged or put into a support file.** It can be shown live, in pages up to a limit, only to people who may [release contents](../security/threat-model.md#8-sensitive-data-exposure) of every resource that the task touches. When Ark cannot tell which those are, as with a job for a whole datastore, it shows the status only. Lists without pages, such as snapshots, are read for one namespace and group at a time, also with a limit.
- Only `exitstatus` equal to `OK` is success. Results with warnings are shown as "finished with warnings". PBS can filter tasks by `ok`, `warning`, `error` and `unknown` **D**.
- A token sees its own tasks. Tasks of others need `Sys.Audit` on `/system/tasks` (PBS) **V** or `/nodes/{node}` (PVE) **D**. Stopping tasks of others needs `Sys.Modify`, so Ark stops only its own.
- After a restart, Ark continues with the stored `UPID` instead of starting the operation again.

## Answers that mislead

Each one was seen on the tested versions **V**. Each needs a regression test in #13. **Evidence counts only when it is about the requested object itself.**

1. PVE `file-restore/download` answers `200` with an empty body when the key is missing or the temporary VM cannot start. **A correct-looking answer is no proof**, so Ark decides like this:

   | Requested | Complete when | Otherwise |
   | --- | --- | --- |
   | A file that `file-restore/list` shows with a size above 0 | Exactly this size has arrived | Failed |
   | A file that the list shows with size 0 | The list was complete, its own entry says size 0, and the answer ended cleanly without a byte | Failed when bytes arrive. "Unknown" when the list was not complete or the end is unclear |
   | A file that the list shows without a size | Never by itself | "Unknown", with the reason. The user can restore it with the client, which reports errors |
   | A directory, which PVE sends as a [new archive][pve-file-restore] without a size in the list | The archive ends correctly, and its names and sizes match a complete listing | Failed when it is empty or broken, "unknown" when the listing is incomplete |

   - **A sibling proves nothing.** That another file of the same snapshot and disk arrived completely says nothing about this one.
   - A size of 0 is believed from the list, never from the empty answer.
   - Tests: a file **with contents** whose download fails and comes back empty, right after a sibling was downloaded successfully, must be "failed"; a file that is really empty must be "complete"; the same file without a size in the list must be "unknown".
2. PBS sometimes answers a missing right with `400` instead of `403`, for example for running jobs. Ark reads the message as well as the code.
3. PVE and PBS answer `200` with an empty list for backups, tasks, remotes, sync jobs and S3 endpoints that the token may not see. Ark compares with the effective rights before it shows "none".
4. A snapshot keeps the state `ok` of its last verification after data has been lost, and a restore from the cache of the PBS can still work. Ark always shows the date next to the state, and does not count such a restore as proof for the storage behind it.

## PBS datastores on S3

Introduced with [PBS 4.0][pbs-40] (August 2025) and, according to Proxmox, [officially supported since 4.2][pbs-42] (April 2026). One PBS uses the datastore at a time, needs a local cache (64 to 128 GiB recommended), speaks HTTPS only and needs the rights to get, put, list and delete ([S3 backend][pbs-s3]).

Objects are stored below the datastore name: `{datastore}/.chunks/…`, `{datastore}/.cnt/…` and `{datastore}/.in-use` **V**, against a SeaweedFS S3 server.

| Ark may | Ark must not |
| --- | --- |
| Show that a datastore is on S3, with bucket, client ID and cache path: `GET /config/datastore/{store}` **V** | List, read, write, copy, tag or delete objects in the bucket |
| Show endpoint, region and access key ID: `GET /config/s3` **V** | Apply its retention, cleanup, lifecycle rules or Object Lock to the bucket |
| Show requests and traffic: `s3-statistics` in the datastore status **V** | Use the bucket or prefix as an Ark repository |
| Browse, download and restore through PBS as with any datastore **V** | Start `s3-refresh`, `overwrite-in-use` or endpoint changes. They stay in the PBS interface |

- **Losing objects stays hidden.** After the chunks had been deleted from the bucket, these four results came one after the other **V**: PBS still listed the snapshot as `ok`; a restore worked, from the local cache; the next verification failed; restores failed after it. Taken alone, the first two look like a healthy backup.
- **Guard for #9: by configuration, never by looking.** Several datastores can share one bucket, each below its name, so the whole bucket belongs to PBS. Ark reserves it before the first request: from the list that the operator keeps, and from `GET /config/datastore/{store}` and `GET /config/s3` of every attached **dedicated** PBS. A **shared** PBS does not let Ark read them, so there only the [operator's statement](#shared-profile) counts, and a bucket without a known owner is refused. It does not search for `.chunks/` or `.in-use`, because that is already a listing of a foreign bucket, and an empty or refused listing proves nothing. Rules: [who owns a bucket](../security/threat-model.md#9-cross-tenant-access).
- **When an attached PBS starts to use a bucket that Ark uses,** Ark stops all of its own requests to it and asks the operator. That does not stop a machine that writes directly and is not connected. So Ark ends each direct access at the storage and lists what is left as [residual access](../security/threat-model.md#1-compromised-agents). The conflict stays open until the last one has provably ended. Planned moves work the other way round: first end the access, then give the bucket to PBS.
- The PBS documentation does not mention Object Lock or bucket versioning. Garbage collection has to delete chunks, so Ark treats a PBS bucket with Object Lock as unsupported and does not count it as an immutable copy.

## Not supported

| Operation | Why |
| --- | --- |
| Download a whole PBS snapshot as one file | PBS has no such call. A snapshot is a set of indexes into shared chunks. Ark can offer the raw disks and the configuration as separate downloads |
| Export as `.vma` or a `vzdump` file | No call converts a PBS snapshot. It would take a restore and a new `vzdump` to a file storage |
| Download `vzdump` files from PVE storages | The PVE API has no download call for storage contents, only for file restore, task logs and the journal |
| Browse or download encrypted contents through the PBS API | The server does not have the key |
| Browse a VM's disk through the PBS API | VM backups have no catalog. Needs `file-restore` with KVM |
| Read, repair or copy chunks and indexes, including `proxmox-backup-debug recover` | Needs access to the datastore's disk and works around PBS. It is a manual emergency step for the administrator ([documentation][pbs-recover]) |
| Write backups into PBS from Ark | Ark has its own engine. PBS receives backups from PVE and `proxmox-backup-client` |
| Overwriting a guest when the backup or the guest has no `uid` | Nobody can tell whether they belong together. Restore as a new guest instead |
| Managing prune jobs, `remove-vanished`, push sync, remotes and S3 endpoints of a PBS, deleting whole groups and namespaces | See [above](#pbs-1). Deferred from section 7 of the brief, [list in ADR 0002](../adr/0002-backup-engines.md#open-conflicts) |
| A PVE cluster shared by several organizations | Its audit rights show the whole cluster, however much the organizations trust each other |
| Retention of Ark in PBS, deletion of several snapshots at once | PBS or a person decides about each one. [G8](../security/threat-model.md#g8-retention-that-runs-by-itself) excludes PBS for good |
| Start of a restored guest | Deferred. Needs `VM.PowerMgmt` and a test with KVM |
| Live restore | A failure leaves the VM in an undefined state and loses what was written meanwhile ([live restore][pve-live]). Considered again after tests with KVM |
| Restore of privileged containers, changes to PVE backup jobs | Need `Sys.Modify` on `/` |
| Create or delete datastores, change ACLs, users, tokens, network, tape or power of a host | Administration of Proxmox, not backup. Needs rights that rule 3 forbids |
| Restore a VM without PVE | Only the raw disks can be exported |

## Open questions for #13

Everything here is off in Ark until its test has passed.

1. File restore from VM disks, live restore and start of a restored guest on a host with KVM.
2. Clusters: another node, HA-managed guests, a node that fails during a restore.
3. A restore of an encrypted VM on a second cluster with the imported key.
4. Large disks: time, memory and interrupted downloads. `download-decoded` sends the full virtual size, and the API viewer documents no range parameter.
5. Which rights PVE needs to list `vzdump` files in file storages for guests that no longer exist.
6. PBS behaviour when a bucket has versioning or Object Lock.
7. The shared profile with two organizations, with every request that could cross the border.
8. The smallest rights for each PVE operation, by removing one at a time. Also a container with a network card.
9. `download-decoded` against the source with full SHA-256 checksums.
10. `remove=0` on a storage with prune rules, with all older backups counted before and after. Pull sync with a named owner, where a snapshot vanishes at the source and stays here.
11. Direct deletion of one snapshot in PBS, with an answer that gets lost, while a second connection to the same server and a restore through PVE want to start.
12. The three cases of [empty files](#answers-that-mislead).

## Sources

All pages were read on 2026-12-29. The PVE documentation was at version 9.3.1. The PBS release notes page (`pbs.proxmox.com/wiki/Roadmap`) answered with an error that day, so release facts for PBS come from the press releases.

[pbs-api]: https://pbs.proxmox.com/docs/api-viewer/index.html
[pbs-catalog]: https://pbs.proxmox.com/docs/api-viewer/index.html#/admin/datastore/{store}/catalog
[pbs-pxar]: https://pbs.proxmox.com/docs/api-viewer/index.html#/admin/datastore/{store}/pxar-file-download
[pbs-decoded]: https://pbs.proxmox.com/docs/api-viewer/index.html#/admin/datastore/{store}/download-decoded
[pbs-tokens]: https://pbs.proxmox.com/docs/user-management.html#api-tokens
[pbs-roles]: https://pbs.proxmox.com/docs/user-management.html#access-roles
[pbs-inherit]: https://pbs.proxmox.com/docs/user-management.html#inheritance
[pbs-tasks]: https://pbs.proxmox.com/docs/api-viewer/index.html#/nodes/{node}/tasks
[pbs-gc]: https://pbs.proxmox.com/docs/api-viewer/index.html#/admin/datastore/{store}/gc
[pbs-sync-api]: https://pbs.proxmox.com/docs/api-viewer/index.html#/config/sync
[pbs-remote-api]: https://pbs.proxmox.com/docs/api-viewer/index.html#/config/remote
[pbs-token-api]: https://pbs.proxmox.com/docs/api-viewer/index.html#/access/users/{userid}/token/{token-name}
[pbs-push]: https://pbs.proxmox.com/docs/managing-remotes.html#sync-direction-push
[pbs-encryption]: https://pbs.proxmox.com/docs/backup-client.html#encryption
[pbs-restore]: https://pbs.proxmox.com/docs/backup-client.html#restoring-data
[pbs-cdm]: https://pbs.proxmox.com/docs/backup-client.html#change-detection-mode
[pbs-pxar-tool]: https://pbs.proxmox.com/docs/pxar-tool.html
[pbs-file-restore]: https://pbs.proxmox.com/docs/proxmox-file-restore/man1.html
[pbs-verify-enc]: https://pbs.proxmox.com/docs/technical-overview.html#verification-of-encrypted-chunks
[pbs-recover]: https://pbs.proxmox.com/docs/technical-overview.html#restore-without-a-running-proxmox-backup-server
[pbs-sync-enc]: https://pbs.proxmox.com/docs/managing-remotes.html#server-side-encryption-decryption-during-sync
[pbs-ransomware]: https://pbs.proxmox.com/docs/storage.html#ransomware-protection-recovery
[pbs-s3]: https://pbs.proxmox.com/docs/storage.html#datastores-with-s3-backend
[pbs-40]: https://www.proxmox.com/en/about/company-details/press-releases/proxmox-backup-server-4-0
[pbs-42]: https://www.proxmox.com/en/about/company-details/press-releases/proxmox-backup-server-4-2
[pve-api]: https://pve.proxmox.com/wiki/Proxmox_VE_API
[pve-api-viewer]: https://pve.proxmox.com/pve-docs/api-viewer/index.html
[pve-qemu]: https://pve.proxmox.com/pve-docs/api-viewer/index.html#/nodes/{node}/qemu
[pve-lxc]: https://pve.proxmox.com/pve-docs/api-viewer/index.html#/nodes/{node}/lxc
[pve-delete]: https://pve.proxmox.com/pve-docs/api-viewer/index.html#/nodes/{node}/storage/{storage}/content/{volume}
[pve-vzdump]: https://pve.proxmox.com/pve-docs/api-viewer/index.html#/nodes/{node}/vzdump
[pve-perm]: https://pve.proxmox.com/pve-docs/chapter-pveum.html#pveum_permission_management
[pve-file-restore]: https://pve.proxmox.com/pve-docs/chapter-vzdump.html#_single_file_restore
[pve-live]: https://pve.proxmox.com/pve-docs/chapter-vzdump.html#_live_restore
[pve-failed]: https://pve.proxmox.com/pve-docs/chapter-vzdump.html#vzdump_restore_failed
[pve-identity]: https://pve.proxmox.com/pve-docs/chapter-vzdump.html#guest_identity
[pve-identity-restore]: https://pve.proxmox.com/pve-docs/chapter-vzdump.html#guest_identity_restore
[pve-pbs-key]: https://pve.proxmox.com/pve-docs/chapter-pvesm.html#storage_pbs_encryption
