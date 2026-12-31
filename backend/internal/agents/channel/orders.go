package channel

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

const mostOrders = 50

func (s *Service) Orders(ctx context.Context, m authz.Machine, after int64) (agentapi.OrderList, error) {
	if !m.Confirmed {
		return agentapi.OrderList{}, notConfirmed()
	}
	joined := s.hub.join(m.ID)
	defer s.hub.leave(m.ID, joined)
	long := time.NewTimer(agentapi.LongestWait)
	defer long.Stop()
	for {
		found, err := s.open(ctx, m, after)
		if err != nil || len(found.Orders) > 0 {
			return found, err
		}
		select {
		case <-joined.woken:
		case <-joined.ended:
			return found, problem.Conflict("newer_request", "A newer request of this machine waits already.")
		case <-long.C:
			return found, nil
		case <-s.hub.closing:
			return found, nil
		case <-ctx.Done():
			return found, fault.Wrap("wait for an order", ctx.Err())
		}
	}
}

func (s *Service) open(ctx context.Context, m authz.Machine, after int64) (list agentapi.OrderList, err error) {
	err = database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		h, err := lockConfirmed(ctx, tx, m)
		if err != nil {
			return err
		}
		if after > max(h.lastOrder, agentapi.HighestNumber) {
			return problem.InvalidField("after", "is higher than any number that Ark gives")
		}
		if after > h.lastOrder {
			if err := CancelOrders(ctx, tx, m.ID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE agents SET last_order = $2 WHERE id = $1`, m.ID, after); err != nil {
				return fault.Wrap("follow the numbers of the machine", err)
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE agent_orders SET confirmed_at = clock_timestamp() WHERE agent_id = $1 AND number <= $2 AND confirmed_at IS NULL AND outcome IS NULL`, m.ID, after); err != nil {
			return fault.Wrap("confirm the orders", err)
		}
		rows, err := tx.Query(ctx, `
			SELECT number, kind FROM agent_orders
			WHERE agent_id = $1 AND number > $2 AND outcome IS NULL AND (confirmed_at IS NOT NULL OR expires_at > clock_timestamp()) ORDER BY number LIMIT $3`, m.ID, after, mostOrders)
		if err != nil {
			return fault.Wrap("read the orders", err)
		}
		if list.Orders, err = pgx.CollectRows(rows, pgx.RowToStructByPos[agentapi.Order]); err != nil {
			return fault.Wrap("read the orders", err)
		}
		for _, order := range list.Orders {
			if err := s.gate.Check(order.Kind); err != nil {
				return err
			}
		}
		return nil
	})
	return list, err
}
