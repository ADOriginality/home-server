package db

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBackupPruneAndRecover(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "driveflix.db")
	backups := filepath.Join(dir, "backups")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	d.Migrate(ctx)
	d.Exec(`INSERT INTO users (username, password_hash, role) VALUES ('anthony', 'h', 'admin')`)
	base := time.Date(2026, 11, 1, 3, 0, 0, 0, time.UTC)
	for i := 0; i < 9; i++ {
		if _, err := d.Backup(ctx, backups, base.Add(time.Duration(i)*24*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	all, _ := Backups(backups)
	if len(all) != KeepBackups || filepath.Base(all[0]) != "driveflix-2026-11-09-030000.db" {
		t.Fatalf("backups %v", all)
	}
	if LastBackup(backups).IsZero() {
		t.Fatal("LastBackup zero")
	}
	d.Close()

	// Simulate a yanked drive: garbage over the database.
	f, _ := os.OpenFile(path, os.O_WRONLY, 0)
	f.WriteAt([]byte("this is not a sqlite page at all, it is damage"), 4096)
	f.WriteAt([]byte("garbage header!!"), 0)
	f.Close()

	used, err := Recover(ctx, path, backups, base.Add(10*24*time.Hour))
	if err != nil || used == "" {
		t.Fatalf("recover: %q %v", used, err)
	}
	d2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Close()
	if err := d2.IntegrityCheck(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	d2.QueryRow(`SELECT COUNT(*) FROM users WHERE username = 'anthony'`).Scan(&n)
	if n != 1 {
		t.Fatal("restored database lost the account")
	}
	matches, _ := filepath.Glob(path + ".damaged-*")
	if len(matches) == 0 {
		t.Fatal("damaged database was not kept aside")
	}
}

func TestRecoverWithoutBackups(t *testing.T) {
	used, err := Recover(context.Background(), filepath.Join(t.TempDir(), "x.db"), t.TempDir(), time.Now())
	if err != nil || used != "" {
		t.Fatalf("%q %v", used, err)
	}
}
