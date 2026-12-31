# Cold restore of two repositories that Ark made: debian, ceph

- Run 2026-12-31T14:16:38Z
- Machines: Debian GNU/Linux 13 (trixie), systemd 257 (257.13-1~deb13u1), image from `debian:13@sha256:db311a288aef4e4e0a3c2c1de9a948150774c7a16ac449fc117c899faff8902c`
- Kernel: Linux 7.0.0-44-generic x86_64. **Containers share the kernel of their host.** The host runs Ubuntu 24.04.4 LTS with Linux 7.0.0-44-generic and these security modules: lockdown,capability,landlock,yama,apparmor,bpf,ima,evm. The machines run privileged, so SELinux and AppArmor are untested
- Storage: ceph version 20.2.6 (93037348b1a1afd7601232d52dd4748e7f9c75f5) tentacle (stable), image `quay.io/ceph/ceph:v20.2.6@sha256:63c595a2a5f2734e809a4581fe797e0415e1c868888bc78fcd4c80ac2cc1909b`
- Docker 29.7.0, file system of the data ext4
- restic from `restic_0.20.0_linux_amd64.bz2`, published SHA-256 `0ccd9fa7885074a24603b051e01bf9bd8b5e45d6a1791e9d9887e9e9372107f7`

- Archive of Ark: `29cd2c5bf301624bfd03ce68edf283562abfa595f4793eca9c9784fc72052780`. **A release refuses all of this.** The approvals for restic and for this kind of storage are only in two test executables, `37f042a333af1bff47178aedec093ef12cd776e99728742375135ae9a6c9a681` in the place of `ark-server` in the unit, and `5d9a38d5de613562fcf439b36338033183bcf33383cf4522044910fe5523c313`, which runs the server with [this test](../../../../backend/internal/app/kit_drill_test.go)
- The storage of the drill speaks HTTP. A small proxy of the same test executable ends TLS in front of it, with a certificate of the drill. The machines know its address as `example.com`, the name that the storages have in the [compose file](../../../../deploy/compose/docker-compose.test.yml)

## kit-cold-restore

**The machine with Ark.** Ark gets a storage, its owner gets the kit and accepts it, and Ark makes `web` and `db` through its routes, its queue and the restic unit. Then restic backs up two folders with the daily passwords and the maintenance credential of Ark

```console
source$ cd / && tar -xzf /root/ark-linux-amd64.tar.gz && sha256sum --quiet -c SHA256SUMS && install -Dm 644 /root/public.crt /etc/ark/engine-ca.pem
groupadd --system ark && useradd --system -g ark ark && install -d -o ark -g ark -m 700 /kit && install -o ark -m 600 /root/given.json /kit/
install -m 755 /root/engine-test /usr/lib/ark/ark-server && install -m 755 /root/kit-test /usr/lib/ark/
systemctl daemon-reload && systemctl start ark-engine-create.socket && /usr/lib/ark/restic version
restic 0.20.0 compiled with go1.27.4 on linux/amd64
source$ systemd-run --quiet --wait --pipe --collect --uid ark --gid ark -E ARK_KIT_DRILL=/kit -E SSL_CERT_FILE=/etc/ark/engine-ca.pem -E 'ARK_TEST_DATABASE_URL=postgres://ark:ark@postgres:5432/ark?sslmode=disable' /usr/lib/ark/kit-test -test.run '^TestKitDrill$' -test.v
=== RUN   TestKitDrill
    kit_drill_test.go:68: web is ready with 2 key files at https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/web/
    kit_drill_test.go:68: db is ready with 2 key files at https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/db/
--- PASS: TestKitDrill (20.35s)
PASS
source$ mkdir -p /data/ark-replay; sudo() { "$@"; }; . /replay/lib.sh
for name in web db; do
  mkdir /srv/$name; files=/srv/$name/files; metadata_fixture $files; head -c 1M /dev/urandom > $files/origin; setfattr -n user.second -v kept $files/user
  mkdir $files/folder; setfattr -n user.note -v kept $files/folder; setfacl -d -m u:1234:rx $files/folder; chmod 750 $files/folder
done
secret > /root/custodian-key; truncate -s 4M /srv/db/files/vault.luks
cryptsetup luksFormat --batch-mode --type luks1 --pbkdf-force-iterations 1000 /srv/db/files/vault.luks /root/custodian-key
ls -lAb /srv/db/files
total 3164
-rw-r--r--+ 1 root root       4 Dec 31 14:17 acl
lrwxrwxrwx  1 root root       7 Dec 31 14:17 broken -> nowhere
-rw-r--r--  1 root root       2 Dec 31 14:17 byte\377
-rw-r--r--  1 root root   43432 Dec 31 14:17 capability
crw-r--r--  1 root root    1, 3 Dec 31 14:17 device
prw-r--r--  1 root root       0 Dec 31 14:17 fifo
drwxr-x---+ 2 root root    4096 Dec 31 14:17 folder
-rw-r--r--  2 root root       5 Dec 31 14:17 hard
-rw-r--r--  2 root root       5 Dec 31 14:17 hard2
-rw-r--r--  1 root root       2 Dec 31 14:17 line\nbreak
lrwxrwxrwx  1 root root       5 Dec 31 14:17 link -> owner
-rw-r--r--  1 root root 1048576 Dec 31 14:17 origin
-rw-------  1 1234 2345       6 Dec 31 14:17 owner
-rwsr-xr-x  1 root root       7 Dec 31 14:17 setuid
-rw-r--r--  1 root root 8388608 Dec 31 14:17 sparse
-rw-r--r--  1 root root       5 Feb  3  2024 time
-rw-r--r--  1 root root       8 Dec 31 14:17 trusted
-rw-r--r--  1 root root       5 Dec 31 14:17 user
-rw-r--r--  1 root root 4194304 Dec 31 14:17 vault.luks
source$ systemd-run --quiet --wait --pipe --collect -p NoNewPrivileges=yes -p 'CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_SYS_ADMIN' -E HOME=/root -E AWS_ACCESS_KEY_ID -E AWS_SECRET_ACCESS_KEY /usr/lib/ark/restic --cacert /etc/ark/engine-ca.pem -r s3:https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/web --password-file /kit/daily-web backup /srv/web
no parent snapshot found, will read all files

Files:          13 new,     0 changed,     0 unmodified
Dirs:            4 new,     0 changed,     0 unmodified
Added to the repository: 2.050 MiB (1.020 MiB stored)

processed 13 files, 9.041 MiB in 0:01
snapshot 85958681 saved
source$ systemd-run --quiet --wait --pipe --collect -p NoNewPrivileges=yes -p 'CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_SYS_ADMIN' -E HOME=/root -E AWS_ACCESS_KEY_ID -E AWS_SECRET_ACCESS_KEY /usr/lib/ark/restic --cacert /etc/ark/engine-ca.pem -r s3:https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/db --password-file /kit/daily-db backup /srv/db
no parent snapshot found, will read all files

Files:          14 new,     0 changed,     0 unmodified
Dirs:            4 new,     0 changed,     0 unmodified
Added to the repository: 4.051 MiB (2.987 MiB stored)

processed 14 files, 13.041 MiB in 0:00
snapshot 120ddb03 saved
```

**Ark is lost.** Both credentials of Ark are deleted and its machine is gone, at 14:17:04Z. Its files stay in a volume that only the comparison reads

**The inventory,** as Ark exported it. The copies of `config` and of the key files are cut short here

```console
{
  "organization": "org-1",
  "exported_at": "2026-12-31T14:17:00.793829Z",
  "guide": "https://github.com/LunarLabsLLC/Ark/blob/main/docs/recovery/restore-without-ark.md",
  "kit": {
    "id": "e89ea2de-b03b-4725-a8a0-f5146f912d8b",
    "generation": 1,
    "state": "accepted",
    "custodian_id": "cbcd8c6c-ed83-460d-9780-6767a85cdc84",
    "custodian": "Person-12",
    "delivered_at": "2026-12-31T14:16:42.147285Z",
    "accepted_at": "2026-12-31T14:16:42.159458Z",
    "account_holder": "Somebody at the desk",
    "duty": "I understand that whoever has this password can read every backup that this organization will ever make in repositories of this generation."
  },
  "restic": {
    "name": "restic",
    "version": "0.20.0",
    "sha256": "c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72"
  },
  "not_recorded": [
    "provider_encryption_key",
    "source_keys",
    "checkpoint",
    "last_cold_restore"
  ],
  "repositories": [
    {
      "repository": {
        "id": "d32c49c3-aae3-4503-a32e-965baa0dcc3e",
        "name": "web",
        "state": "ready",
        "problem": null,
        "storage_id": "2c90f3bd-98ff-4050-9296-a70ad5323c01",
        "storage": "Storage-9",
        "location": "https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/web/",
        "engine": "restic 0.20.0",
        "format_version": 2,
        "repository_id": "b96fd1b09640f513c639ce1b94ebde4a1aacd3746b8a31b9162b41a391b8b0d8",
        "generation": 1,
        "key_files": [
          {
            "name": "b5c2474a25c310c7733a1dc8ab12a59cde64194430d968001e71bd90d0c7585f",
            "role": "daily"
          },
          {
            "name": "8e9146cd1ef71328639f47394aade99548661fb596c747d5bd807ef925e696ce",
            "role": "recovery"
          }
        ],
        "unknown_key_files": [],
        "missing_key_files": [],
        "key_files_checked_at": "2026-12-31T14:16:51.61704Z",
        "created_by": "Person-12",
        "created_at": "2026-12-31T14:16:42.163324Z"
      },
      "provider": "ceph-drill",
      "region": "us-east-1",
      "config": "6w22lowj1uvfn0Ru…",
      "key_files": [
        {
          "name": "b5c2474a25c310c7733a1dc8ab12a59cde64194430d968001e71bd90d0c7585f",
          "role": "daily",
          "generation": null,
          "contents": "eyJjcmVhdGVkIjoi…"
        },
        {
          "name": "8e9146cd1ef71328639f47394aade99548661fb596c747d5bd807ef925e696ce",
          "role": "recovery",
          "generation": 1,
          "contents": "eyJjcmVhdGVkIjoi…"
        }
      ]
    },
    {
      "repository": {
        "id": "bc4a5991-70c0-4c0d-a3c7-95153b0acc2c",
        "name": "db",
        "state": "ready",
        "problem": null,
        "storage_id": "2c90f3bd-98ff-4050-9296-a70ad5323c01",
        "storage": "Storage-9",
        "location": "https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/db/",
        "engine": "restic 0.20.0",
        "format_version": 2,
        "repository_id": "a97144a1e40bacf85f9b25f27b0877156907c3fb000b68990e48acc2809c04a2",
        "generation": 1,
        "key_files": [
          {
            "name": "3abe610369987376bd7e6ab17e841f270c91596978a9d88c69edc26d2e6f4ff6",
            "role": "daily"
          },
          {
            "name": "5a243f5ee335af169d0cb2592e2a242cbcd3bb887908f6ebe9f77e70018ba196",
            "role": "recovery"
          }
        ],
        "unknown_key_files": [],
        "missing_key_files": [],
        "key_files_checked_at": "2026-12-31T14:17:00.786152Z",
        "created_by": "Person-12",
        "created_at": "2026-12-31T14:16:51.629717Z"
      },
      "provider": "ceph-drill",
      "region": "us-east-1",
      "config": "QCGsig5auyJSrmZ5…",
      "key_files": [
        {
          "name": "3abe610369987376bd7e6ab17e841f270c91596978a9d88c69edc26d2e6f4ff6",
          "role": "daily",
          "generation": null,
          "contents": "eyJjcmVhdGVkIjoi…"
        },
        {
          "name": "5a243f5ee335af169d0cb2592e2a242cbcd3bb887908f6ebe9f77e70018ba196",
          "role": "recovery",
          "generation": 1,
          "contents": "eyJjcmVhdGVkIjoi…"
        }
      ]
    }
  ]
}
```

**The empty machine,** started at 14:17:05Z, with a new credential that can only read. It runs the commands of [the page for this case](../../../../docs/recovery/restore-without-ark.md)

```console
empty$ cd /root
bunzip2 restic_0.20.0_linux_amd64.bz2
sha256sum restic_0.20.0_linux_amd64
install -m 755 restic_0.20.0_linux_amd64 /usr/local/bin/restic
c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72  restic_0.20.0_linux_amd64
```

**With the recovery password,** which is the only one on the machine

```console
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/web/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/recovery-password/web
restic --no-lock cat config
restic --no-lock snapshots
{
  "version": 2,
  "id": "b96fd1b09640f513c639ce1b94ebde4a1aacd3746b8a31b9162b41a391b8b0d8",
  "chunker_polynomial": "252911476eb4c9"
}
ID        Time                 Host        Tags        Paths     Size
--------------------------------------------------------------------------
85958681  2026-12-31 14:17:01  source                  /srv/web  9.041 MiB
--------------------------------------------------------------------------
Timestamps shown in local time
1 snapshots
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/web/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/recovery-password/web
restic --no-lock restore latest --target "$TARGET"
restoring snapshot 85958681 of [/srv/web] at 2026-12-31 14:17:01.234882747 +0000 UTC by root@source to /restored/recovery-password/web
Summary: Restored 21 files/dirs (9.041 MiB) in 0:00
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/db/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/recovery-password/db
restic --no-lock cat config
restic --no-lock snapshots
{
  "version": 2,
  "id": "a97144a1e40bacf85f9b25f27b0877156907c3fb000b68990e48acc2809c04a2",
  "chunker_polynomial": "2bc7d2f9e8608b"
}
ID        Time                 Host        Tags        Paths    Size
--------------------------------------------------------------------------
120ddb03  2026-12-31 14:17:02  source                  /srv/db  13.041 MiB
--------------------------------------------------------------------------
Timestamps shown in local time
1 snapshots
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/db/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/recovery-password/db
restic --no-lock restore latest --target "$TARGET"
restoring snapshot 120ddb03 of [/srv/db] at 2026-12-31 14:17:02.975609002 +0000 UTC by root@source to /restored/recovery-password/db
Summary: Restored 22 files/dirs (13.041 MiB) in 0:00
```

**With the daily passwords.** The recovery password and the cache of restic are deleted from the machine before

```console
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/web/' RESTIC_PASSWORD_FILE=daily-web AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/daily/web
restic --no-lock cat config
restic --no-lock snapshots
{
  "version": 2,
  "id": "b96fd1b09640f513c639ce1b94ebde4a1aacd3746b8a31b9162b41a391b8b0d8",
  "chunker_polynomial": "252911476eb4c9"
}
ID        Time                 Host        Tags        Paths     Size
--------------------------------------------------------------------------
85958681  2026-12-31 14:17:01  source                  /srv/web  9.041 MiB
--------------------------------------------------------------------------
Timestamps shown in local time
1 snapshots
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/web/' RESTIC_PASSWORD_FILE=daily-web AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/daily/web
restic --no-lock restore latest --target "$TARGET"
restoring snapshot 85958681 of [/srv/web] at 2026-12-31 14:17:01.234882747 +0000 UTC by root@source to /restored/daily/web
Summary: Restored 21 files/dirs (9.041 MiB) in 0:00
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/db/' RESTIC_PASSWORD_FILE=daily-db AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/daily/db
restic --no-lock cat config
restic --no-lock snapshots
{
  "version": 2,
  "id": "a97144a1e40bacf85f9b25f27b0877156907c3fb000b68990e48acc2809c04a2",
  "chunker_polynomial": "2bc7d2f9e8608b"
}
ID        Time                 Host        Tags        Paths    Size
--------------------------------------------------------------------------
120ddb03  2026-12-31 14:17:02  source                  /srv/db  13.041 MiB
--------------------------------------------------------------------------
Timestamps shown in local time
1 snapshots
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/db/' RESTIC_PASSWORD_FILE=daily-db AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/daily/db
restic --no-lock restore latest --target "$TARGET"
restoring snapshot 120ddb03 of [/srv/db] at 2026-12-31 14:17:02.975609002 +0000 UTC by root@source to /restored/daily/db
Summary: Restored 22 files/dirs (13.041 MiB) in 0:00
```

| Cold restore of two repositories that Ark made | Expected | Got | |
| --- | --- | --- | --- |
| state of systemd on the empty machine | running | running | same |
| restic, Ark, old sessions or data on the empty machine before the kit arrived | none | none | same |
| answers to the two credentials of Ark after the loss | 403 403  | 403 403  | same |
| checksum of restic is the one in the inventory | c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72 | c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72 | same |
| answers to the new credential when it writes an object and deletes `config` | 403 403 | 403 403 | same |
| web: roles of the key files in the inventory | daily, recovery | daily, recovery | same |
| web: key files at the storage are the ones in the inventory | 8e9146cd1ef71328639f47394aade99548661fb596c747d5bd807ef925e696ce, b5c2474a25c310c7733a1dc8ab12a59cde64194430d968001e71bd90d0c7585f | 8e9146cd1ef71328639f47394aade99548661fb596c747d5bd807ef925e696ce, b5c2474a25c310c7733a1dc8ab12a59cde64194430d968001e71bd90d0c7585f | same |
| web, recovery-password: ID of the repository is the one in the inventory | b96fd1b09640f513c639ce1b94ebde4a1aacd3746b8a31b9162b41a391b8b0d8 | b96fd1b09640f513c639ce1b94ebde4a1aacd3746b8a31b9162b41a391b8b0d8 | same |
| web, recovery-password: exit code of the restore | 0 | 0 | same |
| web, daily: ID of the repository is the one in the inventory | b96fd1b09640f513c639ce1b94ebde4a1aacd3746b8a31b9162b41a391b8b0d8 | b96fd1b09640f513c639ce1b94ebde4a1aacd3746b8a31b9162b41a391b8b0d8 | same |
| web, daily: exit code of the restore | 0 | 0 | same |
| db: roles of the key files in the inventory | daily, recovery | daily, recovery | same |
| db: key files at the storage are the ones in the inventory | 3abe610369987376bd7e6ab17e841f270c91596978a9d88c69edc26d2e6f4ff6, 5a243f5ee335af169d0cb2592e2a242cbcd3bb887908f6ebe9f77e70018ba196 | 3abe610369987376bd7e6ab17e841f270c91596978a9d88c69edc26d2e6f4ff6, 5a243f5ee335af169d0cb2592e2a242cbcd3bb887908f6ebe9f77e70018ba196 | same |
| db, recovery-password: ID of the repository is the one in the inventory | a97144a1e40bacf85f9b25f27b0877156907c3fb000b68990e48acc2809c04a2 | a97144a1e40bacf85f9b25f27b0877156907c3fb000b68990e48acc2809c04a2 | same |
| db, recovery-password: exit code of the restore | 0 | 0 | same |
| db, daily: ID of the repository is the one in the inventory | a97144a1e40bacf85f9b25f27b0877156907c3fb000b68990e48acc2809c04a2 | a97144a1e40bacf85f9b25f27b0877156907c3fb000b68990e48acc2809c04a2 | same |
| db, daily: exit code of the restore | 0 | 0 | same |
| one repository is not the other | yes | yes | same |

**With recovery-password**

`web`, source and restored, with the top directory and in both directions by [`compare.py`](../../compare.py):

| | Equal |
| --- | --- |
| entry with its name and type | 20 of 20 |
| contents | 13 of 13 |
| owner and group | 20 of 20 |
| mode, with setuid | 18 of 18 |
| time, to the nanosecond | 18 of 18 |
| target of a symbolic link | 2 of 2 |
| time of a symbolic link | 2 of 2 |
| hard link | 2 of 2 |
| links from outside the folder | none |
| device number | 1 of 1 |
| `user.*` attribute | 3 of 3 |
| `trusted.*` attribute | 1 of 1 |
| file capability | 1 of 1 |
| ACL | 1 of 1 |
| default ACL of a directory | 1 of 1 |
| every other attribute | none |

`db`, source and restored, with the top directory and in both directions by [`compare.py`](../../compare.py):

| | Equal |
| --- | --- |
| entry with its name and type | 21 of 21 |
| contents | 14 of 14 |
| owner and group | 21 of 21 |
| mode, with setuid | 19 of 19 |
| time, to the nanosecond | 19 of 19 |
| target of a symbolic link | 2 of 2 |
| time of a symbolic link | 2 of 2 |
| hard link | 2 of 2 |
| links from outside the folder | none |
| device number | 1 of 1 |
| `user.*` attribute | 3 of 3 |
| `trusted.*` attribute | 1 of 1 |
| file capability | 1 of 1 |
| ACL | 1 of 1 |
| default ACL of a directory | 1 of 1 |
| every other attribute | none |

| Restored with recovery-password | Expected | Got | |
| --- | --- | --- | --- |
| web: checks that found a difference to the source | none | none | same |
| db: checks that found a difference to the source | none | none | same |

**With daily**

`web`, source and restored, with the top directory and in both directions by [`compare.py`](../../compare.py):

| | Equal |
| --- | --- |
| entry with its name and type | 20 of 20 |
| contents | 13 of 13 |
| owner and group | 20 of 20 |
| mode, with setuid | 18 of 18 |
| time, to the nanosecond | 18 of 18 |
| target of a symbolic link | 2 of 2 |
| time of a symbolic link | 2 of 2 |
| hard link | 2 of 2 |
| links from outside the folder | none |
| device number | 1 of 1 |
| `user.*` attribute | 3 of 3 |
| `trusted.*` attribute | 1 of 1 |
| file capability | 1 of 1 |
| ACL | 1 of 1 |
| default ACL of a directory | 1 of 1 |
| every other attribute | none |

`db`, source and restored, with the top directory and in both directions by [`compare.py`](../../compare.py):

| | Equal |
| --- | --- |
| entry with its name and type | 21 of 21 |
| contents | 14 of 14 |
| owner and group | 21 of 21 |
| mode, with setuid | 19 of 19 |
| time, to the nanosecond | 19 of 19 |
| target of a symbolic link | 2 of 2 |
| time of a symbolic link | 2 of 2 |
| hard link | 2 of 2 |
| links from outside the folder | none |
| device number | 1 of 1 |
| `user.*` attribute | 3 of 3 |
| `trusted.*` attribute | 1 of 1 |
| file capability | 1 of 1 |
| ACL | 1 of 1 |
| default ACL of a directory | 1 of 1 |
| every other attribute | none |

| Restored with daily | Expected | Got | |
| --- | --- | --- | --- |
| web: checks that found a difference to the source | none | none | same |
| db: checks that found a difference to the source | none | none | same |
| the two sources are not equal to each other | yes | yes | same |

**One thing is missing at the storage,** and comes back from the inventory

```console
kit$ jq -r '.repositories[] | select(.repository.name == "web") | .config' inventory.json | base64 --decode > config
jq -r '.repositories[] | select(.repository.name == "web") | .key_files[] | select(.role == "recovery") | .contents' inventory.json | base64 --decode > recovery-key-file
sha256sum recovery-key-file
8e9146cd1ef71328639f47394aade99548661fb596c747d5bd807ef925e696ce  recovery-key-file
```

**Without the key file of the recovery password.** Nothing else is changed

```console
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/web/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/none/web
timeout 30 restic --no-cache --no-lock cat config
timeout 30 restic --no-cache --no-lock snapshots
Fatal: wrong password or no key found
Fatal: wrong password or no key found
[exit code 12]
```

**Without `config`.** Nothing else is changed

```console
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/web/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/none/web
timeout 30 restic --no-cache --no-lock cat config
timeout 30 restic --no-cache --no-lock snapshots
Fatal: repository does not exist: unable to open config file: Stat: The specified key does not exist.
Is there a repository at the following location?
s3:https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/web/
Fatal: repository does not exist: unable to open config file: Stat: The specified key does not exist.
Is there a repository at the following location?
s3:https://example.com:9000/ark-rtzyb2-debian-ceph/repositories/web/
[exit code 10]
```

| Missing | Expected | Got | |
| --- | --- | --- | --- |
| the checksum of the key file is its name | 8e9146cd1ef71328639f47394aade99548661fb596c747d5bd807ef925e696ce | 8e9146cd1ef71328639f47394aade99548661fb596c747d5bd807ef925e696ce | same |
| the key file of the recovery password: exit code | 12 | 12 | same |
| the key file of the recovery password: the message names it | wrong password or no key found | wrong password or no key found | same |
| the key file, put back from the inventory, there again: exit code | 0 | 0 | same |
| `config`: exit code | 10 | 10 | same |
| `config`: the message names it | repository does not exist | repository does not exist | same |
| `config`, put back from the inventory, there again: exit code | 0 | 0 | same |

Differences: 0
