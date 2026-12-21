package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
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

// An event is prepared as a draft, then live, then ended.
const (
	Draft = "draft"
	Live  = "live"
	Ended = "ended"
)

// ReopenFor is how long an ended event can be opened again.
const ReopenFor = 24 * time.Hour

// MaxOptions is the most answers one question can offer.
const MaxOptions = 6

type Option struct {
	ID      int64
	Label   string
	Correct bool // in a quiz
}

type Poll struct {
	ID       int64
	Question string
	Live     bool
	Phase    string
	Options  []Option
	Kind     string
	// Only for a scale: what its ends mean.
	Low, High string
	// Only for a quiz:
	Seconds   int
	Strict    bool
	StartedAt int64 // milliseconds
	Cancelled bool
	Settled   bool
}

// Complete says whether a question can be asked. Unfinished ones are saved too.
func (p Poll) Complete() bool {
	seen := map[string]bool{}
	right := 0
	for _, o := range p.Options {
		seen[o.Label] = true
		if o.Correct {
			right++
		}
	}
	switch {
	case p.Board():
		return true
	case p.Kind == KindCloud || p.Kind == KindText:
		return p.Question != ""
	case p.Kind == KindTyped:
		return p.Question != "" && len(p.Options) > 0
	case p.Kind == KindQuiz && right != 1:
		return false
	}
	return p.Question != "" && len(p.Options) >= 2 && len(seen) == len(p.Options)
}

type Event struct {
	ID      int64
	Owner   int64
	Title   string
	Lang    string
	Code    string
	State   string
	EndedAt int64
	Current int64
	// Rehearses is the event this one is a throwaway copy of, or 0.
	Rehearses int64
	Polls     []Poll
	// Audience questions:
	QA       string
	OnScreen int64
	Helper   string
	Joining  bool // new people may join
}

// Card is one line in a host's list of events.
type Card struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	State     string `json:"state"`
	Questions int    `json:"questions"`
	Asked     int    `json:"asked"`
	People    int    `json:"people"`
	At        int64  `json:"at"` // when it ended, or was last edited
	// Rehearsal is a rehearsal of this event running now, so another device
	// of the host can find it.
	Rehearsal int64 `json:"rehearsal,omitempty"`
}

func (s *Store) Events(ctx context.Context, owner int64) ([]Card, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT e.id, e.title, e.state, count(p.id), coalesce(sum(p.phase <> 'ready'), 0), e.people,
			CASE e.state WHEN 'ended' THEN e.ended_at ELSE e.edited_at END AS at,
			coalesce((SELECT max(r.id) FROM events r WHERE r.rehearses = e.id AND r.state = 'live' AND r.deleted_at = 0), 0)
		FROM events e LEFT JOIN polls p ON p.event_id = e.id AND p.kind NOT IN ('board', 'podium')
		WHERE e.owner = ? AND e.deleted_at = 0 AND e.rehearses IS NULL GROUP BY e.id ORDER BY at DESC, e.id DESC`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cards := []Card{}
	for rows.Next() {
		var c Card
		if err := rows.Scan(&c.ID, &c.Title, &c.State, &c.Questions, &c.Asked, &c.People, &c.At, &c.Rehearsal); err != nil {
			return nil, err
		}
		cards = append(cards, c)
	}
	return cards, rows.Err()
}

func (s *Store) CreateEvent(ctx context.Context, owner int64, title, lang string, polls []Poll) (int64, error) {
	return s.create(ctx, Event{Owner: owner, Title: title, Lang: lang, State: Draft, Polls: polls})
}

// Rehearse makes a copy of a draft that is live at once and never kept.
func (s *Store) Rehearse(ctx context.Context, event int64) (int64, error) {
	e, err := s.LoadEvent(ctx, event)
	if err != nil {
		return 0, err
	}
	if e.State != Draft {
		return 0, ErrNotFound
	}
	e.State, e.Rehearses = Live, event
	return s.create(ctx, e)
}

// Rehearsals lists the running rehearsals of an event.
func (s *Store) Rehearsals(ctx context.Context, event int64) ([]int64, error) {
	return s.ids(ctx, "SELECT id FROM events WHERE rehearses = ? AND state = 'live' AND deleted_at = 0", event)
}

func (s *Store) create(ctx context.Context, e Event) (int64, error) {
	for range 20 {
		n, err := rand.Int(rand.Reader, big.NewInt(900000))
		if err != nil {
			return 0, err
		}
		e.Code = fmt.Sprint(100000 + n.Int64())
		if _, _, err := s.CodeOf(ctx, e.Code); err == nil {
			continue
		}
		id, err := s.createEvent(ctx, e)
		if err != nil && strings.Contains(err.Error(), "events.code") {
			continue // that number is already in use
		}
		return id, err
	}
	return 0, errors.New("no free join number found")
}

func (s *Store) createEvent(ctx context.Context, e Event) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO events (owner, title, lang, code, state, rehearses, created_at, edited_at, active_at)
		VALUES (nullif(?1, 0), ?2, ?3, ?4, ?5, nullif(?6, 0), ?7, ?7, ?7)`, e.Owner, e.Title, e.Lang, e.Code, e.State, e.Rehearses, time.Now().Unix())
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	for _, p := range e.Polls {
		if err := addPoll(ctx, tx, id, p); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

// edit runs changes to an event that has not ended, all together or not at all.
// A rehearsal can't be changed, because the changes would be lost with it.
func (s *Store) edit(ctx context.Context, event int64, change func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := one(tx.ExecContext(ctx, "UPDATE events SET edited_at = ?, active_at = ?1 WHERE id = ? AND state <> 'ended' AND deleted_at = 0 AND rehearses IS NULL", time.Now().Unix(), event)); err != nil {
		return err
	}
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// one turns "nothing matched" into ErrNotFound.
func one(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) Rename(ctx context.Context, event int64, title, lang string) error {
	return s.edit(ctx, event, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE events SET title = ?, lang = ? WHERE id = ?", title, lang, event)
		return err
	})
}

// AddPoll puts a question at a place in the list, counted from 0, or last if
// at is negative.
func (s *Store) AddPoll(ctx context.Context, event int64, p Poll, at int) error {
	return s.edit(ctx, event, func(tx *sql.Tx) error {
		if err := addPoll(ctx, tx, event, p); err != nil || at < 0 {
			return err
		}
		var id int64
		if err := tx.QueryRowContext(ctx, "SELECT id FROM polls WHERE event_id = ? ORDER BY position DESC LIMIT 1", event).Scan(&id); err != nil {
			return err
		}
		return place(ctx, tx, event, id, at)
	})
}

// AddPolls puts questions at the end of an event that has not started, all or
// none. Questions already there are never touched.
func (s *Store) AddPolls(ctx context.Context, event int64, polls []Poll) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := one(tx.ExecContext(ctx, "UPDATE events SET edited_at = ?1, active_at = ?1 WHERE id = ?2 AND state = 'draft' AND deleted_at = 0 AND rehearses IS NULL", time.Now().Unix(), event)); err != nil {
		return err
	}
	for _, p := range polls {
		if err := addPoll(ctx, tx, event, p); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SavePoll replaces a question that has not been asked. Answers left from a
// start that was undone go, because they may belong to different wording.
func (s *Store) SavePoll(ctx context.Context, event int64, p Poll) error {
	return s.edit(ctx, event, func(tx *sql.Tx) error {
		if err := one(tx.ExecContext(ctx, "UPDATE polls SET question = ?, live = ?, seconds = ?, strict = ?, low = ?, high = ? WHERE id = ? AND event_id = ? AND phase = 'ready'", p.Question, p.Live, p.Seconds, p.Strict, p.Low, p.High, p.ID, event)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM votes WHERE poll_id = ?", p.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM options WHERE poll_id = ?", p.ID); err != nil {
			return err
		}
		return addOptions(ctx, tx, p.ID, p.Options)
	})
}

// SetTimers changes the time limit of quiz questions that have not been asked.
// Seconds of 0 keep each question's own time; strict nil keeps its own rule.
// Answers are kept: only the timer changes, not the question.
func (s *Store) SetTimers(ctx context.Context, event int64, polls []int64, seconds int, strict *bool) error {
	if len(polls) == 0 || len(polls) > 500 {
		return ErrNotFound
	}
	return s.edit(ctx, event, func(tx *sql.Tx) error {
		changed := 0
		for _, id := range polls {
			res, err := tx.ExecContext(ctx, `UPDATE polls SET seconds = iif(?1 > 0, ?1, seconds), strict = coalesce(?2, strict)
				WHERE id = ?3 AND event_id = ?4 AND phase = 'ready' AND kind IN ('quiz', 'typed')`, seconds, strict, id, event)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			changed += int(n)
		}
		if changed == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// MoreTime gives the quiz question that is open now a longer limit. It never
// shortens one, so a repeated press changes nothing.
func (s *Store) MoreTime(ctx context.Context, event, poll int64, seconds int) error {
	return s.edit(ctx, event, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, `UPDATE polls SET seconds = ?1 WHERE id = ?2 AND event_id = ?3 AND phase = 'open'
			AND kind IN ('quiz', 'typed') AND seconds < ?1`, seconds, poll, event))
	})
}

// TidyEvent removes a new event that was left without anything in it: still a
// draft, no questions, and the name it was given when it was made.
func (s *Store) TidyEvent(ctx context.Context, event int64, untitled []string) error {
	names, _ := json.Marshal(untitled)
	return one(s.db.ExecContext(ctx, `UPDATE events SET deleted_at = ?1 WHERE id = ?2 AND state = 'draft' AND deleted_at = 0
		AND rehearses IS NULL AND title IN (SELECT value FROM json_each(?3))
		AND NOT EXISTS (SELECT 1 FROM polls WHERE event_id = ?2)`, time.Now().Unix(), event, string(names)))
}

func (s *Store) DeletePoll(ctx context.Context, event, poll int64) error {
	return s.edit(ctx, event, func(tx *sql.Tx) error {
		return one(tx.ExecContext(ctx, "DELETE FROM polls WHERE id = ? AND event_id = ? AND phase = 'ready'", poll, event))
	})
}

func (s *Store) PlacePoll(ctx context.Context, event, poll int64, at int) error {
	return s.edit(ctx, event, func(tx *sql.Tx) error { return place(ctx, tx, event, poll, at) })
}

func place(ctx context.Context, tx *sql.Tx, event, poll int64, at int) error {
	rows, err := tx.QueryContext(ctx, "SELECT id FROM polls WHERE event_id = ? ORDER BY position", event)
	if err != nil {
		return err
	}
	defer rows.Close()
	var order []int64
	found := false
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		if id == poll {
			found = true
		} else {
			order = append(order, id)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !found {
		return ErrNotFound
	}
	order = slices.Insert(order, min(max(at, 0), len(order)), poll)
	// Two questions may never share a place, not even for a moment.
	if _, err := tx.ExecContext(ctx, "UPDATE polls SET position = -position WHERE event_id = ?", event); err != nil {
		return err
	}
	for i, id := range order {
		if _, err := tx.ExecContext(ctx, "UPDATE polls SET position = ? WHERE id = ?", i+1, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) OpenEvent(ctx context.Context, event int64) error {
	return one(s.db.ExecContext(ctx, "UPDATE events SET state = 'live', active_at = ? WHERE id = ? AND state = 'draft' AND deleted_at = 0", time.Now().Unix(), event))
}

// EndEvent also breaks the link between people and their answers for good.
// The answers from a rehearsal are erased altogether. Scores, by player, are
// kept as totals, because they can't be worked out again afterwards.
func (s *Store) EndEvent(ctx context.Context, event int64, people int, scores map[int64]int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Questions close, and the helper link stops working.
	if err := one(tx.ExecContext(ctx, "UPDATE events SET state = 'ended', ended_at = ?, people = max(people, ?), qa = 'closed', on_screen = 0, helper = '' WHERE id = ? AND state = 'live'", time.Now().Unix(), people, event)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE polls SET phase = 'hidden' WHERE event_id = ? AND phase = 'open'", event); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE polls SET settled = 1 WHERE event_id = ? AND phase <> 'ready'", event); err != nil {
		return err
	}
	for id, score := range scores {
		if _, err := tx.ExecContext(ctx, "UPDATE players SET score = ? WHERE id = ? AND event_id = ?", score, id, event); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM votes WHERE poll_id IN (SELECT p.id FROM polls p JOIN events e ON e.id = p.event_id WHERE e.id = ? AND e.rehearses IS NOT NULL)", event); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE votes SET participant = randomblob(16), seq = 0 WHERE poll_id IN (SELECT id FROM polls WHERE event_id = ?)", event); err != nil {
		return err
	}
	// Questions keep their likes as a number, and nobody can be found from them.
	for _, q := range []string{
		"DELETE FROM questions WHERE event_id IN (SELECT id FROM events WHERE id = ? AND rehearses IS NOT NULL)",
		"UPDATE questions SET participant = randomblob(16) WHERE event_id = ?",
		"DELETE FROM likes WHERE question_id IN (SELECT id FROM questions WHERE event_id = ?)",
	} {
		if _, err := tx.ExecContext(ctx, q, event); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) ReopenEvent(ctx context.Context, event int64) error {
	now := time.Now()
	return one(s.db.ExecContext(ctx, "UPDATE events SET state = 'live', active_at = ? WHERE id = ? AND state = 'ended' AND deleted_at = 0 AND rehearses IS NULL AND ended_at > ?", now.Unix(), event, now.Add(-ReopenFor).Unix()))
}

// CopyEvent makes a new draft with the same questions and none of the answers.
func (s *Store) CopyEvent(ctx context.Context, event int64, title string) (int64, error) {
	e, err := s.LoadEvent(ctx, event)
	if err != nil {
		return 0, err
	}
	return s.CreateEvent(ctx, e.Owner, title, e.Lang, e.Polls)
}

// DeleteEvent hides an event at once. Purge removes it for good a little
// later, which leaves time to undo.
func (s *Store) DeleteEvent(ctx context.Context, event int64) error {
	return one(s.db.ExecContext(ctx, "UPDATE events SET deleted_at = ? WHERE id = ? AND state <> 'live' AND deleted_at = 0", time.Now().Unix(), event))
}

func (s *Store) RestoreEvent(ctx context.Context, event, owner int64) error {
	return one(s.db.ExecContext(ctx, "UPDATE events SET deleted_at = 0 WHERE id = ? AND owner = ? AND deleted_at > 0", event, owner))
}

// Purge removes deleted events and finished rehearsals for good. Until then
// the phones that were in a rehearsal can still be told that it is over.
func (s *Store) Purge(ctx context.Context, before time.Time) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM events WHERE deleted_at > 0 AND deleted_at < ?1 OR rehearses IS NOT NULL AND state = 'ended' AND ended_at < ?1", before.Unix())
	return err
}

// Quiet lists live events whose host has done nothing since the given time.
func (s *Store) Quiet(ctx context.Context, since time.Time) ([]int64, error) {
	return s.ids(ctx, "SELECT id FROM events WHERE state = 'live' AND active_at < ?", since.Unix())
}

func (s *Store) ids(ctx context.Context, query string, args ...any) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func addPoll(ctx context.Context, tx *sql.Tx, event int64, p Poll) error {
	res, err := tx.ExecContext(ctx, `INSERT INTO polls (event_id, position, question, live, kind, seconds, strict, low, high)
		SELECT ?1, coalesce(max(position), 0) + 1, ?2, ?3, coalesce(nullif(?4, ''), 'choice'), ?5, ?6, ?7, ?8 FROM polls WHERE event_id = ?1`, event, p.Question, p.Live, p.Kind, p.Seconds, p.Strict, p.Low, p.High)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	return addOptions(ctx, tx, id, p.Options)
}

func addOptions(ctx context.Context, tx *sql.Tx, poll int64, options []Option) error {
	for i, o := range options {
		if _, err := tx.ExecContext(ctx, "INSERT INTO options (poll_id, position, label, correct) VALUES (?, ?, ?, ?)", poll, i+1, o.Label, o.Correct); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) EventByCode(ctx context.Context, code string) (id int64, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT id FROM events WHERE code = ? AND deleted_at = 0", code).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return id, err
}

func (s *Store) LoadEvent(ctx context.Context, id int64) (Event, error) {
	e := Event{ID: id}
	err := s.db.QueryRowContext(ctx, "SELECT coalesce(owner, 0), title, lang, code, state, ended_at, current_poll, coalesce(rehearses, 0), qa, on_screen, helper, joining FROM events WHERE id = ? AND deleted_at = 0", id).Scan(&e.Owner, &e.Title, &e.Lang, &e.Code, &e.State, &e.EndedAt, &e.Current, &e.Rehearses, &e.QA, &e.OnScreen, &e.Helper, &e.Joining)
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	} else if err != nil {
		return e, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT p.id, p.question, p.live, p.phase, p.kind, p.seconds, p.strict, p.started_at, p.cancelled, p.settled, p.low, p.high,
			coalesce(o.id, 0), coalesce(o.label, ''), coalesce(o.correct, 0)
		FROM polls p LEFT JOIN options o ON o.poll_id = p.id WHERE p.event_id = ? ORDER BY p.position, o.position`, id)
	if err != nil {
		return e, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Poll
		var o Option
		if err := rows.Scan(&p.ID, &p.Question, &p.Live, &p.Phase, &p.Kind, &p.Seconds, &p.Strict, &p.StartedAt, &p.Cancelled, &p.Settled, &p.Low, &p.High, &o.ID, &o.Label, &o.Correct); err != nil {
			return e, err
		}
		if n := len(e.Polls); n == 0 || e.Polls[n-1].ID != p.ID {
			e.Polls = append(e.Polls, p)
		}
		last := &e.Polls[len(e.Polls)-1]
		if o.ID != 0 { // a new question has no answers yet
			last.Options = append(last.Options, o)
		}
	}
	return e, rows.Err()
}

// Move changes a poll's phase and which poll is on screen, together or not at
// all. It reports false if the poll was not in the expected phase.
func (s *Store) Move(ctx context.Context, event, poll int64, from, to string, current, started int64, people int) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, "UPDATE polls SET phase = ?, started_at = ? WHERE id = ? AND event_id = ? AND phase = ?", to, started, poll, event, from)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE events SET current_poll = ?, active_at = ?, people = max(people, ?) WHERE id = ?", current, time.Now().Unix(), people, event); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// Counts says how many chose each option. Typed answers that match nothing
// are counted under 0.
func (s *Store) Counts(ctx context.Context, poll int64) (map[int64]int, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT coalesce(option_id, 0), count(*) FROM votes WHERE poll_id = ? GROUP BY option_id", poll)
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

// Choice is a person's saved answer, or all zero if there is none.
func (s *Store) Choice(ctx context.Context, poll int64, who []byte) (got Saved, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT coalesce(option_id, 0), text, seq FROM votes WHERE poll_id = ? AND participant = ?", poll, who).Scan(&got.Option, &got.Text, &got.Seq)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	if got.Text != "" {
		got.Option = 0 // only says which accepted answer it matches
	}
	return got, err
}

// AddQuick adds a question asked on the spot, right after the one on screen,
// and opens it at once. It works in rehearsals too, which are for trying this.
func (s *Store) AddQuick(ctx context.Context, event int64, p Poll, at int, people int) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	now := time.Now()
	if err := one(tx.ExecContext(ctx, `UPDATE events SET active_at = ?, people = max(people, ?) WHERE id = ? AND state = 'live' AND deleted_at = 0
		AND NOT EXISTS (SELECT 1 FROM polls WHERE event_id = events.id AND phase = 'open')`, now.Unix(), people, event)); err != nil {
		return 0, err
	}
	if err := addPoll(ctx, tx, event, p); err != nil {
		return 0, err
	}
	var id int64
	if err := tx.QueryRowContext(ctx, "SELECT id FROM polls WHERE event_id = ? ORDER BY position DESC LIMIT 1", event).Scan(&id); err != nil {
		return 0, err
	}
	if err := place(ctx, tx, event, id, at); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE polls SET phase = 'open', started_at = ? WHERE id = ?", now.UnixMilli(), id); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE events SET current_poll = ? WHERE id = ?", id, event); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}
