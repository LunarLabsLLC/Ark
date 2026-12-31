package queue

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

func open(t *testing.T, folder string) *Queue {
	t.Helper()
	q, err := Open(folder)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func started() agentapi.Report { return agentapi.Report{Kind: agentapi.Started, At: time.Now().UTC()} }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func numbers(t *testing.T, q *Queue) (found []int64) {
	t.Helper()
	batch, err := q.Next()
	must(t, err)
	for _, report := range batch {
		found = append(found, report.Number)
	}
	return found
}

func TestNumbersGoOn(t *testing.T) {
	folder := t.TempDir()
	q := open(t, folder)
	for range 3 {
		must(t, q.Add(started()))
	}
	must(t, q.Received(2))
	must(t, os.WriteFile(filepath.Join(folder, "reports", "00000000000000000009.json.partial"), []byte("{"), 0o600))
	q = open(t, folder)
	must(t, q.Add(started()))
	if got := numbers(t, q); !slices.Equal(got, []int64{3, 4}) {
		t.Errorf("reports %v wait, want 3 and 4", got)
	}
	must(t, q.Received(4))
	q = open(t, folder)
	must(t, q.Add(started()))
	if got := numbers(t, q); !slices.Equal(got, []int64{5}) {
		t.Errorf("reports %v wait, want 5", got)
	}
	must(t, Follow(folder, 7, 20))
	q = open(t, folder)
	must(t, q.Add(started()))
	if got := numbers(t, q); !slices.Equal(got, []int64{21}) || q.LastOrder() != 7 {
		t.Errorf("reports %v wait after a new enrollment, and the last order is %d", got, q.LastOrder())
	}
}

func TestAnOrderIsStoredUntilItsReportIs(t *testing.T) {
	folder := t.TempDir()
	q := open(t, folder)
	one, two := agentapi.Order{Number: 1, Kind: agentapi.InventoryScan}, agentapi.Order{Number: 2, Kind: agentapi.InventoryScan}
	must(t, q.Store([]agentapi.Order{one, two}))
	must(t, q.Store([]agentapi.Order{one}))
	q = open(t, folder)
	if got := q.Orders(); !slices.Equal(got, []agentapi.Order{one, two}) || q.LastOrder() != 2 {
		t.Fatalf("orders %v after a restart, last %d", got, q.LastOrder())
	}
	before, err := os.ReadFile(filepath.Join(folder, stateFile))
	must(t, err)
	must(t, q.Add(agentapi.Report{Kind: agentapi.Done, Order: 1}))
	if got := q.Orders(); !slices.Equal(got, []agentapi.Order{two}) {
		t.Errorf("orders %v after the report of the first", got)
	}
	must(t, os.WriteFile(filepath.Join(folder, stateFile), before, 0o600))
	q = open(t, folder)
	if got := q.Orders(); !slices.Equal(got, []agentapi.Order{two}) {
		t.Errorf("an order whose report is stored runs again: %v", got)
	}
}

func TestAFullQueueKeepsWhatItHas(t *testing.T) {
	q := open(t, t.TempDir())
	if q.Problem() != "" {
		t.Fatal("an empty queue has a problem")
	}
	for range MostReports {
		q.kept = append(q.kept, kept{number: q.last() + 1})
	}
	if q.Problem() != agentapi.QueueFull || q.Add(started()) == nil {
		t.Error("a full queue takes a report")
	}
	if waiting, lost := q.Count(); waiting != MostReports || lost != 1 {
		t.Errorf("%d wait and %d are lost", waiting, lost)
	}
	q = open(t, t.TempDir())
	must(t, q.Add(started()))
	q.bytes = MostBytes
	if q.Problem() != agentapi.QueueFull || q.Add(started()) == nil || len(numbers(t, q)) != 1 {
		t.Error("a queue without room takes a report or loses one")
	}
}

func TestABatchHasALimit(t *testing.T) {
	q := open(t, t.TempDir())
	large := agentapi.Report{Kind: agentapi.Done, Inventory: &agentapi.Inventory{Databases: slices.Repeat([]string{"postgresql"}, 8000)}}
	for range 4 {
		must(t, q.Add(large))
	}
	if got := numbers(t, q); !slices.Equal(got, []int64{1, 2}) {
		t.Errorf("one request has the reports %v", got)
	}
	must(t, q.Received(4))
	for range agentapi.MostReports + 5 {
		must(t, q.Add(started()))
	}
	if got := numbers(t, q); len(got) != agentapi.MostReports || got[0] != 5 {
		t.Errorf("one request has %d reports", len(got))
	}
}

func TestAnAnswerThatCannotBeStoredKeepsTheReports(t *testing.T) {
	folder := t.TempDir()
	q := open(t, folder)
	for range 3 {
		must(t, q.Add(started()))
	}
	blocker := filepath.Join(folder, stateFile+".partial")
	must(t, os.Mkdir(blocker, 0o700))
	if q.Received(3) == nil {
		t.Error("an answer that is not stored has no error")
	}
	must(t, os.Remove(blocker))
	q = open(t, folder)
	must(t, q.Add(started()))
	if got := numbers(t, q); !slices.Equal(got, []int64{1, 2, 3, 4}) {
		t.Errorf("reports %v wait, want 1 to 4", got)
	}
	must(t, q.Received(3))
	if got := numbers(t, q); !slices.Equal(got, []int64{4}) {
		t.Errorf("reports %v wait, want 4", got)
	}
}

func TestNoNumberIsBelowTheCountOfArk(t *testing.T) {
	folder := t.TempDir()
	q := open(t, folder)
	must(t, q.Add(started()))
	must(t, q.Received(3))
	q = open(t, folder)
	must(t, q.Add(started()))
	if waiting, lost := q.Count(); waiting != 1 || lost != 1 {
		t.Errorf("%d wait and %d are lost", waiting, lost)
	}
	if q.Received(agentapi.HighestNumber+1) == nil {
		t.Error("Ark can count more reports than there are numbers")
	}
	if got := numbers(t, q); !slices.Equal(got, []int64{4}) {
		t.Errorf("reports %v wait, want 4", got)
	}
}

func TestARefusedReport(t *testing.T) {
	folder := t.TempDir()
	q := open(t, folder)
	must(t, q.Store([]agentapi.Order{{Number: 7, Kind: agentapi.InventoryScan}}))
	must(t, q.Add(started()))
	must(t, q.Add(agentapi.Report{Kind: agentapi.Done, Order: 7, At: time.Now().UTC(), Inventory: &agentapi.Inventory{Databases: []string{"unfit"}}}))
	must(t, q.Add(started()))
	must(t, q.Add(started()))
	refuse := func(want ...int64) {
		t.Helper()
		batch, err := q.Next()
		must(t, err)
		if got := numbers(t, q); !slices.Equal(got, want) {
			t.Fatalf("one request has the reports %v, want %v", got, want)
		}
		must(t, q.Refused(batch))
	}
	refuse(1, 2, 3, 4)
	if got := numbers(t, q); !slices.Equal(got, []int64{1}) {
		t.Fatalf("reports %v are sent after a refusal, want 1 alone", got)
	}
	must(t, q.Received(1))
	refuse(2)
	q = open(t, folder)
	batch, err := q.Next()
	must(t, err)
	if len(batch) != 3 || batch[0].Number != 2 || batch[0].Kind != agentapi.Failed || batch[0].Reason != unacceptable || batch[0].Order != 7 || batch[0].Inventory != nil {
		t.Errorf("instead of the refused report there is %+v", batch)
	}
	if waiting, lost := q.Count(); waiting != 3 || lost != 1 || len(q.Orders()) != 0 {
		t.Errorf("%d wait, %d are lost, orders %v", waiting, lost, q.Orders())
	}
	refuse(2, 3, 4)
	refuse(2)
	refuse(3)
	if waiting, lost := q.Count(); waiting != 1 || lost != 2 {
		t.Errorf("%d wait and %d are lost", waiting, lost)
	}
	if got := numbers(t, q); !slices.Equal(got, []int64{4}) {
		t.Errorf("reports %v wait, want 4", got)
	}
}

func TestAFileSystemWithoutRoomIsAProblem(t *testing.T) {
	if _, problem, err := Look("/proc"); err != nil || problem != agentapi.DiskFull {
		t.Errorf("a file system with 0 blocks has the problem %q, %v", problem, err)
	}
}
