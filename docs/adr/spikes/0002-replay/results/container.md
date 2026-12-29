Image: debian@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
Profile: moby/profiles 8c7b0d245fcc96dcb12ded02e1c2a976933cda90, with these calls allowed in addition: clone clone3 unshare setns mount umount2 pivot_root fsopen fsconfig fsmount fspick move_mount open_tree mount_setattr
Docker: 29.8.2, runtime runc version 1.5.1, [name=seccomp,profile=builtin name=cgroupns]
Kernel security modules: capability,landlock,selinux

| An ordinary user in a container, no capabilities, no new privileges | Expected | Got | |
| --- | --- | --- | --- |
| default profile: user, network and mount namespace | 1 | 1 | same |
| the downloaded default profile behaves the same | 1 | 1 | same |
| worker profile: user, network and mount namespace | 0 | 0 | same |
| worker profile: devices in the new network namespace | lo | lo | same |
| worker profile: bind mount of /etc, read-only, inside | 0 | 0 | same |
| worker profile: tmpfs with a size limit, inside | 0 | 0 | same |
| worker profile: restic backs up inside | 0 | 0 | same |
| worker profile: mount without a user namespace | 32 | 32 | same |
| worker profile: network namespace without a user namespace | 1 | 1 | same |

Differences: 0
