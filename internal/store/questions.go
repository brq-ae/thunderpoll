package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// How the audience may ask questions.
const (
	QAClosed  = "closed"
	QAOpen    = "open"    // questions appear at once
	QAApprove = "approve" // the host or the helper approves each one
)

// The states of a question.
const (
	Waiting = "waiting"
	Shown   = "live"
	Gone    = "hidden"
)

// MaxAsked is how many questions one person may send to one event.
const MaxAsked = 20

var ErrTooMany = errors.New("that person has asked enough")

type Question struct {
	ID        int64
	Who       []byte
	Text      string
	Name      string
	State     string
	Held      bool
	Suggested bool
	Likes     int
	At        int64
}

func (s *Store) Questions(ctx context.Context, event int64) ([]Question, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, participant, text, name, state, held, suggested, likes, at FROM questions WHERE event_id = ? ORDER BY id", event)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Question
	for rows.Next() {
		var q Question
		if err := rows.Scan(&q.ID, &q.Who, &q.Text, &q.Name, &q.State, &q.Held, &q.Suggested, &q.Likes, &q.At); err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// Likes lists who liked which question, for an event that is running.
func (s *Store) Likes(ctx context.Context, event int64) (map[string]map[int64]bool, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT l.question_id, l.participant FROM likes l JOIN questions q ON q.id = l.question_id WHERE q.event_id = ?", event)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[int64]bool{}
	for rows.Next() {
		var id int64
		var who []byte
		if err := rows.Scan(&id, &who); err != nil {
			return nil, err
		}
		if out[string(who)] == nil {
			out[string(who)] = map[int64]bool{}
		}
		out[string(who)][id] = true
	}
	return out, rows.Err()
}

// Ask saves a question, while the event is live and questions are open.
func (s *Store) Ask(ctx context.Context, event int64, q Question) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var asked int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM questions WHERE event_id = ? AND participant = ?", event, q.Who).Scan(&asked); err != nil {
		return 0, err
	}
	if asked >= MaxAsked {
		return 0, ErrTooMany
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO questions (event_id, participant, text, name, state, held, at)
		SELECT id, ?2, ?3, ?4, ?5, ?6, ?7 FROM events WHERE id = ?1 AND state = 'live' AND qa <> 'closed'`, event, q.Who, q.Text, q.Name, q.State, q.Held, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	if err := one(res, nil); err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// Like adds or takes back one person's like of a question that everyone sees.
func (s *Store) Like(ctx context.Context, event, question int64, who []byte, like bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var ok bool
	err = tx.QueryRowContext(ctx, "SELECT 1 FROM questions q JOIN events e ON e.id = q.event_id WHERE q.id = ? AND q.event_id = ? AND q.state = 'live' AND e.state = 'live'", question, event).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	q := "INSERT INTO likes (question_id, participant) VALUES (?, ?) ON CONFLICT DO NOTHING"
	if !like {
		q = "DELETE FROM likes WHERE question_id = ? AND participant = ?"
	}
	if _, err := tx.ExecContext(ctx, q, question, who); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE questions SET likes = (SELECT count(*) FROM likes WHERE question_id = ?1) WHERE id = ?1", question); err != nil {
		return err
	}
	return tx.Commit()
}

// Moderate changes a question of a live event: its state, and whether the
// helper suggests it.
func (s *Store) Moderate(ctx context.Context, event, question int64, state string, suggested bool) error {
	return s.live(ctx, event, func(tx *sql.Tx) error {
		if err := one(tx.ExecContext(ctx, "UPDATE questions SET state = ?, suggested = ? WHERE id = ? AND event_id = ?", state, suggested, question, event)); err != nil {
			return err
		}
		// A hidden question also leaves the screen.
		_, err := tx.ExecContext(ctx, "UPDATE events SET on_screen = 0 WHERE id = ? AND on_screen = ? AND ? <> 'live'", event, question, state)
		return err
	})
}

func (s *Store) SetQA(ctx context.Context, event int64, mode string) error {
	return s.live(ctx, event, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, "UPDATE events SET qa = ?, on_screen = iif(? = 'closed', 0, on_screen) WHERE id = ?", mode, mode, event))
	})
}

// ShowQuestion puts a question big on the screen, or takes it off with 0.
func (s *Store) ShowQuestion(ctx context.Context, event, question int64) error {
	return s.live(ctx, event, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `UPDATE events SET on_screen = ?1 WHERE id = ?2 AND
			(?1 = 0 OR EXISTS (SELECT 1 FROM questions WHERE id = ?1 AND event_id = ?2 AND state = 'live'))`, question, event))
	})
}

// SetHelper gives the event a new helper link, or none with "".
func (s *Store) SetHelper(ctx context.Context, event int64, token string) error {
	return s.live(ctx, event, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, "UPDATE events SET helper = ? WHERE id = ?", token, event))
	})
}

// EventByHelper finds the live event a helper link belongs to.
func (s *Store) EventByHelper(ctx context.Context, token string) (id int64, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT id FROM events WHERE helper = ? AND helper <> '' AND state = 'live' AND deleted_at = 0", token).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return id, err
}

// live runs a change to an event that is running.
func (s *Store) live(ctx context.Context, event int64, change func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := one(tx.ExecContext(ctx, "UPDATE events SET active_at = ? WHERE id = ? AND state = 'live'", time.Now().Unix(), event)); err != nil {
		return err
	}
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit()
}
