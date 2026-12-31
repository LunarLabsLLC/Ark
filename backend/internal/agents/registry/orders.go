package registry

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LunarLabsLLC/Ark/backend/internal/agents/channel"
	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

type Order struct {
	Number      int64      `json:"number"`
	Kind        string     `json:"kind"`
	OrderedBy   string     `json:"ordered_by"`
	CreatedAt   time.Time  `json:"created_at"`
	ExpiresAt   time.Time  `json:"expires_at"`
	ConfirmedAt *time.Time `json:"confirmed_at"`
	Outcome     *string    `json:"outcome"`
	Reason      *string    `json:"reason"`
	EndedAt     *time.Time `json:"ended_at"`
}

const selectOrders = `
	SELECT o.number, o.kind, u.name, o.created_at, o.expires_at, o.confirmed_at, o.outcome, o.reason, o.ended_at
	FROM agent_orders o JOIN users u ON u.id = o.ordered_by WHERE o.agent_id = $1 `

func (s *Service) Orders(ctx context.Context, grant authz.Grant, id string, page paging.Page) (paging.List[Order], error) {
	var before pgtype.Int8
	if page.Cursor != "" {
		if err := paging.Decode(page.Cursor, &before.Int64); err != nil {
			return paging.List[Order]{}, err
		}
		before.Valid = true
	}
	if _, err := s.Find(ctx, grant, id); err != nil {
		return paging.List[Order]{}, err
	}
	rows, err := s.pool.Query(ctx, selectOrders+`AND ($2::bigint IS NULL OR o.number < $2) ORDER BY o.number DESC LIMIT $3`, id, before, page.Limit+1)
	if err != nil {
		return paging.List[Order]{}, fault.Wrap("list the orders", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Order])
	if err != nil {
		return paging.List[Order]{}, fault.Wrap("read the orders", err)
	}
	return paging.Cut(found, page.Limit, func(o Order) int64 { return o.Number }), nil
}

func (s *Service) Scan(ctx context.Context, grant authz.Grant, id string) (ordered Order, err error) {
	if err := s.check(agentapi.InventoryScan); err != nil {
		return Order{}, err
	}
	_, err = s.change(ctx, grant, id, func(tx pgx.Tx, grant authz.Grant, about Detail) error {
		if about.State != channel.Active {
			return problem.Conflict("not_confirmed", "Only a machine whose fingerprint was confirmed gets orders.")
		}
		var number int64
		if err := tx.QueryRow(ctx, `UPDATE agents SET last_order = last_order + 1 WHERE id = $1 RETURNING last_order`, id).Scan(&number); err != nil {
			return fault.Wrap("number the order", err)
		}
		_, err := tx.Exec(ctx, `INSERT INTO agent_orders (agent_id, organization_id, number, kind, ordered_by) VALUES ($1, $2, $3, $4, $5)`,
			id, grant.OrgID, number, agentapi.InventoryScan, grant.UserID)
		if constraint, _ := database.UniqueViolation(err); constraint == "agent_orders_one_scan" {
			return problem.Conflict("scan_running", "This machine has a scan that has not ended.")
		}
		if err != nil {
			return fault.Wrap("store the order", err)
		}
		rows, err := tx.Query(ctx, selectOrders+`AND o.number = $2`, id, number)
		if ordered, err = database.One(rows, err, pgx.RowToStructByPos[Order], "order"); err != nil {
			return err
		}
		_, err = audit.Intend(ctx, tx, audit.Entry{
			Action: "agent.scan", OrgID: grant.OrgID, ProjectID: grant.ProjectID, Target: audit.Target{Type: "agent", ID: &id, Name: about.Name}, Details: map[string]any{"order": number},
		})
		return errors.Join(channel.Wake(ctx, tx, id), err)
	})
	if err != nil {
		return Order{}, err
	}
	return ordered, nil
}
