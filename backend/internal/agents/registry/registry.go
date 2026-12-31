package registry

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/agents/channel"
	"github.com/LunarLabsLLC/Ark/backend/internal/agents/gate"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

const maxAgents = 1000

type Agent struct {
	ID                   string              `json:"id"`
	Name                 string              `json:"name"`
	State                string              `json:"state"`
	LastSeenAt           *time.Time          `json:"last_seen_at"`
	Heartbeat            *agentapi.Heartbeat `json:"heartbeat"`
	CertificateExpiresAt *time.Time          `json:"certificate_expires_at"`
	TokenExpiresAt       *time.Time          `json:"token_expires_at"`
	ConfirmedBy          *string             `json:"confirmed_by"`
	ConfirmedAt          *time.Time          `json:"confirmed_at"`
	InventoryAt          *time.Time          `json:"inventory_at"`
	CreatedBy            string              `json:"created_by"`
	CreatedAt            time.Time           `json:"created_at"`
}

type Detail struct {
	Agent
	Inventory *agentapi.Inventory `json:"inventory"`
}

const (
	columns = `a.id::text, a.name, a.state, a.last_seen_at, a.heartbeat, a.certificate_expires_at,
		(SELECT e.expires_at FROM agent_enrollments e WHERE e.agent_id = a.id AND e.used_at IS NULL AND e.ended_at IS NULL AND e.expires_at > now()),
		(SELECT u.name FROM users u WHERE u.id = a.confirmed_by), a.confirmed_at, a.inventory_at, (SELECT u.name FROM users u WHERE u.id = a.created_by), a.created_at`
	ofProject = ` FROM agents a WHERE a.organization_id = $1 AND a.project_id = $2 `
)

type Service struct {
	pool    *pgxpool.Pool
	gate    gate.Gate
	pin     agentapi.Pin
	address string
}

func New(pool *pgxpool.Pool, open gate.Gate, pin agentapi.Pin, address string) *Service {
	return &Service{pool: pool, gate: open, pin: pin, address: address}
}

func (s *Service) check(kinds ...string) error {
	if err := s.gate.Check(kinds...); err != nil {
		return err
	}
	if s.address == "" {
		return problem.Conflict("agents_not_configured", "This Ark has no certificate authority and no address for agents. The operator has to set both.")
	}
	return nil
}

func (s *Service) List(ctx context.Context, grant authz.Grant, page paging.Page) (paging.List[Agent], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Agent]{}, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+columns+ofProject+`
		AND ($3::timestamptz IS NULL OR (a.created_at, a.id) > ($3, $4::uuid)) ORDER BY a.created_at, a.id LIMIT $5`, grant.OrgID, grant.ProjectID, at, id, page.Limit+1)
	if err != nil {
		return paging.List[Agent]{}, fault.Wrap("list the machines", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Agent])
	if err != nil {
		return paging.List[Agent]{}, fault.Wrap("read the machines", err)
	}
	return paging.Cut(found, page.Limit, func(a Agent) paging.TimeCursor { return paging.TimeCursor{At: a.CreatedAt, ID: a.ID} }), nil
}

func (s *Service) Find(ctx context.Context, grant authz.Grant, id string) (Detail, error) {
	return find(ctx, s.pool, grant, id)
}

func find(ctx context.Context, db database.Querier, grant authz.Grant, id string) (Detail, error) {
	if !validate.UUID(id) {
		return Detail{}, problem.NotFound("machine")
	}
	rows, err := db.Query(ctx, `SELECT `+columns+`, a.inventory`+ofProject+`AND a.id = $3`, grant.OrgID, grant.ProjectID, id)
	return database.One(rows, err, pgx.RowToStructByPos[Detail], "machine")
}

func (s *Service) change(ctx context.Context, grant authz.Grant, id string, change func(pgx.Tx, authz.Grant, Detail) error) (after Detail, err error) {
	err = tenancy.Administer(ctx, s.pool, grant, authz.AgentManage, func(tx pgx.Tx, grant authz.Grant) error {
		before, err := lock(ctx, tx, grant, id)
		if err != nil {
			return err
		}
		if err := change(tx, grant, before); err != nil {
			return err
		}
		after, err = find(ctx, tx, grant, id)
		return err
	})
	return after, err
}

func lock(ctx context.Context, tx pgx.Tx, grant authz.Grant, id string) (Detail, error) {
	if _, err := find(ctx, tx, grant, id); err != nil {
		return Detail{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM agents WHERE id = $1 FOR UPDATE`, id); err != nil {
		return Detail{}, fault.Wrap("lock the machine", err)
	}
	before, err := find(ctx, tx, grant, id)
	if err == nil && before.State == channel.Revoked {
		err = problem.Conflict("machine_revoked", "This machine was revoked, and that is final. Add it as a new machine.")
	}
	return before, err
}

func (s *Service) Create(ctx context.Context, grant authz.Grant, name string) (created Detail, err error) {
	var fields validate.Fields
	name = fields.Name("name", name)
	if err := errors.Join(s.check(), fields.Err()); err != nil {
		return Detail{}, err
	}
	err = tenancy.Administer(ctx, s.pool, grant, authz.AgentManage, func(tx pgx.Tx, grant authz.Grant) error {
		if err := tenancy.RequireRoom(ctx, tx, maxAgents, "machines in an organization", `agents WHERE organization_id = $1 AND state <> 'revoked'`, grant.OrgID); err != nil {
			return err
		}
		var id string
		err := tx.QueryRow(ctx, `INSERT INTO agents (organization_id, project_id, name, created_by) VALUES ($1, $2, $3, $4) RETURNING id::text`,
			grant.OrgID, grant.ProjectID, name, grant.UserID).Scan(&id)
		if constraint, _ := database.UniqueViolation(err); constraint == "agents_name_key" {
			return problem.Conflict("name_taken", "This project has a machine with this name.")
		}
		if err != nil {
			return fault.Wrap("add the machine", err)
		}
		if created, err = find(ctx, tx, grant, id); err != nil {
			return err
		}
		return tenancy.Record(ctx, tx, grant, "agent.create", "agent", id, name, nil)
	})
	return created, err
}

type Offer struct {
	Token     string    `json:"token"`
	Address   string    `json:"address"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (s *Service) Offer(ctx context.Context, grant authz.Grant, id string) (offer Offer, err error) {
	if err := s.check(); err != nil {
		return Offer{}, err
	}
	_, err = s.change(ctx, grant, id, func(tx pgx.Tx, grant authz.Grant, about Detail) error {
		secret := token.New()
		text, err := agentapi.Token{Authority: s.pin, Agent: about.ID, Secret: secret}.Text()
		if err != nil {
			return fault.Wrap("write the token", err)
		}
		offer = Offer{Token: text, Address: s.address}
		if err := endOffers(ctx, tx, about.ID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO agent_enrollments (agent_id, organization_id, token_hash, created_by, expires_at) VALUES ($1, $2, $3, $4, now() + interval '1 hour') RETURNING expires_at`,
			about.ID, grant.OrgID, token.Hash(secret), grant.UserID).Scan(&offer.ExpiresAt); err != nil {
			return fault.Wrap("store the token", err)
		}
		return tenancy.Record(ctx, tx, grant, "agent.token", "agent", about.ID, about.Name, map[string]any{"expires_at": offer.ExpiresAt, "state": about.State})
	})
	if err != nil {
		return Offer{}, err
	}
	return offer, nil
}

func endOffers(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `UPDATE agent_enrollments SET ended_at = clock_timestamp() WHERE agent_id = $1 AND used_at IS NULL AND ended_at IS NULL`, id)
	return fault.Wrap("end the earlier tokens", err)
}

func (s *Service) Confirm(ctx context.Context, grant authz.Grant, id, typed string) (Detail, error) {
	if err := s.check(); err != nil {
		return Detail{}, err
	}
	pin, readable := agentapi.ReadPin(typed)
	if !readable {
		return Detail{}, problem.InvalidField("fingerprint", "must be the 64 hexadecimal digits that the machine shows")
	}
	return s.change(ctx, grant, id, func(tx pgx.Tx, grant authz.Grant, about Detail) error {
		if about.State != channel.Waiting {
			return problem.Conflict("not_waiting", "Only a machine that has enrolled and waits can be confirmed.")
		}
		done, err := tx.Exec(ctx, `UPDATE agents SET state = 'active', confirmed_by = $3, confirmed_at = clock_timestamp() WHERE id = $1 AND key_sha256 = $2`, id, pin[:], grant.UserID)
		if err != nil {
			return fault.Wrap("confirm the machine", err)
		}
		if done.RowsAffected() == 0 {
			return problem.FailedProof("fingerprint", "is not the fingerprint of the machine that has enrolled. If you copied it from the machine itself, somebody else has used the token: revoke this machine")
		}
		return errors.Join(channel.Wake(ctx, tx, id), tenancy.Record(ctx, tx, grant, "agent.confirm", "agent", id, about.Name, map[string]any{"fingerprint": pin.String()}))
	})
}

func (s *Service) Revoke(ctx context.Context, grant authz.Grant, id string) (Detail, error) {
	return s.change(ctx, grant, id, func(tx pgx.Tx, grant authz.Grant, about Detail) error {
		if _, err := tx.Exec(ctx, `UPDATE agents SET state = 'revoked' WHERE id = $1`, id); err != nil {
			return fault.Wrap("revoke the machine", err)
		}
		return errors.Join(endOffers(ctx, tx, id), channel.CancelOrders(ctx, tx, id), channel.Wake(ctx, tx, id),
			tenancy.Record(ctx, tx, grant, "agent.revoke", "agent", id, about.Name, map[string]any{"from": about.State}))
	})
}
