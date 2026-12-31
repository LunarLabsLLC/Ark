# Cold restore of two repositories that Ark made: fedora, minio

- Run 2026-12-31T14:19:55Z
- Machines: Fedora Linux 45 (Container Image), systemd 262 (262.2-1.fc45), image from `fedora:45@sha256:a7d72ba2745b100a3351087472e5ee7b2450af7cf331e7673007e3817612839c`
- Kernel: Linux 7.0.0-44-generic x86_64. **Containers share the kernel of their host.** The host runs Ubuntu 24.04.4 LTS with Linux 7.0.0-44-generic and these security modules: lockdown,capability,landlock,yama,apparmor,bpf,ima,evm. The machines run privileged, so SELinux and AppArmor are untested
- Storage: minio version RELEASE.2026-12-21T00-09-29Z (commit-id=5202b624ab7ae8aea72f1eb8ec60040f5a176ab4), image `cgr.dev/chainguard/minio@sha256:a983f12acfd924339915814eac52147034055aaf58d3f1374f1f51dd4a1bc8e9`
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
    kit_drill_test.go:68: web is ready with 2 key files at https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/web/
    kit_drill_test.go:68: db is ready with 2 key files at https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/db/
--- PASS: TestKitDrill (17.35s)
PASS
source$ mkdir -p /data/ark-replay; sudo() { "$@"; }; . /replay/lib.sh
for name in web db; do
  mkdir /srv/$name; files=/srv/$name/files; metadata_fixture $files; head -c 1M /dev/urandom > $files/origin; setfattr -n user.second -v kept $files/user
  mkdir $files/folder; setfattr -n user.note -v kept $files/folder; setfacl -d -m u:1234:rx $files/folder; chmod 750 $files/folder
done
secret > /root/custodian-key; truncate -s 4M /srv/db/files/vault.luks
cryptsetup luksFormat --batch-mode --type luks1 --pbkdf-force-iterations 1000 /srv/db/files/vault.luks /root/custodian-key
ls -lAb /srv/db/files
total 3156
-rw-r--r--+ 1 root root       4 Dec 31 14:20 acl
lrwxrwxrwx  1 root root       7 Dec 31 14:20 broken -> nowhere
-rw-r--r--  1 root root       2 Dec 31 14:20 byte\377
-rw-r--r--  1 root root   36424 Dec 31 14:20 capability
crw-r--r--  1 root root    1, 3 Dec 31 14:20 device
prw-r--r--  1 root root       0 Dec 31 14:20 fifo
drwxr-x---+ 2 root root    4096 Dec 31 14:20 folder
-rw-r--r--  2 root root       5 Dec 31 14:20 hard
-rw-r--r--  2 root root       5 Dec 31 14:20 hard2
-rw-r--r--  1 root root       2 Dec 31 14:20 line\nbreak
lrwxrwxrwx  1 root root       5 Dec 31 14:20 link -> owner
-rw-r--r--  1 root root 1048576 Dec 31 14:20 origin
-rw-------  1 1234 2345       6 Dec 31 14:20 owner
-rwsr-xr-x  1 root root       7 Dec 31 14:20 setuid
-rw-r--r--  1 root root 8388608 Dec 31 14:20 sparse
-rw-r--r--  1 root root       5 Feb  3  2024 time
-rw-r--r--  1 root root       8 Dec 31 14:20 trusted
-rw-r--r--  1 root root       5 Dec 31 14:20 user
-rw-r--r--  1 root root 4194304 Dec 31 14:20 vault.luks
source$ systemd-run --quiet --wait --pipe --collect -p NoNewPrivileges=yes -p 'CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_SYS_ADMIN' -E HOME=/root -E AWS_ACCESS_KEY_ID -E AWS_SECRET_ACCESS_KEY /usr/lib/ark/restic --cacert /etc/ark/engine-ca.pem -r s3:https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/web --password-file /kit/daily-web backup /srv/web
no parent snapshot found, will read all files

Files:          13 new,     0 changed,     0 unmodified
Dirs:            4 new,     0 changed,     0 unmodified
Added to the repository: 2.043 MiB (1.018 MiB stored)

processed 13 files, 9.035 MiB in 0:00
snapshot a0a6c61b saved
source$ systemd-run --quiet --wait --pipe --collect -p NoNewPrivileges=yes -p 'CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_SYS_ADMIN' -E HOME=/root -E AWS_ACCESS_KEY_ID -E AWS_SECRET_ACCESS_KEY /usr/lib/ark/restic --cacert /etc/ark/engine-ca.pem -r s3:https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/db --password-file /kit/daily-db backup /srv/db
no parent snapshot found, will read all files

Files:          14 new,     0 changed,     0 unmodified
Dirs:            4 new,     0 changed,     0 unmodified
Added to the repository: 4.044 MiB (2.986 MiB stored)

processed 14 files, 13.035 MiB in 0:01
snapshot 6c90b021 saved
```

**Ark is lost.** Both credentials of Ark are disabled and its machine is gone, at 14:20:25Z. Its files stay in a volume that only the comparison reads

**The inventory,** as Ark exported it. The copies of `config` and of the key files are cut short here

```console
{
  "organization": "org-1",
  "exported_at": "2026-12-31T14:20:20.926609Z",
  "guide": "https://github.com/LunarLabsLLC/Ark/blob/main/docs/recovery/restore-without-ark.md",
  "kit": {
    "id": "0e2dab66-38c5-4895-aefe-b7cbff1fe691",
    "generation": 1,
    "state": "accepted",
    "custodian_id": "45846941-cfea-4f47-80c3-cd85fc0df0b4",
    "custodian": "Person-12",
    "delivered_at": "2026-12-31T14:20:04.858911Z",
    "accepted_at": "2026-12-31T14:20:04.865808Z",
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
        "id": "32532b30-6dbb-401b-a75a-688191b42fc8",
        "name": "web",
        "state": "ready",
        "problem": null,
        "storage_id": "9f3df878-72b5-4dd9-b1c2-3ce4a5d2a1e4",
        "storage": "Storage-9",
        "location": "https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/web/",
        "engine": "restic 0.20.0",
        "format_version": 2,
        "repository_id": "071976cb7395f00cfb3dbe97529e28650fa1e9d5d75e749ebd620db3bb20e519",
        "generation": 1,
        "key_files": [
          {
            "name": "49a1d9b9d5bc7dcbe990c74bb444149629ca25179f29a483df547935ec5e2d70",
            "role": "daily"
          },
          {
            "name": "63d3b421be5ec743392338f9c09aaac89a1848b1b95f798be4a7668ad4f6d07c",
            "role": "recovery"
          }
        ],
        "unknown_key_files": [],
        "missing_key_files": [],
        "key_files_checked_at": "2026-12-31T14:20:12.936961Z",
        "created_by": "Person-12",
        "created_at": "2026-12-31T14:20:04.868319Z"
      },
      "provider": "minio-drill",
      "region": "us-east-1",
      "config": "DzAKIO/YBn1GXsKO…",
      "key_files": [
        {
          "name": "49a1d9b9d5bc7dcbe990c74bb444149629ca25179f29a483df547935ec5e2d70",
          "role": "daily",
          "generation": null,
          "contents": "eyJjcmVhdGVkIjoi…"
        },
        {
          "name": "63d3b421be5ec743392338f9c09aaac89a1848b1b95f798be4a7668ad4f6d07c",
          "role": "recovery",
          "generation": 1,
          "contents": "eyJjcmVhdGVkIjoi…"
        }
      ]
    },
    {
      "repository": {
        "id": "5caef829-1e3c-4a97-8dfe-6cf0ac8ec152",
        "name": "db",
        "state": "ready",
        "problem": null,
        "storage_id": "9f3df878-72b5-4dd9-b1c2-3ce4a5d2a1e4",
        "storage": "Storage-9",
        "location": "https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/db/",
        "engine": "restic 0.20.0",
        "format_version": 2,
        "repository_id": "5ee04915da0deda70e12776e29cc2f57da91f38b3a26e945dfcfb4095b1113d6",
        "generation": 1,
        "key_files": [
          {
            "name": "de0ca4bd2bb8c764571eaa2a4f3654262f6816613f4dca5437c860165d15b3c9",
            "role": "daily"
          },
          {
            "name": "d76f202683a46e7413cb243bfbd23826e91408b59c4dc21e3bbd65eb7bd008fb",
            "role": "recovery"
          }
        ],
        "unknown_key_files": [],
        "missing_key_files": [],
        "key_files_checked_at": "2026-12-31T14:20:20.921854Z",
        "created_by": "Person-12",
        "created_at": "2026-12-31T14:20:12.942585Z"
      },
      "provider": "minio-drill",
      "region": "us-east-1",
      "config": "oDzHVd+QlwHdReTa…",
      "key_files": [
        {
          "name": "de0ca4bd2bb8c764571eaa2a4f3654262f6816613f4dca5437c860165d15b3c9",
          "role": "daily",
          "generation": null,
          "contents": "eyJjcmVhdGVkIjoi…"
        },
        {
          "name": "d76f202683a46e7413cb243bfbd23826e91408b59c4dc21e3bbd65eb7bd008fb",
          "role": "recovery",
          "generation": 1,
          "contents": "eyJjcmVhdGVkIjoi…"
        }
      ]
    }
  ]
}
```

**The empty machine,** started at 14:20:28Z, with a new credential that can only read. It runs the commands of [the page for this case](../../../../docs/recovery/restore-without-ark.md)

```console
empty$ cd /root
bunzip2 restic_0.20.0_linux_amd64.bz2
sha256sum restic_0.20.0_linux_amd64
install -m 755 restic_0.20.0_linux_amd64 /usr/local/bin/restic
c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72  restic_0.20.0_linux_amd64
```

**With the recovery password,** which is the only one on the machine

```console
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/web/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/recovery-password/web
restic --no-lock cat config
restic --no-lock snapshots
{
  "version": 2,
  "id": "071976cb7395f00cfb3dbe97529e28650fa1e9d5d75e749ebd620db3bb20e519",
  "chunker_polynomial": "3706595bce8b93"
}
ID        Time                 Host        Tags        Paths     Size
--------------------------------------------------------------------------
a0a6c61b  2026-12-31 14:20:21  source                  /srv/web  9.035 MiB
--------------------------------------------------------------------------
Timestamps shown in local time
1 snapshots
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/web/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/recovery-password/web
restic --no-lock restore latest --target "$TARGET"
restoring snapshot a0a6c61b of [/srv/web] at 2026-12-31 14:20:21.299428975 +0000 UTC by root@source to /restored/recovery-password/web
Summary: Restored 21 files/dirs (9.035 MiB) in 0:00
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/db/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/recovery-password/db
restic --no-lock cat config
restic --no-lock snapshots
{
  "version": 2,
  "id": "5ee04915da0deda70e12776e29cc2f57da91f38b3a26e945dfcfb4095b1113d6",
  "chunker_polynomial": "395197bb0dfe15"
}
ID        Time                 Host        Tags        Paths    Size
--------------------------------------------------------------------------
6c90b021  2026-12-31 14:20:22  source                  /srv/db  13.035 MiB
--------------------------------------------------------------------------
Timestamps shown in local time
1 snapshots
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/db/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/recovery-password/db
restic --no-lock restore latest --target "$TARGET"
restoring snapshot 6c90b021 of [/srv/db] at 2026-12-31 14:20:22.126857854 +0000 UTC by root@source to /restored/recovery-password/db
Summary: Restored 22 files/dirs (13.035 MiB) in 0:00
```

**With the daily passwords.** The recovery password and the cache of restic are deleted from the machine before

```console
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/web/' RESTIC_PASSWORD_FILE=daily-web AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/daily/web
restic --no-lock cat config
restic --no-lock snapshots
{
  "version": 2,
  "id": "071976cb7395f00cfb3dbe97529e28650fa1e9d5d75e749ebd620db3bb20e519",
  "chunker_polynomial": "3706595bce8b93"
}
ID        Time                 Host        Tags        Paths     Size
--------------------------------------------------------------------------
a0a6c61b  2026-12-31 14:20:21  source                  /srv/web  9.035 MiB
--------------------------------------------------------------------------
Timestamps shown in local time
1 snapshots
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/web/' RESTIC_PASSWORD_FILE=daily-web AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/daily/web
restic --no-lock restore latest --target "$TARGET"
restoring snapshot a0a6c61b of [/srv/web] at 2026-12-31 14:20:21.299428975 +0000 UTC by root@source to /restored/daily/web
Summary: Restored 21 files/dirs (9.035 MiB) in 0:00
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/db/' RESTIC_PASSWORD_FILE=daily-db AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/daily/db
restic --no-lock cat config
restic --no-lock snapshots
{
  "version": 2,
  "id": "5ee04915da0deda70e12776e29cc2f57da91f38b3a26e945dfcfb4095b1113d6",
  "chunker_polynomial": "395197bb0dfe15"
}
ID        Time                 Host        Tags        Paths    Size
--------------------------------------------------------------------------
6c90b021  2026-12-31 14:20:22  source                  /srv/db  13.035 MiB
--------------------------------------------------------------------------
Timestamps shown in local time
1 snapshots
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/db/' RESTIC_PASSWORD_FILE=daily-db AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/daily/db
restic --no-lock restore latest --target "$TARGET"
restoring snapshot 6c90b021 of [/srv/db] at 2026-12-31 14:20:22.126857854 +0000 UTC by root@source to /restored/daily/db
Summary: Restored 22 files/dirs (13.035 MiB) in 0:00
```

| Cold restore of two repositories that Ark made | Expected | Got | |
| --- | --- | --- | --- |
| state of systemd on the empty machine | running | running | same |
| restic, Ark, old sessions or data on the empty machine before the kit arrived | none | none | same |
| answers to the two credentials of Ark after the loss | 403 403  | 403 403  | same |
| checksum of restic is the one in the inventory | c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72 | c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72 | same |
| answers to the new credential when it writes an object and deletes `config` | 403 403 | 403 403 | same |
| web: roles of the key files in the inventory | daily, recovery | daily, recovery | same |
| web: key files at the storage are the ones in the inventory | 49a1d9b9d5bc7dcbe990c74bb444149629ca25179f29a483df547935ec5e2d70, 63d3b421be5ec743392338f9c09aaac89a1848b1b95f798be4a7668ad4f6d07c | 49a1d9b9d5bc7dcbe990c74bb444149629ca25179f29a483df547935ec5e2d70, 63d3b421be5ec743392338f9c09aaac89a1848b1b95f798be4a7668ad4f6d07c | same |
| web, recovery-password: ID of the repository is the one in the inventory | 071976cb7395f00cfb3dbe97529e28650fa1e9d5d75e749ebd620db3bb20e519 | 071976cb7395f00cfb3dbe97529e28650fa1e9d5d75e749ebd620db3bb20e519 | same |
| web, recovery-password: exit code of the restore | 0 | 0 | same |
| web, daily: ID of the repository is the one in the inventory | 071976cb7395f00cfb3dbe97529e28650fa1e9d5d75e749ebd620db3bb20e519 | 071976cb7395f00cfb3dbe97529e28650fa1e9d5d75e749ebd620db3bb20e519 | same |
| web, daily: exit code of the restore | 0 | 0 | same |
| db: roles of the key files in the inventory | daily, recovery | daily, recovery | same |
| db: key files at the storage are the ones in the inventory | d76f202683a46e7413cb243bfbd23826e91408b59c4dc21e3bbd65eb7bd008fb, de0ca4bd2bb8c764571eaa2a4f3654262f6816613f4dca5437c860165d15b3c9 | d76f202683a46e7413cb243bfbd23826e91408b59c4dc21e3bbd65eb7bd008fb, de0ca4bd2bb8c764571eaa2a4f3654262f6816613f4dca5437c860165d15b3c9 | same |
| db, recovery-password: ID of the repository is the one in the inventory | 5ee04915da0deda70e12776e29cc2f57da91f38b3a26e945dfcfb4095b1113d6 | 5ee04915da0deda70e12776e29cc2f57da91f38b3a26e945dfcfb4095b1113d6 | same |
| db, recovery-password: exit code of the restore | 0 | 0 | same |
| db, daily: ID of the repository is the one in the inventory | 5ee04915da0deda70e12776e29cc2f57da91f38b3a26e945dfcfb4095b1113d6 | 5ee04915da0deda70e12776e29cc2f57da91f38b3a26e945dfcfb4095b1113d6 | same |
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
63d3b421be5ec743392338f9c09aaac89a1848b1b95f798be4a7668ad4f6d07c  recovery-key-file
```

**Without the key file of the recovery password.** Nothing else is changed

```console
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/web/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/none/web
timeout 30 restic --no-cache --no-lock cat config
timeout 30 restic --no-cache --no-lock snapshots
Fatal: wrong password or no key found
Fatal: wrong password or no key found
[exit code 12]
```

**Without `config`.** Nothing else is changed

```console
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/web/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/none/web
timeout 30 restic --no-cache --no-lock cat config
timeout 30 restic --no-cache --no-lock snapshots
Fatal: repository does not exist: unable to open config file: Stat: The specified key does not exist.
Is there a repository at the following location?
s3:https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/web/
Fatal: repository does not exist: unable to open config file: Stat: The specified key does not exist.
Is there a repository at the following location?
s3:https://example.com:9000/ark-wo2fsn-fedora-minio/repositories/web/
[exit code 10]
```

| Missing | Expected | Got | |
| --- | --- | --- | --- |
| the checksum of the key file is its name | 63d3b421be5ec743392338f9c09aaac89a1848b1b95f798be4a7668ad4f6d07c | 63d3b421be5ec743392338f9c09aaac89a1848b1b95f798be4a7668ad4f6d07c | same |
| the key file of the recovery password: exit code | 12 | 12 | same |
| the key file of the recovery password: the message names it | wrong password or no key found | wrong password or no key found | same |
| the key file, put back from the inventory, there again: exit code | 0 | 0 | same |
| `config`: exit code | 10 | 10 | same |
| `config`: the message names it | repository does not exist | repository does not exist | same |
| `config`, put back from the inventory, there again: exit code | 0 | 0 | same |

Differences: 0
