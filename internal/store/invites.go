package store

import (
	"context"
	"errors"
	"strings"
	"time"
)

var ErrNameTaken = errors.New("that username is taken")

// Person is what the admin may know about a host.
type Person struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Admin    bool   `json:"admin"`
	Joined   int64  `json:"joined"`
}

type Invite struct {
	ID    int64 `json:"id"`
	Until int64 `json:"until"`
}

func (s *Store) People(ctx context.Context) ([]Person, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, username, admin, created_at FROM users ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Person{}
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.ID, &p.Username, &p.Admin, &p.Joined); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

func (s *Store) Invites(ctx context.Context) ([]Invite, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, expires_at FROM invites WHERE expires_at > ? ORDER BY id", time.Now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Invite{}
	for rows.Next() {
		var i Invite
		if err := rows.Scan(&i.ID, &i.Until); err != nil {
			return nil, err
		}
		list = append(list, i)
	}
	return list, rows.Err()
}

func (s *Store) AddInvite(ctx context.Context, token []byte, until time.Time) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM invites WHERE expires_at <= ?", time.Now().Unix()); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "INSERT INTO invites (token, expires_at) VALUES (?, ?)", token, until.Unix())
	return err
}

func (s *Store) CancelInvite(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM invites WHERE id = ?", id)
	return err
}

func (s *Store) GoodInvite(ctx context.Context, token []byte) (yes bool, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM invites WHERE token = ? AND expires_at > ?)", token, time.Now().Unix()).Scan(&yes)
	return yes, err
}

// CreateHost uses up an invitation. If the name is taken, the invitation stays.
func (s *Store) CreateHost(ctx context.Context, invite []byte, username, login, password string) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	if err := one(tx.ExecContext(ctx, "DELETE FROM invites WHERE token = ? AND expires_at > ?", invite, now)); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, "INSERT INTO users (username, login, password, created_at) VALUES (?, ?, ?, ?)", username, login, password, now)
	if err != nil && strings.Contains(err.Error(), "users.login") {
		return 0, ErrNameTaken
	} else if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// ShutOut signs a host out everywhere and lists the events they have live.
// The admin can't be shut out.
func (s *Store) ShutOut(ctx context.Context, user int64) ([]int64, error) {
	var found bool
	if err := s.db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM users WHERE id = ? AND admin = 0)", user).Scan(&found); err != nil {
		return nil, err
	} else if !found {
		return nil, ErrNotFound
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = ?", user); err != nil {
		return nil, err
	}
	return s.ids(ctx, "SELECT id FROM events WHERE owner = ? AND state = 'live' AND deleted_at = 0", user)
}

// DeleteHost also removes everything that belongs to them.
func (s *Store) DeleteHost(ctx context.Context, user int64) error {
	return one(s.db.ExecContext(ctx, "DELETE FROM users WHERE id = ? AND admin = 0", user))
}
