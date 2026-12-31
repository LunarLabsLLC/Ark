package worker

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	"github.com/LunarLabsLLC/Ark/backend/internal/jobs/queue"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
)

const (
	AtOnce       = 2
	KeptFree     = 1
	betweenLooks = time.Second
	longestLook  = 10 * time.Second
)

type Bell chan struct{}

func NewBell() Bell { return make(Bell, AtOnce+KeptFree) }

func (b Bell) Ring() {
	for range cap(b) {
		select {
		case b <- struct{}{}:
		default:
			return
		}
	}
}

type Worker struct {
	pool      *pgxpool.Pool
	queue     *queue.Queue
	programs  queue.Programs
	bell      Bell
	directory string
	log       *slog.Logger
	id        string
	lock      *os.File
}

func New(pool *pgxpool.Pool, programs queue.Programs, bell Bell, dataDir string, log *slog.Logger) *Worker {
	return &Worker{pool: pool, queue: queue.New(pool, programs), programs: programs, bell: bell, directory: directoryIn(dataDir), log: log}
}

func (w *Worker) Work(ctx context.Context) error {
	defer func() { _ = w.lock.Close() }()
	group, ctx := errgroup.WithContext(ctx)
	for slot := range AtOnce + KeptFree {
		leastPriority := 0
		if slot >= AtOnce {
			leastPriority = queue.ForRestores
		}
		group.Go(func() error { return w.keepTaking(ctx, leastPriority) })
	}
	return group.Wait()
}

func (w *Worker) keepTaking(ctx context.Context, leastPriority int) error {
	for ctx.Err() == nil {
		attempt, err := w.queue.Take(ctx, w.id, leastPriority)
		if errors.Is(err, queue.ErrGone) {
			return err
		}
		if err != nil && ctx.Err() == nil {
			w.log.ErrorContext(ctx, "no job can be taken", "cause", fault.Describe(err))
		}
		if attempt != nil && (err == nil || w.began(ctx, attempt)) {
			w.programs[attempt.Kind].Run(ctx, attempt)
			continue
		}
		select {
		case <-ctx.Done():
		case <-w.bell:
		case <-time.After(betweenLooks):
		}
	}
	return nil
}

func (w *Worker) began(ctx context.Context, attempt *queue.Attempt) bool {
	for {
		stopping := ctx.Err() != nil
		look, cancel := context.WithTimeout(context.WithoutCancel(ctx), longestLook)
		began, err := w.queue.Began(look, attempt)
		cancel()
		if err == nil || stopping {
			return began
		}
		w.log.ErrorContext(ctx, "it is not known yet whether a job was taken", "job", attempt.ID, "cause", fault.Describe(err))
		select {
		case <-ctx.Done():
		case <-time.After(betweenLooks):
		}
	}
}

func (w *Worker) Sweep(ctx context.Context) error {
	return errors.Join(w.queue.EndLost(ctx), w.queue.EndExpired(ctx), w.recordGone(ctx), w.queue.ReleaseGone(ctx))
}
