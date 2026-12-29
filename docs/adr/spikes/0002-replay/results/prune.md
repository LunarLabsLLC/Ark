| One plan: forget, then a prune that dies | Expected | Got | |
| --- | --- | --- | --- |
| forget the full ID | 0 | 0 | same |
| snapshots left | 8e4d11af17619e103580066577d61feb8223828292e6537a3d875128f37f2abe | 8e4d11af17619e103580066577d61feb8223828292e6537a3d875128f37f2abe | same |
| prune is still running when it is killed | yes | yes | same |
| it was repacking | yes | yes | same |
| restore after the crash | 0 | 0 | same |
| restored equals source | 0 | 0 | same |
| check --read-data after the crash | 0 | 0 | same |
| second prune is stopped by the lock that was left | 11 | 11 | same |
| unlock --remove-all, after the process is known to be gone | 0 | 0 | same |
| prune again | 0 | 0 | same |
| check --read-data | 0 | 0 | same |

| What the first inventory is worth after the prune | Expected | Got | |
| --- | --- | --- | --- |
| recorded objects that are no longer current | yes | yes | same |
| current objects that the first inventory does not know | yes | yes | same |
| copy the first inventory to a new bucket | 0 | 0 | same |
| both snapshots are there | 2 | 2 | same |
| check --read-data there | 0 | 0 | same |

| Reader without a lock while prune runs | Expected | Got | |
| --- | --- | --- | --- |
| forget and prune finish | 0 | 0 | same |
| the restore that ran beside it fails | 1 | 1 | same |

Differences: 0
