package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/adoriginality/home-server/internal/update"
)

// updateHandoff is filled in by run() so main can finish an update after
// the server has shut down cleanly.
var updateHandoff struct {
	exe      string
	args     []string
	port     int
	want     int    // build number the new program must report
	dataDir  string // for the note left after a rollback
	previous string
}

const rollbackNote = "update-rolled-back.txt"

// finishUpdate runs after the old server has stopped: it starts the new
// program and watches that it comes up. If it does not, the previous
// program is put back and started again, so a bad update never leaves
// DriveFlix off.
func finishUpdate() {
	h := updateHandoff
	if h.exe == "" {
		return
	}
	args := h.args
	if !slices.Contains(args, "--no-browser") && !slices.Contains(args, "-no-browser") {
		args = append(slices.Clone(args), "--no-browser")
	}
	health := fmt.Sprintf("http://127.0.0.1:%d/api/v1/health", h.port)
	child, err := startDetached(h.exe, args)
	if err == nil {
		// Stop waiting early if the new program quits before it answers.
		ctx, cancel := context.WithCancel(context.Background())
		exited := make(chan struct{})
		go func() { _ = child.Wait(); close(exited); cancel() }()
		ok := update.WaitHealthy(ctx, health, h.want, 90*time.Second)
		cancel()
		if ok {
			return // the new version is up; this old process is done
		}
		_ = child.Process.Kill()
		select {
		case <-exited:
		case <-time.After(10 * time.Second):
		}
		time.Sleep(time.Second) // let Windows release the file
	}
	// It did not start: undo.
	reason := "the new version did not start"
	if err != nil {
		reason = err.Error()
	}
	if rerr := update.Rollback(h.exe); rerr != nil {
		showMessage("DriveFlix update", "The update did not start and the previous version could not be put back: "+rerr.Error()+
			"\n\nRename DriveFlix.exe.old to DriveFlix.exe in the DriveFlix folder and start it again.", true)
		return
	}
	_ = os.WriteFile(filepath.Join(h.dataDir, rollbackNote),
		[]byte(fmt.Sprintf("The update to build %d did not start (%s), so DriveFlix went back to %s.", h.want, reason, h.previous)), 0o644)
	if _, err := startDetached(h.exe, args); err != nil {
		showMessage("DriveFlix update", "The update did not start and the previous version was put back. Start DriveFlix again from the drive.", true)
	}
}

// readRollbackNote returns (and removes) the note a failed update left.
func readRollbackNote(dataDir string) string {
	p := filepath.Join(dataDir, rollbackNote)
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	_ = os.Remove(p)
	return strings.TrimSpace(string(b))
}

// runUpdateChecks looks for a new version shortly after start and once a
// day after that. It only looks; installing waits for the admin's button.
func runUpdateChecks(ctx context.Context, m *update.Manager) {
	t := time.NewTimer(45 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.Check(ctx)
			t.Reset(24 * time.Hour)
		}
	}
}

func startDetached(exe string, args []string) (*exec.Cmd, error) {
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd, nil
}
