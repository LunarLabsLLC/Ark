package tenancy

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
)

const (
	invitationLifetime = 7 * 24 * time.Hour
	maxInvitations     = 200
	maxMembers         = 1000
)

type Invitation struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      RoleRef   `json:"role"`
	InvitedBy string    `json:"invited_by"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

const selectInvitations = `
	SELECT i.id::text, i.email, r.id::text, r.key, r.name, u.name, i.created_at, i.expires_at
	FROM invitations i JOIN roles r ON r.id = i.role_id JOIN users u ON u.id = i.invited_by WHERE i.organization_id = $1 `

func scanInvitation(row pgx.CollectableRow) (Invitation, error) {
	var i Invitation
	return i, row.Scan(&i.ID, &i.Email, &i.Role.ID, &i.Role.Key, &i.Role.Name, &i.InvitedBy, &i.CreatedAt, &i.ExpiresAt)
}

func (s *Service) Invitations(ctx context.Context, grant authz.Grant, page paging.Page) (paging.List[Invitation], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Invitation]{}, err
	}
	rows, err := s.pool.Query(ctx, selectInvitations+`
		AND i.expires_at > now() AND ($2::timestamptz IS NULL OR (i.created_at, i.id) > ($2, $3::uuid)) ORDER BY i.created_at, i.id LIMIT $4`,
		grant.OrgID, at, id, page.Limit+1)
	if err != nil {
		return paging.List[Invitation]{}, fault.Wrap("list invitations", err)
	}
	found, err := pgx.CollectRows(rows, scanInvitation)
	if err != nil {
		return paging.List[Invitation]{}, fault.Wrap("read invitations", err)
	}
	return paging.Cut(found, page.Limit, func(i Invitation) paging.TimeCursor { return paging.TimeCursor{At: i.CreatedAt, ID: i.ID} }), nil
}

func (s *Service) Invite(ctx context.Context, grant authz.Grant, email, roleID string) (invitation Invitation, held secret.Secret, err error) {
	var fields validate.Fields
	email = fields.Email("email", email)
	if err := fields.Err(); err != nil {
		return Invitation{}, secret.Secret{}, err
	}
	held = secret.New(token.New())
	err = Administer(ctx, s.pool, grant, authz.MemberManage, func(tx pgx.Tx, grant authz.Grant) error {
		role, err := RoleToGive(ctx, tx, grant, roleID)
		if err != nil {
			return err
		}
		var member bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM memberships m JOIN users u ON u.id = m.user_id WHERE m.organization_id = $1 AND u.email = $2)`,
			grant.OrgID, email).Scan(&member); err != nil {
			return fault.Wrap("look for the member", err)
		}
		if member {
			return alreadyMember()
		}
		if _, err := tx.Exec(ctx, `DELETE FROM invitations WHERE organization_id = $1 AND (email = $2 OR expires_at <= now())`, grant.OrgID, email); err != nil {
			return fault.Wrap("end earlier invitations", err)
		}
		if err := RequireRoom(ctx, tx, maxInvitations, "open invitations in an organization", `invitations WHERE organization_id = $1`, grant.OrgID); err != nil {
			return err
		}
		var id string
		if err := tx.QueryRow(ctx, `
			INSERT INTO invitations (organization_id, email, role_id, token_hash, invited_by, expires_at) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id::text`,
			grant.OrgID, email, role.ID, token.Hash(held.Reveal()), grant.UserID, time.Now().Add(invitationLifetime)).Scan(&id); err != nil {
			return fault.Wrap("create the invitation", err)
		}
		rows, err := tx.Query(ctx, selectInvitations+`AND i.id = $2`, grant.OrgID, id)
		if invitation, err = database.One(rows, err, scanInvitation, "invitation"); err != nil {
			return err
		}
		return Record(ctx, tx, grant, "invitation.create", "invitation", id, email, map[string]any{"role": invitation.Role})
	})
	if err != nil {
		return Invitation{}, secret.Secret{}, err
	}
	return invitation, held, nil
}

func (s *Service) RevokeInvitation(ctx context.Context, grant authz.Grant, invitationID string) error {
	if !validate.UUID(invitationID) {
		return problem.NotFound("invitation")
	}
	return Administer(ctx, s.pool, grant, authz.MemberManage, func(tx pgx.Tx, grant authz.Grant) error {
		var email string
		err := tx.QueryRow(ctx, `DELETE FROM invitations WHERE organization_id = $1 AND id = $2 RETURNING email`, grant.OrgID, invitationID).Scan(&email)
		if errors.Is(err, pgx.ErrNoRows) {
			return problem.NotFound("invitation")
		}
		if err != nil {
			return fault.Wrap("revoke the invitation", err)
		}
		return Record(ctx, tx, grant, "invitation.revoke", "invitation", invitationID, email, nil)
	})
}

type Offer struct {
	OrganizationName string    `json:"organization_name"`
	Email            string    `json:"email"`
	RoleName         string    `json:"role_name"`
	ExpiresAt        time.Time `json:"expires_at"`
	id, orgID        string
	role             RoleRef
}

func FindOffer(ctx context.Context, db database.Querier, secretHash []byte) (Offer, error) {
	var o Offer
	err := db.QueryRow(ctx, `
		SELECT i.id::text, o.id::text, o.name, i.email, r.id::text, r.key, r.name, i.expires_at
		FROM invitations i
		JOIN organizations o ON o.id = i.organization_id
		JOIN roles r ON r.id = i.role_id
		JOIN memberships m ON m.organization_id = i.organization_id AND m.user_id = i.invited_by
		JOIN roles inviter ON inviter.id = m.role_id
		WHERE i.token_hash = $1 AND i.expires_at > clock_timestamp() AND $2 = ANY (inviter.permissions) AND inviter.permissions @> r.permissions`,
		secretHash, authz.MemberManage).Scan(&o.id, &o.orgID, &o.OrganizationName, &o.Email, &o.role.ID, &o.role.Key, &o.role.Name, &o.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, invitationInvalid()
	}
	o.RoleName = o.role.Name
	return o, fault.Wrap("find the invitation", err)
}

func (s *Service) Accept(ctx context.Context, principal authz.Principal, secretHash []byte) error {
	return database.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var email string
		if err := tx.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, principal.UserID).Scan(&email); err != nil {
			return fault.Wrap("read the account", err)
		}
		return Join(ctx, tx, secretHash, principal, email)
	})
}

func Join(ctx context.Context, tx pgx.Tx, secretHash []byte, principal authz.Principal, email string) error {
	offer, err := FindOffer(ctx, tx, secretHash)
	if err != nil {
		return err
	}
	if err := LockOrganization(ctx, tx, offer.orgID); err != nil {
		return err
	}
	accept := func() error {
		offer, err := FindOffer(ctx, tx, secretHash)
		if err != nil {
			return err
		}
		if offer.Email != email {
			return problem.Forbidden("invitation_for_another_email", "This invitation is for another email address.")
		}
		if err := RequireRoom(ctx, tx, maxMembers, "members in an organization", `memberships WHERE organization_id = $1`, offer.orgID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM invitations WHERE id = $1`, offer.id); err != nil {
			return fault.Wrap("use the invitation", err)
		}
		added, err := tx.Exec(ctx, `INSERT INTO memberships (organization_id, user_id, role_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			offer.orgID, principal.UserID, offer.role.ID)
		if err != nil {
			return fault.Wrap("join the organization", err)
		}
		if added.RowsAffected() == 0 {
			return alreadyMember()
		}
		if ended, err := database.Passed(ctx, tx, offer.ExpiresAt); err != nil {
			return err
		} else if ended {
			return invitationInvalid()
		}
		return audit.Record(ctx, tx, audit.Entry{
			Action: "member.join", OrgID: offer.orgID, Actor: &audit.Actor{Type: "user", ID: &principal.UserID, Name: principal.UserName},
			Target: audit.Target{Type: "member", ID: &principal.UserID, Name: principal.UserName}, Details: map[string]any{"role": offer.role},
		})
	}
	if principal.IsPerson() {
		return principal.WhileSignedIn(ctx, tx, accept)
	}
	return accept()
}

func invitationInvalid() error {
	return problem.New(http.StatusNotFound, "invitation_invalid", "This invitation has ended, was revoked, or was already used.")
}

func alreadyMember() error {
	return problem.Conflict("already_member", "This person is already a member.")
}
