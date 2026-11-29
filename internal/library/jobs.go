package library

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Job is a row of the jobs table.
type Job struct {
	ID         int64           `json:"id"`
	Type       string          `json:"type"`
	Status     string          `json:"status"`
	Progress   float64         `json:"progress"`
	Payload    json.RawMessage `json:"payload"`
	Error      string          `json:"error,omitempty"`
	CreatedAt  string          `json:"created_at"`
	StartedAt  string          `json:"started_at,omitempty"`
	FinishedAt string          `json:"finished_at,omitempty"`
}

func nowStr() string { return time.Now().UTC().Format(time.RFC3339) }

// MarkInterrupted fails any job left running by a previous run that was
// closed or unplugged mid scan.
func (s *Scanner) MarkInterrupted(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `
		UPDATE jobs SET status = 'failed', error = 'interrupted: DriveFlix was closed while this was running',
			finished_at = ? WHERE status IN ('queued', 'running')`, nowStr())
	return err
}

// StartJob begins a scan in the background and returns its job id. The
// scan stops when ctx is cancelled. It returns ErrBusy if a scan is running.
func (s *Scanner) StartJob(ctx context.Context) (int64, error) {
	if !s.busy.CompareAndSwap(false, true) {
		return 0, ErrBusy
	}
	now := nowStr()
	res, err := s.DB.ExecContext(ctx, `
		INSERT INTO jobs (type, status, created_at, started_at) VALUES ('scan', 'running', ?, ?)`, now, now)
	if err != nil {
		s.busy.Store(false)
		return 0, err
	}
	id, _ := res.LastInsertId()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer s.busy.Store(false)
		result, err := s.scan(ctx)
		payload, _ := json.Marshal(result)
		status, msg := "done", ""
		if err != nil {
			status, msg = "failed", err.Error()
			if errors.Is(err, context.Canceled) {
				msg = "interrupted: DriveFlix was closed while this was running"
			}
			s.log().Error("library scan failed", "err", err)
		}
		// Use a fresh context so the result is recorded even during shutdown.
		_, dbErr := s.DB.ExecContext(context.Background(), `
			UPDATE jobs SET status = ?, progress = 1, payload = ?, error = NULLIF(?, ''), finished_at = ?
			WHERE id = ?`, status, string(payload), msg, nowStr(), id)
		if dbErr != nil {
			s.log().Error("recording scan result", "err", dbErr)
		}
		// The scan itself is over: pictures and posters that follow must
		// not block the next scan (or the Scan now button).
		s.busy.Store(false)
		if err == nil && s.AfterScan != nil && ctx.Err() == nil {
			s.AfterScan(ctx)
		}
	}()
	return id, nil
}

// RunScheduled scans now and then every interval until ctx is cancelled.
// An interval of 0 scans only once.
func (s *Scanner) RunScheduled(ctx context.Context, every time.Duration) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		start := func() {
			if _, err := s.StartJob(ctx); err != nil && !errors.Is(err, ErrBusy) && ctx.Err() == nil {
				s.log().Error("could not start library scan", "err", err)
			}
		}
		start()
		if every <= 0 {
			return
		}
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				start()
			}
		}
	}()
}

// Wait blocks until background scans have stopped. Call it after
// cancelling their context and before closing the database.
func (s *Scanner) Wait() { s.wg.Wait() }

// RecentJobs returns the newest jobs first.
func (s *Scanner) RecentJobs(ctx context.Context, limit int) ([]Job, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, type, status, progress, payload, COALESCE(error, ''), created_at,
			COALESCE(started_at, ''), COALESCE(finished_at, '')
		FROM jobs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Job{}
	for rows.Next() {
		var j Job
		var payload string
		if err := rows.Scan(&j.ID, &j.Type, &j.Status, &j.Progress, &payload, &j.Error,
			&j.CreatedAt, &j.StartedAt, &j.FinishedAt); err != nil {
			return nil, err
		}
		j.Payload = json.RawMessage(payload)
		out = append(out, j)
	}
	return out, rows.Err()
}
