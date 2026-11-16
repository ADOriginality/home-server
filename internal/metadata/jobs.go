package metadata

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// StartJob runs Run in the background, recording it in the jobs table. It
// is a no-op without an API key, and returns ErrBusy if a run is going.
func (w *Worker) StartJob(ctx context.Context) (int64, error) {
	if !w.Enabled() {
		return 0, ErrNoKey
	}
	if w.busy.Load() {
		return 0, ErrBusy
	}
	now := time.Now().UTC().Format(time.RFC3339)
	r, err := w.DB.ExecContext(ctx, `INSERT INTO jobs (type, status, created_at, started_at)
		VALUES ('metadata', 'running', ?, ?)`, now, now)
	if err != nil {
		return 0, err
	}
	id, _ := r.LastInsertId()
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		res, err := w.Run(ctx)
		status, msg := "done", ""
		if err != nil {
			status, msg = "failed", err.Error()
			if errors.Is(err, context.Canceled) {
				msg = "interrupted: DriveFlix was closed while this was running"
			}
		}
		payload, _ := json.Marshal(res)
		_, _ = w.DB.ExecContext(context.Background(), `UPDATE jobs SET status = ?, progress = 1, payload = ?,
			error = NULLIF(?, ''), finished_at = ? WHERE id = ?`,
			status, string(payload), msg, time.Now().UTC().Format(time.RFC3339), id)
	}()
	return id, nil
}

// Busy reports whether a metadata run is going.
func (w *Worker) Busy() bool { return w.busy.Load() }

// Wait blocks until background metadata jobs have finished.
func (w *Worker) Wait() { w.wg.Wait() }
