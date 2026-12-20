// Package store keeps everything in one SQLite file inside the data folder.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // written in Go, so the app stays one self-contained file
)

//go:embed migrations/*.sql
var embedded embed.FS

type Store struct {
	db    *sql.DB
	votes chan voteJob
	quit  chan struct{}
	done  chan struct{}
}

func Open(ctx context.Context, dir string) (*Store, error) {
	migrations, err := fs.Sub(embedded, "migrations")
	if err != nil {
		return nil, err
	}
	return open(ctx, dir, migrations)
}

func open(ctx context.Context, dir string, migrations fs.FS) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("creating the data folder: %w", err)
	}
	abs, err := filepath.Abs(filepath.Join(dir, "thunderpoll.db"))
	if err != nil {
		return nil, err
	}
	// synchronous(FULL): an answer reported as saved must survive a power cut.
	q := url.Values{"_txlock": {"immediate"}, "_pragma": {"busy_timeout(5000)", "journal_mode(WAL)", "synchronous(FULL)", "foreign_keys(ON)"}}
	dsn := url.URL{Scheme: "file", Path: abs, RawQuery: q.Encode()}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, votes: make(chan voteJob, 500), quit: make(chan struct{}), done: make(chan struct{})}
	if err := s.migrate(ctx, dir, migrations); err != nil {
		return nil, errors.Join(fmt.Errorf("opening the database: %w", err), db.Close())
	}
	go s.saveVotes()
	return s, nil
}

// Close waits for votes being written. Call it once, after the server stops.
func (s *Store) Close() error {
	close(s.quit)
	<-s.done
	return s.db.Close()
}

func (s *Store) Ping(ctx context.Context) error {
	var one int
	return s.db.QueryRowContext(ctx, "SELECT 1").Scan(&one)
}

func (s *Store) migrate(ctx context.Context, dir string, migrations fs.FS) error {
	names, err := fs.Glob(migrations, "*.sql")
	if err != nil {
		return err
	}
	var have int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&have); err != nil {
		return err
	}
	if have > len(names) {
		return fmt.Errorf("this data was saved by a newer version of Thunderpoll (%d, this version knows %d); please update the app", have, len(names))
	}
	if have == len(names) {
		return nil
	}
	if have > 0 {
		if err := s.backup(ctx, dir, have); err != nil {
			return fmt.Errorf("backing up before the update: %w", err)
		}
	}
	for i := have; i < len(names); i++ {
		body, err := fs.ReadFile(migrations, names[i])
		if err != nil {
			return err
		}
		if err := s.apply(ctx, i+1, string(body)); err != nil {
			return fmt.Errorf("%s: %w", names[i], err)
		}
	}
	return nil
}

// apply runs one migration completely or not at all.
func (s *Store) apply(ctx context.Context, version int, body string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, body); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) backup(ctx context.Context, dir string, version int) error {
	folder := filepath.Join(dir, "backups")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	name := fmt.Sprintf("before-update-v%d-%s.db", version, time.Now().UTC().Format("20060102-150405.000"))
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", filepath.Join(folder, name))
	return err
}
