| The dump runs in its own process, restic only reads a pipe | Expected | Got | |
| --- | --- | --- | --- |
| dump that succeeds | 0 | 0 | same |
|   snapshots | 1 | 1 | same |
|   the same bytes | b2bc7d3f8b652d2ec96865b68ad8f80e22cca174abe1aed7889e242a747d590f  - | b2bc7d3f8b652d2ec96865b68ad8f80e22cca174abe1aed7889e242a747d590f  - | same |
| dump that ends with an error | 1 | 1 | same |
| dump that is killed | 1 | 1 | same |
|   snapshots | 1 | 1 | same |

Differences: 0
