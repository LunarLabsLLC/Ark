# Cold restore of two repositories that Ark made: ubuntu, versitygw

- Run 2026-12-31T14:17:38Z
- Machines: Ubuntu 26.04.1 LTS, systemd 259 (259.9-0ubuntu0.1), image from `ubuntu:26.04@sha256:a8417def3fc37c2d8cf513fe69ef871d415a45a27847779fae461c5047710edd`
- Kernel: Linux 7.0.0-44-generic x86_64. **Containers share the kernel of their host.** The host runs Ubuntu 24.04.4 LTS with Linux 7.0.0-44-generic and these security modules: lockdown,capability,landlock,yama,apparmor,bpf,ima,evm. The machines run privileged, so SELinux and AppArmor are untested
- Storage: VersityGW v1.12.0, image `versity/versitygw:v1.12.0@sha256:6c597c8e9f7aa4ea25ebc1c414349949d1b385a08eac84705e1ec2a876bb8158`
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
    kit_drill_test.go:68: web is ready with 2 key files at https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/web/
    kit_drill_test.go:68: db is ready with 2 key files at https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/db/
--- PASS: TestKitDrill (16.40s)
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
-rw-r--r--+ 1 root root       4 Dec 31 14:17 acl
lrwxrwxrwx  1 root root       7 Dec 31 14:17 broken -> nowhere
-rw-r--r--  1 root root       2 Dec 31 14:17 byte\377
-rw-r--r--+ 1 root root   35288 Dec 31 14:17 capability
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
-rw-r--r--+ 1 root root       8 Dec 31 14:17 trusted
-rw-r--r--+ 1 root root       5 Dec 31 14:17 user
-rw-r--r--  1 root root 4194304 Dec 31 14:17 vault.luks
source$ systemd-run --quiet --wait --pipe --collect -p NoNewPrivileges=yes -p 'CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_SYS_ADMIN' -E HOME=/root -E AWS_ACCESS_KEY_ID -E AWS_SECRET_ACCESS_KEY /usr/lib/ark/restic --cacert /etc/ark/engine-ca.pem -r s3:https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/web --password-file /kit/daily-web backup /srv/web
no parent snapshot found, will read all files

Files:          13 new,     0 changed,     0 unmodified
Dirs:            4 new,     0 changed,     0 unmodified
Added to the repository: 2.042 MiB (1.015 MiB stored)

processed 13 files, 9.034 MiB in 0:01
snapshot c36bdbac saved
source$ systemd-run --quiet --wait --pipe --collect -p NoNewPrivileges=yes -p 'CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_SYS_ADMIN' -E HOME=/root -E AWS_ACCESS_KEY_ID -E AWS_SECRET_ACCESS_KEY /usr/lib/ark/restic --cacert /etc/ark/engine-ca.pem -r s3:https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/db --password-file /kit/daily-db backup /srv/db
no parent snapshot found, will read all files

Files:          14 new,     0 changed,     0 unmodified
Dirs:            4 new,     0 changed,     0 unmodified
Added to the repository: 4.043 MiB (2.983 MiB stored)

processed 14 files, 13.034 MiB in 0:00
snapshot a2d8abcb saved
```

**Ark is lost.** Both credentials of Ark are deleted and its machine is gone, at 14:18:00Z. Its files stay in a volume that only the comparison reads

**The inventory,** as Ark exported it. The copies of `config` and of the key files are cut short here

```console
{
  "organization": "org-1",
  "exported_at": "2026-12-31T14:17:56.857748Z",
  "guide": "https://github.com/LunarLabsLLC/Ark/blob/main/docs/recovery/restore-without-ark.md",
  "kit": {
    "id": "4e9180e6-3a33-4b3a-b76d-afc8b1f4d591",
    "generation": 1,
    "state": "accepted",
    "custodian_id": "6d20cc98-fcc0-4859-bde1-b52d5095a9e8",
    "custodian": "Person-12",
    "delivered_at": "2026-12-31T14:17:41.626585Z",
    "accepted_at": "2026-12-31T14:17:41.639958Z",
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
        "id": "c654ac34-61cf-4b06-8a42-6b2e4b3eb216",
        "name": "web",
        "state": "ready",
        "problem": null,
        "storage_id": "c270623e-662d-4d8f-95c0-d8af711ec73f",
        "storage": "Storage-9",
        "location": "https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/web/",
        "engine": "restic 0.20.0",
        "format_version": 2,
        "repository_id": "63177db6012129550fc11a477b9bd019dc71e124e0d12cb872aeada648dfec1d",
        "generation": 1,
        "key_files": [
          {
            "name": "ebe47553147f59eda5d3b31ae2d260088c013baef9dab7ce59a28715ab8d3ef9",
            "role": "daily"
          },
          {
            "name": "076e552c1d54cb0f5d8f5efac1b85f11c4299ffc26a75d99a58da2ed53bdb183",
            "role": "recovery"
          }
        ],
        "unknown_key_files": [],
        "missing_key_files": [],
        "key_files_checked_at": "2026-12-31T14:17:49.322514Z",
        "created_by": "Person-12",
        "created_at": "2026-12-31T14:17:41.644108Z"
      },
      "provider": "versitygw-drill",
      "region": "us-east-1",
      "config": "96z/Cm2AHQUiR3TI…",
      "key_files": [
        {
          "name": "ebe47553147f59eda5d3b31ae2d260088c013baef9dab7ce59a28715ab8d3ef9",
          "role": "daily",
          "generation": null,
          "contents": "eyJjcmVhdGVkIjoi…"
        },
        {
          "name": "076e552c1d54cb0f5d8f5efac1b85f11c4299ffc26a75d99a58da2ed53bdb183",
          "role": "recovery",
          "generation": 1,
          "contents": "eyJjcmVhdGVkIjoi…"
        }
      ]
    },
    {
      "repository": {
        "id": "6f0d8684-6aa1-42fe-9a8b-695d9cbd60c4",
        "name": "db",
        "state": "ready",
        "problem": null,
        "storage_id": "c270623e-662d-4d8f-95c0-d8af711ec73f",
        "storage": "Storage-9",
        "location": "https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/db/",
        "engine": "restic 0.20.0",
        "format_version": 2,
        "repository_id": "65ac4b4dea89874fa63f59de90e38effcef4867f24363b021f0d279f711330a9",
        "generation": 1,
        "key_files": [
          {
            "name": "6a137a02cbff9c8f670fd2a527033ccdfb1dd77bcc690d0590ea056c772ea2f0",
            "role": "daily"
          },
          {
            "name": "a53d93373d0e6d289f631a88a3d1704febc6d32610005ed19f395358b4be5619",
            "role": "recovery"
          }
        ],
        "unknown_key_files": [],
        "missing_key_files": [],
        "key_files_checked_at": "2026-12-31T14:17:56.851479Z",
        "created_by": "Person-12",
        "created_at": "2026-12-31T14:17:49.333626Z"
      },
      "provider": "versitygw-drill",
      "region": "us-east-1",
      "config": "suuRc1sZN4BFDdSO…",
      "key_files": [
        {
          "name": "6a137a02cbff9c8f670fd2a527033ccdfb1dd77bcc690d0590ea056c772ea2f0",
          "role": "daily",
          "generation": null,
          "contents": "eyJjcmVhdGVkIjoi…"
        },
        {
          "name": "a53d93373d0e6d289f631a88a3d1704febc6d32610005ed19f395358b4be5619",
          "role": "recovery",
          "generation": 1,
          "contents": "eyJjcmVhdGVkIjoi…"
        }
      ]
    }
  ]
}
```

**The empty machine,** started at 14:18:01Z, with a new credential that can only read. It runs the commands of [the page for this case](../../../../docs/recovery/restore-without-ark.md)

```console
empty$ cd /root
bunzip2 restic_0.20.0_linux_amd64.bz2
sha256sum restic_0.20.0_linux_amd64
install -m 755 restic_0.20.0_linux_amd64 /usr/local/bin/restic
c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72  restic_0.20.0_linux_amd64
```

**With the recovery password,** which is the only one on the machine

```console
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/web/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/recovery-password/web
restic --no-lock cat config
restic --no-lock snapshots
{
  "version": 2,
  "id": "63177db6012129550fc11a477b9bd019dc71e124e0d12cb872aeada648dfec1d",
  "chunker_polynomial": "353a4d1d6a395d"
}
ID        Time                 Host        Tags        Paths     Size
--------------------------------------------------------------------------
c36bdbac  2026-12-31 14:17:57  source                  /srv/web  9.034 MiB
--------------------------------------------------------------------------
Timestamps shown in UTC
1 snapshots
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/web/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/recovery-password/web
restic --no-lock restore latest --target "$TARGET"
restoring snapshot c36bdbac of [/srv/web] at 2026-12-31 14:17:57.361673923 +0000 UTC by root@source to /restored/recovery-password/web
Summary: Restored 21 files/dirs (9.034 MiB) in 0:00
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/db/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/recovery-password/db
restic --no-lock cat config
restic --no-lock snapshots
{
  "version": 2,
  "id": "65ac4b4dea89874fa63f59de90e38effcef4867f24363b021f0d279f711330a9",
  "chunker_polynomial": "3f63590fc9e565"
}
ID        Time                 Host        Tags        Paths    Size
--------------------------------------------------------------------------
a2d8abcb  2026-12-31 14:17:58  source                  /srv/db  13.034 MiB
--------------------------------------------------------------------------
Timestamps shown in UTC
1 snapshots
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/db/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/recovery-password/db
restic --no-lock restore latest --target "$TARGET"
restoring snapshot a2d8abcb of [/srv/db] at 2026-12-31 14:17:58.742823947 +0000 UTC by root@source to /restored/recovery-password/db
Summary: Restored 22 files/dirs (13.034 MiB) in 0:00
```

**With the daily passwords.** The recovery password and the cache of restic are deleted from the machine before

```console
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/web/' RESTIC_PASSWORD_FILE=daily-web AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/daily/web
restic --no-lock cat config
restic --no-lock snapshots
{
  "version": 2,
  "id": "63177db6012129550fc11a477b9bd019dc71e124e0d12cb872aeada648dfec1d",
  "chunker_polynomial": "353a4d1d6a395d"
}
ID        Time                 Host        Tags        Paths     Size
--------------------------------------------------------------------------
c36bdbac  2026-12-31 14:17:57  source                  /srv/web  9.034 MiB
--------------------------------------------------------------------------
Timestamps shown in UTC
1 snapshots
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/web/' RESTIC_PASSWORD_FILE=daily-web AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/daily/web
restic --no-lock restore latest --target "$TARGET"
restoring snapshot c36bdbac of [/srv/web] at 2026-12-31 14:17:57.361673923 +0000 UTC by root@source to /restored/daily/web
Summary: Restored 21 files/dirs (9.034 MiB) in 0:00
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/db/' RESTIC_PASSWORD_FILE=daily-db AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/daily/db
restic --no-lock cat config
restic --no-lock snapshots
{
  "version": 2,
  "id": "65ac4b4dea89874fa63f59de90e38effcef4867f24363b021f0d279f711330a9",
  "chunker_polynomial": "3f63590fc9e565"
}
ID        Time                 Host        Tags        Paths    Size
--------------------------------------------------------------------------
a2d8abcb  2026-12-31 14:17:58  source                  /srv/db  13.034 MiB
--------------------------------------------------------------------------
Timestamps shown in UTC
1 snapshots
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/db/' RESTIC_PASSWORD_FILE=daily-db AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/daily/db
restic --no-lock restore latest --target "$TARGET"
restoring snapshot a2d8abcb of [/srv/db] at 2026-12-31 14:17:58.742823947 +0000 UTC by root@source to /restored/daily/db
Summary: Restored 22 files/dirs (13.034 MiB) in 0:00
```

| Cold restore of two repositories that Ark made | Expected | Got | |
| --- | --- | --- | --- |
| state of systemd on the empty machine | running | running | same |
| restic, Ark, old sessions or data on the empty machine before the kit arrived | none | none | same |
| answers to the two credentials of Ark after the loss | 403 403  | 403 403  | same |
| checksum of restic is the one in the inventory | c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72 | c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72 | same |
| answers to the new credential when it writes an object and deletes `config` | 403 403 | 403 403 | same |
| web: roles of the key files in the inventory | daily, recovery | daily, recovery | same |
| web: key files at the storage are the ones in the inventory | 076e552c1d54cb0f5d8f5efac1b85f11c4299ffc26a75d99a58da2ed53bdb183, ebe47553147f59eda5d3b31ae2d260088c013baef9dab7ce59a28715ab8d3ef9 | 076e552c1d54cb0f5d8f5efac1b85f11c4299ffc26a75d99a58da2ed53bdb183, ebe47553147f59eda5d3b31ae2d260088c013baef9dab7ce59a28715ab8d3ef9 | same |
| web, recovery-password: ID of the repository is the one in the inventory | 63177db6012129550fc11a477b9bd019dc71e124e0d12cb872aeada648dfec1d | 63177db6012129550fc11a477b9bd019dc71e124e0d12cb872aeada648dfec1d | same |
| web, recovery-password: exit code of the restore | 0 | 0 | same |
| web, daily: ID of the repository is the one in the inventory | 63177db6012129550fc11a477b9bd019dc71e124e0d12cb872aeada648dfec1d | 63177db6012129550fc11a477b9bd019dc71e124e0d12cb872aeada648dfec1d | same |
| web, daily: exit code of the restore | 0 | 0 | same |
| db: roles of the key files in the inventory | daily, recovery | daily, recovery | same |
| db: key files at the storage are the ones in the inventory | 6a137a02cbff9c8f670fd2a527033ccdfb1dd77bcc690d0590ea056c772ea2f0, a53d93373d0e6d289f631a88a3d1704febc6d32610005ed19f395358b4be5619 | 6a137a02cbff9c8f670fd2a527033ccdfb1dd77bcc690d0590ea056c772ea2f0, a53d93373d0e6d289f631a88a3d1704febc6d32610005ed19f395358b4be5619 | same |
| db, recovery-password: ID of the repository is the one in the inventory | 65ac4b4dea89874fa63f59de90e38effcef4867f24363b021f0d279f711330a9 | 65ac4b4dea89874fa63f59de90e38effcef4867f24363b021f0d279f711330a9 | same |
| db, recovery-password: exit code of the restore | 0 | 0 | same |
| db, daily: ID of the repository is the one in the inventory | 65ac4b4dea89874fa63f59de90e38effcef4867f24363b021f0d279f711330a9 | 65ac4b4dea89874fa63f59de90e38effcef4867f24363b021f0d279f711330a9 | same |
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
076e552c1d54cb0f5d8f5efac1b85f11c4299ffc26a75d99a58da2ed53bdb183  recovery-key-file
```

**Without the key file of the recovery password.** Nothing else is changed

```console
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/web/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/none/web
timeout 30 restic --no-cache --no-lock cat config
timeout 30 restic --no-cache --no-lock snapshots
Fatal: wrong password or no key found
Fatal: wrong password or no key found
[exit code 12]
```

**Without `config`.** Nothing else is changed

```console
empty$ cd /root && export RESTIC_CACERT=ca.pem RESTIC_REPOSITORY='s3:https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/web/' RESTIC_PASSWORD_FILE=recovery-password AWS_DEFAULT_REGION=us-east-1 TARGET=/restored/none/web
timeout 30 restic --no-cache --no-lock cat config
timeout 30 restic --no-cache --no-lock snapshots
Fatal: repository does not exist: unable to open config file: Stat: The specified key does not exist.
Is there a repository at the following location?
s3:https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/web/
Fatal: repository does not exist: unable to open config file: Stat: The specified key does not exist.
Is there a repository at the following location?
s3:https://example.com:9000/ark-wfxksh-ubuntu-versitygw/repositories/web/
[exit code 10]
```

| Missing | Expected | Got | |
| --- | --- | --- | --- |
| the checksum of the key file is its name | 076e552c1d54cb0f5d8f5efac1b85f11c4299ffc26a75d99a58da2ed53bdb183 | 076e552c1d54cb0f5d8f5efac1b85f11c4299ffc26a75d99a58da2ed53bdb183 | same |
| the key file of the recovery password: exit code | 12 | 12 | same |
| the key file of the recovery password: the message names it | wrong password or no key found | wrong password or no key found | same |
| the key file, put back from the inventory, there again: exit code | 0 | 0 | same |
| `config`: exit code | 10 | 10 | same |
| `config`: the message names it | repository does not exist | repository does not exist | same |
| `config`, put back from the inventory, there again: exit code | 0 | 0 | same |

Differences: 0
