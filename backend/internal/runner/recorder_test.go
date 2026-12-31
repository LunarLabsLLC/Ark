package runner

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/LunarLabsLLC/Ark/packages/engine"
)

const recorder = "172.28.26.20"

func record() {
	tcp, err := new(net.ListenConfig).Listen(context.Background(), "tcp4", ":9000")
	if err != nil {
		os.Exit(1)
	}
	go func() {
		for {
			conn, err := tcp.Accept()
			if err != nil {
				os.Exit(1)
			}
			fmt.Println("unexpected tcp")
			_ = conn.Close()
		}
	}()
	for _, port := range []string{"53", "9000"} {
		udp, err := new(net.ListenConfig).ListenPacket(context.Background(), "udp4", ":"+port)
		if err != nil {
			os.Exit(1)
		}
		go func() {
			for {
				if _, _, err := udp.ReadFrom(make([]byte, 512)); err != nil {
					os.Exit(1)
				}
				fmt.Println("unexpected udp", port)
			}
		}()
	}
	redirect := http.Server{
		Addr:              ":9443",
		ReadHeaderTimeout: time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Println("redirect")
			http.Redirect(w, r, "https://other.test:9000/drill/repo/config", http.StatusTemporaryRedirect)
		}),
	}
	fmt.Println("recording")
	if redirect.ListenAndServeTLS("/certs/public.crt", "/certs/private.key") != nil {
		os.Exit(1)
	}
}

func front(storage string) {
	to, err := url.Parse(storage)
	if err != nil {
		os.Exit(1)
	}
	server := http.Server{
		Addr:              ":9000",
		ReadHeaderTimeout: 10 * time.Second,
		Handler: &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(to)
			r.Out.Host = r.In.Host
		}},
	}
	if server.ListenAndServeTLS("/certs/public.crt", "/certs/private.key") != nil {
		os.Exit(1)
	}
}

func confined(profile engine.Profile) string {
	for _, path := range []string{"/dev/log", "/run/systemd/journal/socket", "/run/systemd/journal/stdout", "/run/systemd/journal/dev-log"} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			return "journal socket visible"
		}
	}
	for _, family := range []int{unix.AF_UNIX, unix.AF_INET6} {
		if fd, err := unix.Socket(family, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, 0); err == nil {
			_ = unix.Close(fd)
			return "unexpected socket family"
		}
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return "no proc"
	}
	for _, entry := range entries {
		if pid, err := strconv.Atoi(entry.Name()); err == nil && pid != 1 {
			return "multiple processes"
		}
	}
	if data, err := os.ReadFile("/proc/2/environ"); err == nil {
		status, err := os.ReadFile("/proc/2/status")
		if err != nil || !bytes.Contains(status, []byte("\nTgid:\t1\n")) || bytes.Contains(data, []byte("AWS_")) {
			return "other environment visible"
		}
	}
	for _, path := range []string{"/fixtures/password", "/fixtures/reader", "/fixtures/writer", "/fixtures/maintenance", "/fixtures/made", "/proc/2/root/staging/marker", "/staging/marker", "/root/.aws/credentials"} {
		if _, err := os.Stat(path); err == nil {
			return "visible file " + path
		}
	}
	writable := ""
	for _, path := range []string{"/tmp/marker", "/var/tmp/marker", "/dev/shm/marker", "/source/marker", "/marker"} {
		if os.WriteFile(path, []byte("private"), 0o600) == nil {
			writable += path + " "
		}
	}
	if writable != "" {
		return "writable outside staging " + writable
	}
	if os.WriteFile("/staging/marker", []byte("private"), 0o600) != nil {
		return "marker write failed"
	}
	if _, err := os.Stat("/source/private"); profile != engine.Backup && !os.IsNotExist(err) {
		return "source exposed"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "/usr/lib/ark/ark-server", "probe").Run(); err != nil {
		return "child probe failed: " + err.Error()
	}
	return ""
}

func crashChildren() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for name, signal := range map[string]syscall.Signal{"keyctl": unix.SIGSYS, "memfd_create": unix.SIGSYS, "abort": unix.SIGABRT} {
		cmd := exec.CommandContext(ctx, "/usr/lib/ark/ark-server", name)
		cmd.Env = []string{"AWS_SECRET_ACCESS_KEY=ark-crash-marker", "GOTRACEBACK=crash"}
		if cmd.Run() == nil || cmd.ProcessState == nil {
			return false
		}
		status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus)
		if !ok || status.Signal() != signal || status.CoreDump() {
			return false
		}
	}
	return true
}

func probe() {
	for _, test := range []struct{ network, address string }{
		{"tcp4", recorder + ":9000"}, {"udp4", recorder + ":9000"}, {"udp4", recorder + ":53"}, {"tcp4", "other.test:9000"},
	} {
		conn, err := (&net.Dialer{Timeout: 250 * time.Millisecond}).DialContext(context.Background(), test.network, test.address)
		if err == nil {
			_, err = io.WriteString(conn, "drill")
			_ = conn.Close()
			if err == nil {
				os.Exit(1)
			}
		}
	}
}
