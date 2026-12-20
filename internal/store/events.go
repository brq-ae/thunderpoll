package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
)

var ErrNotFound = errors.New("not found")

// A poll is ready, then open for answers, then shown. Hidden means finished,
// with the results taken off the screen again.
const (
	PhaseReady  = "ready"
	PhaseOpen   = "open"
	PhaseShown  = "shown"
	PhaseHidden = "hidden"
)

type Option struct {
	ID    int64
	Label string
}

type Poll struct {
	ID       int64
	Question string
	Live     bool
	Phase    string
	Options  []Option
}

type Event struct {
	ID      int64
	Title   string
	Lang    string
	Code    string
	Current int64
	Polls   []Poll
}

func (s *Store) CreateEvent(ctx context.Context, title, lang string, polls []Poll) (int64, error) {
	for range 20 {
		n, err := rand.Int(rand.Reader, big.NewInt(900000))
		if err != nil {
			return 0, err
		}
		id, err := s.createEvent(ctx, title, lang, fmt.Sprint(100000+n.Int64()), polls)
		if err != nil && strings.Contains(err.Error(), "events.code") {
			continue // that number is already in use
		}
		return id, err
	}
	return 0, errors.New("no free join number found")
}

func (s *Store) createEvent(ctx context.Context, title, lang, code string, polls []Poll) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "INSERT INTO events (title, lang, code, created_at) VALUES (?, ?, ?, ?)", title, lang, code, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	for _, p := range polls {
		if err := addPoll(ctx, tx, id, p); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

func (s *Store) AddPoll(ctx context.Context, event int64, p Poll) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := addPoll(ctx, tx, event, p); err != nil {
		return err
	}
	return tx.Commit()
}

func addPoll(ctx context.Context, tx *sql.Tx, event int64, p Poll) error {
	res, err := tx.ExecContext(ctx, `INSERT INTO polls (event_id, position, question, live)
		SELECT ?1, coalesce(max(position), 0) + 1, ?2, ?3 FROM polls WHERE event_id = ?1`, event, p.Question, p.Live)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	for i, o := range p.Options {
		if _, err := tx.ExecContext(ctx, "INSERT INTO options (poll_id, position, label) VALUES (?, ?, ?)", id, i+1, o.Label); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) LatestEvent(ctx context.Context) (int64, error) {
	return s.findEvent(ctx, "SELECT id FROM events ORDER BY id DESC LIMIT 1")
}

func (s *Store) EventByCode(ctx context.Context, code string) (int64, error) {
	return s.findEvent(ctx, "SELECT id FROM events WHERE code = ?", code)
}

func (s *Store) findEvent(ctx context.Context, query string, args ...any) (id int64, err error) {
	err = s.db.QueryRowContext(ctx, query, args...).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return id, err
}

func (s *Store) LoadEvent(ctx context.Context, id int64) (Event, error) {
	e := Event{ID: id}
	err := s.db.QueryRowContext(ctx, "SELECT title, lang, code, current_poll FROM events WHERE id = ?", id).Scan(&e.Title, &e.Lang, &e.Code, &e.Current)
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	} else if err != nil {
		return e, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT p.id, p.question, p.live, p.phase, o.id, o.label
		FROM polls p JOIN options o ON o.poll_id = p.id WHERE p.event_id = ? ORDER BY p.position, o.position`, id)
	if err != nil {
		return e, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Poll
		var o Option
		if err := rows.Scan(&p.ID, &p.Question, &p.Live, &p.Phase, &o.ID, &o.Label); err != nil {
			return e, err
		}
		if n := len(e.Polls); n == 0 || e.Polls[n-1].ID != p.ID {
			e.Polls = append(e.Polls, p)
		}
		last := &e.Polls[len(e.Polls)-1]
		last.Options = append(last.Options, o)
	}
	return e, rows.Err()
}

// Move changes a poll's phase and which poll is on screen, together or not at
// all. It reports false if the poll was not in the expected phase.
func (s *Store) Move(ctx context.Context, event, poll int64, from, to string, current int64) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE polls SET phase = ? WHERE id = ? AND event_id = ? AND phase = ?", to, poll, event, from)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE events SET current_poll = ? WHERE id = ?", current, event); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (s *Store) Counts(ctx context.Context, poll int64) (map[int64]int, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT option_id, count(*) FROM votes WHERE poll_id = ? GROUP BY option_id", poll)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[int64]int{}
	for rows.Next() {
		var id int64
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		counts[id] = n
	}
	return counts, rows.Err()
}

// Choice is a person's saved answer; both numbers are zero if there is none.
func (s *Store) Choice(ctx context.Context, poll int64, who []byte) (option, seq int64, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT option_id, seq FROM votes WHERE poll_id = ? AND participant = ?", poll, who).Scan(&option, &seq)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return option, seq, err
}

func (s *Store) AddHostSession(ctx context.Context, token []byte, until time.Time) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM host_sessions WHERE expires_at < ?", time.Now().Unix()); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO host_sessions (token, expires_at) VALUES (?, ?)", token, until.Unix())
	return err
}

func (s *Store) HostSession(ctx context.Context, token []byte) (ok bool, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM host_sessions WHERE token = ? AND expires_at > ?)", token, time.Now().Unix()).Scan(&ok)
	return ok, err
}
