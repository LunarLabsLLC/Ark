package access

import "github.com/jackc/pgx/v5/pgxpool"

const (
	maxTeams           = 100
	maxTeamMembers     = 500
	maxServiceAccounts = 100
	maxProjects        = 200
	maxPerProject      = 200
)

type Service struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}
