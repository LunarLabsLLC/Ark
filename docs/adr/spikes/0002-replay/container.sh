#!/usr/bin/env bash
. "$(dirname "$0")/lib.sh"
image=debian@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
docker pull -q "$image" >/dev/null
revision=8c7b0d245fcc96dcb12ded02e1c2a976933cda90
curl -fsS "https://raw.githubusercontent.com/moby/profiles/$revision/seccomp/default.json" > "$work/default.json"
jq '.syscalls += [{ "names": ["clone", "clone3", "unshare", "setns", "mount", "umount2", "pivot_root", "fsopen", "fsconfig", "fsmount", "fspick", "move_mount", "open_tree", "mount_setattr"], "action": "SCMP_ACT_ALLOW" }]' "$work/default.json" > "$work/worker.json"
mkdir -p "$work/job" && cp "$(command -v restic)" "$work/job/" && chmod 777 "$work/job"
echo "Image: $(docker image inspect "$image" --format '{{index .RepoDigests 0}}')"
echo "Profile: moby/profiles $revision, with these calls allowed in addition: $(jq -r '.syscalls[-1].names | join(" ")' "$work/worker.json")"
echo "Docker: $(docker version --format '{{.Server.Version}}'), runtime $(runc --version | head -1), $(docker info --format '{{.SecurityOptions}}')"
echo "Kernel security modules: $(cat /sys/kernel/security/lsm)"
box() { docker run --rm --network none --user 65534:65534 --cap-drop ALL --security-opt no-new-privileges "${options[@]}" -v "$work/job:/job" "$image" "$@"; }

heading "An ordinary user in a container, no capabilities, no new privileges"
options=(); row "default profile: user, network and mount namespace" 1 "$(code box unshare -Unm true)"
options=(--security-opt "seccomp=$work/default.json"); row "the downloaded default profile behaves the same" 1 "$(code box unshare -Unm true)"
options=(--security-opt "seccomp=$work/worker.json"); row "worker profile: user, network and mount namespace" 0 "$(code box unshare -Unm true)"
row "worker profile: devices in the new network namespace" lo "$(box unshare -Un sh -c 'tail -n +3 /proc/net/dev | cut -d: -f1 | tr -d " "')"
row "worker profile: bind mount of /etc, read-only, inside" 0 "$(code box unshare -Urnm sh -c 'mount --rbind /etc /mnt && mount -o remount,bind,ro /mnt && ! touch /mnt/x 2>/dev/null')"
row "worker profile: tmpfs with a size limit, inside" 0 "$(code box unshare -Urnm mount -t tmpfs -o size=1M tmpfs /mnt)"
row "worker profile: restic backs up inside" 0 "$(code box unshare -Unm sh -c 'export RESTIC_PASSWORD=replay; /job/restic --no-cache -r /job/repo init && /job/restic --no-cache -r /job/repo backup /etc/debian_version')"
row "worker profile: mount without a user namespace" 32 "$(code box mount -t tmpfs tmpfs /mnt)"
row "worker profile: network namespace without a user namespace" 1 "$(code box unshare -n true)"
printf '\nDifferences: %s\n' "$differences"
