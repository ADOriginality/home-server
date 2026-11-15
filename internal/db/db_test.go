package db

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func openTemp(t *testing.T) (*DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "driveflix.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d, path
}

func TestFreshDatabaseMigrates(t *testing.T) {
	ctx := context.Background()
	d, _ := openTemp(t)
	applied, err := d.Migrate(ctx)
	if err != nil {
		t.Fatal(err)
	}
	all, _ := Migrations()
	if len(applied) != len(all) {
		t.Fatalf("applied %v, want %d migrations", applied, len(all))
	}
	// Re-running is a no-op.
	again, err := d.Migrate(ctx)
	if err != nil || len(again) != 0 {
		t.Fatalf("second migrate: %v %v", again, err)
	}
	v, _ := d.SchemaVersion(ctx)
	if v != all[len(all)-1].Version {
		t.Fatalf("schema version %d", v)
	}
	if err := d.IntegrityCheck(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestUsersTable(t *testing.T) {
	ctx := context.Background()
	d, _ := openTemp(t)
	if _, err := d.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	ins := `INSERT INTO users (username, password_hash, role) VALUES (?, ?, ?)`
	if _, err := d.ExecContext(ctx, ins, "anthony", "$argon2id$x", "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ExecContext(ctx, ins, "ANTHONY", "$argon2id$y", "viewer"); err == nil {
		t.Fatal("usernames must be unique ignoring case")
	}
	if _, err := d.ExecContext(ctx, ins, "guest", "h", "superuser"); err == nil {
		t.Fatal("unknown role accepted")
	}
	var canDL, disabled int
	var created string
	err := d.QueryRowContext(ctx, `SELECT can_download, disabled, created_at FROM users WHERE username = 'anthony'`).Scan(&canDL, &disabled, &created)
	if err != nil {
		t.Fatal(err)
	}
	if canDL != 1 || disabled != 0 || created == "" {
		t.Fatalf("defaults wrong: %d %d %q", canDL, disabled, created)
	}
}

func TestWALAndSynchronous(t *testing.T) {
	d, _ := openTemp(t)
	var mode string
	if err := d.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode = %q", mode)
	}
	var sync int
	if err := d.QueryRow("PRAGMA synchronous").Scan(&sync); err != nil {
		t.Fatal(err)
	}
	if sync != 1 { // NORMAL
		t.Fatalf("synchronous = %d, want 1 (NORMAL)", sync)
	}
}

func TestUpgradeFromEachPriorVersion(t *testing.T) {
	ctx := context.Background()
	all, err := Migrations()
	if err != nil {
		t.Fatal(err)
	}
	for i := range all {
		d, _ := openTemp(t)
		if _, err := d.migrate(ctx, all[:i]); err != nil {
			t.Fatalf("migrate to step %d: %v", i, err)
		}
		applied, err := d.migrate(ctx, all)
		if err != nil {
			t.Fatalf("upgrade from step %d: %v", i, err)
		}
		if len(applied) != len(all)-i {
			t.Fatalf("upgrade from step %d applied %v", i, applied)
		}
	}
}

func TestFailedMigrationRollsBack(t *testing.T) {
	ctx := context.Background()
	d, _ := openTemp(t)
	ms := []Migration{
		{Version: 1, Name: "0001_ok.sql", SQL: "CREATE TABLE a (id INTEGER);"},
		{Version: 2, Name: "0002_bad.sql", SQL: "CREATE TABLE b (id INTEGER); THIS IS NOT SQL;"},
	}
	if _, err := d.migrate(ctx, ms); err == nil {
		t.Fatal("expected failure")
	}
	v, _ := d.SchemaVersion(ctx)
	if v != 1 {
		t.Fatalf("schema version %d, want 1", v)
	}
	var n int
	d.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'b'`).Scan(&n)
	if n != 0 {
		t.Fatal("partial migration was not rolled back")
	}
}

func TestMigrationNaming(t *testing.T) {
	bad := fstest.MapFS{"m/users.sql": {Data: []byte("")}}
	if _, err := loadMigrations(bad, "m"); err == nil {
		t.Fatal("unnumbered migration accepted")
	}
	dup := fstest.MapFS{
		"m/0001_a.sql": {Data: []byte("")},
		"m/0001_b.sql": {Data: []byte("")},
	}
	if _, err := loadMigrations(dup, "m"); err == nil {
		t.Fatal("duplicate version accepted")
	}
}

func TestCloseCheckpointsWAL(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "driveflix.db")
	d, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path + "-wal"); err == nil && fi.Size() > 0 {
		t.Fatalf("WAL not checkpointed: %d bytes left", fi.Size())
	}
	// Data must survive reopening.
	d2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer d2.Close()
	v, err := d2.SchemaVersion(ctx)
	if err != nil || v == 0 {
		t.Fatalf("reopen: version %d err %v", v, err)
	}
}
