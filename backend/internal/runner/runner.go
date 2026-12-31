package runner

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/config"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/bucket"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

type Job struct {
	Profile  engine.Profile
	Place    bucket.Place
	Region   string
	Key      s3.Key
	KeyFile  string
	Password secret.Secret
	Recovery secret.Secret
}

var profiles = []engine.Profile{engine.Backup, engine.Check, engine.Create}

func valid(profile engine.Profile, place bucket.Place) bool {
	var fields validate.Fields
	address := place.Address
	place.Check(&fields)
	kind := bucket.KindOf(place.Provider)
	return fields.Err() == nil && address == place.Address && (kind == "minio" || kind == "ceph" || profile == engine.Create)
}

func Run(ctx context.Context, job Job, network egress.Network, rules egress.Rules) engine.Result {
	return run(ctx, job, network, rules, egress.ServeProxy)
}

var errProxyStopped = errors.New(string(engine.NoProxy))

type proxy func(context.Context, net.Listener, string, egress.Network, egress.Rules) error

func run(ctx context.Context, job Job, network egress.Network, rules egress.Rules, serve proxy) engine.Result {
	if rules.Internal == nil || !slices.Contains(profiles, job.Profile) || !valid(job.Profile, job.Place) {
		return engine.Result{Code: engine.Invalid}
	}
	if job.Profile != engine.Create {
		var ok bool
		if job.Password, ok = config.SecretFile(job.KeyFile); !ok {
			return engine.Result{Code: engine.MissingKey}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, engine.Limit)
	defer cancel()
	path := "/run/ark-engine-" + string(job.Profile) + ".sock"
	dialer := net.Dialer{Timeout: 10 * time.Second}
	socket, err := dialer.DialContext(ctx, "unix", path)
	if err != nil {
		return engine.Result{Code: engine.NotConnected}
	}
	defer socket.Close()
	conn := socket.(*net.UnixConn)
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	listener, ok := receiveListener(conn)
	if !ok {
		return engine.Result{Code: engine.NoUnit}
	}
	ctx, stopProxy := context.WithCancelCause(ctx)
	defer stopProxy(nil)
	if listener != nil {
		defer listener.Close()
		var childIPC uint64
		hostIPC := ipcNamespace()
		if binary.Read(conn, binary.LittleEndian, &childIPC) != nil || hostIPC == 0 || childIPC == 0 || hostIPC == childIPC {
			return engine.Result{Code: engine.NoIPC}
		}
		authority := strings.TrimPrefix(job.Place.Address, "https://")
		if !strings.Contains(authority, ":") {
			authority += ":443"
		}
		go func() {
			_ = serve(ctx, listener, authority, network, rules)
			stopProxy(errProxyStopped)
			_ = conn.Close()
		}()
		fields := []string{job.Place.Provider, job.Place.Address, job.Place.Bucket, job.Place.Prefix,
			job.Password.Reveal(), job.Key.AccessKeyID.Reveal(), job.Key.SecretAccessKey.Reveal(), job.Key.SessionToken.Reveal(),
			job.Region, job.Recovery.Reveal()}
		for _, field := range fields {
			if strings.ContainsRune(field, 0) || len(field) > 4096 {
				return engine.Result{Code: engine.Invalid}
			}
		}
		if _, err := io.WriteString(conn, strings.Join(fields, "\x00")+"\x00"); err != nil {
			return engine.Result{Code: engine.NoUnit}
		}
	}
	_ = conn.SetDeadline(time.Time{})
	var result engine.Result
	if json.NewDecoder(io.LimitReader(conn, 1024)).Decode(&result) != nil {
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return engine.Result{Code: engine.TimedOut}
		case errors.Is(context.Cause(ctx), errProxyStopped):
			return engine.Result{Code: engine.NoProxy}
		case ctx.Err() != nil:
			return engine.Result{Code: engine.Canceled}
		default:
			return engine.Result{Code: engine.NoUnit}
		}
	}
	if !result.Valid(job.Profile) {
		return engine.Result{Code: engine.BadOutput}
	}
	return result
}

func Serve(ctx context.Context, e engine.Engine, profile engine.Profile) error {
	socket, err := net.FileConn(os.Stdin)
	if err != nil {
		return errors.New(string(engine.NoUnit))
	}
	defer socket.Close()
	conn, ok := socket.(*net.UnixConn)
	if !ok {
		return errors.New(string(engine.NoUnit))
	}
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	if code := e.Ready(profile); code != engine.Complete {
		_, _ = conn.Write([]byte{0})
		return json.NewEncoder(conn).Encode(engine.Result{Code: code})
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return errors.New(string(engine.NoProxy))
	}
	proxy := listener.Addr().(*net.TCPAddr).AddrPort()
	err = sendListener(conn, listener)
	_ = listener.Close()
	if err != nil {
		return errors.New(string(engine.NoProxy))
	}
	var place bucket.Place
	var repository engine.Repository
	input := bufio.NewReaderSize(io.LimitReader(conn, 64<<10), 4097)
	for _, field := range []*string{&place.Provider, &place.Address, &place.Bucket, &place.Prefix,
		&repository.Password, &repository.Access, &repository.Secret, &repository.Token, &repository.Region, &repository.Recovery} {
		raw, err := input.ReadSlice(0)
		if err != nil {
			return json.NewEncoder(conn).Encode(engine.Result{Code: engine.Invalid})
		}
		*field = string(raw[:len(raw)-1])
	}
	if !valid(profile, place) {
		return json.NewEncoder(conn).Encode(engine.Result{Code: engine.Invalid})
	}
	_ = conn.SetDeadline(time.Time{})
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		var b [1]byte
		_, _ = conn.Read(b[:])
		cancel()
	}()
	repository.Location = place.Address + "/" + place.Bucket + "/" + place.Prefix
	repository.Proxy = proxy
	result := e.Run(ctx, profile, repository)
	return json.NewEncoder(conn).Encode(result)
}
