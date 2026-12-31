# recovery-runner-finds-difference

Run 2026-12-31T00:06:16Z. Each line is one run of `tests/recovery/run.sh debian` against VersityGW. `PLANT` changes the restored `web` in its directory `files`, so `..` is the top directory of the repository. `RESTORE` adds the option to the restore of `web`. The runner has to end with 1, for this one difference and no other. A hard link between the two restores is a difference of both, so it counts twice

| Changed | Has to be named | Named | Differences | Exit code | |
| --- | --- | --- | --- | --- | --- |
| `ARK_RECOVERY_PLANT="setfacl -b acl"` | ACL | ACL | 1 | 1 | found |
| `ARK_RECOVERY_PLANT="setfacl -m u:5:r hard"` | ACL | ACL | 1 | 1 | found |
| `ARK_RECOVERY_PLANT="setcap cap_sys_admin+ep setuid"` | file capability | file capability | 1 | 1 | found |
| `ARK_RECOVERY_PLANT="setfattr -n user.leak -v new user"` | `user.*` attribute | `user.*` attribute | 1 | 1 | found |
| `ARK_RECOVERY_PLANT="chmod 700 .."` | mode, with setuid | mode, with setuid | 1 | 1 | found |
| `ARK_RECOVERY_PLANT="touch -d 2001-01-01 .."` | time, to the nanosecond | time, to the nanosecond | 1 | 1 | found |
| `ARK_RECOVERY_RESTORE="--exclude-xattr user.second"` | `user.*` attribute | `user.*` attribute | 1 | 1 | found |
| `ARK_RECOVERY_PLANT="t="$(stat -c %y .)" && ln -f /restored/db/srv/db/files/time time && touch -d "$t" ."` | links from outside the folder | links from outside the folder | 2 | 1 | found |
