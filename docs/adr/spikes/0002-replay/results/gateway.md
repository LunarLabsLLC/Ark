| rest-server 0.15.0 with --append-only --private-repos | Expected | Got | |
| --- | --- | --- | --- |
| a creates its repository | 0 | 0 | same |
| a backs up | 0 | 0 | same |
| a overwrites a pack | 403 | 403 | same |
| a overwrites config | 403 | 403 | same |
| a deletes a pack | 403 | 403 | same |
| the pack is unchanged | 9c18f70f3e6c1acaa1d5be82cf5c8d603c9b86d9fa26daa7e4d21734cc958ae1 | 9c18f70f3e6c1acaa1d5be82cf5c8d603c9b86d9fa26daa7e4d21734cc958ae1 | same |
| a: forget --prune | 3 | 3 | same |
| b reads the repository of a | 401 | 401 | same |
| b opens the repository of a, with its password | 1 | 1 | same |
| a writes a pack whose name is not its SHA-256 | 400 | 400 | same |

Differences: 0
