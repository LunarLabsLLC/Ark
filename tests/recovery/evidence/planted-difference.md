# recovery-runner-finds-difference

Run 2026-12-30T16:32:09Z. `ARK_RECOVERY_PLANT="setfacl -b acl" tests/recovery/run.sh debian` takes one ACL away from the restored `web` before the comparison

```console
| web: checks that found a difference to the source | none | ACL | DIFFERENT |
Differences: 1
FAILED debian-versitygw, exit code 1
| web: checks that found a difference to the source | none | ACL | DIFFERENT |
Differences: 1
FAILED debian-minio, exit code 1
[exit code 1]
```
