# Proxmox compatibility

Which PBS and PVE versions Ark works with. A cell changes only when a test in `tests/integration` ran against that version, with a link to the run.

- Last updated: 2026-12-29. Changed after [review 3](../design/reviews/astra-threat-model-review-3.md), without a new result
- **Every cell that applies is untested.** `n/a` marks a feature that the version does not have. Ark has no Proxmox code yet. The API research in [proxmox.md](proxmox.md) used PBS 4.2.16-3 and PVE 9.3.1 in containers. That is no test of Ark, also where the page says **V**, and it [cannot be repeated](proxmox.md#what-the-v-runs-cannot-show) from the record.
- **A cell is also a switch.** A privileged operation works in Ark only where its own cell says "passed" for exactly this version and this release of Ark. "untested", "partial" and "failed" mean off. **Downloads, file lists and configurations of a backup are privileged** and have their own cells. An operation with both products also needs the cell of the [pair](#combinations), and one in the shared profile the cell of that profile. This is part of [gate G11](../security/threat-model.md#g11-proxmox-beyond-metadata).

| Value | Meaning |
| --- | --- |
| untested | No test of Ark has run against this version |
| passed | The named tests passed, with date and link |
| partial | Some passed. The note says which failed |
| failed | Ark must refuse this feature on this version |
| n/a | The version does not have the feature |

## Proxmox Backup Server

| Feature | 4.0 | 4.1 | 4.2 |
| --- | --- | --- | --- |
| Connect, token rights, fingerprint | untested | untested | untested |
| Shared profile: two organizations, separate namespaces | untested | untested | untested |
| Inventory: datastores, namespaces, snapshots | untested | untested | untested |
| Task history and logs | untested | untested | untested |
| Rights: user confirmed by an administrator, token read again before use | untested | untested | untested |
| Verify now | untested | untested | untested |
| Verification jobs | untested | untested | untested |
| Protection and notes | untested | untested | untested |
| Prune jobs, sync jobs and remotes: display | untested | untested | untested |
| Garbage collection | untested | untested | untested |
| Delete one chosen snapshot, also with a lost answer | untested | untested | untested |
| Pull sync that removes nothing | untested | untested | untested |
| File and directory download, `pxar` | untested | untested | untested |
| File and directory download, `mpxar` and `ppxar` | untested | untested | untested |
| Raw VM disk download | untested | untested | untested |
| Client restore of encrypted backups | untested | untested | untested |
| Recovery with a master key | untested | untested | untested |
| Datastore on S3: monitoring | untested | untested | untested |

## Proxmox VE

| Feature | 9.0 | 9.1 | 9.2 | 9.3 |
| --- | --- | --- | --- | --- |
| Connect, token rights, fingerprint | untested | untested | untested | untested |
| Inventory: nodes, guests, storages, jobs | untested | untested | untested | untested |
| Back up now, VM | untested | untested | untested | untested |
| Back up now, container | untested | untested | untested | untested |
| Back up now deletes no older backup (`remove=0`) | untested | untested | untested | untested |
| Restore as a new VM | untested | untested | untested | untested |
| Restore as a new container, without and with a network card | untested | untested | untested | untested |
| Restore on another node | untested | untested | untested | untested |
| Restore of an encrypted backup | untested | untested | untested | untested |
| Overwrite an existing guest | untested | untested | untested | untested |
| Guest identity check on overwrite, both have a `uid` | n/a | n/a | n/a | untested |
| Backup made before 9.3, without `uid`: Ark offers only a new guest | untested | untested | untested | untested |
| Start a restored guest (deferred, Ark does not offer it) | untested | untested | untested | untested |
| File restore, container | untested | untested | untested | untested |
| File restore: empty file, failed empty answer, file without a size | untested | untested | untested | untested |
| File restore, VM disk | untested | untested | untested | untested |

## Combinations

A restore needs both products, so pairs are tested too.

| | PBS 4.0 | PBS 4.1 | PBS 4.2 |
| --- | --- | --- | --- |
| PVE 9.0 | untested | untested | untested |
| PVE 9.1 | untested | untested | untested |
| PVE 9.2 | untested | untested | untested |
| PVE 9.3 | untested | untested | untested |

## Which versions are listed

- Only versions that Proxmox still maintains. PBS 3 and PVE 8 reached their end of life in August 2026 ([PBS](https://pbs.proxmox.com/docs/faq.html#faq-support-table), [PVE](https://pve.proxmox.com/pve-docs/chapter-pve-faq.html)). Ark connects to them read-only with a warning, if at all. Issue #13 decides.
- The newest minor version is tested first, then older ones of the same major version.
- **For a version without a column or without a passed test, Ark allows only read-only mode** and says so. Read-only means metadata. Every privileged operation, reading contents included, stays off until its test for this version has passed and a release of Ark contains that result. An administrator cannot switch it on.
- **Before each operation** Ark reads the version and the rights again. When the version changed, the switches go off until the new version has passed, also for a job that was already ordered. Read-only mode goes on, with a warning when an answer has another form.
- For "back up now" on PVE **both** cells have to be passed: the backup itself, and that `remove=0` deletes nothing.
- PVE 9.2 also exists for 64-bit ARM. It gets its own columns when someone needs it.

## What a test needs

1. A nested VM with KVM for each version. Containers are enough for rights and the API, not for file restore from VM disks or for starting a guest.
2. Every **V** claim and every misleading answer in [proxmox.md](proxmox.md) as a test.
3. For each set of rights: the operation with exactly these rights, and then once without each one.
4. **Results that belong together stay together.** One fixture has the exact ACL entries in their order, how the data was made, the call with all parameters, the versions of server, client and S3 server, and the last state of the task, for both the success and the failure. Three to begin with: deletion through PVE with `DatastorePowerUser` and then with `DatastoreBackup` alone, and there also the removed protection; the restore with a master key and the one with a wrong key; the listing, the cached restore, the verification and the second restore after objects were lost on S3. Host names, IDs, keys and tokens are replaced before a fixture is saved.
5. Comparisons with full SHA-256 checksums of the complete files.
6. A restored guest that boots and whose data matches a checksum from before the backup.
7. **Refusals of Ark itself:** a privileged operation on an unknown version, and after an upgrade while the modes were on; a token whose rights have changed since they were recorded; a user without the confirmation of an administrator; one PBS under two names; a token of one mode used for another; a download from a server with an unknown version; two jobs at one PBS through two connections and one through PVE; retention that names a snapshot in PBS.
