package engine

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"

	"golang.org/x/sys/unix"
)

func Platform() string {
	release, err := os.ReadFile("/etc/os-release")
	if err != nil || runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return ""
	}
	return fmt.Sprintf("linux-amd64-%x", sha256.Sum256(release))
}

func (e Engine) Ready(profile Profile) Code {
	if len(e.open) == 0 || !e.Allows(Platform()) {
		return Closed
	}
	if profile != Backup && profile != Check {
		return Invalid
	}
	self, err := os.Readlink("/proc/self")
	if err != nil || self != "1" || os.Getpid() != 1 {
		return NoPID
	}
	if !privateNetwork() {
		return NoNetwork
	}
	if !privateMounts(profile) {
		return NoMount
	}
	status, err := os.ReadFile("/proc/self/status")
	if err != nil || os.Geteuid() == 0 || !bytes.Contains(status, []byte("\nNoNewPrivs:\t1\n")) {
		return NoProfile
	}
	if !bytes.Contains(status, []byte("\nSeccomp:\t2\n")) {
		return NoFilter
	}
	if _, _, errno := unix.Syscall(unix.SYS_IO_URING_SETUP, 0, 0, 0); errno != unix.EACCES {
		return NoFilter
	}
	if !errors.Is(unix.Setns(-1, 0), unix.EPERM) {
		return NoNamespaces
	}
	for _, family := range []int{unix.AF_UNIX, unix.AF_INET6} {
		fd, err := unix.Socket(family, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
		if err == nil {
			_ = unix.Close(fd)
		}
		if !errors.Is(err, unix.EAFNOSUPPORT) {
			return NoFamilies
		}
	}
	var dev unix.Statfs_t
	if unix.Statfs("/dev", &dev) != nil || dev.Type != unix.TMPFS_MAGIC ||
		dev.Flags&(unix.ST_RDONLY|unix.ST_NOEXEC) != unix.ST_RDONLY|unix.ST_NOEXEC {
		return NoDevices
	}
	want := "0000000000000000"
	if profile == Backup {
		want = "0000000000000004"
	}
	for _, set := range []string{"CapEff", "CapPrm", "CapBnd", "CapAmb", "CapInh"} {
		if !bytes.Contains(status, []byte("\n"+set+":\t"+want+"\n")) {
			return NoProfile
		}
	}
	return Complete
}

func privateNetwork() bool {
	host, err := unix.GetsockoptUint64(0, unix.SOL_SOCKET, unix.SO_NETNS_COOKIE)
	if err != nil {
		return false
	}
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return false
	}
	defer unix.Close(fd)
	inside, err := unix.GetsockoptUint64(fd, unix.SOL_SOCKET, unix.SO_NETNS_COOKIE)
	if err != nil || inside == host {
		return false
	}
	devices, err := os.ReadFile("/proc/net/dev")
	return err == nil && bytes.Count(devices, []byte(":")) == 1 && strings.Contains(string(devices), "lo:")
}

func privateMounts(profile Profile) bool {
	var fs unix.Statfs_t
	if unix.Statfs("/", &fs) != nil || fs.Flags&unix.ST_RDONLY == 0 ||
		unix.Statfs("/staging", &fs) != nil || fs.Type != unix.TMPFS_MAGIC ||
		fs.Flags&(unix.ST_NOSUID|unix.ST_NODEV|unix.ST_NOEXEC) != unix.ST_NOSUID|unix.ST_NODEV|unix.ST_NOEXEC ||
		fs.Bsize <= 0 || fs.Blocks > (256<<20)/uint64(fs.Bsize) {
		return false
	}
	for _, path := range []string{"/tmp", "/var/tmp", "/dev/shm"} {
		if unix.Statfs(path, &fs) != nil || fs.Flags&unix.ST_RDONLY == 0 {
			return false
		}
	}
	if profile == Backup {
		return unix.Statfs("/source", &fs) == nil && fs.Flags&unix.ST_RDONLY != 0
	}
	_, err := os.Stat("/source")
	return os.IsNotExist(err)
}
