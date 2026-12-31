package inventory

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

var databases = map[string]string{
	"postgres": "postgresql", "postmaster": "postgresql", "mysqld": "mysql", "mariadbd": "mariadb", "mongod": "mongodb", "redis-server": "redis",
	"valkey-server": "valkey", "clickhouse-serv": "clickhouse", "influxd": "influxdb", "cockroach": "cockroachdb",
}

var runtimes = map[string]string{
	"/run/docker.sock": "docker", "/run/podman/podman.sock": "podman", "/run/containerd/containerd.sock": "containerd", "/run/crio/crio.sock": "cri-o",
}

var onNetwork = []string{"nfs", "nfs4", "cifs", "smb3", "ceph", "9p", "afs", "glusterfs", "virtiofs"}

const longestReport = 200 << 10

func Scan(proc string) (agentapi.Inventory, error) {
	systems, more, err := fileSystems(proc)
	if err != nil {
		return agentapi.Inventory{}, err
	}
	running, err := runningDatabases(proc)
	return agentapi.Inventory{FileSystems: systems, MoreFileSystems: more, Databases: running, ContainerRuntimes: containerRuntimes()}, err
}

func fileSystems(proc string) (found []agentapi.FileSystem, more bool, err error) {
	known, err := os.ReadFile(filepath.Join(proc, "filesystems"))
	if err != nil {
		return nil, false, err
	}
	onDisk := map[string]bool{"zfs": true, "squashfs": false}
	for line := range strings.Lines(string(known)) {
		if flag, kind, two := strings.Cut(strings.TrimRight(line, "\n"), "\t"); two && flag == "" && kind != "squashfs" {
			onDisk[kind] = true
		}
	}
	mounts, err := os.ReadFile(filepath.Join(proc, "1", "mountinfo"))
	if err != nil {
		return nil, false, err
	}
	found = []agentapi.FileSystem{}
	size, seen := 0, map[string]bool{}
	for line := range strings.Lines(string(mounts)) {
		mount, about, split := strings.Cut(line, " - ")
		fields, kind := strings.Fields(mount), strings.Fields(about)
		if !split || len(fields) < 5 || len(kind) == 0 {
			return nil, false, errors.New("the list of mounts cannot be read")
		}
		path, remote := unescape(fields[4]), slices.Contains(onNetwork, kind[0]) || strings.HasPrefix(kind[0], "fuse.")
		if seen[path] || !onDisk[kind[0]] && !remote && path != "/" || !sendable(path) {
			continue
		}
		entry := agentapi.FileSystem{Path: path, Type: kind[0]}
		if long := []rune(kind[0]); len(long) > agentapi.LongestType {
			entry.Type = string(long[:agentapi.LongestType])
		}
		if !remote {
			if info, err := os.Lstat(path); err == nil && !info.IsDir() {
				continue
			}
			entry.Size, entry.Used = room(path)
		}
		seen[path] = true
		raw, err := json.Marshal(entry)
		if err != nil {
			return nil, false, err
		}
		if size += len(raw) + 1; len(found) == agentapi.MostSystems || size > longestReport {
			return found, true, nil
		}
		found = append(found, entry)
	}
	return found, false, nil
}

func sendable(path string) bool {
	return utf8.ValidString(path) && utf8.RuneCountInString(path) <= agentapi.LongestPath && !strings.ContainsFunc(path, unicode.IsControl)
}

func unescape(path string) string {
	var plain strings.Builder
	for i := 0; i < len(path); i++ {
		if path[i] == '\\' && i+3 < len(path) {
			if code, err := strconv.ParseUint(path[i+1:i+4], 8, 8); err == nil {
				plain.WriteByte(byte(code))
				i += 3
				continue
			}
		}
		plain.WriteByte(path[i])
	}
	return plain.String()
}

func room(path string) (size, used *int64) {
	var stat unix.Statfs_t
	const most = 1 << 40
	if unix.Statfs(path, &stat) != nil || stat.Blocks > most || stat.Bfree > stat.Blocks || stat.Bsize < 1 || stat.Bsize > 1<<20 {
		return nil, nil
	}
	all, taken := int64(stat.Blocks)*stat.Bsize, int64(stat.Blocks-stat.Bfree)*stat.Bsize
	return &all, &taken
}

func runningDatabases(proc string) ([]string, error) {
	processes, err := filepath.Glob(filepath.Join(proc, "[0-9]*", "comm"))
	if err != nil {
		return nil, err
	}
	found := map[string]bool{}
	for _, path := range processes {
		name, err := os.ReadFile(path)
		if server := databases[strings.TrimSpace(string(name))]; err == nil && server != "" {
			found[server] = true
		}
	}
	return names(found), nil
}

func containerRuntimes() []string {
	found := map[string]bool{}
	for path, name := range runtimes {
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			found[name] = true
		}
	}
	return names(found)
}

func names(found map[string]bool) []string {
	return slices.AppendSeq([]string{}, slices.Values(slices.Sorted(maps.Keys(found))))
}
