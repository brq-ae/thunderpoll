package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"time"
)

var ErrSetupDone = errors.New("the first account already exists")

type User struct {
	ID       int64
	Username string
	Password string // the hash
	Admin    bool
}

func (s *Store) HasUsers(ctx context.Context) (yes bool, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM users)").Scan(&yes)
	return yes, err
}

// CreateFirstUser makes the admin. Only one can ever win, even if two people
// press the button together.
func (s *Store) CreateFirstUser(ctx context.Context, username, login, password string) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO users (username, login, password, admin, created_at)
		SELECT ?, ?, ?, 1, ? WHERE NOT EXISTS (SELECT 1 FROM users)`, username, login, password, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return 0, err
	} else if n == 0 {
		return 0, ErrSetupDone
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	// Trial events from before there were accounts.
	if _, err := tx.ExecContext(ctx, "UPDATE events SET owner = ? WHERE owner IS NULL", id); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func (s *Store) UserByLogin(ctx context.Context, login string) (User, error) {
	return s.user(ctx, "SELECT id, username, password, admin FROM users WHERE login = ?", login)
}

func (s *Store) UserBySession(ctx context.Context, token []byte) (User, error) {
	return s.user(ctx, `SELECT u.id, u.username, u.password, u.admin FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token = ? AND s.expires_at > ?`, token, time.Now().Unix())
}

func (s *Store) user(ctx context.Context, query string, args ...any) (u User, err error) {
	err = s.db.QueryRowContext(ctx, query, args...).Scan(&u.ID, &u.Username, &u.Password, &u.Admin)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return u, err
}

func (s *Store) AddSession(ctx context.Context, token []byte, user int64, until time.Time) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at < ?", time.Now().Unix()); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO sessions (token, user_id, expires_at) VALUES (?, ?, ?)", token, user, until.Unix())
	return err
}

func (s *Store) EndSession(ctx context.Context, token []byte) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token = ?", token)
	return err
}

// SetPassword also signs out every device except the one given, because
// someone changing a password may be shutting another person out.
func (s *Store) SetPassword(ctx context.Context, user int64, password string, keep []byte) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE users SET password = ? WHERE id = ?", password, user); err != nil {
		return err
	}
	if keep == nil {
		keep = []byte{}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ? AND token <> ?", user, keep); err != nil {
		return err
	}
	return tx.Commit()
}

// Secret returns a random value that is made once and then kept.
func (s *Store) Secret(ctx context.Context, name string) (value string, err error) {
	if _, err = s.db.ExecContext(ctx, "INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT DO NOTHING", name, rand.Text()); err != nil {
		return "", err
	}
	err = s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = ?", name).Scan(&value)
	return value, err
}
