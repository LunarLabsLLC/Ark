package app_test

import (
	"strings"
	"testing"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database/databasetest"
)

const (
	takes    = `INSERT INTO reservations`
	finishes = `UPDATE job_attempts SET outcome = $2`
)

func (s *scene) behind() (*scene, *databasetest.Line) {
	s.t.Helper()
	line := databasetest.NewLine(s.t, s.db.application)
	return s.anotherWith(s.t.TempDir(), connect(s.t, line.URL.String())), line
}

func (in *instance) logged(text string) {
	in.t.Helper()
	for deadline := time.Now().Add(longestWait); !strings.Contains(in.logs.String(), text); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			in.t.Fatalf("waited too long for the log to say %q", text)
		}
	}
}

func takeWithoutAnswer(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		during   func(server *scene, line *databasetest.Line, commit *databasetest.Commit)
		outcome  string
		requests int
	}{
		"the answer is lost": {func(_ *scene, _ *databasetest.Line, commit *databasetest.Commit) {
			commit.Arrives()
			commit.Ends()
		}, "succeeded", wholeTest},
		"the commit is lost": {func(_ *scene, _ *databasetest.Line, commit *databasetest.Commit) {
			commit.Ends()
		}, "succeeded", wholeTest},
		"the commit arrives after the server asks": {func(server *scene, _ *databasetest.Line, commit *databasetest.Commit) {
			commit.Breaks()
			server.waits("the server to ask", `SELECT EXISTS (SELECT 1 FROM pg_locks JOIN pg_stat_activity USING (pid) WHERE NOT granted AND datname = current_database())`)
			commit.Arrives()
			commit.Ends()
		}, "succeeded", wholeTest},
		"the database is away": {func(server *scene, line *databasetest.Line, commit *databasetest.Commit) {
			commit.Arrives()
			line.Down(true)
			commit.Ends()
			server.logged("it is not known yet whether a job was taken")
			line.Down(false)
		}, "succeeded", wholeTest},
		"the server stops": {func(server *scene, _ *databasetest.Line, commit *databasetest.Commit) {
			commit.Arrives()
			server.stop()
			commit.Ends()
		}, "cancelled", 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := populate(t)
			p := s.register(s.home)
			s.stop()
			server, line := s.behind()
			taken := line.Hold(takes)
			p.sends()
			c.during(server, line, await(t, taken))
			s.tested()
			toldJob(t, "afterwards", p.job(), c.outcome, c.outcome, false)
			if seen := p.seen(); len(seen) != c.requests {
				t.Errorf("the storage got %d requests, want %d", len(seen), c.requests)
			}
			told(t, "the next test", p.seenFrom(s.another()).test(), "tested", "passed", "")
		})
	}
}

func resultWithoutAnswer(t *testing.T) {
	t.Parallel()
	for name, late := range map[string]bool{"in time": false, "late": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := populate(t)
			p := s.register(s.home)
			s.stop()
			server, line := s.behind()
			finished := line.Hold(finishes)
			reached, release := s.store.Hold(t, wholeTest)
			p.sends()
			await(t, reached)
			if late {
				s.endLeases()
			}
			release()

			lost := await(t, finished)
			finished = line.Hold(finishes)
			lost.Ends()
			unanswered := await(t, finished)
			toldJob(t, "after a result that was lost", p.job(), map[bool]string{false: "running", true: "unknown"}[late], map[bool]string{false: "open", true: "lost"}[late], true)
			finished = line.Hold(finishes)
			unanswered.Arrives()
			before, got := s.state(s.owner), p.job()
			unanswered.Ends()
			repeated := await(t, finished)
			repeated.Arrives()
			repeated.Answers()
			server.stop()

			if after := s.state(s.owner); after != before {
				t.Errorf("a result that is stored already changes:\n%s", difference(before, after))
			}
			if (got.LateResult != nil) != late || got.PlaceReserved {
				t.Errorf("the late result is %+v and the place reserved: %v", got.LateResult, got.PlaceReserved)
			}
			if said, want := strings.Count(server.logs.String(), "came after its lease"), map[bool]int{false: 0, true: 2}[late]; said != want {
				t.Errorf("the log says %d times that the result is late, want %d", said, want)
			}
		})
	}
}
