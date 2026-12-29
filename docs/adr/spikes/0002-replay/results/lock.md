| Identities, bucket with lock | Expected | Got | |
| --- | --- | --- | --- |
| writer: backup | 0 | 0 | same |
| writer: forget | 3 | 3 | same |
| reader: snapshots without --no-lock | 1 | 1 | same |
| reader: check --read-data --no-lock | 0 | 0 | same |
| reader: restore --no-lock | 0 | 0 | same |
| restored equals source | 0 | 0 | same |
| inventory holds config, key, snapshot, index, packs | 1 1 1 1 yes | 1 1 1 1 yes | same |
| each object except config is named by the SHA-256 of its contents | 0 | 0 | same |

| What refuses the deletion of one version | Expected | Got | |
| --- | --- | --- | --- |
| lock, maintenance without the right | 1 | 1 | same |
|   the reason is the lock, not the policy | yes | yes | same |
| lock, maintenance with an explicit deny | 1 | 1 | same |
|   the reason is the policy | yes | yes | same |
| lock, root with every right | 1 | 1 | same |
|   the reason is the lock | yes | yes | same |
| packs in the bucket without lock, at least 3 | yes | yes | same |
| no lock, open-writer: exit code | 1 | 1 | same |
|   versions left with this ID | 1 | 1 | same |
| no lock, open-deny: exit code | 1 | 1 | same |
|   versions left with this ID | 1 | 1 | same |
| no lock, open-maintenance: exit code | 0 | 0 | same |
|   versions left with this ID | 0 | 0 | same |
| no lock, root: exit code | 0 | 0 | same |
|   versions left with this ID | 0 | 0 | same |

| Overwritten pack, everything deleted, recovery from the recorded versions | Expected | Got | |
| --- | --- | --- | --- |
| writer overwrites a pack | 0 | 0 | same |
| reader: check finds it | 1 | 1 | same |
| newest version no longer matches its name | no | no | same |
| root deletes every object: current objects left | 0 | 0 | same |
| copy the recorded versions to a new bucket | 0 | 0 | same |
| check --read-data there, reader, no unlock needed | 0 | 0 | same |
| restore there | 0 | 0 | same |
| restored equals source | 0 | 0 | same |
| recovery by the newest version would take the false pack | yes | yes | same |

Differences: 0
