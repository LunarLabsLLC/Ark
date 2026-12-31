package authz

type Machine struct {
	ID        string
	Name      string
	OrgID     string
	ProjectID string
	Key       [32]byte
	Confirmed bool
}
