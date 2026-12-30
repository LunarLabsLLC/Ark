package access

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
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

type Team struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Members     int       `json:"member_count"`
	CreatedAt   time.Time `json:"created_at"`
}

type TeamMember struct {
	UserID  string    `json:"user_id"`
	Email   string    `json:"email"`
	Name    string    `json:"name"`
	AddedAt time.Time `json:"added_at"`
}

const selectTeams = `
	SELECT t.id::text, t.name, t.description, (SELECT count(*) FROM team_members m WHERE m.team_id = t.id), t.created_at
	FROM teams t WHERE t.organization_id = $1 `

func (s *Service) Teams(ctx context.Context, grant authz.Grant, page paging.Page) (paging.List[Team], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Team]{}, err
	}
	rows, err := s.pool.Query(ctx, selectTeams+`AND ($2::timestamptz IS NULL OR (t.created_at, t.id) > ($2, $3::uuid)) ORDER BY t.created_at, t.id LIMIT $4`,
		grant.OrgID, at, id, page.Limit+1)
	if err != nil {
		return paging.List[Team]{}, fault.Wrap("list teams", err)
	}
	teams, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Team])
	if err != nil {
		return paging.List[Team]{}, fault.Wrap("read teams", err)
	}
	return paging.Cut(teams, page.Limit, func(t Team) paging.TimeCursor { return paging.TimeCursor{At: t.CreatedAt, ID: t.ID} }), nil
}

func findTeam(ctx context.Context, db database.Querier, orgID, teamID string) (Team, error) {
	if !validate.UUID(teamID) {
		return Team{}, problem.NotFound("team")
	}
	rows, err := db.Query(ctx, selectTeams+`AND t.id = $2`, orgID, teamID)
	return database.One(rows, err, pgx.RowToStructByPos[Team], "team")
}

type Label struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (l Label) check() (Label, error) {
	var fields validate.Fields
	l.Name, l.Description = fields.Name("name", l.Name), fields.Description("description", l.Description)
	return l, fields.Err()
}

func (s *Service) CreateTeam(ctx context.Context, grant authz.Grant, label Label) (team Team, err error) {
	if label, err = label.check(); err != nil {
		return Team{}, err
	}
	err = tenancy.Administer(ctx, s.pool, grant, authz.TeamManage, func(tx pgx.Tx, grant authz.Grant) error {
		if err := tenancy.RequireRoom(ctx, tx, maxTeams, "teams in an organization", `teams WHERE organization_id = $1`, grant.OrgID); err != nil {
			return err
		}
		var id string
		err := tx.QueryRow(ctx, `INSERT INTO teams (organization_id, name, description) VALUES ($1, $2, $3) RETURNING id::text`,
			grant.OrgID, label.Name, label.Description).Scan(&id)
		if err != nil {
			return fault.Wrap("create the team", err)
		}
		if team, err = findTeam(ctx, tx, grant.OrgID, id); err != nil {
			return err
		}
		return tenancy.Record(ctx, tx, grant, "team.create", "team", team.ID, team.Name, nil)
	})
	return team, tenancy.NameTaken(err)
}

func (s *Service) UpdateTeam(ctx context.Context, grant authz.Grant, teamID string, label Label) (after Team, err error) {
	if label, err = label.check(); err != nil {
		return Team{}, err
	}
	err = tenancy.Administer(ctx, s.pool, grant, authz.TeamManage, func(tx pgx.Tx, grant authz.Grant) error {
		before, err := findTeam(ctx, tx, grant.OrgID, teamID)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE teams SET name = $2, description = $3 WHERE id = $1`, before.ID, label.Name, label.Description); err != nil {
			return fault.Wrap("change the team", err)
		}
		if after, err = findTeam(ctx, tx, grant.OrgID, before.ID); err != nil {
			return err
		}
		return tenancy.Record(ctx, tx, grant, "team.update", "team", after.ID, after.Name, map[string]any{"from": before.Name})
	})
	return after, tenancy.NameTaken(err)
}

func (s *Service) DeleteTeam(ctx context.Context, grant authz.Grant, teamID string) error {
	return s.changeTeam(ctx, grant, teamID, func(tx pgx.Tx, grant authz.Grant, team Team) error {
		if _, err := tx.Exec(ctx, `DELETE FROM teams WHERE id = $1`, team.ID); err != nil {
			return fault.Wrap("delete the team", err)
		}
		return tenancy.Record(ctx, tx, grant, "team.delete", "team", team.ID, team.Name, map[string]any{"members": team.Members})
	})
}

func (s *Service) changeTeam(ctx context.Context, grant authz.Grant, teamID string, change func(pgx.Tx, authz.Grant, Team) error) error {
	return tenancy.Administer(ctx, s.pool, grant, authz.TeamManage, func(tx pgx.Tx, grant authz.Grant) error {
		team, err := findTeam(ctx, tx, grant.OrgID, teamID)
		if err != nil {
			return err
		}
		if err := grant.RequireAccessOf(ctx, tx, authz.Holder{TeamID: team.ID}); err != nil {
			return err
		}
		return change(tx, grant, team)
	})
}

func (s *Service) TeamMembers(ctx context.Context, grant authz.Grant, teamID string, page paging.Page) (paging.List[TeamMember], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[TeamMember]{}, err
	}
	team, err := findTeam(ctx, s.pool, grant.OrgID, teamID)
	if err != nil {
		return paging.List[TeamMember]{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT u.id::text, u.email, u.name, m.created_at FROM team_members m JOIN users u ON u.id = m.user_id
		WHERE m.organization_id = $1 AND m.team_id = $2 AND ($3::timestamptz IS NULL OR (m.created_at, m.user_id) > ($3, $4::uuid))
		ORDER BY m.created_at, m.user_id LIMIT $5`, grant.OrgID, team.ID, at, id, page.Limit+1)
	if err != nil {
		return paging.List[TeamMember]{}, fault.Wrap("list team members", err)
	}
	members, err := pgx.CollectRows(rows, pgx.RowToStructByPos[TeamMember])
	if err != nil {
		return paging.List[TeamMember]{}, fault.Wrap("read team members", err)
	}
	return paging.Cut(members, page.Limit, func(m TeamMember) paging.TimeCursor { return paging.TimeCursor{At: m.AddedAt, ID: m.UserID} }), nil
}

func (s *Service) AddToTeam(ctx context.Context, grant authz.Grant, teamID, userID string) error {
	return s.changeTeam(ctx, grant, teamID, func(tx pgx.Tx, grant authz.Grant, team Team) error {
		member, err := tenancy.FindMember(ctx, tx, grant.OrgID, userID)
		if err != nil {
			return err
		}
		if err := tenancy.RequireRoom(ctx, tx, maxTeamMembers, "members in a team", `team_members WHERE team_id = $1`, team.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO team_members (team_id, organization_id, user_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			team.ID, grant.OrgID, member.UserID); err != nil {
			return fault.Wrap("add to the team", err)
		}
		return recordTeamMember(ctx, tx, grant, "team.member_add", team, member)
	})
}

func (s *Service) RemoveFromTeam(ctx context.Context, grant authz.Grant, teamID, userID string) error {
	return s.changeTeam(ctx, grant, teamID, func(tx pgx.Tx, grant authz.Grant, team Team) error {
		member, err := tenancy.FindMember(ctx, tx, grant.OrgID, userID)
		if err != nil {
			return err
		}
		removed, err := tx.Exec(ctx, `DELETE FROM team_members WHERE team_id = $1 AND user_id = $2`, team.ID, member.UserID)
		if err != nil {
			return fault.Wrap("remove from the team", err)
		}
		if removed.RowsAffected() == 0 {
			return problem.NotFound("member")
		}
		return recordTeamMember(ctx, tx, grant, "team.member_remove", team, member)
	})
}

func recordTeamMember(ctx context.Context, tx pgx.Tx, grant authz.Grant, action string, team Team, member tenancy.Member) error {
	return tenancy.Record(ctx, tx, grant, action, "team", team.ID, team.Name, map[string]any{"member_id": member.UserID, "member_name": member.Name})
}
