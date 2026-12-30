# Two cold restores without Ark · Independent review of #25

**Not approved yet · 2026-12-30.** Two blocking findings, both in the test bed and not in the two restores. The restores are real: I ran the drill again on all four distributions against both storages, and a second comparison of my own found no difference in any of the 16 restores. But the runner's comparison let five planted differences pass, and one case of "one thing missing" ended differently in 6 of 40 drills without any change to it. Both are small to close. Seven further points are not blocking.

Claude Fable 5.2 wrote this as the review sub-agent. I reviewed commit `eb4c95d` on `main`: [tests/recovery](/home/luna/Ark/tests/recovery) with its nine evidence files, the two entries in [.trivyignore.yaml](/home/luna/Ark/.trivyignore.yaml), the CI job, the `maidfile` task and the changed lines of [readiness.md](/home/luna/Ark/docs/readiness.md), together with [lib.sh](/home/luna/Ark/docs/adr/spikes/0002-replay/lib.sh), [engines.py](/home/luna/Ark/docs/adr/spikes/0002-replay/engines.py) and the two policies of the spike that the drill uses, against [#25](https://github.com/LunarLabsLLC/Ark/issues/25), owner decision D7 on [#12](https://github.com/LunarLabsLLC/Ark/issues/12), and [G1](/home/luna/Ark/docs/security/threat-model.md:699) and [threat 20](/home/luna/Ark/docs/security/threat-model.md:1642). I changed no file but this one. The changed copies of the drill, my second comparison and every run existed only in the sandbox `ark-review-25`, which is deleted.

## Blocking findings

### B1 · The comparison passes restores that are not equal to the source

[engines.py:56](/home/luna/Ark/docs/adr/spikes/0002-replay/engines.py:56) takes, for each check, the entries where the **source** has a value and asks whether the restored entry has the same one. That answers "what did the engine keep", which is what the spike needed. G1 asks for "equal to the source". Three things follow, and I ran each:

- **What the restored tree has in addition is not seen.** After the restore of `web` I gave `setuid` the capability `cap_sys_admin+ep`, gave `hard` the ACL entry `u:5:r`, and gave `user` a second attribute `user.leak`. The mode of `hard` stays `0644`, so the mode check does not notice the ACL either.
- **The top directory of each repository is never compared.** [engines.py:10](/home/luna/Ark/docs/adr/spikes/0002-replay/engines.py:10) reads what is below the root, not the root. In the same run I set `/restored/web/srv/web` to mode `0700` and to the year 2001. This one is loss, with the committed file set.
- **Only two attribute names are read,** `user.note` and `trusted.note` ([engines.py:43](/home/luna/Ark/docs/adr/spikes/0002-replay/engines.py:43)). The rows are called "`user.*` attribute" and "`trusted.*` attribute". I added `user.second` to `user` in the file set and restored with `restic restore --exclude-xattr user.second`, so a real restore lost a real attribute.

Result: with all five plants of the first two points at once, `debian-versitygw` printed `Differences: 0` and the runner said `PASSED`. With the lost `user.second` the runner said `PASSED` on both storages. My second comparison named every one of them.

**What this means for #25.** The committed evidence is not wrong: in every unchanged restore my second comparison found nothing, top directory and every attribute name included. But the runner cannot show "equal" by itself, and #25 builds the bed that later issues use to judge Ark's own restore.

**Needed:** compare in both directions, every attribute name of every entry, and the top directory. One line in [plants](/home/luna/Ark/tests/recovery/plants) for each: an added capability, an added ACL entry, an added attribute, a changed top directory. `engines.py` also prints the tables of ADR 0002, so the stricter checks can be extra rows. Then new evidence.

### B2 · "Access to the storage" does not end the same way every time

[drill.sh:170](/home/luna/Ark/tests/recovery/drill.sh:170) takes the credential away, and [drill.sh:159](/home/luna/Ark/tests/recovery/drill.sh:159) gives restic 30 seconds. Without a credential restic 0.20.0 first asks the instance metadata address `169.254.169.254`. I saw this with `strace`: two `connect` calls to port 80 of that address, and "no credentials found" 31 seconds later. How long that takes is decided by the network of the host. In my sandbox the same command took from under a second to 31.1 seconds.

When it takes longer than 30 seconds, `timeout` ends restic. The message is the same, the exit code is 124 instead of 1, the row says `DIFFERENT`, and the drill fails. **This happened in 6 of 40 drills** in which nothing touched this case, on MinIO and on VersityGW. One of them was a run whose only change was my second comparison, which runs on the host before that case.

The second consequence is about what the case means. On a machine where that address hands out a credential, such as a cloud VM with a role, access is not missing and the recorded message would not appear.

**Needed:** a case that ends the same way on every host, and one sentence in the evidence that restic asked the network before it said "no credentials found". Two ways I tried in the sandbox:

- A limit above restic's own wait. With 90 seconds, 18 of 18 tries ended by themselves with exit code 1 and the message, the slowest after 31.1 seconds. The dependence on the network stays.
- No route to that address inside the machine (`ip route add unreachable 169.254.169.254/32` in its network namespace). 10 of 10 tries ended within 0.1 seconds with exit code 1 and the message.

## What I looked for, and what I found

| Focus | Result |
| --- | --- |
| Only the kit, a checked restic and a new credential | **Holds, ran.** The empty machine is a new container from [the image](/home/luna/Ark/tests/recovery/machines/Dockerfile) with one new volume. Nothing of the source is mounted in it. A credential reaches a machine only as the environment of one `docker exec` ([drill.sh:22](/home/luna/Ark/tests/recovery/drill.sh:22)), and what `lib.sh` exports on the host does not go into a machine. Address and password come from the kit ([drill.sh:131](/home/luna/Ark/tests/recovery/drill.sh:131)). The daily passwords are gone with the source machine and are not in the kit. The copies of `config` and `keys/` in the kit are used only to put a deleted one back. With an empty password file in the kit both restores ended with exit code 1 |
| restic checked against its checksum | **Holds, ran.** The empty machine checks the archive against the checksum in the inventory before it unpacks it ([drill.sh:129](/home/luna/Ark/tests/recovery/drill.sh:129)). With another checksum in the inventory `sha256sum` said `FAILED`, no restic was installed, and every later step ended with exit code 127. The recorded value `0ccd9fa7…07f7` is the one in `SHA256SUMS` of restic 0.20.0, and that file has a good signature of restic's release key `CF8F 18F2 8445 7597 3F79 D4E1 91A6 868B D3F7 A907`, which I fetched from restic.net. See [N6](#not-blocking) |
| The new credential | **Holds, ran.** Another account with another secret, made after the old one ended. Without it the same command says "no credentials found", so nothing else in the machine gives access. See B2 for how long that takes |
| The old credential is refused before the restore | **Holds, ran.** The script ends it, tries it, removes the source machine, and only then makes the new credential and the empty machine ([drill.sh:113](/home/luna/Ark/tests/recovery/drill.sh:113) to [drill.sh:136](/home/luna/Ark/tests/recovery/drill.sh:136)). The row needs the server's own words and the exit code. It had worked a moment before, for both backups. Without the call that ends it, the row got ` 0` instead of the refusal on both storages, and the drill failed |
| The comparison catches loss | **Not enough, see B1.** What it does catch: all 15 lines of `plants`, each named by exactly its own check, and my three broken restores below. Its guards are sound: `0 of 0` does not count as kept ([drill.sh:35](/home/luna/Ark/tests/recovery/drill.sh:35)), a comparison that stops early is named ([drill.sh:34](/home/luna/Ark/tests/recovery/drill.sh:34)), every `row` runs in the main shell so no count is lost, and the runner wants exit code 0 and the line `Differences: 0` ([run.sh:29](/home/luna/Ark/tests/recovery/run.sh:29)) |
| Each missing piece is one thing, and the message is its own | **Holds for six, B2 for the seventh.** `config` and the key file are deleted at the storage and put back from the kit, and the same command then ends with 0. The provider's key is a second MinIO with a KMS key that is started without it and then with it. The old restic is checked against its own checksum. The key of the source is tried on the restored `vault.luks`, then the custodian's key opens it. The password, the access and the restic version have no "there again" row, but every later case works with them. On VersityGW the provider's key is marked as not applying, with the server's `NotImplemented`. Two remarks in [N2](#not-blocking) |
| Evidence against the scripts | **Holds.** My `debian-minio.md` is the committed one line for line after IDs, hashes, times and stored sizes are replaced. `debian-versitygw.md` has one retry line less. In all eight files the repository IDs, key file names, snapshot IDs and the bucket agree between the commands, the inventory and the tables, with 44 rows on MinIO and 42 on VersityGW, all `same`. No password or secret is in them. `planted-difference.md` is what `finds-difference.sh` printed for me |
| The two exceptions in `.trivyignore.yaml` | **Justified and narrow, ran.** With them `trivy config` ends with 0. Without them it reports exactly `DS-0002` and `DS-0026` for [machines/Dockerfile](/home/luna/Ark/tests/recovery/machines/Dockerfile) and passes the other 25 checks of that file. A second Dockerfile without `USER` in another folder still failed with both, so the entries hold for this one path. systemd as first process needs root, and the drill asks systemd for its state itself. Both end on 2027-12-30 |
| Invented or unverifiable claims | **None found.** Versions come from the running programs. The image names come from the Dockerfile and the compose file that the same run builds and starts. "Can only read" is said and not shown, I showed it, see [N1](#not-blocking). One sentence in `readiness.md` is out of date, see [N5](#not-blocking) |
| Scope and rules | No product code. No comment in the new files. Images are pinned by digest, the packages that three of them install are not, and the evidence names the systemd version of each |

## Tests against their safeguards

I changed the drill ten ways in a sandbox copy and ran the real runner on Debian against both storages each time. **Seven were caught, one turned out to be no break, two survived.**

| Break | Result |
| --- | --- |
| The old credential is not ended | Caught on both storages, row "old credential before the restore" |
| The restore leaves out `security.capability` (`--exclude-xattr`) | Caught, "file capability" for `web` and `db` |
| The restore leaves out one file (`--exclude '/srv/*/files/owner'`) | Caught, five checks for `web` and `db` |
| Both restores come from the repository `db` | Caught, all 14 checks for `web` |
| The kit has an empty password file | Caught, exit code of both restores |
| The inventory has another checksum for restic | Caught, no restic on the empty machine |
| The restore runs without `--no-lock` | Caught, and it shows what the new credential may not do: `client.PutObject: Access Denied` on both storages |
| The restore goes below a directory with a default ACL | No break. restic left no inherited entry, and my second comparison found nothing |
| **After the restore: a capability, an ACL entry and an attribute more, and another mode and time for the top directory** | **Survived.** `PASSED debian-versitygw` with `Differences: 0`. On MinIO the only row that differed was the one of B2. See B1 |
| **A second attribute in the file set, and a restore that leaves it out** | **Survived on both storages.** See B1 |

## What ran

All in the boat sandbox `ark-review-25`: Ubuntu 24.04.4 LTS, Linux 7.0.0-44-generic, Docker 29.7.0, 4 processors, 8 GB. Nothing ran on the workstation. The sandbox is deleted.

- **`tests/recovery/run.sh debian`, unchanged:** both passed, 1 minute 19 seconds.
- **`tests/recovery/finds-difference.sh`, unchanged:** `ok   recovery-runner-finds-difference`, the ACL row twice, `Differences: 1` twice, exit code 1 of the runner.
- **All four distributions:** eight times `PASSED` in 1 minute 33 seconds. The only change was my second comparison, printed beside the drill's own.
- **The second comparison** was 56 lines of Python of my own. It reads both trees with the top directory and reports in both directions: type, mode, owner, group, time to the nanosecond, size, SHA-256, link target, device numbers, hard links and every attribute by name. It found 0 differences in all 16 restores of that run and in every other unchanged restore, and it named each difference in the runs above.
- **Writes with the new credential,** from the host, on both storages: `GET` of `config` 200, then `PUT` of a new object, `DELETE` of it, `DELETE` and `PUT` of `config`, `PUT` of a bucket policy and `DELETE` of the bucket, each 403, then `GET` of `config` 200 again.
- **The case of B2:** 18 single tries with a limit of 90 seconds, one run under `strace`, 10 tries without a route.
- **Trivy 0.76.2,** three times as described above.
- **CI,** which I only read: [run 52792658671](https://github.com/LunarLabsLLC/Ark/actions/runs/52792658671) on `eb4c95d` passed. Its job `recovery` took 3 minutes on Linux 7.0.0-1020-azure with Docker 28.0.4 and printed `PASSED` eight times and `ok   recovery-runner-finds-difference`.

## Not blocking

- **N1 · "Can only read" is said, not shown.** [drill.sh:124](/home/luna/Ark/tests/recovery/drill.sh:124) writes it into the evidence, and no row tries a write. It is true, by the six refused writes above. One row with a refused `PUT` would pin it.
- **N2 · Two cases end by `timeout`, and restic's last line names something else.** Without the provider's key the last line is "Fatal: wrong password or no key found" ([debian-minio.md:232](/home/luna/Ark/tests/recovery/evidence/debian-minio.md:232)). With the old credential it is "unable to open config file: context canceled" ([debian-minio.md:92](/home/luna/Ark/tests/recovery/evidence/debian-minio.md:92)). The real cause stands only in the retry lines, and the exit code 124 is the one of `timeout`. The drill records this as it is. Whatever shows these errors in Phase 2 must not show the last line or the exit code alone.
- **N3 · On VersityGW the old credential is deleted, not disabled** ([versitygw.sh:8](/home/luna/Ark/tests/recovery/storages/versitygw.sh:8)). That is the stronger end, and the evidence says "ends" and records the server's answer. The word "disabled" in #25 fits only MinIO.
- **N4 · The restore fills holes.** `sparse` went from 8 to 16384 blocks and `vault.luks` from 4096 to 8192. Neither comparison counts this, and [ADR 0002](/home/luna/Ark/docs/adr/0002-backup-engines.md:67) lists sparse files as not covered. A restore can need more room than the source used, and the evidence does not say so.
- **N5 · `readiness.md` says "CI has not run yet"** ([readiness.md:17](/home/luna/Ark/docs/readiness.md:17)). It has, see above.
- **N6 · Nothing in the repository pins the checksum of restic.** [run.sh:13](/home/luna/Ark/tests/recovery/run.sh:13) takes `SHA256SUMS` from the same release page as the archive. That finds a broken download, not a replaced release. The two values in `run.sh` would make later runs independent of that page.
- **N7 · The time of "The old credential ends" is printed before the call that ends it** ([drill.sh:112](/home/luna/Ark/tests/recovery/drill.sh:112)). The refused command after it is the proof, so only the order of two lines.

## Agreement with the pages

[readiness.md:7](/home/luna/Ark/docs/readiness.md:7) says what D7 decided: a container with systemd counts as tested, the kernel is the host's, SELinux and AppArmor are untested, and one run on real virtual machines comes before "production-ready". Each evidence file says the same at its top and proves the shared kernel with a row. The row for the Linux agent marks nothing and says that the drill opens no gate. G1 asks for the commands, the storage with its version and the comparison, and all three are in each file. The table of threat 20 has six lines, and the drill takes each away once, `config` and the key file separately. The inventory is a shell file that the empty machine reads with `.`, which is fine for a file written by hand, and is not the JSON with a schema that the threat model asks of a kit Ark will import. When B1 and B2 are closed and the evidence is new, the row can name this review.
