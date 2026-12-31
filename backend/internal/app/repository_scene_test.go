package app_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/LunarLabsLLC/Ark/backend/internal/app"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/sealing"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories/gate"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories/kit"
	"github.com/LunarLabsLLC/Ark/backend/internal/runner"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

const (
	kitPath        = "/recovery-kit"
	acceptancePath = "/recovery-kit/acceptance"
	accountHolder  = "Somebody at the desk"
)

var (
	handedOver sync.Map
	insteadOf  sync.Map
)

type stand func(ctx context.Context, job runner.Job) engine.Result

func approvedFor(kind string, start func(context.Context, runner.Job, egress.Network, egress.Rules) engine.Result) app.Restic {
	approved := engine.New([]engine.Approval{{Platform: engine.Platform(), Digest: engine.Digest}})
	return app.NewRestic(gate.New(approved, []gate.Approval{{Digest: engine.Digest, Kind: kind}}), start)
}

func withStandIn() app.Restic { return approvedFor("minio", standIn) }

func standIn(ctx context.Context, job runner.Job, network egress.Network, rules egress.Rules) engine.Result {
	if instead, known := insteadOf.Load(job.Place.Bucket); known {
		return instead.(stand)(ctx, job)
	}
	handedOver.Store(job.Place.Bucket+"/"+job.Place.Prefix, job)
	client := s3.New(egress.NewClient(network, rules))
	at := s3.Place{Address: job.Place.Address, Bucket: job.Place.Bucket, Region: job.Region, Addressing: s3.PathStyle}
	made := engine.Result{Code: engine.Complete, Repository: random()}
	contents := []string{"key " + random(), "config " + random(), "key " + random()}
	made.Daily, made.Recovery = sum(contents[0]), sum(contents[2])
	for i, name := range []string{"keys/" + made.Daily, "config", "keys/" + made.Recovery} {
		answer, err := client.Send(ctx, at, job.Key, s3.Request{Method: http.MethodPut, Object: job.Place.Prefix + name, Body: []byte(contents[i])})
		if err != nil || !answer.Done() {
			return engine.Result{Code: engine.Failed}
		}
	}
	return made
}

func random() string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

func sum(content string) string {
	hash := sha256.Sum256([]byte(content))
	return hex.EncodeToString(hash[:])
}

func (s *scene) sealedKit(o organization, custodianID string) (password string) {
	s.t.Helper()
	vault, err := sealing.New(configure(s.t, s.db.application.String()).SecretKey)
	if err != nil {
		s.t.Fatal(err)
	}
	s.run(`UPDATE recovery_kits SET voided_at = now(), voided_by = custodian_id WHERE organization_id = $1 AND num_nonnulls(voided_at, accepted_at) = 0`, o.id)
	id := uuid.NewString()
	password = token.New()
	s.run(`INSERT INTO recovery_kits (id, organization_id, sealed_password, custodian_id) VALUES ($1, $2, $3, $4)`, id, o.id,
		vault.Seal(sealing.Place{Table: "recovery_kits", Column: "sealed_password", Row: id}, secret.New(password)), custodianID)
	return password
}

func (s *scene) acceptedKit(o organization) {
	s.t.Helper()
	if s.value(`SELECT count(*)::text FROM recovery_kits WHERE organization_id = $1 AND accepted`, o.id) != "0" {
		return
	}
	s.sealedKit(o, s.person(o, authz.RoleOwner).userID)
	s.run(`UPDATE recovery_kits SET accepted_at = now(), account_holder = $2 WHERE organization_id = $1 AND voided_at IS NULL`, o.id, accountHolder)
}

func (v *visitor) moves() {
	v.t.Helper()
	fresh := v.organization()
	v.run(`INSERT INTO memberships (organization_id, user_id, role_id) SELECT $1, user_id, role_id FROM memberships WHERE organization_id = $2 AND user_id::text = $3`,
		fresh.id, v.org.id, v.userID)
	v.org = fresh
	v.values["org"] = fresh.slug
}

func (o organization) at(path string) string { return "/api/v1/orgs/" + o.slug + path }

func (b *browser) delivered(o organization) (password string) {
	b.t.Helper()
	return read[kit.Delivery](b.t, b.must(http.MethodPost, o.at(kitPath), nil)).Password
}

func acceptance(password string) object {
	return object{"password": password, "duty": kit.Duty, "account_holder": accountHolder}
}

func (b *browser) holdsKit(o organization) (password string) {
	b.t.Helper()
	password = b.delivered(o)
	b.must(http.MethodPost, o.at(acceptancePath), acceptance(password))
	return password
}

type kept struct {
	place
	name, id, at string
}

func (p place) wants(name string) answer {
	p.t.Helper()
	return p.owner.call(http.MethodPost, p.org.at("/repositories"), object{"name": name, "storage_id": p.id})
}

func (p place) orders(name string) kept {
	p.t.Helper()
	r := p.wants(name)
	if r.StatusCode != http.StatusAccepted {
		p.t.Fatalf("order a repository = %d %s", r.StatusCode, r.body)
	}
	id := read[repositories.Repository](p.t, r).ID
	return kept{p, name, id, p.org.at("/repositories/" + id)}
}

func (p place) passes() {
	p.t.Helper()
	p.run(`UPDATE storage_credentials SET state = 'current', tested_at = now(), can_write = identity = 'maintenance', can_delete = identity = 'maintenance', can_delete_versions = false WHERE storage_id = $1`, p.id)
}

func (s *scene) repositoryAt(o organization) kept {
	s.t.Helper()
	p := s.register(o)
	p.passes()
	s.acceptedKit(o)
	return p.orders("one")
}

func (k kept) now() repositories.Repository {
	k.t.Helper()
	return read[repositories.Repository](k.t, k.owner.must(http.MethodGet, k.at, nil))
}

func (k kept) path(name string) string { return "/" + k.bucket + "/" + ownPrefix + k.name + "/" + name }

func (k kept) is(name, state, problem string) repositories.Repository {
	k.t.Helper()
	got, found := k.now(), ""
	if got.Problem != nil {
		found = *got.Problem
	}
	if got.State != state || found != problem {
		k.t.Errorf("%s: the repository is %s with the problem %q, want %s and %q", name, got.State, found, state, problem)
	}
	return got
}

func (k kept) checks() repositories.Repository {
	k.t.Helper()
	if r := k.owner.call(http.MethodPost, k.at+"/key-checks", nil); r.StatusCode != http.StatusAccepted {
		k.t.Fatalf("order a check of the key files = %d %s", r.StatusCode, r.body)
	}
	return k.now()
}

func (k kept) jobState() string {
	k.t.Helper()
	return k.value(`SELECT j.state || ' ' || coalesce(a.outcome, 'open') || ' ' || EXISTS (SELECT 1 FROM reservations r WHERE r.attempt_id = a.id AND r.released_at IS NULL)
		FROM jobs j LEFT JOIN job_attempts a ON a.job_id = j.id WHERE j.repository_id = $1 AND j.kind = 'create_repository'`, k.id)
}

func (k kept) recorded() string {
	k.t.Helper()
	return k.value(`SELECT string_agg(action || ' ' || result || coalesce(' ' || reason, ''), ', ' ORDER BY created_at, id) FROM audit_events WHERE target_id = $1`, k.id)
}

func (s *scene) requestsTo(bucket string) (number int) {
	for _, request := range s.store.Seen() {
		if strings.HasPrefix(request.Path, "/"+bucket) {
			number++
		}
	}
	return number
}

func (s *scene) sixMinutesPass(b *browser) {
	s.t.Helper()
	s.run(`UPDATE sessions SET authenticated_at = now() - $2::interval WHERE user_id = $1`, b.userID, 6*time.Minute)
}
