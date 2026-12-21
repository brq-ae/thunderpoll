package store

import (
	"context"
	"database/sql"
	"time"
)

// The kinds of steps an event is made of.
const (
	KindChoice = "choice"
	KindQuiz   = "quiz"   // one right answer out of several
	KindTyped  = "typed"  // the options are the accepted answers
	KindBoard  = "board"  // the leaderboard
	KindPodium = "podium" // the first three
	KindScale  = "scale"  // the options are its points, 1 to n
	KindCloud  = "cloud"  // a word or two from each person, shown as a cloud
	KindText   = "text"   // a few sentences from each person, shown when the host decides
)

// MaxPoints is the longest scale.
const MaxPoints = 10

// Quiz says whether this step is a question with points.
func (p Poll) Quiz() bool { return p.Kind == KindQuiz || p.Kind == KindTyped }

// Board says whether this step shows scores and takes no answers.
func (p Poll) Board() bool { return p.Kind == KindBoard || p.Kind == KindPodium }

type Player struct {
	ID    int64
	Who   []byte
	Name  string
	Fixed bool
	More  bool
	Score int
}

func (s *Store) Players(ctx context.Context, event int64) ([]Player, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, participant, name, fixed, more, score FROM players WHERE event_id = ? ORDER BY id", event)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Player
	for rows.Next() {
		var p Player
		if err := rows.Scan(&p.ID, &p.Who, &p.Name, &p.Fixed, &p.More, &p.Score); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// AddPlayers saves new people together, because a whole room arrives at once.
func (s *Store) AddPlayers(ctx context.Context, event int64, players []Player) ([]int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	ids := make([]int64, len(players))
	for i, p := range players {
		res, err := tx.ExecContext(ctx, "INSERT INTO players (event_id, participant, name, more) VALUES (?, ?, ?, ?)", event, p.Who, p.Name, p.More)
		if err != nil {
			return nil, err
		}
		if ids[i], err = res.LastInsertId(); err != nil {
			return nil, err
		}
	}
	return ids, tx.Commit()
}

func (s *Store) SavePlayer(ctx context.Context, p Player) error {
	return one(s.db.ExecContext(ctx, "UPDATE players SET name = ?, fixed = ?, more = ? WHERE id = ?", p.Name, p.Fixed, p.More, p.ID))
}

// Mark is one right answer that counts.
type Mark struct {
	Poll    int64
	Who     []byte
	Took    int64
	Seconds int
}

func (s *Store) Marks(ctx context.Context, event int64) ([]Mark, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT p.id, v.participant, v.took, p.seconds
		FROM polls p JOIN votes v ON v.poll_id = p.id JOIN options o ON o.id = v.option_id
		WHERE p.event_id = ? AND p.kind IN ('quiz', 'typed') AND p.phase = 'shown' AND p.cancelled = 0 AND p.settled = 0 AND o.correct = 1`, event)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Mark
	for rows.Next() {
		var m Mark
		if err := rows.Scan(&m.Poll, &m.Who, &m.Took, &m.Seconds); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Given is a typed answer that matches nothing accepted, and how many gave it.
type Given struct {
	Text string `json:"text"`
	N    int    `json:"n"`
}

// Unmatched also lists the words of a word cloud and open text answers, which
// match nothing.
func (s *Store) Unmatched(ctx context.Context, poll int64) ([]Given, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT text, count(*) AS n FROM votes WHERE poll_id = ? AND option_id IS NULL AND text <> '' GROUP BY text ORDER BY n DESC, text", poll)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Given
	for rows.Next() {
		var g Given
		if err := rows.Scan(&g.Text, &g.N); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// Grade notes which accepted answer each typed answer matches.
func (s *Store) Grade(ctx context.Context, poll int64, match func(string) int64) error {
	given, err := s.Unmatched(ctx, poll)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, g := range given {
		if o := match(g.Text); o != 0 {
			if _, err := tx.ExecContext(ctx, "UPDATE votes SET option_id = ? WHERE poll_id = ? AND text = ?", o, poll, g.Text); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// StartNow opens the answers of a question that people are still reading.
func (s *Store) StartNow(ctx context.Context, poll, at int64) error {
	return one(s.db.ExecContext(ctx, "UPDATE polls SET started_at = ? WHERE id = ? AND phase = 'open'", at, poll))
}

// fix runs a correction to a question whose answer is on screen. Once the event
// has ended, the link between people and answers is gone and points are final.
func (s *Store) fix(ctx context.Context, poll int64, kind string, change func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := one(tx.ExecContext(ctx, `UPDATE events SET active_at = ?1 WHERE state = 'live' AND id =
		(SELECT event_id FROM polls WHERE id = ?2 AND kind LIKE ?3 AND phase = 'shown' AND settled = 0)`, time.Now().Unix(), poll, kind)); err != nil {
		return err
	}
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetCorrect(ctx context.Context, poll, option int64) error {
	return s.fix(ctx, poll, KindQuiz, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE options SET correct = 0 WHERE poll_id = ?", poll); err != nil {
			return err
		}
		return one(tx.ExecContext(ctx, "UPDATE options SET correct = 1 WHERE poll_id = ? AND id = ?", poll, option))
	})
}

func (s *Store) Accept(ctx context.Context, poll int64, text string) error {
	return s.fix(ctx, poll, KindTyped, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO options (poll_id, position, label, correct) SELECT ?1, coalesce(max(position), 0) + 1, ?2, 1 FROM options WHERE poll_id = ?1", poll, text)
		return err
	})
}

func (s *Store) CancelPoll(ctx context.Context, poll int64) error {
	return s.fix(ctx, poll, "%", func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, "UPDATE polls SET cancelled = 1 WHERE id = ? AND kind IN ('quiz', 'typed')", poll))
	})
}

// Forget removes what finished events no longer need: who the players were
// once the event can't be opened again, and their names and typed answers
// later. The privacy page promises both.
func (s *Store) Forget(ctx context.Context, unlink, erase time.Time) error {
	const ended = "(SELECT id FROM events WHERE state = 'ended' AND ended_at < ?)"
	for _, c := range []struct {
		sql string
		at  time.Time
	}{
		// 8 bytes instead of 16 marks the ones that were done already.
		{"UPDATE players SET participant = randomblob(8) WHERE length(participant) = 16 AND event_id IN " + ended, unlink},
		{"DELETE FROM players WHERE event_id IN " + ended, erase},
		{"UPDATE questions SET name = '' WHERE name <> '' AND event_id IN " + ended, erase},
		// Word cloud words and open text answers are results, and stay with the
		// others. People were told so before writing them.
		{"UPDATE votes SET text = '' WHERE text <> '' AND poll_id IN (SELECT id FROM polls WHERE kind = 'typed' AND event_id IN " + ended + ")", erase},
	} {
		if _, err := s.db.ExecContext(ctx, c.sql, c.at.Unix()); err != nil {
			return err
		}
	}
	return nil
}
