package audit

import (
	"cmp"
	"context"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
)

type Actor struct {
	Type string  `json:"type"`
	ID   *string `json:"id"`
	Name string  `json:"name"`
}

type Target struct {
	Type string  `json:"type"`
	ID   *string `json:"id"`
	Name string  `json:"name"`
}

const (
	Failed  = "failed"
	Intent  = "intent"
	Unknown = "unknown"
)

type Entry struct {
	Action    string
	Refused   string
	Outcome   string
	OrgID     string
	ProjectID string
	Actor     *Actor
	Target    Target
	Details   map[string]any
}

type Event struct {
	ID             string         `json:"id"`
	OrganizationID *string        `json:"organization_id"`
	ProjectID      *string        `json:"project_id"`
	Action         string         `json:"action"`
	Result         string         `json:"result"`
	Reason         *string        `json:"reason"`
	Actor          Actor          `json:"actor"`
	SessionID      *string        `json:"session_id"`
	APIKeyID       *string        `json:"api_key_id"`
	Target         Target         `json:"target"`
	Details        map[string]any `json:"details"`
	IP             *string        `json:"ip"`
	RequestID      string         `json:"request_id"`
	CreatedAt      time.Time      `json:"created_at"`
}

func actorOf(p authz.Principal) Actor {
	switch {
	case p.ServiceAccountID != "":
		return Actor{Type: "service_account", ID: &p.ServiceAccountID, Name: p.ServiceAccountName}
	case p.UserID != "":
		return Actor{Type: "user", ID: &p.UserID, Name: p.UserName}
	}
	return Actor{Type: "unknown", Name: ""}
}

func Record(ctx context.Context, db database.Querier, e Entry) error {
	_, err := write(ctx, db, e)
	return err
}

func Intend(ctx context.Context, db database.Querier, e Entry) (id string, err error) {
	e.Outcome = Intent
	return write(ctx, db, e)
}

func write(ctx context.Context, db database.Querier, e Entry) (id string, err error) {
	p, _ := authz.PrincipalFrom(ctx)
	actor, keyID := actorOf(p), ""
	if e.Actor != nil {
		actor = *e.Actor
	}
	if p.APIKey != nil {
		keyID = p.APIKey.ID
	}
	if e.Details == nil {
		e.Details = map[string]any{}
	}
	result := cmp.Or(e.Outcome, "done")
	if e.Refused != "" {
		result = "refused"
	}
	info := reqctx.From(ctx)
	err = db.QueryRow(ctx, `
		INSERT INTO public.audit_events (
			organization_id, project_id, action, result, reason, actor_type, actor_id, actor_name, session_id, api_key_id,
			target_type, target_id, target_name, details, ip, request_id
		) VALUES (nullif($1, '')::uuid, nullif($2, '')::uuid, $3, $4, nullif($5, ''),
			$6, $7, $8, nullif($9, '')::uuid, nullif($10, '')::uuid, $11, $12, $13, $14, $15, $16)
		RETURNING id::text`,
		e.OrgID, e.ProjectID, e.Action, result, e.Refused, actor.Type, actor.ID, actor.Name, p.SessionID, keyID,
		e.Target.Type, e.Target.ID, e.Target.Name, e.Details, info.IP(), info.RequestID).Scan(&id)
	return id, fault.Wrap("record the audit event "+e.Action, err)
}

type Filter struct {
	Action   string
	Result   string
	ActorID  string
	TargetID string
	Since    *time.Time
	Until    *time.Time
}

var FilterNames = []string{"action", "actor", "result", "since", "target", "until"}

var results = []string{"done", "refused", Failed, Intent, Unknown}

func ReadFilter(value func(string) string) (Filter, error) {
	var fields validate.Fields
	f := Filter{Action: value("action"), Result: value("result"), ActorID: value("actor"), TargetID: value("target")}
	for name, id := range map[string]string{"actor": f.ActorID, "target": f.TargetID} {
		if id != "" && !validate.UUID(id) {
			fields.Add(name, "must be an ID")
		}
	}
	if f.Result != "" && !slices.Contains(results, f.Result) {
		fields.Add("result", "must be one of "+strings.Join(results, ", "))
	}
	for name, into := range map[string]**time.Time{"since": &f.Since, "until": &f.Until} {
		if raw := value(name); raw != "" {
			at, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				fields.Add(name, "must be a time such as 2026-12-29T14:02:00Z")
			}
			*into = &at
		}
	}
	return f, fields.Err()
}

func scanEvent(row pgx.CollectableRow) (Event, error) {
	var e Event
	var ip *netip.Addr
	err := row.Scan(&e.ID, &e.OrganizationID, &e.ProjectID, &e.Action, &e.Result, &e.Reason, &e.Actor.Type, &e.Actor.ID, &e.Actor.Name,
		&e.SessionID, &e.APIKeyID, &e.Target.Type, &e.Target.ID, &e.Target.Name, &e.Details, &ip, &e.RequestID, &e.CreatedAt)
	if ip != nil {
		text := ip.String()
		e.IP = &text
	}
	return e, err
}

func List(ctx context.Context, db database.Querier, orgID string, f Filter, page paging.Page) (paging.List[Event], error) {
	at, id, err := page.After()
	if err != nil {
		return paging.List[Event]{}, err
	}
	rows, err := db.Query(ctx, `
		SELECT id::text, organization_id::text, project_id::text, action, result, reason, actor_type, actor_id::text, actor_name, session_id::text,
			api_key_id::text, target_type, target_id::text, target_name, details, ip, request_id, created_at
		FROM public.audit_events
		WHERE ($1 = '' OR organization_id = nullif($1, '')::uuid)
			AND ($2 = '' OR action = $2)
			AND ($3 = '' OR result = $3)
			AND ($4 = '' OR actor_id = nullif($4, '')::uuid)
			AND ($5 = '' OR target_id = nullif($5, '')::uuid)
			AND ($6::timestamptz IS NULL OR created_at >= $6)
			AND ($7::timestamptz IS NULL OR created_at < $7)
			AND ($8::timestamptz IS NULL OR (created_at, id) < ($8, $9::uuid))
		ORDER BY created_at DESC, id DESC
		LIMIT $10`,
		orgID, f.Action, f.Result, f.ActorID, f.TargetID, f.Since, f.Until, at, id, page.Limit+1)
	if err != nil {
		return paging.List[Event]{}, fault.Wrap("list audit events", err)
	}
	events, err := pgx.CollectRows(rows, scanEvent)
	if err != nil {
		return paging.List[Event]{}, fault.Wrap("read audit events", err)
	}
	return paging.Cut(events, page.Limit, func(e Event) paging.TimeCursor {
		return paging.TimeCursor{At: e.CreatedAt, ID: e.ID}
	}), nil
}
