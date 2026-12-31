# `agent-on-four-distributions`: fedora

- Run 2026-12-31T19:19:59Z, the network is cut for 90 seconds
- Machine: Fedora Linux 45 (Container Image), systemd 262 (262.2-1.fc45), image from `fedora:45@sha256:a7d72ba2745b100a3351087472e5ee7b2450af7cf331e7673007e3817612839c`
- Kernel: Linux 7.0.0-44-generic x86_64, **shared with the host of the container**. The machine runs privileged, so SELinux and AppArmor are untested
- Archive of the agent: `ed841c019977003201c04332ed2f3435d2dd18f1270fcf75eb617d4e6ba5f310`. **A release of Ark refuses all of this.** The server is a test executable that opens the gate, and so is the program that answers for a complete isolation
Creating group 'ark-agent' with GID 997.
Creating user 'ark-agent' (Ark agent) with UID 997 and GID 997.

**Enrollment**

| | Expected | Got | Equal |
| --- | --- | --- | --- |
| systemd accepts the units |  |  | yes |
| a token as an argument: exit code, and the message has the token | 1 no | 1 no | yes |
| enroll while nothing answers: exit code | 1 | 1 | yes |
| enroll with a token that a newer one has ended: exit code and reason | 1 token_refused | 1 token_refused | yes |
| enroll at the prompt: a fingerprint is shown | 64 | 64 | yes |
| enroll with the same token again: exit code and reason | 1 token_refused | 1 token_refused | yes |
| state in Ark, with a heartbeat of this version | waiting dev | waiting dev | yes |
| an order before the confirmation | not_confirmed | not_confirmed | yes |
| a wrong fingerprint | validation_failed | validation_failed | yes |
| the fingerprint that the machine shows | active | active | yes |

**The channel**

| | Expected | Got | Equal |
| --- | --- | --- | --- |
| an inventory scan | done | done | yes |
| the root file system is in the inventory | / | / | yes |
| the isolation test of a release | closed | closed | yes |
| sockets of the agent that listen, and new listeners on the machine | 0 0 | 0 0 | yes |
| an order that the local policy does not allow | refused outside_policy | refused outside_policy | yes |
| an order while everybody can write the policy | refused policy_open | refused policy_open | yes |
| the isolation test with an approval | complete | complete | yes |
| the isolation test of a unit with the network of the machine | failed | failed | yes |

**Lost answers, `agent-lost-answers`**

| | Expected | Got | Equal |
| --- | --- | --- | --- |
| answers were lost before the agent is killed | yes | yes | yes |
| answers that are still to be lost | 0 | 0 | yes |
| the order | done | done | yes |
| state in Ark | active | active | yes |

**No contact for 90 seconds, `agent-reports-after-disconnect`**

| | Expected | Got | Equal |
| --- | --- | --- | --- |
| what the machine says | unreachable, 4 reports wait | unreachable, 4 reports wait | yes |
| the order that was given meanwhile | done | done | yes |
| numbers of the reports that arrived, in this order | 9 10 11 12 13 | 9 10 11 12 13 | yes |
| all reports since the enrollment, each once and in order | 1 2 3 4 5 6 7 8 9 10 11 12 13 | 1 2 3 4 5 6 7 8 9 10 11 12 13 | yes |

**A full disk**

| | Expected | Got | Equal |
| --- | --- | --- | --- |
| what Ark sees | disk_full | disk_full | yes |
| an order is not taken | unconfirmed, open, no outcome | unconfirmed, open, no outcome | yes |
| the order when there is room again | confirmed, ended, done | confirmed, ended, done | yes |
| what Ark sees | "" | "" | yes |

**Memory**

| | Expected | Got | Equal |
| --- | --- | --- | --- |
| the idle agent: at most 40 MiB | yes | yes | yes |
| control group now, its peak, and the most resident memory of the process, in MiB | | 5.8, 6.3, 10.9 | |

**An expired certificate**

| | Expected | Got | Equal |
| --- | --- | --- | --- |
| its service: exit code | 78 | 78 | yes |
| what the machine says | certificate expired | certificate expired | yes |
| its service after the pause between two starts | failed | failed | yes |

**A copy and a revocation**

| | Expected | Got | Equal |
| --- | --- | --- | --- |
| a machine that was set back to an older state | stopped | stopped | yes |
| its service: exit code | 78 | 78 | yes |
| its service after the pause between two starts | failed | failed | yes |
| enrolled again, with the token from a descriptor | waiting | waiting | yes |
| confirmed again | active | active | yes |
| an order for the new identity | done | done | yes |
| revoked | revoked | revoked | yes |
| its service ends: exit code | 78 | 78 | yes |
| what the machine says | revoked | revoked | yes |
| enroll a revoked machine: exit code and reason | 1 token_refused | 1 token_refused | yes |

**Tokens, `agent-token-hidden`**

| | Expected | Got | Equal |
| --- | --- | --- | --- |
| tokens that this drill used | 4 | 4 | yes |
| lines with a token in `prompt` | 0 | 0 | yes |
| lines with a token in `argument` | 0 | 0 | yes |
| lines with a token in `closed` | 0 | 0 | yes |
| lines with a token in `burnt` | 0 | 0 | yes |
| lines with a token in `again` | 0 | 0 | yes |
| lines with a token in `descriptor` | 0 | 0 | yes |
| lines with a token in `last` | 0 | 0 | yes |
| lines with a token in `journal` | 0 | 0 | yes |
| lines with a token in `samples` | 0 | 0 | yes |
| lines with a token in `metrics` | 0 | 0 | yes |
| lines with a token in `log` | 0 | 0 | yes |
| lines with a token in `database` | 0 | 0 | yes |
| lines with a token in `server` | 0 | 0 | yes |
| the search finds a token where one is | yes | yes | yes |
| the samples have the command of the enrollment | yes | yes | yes |
| files of the machine with a token | 0 | 0 | yes |

Differences: 0
