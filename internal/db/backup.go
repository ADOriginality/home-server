package db

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// KeepBackups is how many nightly copies are kept in data/backups.
const KeepBackups = 7

const backupPrefix = "driveflix-"

// Backup writes a consistent copy of the database to dir with VACUUM INTO,
// named by date, and prunes old copies. It returns the new file's path.
func (d *DB) Backup(ctx context.Context, dir string, now time.Time) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := filepath.Join(dir, backupPrefix+now.Format("2006-01-02-150405")+".db")
	tmp := name + ".tmp"
	os.Remove(tmp)
	if _, err := d.ExecContext(ctx, `VACUUM INTO ?`, tmp); err != nil {
		os.Remove(tmp)
		return "", fmt.Errorf("backup: %w", err)
	}
	if err := os.Rename(tmp, name); err != nil {
		return "", err
	}
	return name, PruneBackups(dir, KeepBackups)
}

// Backups lists backup files, newest first.
func Backups(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() && strings.HasPrefix(n, backupPrefix) && strings.HasSuffix(n, ".db") {
			out = append(out, filepath.Join(dir, n))
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out, nil
}

// PruneBackups deletes all but the newest keep backups.
func PruneBackups(dir string, keep int) error {
	all, err := Backups(dir)
	if err != nil {
		return err
	}
	for i, p := range all {
		if i >= keep {
			if err := os.Remove(p); err != nil {
				return err
			}
		}
	}
	return nil
}

// LastBackup returns the time of the newest backup (zero if none).
func LastBackup(dir string) time.Time {
	all, _ := Backups(dir)
	if len(all) == 0 {
		return time.Time{}
	}
	fi, err := os.Stat(all[0])
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}

// Recover is called when the database fails its integrity check (usually
// after the drive was unplugged mid write). It moves the damaged file aside
// and copies in the newest backup that passes its own integrity check.
// It returns the backup used, or "" if none was usable.
func Recover(ctx context.Context, path, backupDir string, now time.Time) (string, error) {
	backups, err := Backups(backupDir)
	if err != nil {
		return "", err
	}
	for _, b := range backups {
		bdb, err := Open(b)
		if err != nil {
			continue
		}
		ok := bdb.IntegrityCheck(ctx) == nil
		bdb.DB.Close() // plain close: never checkpoint into a backup
		os.Remove(b + "-wal")
		os.Remove(b + "-shm")
		if !ok {
			continue
		}
		aside := fmt.Sprintf("%s.damaged-%s", path, now.Format("20060102-150405"))
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if _, err := os.Stat(path + suffix); err == nil {
				if err := os.Rename(path+suffix, aside+suffix); err != nil {
					return "", err
				}
			}
		}
		raw, err := os.ReadFile(b)
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			return "", err
		}
		return b, nil
	}
	return "", nil
}
