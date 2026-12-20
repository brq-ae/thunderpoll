package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func files(bodies ...string) fstest.MapFS {
	m := fstest.MapFS{}
	for i, b := range bodies {
		m["000"+string(rune('1'+i))+"_x.sql"] = &fstest.MapFile{Data: []byte(b)}
	}
	return m
}

const first = "CREATE TABLE notes (body TEXT NOT NULL) STRICT;"

func TestRealMigrationsOpenTwice(t *testing.T) {
	// A space and a question mark catch a wrongly built database address.
	dir := filepath.Join(t.TempDir(), "my data?")
	for range 2 {
		s, err := Open(context.Background(), dir)
		if err != nil {
			t.Fatal(err)
		}
		var mode string
		var sync, keys int
		if err := s.db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
			t.Fatalf("journal mode = %q, %v", mode, err)
		}
		if err := s.db.QueryRow("PRAGMA synchronous").Scan(&sync); err != nil || sync != 2 {
			t.Fatalf("synchronous = %d, %v", sync, err)
		}
		if err := s.db.QueryRow("PRAGMA foreign_keys").Scan(&keys); err != nil || keys != 1 {
			t.Fatalf("foreign keys = %d, %v", keys, err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if found, _ := filepath.Glob(filepath.Join(dir, "thunderpoll.db")); len(found) != 1 {
		t.Fatal("the database is not inside the data folder")
	}
}

// Data made by v0.1.0, which had no accounts, must survive the update.
func TestUpdateFromTheFirstRelease(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	old := fstest.MapFS{}
	for _, n := range []string{"0001_settings.sql", "0002_events.sql"} {
		b, err := embedded.ReadFile("migrations/" + n)
		if err != nil {
			t.Fatal(err)
		}
		old[n] = &fstest.MapFile{Data: b}
	}
	s, err := open(ctx, dir, old)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`
		INSERT INTO events (id, title, lang, code, current_poll, created_at) VALUES (1, 'قديمة', 'ar', '111111', 1, 100), (2, 'New', 'en', '222222', 2, 200);
		INSERT INTO polls (id, event_id, position, question, phase) VALUES (1, 1, 1, 'س؟', 'open'), (2, 2, 1, 'Q?', 'open');
		INSERT INTO options (id, poll_id, position, label) VALUES (1, 1, 1, 'أ'), (2, 1, 2, 'ب'), (3, 2, 1, 'a'), (4, 2, 2, 'b');
		INSERT INTO votes VALUES (1, x'01', 2, 5), (2, x'01', 4, 5);
		INSERT INTO host_sessions VALUES (x'02', 9999999999)`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = Open(ctx, dir); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if c, err := s.Counts(ctx, 1); err != nil || c[2] != 1 {
		t.Fatalf("old votes = %v, %v", c, err)
	}
	if o, err := s.Choice(ctx, 1, []byte{1}); err != nil || o.Option != 0 {
		t.Errorf("a finished event still knows who answered: %+v, %v", o, err)
	}
	if o, err := s.Choice(ctx, 2, []byte{1}); err != nil || o.Option != 4 {
		t.Errorf("the running event forgot an answer: %+v, %v", o, err)
	}
	if yes, err := s.HasUsers(ctx); err != nil || yes {
		t.Fatalf("users = %v, %v", yes, err)
	}
	owner, err := s.CreateFirstUser(ctx, "Samir", "samir", "x")
	if err != nil {
		t.Fatal(err)
	}
	cards, err := s.Events(ctx, owner)
	if err != nil || len(cards) != 2 || cards[0].State != Live || cards[1].State != Ended || cards[1].Title != "قديمة" {
		t.Fatalf("events = %+v, %v", cards, err)
	}
	if b, _ := filepath.Glob(filepath.Join(dir, "backups", "*.db")); len(b) != 1 {
		t.Fatalf("backups = %v", b)
	}
}

func TestUpdateKeepsDataAndBacksUpFirst(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	s, err := open(ctx, dir, files(first))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("INSERT INTO notes VALUES ('مرحبا'), ('hello')"); err != nil {
		t.Fatal(err)
	}
	s.Close()

	s, err = open(ctx, dir, files(first, "ALTER TABLE notes ADD COLUMN stars INTEGER NOT NULL DEFAULT 0;"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM notes WHERE stars = 0 AND body IN ('مرحبا','hello')").Scan(&n); err != nil || n != 2 {
		t.Fatalf("rows after update = %d, %v", n, err)
	}
	backups, _ := filepath.Glob(filepath.Join(dir, "backups", "*.db"))
	if len(backups) != 1 {
		t.Fatalf("backups = %v, want one", backups)
	}
	if _, err := s.db.Exec("ATTACH ? AS old", backups[0]); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow("SELECT count(*) FROM old.notes").Scan(&n); err != nil || n != 2 {
		t.Fatalf("rows in backup = %d, %v", n, err)
	}
}

func TestFailedUpdateChangesNothing(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	s, err := open(ctx, dir, files(first))
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = open(ctx, dir, files(first, "CREATE TABLE half (x TEXT); SELECT * FROM missing;")); err == nil {
		s.Close()
		t.Fatal("a broken update was accepted")
	}
	if s, err = open(ctx, dir, files(first)); err != nil {
		t.Fatalf("the old version no longer opens the data: %v", err)
	}
	defer s.Close()
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name = 'half'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("half-finished tables = %d, %v", n, err)
	}
}

func TestNewerDataIsRefused(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	s, err := open(ctx, dir, files(first, "CREATE TABLE later (x TEXT);"))
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = open(ctx, dir, files(first)); err == nil {
		s.Close()
		t.Fatal("an older app opened newer data")
	} else if !strings.Contains(err.Error(), "newer version") {
		t.Fatalf("unclear error: %v", err)
	}
}
