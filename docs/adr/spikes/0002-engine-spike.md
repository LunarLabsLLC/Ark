# Spike: restic and kopia against MinIO with Object Lock

This page records what was run for [ADR 0002](../0002-backup-engines.md): commands, versions, numbers and what was not run. Every number is copied from a real run on 2026-12-29.

- **Parts 1 to 11 are the first runs.** They were typed by hand. They support the comparison, and [not everything needed to repeat them](#what-the-first-runs-did-not-record) was written down.
- **[Replay](#replay)** is a set of scripts for the results that Ark's rules depend on. They can be run again, and their output is stored here.

## Setup

| Part | Version |
| --- | --- |
| Machine | InstaBox sandbox `ark-build`, 4 vCPU (AMD EPYC), 8 GB memory, Debian 13, disk ext4 |
| restic | 0.20.0, official build, checksum compared with `SHA256SUMS` |
| kopia | 0.23.1, official build, checksum compared with `checksums.txt` |
| MinIO | `RELEASE.2026-12-21T00-09-29Z`, Chainguard image `cgr.dev/chainguard/minio@sha256:a983f12acfd924339915814eac52147034055aaf58d3f1374f1f51dd4a1bc8e9` |
| VersityGW | 1.12.0, `versity/versitygw@sha256:6c597c8e9f7aa4ea25ebc1c414349949d1b385a08eac84705e1ec2a876bb8158` |
| rest-server | 0.15.0, official build |

**MinIO is a test target here, not a recommendation.** The upstream repositories `minio/minio` and `minio/mc` are archived and marked "no longer maintained". Chainguard still builds them. VersityGW is maintained and passed the shorter lock test below, so it can replace MinIO in Ark's integration tests. Parcel already tests with it.

Limits: storage and engine ran on the same machine over loopback, with about 1 GB of data. The numbers compare the two engines with each other. They say nothing about a real network or about terabytes.

### Data

| Set | Content |
| --- | --- |
| Main | Go 1.27.5 toolchain tree, 512 MiB of random bytes in one file, 256 MiB of base64 text. 15,676 files, 1,720 directories, 1001 MiB |
| Main, changed | 200 files appended, 100 deleted, 1 MiB replaced inside the 512 MiB file, 64 MiB new. 15,577 files, 1.032 GiB |
| Lock | Go standard library source, 126 MiB, and 100 MiB of random bytes that are deleted before the second backup |
| Metadata | One file for each kind: owner, mode, nanosecond time, extended attribute, ACL, file capability, setuid, hard link, symbolic links, FIFO, device node, sparse file, name with a newline and an invalid UTF-8 byte |

Every timed run started after `sync; echo 3 > /proc/sys/vm/drop_caches`. Time and memory come from `/usr/bin/time`.

## 1. Time, memory and size

```sh
export RESTIC_PASSWORD=… AWS_ACCESS_KEY_ID=… AWS_SECRET_ACCESS_KEY=…
restic -r s3:http://127.0.0.1:9000/repeat/r1 init --quiet
restic -r s3:http://127.0.0.1:9000/repeat/r1 backup --quiet ~/spike/src
restic -r s3:http://127.0.0.1:9000/repeat/r1 restore latest --quiet --target tr1
restic -r s3:http://127.0.0.1:9000/repeat/r1 restore latest --quiet --target tr1-1 --include ~/spike/src/go/src/net/http/server.go

export KOPIA_PASSWORD=…
kopia repository create s3 --endpoint=127.0.0.1:9000 --disable-tls --bucket=repeat --prefix=k1/ --access-key=… --secret-access-key=…
kopia policy set --global --compression=zstd
kopia snapshot create --no-progress ~/spike/src
kopia restore <root> tk1
kopia restore <root>/go/src/net/http/server.go tk1-1
```

Three rounds, each into a new repository, with the changed main set:

| Step | restic | kopia |
| --- | --- | --- |
| First backup | 7.06, 6.11, 5.47 s | 9.96, 4.78, 6.27 s |
| Full restore | 2.41, 2.00, 2.34 s | 9.44, 8.83, 9.24 s |
| Restore of one file | 0.74, 0.79, 0.82 s | 0.30, 0.30, 0.35 s |
| Largest memory, backup | 307 to 336 MiB | 378 to 395 MiB |
| Largest memory, full restore | 270 to 286 MiB | 302 to 372 MiB |
| Stored | 908 MiB, 59 objects | 908 MiB, 51 or 52 objects |

One run each, in one repository with three snapshots:

| Step | restic | kopia |
| --- | --- | --- |
| Backup without changes | 1.07 s | 0.88 s |
| Backup after the changes | 2.36 s | 2.22 s |
| Stored after both | 914 MiB | 917 MiB |
| Check of the structure | `check` 0.83 s | `snapshot verify` 0.27 s |
| Check of all data | `check --read-data` 1.53 s | `snapshot verify --verify-files-percent=100` 1.70 s |

The restored file was equal to the source (`cmp`), and so was the full restore (`diff -r`), with both engines. `restic dump latest <path>` gave the same file in 0.82 s without writing a directory.

## 2. Linux metadata

**This table was made by hand, and its commands were not kept.** The [`engines` replay](0002-replay/results/engines.md) repeats the comparison for both engines with recorded commands and gave the same answers, except for sparse files, which it does not look at.

**As root,** both the backup and the restore. With the rights that Ark's services get, less is [read](#replay) and less is [written](#11-restic-without-rights). Back up, restore, then compare `stat`, `getfattr -d -m -`, `getfacl`, `getcap`, inode numbers and `du`.

| Kept after restore | restic | kopia |
| --- | --- | --- |
| Owner, group, mode, setuid, time of files | Yes | Yes |
| Symbolic links, also broken ones | Yes | Yes, the time loses its last digits |
| Name with an invalid UTF-8 byte | Yes | **No**, the byte was replaced |
| Extended attributes on files and directories | Yes | **No** |
| POSIX ACL | Yes | **No** |
| File capabilities (`cap_net_raw`) | Yes | **No** |
| Hard links | Yes | **No**, two separate files |
| FIFO and device node | Yes | **No**, missing |
| Sparse file stays sparse | With `--sparse` | With `--write-sparse-files` |

`restic restore --sparse` gave no difference at all to the source. kopia reported a successful snapshot and a successful restore, without a word about the lost metadata. The kopia change that would add extended attributes, [#3643](https://github.com/kopia/kopia/pull/3643), was closed without a merge.

## 3. Object Lock and prune

### Bucket and identities

```sh
mc mb --with-lock ark/restic-lock2
mc retention set --default COMPLIANCE 1d ark/restic-lock2
mc mb --with-lock ark/kopia-lock2
kopia repository create s3 … --retention-mode COMPLIANCE --retention-period 48h
kopia maintenance set --full-interval 24h --extend-object-locks true
```

restic does not send a retention with its objects, so the default of the bucket has to do it. kopia sends one with each object.

| Identity | Allowed on the bucket |
| --- | --- |
| Writer | `ListBucket`, `GetBucketLocation`, `GetObject`, `PutObject`. `DeleteObject` only on `locks/*` for restic and on `s*` for kopia. kopia also needs `PutObjectRetention` |
| Maintenance | The same with `DeleteObject` everywhere, `GetObjectVersion`, `ListBucketVersions`, `GetBucketObjectLockConfiguration`, `GetObjectRetention`, `PutObjectRetention`. **Not** `DeleteObjectVersion` |
| Root | Everything |

### Results

| Step | restic | kopia |
| --- | --- | --- |
| Writer backs up twice | Exit 0 | Exit 0 |
| Writer without any delete right | Not tried, restic removes its own lock file | Error at the end of each snapshot: `failed to delete session marker … Access Denied` |
| **Writer tries to remove a snapshot** | `forget --prune`: exit 3, `Access Denied`, both snapshots still there | `snapshot delete --delete`: **exit 0, the snapshot is gone from the list** |
| Maintenance removes the old snapshot | `forget --keep-last 1 --prune`: exit 0. Current objects 138 → 38 MiB | `maintenance run --full --safety=none`: exit 0. Current objects 227 → 227 → 140 → 140 MiB in three runs |
| All versions after that | 144 MiB, 26 versions | 264 MiB, 84 versions |
| Check of all data afterwards | No errors | No errors |
| Delete one version of a pack by ID, as maintenance or root | Refused: `is WORM protected and cannot be overwritten`. It was the lock that refused. The missing right of the maintenance identity [did not](#replay) | Refused with root. Maintenance not tried |
| Extend the locks | `mc retention set -r COMPLIANCE 2d`: 9 objects in 0.06 s. The pruned versions kept their old date | Built in: full maintenance moved the date of 23 objects. Log objects (`_log_…`) have no lock |
| Prune again after the extension | Exit 0, check without errors | – |

The sizes of the two columns cannot be compared, because kopia ran here without compression.

**So prune works with Object Lock.** Both engines delete without a version ID. The storage then adds a delete marker and keeps the locked version. Space comes back only when the lock has ended and a lifecycle rule removes old versions.

### Attack and recovery

| Step | restic | kopia |
| --- | --- | --- |
| Attacker overwrites a pack with the writer key | Accepted as a new version. `check --read-data`: exit 1 | Not tried |
| Attacker deletes all versions as root | Refused for locked versions, but **the delete markers were removed** | Not tried |
| Attacker deletes every object as root | The repository looks empty | The repository looks empty |
| Recovery | Copy the newest version at time T of every key into a new bucket, `restic unlock --remove-all`, `check --read-data`: no errors | `kopia repository connect s3 … --point-in-time=T` |
| Restore afterwards | Equal to the source | Equal to the source |

- The copy was a short script around `mc ls --versions --json` and `mc cp --version-id`. restic has no command for this. **This is not the way ADR 0002 prescribes:** it takes the newest version at a time, and Ark takes recorded versions. The second way ran in the [replay](#replay). The extension above was for a whole prefix too, not for recorded versions.
- The recovery must copy into a new place. The attacker's garbage is a locked version too and cannot be deleted.
- Without `unlock --remove-all` the recovered repository refused to work. The attacker had removed the delete marker of an old lock file, so it came back.

### VersityGW

A shorter run with restic only: bucket with lock and a default of one day, two backups, `forget --keep-last 1 --prune` (exit 0, current 30 MiB → 4.1 KiB, all versions 30 MiB), `check --read-data` without errors, deletion of a version refused with `Access Denied because object protected by object lock`.

## 4. Space after deleting, without lock

100 MiB of random data deleted, then the snapshot removed:

| Step | Stored |
| --- | --- |
| Before | restic 100 MiB, kopia 100 MiB |
| `restic forget --keep-last 1 --prune` | 4.2 KiB |
| `kopia maintenance run --full` | 100 MiB, nothing is old enough |
| `kopia maintenance run --full --safety=none`, three times | 25 MiB each time |

kopia's documentation says `--safety=none` can corrupt a repository while other clients use it, and that normal maintenance frees space only after hours and several cycles.

## 5. Two writers and maintenance at the same time

A backup limited to 12 MiB/s runs on host a. Then host b backs up, then maintenance starts.

| Step | restic | kopia |
| --- | --- | --- |
| Second backup during the first | Exit 0 | Exit 0 |
| Maintenance during the first | `forget --prune`: **exit 11**, repository is locked | `maintenance run --full`: exit 0 |
| Wait for it | `--retry-lock 1m`: exit 0 after the backup ended | Not needed |
| Check afterwards | No errors | No errors |

## 6. Interrupted work

| Test | restic | kopia |
| --- | --- | --- |
| Process killed after 7 s of a 300 MiB backup limited to 20 MiB/s, then run again | Works. All 300 MiB sent again (105 → 405 MiB). One old lock left | Works. All sent again (244 → 544 MiB) |
| `SIGINT` instead | Exit 130, all sent again, no lock left | Not tried |
| Storage stopped for 12 s during a backup | Retries with growing pauses, exit 0, check without errors | Exit 0, check without errors |

restic's source says that it saves an unfinished index after 10 minutes or 50,000 blobs (`indexMaxAge`, `indexMaxBlobs`), which should limit what is sent twice. A run of that length was not made.

## 7. Damaged and missing objects

Four bytes changed in one pack, then the same pack deleted.

| Test | restic | kopia |
| --- | --- | --- |
| Changed bytes, check of the structure | **Not found**, exit 0 | **Not found**, exit 0 |
| Changed bytes, check of all data | Found, exit 1, names the pack | Found, exit 1, names the file |
| Missing object, check of the structure | Found, exit 1 | Found, exit 1 |

## 8. Dumps from a command that fails

A program prints 100,000 lines and then ends with exit code 1, like a dump that breaks off.

| | Result |
| --- | --- |
| `restic backup --stdin-from-command --stdin-filename db.sql -- dump-fails` | Exit 1, **no snapshot** |
| The same with a program that succeeds | Exit 0, one snapshot, `restic dump` gives the same bytes |
| `dump-fails \| kopia snapshot create /db --stdin-file=db.sql` | Exit 0, **a snapshot with the partial dump** |

kopia reads a pipe and cannot see how the other program ended. An orchestrator would have to notice it and delete the snapshot.

## 9. Keys, identities and restore options, restic only

| Test | Result |
| --- | --- |
| `key add --new-password-file recovery.pass` | A second password opens the same repository |
| `key remove <id>` | That password stops working: exit 12, `wrong password or no key found` |
| `--password-file /dev/fd/3` | Works. The password is in no argument, environment variable or file |
| Reader with `GetObject` and `ListBucket` only | `snapshots`: exit 1, cannot write a lock. With `--no-lock`: `snapshots`, `ls --json` and `restore` work |
| `forget <id>` | Removes exactly that snapshot |
| `restore --overwrite never` over a changed file | The local file stays |
| `restore` without the option | **The local file is overwritten** |
| `restore --dry-run -vv`, `diff --json` | List the changes, usable for a preview |

`kopia repository change-password` works too. kopia has one password for each repository.

## 10. Gateway for a disk

```sh
rest-server --listen 127.0.0.1:8000 --path gateway --no-auth --append-only
restic -r rest:http://127.0.0.1:8000/agent1 backup …
```

Backups: exit 0. `forget --prune` through the gateway: exit 3, both snapshots still there. The same command directly on the directory: exit 0, check without errors.

rest-server is also a Go package. A test program with `restserver.NewHandler(&restserver.Server{Path: …, AppendOnly: true})` compiled with `CGO_ENABLED=0` and built the handler.

## 11. restic without rights

Run later on the same day for the [threat model](../../security/threat-model.md#12-unsafe-archive-extraction), in the same sandbox, kernel 6.18.60. A small set as in part 2, backed up as root and restored twice with `--overwrite never`: as root, and as user 65534 with `setpriv --clear-groups --no-new-privs --bounding-set=-all`.

| After the restore | As root | As an ordinary user |
| --- | --- | --- |
| Owner 1234:2345 | Kept | **Lost**, 65534:65534 |
| File capability `cap_net_raw` | Kept | **Lost** |
| `trusted.*` attribute | Kept | **Lost** |
| `user.*` attribute, ACL, hard links, FIFO, mode | Kept | Kept |
| setuid program of root | Kept | setuid, but it now belongs to 65534 |
| Device node | Kept | Missing, `mknod … operation not permitted` |
| Exit code with the device node | 0 | 1, and the message names only the device |
| **Exit code without the device node** | – | **0, no message** |

- restic [ignores permission errors for metadata](https://github.com/restic/restic/blob/v0.20.0/internal/fs/node.go) when it does not run as root.
- `restic cat tree <snapshot>:/src`, run as the same ordinary user, printed owner, mode, links, inode, device number and all extended attributes, including the file capability and the ACL. `restic ls --json` has no attributes.

**Reading for a backup.** A file with mode 600 of root, read by user 65534 that has only `CAP_DAC_READ_SEARCH`:

| Process | Result |
| --- | --- |
| No namespace | Reads the file |
| Makes its own network namespace | Refused, needs more rights |
| Makes a user and a network namespace | Has the namespaces, but **cannot read the file any more** |
| Network namespace made by root before, only `lo` inside | Reads the file |
| systemd unit with `PrivateNetwork=yes`, `User=` and `AmbientCapabilities=CAP_DAC_READ_SEARCH` | Reads the file, only `lo` inside |

**In a container,** new user, network and mount namespaces together (`unshare -U -n -m`): with Docker's default profile `Operation not permitted`, as root and as user 65534. With `--security-opt seccomp=unconfined` it works for both. A smaller profile was not tried.

## Mistakes in the runs

- The first concurrency test and the first interruption test ran together, and `pkill` of one stopped restic in the other. Both were repeated with separate process names. Only the repeated results are above.
- In the first lock test the maintenance identity had no `s3:GetBucketObjectLockConfiguration`, and `mc` answered "does not support locking". The right was added and the test repeated. Ark needs that right too.
- The first round of repeated timings filled the disk of the sandbox. Everything was deleted and all three rounds ran again.

## Replay

Run on 2026-12-29 in the same sandbox, after [review 2](../../design/reviews/astra-threat-model-review-2.md) asked for something that others can repeat. The scripts are in [`0002-replay`](0002-replay/run.sh). Each makes its own data, storage and identities, writes down what it expects, and compares.

```sh
cd docs/adr/spikes/0002-replay
./setup.sh
./run.sh
./writers.sh expiry
```

`run.sh` ends with an error when a script ends with an error, takes longer than 70 seconds or does not report `Differences: 0`. **It does not notice everything:** a command that fails inside a script, or a case that is missing, counts only where a comparison looks at it. In `engines` 13 comparisons do that. The rest of its table has to be read. The nine scripts of its list ran again after the last change to them, on 2026-12-29 at 09:19 UTC, with 0 differences. `writers expiry` takes 15 minutes and is the stored run from before.

| Part | Version |
| --- | --- |
| System | Debian 13, kernel 6.18.60, systemd 257 (257.13-1~deb13u1), kernel security modules `capability,landlock,selinux` |
| restic, rest-server | 0.20.0 and 0.15.0, official builds, checksums compared by `setup.sh` |
| kopia | 0.23.1, build `72ec08fd8edb86c67ed27099bf1b955e1f308ffa`, official build, checksum compared by `setup.sh` |
| MinIO | The image of the [setup](#setup) |
| `mc` | `cgr.dev/chainguard/minio-client@sha256:58b0008d2ad5b459cd384453030c8348b4002f592c3f85bb32e71f5e20b6538d`. The program itself only prints `DEVELOPMENT.GOGET` |
| Container | Docker 29.8.2, runc 1.5.1, `debian@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979`, seccomp profile from [moby/profiles](https://github.com/moby/profiles) at `8c7b0d245fcc96dcb12ded02e1c2a976933cda90` |

**All results were as expected in the stored runs.** Some expectations were corrected after a first look, and one of these corrections is a finding: the explicit `Deny` below.

| Script and result | What it shows |
| --- | --- |
| [`lock`](0002-replay/results/lock.md) | A writer cannot remove a snapshot. **`check --read-data` works with the reader identity and `--no-lock`.** Every object except `config` is named after the SHA-256 of its contents. An overwritten pack is found. After everything was deleted, the **recorded** versions copied to a new bucket pass `check --read-data` and restore equal data, without `unlock`. The newest versions would have contained the false pack |
| [`lock`](0002-replay/results/lock.md), second table | **What refuses the deletion of a version.** In a bucket without lock, an identity with `DeleteObject` and without `DeleteObjectVersion` deleted a version on this MinIO. With an explicit `Deny` it was refused. In the bucket with lock, the **lock** refused the identity without the `Deny` and also root, and the **policy** refused the one with the `Deny`. So a refusal in a locked bucket does not show which of the two did it. Root without lock could delete, as a control |
| [`prune`](0002-replay/results/prune.md) | `forget` with a full ID removed exactly this snapshot. After a prune was killed during repacking, the **remaining** snapshot was restored and equal, and `check --read-data` passed. The next prune was stopped by the lock that was left, exit 11. A copy of the inventory from before the prune lists both snapshots and passes `check --read-data`. Neither was restored from that copy. **A restore with `--no-lock` that ran beside `forget` and `prune` failed.** The exit code of that second `forget` was not looked at on its own |
| [`writers`](0002-replay/results/writers.md) | Two machines in one bucket, each with a policy for its prefix. **Only one direction was tried:** A, with its permanent identity, could not list, read or write the intact prefix of B, and could not open its repository with B's password. A then overwrote its own `config`. A was disabled at the storage without telling the machine: the number of objects in its prefix stayed the same, and B went on. restic was still trying after 8 seconds and was ended (124 is the exit code of `timeout`). That does not show how long it would go on |
| [`writers expiry`](0002-replay/results/writers-expiry.md) | A temporary credential (`AssumeRole`, 900 seconds, limited to one prefix) works with restic for B. It could not open the prefix of A, but A's `config` was already overwritten, so **that failure has no intact control and does not show isolation**. After its end the number of objects stayed the same while restic tried for 20 seconds. Only the number was compared, not each version, and the refusals of the storage were not recorded |
| [`gateway`](0002-replay/results/gateway.md) | rest-server with `--append-only --private-repos` refuses to overwrite a pack and `config`, to delete, and to open the repository of another user. It refuses a pack whose name is not the SHA-256 of its contents |
| [`dump`](0002-replay/results/dump.md) | The dump runs in its own process, restic reads a pipe. A dump that fails or is killed leaves no snapshot |
| [`metadata`](0002-replay/results/metadata.md) | **What the backup itself contains.** A user with `CAP_DAC_READ_SEARCH` stores the same as root, except `trusted.*` attributes: they are missing, with exit code 0. The backup ran with `-q`, so "no message" belongs to that option. The `engines` run has the same loss without `-q`, also with 0 and no message. With `CAP_SYS_ADMIN` too the attribute is there |
| [`engines`](0002-replay/results/engines.md) | **The comparison that decides [ADR 0002](../0002-backup-engines.md#what-the-metadata-comparison-shows).** One set, both engines, as root and with the rights of the agent, every command with its exit code and last messages. restic as root kept everything. kopia lost hard links, attributes, ACLs, the capability, the FIFO, the device and a file name, ended with 0 and counted 0 failures |
| [`route`](0002-replay/results/route.md) | A systemd unit with `CAP_DAC_READ_SEARCH` and `PrivateNetwork`. restic makes a repository, a complete backup of files that only root can read, and a full check, through a bridge to a proxy that allows one origin over TLS. The source is read-only and the staging directory has a limit. Without the proxy, by address, with `NO_PROXY`, by another name and over UDP the commands failed or were ended after 6 seconds. No recorder looked for packets. The proxy was stopped **before** a new command, not during a transfer. That command was still trying after 8 seconds |
| [`container`](0002-replay/results/container.md) | An ordinary user without capabilities, with `no-new-privileges`. Docker's default profile refuses new namespaces. With the calls named in the result allowed in addition, the isolation can be built, and restic makes a backup inside. A mount or a network namespace without a user namespace stays refused |

**What the replay does not show**

- `bridge.py` and the proxy are test tools, not Ark's. The container ran **without** the proxy, and the kernel had no AppArmor, which can refuse user namespaces by itself.
- The prune was killed once, at one place. A false index was not tried.
- MinIO is not Amazon S3. Its handling of the deletion of versions differs from [Amazon's documentation](https://docs.aws.amazon.com/AmazonS3/latest/API/API_DeleteObject.html), and other providers can differ in other ways.
- The dump was a stand-in, not a database.
- The list of recorded versions was used and then deleted with the run. The stored result has no version IDs.
- The `engines` run used repositories on the local disk, a small set on ext4, and restores as root. It did not look at sparse files, SELinux labels, other systems or a storage service.
- **The scripts belong into a sandbox of their own.** `prune.sh` ends restic by a pattern of its command line, and test passwords and keys of the test storage appear in arguments and files of the run.

## What the first runs did not record

A replay of parts 1 to 11 as they were is not possible. Missing are:

| Part | Missing |
| --- | --- |
| 1, 4, 5, 6 | How the changed data was made, the exact options for each timed run, cache and compression settings in every case, the comparison commands, the time of the interruption |
| 2, 11 | The script that made the metadata set, and the complete commands of the comparison |
| 3 | The version of `mc`, how MinIO was started, the policies as files, the version IDs, the times, how delete markers were treated, the recovery script |
| 8, 10 | The program that stood in for a dump, and a try to overwrite through the gateway |

- **Not replayed:** all timings and sizes, everything with kopia except the metadata, VersityGW, the storage outage, and damaged objects. Their numbers stand as observations of one day. The **memory of 307 to 336 MiB** belongs to a backup of 1 GB in 15,577 files on this machine, and says nothing about larger ones.
- **The choice of restic rests on part 2,** and that part is now replayed for both engines, with the [limits](../0002-backup-engines.md#what-the-metadata-comparison-shows) written there.

## Not run

- Amazon S3, Backblaze B2, Cloudflare R2, Wasabi, Ceph RGW, or any storage over a real network
- The end of a lock, and a lifecycle rule that removes old versions. The shortest default lock is one day
- Repositories larger than about 1 GB, and backups longer than 10 minutes
- kopia's repository server with its access rules
- Temporary credentials of any provider except MinIO. A proxy in front of Amazon S3
- Prune with a false index, and an interruption at each step of a prune
- `restic copy` between two storages, and redirects from one to the other
- Windows and macOS
- The database tools. `proxmox-backup-client`: see [Proxmox integration](../../integrations/proxmox.md)
