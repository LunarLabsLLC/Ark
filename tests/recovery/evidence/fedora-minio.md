# Cold restore of two repositories: fedora, minio

- Run 2026-12-30T16:29:24Z
- Machines: Fedora Linux 45 (Container Image), systemd 262 (262.2-1.fc45), image from `fedora:45@sha256:a7d72ba2745b100a3351087472e5ee7b2450af7cf331e7673007e3817612839c`
- Kernel: Linux 7.0.0-44-generic x86_64. **Containers share the kernel of their host.** The host runs Ubuntu 24.04.4 LTS with Linux 7.0.0-44-generic and these security modules: lockdown,capability,landlock,yama,apparmor,bpf,ima,evm. The machines run privileged, so SELinux and AppArmor are untested
- Storage: minio version RELEASE.2026-12-21T00-09-29Z (commit-id=5202b624ab7ae8aea72f1eb8ec60040f5a176ab4), image `cgr.dev/chainguard/minio@sha256:a983f12acfd924339915814eac52147034055aaf58d3f1374f1f51dd4a1bc8e9`
- Docker 29.7.0, file system of the data ext4
- restic from `restic_0.20.0_linux_amd64.bz2`, published SHA-256 `0ccd9fa7885074a24603b051e01bf9bd8b5e45d6a1791e9d9887e9e9372107f7`

## cold-restore-two-repositories

**The machine that is lost.** Two repositories in one bucket, each with a daily password of its own and the recovery password

```console
source$ cd /downloads && sha256sum -c restic_0.20.0_linux_amd64.bz2.sha256 && bunzip2 < restic_0.20.0_linux_amd64.bz2 > /usr/local/bin/restic && chmod 755 /usr/local/bin/restic && restic version
restic_0.20.0_linux_amd64.bz2: OK
restic 0.20.0 compiled with go1.27.4 on linux/amd64
source$ mkdir -p /data/ark-replay; sudo() { "$@"; }; . /replay/lib.sh
for name in web db; do
  mkdir /srv/$name; files=/srv/$name/files; metadata_fixture $files; head -c 1M /dev/urandom > $files/origin
  mkdir $files/folder; setfattr -n user.note -v kept $files/folder; setfacl -d -m u:1234:rx $files/folder; chmod 750 $files/folder
  secret > /root/daily-$name
done
secret > /root/custodian-key; truncate -s 4M /srv/db/files/vault.luks
cryptsetup luksFormat --batch-mode --type luks1 --pbkdf-force-iterations 1000 /srv/db/files/vault.luks /root/custodian-key
ls -lAb /srv/db/files
total 3156
-rw-r--r--+ 1 root root       4 Dec 30 16:29 acl
lrwxrwxrwx  1 root root       7 Dec 30 16:29 broken -> nowhere
-rw-r--r--  1 root root       2 Dec 30 16:29 byte\377
-rw-r--r--  1 root root   36424 Dec 30 16:29 capability
crw-r--r--  1 root root    1, 3 Dec 30 16:29 device
prw-r--r--  1 root root       0 Dec 30 16:29 fifo
drwxr-x---+ 2 root root    4096 Dec 30 16:29 folder
-rw-r--r--  2 root root       5 Dec 30 16:29 hard
-rw-r--r--  2 root root       5 Dec 30 16:29 hard2
-rw-r--r--  1 root root       2 Dec 30 16:29 line\nbreak
lrwxrwxrwx  1 root root       5 Dec 30 16:29 link -> owner
-rw-r--r--  1 root root 1048576 Dec 30 16:29 origin
-rw-------  1 1234 2345       6 Dec 30 16:29 owner
-rwsr-xr-x  1 root root       7 Dec 30 16:29 setuid
-rw-r--r--  1 root root 8388608 Dec 30 16:29 sparse
-rw-r--r--  1 root root       5 Feb  3  2024 time
-rw-r--r--  1 root root       8 Dec 30 16:29 trusted
-rw-r--r--  1 root root       5 Dec 30 16:29 user
-rw-r--r--  1 root root 4194304 Dec 30 16:29 vault.luks
source$ systemd-run --quiet --wait --pipe --collect -p NoNewPrivileges=yes -p 'CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_SYS_ADMIN' -E HOME=/root -E AWS_ACCESS_KEY_ID -E AWS_SECRET_ACCESS_KEY restic -r s3:http://minio:9000/ark-gaxlnl-fedora-minio/web --password-file /root/daily-web init
created restic repository 3c446ef2d3 at s3:http://minio:9000/ark-gaxlnl-fedora-minio/web

Please note that knowledge of your password is required to access
the repository. Losing your password means that your data is
irrecoverably lost.
source$ systemd-run --quiet --wait --pipe --collect -p NoNewPrivileges=yes -p 'CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_SYS_ADMIN' -E HOME=/root -E AWS_ACCESS_KEY_ID -E AWS_SECRET_ACCESS_KEY restic -r s3:http://minio:9000/ark-gaxlnl-fedora-minio/web --password-file /root/daily-web key add --new-password-file /dev/stdin
saved new key with ID ceb8b95b0b785505cf0631849ac429e18e922a7d38bd50badee89e37b5c058ea
source$ systemd-run --quiet --wait --pipe --collect -p NoNewPrivileges=yes -p 'CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_SYS_ADMIN' -E HOME=/root -E AWS_ACCESS_KEY_ID -E AWS_SECRET_ACCESS_KEY restic -r s3:http://minio:9000/ark-gaxlnl-fedora-minio/web --password-file /root/daily-web backup /srv/web
no parent snapshot found, will read all files

Files:          13 new,     0 changed,     0 unmodified
Dirs:            4 new,     0 changed,     0 unmodified
Added to the repository: 2.043 MiB (1.018 MiB stored)

processed 13 files, 9.035 MiB in 0:01
snapshot e0a8dafd saved
source$ systemd-run --quiet --wait --pipe --collect -p NoNewPrivileges=yes -p 'CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_SYS_ADMIN' -E HOME=/root -E AWS_ACCESS_KEY_ID -E AWS_SECRET_ACCESS_KEY restic -r s3:http://minio:9000/ark-gaxlnl-fedora-minio/db --password-file /root/daily-db init
created restic repository 9af25d7b90 at s3:http://minio:9000/ark-gaxlnl-fedora-minio/db

Please note that knowledge of your password is required to access
the repository. Losing your password means that your data is
irrecoverably lost.
source$ systemd-run --quiet --wait --pipe --collect -p NoNewPrivileges=yes -p 'CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_SYS_ADMIN' -E HOME=/root -E AWS_ACCESS_KEY_ID -E AWS_SECRET_ACCESS_KEY restic -r s3:http://minio:9000/ark-gaxlnl-fedora-minio/db --password-file /root/daily-db key add --new-password-file /dev/stdin
saved new key with ID 1074cda6dc956e09b56e16611cebae71c679a1ccb6bfd43300135a41de55e1fa
source$ systemd-run --quiet --wait --pipe --collect -p NoNewPrivileges=yes -p 'CapabilityBoundingSet=CAP_CHOWN CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_SYS_ADMIN' -E HOME=/root -E AWS_ACCESS_KEY_ID -E AWS_SECRET_ACCESS_KEY restic -r s3:http://minio:9000/ark-gaxlnl-fedora-minio/db --password-file /root/daily-db backup /srv/db
no parent snapshot found, will read all files

Files:          14 new,     0 changed,     0 unmodified
Dirs:            4 new,     0 changed,     0 unmodified
Added to the repository: 4.044 MiB (2.986 MiB stored)

processed 14 files, 13.035 MiB in 0:01
snapshot de0c9bf1 saved
```

**The old credential ends** at 16:30:00Z. Then the machine is gone. Its files stay in a volume that only the comparison reads

```console
source$ timeout 10 restic -r s3:http://minio:9000/ark-gaxlnl-fedora-minio/web --password-file /root/daily-web snapshots
Stat(<config/>) returned error, retrying after 1.338647794s: Stat: Your account is disabled; please contact your administrator.
Stat(<config/>) returned error, retrying after 2.85691724s: Stat: Your account is disabled; please contact your administrator.
Stat(<config/>) returned error, retrying after 2.13165916s: Stat: Your account is disabled; please contact your administrator.
Stat(<config/>) returned error, retrying after 5.094683409s: Stat: Your account is disabled; please contact your administrator.
signal terminated received, cleaning up 
Fatal: unable to open config file: context canceled
s3:http://minio:9000/ark-gaxlnl-fedora-minio/web
[exit code 124]
```

**The kit,** beside `recovery-password` and the copies of `config` and `keys/`

```console
restic_archive=restic_0.20.0_linux_amd64.bz2
restic_sha256=0ccd9fa7885074a24603b051e01bf9bd8b5e45d6a1791e9d9887e9e9372107f7
storage='minio version RELEASE.2026-12-21T00-09-29Z (commit-id=5202b624ab7ae8aea72f1eb8ec60040f5a176ab4)'
storage_account='user ark of the server, its password is with the operator'
provider_key='none, the provider does not encrypt this bucket'
web_address=s3:http://minio:9000/ark-gaxlnl-fedora-minio/web
web_id=3c446ef2d310b2ce58fa7e8939de737378609139b1ccfd6eda5c0f78aec30f5f
web_recovery_key_file=ceb8b95b0b785505cf0631849ac429e18e922a7d38bd50badee89e37b5c058ea
web_recovery_generation=1
db_address=s3:http://minio:9000/ark-gaxlnl-fedora-minio/db
db_id=9af25d7b90f6d7fa526f45cd7bbaf702ee886643df6f012c65ac893fc4313793
db_recovery_key_file=1074cda6dc956e09b56e16611cebae71c679a1ccb6bfd43300135a41de55e1fa
db_recovery_generation=1
web_source_keys=none
db_source_keys='LUKS key of vault.luks, with the custodian operations'
```

**The empty machine,** started at 16:30:15Z, with a new credential that can only read

```console
empty$ cd /root && . kit/inventory && echo "$restic_sha256  $restic_archive" | sha256sum -c - && bunzip2 < $restic_archive > /usr/local/bin/restic && chmod 755 /usr/local/bin/restic && restic version
restic_0.20.0_linux_amd64.bz2: OK
restic 0.20.0 compiled with go1.27.4 on linux/amd64
empty$ . /root/kit/inventory && restic -r $web_address --no-lock --password-file /root/kit/recovery-password restore latest --target /restored/web
restoring snapshot e0a8dafd of [/srv/web] at 2026-12-30 16:29:40.96596469 +0000 UTC by root@source to /restored/web
Summary: Restored 21 files/dirs (9.035 MiB) in 0:00
empty$ . /root/kit/inventory && restic -r $db_address --no-lock --password-file /root/kit/recovery-password restore latest --target /restored/db
restoring snapshot de0c9bf1 of [/srv/db] at 2026-12-30 16:29:47.418628925 +0000 UTC by root@source to /restored/db
Summary: Restored 22 files/dirs (13.035 MiB) in 0:00
```

Kept in `web`, compared by [`engines.py`](../../../docs/adr/spikes/0002-replay/engines.py):

| | restored |
| --- | --- |
| entry with its name and type | 19 of 19 |
| contents | 13 of 13 |
| owner and group | 19 of 19 |
| mode, with setuid | 17 of 17 |
| time, to the nanosecond | 17 of 17 |
| target of a symbolic link | 2 of 2 |
| time of a symbolic link | 2 of 2 |
| hard link | 2 of 2 |
| device number | 1 of 1 |
| `user.*` attribute | 2 of 2 |
| `trusted.*` attribute | 1 of 1 |
| file capability | 1 of 1 |
| ACL | 1 of 1 |
| default ACL of a directory | 1 of 1 |
| names that the source does not have | none |

Kept in `db`, compared by [`engines.py`](../../../docs/adr/spikes/0002-replay/engines.py):

| | restored |
| --- | --- |
| entry with its name and type | 20 of 20 |
| contents | 14 of 14 |
| owner and group | 20 of 20 |
| mode, with setuid | 18 of 18 |
| time, to the nanosecond | 18 of 18 |
| target of a symbolic link | 2 of 2 |
| time of a symbolic link | 2 of 2 |
| hard link | 2 of 2 |
| device number | 1 of 1 |
| `user.*` attribute | 2 of 2 |
| `trusted.*` attribute | 1 of 1 |
| file capability | 1 of 1 |
| ACL | 1 of 1 |
| default ACL of a directory | 1 of 1 |
| names that the source does not have | none |

| Cold restore of two repositories | Expected | Got | |
| --- | --- | --- | --- |
| state of systemd on the empty machine | running | running | same |
| kernel of the machine is the one of the host | 7.0.0-44-generic | 7.0.0-44-generic | same |
| restic, Ark, old sessions or data on the empty machine before the kit arrived | none | none | same |
| old credential before the restore: message and exit code | account is disabled 124 | account is disabled 124 | same |
| web: exit code of the restore | 0 | 0 | same |
| web: ID of the repository is the one in the inventory | 3c446ef2d310b2ce58fa7e8939de737378609139b1ccfd6eda5c0f78aec30f5f | 3c446ef2d310b2ce58fa7e8939de737378609139b1ccfd6eda5c0f78aec30f5f | same |
| web: checks that found a difference to the source | none | none | same |
| db: exit code of the restore | 0 | 0 | same |
| db: ID of the repository is the one in the inventory | 9af25d7b90f6d7fa526f45cd7bbaf702ee886643df6f012c65ac893fc4313793 | 9af25d7b90f6d7fa526f45cd7bbaf702ee886643df6f012c65ac893fc4313793 | same |
| db: checks that found a difference to the source | none | none | same |
| the two sources are not equal to each other | yes | yes | same |

## cold-restore-one-thing-missing

Each line of the table in [threat 20](../../../docs/security/threat-model.md#20-loss-of-keys-or-of-ark-itself) is missing once, everything else is there

**Without a password of the repository**

```console
empty$ . /root/kit/inventory && timeout 30 restic -r $web_address --no-lock --no-cache --password-file /root/none snapshots
Fatal: Resolving password failed: Fatal: /root/none does not exist
[exit code 1]
```

**Without `config` at the storage**

```console
empty$ . /root/kit/inventory && timeout 30 restic -r $web_address --no-lock --no-cache --password-file /root/kit/recovery-password snapshots
Fatal: repository does not exist: unable to open config file: Stat: The specified key does not exist.
Is there a repository at the following location?
s3:http://minio:9000/ark-gaxlnl-fedora-minio/web
[exit code 10]
```

**Without the key file that fits the password**

```console
empty$ . /root/kit/inventory && timeout 30 restic -r $web_address --no-lock --no-cache --password-file /root/kit/recovery-password snapshots
Fatal: wrong password or no key found
[exit code 12]
```

**Without access to the storage**

```console
empty$ . /root/kit/inventory && timeout 30 restic -r $web_address --no-lock --no-cache --password-file /root/kit/recovery-password snapshots
Fatal: unable to open repository at s3:http://minio:9000/ark-gaxlnl-fedora-minio/web: s3.getCredentials: no credentials found. Use `-o s3.unsafe-anonymous-auth=true` for anonymous authentication
[exit code 1]
```

**Without the provider's own encryption key**

```console
empty$ timeout 10 restic -r s3:http://provider-gaxlnl-fedora-minio:9000/sealed/web --no-lock --password-file /root/kit/recovery-password snapshots
Load(<key/13c190f021>, 0, 0) returned error, retrying after 581.661752ms: Server side encryption specified but KMS is not configured (KMS not configured for a server side encrypted objects)
Load(<key/13c190f021>, 0, 0) returned error, retrying after 1.653435984s: Server side encryption specified but KMS is not configured (KMS not configured for a server side encrypted objects)
Load(<key/13c190f021>, 0, 0) returned error, retrying after 5.168345327s: Server side encryption specified but KMS is not configured (KMS not configured for a server side encrypted objects)
Load(<key/13c190f021>, 0, 0) returned error, retrying after 7.534856413s: Server side encryption specified but KMS is not configured (KMS not configured for a server side encrypted objects)
signal terminated received, cleaning up 
Fatal: wrong password or no key found
[exit code 124]
```

**Without a restic that reads the format**

```console
empty$ cd /root/downloads && sha256sum -c restic_0.13.1_linux_amd64.bz2.sha256 && bunzip2 < restic_0.13.1_linux_amd64.bz2 > /root/old-restic && chmod 755 /root/old-restic && . /root/kit/inventory && /root/old-restic -r $web_address --no-lock --no-cache --password-file /root/kit/recovery-password snapshots
restic_0.13.1_linux_amd64.bz2: OK
Fatal: Fatal: config cannot be loaded: unsupported repository version
[exit code 1]
```

**Without the key of the source**

```console
empty$ cryptsetup open --test-passphrase --key-file /root/kit/recovery-password /restored/db/srv/db/files/vault.luks
No key available with this passphrase.
[exit code 2]
```

| Missing | Expected | Got | |
| --- | --- | --- | --- |
| a password of the repository: exit code | 1 | 1 | same |
| a password of the repository: the message names it | /root/none does not exist | /root/none does not exist | same |
| `config` at the storage: exit code | 10 | 10 | same |
| `config` at the storage: the message names it | repository does not exist | repository does not exist | same |
| `config`, put back from the inventory, there again: exit code | 0 | 0 | same |
| the key file that fits the password: exit code | 12 | 12 | same |
| the key file that fits the password: the message names it | wrong password or no key found | wrong password or no key found | same |
| the key file, put back from the inventory, there again: exit code | 0 | 0 | same |
| access to the storage: exit code | 1 | 1 | same |
| access to the storage: the message names it | no credentials found | no credentials found | same |
| the provider's own encryption key: exit code | 124 | 124 | same |
| the provider's own encryption key: the message names it | KMS is not configured | KMS is not configured | same |
| the provider's own encryption key, there again: exit code | 0 | 0 | same |
| a restic that reads the format: exit code | 1 | 1 | same |
| a restic that reads the format: the message names it | unsupported repository version | unsupported repository version | same |
| the key of the source: exit code | 2 | 2 | same |
| the key of the source: the message names it | No key available with this passphrase | No key available with this passphrase | same |
| the key of the source, from its custodian, there again: exit code | 0 | 0 | same |

## recovery-runner-finds-difference

One thing is changed in a copy of the restored `db`, and the same comparison has to name it

| Planted | Expected | Got | |
| --- | --- | --- | --- |
| `rm fifo; touch -r "$as" .` | entry with its name and type, owner and group, mode, with setuid, time, to the nanosecond | entry with its name and type, owner and group, mode, with setuid, time, to the nanosecond | same |
| `printf X \| dd of=user conv=notrunc status=none; touch -r "$as/user" user` | contents | contents | same |
| `chown 1:1 time` | owner and group | owner and group | same |
| `chmod u-s setuid` | mode, with setuid | mode, with setuid | same |
| `touch -d "2024-02-03 04:05:06.123456788" time` | time, to the nanosecond | time, to the nanosecond | same |
| `ln -sfn elsewhere link; touch -h -r "$as/link" link; touch -r "$as" .` | target of a symbolic link | target of a symbolic link | same |
| `touch -h link` | time of a symbolic link | time of a symbolic link | same |
| `cp -a hard2 copy; mv copy hard2; touch -r "$as" .` | hard link | hard link | same |
| `rm device; mknod -m 644 device c 1 5; touch -r "$as/device" device; touch -r "$as" .` | device number | device number | same |
| `setfattr -n user.note -v other user` | `user.*` attribute | `user.*` attribute | same |
| `setfattr -x trusted.note trusted` | `trusted.*` attribute | `trusted.*` attribute | same |
| `setcap -r capability` | file capability | file capability | same |
| `setfacl -b acl` | ACL | ACL | same |
| `setfacl -k folder` | default ACL of a directory | default ACL of a directory | same |
| `touch extra; touch -r "$as" .` | names that the source does not have | names that the source does not have | same |

Differences: 0
