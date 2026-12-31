package channel

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/agents/authority"
	"github.com/LunarLabsLLC/Ark/backend/internal/agents/gate"
	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/ratelimit"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

const (
	notices       = "ark_agents"
	oldestRequest = 10 * time.Second
	betweenTries  = time.Second

	refusalsPerSecond = 1.0 / 60
	refusalBurst      = 10

	Waiting = "waiting"
	Active  = "active"
	Stopped = "stopped"
	Revoked = "revoked"
)

type Service struct {
	pool      *pgxpool.Pool
	gate      gate.Gate
	authority *authority.Authority
	hub       *hub
	refusals  *ratelimit.Limiter
	log       *slog.Logger
}

func New(pool *pgxpool.Pool, open gate.Gate, signer *authority.Authority, log *slog.Logger) *Service {
	return &Service{pool: pool, gate: open, authority: signer, hub: newHub(), refusals: ratelimit.New(refusalsPerSecond, refusalBurst), log: log}
}

func (s *Service) Check() error { return s.gate.Check() }

func (s *Service) Listen(ctx context.Context) error {
	defer close(s.hub.closing)
	for ctx.Err() == nil {
		if err := s.hear(ctx); err != nil && ctx.Err() == nil {
			s.log.WarnContext(ctx, "waiting agents are not told about orders", "cause", fault.Describe(err))
		}
		select {
		case <-ctx.Done():
		case <-time.After(betweenTries):
		}
	}
	return nil
}

func (s *Service) hear(ctx context.Context) error {
	conn, err := pgx.ConnectConfig(ctx, s.pool.Config().ConnConfig)
	if err != nil {
		return fault.Wrap("connect to the database", err)
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	if _, err := conn.Exec(ctx, `LISTEN `+notices); err != nil {
		return fault.Wrap("listen for orders", err)
	}
	s.hub.wakeAll()
	for {
		notice, err := conn.WaitForNotification(ctx)
		if err != nil {
			return fault.Wrap("wait for orders", err)
		}
		s.hub.wake(notice.Payload)
	}
}

func Wake(ctx context.Context, tx pgx.Tx, agent string) error {
	_, err := tx.Exec(ctx, `SELECT pg_notify($1, $2)`, notices, agent)
	return fault.Wrap("tell the waiting agent", err)
}

func CancelOrders(ctx context.Context, tx pgx.Tx, agent string) error {
	return endOrders(ctx, tx, "cancelled", `agent_id = $2`, agent)
}

func Sweep(ctx context.Context, pool *pgxpool.Pool) error {
	return database.InTx(ctx, pool, func(tx pgx.Tx) error {
		return endOrders(ctx, tx, "expired", `confirmed_at IS NULL AND expires_at < clock_timestamp()`)
	})
}

var results = map[string]string{agentapi.InventoryScan: "agent.scan_result"}

func endOrders(ctx context.Context, tx pgx.Tx, outcome, which string, args ...any) error {
	rows, err := tx.Query(ctx, `
		WITH ended AS (UPDATE agent_orders SET outcome = $1, ended_at = clock_timestamp() WHERE outcome IS NULL AND `+which+` RETURNING agent_id, number, kind, ordered_by)
		SELECT a.id::text, a.name, a.organization_id::text, a.project_id::text, u.id::text, u.name, e.number, e.kind
		FROM ended e JOIN agents a ON a.id = e.agent_id JOIN users u ON u.id = e.ordered_by`, slices.Insert(args, 0, any(outcome))...)
	if err != nil {
		return fault.Wrap("end the open orders", err)
	}
	type order struct {
		ID, Name, OrgID, ProjectID, PersonID, Person string
		Number                                       int64
		Kind                                         string
	}
	ended, err := pgx.CollectRows(rows, pgx.RowToStructByPos[order])
	if err != nil {
		return fault.Wrap("read the orders that ended", err)
	}
	for _, o := range ended {
		told := entry(authz.Machine{ID: o.ID, Name: o.Name, OrgID: o.OrgID, ProjectID: o.ProjectID}, results[o.Kind], map[string]any{"order": o.Number})
		told.Refused, told.Actor = outcome, &audit.Actor{Type: "user", ID: &o.PersonID, Name: o.Person}
		if err := audit.Record(ctx, tx, told); err != nil {
			return err
		}
	}
	return nil
}

func unknownMachine() error {
	return problem.New(http.StatusUnauthorized, "unknown_machine", "Ark does not know this key. Enroll the machine with a new token.")
}

func expiredCertificate() error {
	return problem.New(http.StatusUnauthorized, "certificate_expired", "The certificate of this machine has ended. Enroll the machine with a new token.")
}

func notConfirmed() error {
	return problem.Forbidden("not_confirmed", "Nobody has confirmed the fingerprint of this machine yet.")
}

func stoppedMachine() error {
	return problem.Forbidden("machine_stopped", "Two holders have used the identity of this machine. Ark has stopped it until a person has decided.")
}

func revokedMachine() error {
	return problem.Forbidden("machine_revoked", "This machine was revoked.")
}

type held struct {
	authz.Machine
	current    []byte
	previous   []byte
	lastOrder  int64
	lastReport int64
}

func lock(ctx context.Context, tx pgx.Tx, id string, key [32]byte) (h held, err error) {
	var state string
	var known []byte
	err = tx.QueryRow(ctx, `
		SELECT id::text, name, organization_id::text, project_id::text, state, key_sha256, connection_sha256, previous_connection_sha256, last_order, last_report
		FROM agents WHERE id = $1 FOR UPDATE`, id).Scan(&h.ID, &h.Name, &h.OrgID, &h.ProjectID, &state, &known, &h.current, &h.previous, &h.lastOrder, &h.lastReport)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !bytes.Equal(known, key[:]) {
		return h, unknownMachine()
	}
	if err != nil {
		return h, fault.Wrap("read the machine", err)
	}
	h.Key, h.Confirmed = key, state == Active
	switch state {
	case Revoked:
		return h, revokedMachine()
	case Stopped:
		return h, stoppedMachine()
	}
	return h, nil
}

func lockConfirmed(ctx context.Context, tx pgx.Tx, m authz.Machine) (held, error) {
	h, err := lock(ctx, tx, m.ID, m.Key)
	if err == nil && !h.Confirmed {
		err = notConfirmed()
	}
	return h, err
}

var connectionValue = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

func (s *Service) Authenticate(ctx context.Context, state *tls.ConnectionState, shown string, moves bool) (m authz.Machine, err error) {
	holder, proven := s.authority.Holder(state)
	if !proven || !validate.UUID(holder.Agent) {
		return m, unknownMachine()
	}
	if holder.Expired {
		return m, expiredCertificate()
	}
	last, next, _ := strings.Cut(shown, ".")
	ctx, cancel := context.WithTimeout(ctx, oldestRequest)
	defer cancel()
	var refused error
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		h, err := lock(ctx, tx, holder.Agent, holder.Key)
		if err != nil {
			return err
		}
		m, refused = h.Machine, nil
		from, to := token.Hash(last), token.Hash(next)
		first := bytes.Equal(from, h.current)
		repeated := bytes.Equal(to, h.current) && bytes.Equal(from, h.previous)
		if !connectionValue.MatchString(last) || !connectionValue.MatchString(next) || !first && !repeated {
			refused = stoppedMachine()
			return s.stop(ctx, tx, h.Machine)
		}
		if moves && first {
			h.current, h.previous = to, from
		}
		_, err = tx.Exec(ctx, `UPDATE agents SET last_seen_at = clock_timestamp(), connection_sha256 = $2, previous_connection_sha256 = $3 WHERE id = $1`, h.ID, h.current, h.previous)
		return fault.Wrap("store the connection value", err)
	})
	return m, errors.Join(err, refused)
}

func (s *Service) stop(ctx context.Context, tx pgx.Tx, m authz.Machine) error {
	if _, err := tx.Exec(ctx, `UPDATE agents SET state = 'stopped' WHERE id = $1`, m.ID); err != nil {
		return fault.Wrap("stop the machine", err)
	}
	return errors.Join(CancelOrders(ctx, tx, m.ID), Wake(ctx, tx, m.ID), audit.Record(ctx, tx, entry(m, "agent.stop", map[string]any{"cause": "two_holders"})))
}

func entry(m authz.Machine, action string, details map[string]any) audit.Entry {
	return audit.Entry{
		Action: action, OrgID: m.OrgID, ProjectID: m.ProjectID, Actor: &audit.Actor{Type: "agent", ID: &m.ID, Name: m.Name},
		Target: audit.Target{Type: "agent", ID: &m.ID, Name: m.Name}, Details: details,
	}
}
