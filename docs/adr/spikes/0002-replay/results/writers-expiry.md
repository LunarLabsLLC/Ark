| Two machines, one bucket, one writer for each prefix | Expected | Got | |
| --- | --- | --- | --- |
| a backs up into its own prefix | 0 | 0 | same |
| b backs up into its own prefix | 0 | 0 | same |
| a lists the prefix of b | 1 | 1 | same |
| a reads the config of b | 1 | 1 | same |
| a writes into the prefix of b | 1 | 1 | same |
| a opens the repository of b, with its password | 1 | 1 | same |
| a deletes its own pack | 1 | 1 | same |
| a overwrites its own config | 0 | 0 | same |

| End of one writer at the storage, the machine is not told | Expected | Got | |
| --- | --- | --- | --- |
| a backs up with its copied credential: restic tries until it is ended | 124 | 124 | same |
|   objects added in the prefix of a | 0 | 0 | same |
| a reads with its copied credential | 1 | 1 | same |
| b still backs up | 0 | 0 | same |

| Temporary credential, limited to one prefix | Expected | Got | |
| --- | --- | --- | --- |
| restic backs up with it | 0 | 0 | same |
| and cannot open the other prefix | 1 | 1 | same |
| after 900 seconds: restic tries until it is ended | 124 | 124 | same |
|   objects added | 0 | 0 | same |
| after 900 seconds: the permanent identity still works | 0 | 0 | same |

Differences: 0
