package queue

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/LunarLabsLLC/Ark/agent/internal/disk"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

const (
	MostReports = 1000
	MostBytes   = 16 << 20

	stateFile    = "queue.json"
	reportFolder = "reports"
	reportSuffix = ".json"
	digits       = 20
	batchBytes   = agentapi.LargestBody - 16<<10

	unacceptable = "report_refused"
)

type state struct {
	LastOrder  int64            `json:"last_order"`
	Open       []agentapi.Order `json:"open"`
	LastReport int64            `json:"last_report"`
	Lost       int64            `json:"lost"`
}

type kept struct {
	number int64
	order  int64
	size   int
}

type Queue struct {
	mu     sync.Mutex
	folder string
	state  state
	kept   []kept
	bytes  int
	alone  int64
	fresh  chan struct{}
}

func Open(folder string) (*Queue, error) {
	q := &Queue{folder: folder, fresh: make(chan struct{}, 1)}
	if err := disk.Read(filepath.Join(folder, stateFile), &q.state); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(folder, reportFolder), 0o700); err != nil {
		return nil, err
	}
	files, err := os.ReadDir(filepath.Join(folder, reportFolder))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		name, whole := strings.CutSuffix(file.Name(), reportSuffix)
		number, err := strconv.ParseInt(name, 10, 64)
		if !whole || err != nil || number <= q.state.LastReport {
			if err := os.Remove(filepath.Join(folder, reportFolder, file.Name())); err != nil {
				return nil, err
			}
			continue
		}
		raw, err := os.ReadFile(q.path(number))
		if err != nil {
			return nil, err
		}
		var report agentapi.Report
		if err := json.Unmarshal(raw, &report); err != nil {
			return nil, err
		}
		q.kept, q.bytes = append(q.kept, kept{number, report.Order, len(raw)}), q.bytes+len(raw)
	}
	q.state.Open = slices.DeleteFunc(q.state.Open, func(order agentapi.Order) bool {
		return slices.ContainsFunc(q.kept, func(k kept) bool { return k.order == order.Number })
	})
	return q, nil
}

func (q *Queue) path(number int64) string {
	name := strconv.FormatInt(number, 10)
	return filepath.Join(q.folder, reportFolder, strings.Repeat("0", digits-len(name))+name+reportSuffix)
}

func (q *Queue) save(next state) error {
	if err := disk.Write(filepath.Join(q.folder, stateFile), next); err != nil {
		return err
	}
	q.state = next
	return nil
}

func Follow(folder string, order, report int64) error {
	q, err := Open(folder)
	if err != nil {
		return err
	}
	next := q.state
	next.Open, next.LastOrder, next.LastReport, next.Lost = nil, max(next.LastOrder, order), max(q.last(), report), 0
	if err := q.save(next); err != nil {
		return err
	}
	return q.forget(next.LastReport)
}

func (q *Queue) last() int64 {
	if len(q.kept) == 0 {
		return q.state.LastReport
	}
	return q.kept[len(q.kept)-1].number
}

func full(reports, bytes int) bool { return reports >= MostReports || bytes >= MostBytes }

func problem(folder string, reports, bytes int) string {
	if full(reports, bytes) {
		return agentapi.QueueFull
	}
	if !disk.HasRoom(folder) {
		return agentapi.DiskFull
	}
	return ""
}

func (q *Queue) Problem() string {
	q.mu.Lock()
	defer q.mu.Unlock()
	return problem(q.folder, len(q.kept), q.bytes)
}

func Look(folder string) (waiting int, trouble string, err error) {
	files, err := filepath.Glob(filepath.Join(folder, reportFolder, "*"+reportSuffix))
	if err != nil {
		return 0, "", err
	}
	bytes := 0
	for _, file := range files {
		info, err := os.Stat(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return 0, "", err
		}
		waiting, bytes = waiting+1, bytes+int(info.Size())
	}
	return waiting, problem(folder, waiting, bytes), nil
}

func (q *Queue) Count() (waiting int, lost int64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.kept), q.state.Lost
}

func (q *Queue) LastOrder() int64 {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.state.LastOrder
}

func (q *Queue) Store(orders []agentapi.Order) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	next := q.state
	next.Open = slices.Clone(next.Open)
	for _, order := range orders {
		if order.Number > next.LastOrder {
			next.Open, next.LastOrder = append(next.Open, order), order.Number
		}
	}
	if next.LastOrder == q.state.LastOrder {
		return nil
	}
	return q.save(next)
}

func (q *Queue) Orders() []agentapi.Order {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.Clone(q.state.Open)
}

func (q *Queue) Ring() {
	select {
	case q.fresh <- struct{}{}:
	default:
	}
}

func (q *Queue) Fresh() <-chan struct{} { return q.fresh }

func (q *Queue) Add(report agentapi.Report) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	report.Number = q.last() + 1
	raw, err := json.Marshal(report)
	if err != nil {
		return err
	}
	if full(len(q.kept), q.bytes) {
		err = errors.New("the queue of reports is full")
	} else {
		err = disk.WriteRaw(q.path(report.Number), raw)
	}
	if err != nil {
		if report.Order == 0 {
			q.state.Lost++
			_ = q.save(q.state)
		}
		return err
	}
	q.kept, q.bytes = append(q.kept, kept{report.Number, report.Order, len(raw)}), q.bytes+len(raw)
	q.Ring()
	if report.Order == 0 {
		return nil
	}
	next := q.state
	next.Open = slices.DeleteFunc(slices.Clone(next.Open), func(order agentapi.Order) bool { return order.Number == report.Order })
	if err := q.save(next); err != nil {
		q.state = next
	}
	return nil
}

func (q *Queue) Next() ([]agentapi.Report, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	batch, size := []agentapi.Report{}, 0
	for _, k := range q.kept {
		if size += k.size; len(batch) == agentapi.MostReports || len(batch) > 0 && (size > batchBytes || k.number <= q.alone) {
			break
		}
		var report agentapi.Report
		if err := disk.Read(q.path(k.number), &report); err != nil {
			return nil, err
		}
		batch = append(batch, report)
	}
	return batch, nil
}

func (q *Queue) Received(last int64) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if last > max(q.last(), agentapi.HighestNumber) {
		return errors.New("the count of Ark is higher than a machine can reach")
	}
	if last > q.state.LastReport {
		next := q.state
		next.LastReport = last
		if last > q.last() {
			next.Lost += int64(len(q.kept))
		}
		if err := q.save(next); err != nil {
			return err
		}
	}
	return q.forget(last)
}

func (q *Queue) Refused(batch []agentapi.Report) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(batch) > 1 {
		q.alone = batch[len(batch)-1].Number
		return nil
	}
	if len(batch) == 0 || len(q.kept) == 0 || q.kept[0].number != batch[0].Number {
		return nil
	}
	report := batch[0]
	if report.Reason == unacceptable {
		return q.forget(report.Number)
	}
	if report.Order > 0 {
		raw, err := json.Marshal(agentapi.Report{Number: report.Number, Kind: agentapi.Failed, At: report.At, Order: report.Order, Reason: unacceptable})
		if err != nil {
			return err
		}
		if err := disk.WriteRaw(q.path(report.Number), raw); err != nil {
			return err
		}
		q.bytes += len(raw) - q.kept[0].size
		q.kept[0].size = len(raw)
	} else if err := q.forget(report.Number); err != nil {
		return err
	}
	q.state.Lost++
	return q.save(q.state)
}

func (q *Queue) forget(last int64) error {
	for len(q.kept) > 0 && q.kept[0].number <= last {
		if err := os.Remove(q.path(q.kept[0].number)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		q.bytes -= q.kept[0].size
		q.kept = q.kept[1:]
	}
	return nil
}
