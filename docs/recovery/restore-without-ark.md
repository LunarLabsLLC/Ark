# Restore without Ark

Ark is gone, or you cannot sign in to it. Your backups are ordinary [restic](https://restic.net) repositories, so you can restore them on any Linux machine **without Ark, its database and its keys**.

The [`kit-cold-restore`](../../tests/recovery/kit.sh) drill runs the commands of this page as they are written here.

## What you need

| | Where it is |
| --- | --- |
| **The recovery password** | With the custodian of the recovery kit. The inventory names this person. Ark showed the password once and does not show it again |
| **The inventory** | A file that you exported from Ark before. It has no password and no storage key. **Export it again after each new repository** and keep it away from the machine that runs Ark |
| **The storage account** | The inventory names the person who can sign in there |
| **restic** | The inventory names the version and the SHA-256 of the program for Linux on amd64 |
| **Keys of the source** | Ark does not know them. An encrypted disk or file comes back encrypted, and you need its own key |

The passwords and keys go only into files and variables on the machine that restores. **Never send them in a chat or a ticket.**

## 1. Make a new storage key

1. Sign in to the storage account and block both keys that Ark used.
2. Make a new key that can only read. This is the policy of the reader that Ark prints for each storage:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    { "Effect": "Allow", "Action": ["s3:ListBucket"], "Resource": ["arn:aws:s3:::BUCKET"] },
    { "Effect": "Allow", "Action": ["s3:GetObject", "s3:GetObjectVersion"], "Resource": ["arn:aws:s3:::BUCKET/PREFIX*"] },
    { "Effect": "Deny", "Action": ["s3:DeleteObjectVersion", "s3:BypassGovernanceRetention"], "Resource": ["arn:aws:s3:::BUCKET/PREFIX*"] }
  ]
}
```

## 2. Install restic

Download `restic_0.20.0_linux_amd64.bz2` from the [release of restic](https://github.com/restic/restic/releases/tag/v0.20.0).

```sh
bunzip2 restic_0.20.0_linux_amd64.bz2
sha256sum restic_0.20.0_linux_amd64
install -m 755 restic_0.20.0_linux_amd64 /usr/local/bin/restic
```

**The checksum has to be equal to `restic.sha256` in the inventory.** Stop if it is not.

## 3. Open the repository

Each entry below `repositories` in the inventory is one repository. Set these variables for the one that you want:

| Variable | Value |
| --- | --- |
| `RESTIC_REPOSITORY` | `s3:` and then `repository.location` |
| `RESTIC_PASSWORD_FILE` | A file that only you can read, with the recovery password |
| `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` | The new storage key |
| `AWS_DEFAULT_REGION` | `region` |
| `RESTIC_CACERT` | Only when the storage has a certificate of your own authority: the file with that authority |

```sh
restic --no-lock cat config
restic --no-lock snapshots
```

**The `id` of the first answer has to be equal to `repository.repository_id`.** If it is not, this is another repository.

## 4. Restore

`TARGET` is an empty folder with enough space. Run this as root, so that owners, modes and attributes come back too.

```sh
restic --no-lock restore latest --target "$TARGET"
```

`latest` is the newest backup. To take an older one, write its ID from the list of snapshots instead.

## When something is missing

| Message | Exit code | Cause |
| --- | --- | --- |
| `repository does not exist` | 10 | The object `config` is gone, or the address is wrong |
| `wrong password or no key found` | 12 | The password is wrong, or the key file for it is gone |

**`config` and the key files have a copy in the inventory.** Make files of the copies, here for a repository named `web`:

```sh
jq -r '.repositories[] | select(.repository.name == "web") | .config' inventory.json | base64 --decode > config
jq -r '.repositories[] | select(.repository.name == "web") | .key_files[] | select(.role == "recovery") | .contents' inventory.json | base64 --decode > recovery-key-file
sha256sum recovery-key-file
```

The checksum of a key file is also its name. Upload `config` to `repository.location`, and the key file to `keys/` below it, under its name. This needs a key that can write, so use the storage account.

**Not in the inventory:** the encryption key of the storage provider, the keys of the source, a checkpoint of the last backup and the date of the last cold restore. The inventory says so under `not_recorded`.
