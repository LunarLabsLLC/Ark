# Local restic units

**G4 is closed.** The packaged server refuses both operations. No route, scheduler, worker container or agent starts these units. The [isolation drill](../../tests/engine/evidence.md) supplies approvals only in its separate Go test executable.

Run `maid engine-archive` in the build sandbox. The unsigned Linux amd64 archive and its SHA-256 file are in `dist/`. Verify the outside checksum there with `sha256sum -c SHA256SUMS`. Extract into an empty directory and check the inside manifest there with the same command. The archive contains the server, restic, the socket and service units, their shared isolation settings, empty service roots and licence notices.

## Host contract

The [drill](../../tests/engine/machine.sh) installs into disposable systemd machines. It uses these paths and permissions.

| Resource | Scope |
| --- | --- |
| `/usr/lib/ark/{ark-server,restic}` and `/usr/lib/systemd/system/ark-engine-*` | Root-owned. Include the shared `ark-engine-.service.d/isolation.conf` drop-in |
| `/var/lib/ark/engine-backup` and `/var/lib/ark/engine-check` | Separate empty, root-owned directories reserved for the service roots |
| `/etc/ark/engine-ca.pem` | Root-controlled public CA certificates used to verify storage TLS |
| `/srv/ark/source` | One locally approved source tree. Only the backup unit sees it, read-only at `/source`, without nested mounts. Do not put Ark configuration or live databases there |
| `/run/ark-engine-{backup,check}.sock` | Only root and the trusted local service group `ark`. Membership grants the ability to request a backup of the approved source once enabled. Never grant it to tenant accounts |
| `/proc/sys/kernel/core_pattern` | Both profiles must be able to read this setting. Use a file or pipe pattern for the entire job. Ark refuses socket patterns (`@` or `@@`) because they bypass the locked one-byte core limit. Drain running jobs before changing the setting |
| `debug.exception-trace` | Recommended `0`. Otherwise a crashing job can write a chosen file name and 64 bytes of its memory to the kernel log |

The local service connects to a socket. Systemd starts one fixed command per accepted connection. The service needs no permission to manage units. Before accepting credentials, the command checks the compiled approvals and the effective isolation. Its private loopback listener travels back over the accepted socket. The caller serves only CONNECT to the selected authority and must supply the operator's private destinations and live internal addresses. Restic checks TLS. The caller never sends a host path, flags or an executable.

The backup profile has only `CAP_DAC_READ_SEARCH`. It cannot capture `trusted.*` attributes. The check profile has no capabilities. The caller must supply a scoped writer or reader respectively. The engine cannot infer provider permissions from a key. Credential issuance and authorization remain behind G3. The result describes a process outcome. G5 controls verification claims.

Staging is a private 256 MiB tmpfs, memory is limited to 1 GiB and the job deadline is two hours or the caller's earlier deadline. Interrupted writes need reconciliation before retry. These limits have only been exercised on small fixtures.
