| A systemd unit with CAP_DAC_READ_SEARCH, PrivateNetwork and one way out | Expected | Got | |
| --- | --- | --- | --- |
| network devices inside | lo | lo | same |
| through the bridge: init | 0 | 0 | same |
| through the bridge: backup of files only root can read | 0 | 0 | same |
| through the bridge: check --read-data | 0 | 0 | same |
|   the proxy saw only the approved origin | accepted CONNECT storage.test:9105 | accepted CONNECT storage.test:9105 | same |
| writing to the source | 2 | 2 | same |
| more than 64 MiB in the staging directory | 1 | 1 | same |

| Ways around it | Expected | Got | |
| --- | --- | --- | --- |
| no proxy setting, by name | 124 | 124 | same |
| no proxy setting, by address | 124 | 124 | same |
| NO_PROXY for the storage | 124 | 124 | same |
| another name on the same server | 124 | 124 | same |
|   the proxy refused it | yes | yes | same |
| UDP to a public resolver | 1 | 1 | same |
| proxy stopped: restic goes on trying until it is ended | 124 | 124 | same |

Differences: 0
