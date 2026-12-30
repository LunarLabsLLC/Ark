import collections, hashlib, os, stat, sys

ENTRY = "entry with its name and type"
OTHER = "every other attribute"
CHECKS = [
    ENTRY,
    "contents",
    "owner and group",
    "mode, with setuid",
    "time, to the nanosecond",
    "target of a symbolic link",
    "time of a symbolic link",
    "hard link",
    "links from outside the folder",
    "device number",
    "`user.*` attribute",
    "`trusted.*` attribute",
    "file capability",
    "ACL",
    "default ACL of a directory",
    OTHER,
]


def check_of(attribute):
    named = {
        "security.capability": "file capability",
        "system.posix_acl_access": "ACL",
        "system.posix_acl_default": "default ACL of a directory",
    }
    return named.get(attribute) or {"user": "`user.*` attribute", "trusted": "`trusted.*` attribute"}.get(attribute.split(".")[0], OTHER)


def stop(error):
    raise error


def read(root):
    found, linked, counted = {check: {} for check in CHECKS}, collections.defaultdict(list), {}
    below = (os.path.join(folder, name) for folder, folders, files in os.walk(root, onerror=stop) for name in folders + files)
    for path in (root, *below):
        info, name = os.lstat(path), os.path.relpath(path, root)
        link = stat.S_ISLNK(info.st_mode)
        found[ENTRY][name, ""] = stat.S_IFMT(info.st_mode)
        found["owner and group"][name, ""] = info.st_uid, info.st_gid
        found["time of a symbolic link" if link else "time, to the nanosecond"][name, ""] = info.st_mtime_ns
        if link:
            found["target of a symbolic link"][name, ""] = os.readlink(path)
        else:
            found["mode, with setuid"][name, ""] = stat.S_IMODE(info.st_mode)
        if stat.S_ISREG(info.st_mode):
            with open(path, "rb") as file:
                found["contents"][name, ""] = hashlib.file_digest(file, "sha256").digest()
        if stat.S_ISCHR(info.st_mode) or stat.S_ISBLK(info.st_mode):
            found["device number"][name, ""] = info.st_rdev
        for attribute in os.listxattr(path, follow_symlinks=False):
            found[check_of(attribute)][name, attribute] = os.getxattr(path, attribute, follow_symlinks=False)
        linked[info.st_dev, info.st_ino].append(name)
        if not stat.S_ISDIR(info.st_mode):
            counted[info.st_dev, info.st_ino] = info.st_nlink
    for inode, names in linked.items():
        if len(names) > 1:
            found["hard link"].update({(name, ""): sorted(names) for name in names})
        if counted.get(inode, len(names)) != len(names):
            found["links from outside the folder"].update({(name, ""): counted[inode] - len(names) for name in names})
    return found


def show(key):
    return " ".join(f"`{os.fsencode(part).decode('utf-8', 'backslashreplace')}`".replace("\n", "\\n") for part in key if part)


source, restored = read(sys.argv[1]), read(sys.argv[2])
both = source[ENTRY].keys() & restored[ENTRY].keys()
for check in CHECKS:
    before, after = source[check], restored[check]
    keys = sorted(key for key in before.keys() | after.keys() if check == ENTRY or (key[0], "") in both)
    wrong = [f"{show(key)} {'lost' if key not in after else 'added' if key not in before else 'changed'}" for key in keys if before.get(key) != after.get(key)]
    print(f"| {check} | {f'{len(keys) - len(wrong)} of {len(keys)}' if keys else 'none'}{': ' if wrong else ''}{', '.join(wrong)} |")
