package channel

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/agents/authority"
	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

const enrolled = "agent.enroll"

func refusedToken() error {
	return problem.Forbidden("token_refused", "This token is not valid for this machine. It works once and for one hour. Make a new one in Ark.")
}

type offer struct {
	id     string
	m      authz.Machine
	key    []byte
	last   agentapi.Enrolled
	reason string
}

func findOffer(ctx context.Context, tx pgx.Tx, hash []byte, agent string) (o offer, err error) {
	err = tx.QueryRow(ctx, `SELECT id::text, agent_id::text FROM agent_enrollments WHERE token_hash = $1`, hash).Scan(&o.id, &o.m.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, refusedToken()
	}
	if err != nil {
		return o, fault.Wrap("look for the token", err)
	}
	if err := tx.QueryRow(ctx, `SELECT name, organization_id::text, project_id::text, key_sha256, last_order, last_report FROM agents WHERE id = $1 FOR UPDATE`, o.m.ID).
		Scan(&o.m.Name, &o.m.OrgID, &o.m.ProjectID, &o.key, &o.last.LastOrder, &o.last.LastReport); err != nil {
		return o, fault.Wrap("read the machine of the token", err)
	}
	err = tx.QueryRow(ctx, `
		SELECT CASE WHEN used_at IS NOT NULL THEN 'token_used' WHEN ended_at IS NOT NULL THEN 'token_ended' WHEN expires_at <= clock_timestamp() THEN 'token_expired'
			WHEN agent_id::text <> $2 THEN 'other_machine' ELSE '' END
		FROM agent_enrollments WHERE id = $1`, o.id, agent).Scan(&o.reason)
	return o, fault.Wrap("read the token", err)
}

func (s *Service) Enroll(ctx context.Context, in agentapi.Enrollment) (done agentapi.Enrolled, err error) {
	var fields validate.Fields
	request, readable := authority.ReadRequest(in.CertificateRequest)
	if !readable {
		fields.Add("certificate_request", "must be a signed request for an Ed25519 key")
	}
	if !connectionValue.MatchString(in.Connection) {
		fields.Add("connection", "must be 32 random bytes as base64url")
	}
	if err := fields.Err(); err != nil {
		return done, err
	}
	var refused error
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		refused = nil
		o, err := findOffer(ctx, tx, token.Hash(in.Token), in.Agent)
		if err != nil {
			return err
		}
		if o.reason != "" {
			refused = refusedToken()
			return s.recordRefusal(ctx, tx, o)
		}
		if bytes.Equal(o.key, request.Key[:]) {
			return problem.InvalidField("certificate_request", "must have a new key")
		}
		return s.accept(ctx, tx, o, request, in.Connection, &done)
	})
	return done, errors.Join(err, refused)
}

func (s *Service) recordRefusal(ctx context.Context, tx pgx.Tx, o offer) error {
	if _, ok := s.refusals.Allow(o.m.ID, time.Now()); !ok {
		return nil
	}
	refusal := entry(o.m, enrolled, nil)
	refusal.Actor, refusal.Refused = &audit.Actor{Type: "unknown"}, o.reason
	return audit.Record(ctx, tx, refusal)
}

func (s *Service) accept(ctx context.Context, tx pgx.Tx, o offer, request authority.Request, connection string, done *agentapi.Enrolled) error {
	certificate, expires, err := s.authority.Sign(o.m.ID, request)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE agents SET state = 'waiting', key_sha256 = $2, certificate_expires_at = $3, connection_sha256 = $4, previous_connection_sha256 = NULL,
			confirmed_by = NULL, confirmed_at = NULL, heartbeat = NULL, last_seen_at = clock_timestamp()
		WHERE id = $1`, o.m.ID, request.Key[:], expires, token.Hash(connection)); err != nil {
		return fault.Wrap("enroll the machine", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE agent_enrollments SET used_at = clock_timestamp() WHERE id = $1`, o.id); err != nil {
		return fault.Wrap("use the token", err)
	}
	*done = o.last
	done.Certificate = certificate
	return errors.Join(CancelOrders(ctx, tx, o.m.ID), Wake(ctx, tx, o.m.ID), audit.Record(ctx, tx, entry(o.m, enrolled, map[string]any{"again": o.key != nil})))
}

func (s *Service) Renew(ctx context.Context, m authz.Machine, in agentapi.Renewal) (done agentapi.Renewed, err error) {
	request, readable := authority.ReadRequest(in.CertificateRequest)
	if !readable || request.Key != m.Key {
		return done, problem.InvalidField("certificate_request", "must be signed with the key that this machine has already")
	}
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := lockConfirmed(ctx, tx, m); err != nil {
			return err
		}
		certificate, expires, err := s.authority.Sign(m.ID, request)
		if err != nil {
			return err
		}
		done.Certificate = certificate
		_, err = tx.Exec(ctx, `UPDATE agents SET certificate_expires_at = $2 WHERE id = $1`, m.ID, expires)
		return fault.Wrap("store the new certificate", err)
	})
	return done, err
}
