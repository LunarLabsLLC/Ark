package agentlink_test

import (
	"context"
	"encoding/hex"
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/LunarLabsLLC/Ark/backend/internal/agents/authority"
	"github.com/LunarLabsLLC/Ark/backend/internal/agents/channel"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/agentlink"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/contracttest"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

func TestRoutesMatchContract(t *testing.T) {
	operations := contracttest.ForAgents(t)
	for _, route := range agentlink.Routes(nil) {
		operation := operations[route.Pattern()]
		delete(operations, route.Pattern())
		if operation == nil {
			t.Errorf("%s is served but not documented", route.Pattern())
			continue
		}
		if open := operation.Security != nil && len(*operation.Security) == 0; open != (route.Access == router.EnrollingAgent) {
			t.Errorf("%s documents open=%v", route.Pattern(), open)
		}
		if body := operation.RequestBody != nil; body != (route.MaxBody > 0) {
			t.Errorf("%s documents body=%v but accepts %d bytes", route.Pattern(), body, route.MaxBody)
		}
		var query []string
		for _, parameter := range operation.Parameters {
			if parameter.Value.In == openapi3.ParameterInQuery {
				query = append(query, parameter.Value.Name)
			}
		}
		if !slices.Equal(query, route.Query) {
			t.Errorf("%s documents the query %v but reads %v", route.Pattern(), query, route.Query)
		}
	}
	for name := range operations {
		t.Errorf("%s is documented but not served", name)
	}
}

func refusedAs(t *testing.T, what string, got answered, codes ...string) {
	t.Helper()
	if got.status < 400 || !slices.Contains(codes, got.code) {
		t.Errorf("%s: %+v, want a refusal with %v", what, got, codes)
	}
}

func TestG3(t *testing.T) {
	t.Run("agent-token-once", testTokenOnce)
	t.Run("agent-unconfirmed-gets-nothing", testUnconfirmed)
	t.Run("agent-lost-answers", testLostAnswers)
	t.Run("agent-copied-certificate", testCopies)
	t.Run("agent-revoked-while-waiting", testRevoked)
	t.Run("agent-only-itself", testOnlyItself)
	t.Run("agent-gate-closed", testGateClosed)
	t.Run("agent-reports-after-disconnect", testReports)
}

func testTokenOnce(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	first, second := s.machine("first"), s.machine("second")
	refuse := func(what, id string, token agentapi.Token, state, reason string) {
		t.Helper()
		before := s.events(`action = 'agent.enroll' AND reason = $1`, reason)
		a := s.agent(id)
		_, got := a.enroll(token)
		refusedAs(t, what, got, "token_refused")
		if strings.Contains(got.body, token.Secret) || strings.Contains(s.logs.String(), token.Secret) {
			t.Errorf("%s: the answer or the log has the token", what)
		}
		if now := s.state(first); now != state {
			t.Errorf("%s: the machine is %s, want %s", what, now, state)
		}
		if reason != "" && s.events(`action = 'agent.enroll' AND reason = $1`, reason) != before+1 {
			t.Errorf("%s: no audit event with %s", what, reason)
		}
		if a.certificate != nil {
			t.Errorf("%s: there is a certificate", what)
		}
	}
	older := s.token(first)
	token := s.token(first)
	refuse("a token with a newer one", first, older, "created", "token_ended")
	refuse("another machine of the organization", second, token, "created", "other_machine")
	grant, person := s.organization("other")
	stranger, err := s.machines.Create(person, grant, "stranger")
	if err != nil {
		t.Fatal(err)
	}
	refuse("a machine of another organization", stranger.ID, token, "created", "other_machine")
	refuse("a token that nobody made", first, agentapi.Token{Secret: agentapi.Random()}, "created", "")
	if _, got := s.agent(first).enroll(token); got.status != http.StatusOK {
		t.Fatalf("the right machine: %+v", got)
	}
	refuse("the second time", first, token, "waiting", "token_used")
	if _, err := s.owner.Exec(t.Context(), `ALTER TABLE agent_enrollments DISABLE TRIGGER agent_enrollments_stay`); err != nil {
		t.Fatal(err)
	}
	late := s.token(first)
	if _, err := s.owner.Exec(t.Context(), `UPDATE agent_enrollments SET created_at = created_at - interval '61 minutes', expires_at = expires_at - interval '61 minutes' WHERE used_at IS NULL AND ended_at IS NULL`); err != nil {
		t.Fatal(err)
	}
	refuse("after its hour", first, late, "waiting", "token_expired")
	last := s.token(first)
	if _, err := s.machines.Revoke(s.person, s.grant, first); err != nil {
		t.Fatal(err)
	}
	refuse("a revoked machine", first, last, "revoked", "token_ended")
	if _, err := s.machines.Offer(s.person, s.grant, first); !errors.Is(err, problem.Conflict("machine_revoked", "")) {
		t.Errorf("a token for a revoked machine: %v", err)
	}
	if s.state(second) != "created" {
		t.Error("the other machine has changed")
	}
	var plain int
	s.row([]any{&plain}, `SELECT count(*) FROM agent_enrollments WHERE strpos(agent_enrollments::text, $1) > 0 OR strpos(agent_enrollments::text, $2) > 0`, token.Secret, hex.EncodeToString([]byte(token.Secret)))
	if plain != 0 {
		t.Error("the database has a token in plain")
	}
}

func testUnconfirmed(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	a := s.agent(s.machine("one"))
	if _, got := a.enroll(s.token(a.id)); got.status != http.StatusOK {
		t.Fatalf("enroll: %+v", got)
	}
	var answers strings.Builder
	nothing := func(when string) {
		t.Helper()
		orders, polled := a.poll(t.Context())
		received, reported := a.report(agentapi.Report{Number: 1, Kind: agentapi.Started, At: time.Now()})
		renewed := a.post(agentapi.Renew, agentapi.Renewal{CertificateRequest: a.request()}, nil)
		for what, got := range map[string]answered{"orders": polled, "reports": reported, "renewal": renewed} {
			refusedAs(t, when+", "+what, got, "not_confirmed")
			answers.WriteString(got.body)
		}
		var last int64
		s.row([]any{&last}, `SELECT last_report FROM agents WHERE id = $1`, a.id)
		if len(orders) != 0 || received.LastReport != 0 || last != 0 {
			t.Errorf("%s: orders %v, received %d, counted %d", when, orders, received.LastReport, last)
		}
	}
	nothing("before the confirmation")
	if _, err := s.machines.Scan(s.person, s.grant, a.id); !errors.Is(err, problem.Conflict("not_confirmed", "")) {
		t.Errorf("an order for a machine that waits: %v", err)
	}
	other := s.agent(a.id)
	_, err := s.machines.Confirm(s.person, s.grant, a.id, other.fingerprint())
	refusal, known := errors.AsType[*problem.Error](err)
	if !known || len(refusal.Fields) != 1 || refusal.Reason != "proof_failed" || s.state(a.id) != "waiting" {
		t.Fatalf("a wrong fingerprint: %v, %s", err, s.state(a.id))
	}
	answers.WriteString(refusal.Detail + refusal.Fields[0].Detail)
	nothing("after a wrong fingerprint")
	shown, err := s.machines.Find(s.person, s.grant, a.id)
	if err != nil || shown.Heartbeat == nil || shown.Heartbeat.Version != "test" {
		t.Errorf("the heartbeat does not count: %+v, %v", shown.Heartbeat, err)
	}
	digits := strings.ReplaceAll(a.fingerprint(), " ", "")
	if said := strings.ReplaceAll(answers.String(), " ", ""); strings.Contains(said, digits) || strings.Contains(s.logs.String(), digits) {
		t.Error("an answer or the log has the fingerprint that Ark holds")
	}
	if _, err := s.machines.Confirm(s.person, s.grant, a.id, " "+strings.ToUpper(strings.ReplaceAll(a.fingerprint(), " ", ":"))); err != nil {
		t.Fatal(err)
	}
	s.scan(a.id)
	if orders, got := a.poll(t.Context()); got.status != http.StatusOK || len(orders) != 1 {
		t.Fatalf("after the confirmation: %v %+v", orders, got)
	}
	again := s.agent(a.id)
	if _, got := again.enroll(s.token(a.id)); got.status != http.StatusOK {
		t.Fatalf("enroll again: %+v", got)
	}
	refusedAs(t, "the earlier key", second(a.poll(t.Context())), "unknown_machine")
	a = again
	nothing("after a new enrollment")
	var cancelled int
	s.row([]any{&cancelled}, `SELECT count(*) FROM agent_orders WHERE agent_id = $1 AND outcome = 'cancelled'`, a.id)
	if cancelled != 1 {
		t.Error("the order of the earlier identity is open")
	}
	for _, change := range []string{
		`UPDATE agents SET state = 'active' WHERE id = $1`,
		`UPDATE agents SET state = 'active', confirmed_at = now(), confirmed_by = created_by, key_sha256 = sha256('x') WHERE id = $1`,
		`UPDATE agents SET confirmed_at = now(), confirmed_by = created_by WHERE id = $1`,
	} {
		if _, err := s.pool.Exec(t.Context(), change, a.id); err == nil {
			t.Errorf("the application can do: %s", change)
		}
	}
}

func second[A, B any](_ A, b B) B { return b }

func testLostAnswers(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	a := s.confirmed("one")
	for round := range 3 {
		for try := range 3 {
			ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
			_, got := a.poll(ctx)
			cancel()
			if got.code != "no_answer" && got.code != "client_closed_request" {
				t.Fatalf("round %d, try %d: %+v", round, try, got)
			}
			a.connect()
			if _, got := a.report(); got.status != http.StatusOK {
				t.Fatalf("a report with the same values: %+v", got)
			}
		}
		number := s.scan(a.id).Number
		orders, got := a.poll(t.Context())
		if got.status != http.StatusOK || len(orders) != 1 || orders[0].Number != number {
			t.Fatalf("round %d: %v %+v", round, orders, got)
		}
		a.advance()
		again, got := a.poll(t.Context())
		if got.status != http.StatusOK || len(again) != 1 || again[0] != orders[0] {
			t.Fatalf("an order that was not confirmed does not come again: %v %+v", again, got)
		}
		a.advance()
		a.after = number
		report := agentapi.Report{Number: int64(round + 1), Kind: agentapi.Done, Order: number, At: time.Now(), Inventory: &agentapi.Inventory{FileSystems: []agentapi.FileSystem{}, Databases: []string{}, ContainerRuntimes: []string{}}}
		for range 3 {
			if done, got := a.report(report); got.status != http.StatusOK || done.LastReport != report.Number {
				t.Fatalf("report: %+v %+v", done, got)
			}
		}
	}
	if s.state(a.id) != "active" || s.events(`action = 'agent.stop'`) != 0 {
		t.Error("the machine was stopped")
	}
	if s.events(`action = 'agent.scan_result' AND result = 'done' AND actor_type = 'agent' AND target_id = $1`, a.id) != 3 {
		t.Error("the audit log does not have each result once")
	}
}

func testCopies(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	step := func(a *agent) {
		a.after = 0
		s.scan(a.id)
		_, got := a.poll(t.Context())
		if got.status == http.StatusOK {
			a.advance()
			if _, err := s.owner.Exec(t.Context(), `UPDATE agent_orders SET outcome = 'done', ended_at = now() WHERE agent_id = $1 AND outcome IS NULL`, a.id); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, play := range map[string]func(real, other *agent) answered{
		"after the real machine": func(real, other *agent) answered {
			step(real)
			step(real)
			return second(other.poll(t.Context()))
		},
		"before the real machine": func(real, other *agent) answered {
			step(other)
			step(other)
			return second(real.poll(t.Context()))
		},
		"in turn with it": func(real, other *agent) answered {
			step(real)
			step(other)
			step(real)
			return second(other.poll(t.Context()))
		},
		"at the same time": func(real, other *agent) answered {
			step(real)
			waiting := real.waits()
			got := second(other.poll(t.Context()))
			refusedAs(t, "the request that waits", real.soon(waiting).answered, "machine_stopped")
			return got
		},
		"that only reports": func(real, other *agent) answered {
			step(real)
			step(real)
			return second(other.report())
		},
		"that only renews": func(real, other *agent) answered {
			step(real)
			step(real)
			return other.post(agentapi.Renew, agentapi.Renewal{CertificateRequest: other.request()}, nil)
		},
		"of the certificate alone": func(_, other *agent) answered {
			other.last, other.next = agentapi.Random(), agentapi.Random()
			return second(other.poll(t.Context()))
		},
		"without any values": func(_, other *agent) answered {
			other.last, other.next = "", ""
			return second(other.report())
		},
	} {
		real := s.confirmed(name)
		other := real.copied()
		refusedAs(t, name, play(real, other), "machine_stopped")
		if s.state(real.id) != "stopped" || s.events(`action = 'agent.stop' AND actor_type = 'agent' AND target_id = $1`, real.id) != 1 {
			t.Errorf("%s: the machine is %s", name, s.state(real.id))
		}
		for _, holder := range []*agent{real, other} {
			refusedAs(t, name+", orders", second(holder.poll(t.Context())), "machine_stopped")
			refusedAs(t, name+", reports", second(holder.report()), "machine_stopped")
			refusedAs(t, name+", renewal", holder.post(agentapi.Renew, agentapi.Renewal{CertificateRequest: holder.request()}, nil), "machine_stopped")
		}
		if _, err := s.machines.Scan(s.person, s.grant, real.id); err == nil {
			t.Errorf("%s: a stopped machine gets an order", name)
		}
		if _, err := s.machines.Confirm(s.person, s.grant, real.id, real.fingerprint()); err == nil {
			t.Errorf("%s: a stopped machine was confirmed again", name)
		}
	}
	real := s.confirmed("comes back")
	refusedAs(t, "a copy", second(func() ([]agentapi.Order, answered) {
		other := real.copied()
		other.last = agentapi.Random()
		return other.poll(t.Context())
	}()), "machine_stopped")
	if _, err := s.pool.Exec(t.Context(), `UPDATE agents SET state = 'active' WHERE id = $1`, real.id); err == nil {
		t.Error("the application can start a stopped identity again")
	}
	fresh := s.agent(real.id)
	if _, got := fresh.enroll(s.token(real.id)); got.status != http.StatusOK || s.state(real.id) != "waiting" {
		t.Errorf("a new enrollment after a stop: %+v", got)
	}
}

func testRevoked(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	there := s.at
	s.at = s.serve(agentapi.OrderKinds)
	if s.at == there {
		t.Fatal("there is no second server")
	}
	here := s.machines
	for _, at := range []string{there, s.at} {
		a := s.confirmed("on " + at)
		a.at = at
		a.connect()
		waiting := a.waits()
		if _, err := here.Revoke(s.person, s.grant, a.id); err != nil {
			t.Fatal(err)
		}
		got := a.soon(waiting)
		refusedAs(t, "the request that waits", got.answered, "machine_revoked")
		if len(got.orders) != 0 {
			t.Errorf("a revoked machine got %v", got.orders)
		}
		refusedAs(t, "a later request", second(a.poll(t.Context())), "machine_revoked")
		refusedAs(t, "a later report", second(a.report()), "machine_revoked")
		refusedAs(t, "a later renewal", a.post(agentapi.Renew, agentapi.Renewal{CertificateRequest: a.request()}, nil), "machine_revoked")
	}
	b := s.confirmed("with an order")
	number := s.scan(b.id).Number
	if orders, got := b.poll(t.Context()); got.status != http.StatusOK || len(orders) != 1 {
		t.Fatalf("%v %+v", orders, got)
	}
	b.advance()
	if _, err := here.Revoke(s.person, s.grant, b.id); err != nil {
		t.Fatal(err)
	}
	refusedAs(t, "a result after the revocation", second(b.report(agentapi.Report{Number: 1, Kind: agentapi.Done, Order: number, At: time.Now()})), "machine_revoked")
	var outcome string
	s.row([]any{&outcome}, `SELECT outcome FROM agent_orders WHERE agent_id = $1`, b.id)
	if outcome != "cancelled" || s.events(`action = 'agent.scan_result' AND result = 'refused' AND reason = 'cancelled' AND target_id = $1`, b.id) != 1 {
		t.Errorf("the open order is %s", outcome)
	}
	if _, err := here.Confirm(s.person, s.grant, b.id, b.fingerprint()); err == nil {
		t.Error("a revoked machine was confirmed")
	}
	if _, err := here.Scan(s.person, s.grant, b.id); err == nil {
		t.Error("a revoked machine got an order")
	}
	if _, err := s.pool.Exec(t.Context(), `UPDATE agents SET state = 'active' WHERE id = $1`, b.id); err == nil {
		t.Error("the application can bring a revoked machine back")
	}
	if _, err := s.pool.Exec(t.Context(), `DELETE FROM agents WHERE id = $1`, b.id); err == nil {
		t.Error("the application can delete a machine")
	}
	c := s.confirmed("polls twice")
	older := c.waits()
	newer := c.copied().waits()
	refusedAs(t, "the older of two waiting requests", c.soon(older).answered, "newer_request")
	s.scan(c.id)
	if got := c.soon(newer); len(got.orders) != 1 {
		t.Errorf("the newer request: %+v", got)
	}
}

func testOnlyItself(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	a, b := s.confirmed("one"), s.confirmed("two")
	number := s.scan(b.id).Number
	if done, got := a.report(agentapi.Report{Number: 1, Kind: agentapi.Done, Order: number, At: time.Now(), Inventory: &agentapi.Inventory{FileSystems: []agentapi.FileSystem{}, Databases: []string{"stolen"}, ContainerRuntimes: []string{}}}); got.status != http.StatusOK || done.LastReport != 1 {
		t.Fatalf("%+v %+v", done, got)
	}
	for _, id := range []string{a.id, b.id} {
		found, err := s.machines.Find(s.person, s.grant, id)
		if err != nil || found.Inventory != nil {
			t.Errorf("the report about the order of another machine left %+v, %v", found.Inventory, err)
		}
	}
	var open int
	s.row([]any{&open}, `SELECT count(*) FROM agent_orders WHERE agent_id = $1 AND outcome IS NULL`, b.id)
	if open != 1 {
		t.Error("the order of the other machine has ended")
	}
	for _, path := range []string{agentapi.Orders + "?after=0&agent=" + b.id, agentapi.Reports} {
		method, body := http.MethodGet, any(nil)
		if path == agentapi.Reports {
			method, body = http.MethodPost, map[string]any{"heartbeat": beat(), "reports": []any{}, "agent": b.id}
		}
		ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
		got, err := a.ask(ctx, method, path, body, nil)
		cancel()
		if err == nil && got.status == http.StatusOK || strings.Contains(got.body, b.id) {
			t.Errorf("%s with another machine: %+v", path, got)
		}
	}
	swapped := *a
	swapped.key = b.key
	if got := swapped.post(agentapi.Renew, agentapi.Renewal{CertificateRequest: swapped.request()}, nil); got.code != "validation_failed" {
		t.Errorf("a renewal with the key of another machine: %+v", got)
	}
	nobody := s.agent(a.id)
	refusedAs(t, "a request without a certificate", second(nobody.report()), "unknown_machine")
	nobody.hold(foreign(t, nobody))
	if _, err := nobody.ask(t.Context(), http.MethodPost, agentapi.Reports, agentapi.Batch{Heartbeat: beat(), Reports: []agentapi.Report{}}, nil); err == nil {
		t.Error("a certificate of another authority passes")
	}
	for name, want := range map[string]string{b.id: "unknown_machine", "": "unknown_machine", "localhost": "unknown_machine"} {
		request, readable := authority.ReadRequest(a.request())
		certificate, _, err := s.signer.Sign(name, request)
		if !readable || err != nil {
			t.Fatal(err)
		}
		posed := a.copied()
		posed.hold(certificate)
		refusedAs(t, "the key of one machine with the name "+name, second(posed.report()), want)
	}
	if len(a.certificate.Leaf.DNSNames) > 0 || a.certificate.Leaf.VerifyHostname("127.0.0.1") == nil || len(a.certificate.Leaf.ExtKeyUsage) != 1 || a.certificate.Leaf.IsCA {
		t.Error("the certificate of an agent is good for more than an agent")
	}
	if s.state(a.id) != "active" || s.state(b.id) != "active" {
		t.Error("one of the machines has changed")
	}
}

func foreign(t *testing.T, a *agent) string {
	t.Helper()
	other := &scene{t: t}
	other.signer = otherAuthority(t)
	request, readable := authority.ReadRequest(a.request())
	certificate, _, err := other.signer.Sign(a.id, request)
	if !readable || err != nil {
		t.Fatal(err)
	}
	return certificate
}

func testGateClosed(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	a := s.confirmed("one")
	token := s.token(s.machine("two"))
	count := func() (rows string) {
		s.row([]any{&rows}, `SELECT (SELECT jsonb_agg(a ORDER BY id) FROM agents a)::text || (SELECT jsonb_agg(e ORDER BY id) FROM agent_enrollments e)::text || (SELECT count(*) FROM agent_orders)::text || (SELECT count(*) FROM audit_events)::text`)
		return rows
	}
	a.at = s.serve(nil)
	a.connect()
	before := count()
	refusedAs(t, "orders", second(a.poll(t.Context())), "gate_closed")
	refusedAs(t, "reports", second(a.report()), "gate_closed")
	refusedAs(t, "renewal", a.post(agentapi.Renew, agentapi.Renewal{CertificateRequest: a.request()}, nil), "gate_closed")
	refusedAs(t, "a body that nobody reads", a.post(agentapi.Reports, strings.Repeat("x", 2*agentapi.LargestBody), nil), "gate_closed")
	b := s.agent(token.Agent)
	b.at = a.at
	b.connect()
	refusedAs(t, "enrollment", second(b.enroll(token)), "gate_closed")
	closed := problem.Conflict("gate_closed", "")
	_, created := s.machines.Create(s.person, s.grant, "three")
	_, offered := s.machines.Offer(s.person, s.grant, a.id)
	_, confirmed := s.machines.Confirm(s.person, s.grant, a.id, a.fingerprint())
	_, scanned := s.machines.Scan(s.person, s.grant, a.id)
	for what, err := range map[string]error{"make a machine": created, "make a token": offered, "confirm": confirmed, "order": scanned} {
		if !errors.Is(err, closed) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if count() != before {
		t.Error("a row has changed")
	}
}

func testReports(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	a := s.confirmed("one")
	var numbers []int64
	for range 3 {
		number := s.scan(a.id).Number
		numbers = append(numbers, number)
		if orders, got := a.poll(t.Context()); got.status != http.StatusOK || len(orders) != 1 {
			t.Fatalf("%v %+v", orders, got)
		}
		a.advance()
		a.after = number
		if _, err := s.machines.Scan(s.person, s.grant, a.id); !errors.Is(err, problem.Conflict("scan_running", "")) {
			t.Errorf("a second scan beside one that is open: %v", err)
		}
		if number == numbers[0] {
			a.report(agentapi.Report{Number: 1, Kind: agentapi.Started, At: time.Now()}, agentapi.Report{Number: 2, Kind: agentapi.Refused, Order: number, Reason: "outside_policy", At: time.Now()})
			continue
		}
		a.report(agentapi.Report{Number: 2, Kind: agentapi.Failed, Order: number, Reason: "again", At: time.Now()}, agentapi.Report{Number: 2 * number, Kind: agentapi.Failed, Order: number, Reason: "unreadable", At: time.Now().Add(time.Hour)})
	}
	list, err := s.machines.Orders(s.person, s.grant, a.id, onePage)
	if err != nil {
		t.Fatal(err)
	}
	var told []string
	for _, order := range list.Data {
		if order.EndedAt == nil || order.EndedAt.After(time.Now().Add(time.Minute)) {
			t.Errorf("order %d ended at %v", order.Number, order.EndedAt)
		}
		told = append(told, *order.Outcome+" "+*order.Reason)
	}
	if want := []string{"failed unreadable", "failed unreadable", "refused outside_policy"}; !slices.Equal(told, want) {
		t.Errorf("the orders ended with %q, want %q", told, want)
	}
	const results = `action = 'agent.scan_result' AND target_id = $1 AND result = `
	if s.events(results+`'refused' AND reason = 'outside_policy' AND actor_id = $1`, a.id) != 1 || s.events(results+`'failed'`, a.id) != 2 || s.events(`action = 'agent.scan' AND result = 'intent' AND target_id = $1`, a.id) != 3 {
		t.Error("the audit log does not have each order and each result once")
	}
	for name, report := range map[string][]agentapi.Report{
		"not in order":         {{Number: 9, Kind: agentapi.Started, At: time.Now()}, {Number: 8, Kind: agentapi.Started, At: time.Now()}},
		"unknown kind":         {{Number: 9, Kind: "shell.done", Order: 1, At: time.Now()}},
		"free text as reason":  {{Number: 9, Kind: agentapi.Failed, Order: 1, Reason: "<b>No</b>", At: time.Now()}},
		"a result of no order": {{Number: 9, Kind: agentapi.Done, At: time.Now()}},
		"a long type":          {{Number: 9, Kind: agentapi.Done, Order: 1, At: time.Now(), Inventory: listing(strings.Repeat("x", agentapi.LongestType+1))}},
		"too many":             slices.Repeat([]agentapi.Report{{Number: 9, Kind: agentapi.Started, At: time.Now()}}, agentapi.MostReports+1),
	} {
		if _, got := a.report(report...); got.status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %+v", name, got)
		}
	}
	refusedAs(t, "a large report", second(a.report(agentapi.Report{Number: 9, Kind: agentapi.Done, Order: 1, At: time.Now(), Inventory: listing(strings.Repeat("x", agentapi.LargestBody))})), "body_too_large")
	b := s.confirmed("fetches nothing")
	s.scan(b.id)
	if _, err := s.owner.Exec(t.Context(), `ALTER TABLE agent_orders DISABLE TRIGGER agent_orders_stay`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.owner.Exec(t.Context(), `UPDATE agent_orders SET expires_at = now() - interval '1 second' WHERE agent_id = $1`, b.id); err != nil {
		t.Fatal(err)
	}
	waiting := b.waits()
	if err := channel.Sweep(t.Context(), s.pool); err != nil {
		t.Fatal(err)
	}
	var outcome string
	s.row([]any{&outcome}, `SELECT outcome FROM agent_orders WHERE agent_id = $1`, b.id)
	if s.events(results+`'refused' AND reason = 'expired' AND actor_type = 'user'`, b.id) != 1 {
		t.Error("the audit log does not say that the order expired")
	}
	next := s.scan(b.id).Number
	if got := b.soon(waiting); outcome != "expired" || len(got.orders) != 1 || got.orders[0].Number != next {
		t.Errorf("an order that expired is %s, and the machine got %+v", outcome, got)
	}
	b.advance()
	b.after = next + 40
	b.waits()
	if after := s.scan(b.id).Number; after != next+41 {
		t.Errorf("after a machine that is ahead the next order is %d, want %d", after, next+41)
	}
}

func listing(kind string) *agentapi.Inventory {
	return &agentapi.Inventory{FileSystems: []agentapi.FileSystem{{Path: "/", Type: kind}}, Databases: []string{}, ContainerRuntimes: []string{}}
}

func TestNumbersHaveALimit(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	a := s.confirmed("one")
	for _, number := range []int64{math.MaxInt64, agentapi.HighestNumber + 1} {
		a.after = number
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		refusedAs(t, "the number of an order", second(a.poll(ctx)), "validation_failed")
		cancel()
		refusedAs(t, "the number of a report", second(a.report(agentapi.Report{Number: number, Kind: agentapi.Started, At: time.Now()})), "validation_failed")
	}
	a.advance()
	a.after = agentapi.HighestNumber
	waiting := a.waits()
	for i := range int64(2) {
		want := agentapi.HighestNumber + 1 + i
		number := s.scan(a.id).Number
		if got := a.soon(waiting); number != want || len(got.orders) != 1 || got.orders[0].Number != want {
			t.Fatalf("the order %d after the limit has the number %d, and the machine got %+v", i, number, got)
		}
		a.advance()
		a.after = number
		if done, got := a.report(agentapi.Report{Number: agentapi.HighestNumber + i, Kind: agentapi.Failed, Order: number, Reason: "unreadable", At: time.Now()}); got.status != http.StatusOK || done.LastReport != agentapi.HighestNumber+i {
			t.Fatalf("the report %d after the limit: %+v %+v", i, done, got)
		}
		waiting = a.waits()
	}
}

func TestRenewal(t *testing.T) {
	t.Parallel()
	s := newScene(t)
	a := s.confirmed("one")
	first := a.certificate.Leaf
	if days := time.Until(first.NotAfter); days > authority.OfAgent || days < authority.OfAgent-time.Hour {
		t.Errorf("the certificate lasts %v", days)
	}
	s.later.Store(int64(29 * 24 * time.Hour))
	a.connect()
	for range 2 {
		var renewed agentapi.Renewed
		if got := a.post(agentapi.Renew, agentapi.Renewal{CertificateRequest: a.request()}, &renewed); got.status != http.StatusOK {
			t.Fatalf("%+v", got)
		}
		a.hold(renewed.Certificate)
	}
	s.later.Store(int64(31 * 24 * time.Hour))
	a.connect()
	if _, got := a.report(); got.status != http.StatusOK || !a.certificate.Leaf.NotAfter.After(first.NotAfter) || s.state(a.id) != "active" {
		t.Errorf("the renewed certificate: %+v", got)
	}
	s.scan(a.id)
	s.later.Store(int64(90 * 24 * time.Hour))
	refusedAs(t, "a report on an open connection after the end", second(a.report()), "certificate_expired")
	orders, got := a.poll(t.Context())
	refusedAs(t, "a request for orders on an open connection after the end", got, "certificate_expired")
	if len(orders) != 0 || s.state(a.id) != "active" {
		t.Errorf("the machine is %s and got %v", s.state(a.id), orders)
	}
	a.connect()
	if _, err := a.ask(t.Context(), http.MethodPost, agentapi.Reports, agentapi.Batch{Heartbeat: beat(), Reports: []agentapi.Report{}}, nil); err == nil {
		t.Error("a certificate that has ended passes")
	}
}
