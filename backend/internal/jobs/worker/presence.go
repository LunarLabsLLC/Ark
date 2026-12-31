package worker

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
)

func directoryIn(dataDir string) string { return filepath.Join(dataDir, "workers") }

func (w *Worker) Register(ctx context.Context) error {
	if err := os.MkdirAll(w.directory, 0o700); err != nil {
		return fault.Wrap("make the directory of the workers", err)
	}
	lock, err := os.CreateTemp(w.directory, ".new-*")
	if err != nil {
		return fault.Wrap("make the file of this worker", err)
	}
	if _, err := lockFile(lock); err != nil {
		return errors.Join(fault.Wrap("lock the file of this worker", err), lock.Close())
	}
	if err := w.pool.QueryRow(ctx, `INSERT INTO workers DEFAULT VALUES RETURNING id::text`).Scan(&w.id); err != nil {
		return errors.Join(fault.Wrap("record this worker", err), lock.Close())
	}
	if err := os.Rename(lock.Name(), filepath.Join(w.directory, w.id)); err != nil {
		return errors.Join(fault.Wrap("name the file of this worker", err), lock.Close())
	}
	w.lock = lock
	return nil
}

func (w *Worker) recordGone(ctx context.Context) error {
	directory, err := os.OpenRoot(w.directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fault.Wrap("open the directory of the workers", err)
	}
	defer directory.Close()
	files, err := fs.ReadDir(directory.FS(), ".")
	if err != nil {
		return fault.Wrap("read the directory of the workers", err)
	}
	for _, file := range files {
		if validate.UUID(file.Name()) {
			err = errors.Join(err, w.recordIfGone(ctx, directory, file.Name()))
		}
	}
	return err
}

func (w *Worker) recordIfGone(ctx context.Context, directory *os.Root, id string) error {
	file, err := directory.Open(id)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fault.Wrap("open the file of a worker", err)
	}
	defer file.Close()
	if gone, err := lockFile(file); err != nil || !gone {
		return fault.Wrap("look whether a worker is gone", err)
	}
	if _, err := w.pool.Exec(ctx, `UPDATE workers SET gone_at = clock_timestamp() WHERE id = $1 AND gone_at IS NULL`, id); err != nil {
		return fault.Wrap("record that a worker is gone", err)
	}
	var recorded bool
	if err := w.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM workers WHERE id = $1)`, id).Scan(&recorded); err != nil {
		return fault.Wrap("read a worker that is gone", err)
	}
	if !recorded {
		return nil
	}
	if err := directory.Remove(id); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fault.Wrap("remove the file of a worker that is gone", err)
	}
	return nil
}

func lockFile(file *os.File) (locked bool, err error) {
	err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return false, nil
	}
	return err == nil, err
}
