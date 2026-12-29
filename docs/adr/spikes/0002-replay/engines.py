import collections, hashlib, os, stat, sys


def attributes(path):
    return {name: os.getxattr(path, name, follow_symlinks=False) for name in os.listxattr(path, follow_symlinks=False)}


def read(root):
    entries, inodes = {}, collections.defaultdict(list)
    for folder, folders, files in os.walk(root):
        for name in folders + files:
            path = os.path.join(folder, name)
            info, key = os.lstat(path), os.path.relpath(path, root)
            kind = stat.S_IFMT(info.st_mode)
            entries[key] = {
                "type": kind,
                "contents": hashlib.sha256(open(path, "rb").read()).digest() if stat.S_ISREG(info.st_mode) else None,
                "owner": (info.st_uid, info.st_gid),
                "mode": None if stat.S_ISLNK(info.st_mode) else stat.S_IMODE(info.st_mode),
                "time": None if stat.S_ISLNK(info.st_mode) else info.st_mtime_ns,
                "link time": info.st_mtime_ns if stat.S_ISLNK(info.st_mode) else None,
                "link": os.readlink(path) if stat.S_ISLNK(info.st_mode) else None,
                "device": info.st_rdev if stat.S_ISCHR(info.st_mode) else None,
                "attributes": attributes(path),
            }
            inodes[info.st_ino].append(key)
    for names in inodes.values():
        for key in names:
            entries[key]["group"] = tuple(sorted(names)) if len(names) > 1 else None
    return entries


CHECKS = [
    ("entry with its name and type", lambda e: e["type"]),
    ("contents", lambda e: e["contents"]),
    ("owner and group", lambda e: e["owner"]),
    ("mode, with setuid", lambda e: e["mode"]),
    ("time, to the nanosecond", lambda e: e["time"]),
    ("target of a symbolic link", lambda e: e["link"]),
    ("time of a symbolic link", lambda e: e["link time"]),
    ("hard link", lambda e: e["group"]),
    ("device number", lambda e: e["device"]),
    ("`user.*` attribute", lambda e: e["attributes"].get("user.note")),
    ("`trusted.*` attribute", lambda e: e["attributes"].get("trusted.note")),
    ("file capability", lambda e: e["attributes"].get("security.capability")),
    ("ACL", lambda e: e["attributes"].get("system.posix_acl_access")),
    ("default ACL of a directory", lambda e: e["attributes"].get("system.posix_acl_default")),
]


def show(key):
    return os.fsencode(key).decode("utf-8", "backslashreplace").replace("\n", "\\n")


def compare(source, target, value):
    names = [key for key, entry in source.items() if value(entry) is not None]
    lost = [key for key in names if key not in target or value(target[key]) != value(source[key])]
    text = f"{len(names) - len(lost)} of {len(names)}"
    return text + (": not " + ", ".join(f"`{show(key)}`" for key in sorted(lost)) if 0 < len(lost) < len(names) else "")


source = read(sys.argv[1])
targets = [read(path) for path in sys.argv[2:]]
for name, value in CHECKS:
    print("| " + " | ".join([name] + [compare(source, target, value) for target in targets]) + " |")
extra = [sorted(show(key) for key in target if key not in source) for target in targets]
print("| names that the source does not have | " + " | ".join(", ".join(f"`{key}`" for key in names) or "none" for names in extra) + " |")
