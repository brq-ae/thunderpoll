package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

// CodeOf finds the event a join code belongs to. old says the code was
// replaced: it still works for people already in, not for anyone new.
func (s *Store) CodeOf(ctx context.Context, code string) (id int64, old bool, err error) {
	id, err = s.EventByCode(ctx, code)
	if !errors.Is(err, ErrNotFound) {
		return id, false, err
	}
	err = s.db.QueryRowContext(ctx, "SELECT o.event_id FROM old_codes o JOIN events e ON e.id = o.event_id WHERE o.code = ? AND e.deleted_at = 0", code).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return id, true, err
}

// SetJoining lets new people join a live event, or stops them.
func (s *Store) SetJoining(ctx context.Context, event int64, open bool) error {
	return s.live(ctx, event, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, "UPDATE events SET joining = ? WHERE id = ?", open, event))
	})
}

// NewCode gives a live event a new join code. With clear, earlier codes stop
// working for everyone.
func (s *Store) NewCode(ctx context.Context, event int64, clear bool) error {
	for range 20 {
		n, err := rand.Int(rand.Reader, big.NewInt(900000))
		if err != nil {
			return err
		}
		code := fmt.Sprint(100000 + n.Int64())
		err = s.live(ctx, event, func(tx *sql.Tx) error {
			var taken bool
			if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM old_codes WHERE code = ?)", code).Scan(&taken); err != nil || taken {
				return cmpErr(err, errTaken)
			}
			if clear {
				if _, err := tx.ExecContext(ctx, "DELETE FROM old_codes WHERE event_id = ?", event); err != nil {
					return err
				}
			} else if _, err := tx.ExecContext(ctx, "INSERT INTO old_codes (code, event_id) SELECT code, id FROM events WHERE id = ?", event); err != nil {
				return err
			}
			return one(tx.ExecContext(ctx, "UPDATE events SET code = ?, joining = 1 WHERE id = ?", code, event))
		})
		if errors.Is(err, errTaken) || err != nil && strings.Contains(err.Error(), "events.code") {
			continue // that number is already in use
		}
		return err
	}
	return errors.New("no free join number found")
}

var errTaken = errors.New("that code is taken")

func cmpErr(err, otherwise error) error {
	if err != nil {
		return err
	}
	return otherwise
}
