Run 2026-12-29T09:20:07Z, Linux 6.18.60-instabox x86_64, systemd 257 (257.13-1~deb13u1), file system ext4, Python 3.13.5.

- restic 0.20.0 compiled with go1.27.4 on linux/amd64, SHA-256 of the program `c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72`
- kopia 0.23.1 build: 72ec08fd8edb86c67ed27099bf1b955e1f308ffa from: kopia/kopia, SHA-256 of the program `e306c3d48b47756912928738241baffe68d1a8a16ab804ab3fbabd725a61df7f`

Each command ran in its own systemd unit with `NoNewPrivileges` and without a network. `-root` made the backup as root with CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_FSETID CAP_MKNOD CAP_SETFCAP CAP_SETGID CAP_SETUID CAP_SYS_ADMIN. `-agent` made it as `nobody` with only CAP_DAC_READ_SEARCH. Every restore ran as root with the rights of `-root`.

| Run | Command | Exit code | Last messages |
| --- | --- | --- | --- |
| restic-root | `restic init -q` | 0 | none |
| restic-root | `restic backup source` | 0 | none |
| restic-root | `restic restore latest:source --target restic-root/restored` | 0 | none |
| kopia-root | `kopia repository create filesystem --path kopia-root/repository` | 0 | NOTE: Kopia will perform quick maintenance of the repository automatically every 1h0m0s and full maintenance every 24h0m0s when running as root@instabox-ark-build. See https://kopia.io/docs/advanced/maintenance/ for more information. |
| kopia-root | `kopia snapshot create --json source` | 0 | Cleaning up old index blobs which have already been compacted... Cleaned up 0 logs. Finished full maintenance. |
| kopia-root | `kopia restore kb93687f1f96647c153cee860f98558d2 kopia-root/restored` | 0 | Restoring to local filesystem (kopia-root/restored) with parallelism=8... Restored 12 files, 2 directories and 2 symbolic links (8.4 MB). |
| restic-agent | `restic init -q` | 0 | none |
| restic-agent | `restic backup source` | 0 | none |
| restic-agent | `restic restore latest:source --target restic-agent/restored` | 0 | none |
| kopia-agent | `kopia repository create filesystem --path kopia-agent/repository` | 0 | NOTE: Kopia will perform quick maintenance of the repository automatically every 1h0m0s and full maintenance every 24h0m0s when running as nobody@instabox-ark-build. See https://kopia.io/docs/advanced/maintenance/ for more information. |
| kopia-agent | `kopia snapshot create --json source` | 0 | Cleaning up old index blobs which have already been compacted... Cleaned up 0 logs. Finished full maintenance. |
| kopia-agent | `kopia restore k3666de781b1e8ebd70a56fb368b06b1f kopia-agent/restored` | 0 | Restoring to local filesystem (kopia-agent/restored) with parallelism=8... Restored 12 files, 2 directories and 2 symbolic links (8.4 MB). |

Kept after the restore, compared with the source by `engines.py`:

| | restic, root | kopia, root | restic, agent | kopia, agent |
| --- | --- | --- | --- | --- |
| entry with its name and type | 17 of 17 | 14 of 17: not `byte\xff`, `device`, `fifo` | 17 of 17 | 14 of 17: not `byte\xff`, `device`, `fifo` |
| contents | 12 of 12 | 11 of 12: not `byte\xff` | 12 of 12 | 11 of 12: not `byte\xff` |
| owner and group | 17 of 17 | 14 of 17: not `byte\xff`, `device`, `fifo` | 17 of 17 | 14 of 17: not `byte\xff`, `device`, `fifo` |
| mode, with setuid | 15 of 15 | 12 of 15: not `byte\xff`, `device`, `fifo` | 15 of 15 | 12 of 15: not `byte\xff`, `device`, `fifo` |
| time, to the nanosecond | 15 of 15 | 12 of 15: not `byte\xff`, `device`, `fifo` | 15 of 15 | 12 of 15: not `byte\xff`, `device`, `fifo` |
| target of a symbolic link | 2 of 2 | 2 of 2 | 2 of 2 | 2 of 2 |
| time of a symbolic link | 2 of 2 | 0 of 2 | 2 of 2 | 0 of 2 |
| hard link | 2 of 2 | 0 of 2 | 2 of 2 | 0 of 2 |
| device number | 1 of 1 | 0 of 1 | 1 of 1 | 0 of 1 |
| `user.*` attribute | 2 of 2 | 0 of 2 | 2 of 2 | 0 of 2 |
| `trusted.*` attribute | 1 of 1 | 0 of 1 | 0 of 1 | 0 of 1 |
| file capability | 1 of 1 | 0 of 1 | 1 of 1 | 0 of 1 |
| ACL | 1 of 1 | 0 of 1 | 1 of 1 | 0 of 1 |
| default ACL of a directory | 1 of 1 | 0 of 1 | 1 of 1 | 0 of 1 |
| names that the source does not have | none | `byte�` | none | `byte�` |

Summary of the kopia snapshots, as kopia wrote it:

- kopia-root: `{"size":8432089,"files":12,"symlinks":2,"dirs":2,"maxTime":"2026-12-29T09:20:06.840224399Z","numFailed":0}`
- kopia-agent: `{"size":8432089,"files":12,"symlinks":2,"dirs":2,"maxTime":"2026-12-29T09:20:06.840224399Z","numFailed":0}`

| What ADR 0002 relies on | Expected | Got | |
| --- | --- | --- | --- |
| restic, root: hard link | 2 of 2 | 2 of 2 | same |
| kopia, root: hard link | 0 of 2 | 0 of 2 | same |
| restic, root: `user.*` attribute | 2 of 2 | 2 of 2 | same |
| kopia, root: `user.*` attribute | 0 of 2 | 0 of 2 | same |
| restic, root: file capability | 1 of 1 | 1 of 1 | same |
| kopia, root: file capability | 0 of 1 | 0 of 1 | same |
| restic, root: ACL | 1 of 1 | 1 of 1 | same |
| kopia, root: ACL | 0 of 1 | 0 of 1 | same |
| restic, root: device number | 1 of 1 | 1 of 1 | same |
| kopia, root: device number | 0 of 1 | 0 of 1 | same |
| kopia, root: errors and ignored errors in the summary of the snapshot | 0 0 | 0 0 | same |
| kopia, root: messages that name a file or a kind of file it left out | 0 | 0 | same |
| options of kopia for attributes, ACLs or hard links | 0 | 0 | same |

Differences: 0
