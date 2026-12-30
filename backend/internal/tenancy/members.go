package tenancy

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
)

type Member struct {
	UserID        string     `json:"user_id"`
	Email         string     `json:"email"`
	Name          string     `json:"name"`
	Role          RoleRef    `json:"role"`
	JoinedAt      time.Time  `json:"joined_at"`
	TwoStep       bool       `json:"two_step"`
	LastActiveAt  *time.Time `json:"last_active_at"`
	Administrator bool       `json:"administrator"`
	permissions   authz.Set
}

const selectMembers = `
	SELECT u.id::text, u.email, u.name, r.id::text, r.key, r.name, m.created_at, uses_two_step(u.id),
		(SELECT max(s.last_seen_at) FROM sessions s WHERE s.user_id = u.id), r.permissions
	FROM memberships m JOIN users u ON u.id = m.user_id JOIN roles r ON r.id = m.role_id WHERE m.organization_id = $1 `

func scanMember(row pgx.CollectableRow) (Member, error) {
	var m Member
	err := row.Scan(&m.UserID, &m.Email, &m.Name, &m.Role.ID, &m.Role.Key, &m.Role.Name, &m.JoinedAt, &m.TwoStep, &m.LastActiveAt, &m.permissions)
	m.Administrator = len(m.permissions.Intersect(authz.Administrator)) > 0
	return m, err
}

func (s *Service) Members(ctx context.Context, grant authz.Grant, page paging.Page) (paging.List[Member], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Member]{}, err
	}
	rows, err := s.pool.Query(ctx, selectMembers+`
		AND ($2::timestamptz IS NULL OR (m.created_at, m.user_id) > ($2, $3::uuid)) ORDER BY m.created_at, m.user_id LIMIT $4`,
		grant.OrgID, at, id, page.Limit+1)
	if err != nil {
		return paging.List[Member]{}, fault.Wrap("list members", err)
	}
	members, err := pgx.CollectRows(rows, scanMember)
	if err != nil {
		return paging.List[Member]{}, fault.Wrap("read members", err)
	}
	return paging.Cut(members, page.Limit, func(m Member) paging.TimeCursor { return paging.TimeCursor{At: m.JoinedAt, ID: m.UserID} }), nil
}

func FindMember(ctx context.Context, tx pgx.Tx, orgID, userID string) (Member, error) {
	if !validate.UUID(userID) {
		return Member{}, problem.NotFound("member")
	}
	rows, err := tx.Query(ctx, selectMembers+`AND m.user_id = $2`, orgID, userID)
	return database.One(rows, err, scanMember, "member")
}

func (s *Service) SetMemberRole(ctx context.Context, grant authz.Grant, userID, roleID string) (member Member, err error) {
	err = Administer(ctx, s.pool, grant, authz.MemberManage, func(tx pgx.Tx, grant authz.Grant) error {
		before, err := FindMember(ctx, tx, grant.OrgID, userID)
		if err != nil {
			return err
		}
		if err := grant.RequireAll(before.permissions); err != nil {
			return err
		}
		role, err := RoleToGive(ctx, tx, grant, roleID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE memberships SET role_id = $3 WHERE organization_id = $1 AND user_id = $2`, grant.OrgID, userID, role.ID); err != nil {
			return fault.Wrap("change the role of a member", err)
		}
		if member, err = FindMember(ctx, tx, grant.OrgID, userID); err != nil {
			return err
		}
		return Record(ctx, tx, grant, "member.update", "member", member.UserID, member.Name, map[string]any{"from": before.Role, "to": member.Role})
	})
	return member, err
}

func (s *Service) RemoveMember(ctx context.Context, grant authz.Grant, userID string) error {
	return Administer(ctx, s.pool, grant, authz.MemberManage, func(tx pgx.Tx, grant authz.Grant) error {
		member, err := FindMember(ctx, tx, grant.OrgID, userID)
		if err != nil {
			return err
		}
		if err := grant.RequireAll(member.permissions); err != nil {
			return err
		}
		if err := grant.RequireAccessOf(ctx, tx, authz.Holder{UserID: member.UserID}); err != nil {
			return err
		}
		return endMembership(ctx, tx, grant, member, "member.remove")
	})
}

func (s *Service) Leave(ctx context.Context, grant authz.Grant) error {
	return Administer(ctx, s.pool, grant, authz.OrgRead, func(tx pgx.Tx, grant authz.Grant) error {
		member, err := FindMember(ctx, tx, grant.OrgID, grant.UserID)
		if err != nil {
			return err
		}
		return endMembership(ctx, tx, grant, member, "member.leave")
	})
}

func endMembership(ctx context.Context, tx pgx.Tx, grant authz.Grant, member Member, action string) error {
	if _, err := tx.Exec(ctx, `UPDATE api_keys SET revoked_at = now() WHERE organization_id = $1 AND user_id = $2 AND revoked_at IS NULL`,
		grant.OrgID, member.UserID); err != nil {
		return fault.Wrap("revoke the keys of a member", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM memberships WHERE organization_id = $1 AND user_id = $2`, grant.OrgID, member.UserID); err != nil {
		return fault.Wrap("end a membership", err)
	}
	return Record(ctx, tx, grant, action, "member", member.UserID, member.Name, map[string]any{"role": member.Role})
}
