| What the backup itself contains, by the rights of the process | Expected | Got | |
| --- | --- | --- | --- |
| root: exit code | 0 | 0 | same |
| agent user with CAP_DAC_READ_SEARCH: exit code | 0 | 0 | same |
|   messages about something missing | 0 | 0 | same |
| agent user with CAP_SYS_ADMIN too: exit code | 0 | 0 | same |
| entries, root | 16 | 16 | same |
| trusted attributes: root, agent, agent with CAP_SYS_ADMIN | 1 0 1 | 1 0 1 | same |
| file capability and ACL in the tree of the agent | security.capability system.posix_acl_access user.note | security.capability system.posix_acl_access user.note | same |
| everything else is equal to root | 0 | 0 | same |

Differences: 0
