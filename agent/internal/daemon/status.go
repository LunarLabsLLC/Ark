package daemon

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/LunarLabsLLC/Ark/agent/internal/disk"
	"github.com/LunarLabsLLC/Ark/agent/internal/identity"
	"github.com/LunarLabsLLC/Ark/agent/internal/policy"
	"github.com/LunarLabsLLC/Ark/agent/internal/queue"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

const (
	Connecting  = "connecting"
	Connected   = "connected"
	Unreachable = "unreachable"
	Unconfirmed = "waits for its confirmation in Ark"
	Revoked     = "revoked"
	Stopped     = "stopped, because two holders have used its identity"
	Replaced    = "unknown to Ark"
	Expired     = "certificate expired"
	notRunning  = "not running"
)

func platform() string { return runtime.GOOS + "/" + runtime.GOARCH }

type status struct {
	mu    sync.Mutex
	path  string
	ended bool
	State string    `json:"state"`
	Since time.Time `json:"since"`
}

func (s *status) set(state string, last bool) (changed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended {
		return false
	}
	s.ended = last
	if s.State == state {
		return false
	}
	s.State, s.Since = state, time.Now().UTC().Truncate(time.Second)
	_ = disk.Write(s.path, s)
	return true
}

func Show(options Options, out io.Writer) error {
	held, err := identity.Load(options.Folder)
	if err != nil {
		return err
	}
	pin, err := held.Fingerprint()
	if err != nil {
		return err
	}
	certificate, err := held.TLS()
	if err != nil {
		return err
	}
	link := &status{State: notRunning}
	if err := disk.Read(options.Status, link); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	waiting, problem, err := queue.Look(options.Folder)
	if err != nil {
		return err
	}
	rules := policy.Read(options.Policy, options.Root)
	room := "yes"
	switch problem {
	case agentapi.QueueFull:
		room = "no, the queue is full; the agent takes no order"
	case agentapi.DiskFull:
		room = "no, the disk is full; the agent takes no order"
	}
	allowed := strings.Join(rules.AllowedOrders, ", ")
	if rules.Problem != "" {
		allowed = "none, " + rules.Problem
	} else if allowed == "" {
		allowed = "none"
	}
	_, err = fmt.Fprintf(out, "Ark:              %s\nMachine:          %s\nFingerprint:      %s\nState:            %s\nCertificate:      until %s\nReports waiting:  %d\nRoom for reports: %s\nAllowed orders:   %s\n",
		held.Address, held.Agent, pin, link.State, certificate.Leaf.NotAfter.Format(time.RFC3339), waiting, room, allowed)
	return err
}

func AnswerIsolation(code string) error {
	conn := os.NewFile(0, "connection")
	_, err := io.WriteString(conn, code)
	return errors.Join(err, conn.Close())
}
