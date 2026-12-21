package store

import (
	"context"
	"time"
)

// HiddenWords lists the words the host took out of a word cloud. For open text
// it lists the answers whose place differs from the rude-word filter's choice.
func (s *Store) HiddenWords(ctx context.Context, poll int64) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT word FROM hidden_words WHERE poll_id = ?", poll)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var w string
		if err := rows.Scan(&w); err != nil {
			return nil, err
		}
		out[w] = true
	}
	return out, rows.Err()
}

// HideWord takes a word out of a word cloud, or puts it back. That is possible
// for as long as the event can still be opened again.
func (s *Store) HideWord(ctx context.Context, poll int64, word string, hide bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := one(tx.ExecContext(ctx, `UPDATE events SET active_at = ?1 WHERE state = 'live' AND id =
		(SELECT event_id FROM polls WHERE id = ?2 AND kind IN ('cloud', 'text') AND phase <> 'ready')`, time.Now().Unix(), poll)); err != nil {
		return err
	}
	q := "DELETE FROM hidden_words WHERE poll_id = ? AND word = ?"
	if hide {
		q = "INSERT INTO hidden_words (poll_id, word) VALUES (?, ?) ON CONFLICT DO NOTHING"
	}
	if _, err := tx.ExecContext(ctx, q, poll, word); err != nil {
		return err
	}
	return tx.Commit()
}
