package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// Privacy is what the privacy page says about this installation. Whoever runs
// it fills it in, so nobody else's name ever appears on their site.
type Privacy struct {
	Name       string `json:"name"`
	Contact    string `json:"contact"`
	Cloudflare bool   `json:"cloudflare"`
}

func (s *Store) Privacy(ctx context.Context) (p Privacy, err error) {
	var value string
	err = s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = 'privacy'").Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	} else if err != nil {
		return p, err
	}
	return p, json.Unmarshal([]byte(value), &p)
}

func (s *Store) SetPrivacy(ctx context.Context, p Privacy) error {
	value, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO settings (key, value) VALUES ('privacy', ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", string(value))
	return err
}
