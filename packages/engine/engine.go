package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"time"
)

type Profile string

const (
	Backup  Profile = "backup"
	Check   Profile = "check"
	Create  Profile = "create"
	Binary          = "/usr/lib/ark/restic"
	Version         = "0.20.0"
	Digest          = "c109579d3a1a4d26094bef5400ac5645fceb1043414c05f51b8fb48272001c72"
	Limit           = 2 * time.Hour
)

type Approval struct {
	Platform string
	Digest   string
}

func Release() []Approval { return nil }

type Engine struct {
	open []Approval
}

func New(open []Approval) Engine { return Engine{open: slices.Clone(open)} }

func (e Engine) Allows(platform string) bool {
	return platform != "" && slices.Contains(e.open, Approval{Platform: platform, Digest: Digest})
}

type Repository struct {
	Location string
	Region   string
	Proxy    netip.AddrPort
	Password string `json:"-"`
	Recovery string `json:"-"`
	Access   string `json:"-"`
	Secret   string `json:"-"`
	Token    string `json:"-"`
}

func (Repository) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, "[redacted]")
}

func (r Repository) environment() []string {
	return []string{
		"RESTIC_PROGRESS_FPS=0.0001",
		"TMPDIR=/staging", "HTTPS_PROXY=http://" + r.Proxy.String(), "RESTIC_REPOSITORY=s3:" + r.Location,
		"AWS_DEFAULT_REGION=" + r.Region, "AWS_ACCESS_KEY_ID=" + r.Access, "AWS_SECRET_ACCESS_KEY=" + r.Secret, "AWS_SESSION_TOKEN=" + r.Token,
	}
}

func common(command ...string) []string {
	return append([]string{"--json", "--no-cache", "--password-file", "/proc/self/fd/3", "--cacert", "/ca.pem", "-o", "s3.bucket-lookup=path"}, command...)
}

func arguments(profile Profile, id string) []string {
	args := common()
	switch {
	case profile == Backup && fullID.MatchString(id):
		return append(args, "snapshots", "--no-lock", id)
	case profile == Backup && id == "":
		return append(args, "backup", "--one-file-system", "--", "/source")
	case profile == Check && id == "":
		return append(args, "check", "--no-lock", "--read-data")
	}
	return nil
}

func verified(binary *os.File) bool {
	info, err := binary.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 128<<20 {
		return false
	}
	hash := sha256.New()
	_, err = io.Copy(hash, binary)
	return err == nil && hex.EncodeToString(hash.Sum(nil)) == Digest
}

type bounded struct {
	buffer bytes.Buffer
	cancel context.CancelFunc
}

func (b *bounded) Write(p []byte) (int, error) {
	if b.buffer.Len()+len(p) > 4<<20 {
		b.cancel()
		return 0, errors.New("output limit")
	}
	return b.buffer.Write(p)
}

func capture(cmd *exec.Cmd, cancel context.CancelFunc) ([]byte, error) {
	out := bounded{cancel: cancel}
	cmd.Stdout = &out
	cmd.WaitDelay = time.Second
	err := cmd.Run()
	return out.buffer.Bytes(), err
}

func piped(text string) (*os.File, error) {
	read, write, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	_, err = io.WriteString(write, text)
	if err = errors.Join(err, write.Close()); err != nil {
		_ = read.Close()
		return nil, err
	}
	return read, nil
}

func execute(ctx context.Context, r Repository, args []string) (int, []byte, Code) {
	binary, err := os.Open(Binary)
	if err != nil {
		return 0, nil, BadChecksum
	}
	defer binary.Close()
	if !verified(binary) {
		return 0, nil, BadChecksum
	}
	password, err := piped(r.Password)
	if err != nil {
		return 0, nil, Failed
	}
	defer password.Close()
	recovery, err := piped(r.Recovery)
	if err != nil {
		return 0, nil, Failed
	}
	defer recovery.Close()
	run, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(run, "/proc/self/fd/4")
	cmd.Args = append([]string{Binary}, args...)
	cmd.ExtraFiles = []*os.File{password, binary, recovery}
	cmd.Env = r.environment()
	cmd.Dir = "/staging"
	out, err := capture(cmd, cancel)
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return 0, nil, TimedOut
	case ctx.Err() != nil:
		return 0, nil, Canceled
	case run.Err() != nil:
		return 0, nil, BadOutput
	case err != nil && (cmd.ProcessState == nil || cmd.ProcessState.Success()):
		return 0, nil, Failed
	}
	return cmd.ProcessState.ExitCode(), out, Complete
}

func (e Engine) Run(ctx context.Context, profile Profile, r Repository) Result {
	if code := e.Ready(profile); code != Complete {
		return Result{Code: code}
	}
	location, err := url.Parse(r.Location)
	if err != nil || location.Scheme != "https" || location.Hostname() == "" || location.User != nil ||
		!r.Proxy.Addr().IsLoopback() || r.Proxy.Port() == 0 ||
		len(r.Password) == 0 || len(r.Password) > 4096 || r.Access == "" || r.Secret == "" ||
		(profile == Create) != (r.Recovery != "") || len(r.Recovery) > 4096 || r.Recovery == r.Password {
		return Result{Code: Invalid}
	}
	ctx, cancel := context.WithTimeout(ctx, Limit)
	defer cancel()
	if profile == Create {
		return create(ctx, r)
	}
	exit, out, code := execute(ctx, r, arguments(profile, ""))
	if code != Complete {
		return Result{Code: code}
	}
	answer := result(profile, exit, out)
	if answer.Snapshot != "" {
		exit, out, code = execute(ctx, r, arguments(profile, answer.Snapshot))
		if code != Complete {
			return Result{Code: code}
		}
		if exit != 0 || !found(out, answer.Snapshot) {
			return Result{Code: Failed}
		}
	}
	return answer
}
