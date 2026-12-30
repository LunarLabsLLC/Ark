package endings

import (
	"context"
	"net/netip"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
)

const (
	SignIn  = "session.start"
	Connect = "account.provider_connect"

	Connected = "connected"
	Refused   = "refused"

	Live = `least(sign_in_attempts.expires_at, (SELECT s.expires_at FROM sessions s WHERE s.id = sign_in_attempts.session_id)) > clock_timestamp()`
)

type unfinished struct {
	stage        string
	connecting   bool
	userID       *string
	userName     string
	providerID   *string
	providerName string
	requestID    string
	ip           *netip.Addr
	live         bool
}

func (a unfinished) record(ctx context.Context, tx pgx.Tx, reason string) error {
	entry := audit.Entry{Action: SignIn, Refused: reason, Target: audit.Target{Type: "account", ID: a.userID, Name: a.userName}, Details: map[string]any{"step": a.stage}}
	if a.connecting {
		entry.Action = Connect
	}
	if a.userID == nil && a.providerID != nil {
		entry.Target = audit.Target{Type: "sign_in_provider", ID: a.providerID, Name: a.providerName}
	}
	if !a.live {
		entry.Refused = "expired"
		began := reqctx.Info{RequestID: a.requestID}
		if a.ip != nil {
			began.ClientIP = *a.ip
		}
		ctx = authz.WithPrincipal(reqctx.With(ctx, began), authz.Principal{})
	}
	return audit.Record(ctx, tx, entry)
}

func Attempts(ctx context.Context, tx pgx.Tx, reason, which string, args ...any) error {
	rows, err := tx.Query(ctx, `
		WITH ended AS (DELETE FROM sign_in_attempts WHERE `+which+` RETURNING stage, connecting, user_id, provider_id, request_id, ip, `+Live+` AS live)
		SELECT e.stage, e.connecting, e.user_id::text, coalesce(u.name, ''), e.provider_id::text, coalesce(p.name, ''), e.request_id, e.ip, e.live
		FROM ended e LEFT JOIN users u ON u.id = e.user_id LEFT JOIN identity_providers p ON p.id = e.provider_id
		WHERE e.stage NOT IN ('`+Connected+`', '`+Refused+`')`, args...)
	if err != nil {
		return fault.Wrap("end sign-in attempts", err)
	}
	ended, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (a unfinished, err error) {
		return a, row.Scan(&a.stage, &a.connecting, &a.userID, &a.userName, &a.providerID, &a.providerName, &a.requestID, &a.ip, &a.live)
	})
	if err != nil {
		return fault.Wrap("read the ended sign-in attempts", err)
	}
	for _, a := range ended {
		if a.live && reason == "" {
			continue
		}
		if err := a.record(ctx, tx, reason); err != nil {
			return err
		}
	}
	return nil
}

func Sessions(ctx context.Context, tx pgx.Tx, which string, args ...any) (ended int64, err error) {
	rows, err := tx.Query(ctx, `SELECT id::text FROM sessions WHERE `+which+` ORDER BY id FOR UPDATE`, args...)
	if err != nil {
		return 0, fault.Wrap("lock the sessions", err)
	}
	held, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fault.Wrap("lock the sessions", err)
	}
	if err := Attempts(ctx, tx, "", `session_id = ANY ($1::uuid[])`, held); err != nil {
		return 0, err
	}
	deleted, err := tx.Exec(ctx, `DELETE FROM sessions WHERE id = ANY ($1::uuid[])`, held)
	return deleted.RowsAffected(), fault.Wrap("end sessions", err)
}
