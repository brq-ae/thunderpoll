package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"time"
)

// KeepDeleted is how long a deleted question can be brought back.
const KeepDeleted = 24 * time.Hour

// binned is what the bin keeps of a question: only the host's own words.
type binned struct {
	Question string   `json:"question"`
	Live     bool     `json:"live,omitempty"`
	Kind     string   `json:"kind"`
	Seconds  int      `json:"seconds,omitempty"`
	Strict   bool     `json:"strict,omitempty"`
	Low      string   `json:"low,omitempty"`
	High     string   `json:"high,omitempty"`
	Options  []string `json:"options,omitempty"`
	Correct  int      `json:"correct"` // the place of the right answer, or -1
}

func bin(p Poll) binned {
	b := binned{Question: p.Question, Live: p.Live, Kind: p.Kind, Seconds: p.Seconds, Strict: p.Strict, Low: p.Low, High: p.High, Correct: -1}
	for i, o := range p.Options {
		b.Options = append(b.Options, o.Label)
		if o.Correct {
			b.Correct = i
		}
	}
	return b
}

func (b binned) poll() Poll {
	p := Poll{Question: b.Question, Live: b.Live, Kind: b.Kind, Seconds: b.Seconds, Strict: b.Strict, Low: b.Low, High: b.High}
	for i, label := range b.Options {
		p.Options = append(p.Options, Option{Label: label, Correct: i == b.Correct})
	}
	return p
}

// Version is a short fingerprint of what the host wrote. Undo on one device
// compares it, so it never overwrites a newer change made on another.
func (p Poll) Version() string {
	b := bin(p)
	if b.Kind == "" {
		b.Kind = KindChoice
	}
	data, _ := json.Marshal(b)
	h := fnv.New64a()
	h.Write(data)
	return fmt.Sprintf("%x", h.Sum64())
}

// DeletePoll takes out a question that has not been asked, and keeps it in the
// bin. It returns the bin entry, to bring it back with.
func (s *Store) DeletePoll(ctx context.Context, event, poll int64) (kept int64, err error) {
	err = s.edit(ctx, event, func(tx *sql.Tx) error {
		p := Poll{ID: poll}
		var at int
		err := tx.QueryRowContext(ctx, `SELECT question, live, kind, seconds, strict, low, high,
				(SELECT count(*) FROM polls o WHERE o.event_id = p.event_id AND o.position < p.position)
			FROM polls p WHERE id = ? AND event_id = ? AND phase = 'ready'`, poll, event).Scan(&p.Question, &p.Live, &p.Kind, &p.Seconds, &p.Strict, &p.Low, &p.High, &at)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, "SELECT label, correct FROM options WHERE poll_id = ? ORDER BY position", poll)
		if err != nil {
			return err
		}
		for rows.Next() {
			var o Option
			if err := rows.Scan(&o.Label, &o.Correct); err != nil {
				rows.Close()
				return err
			}
			p.Options = append(p.Options, o)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		data, err := json.Marshal(bin(p))
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, "INSERT INTO bin (event_id, poll_id, place, poll, at) VALUES (?, ?, ?, ?, ?)", event, poll, at, string(data), time.Now().Unix())
		if err != nil {
			return err
		}
		if kept, err = res.LastInsertId(); err != nil {
			return err
		}
		return one(tx.ExecContext(ctx, "DELETE FROM polls WHERE id = ? AND event_id = ?", poll, event))
	})
	return kept, err
}

// RestorePoll brings a deleted question back to where it was, under its old id
// unless a new question took it since. It returns the question's id.
func (s *Store) RestorePoll(ctx context.Context, event, kept int64) (poll int64, err error) {
	err = s.edit(ctx, event, func(tx *sql.Tx) error {
		var data string
		var at int
		err := tx.QueryRowContext(ctx, "SELECT poll_id, place, poll FROM bin WHERE id = ? AND event_id = ?", kept, event).Scan(&poll, &at, &data)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		var b binned
		if err := json.Unmarshal([]byte(data), &b); err != nil {
			return err
		}
		p := b.poll()
		var taken bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM polls WHERE id = ?)", poll).Scan(&taken); err != nil {
			return err
		}
		if taken {
			poll = 0
		}
		if poll, err = insertPoll(ctx, tx, event, poll, p); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM bin WHERE id = ?", kept); err != nil {
			return err
		}
		return place(ctx, tx, event, poll, at)
	})
	return poll, err
}

// EmptyBin forgets questions deleted before the given time.
func (s *Store) EmptyBin(ctx context.Context, before time.Time) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM bin WHERE at < ?", before.Unix())
	return err
}
