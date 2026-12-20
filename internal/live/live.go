// Package live runs events: it is the single place that decides what phones,
// the big screen and the host see, and tells them when it changes.
package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"thunderpoll/internal/store"
)

// ErrNotNow means the action does not fit the current moment.
var ErrNotNow = errors.New("that is not possible right now")

type Role int

const (
	Phone Role = iota
	Screen
	Host
	roles
)

const (
	refreshEvery = 300 * time.Millisecond
	stillHere    = 10 * time.Second
	minimumLive  = 5 // fewer live answers could show who chose what
)

type Manager struct {
	st *store.Store
	// Grace is how long answers already on their way may still arrive after the
	// host asks for the results.
	Grace time.Duration

	mu     sync.Mutex
	events map[int64]*Event
}

func NewManager(st *store.Store) *Manager {
	return &Manager{st: st, Grace: 700 * time.Millisecond, events: map[int64]*Event{}}
}

func (m *Manager) Get(ctx context.Context, id int64) (*Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := m.events[id]; e != nil {
		return e, nil
	}
	data, err := m.st.LoadEvent(ctx, id)
	if err != nil {
		return nil, err
	}
	e := &Event{id: data.ID, code: data.Code, st: m.st, grace: m.Grace, data: data, subs: map[*Sub]struct{}{}, streams: map[string]int{}, seen: map[string]time.Time{}}
	if err := e.publish(ctx); err != nil {
		return nil, err
	}
	m.events[id] = e
	return e, nil
}

// Reload reads every event in memory again, after its owner changed.
func (m *Manager) Reload(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.events {
		if err := e.Change(ctx, func() error { return nil }); err != nil {
			return err
		}
	}
	return nil
}

// Find returns an event only if it is already in memory.
func (m *Manager) Find(id int64) *Event {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.events[id]
}

func (m *Manager) Delete(ctx context.Context, id int64) error {
	if err := m.st.DeleteEvent(ctx, id); errors.Is(err, store.ErrNotFound) {
		return ErrNotNow
	} else if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.events, id)
	return nil
}

// Rehearse starts a fresh rehearsal of a draft. An earlier one is over then.
func (m *Manager) Rehearse(ctx context.Context, id int64) (int64, error) {
	old, err := m.st.Rehearsals(ctx, id)
	if err != nil {
		return 0, err
	}
	for _, r := range old {
		e, err := m.Get(ctx, r)
		if err != nil {
			return 0, err
		}
		if err := e.End(ctx); err != nil {
			return 0, err
		}
	}
	made, err := m.st.Rehearse(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		err = ErrNotNow
	}
	return made, err
}

// RemoveHost ends what the host has live, so everyone there is told, and then
// deletes the host with everything that was theirs.
func (m *Manager) RemoveHost(ctx context.Context, user int64) error {
	ids, err := m.st.ShutOut(ctx, user)
	if err != nil {
		return err
	}
	for _, id := range ids {
		e, err := m.Get(ctx, id)
		if err != nil {
			return err
		}
		if err := e.End(ctx); err != nil {
			return err
		}
	}
	if err := m.st.DeleteHost(ctx, user); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, e := range m.events {
		if e.Owner() == user {
			delete(m.events, id)
		}
	}
	return nil
}

// keepBackups is promised on the privacy page.
const keepBackups = 30 * 24 * time.Hour

// Tidy ends forgotten events, and removes deleted ones and old backups, until
// ctx is done.
func (m *Manager) Tidy(ctx context.Context) {
	tick := time.NewTicker(10 * time.Minute)
	defer tick.Stop()
	for {
		if err := m.tidy(ctx, time.Now()); err != nil && ctx.Err() == nil {
			slog.Error("Tidying up failed", "error", err)
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			return
		}
	}
}

func (m *Manager) tidy(ctx context.Context, now time.Time) error {
	if err := m.st.Purge(ctx, now.Add(-time.Hour)); err != nil {
		return err
	}
	m.mu.Lock()
	for id, e := range m.events {
		if e.discarded(now.Add(-time.Hour)) {
			delete(m.events, id)
		}
	}
	m.mu.Unlock()
	if err := m.st.DropBackups(now.Add(-keepBackups)); err != nil {
		slog.Error("Deleting old backups failed", "error", err)
	}
	ids, err := m.st.Quiet(ctx, now.Add(-24*time.Hour))
	if err != nil {
		return err
	}
	for _, id := range ids {
		e, err := m.Get(ctx, id)
		if err != nil {
			return err
		}
		if e.Deserted() {
			if err := e.End(ctx); err != nil {
				return err
			}
			slog.Info("Ended an event that was quiet for a day")
		}
	}
	return nil
}

func (m *Manager) ByCode(ctx context.Context, code string) (*Event, error) {
	id, err := m.st.EventByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	return m.Get(ctx, id)
}

type view struct {
	body    string
	version int64
}

type Event struct {
	id    int64
	code  string
	st    *store.Store
	grace time.Duration

	mu      sync.Mutex
	data    store.Event
	closing int64 // the poll whose last answers are being collected
	views   [roles]view
	version int64
	subs    map[*Sub]struct{}
	streams map[string]int       // open live channels per phone
	seen    map[string]time.Time // phones that check regularly or just left
	waiting bool                 // a refresh is already planned
}

type option struct {
	ID     int64  `json:"id"`
	Label  string `json:"label"`
	Letter string `json:"letter"`
}

type poll struct {
	ID       int64    `json:"id"`
	Question string   `json:"question"`
	Options  []option `json:"options"`
}

type listed struct {
	ID       int64  `json:"id"`
	Question string `json:"question"`
	Phase    string `json:"phase"`
	Live     bool   `json:"live"`
	// For editing:
	Options  []string `json:"options"`
	Complete bool     `json:"complete"`
}

// State is what a device draws. Phones never receive results early: the fields
// stay out of the message, rather than being hidden on the phone.
type State struct {
	Title    string `json:"title"`
	Phase    string `json:"phase"` // soon, waiting, open, closing, shown, hidden, ended
	Poll     *poll  `json:"poll,omitempty"`
	Results  []int  `json:"results,omitempty"`
	Answered *int   `json:"answered,omitempty"`
	People   *int   `json:"people,omitempty"`
	Code     string `json:"code,omitempty"`
	// Rehearsal marks every screen, so nobody takes it for the real event.
	Rehearsal bool `json:"rehearsal,omitempty"`
	// Only for the host:
	Stage     string   `json:"stage,omitempty"` // draft, live, ended
	Lang      string   `json:"lang,omitempty"`
	EndedAt   int64    `json:"endedAt,omitempty"`
	Rehearses int64    `json:"rehearses,omitempty"`
	Polls     []listed `json:"polls,omitempty"`
}

var letters = map[string][]string{
	"en": {"A", "B", "C", "D", "E", "F"},
	"ar": {"أ", "ب", "ج", "د", "هـ", "و"},
}

func (e *Event) ID() int64    { return e.id }
func (e *Event) Code() string { return e.code }
func (e *Event) Owner() int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.data.Owner
}

func (e *Event) Lang() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.data.Lang
}

func (e *Event) People() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.people()
}

// Deserted says whether nobody at all has the event open.
func (e *Event) Deserted() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.subs) == 0 && e.people() == 0
}

// discarded says whether this is a rehearsal that finished before then.
func (e *Event) discarded(then time.Time) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.data.Rehearses != 0 && e.data.State == store.Ended && e.data.EndedAt < then.Unix()
}

func (e *Event) find(id int64) *store.Poll {
	for i := range e.data.Polls {
		if e.data.Polls[i].ID == id {
			return &e.data.Polls[i]
		}
	}
	return nil
}

func (e *Event) people() int {
	n := len(e.streams)
	for who, at := range e.seen {
		if time.Since(at) > stillHere {
			delete(e.seen, who)
		} else if e.streams[who] == 0 {
			n++
		}
	}
	return n
}

// publish works out every view again and wakes only the devices whose view
// changed. The caller holds the lock, or is the only user of e.
func (e *Event) publish(ctx context.Context) error {
	phone := State{Title: e.data.Title, Phase: "waiting", Rehearsal: e.data.Rehearses != 0}
	answered := 0
	if e.data.State == store.Draft {
		phone.Phase = "soon"
	} else if e.data.State == store.Ended {
		phone.Phase = "ended"
	} else if p := e.find(e.data.Current); p != nil {
		counts, err := e.st.Counts(ctx, p.ID)
		if err != nil {
			return err
		}
		phone.Phase = p.Phase
		if e.closing == p.ID {
			phone.Phase = "closing"
		}
		phone.Poll = &poll{ID: p.ID, Question: p.Question}
		results := make([]int, len(p.Options))
		for i, o := range p.Options {
			phone.Poll.Options = append(phone.Poll.Options, option{o.ID, o.Label, letters[e.data.Lang][i]})
			results[i] = counts[o.ID]
			answered += counts[o.ID]
		}
		if p.Phase == store.PhaseShown || p.Live && p.Phase == store.PhaseOpen && answered >= minimumLive {
			phone.Results = results
		}
	}
	people := e.people()
	screen := phone
	screen.Answered, screen.People, screen.Code = &answered, &people, e.code
	host := screen
	host.Stage, host.Lang, host.EndedAt = e.data.State, e.data.Lang, e.data.EndedAt
	host.Rehearses = e.data.Rehearses
	for _, p := range e.data.Polls {
		labels := []string{}
		for _, o := range p.Options {
			labels = append(labels, o.Label)
		}
		host.Polls = append(host.Polls, listed{p.ID, p.Question, p.Phase, p.Live, labels, p.Complete()})
	}
	for role, st := range [roles]State{Phone: phone, Screen: screen, Host: host} {
		b, err := json.Marshal(st)
		if err != nil {
			return err
		}
		if string(b) == e.views[role].body {
			continue
		}
		e.version = max(e.version+1, time.Now().UnixMilli())
		e.views[role] = view{string(b), e.version}
		for s := range e.subs {
			if s.role == Role(role) {
				s.wake()
			}
		}
	}
	return nil
}

// State returns the newest view as JSON, with "v" growing on every change.
func (e *Event) State(role Role) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	v := e.views[role]
	return fmt.Sprintf(`{"v":%d,%s`, v.version, v.body[1:])
}

// Open returns the question phones may answer now, or false.
func (e *Event) Open() (State, bool) {
	var s State
	e.mu.Lock()
	body := e.views[Phone].body
	e.mu.Unlock()
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		return s, false
	}
	return s, s.Phase == store.PhaseOpen
}

func (e *Event) Current() int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.data.Current
}

// refreshSoon groups many small changes, such as votes, into one update.
// The caller holds the lock.
func (e *Event) refreshSoon() {
	if e.waiting {
		return
	}
	e.waiting = true
	time.AfterFunc(refreshEvery, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		e.mu.Lock()
		defer e.mu.Unlock()
		e.waiting = false
		if err := e.publish(ctx); err != nil {
			slog.Error("Refreshing an event failed", "error", err)
		}
	})
}

// Seen notes a phone that is here without a live channel.
func (e *Event) Seen(who string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.noteSeen(who)
}

func (e *Event) noteSeen(who string) {
	e.seen[who] = time.Now()
	e.refreshSoon()
	time.AfterFunc(stillHere+time.Second, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.refreshSoon()
	})
}

type Sub struct {
	// C receives a signal when there is something new. Reading State afterwards
	// always gives the latest, so a slow phone skips ahead instead of lagging.
	C    chan struct{}
	e    *Event
	role Role
	who  string
}

func (s *Sub) wake() {
	select {
	case s.C <- struct{}{}:
	default:
	}
}

func (e *Event) Subscribe(role Role, who string) *Sub {
	s := &Sub{C: make(chan struct{}, 1), e: e, role: role, who: who}
	s.wake()
	e.mu.Lock()
	defer e.mu.Unlock()
	e.subs[s] = struct{}{}
	if role == Phone {
		e.streams[who]++
		e.refreshSoon()
	}
	return s
}

func (s *Sub) Close() {
	e := s.e
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.subs, s)
	if s.role == Phone {
		if e.streams[s.who]--; e.streams[s.who] == 0 {
			delete(e.streams, s.who)
			// Counted for a little longer, so brief signal drops don't flicker.
			e.noteSeen(s.who)
		}
	}
}

func (e *Event) Vote(ctx context.Context, v store.Vote) (store.Saved, error) {
	v.Event = e.id
	saved, err := e.st.Vote(ctx, v)
	if err == nil {
		e.mu.Lock()
		e.refreshSoon()
		e.mu.Unlock()
	}
	return saved, err
}

// move saves a change first and only then tells anyone about it.
func (e *Event) move(ctx context.Context, p *store.Poll, to string, current int64) error {
	ok, err := e.st.Move(ctx, e.id, p.ID, p.Phase, to, current, e.people())
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotNow
	}
	p.Phase, e.data.Current = to, current
	return e.publish(ctx)
}

// Every action names its poll and the result it wants. Repeating one, by a
// double press or a retry, therefore changes nothing.

func (e *Event) Start(ctx context.Context, id int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.find(id)
	if p != nil && p.Phase == store.PhaseOpen && e.data.Current == id {
		return nil
	}
	if now := e.find(e.data.Current); p == nil || e.data.State != store.Live || !p.Complete() || p.Phase != store.PhaseReady || now != nil && now.Phase == store.PhaseOpen {
		return ErrNotNow
	}
	return e.move(ctx, p, store.PhaseOpen, id)
}

func (e *Event) Show(ctx context.Context, id int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.find(id)
	if p == nil || e.data.State != store.Live || e.data.Current != id || p.Phase == store.PhaseReady {
		return ErrNotNow
	}
	if p.Phase == store.PhaseShown || e.closing == id {
		return nil
	}
	if p.Phase == store.PhaseOpen {
		e.closing = id
		err := e.publish(ctx)
		if err == nil {
			e.mu.Unlock()
			time.Sleep(e.grace)
			e.mu.Lock()
			p = e.find(id) // the list may have changed meanwhile
		}
		e.closing = 0
		if err != nil {
			return err
		}
	}
	if err := e.move(ctx, p, store.PhaseShown, id); err != nil {
		// Still open: phones must not stay on "closing".
		return errors.Join(err, e.publish(ctx))
	}
	return nil
}

func (e *Event) Hide(ctx context.Context, id int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.find(id)
	if p == nil || e.data.State != store.Live || e.data.Current != id || p.Phase != store.PhaseShown && p.Phase != store.PhaseHidden {
		return ErrNotNow
	}
	if p.Phase == store.PhaseHidden {
		return nil
	}
	return e.move(ctx, p, store.PhaseHidden, id)
}

// UndoStart takes the question back. Answers already given are kept, in case
// the host starts it again.
func (e *Event) UndoStart(ctx context.Context, id int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.find(id)
	if p != nil && p.Phase == store.PhaseReady {
		return nil
	}
	if p == nil || p.Phase != store.PhaseOpen || e.closing == id {
		return ErrNotNow
	}
	var before int64
	for _, q := range e.data.Polls {
		if q.ID == id {
			break
		}
		if q.Phase != store.PhaseReady {
			before = q.ID
		}
	}
	return e.move(ctx, p, store.PhaseReady, before)
}

// Change saves an edit and then shows everyone the event as it is now.
func (e *Event) Change(ctx context.Context, edit func() error) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(ctx, edit)
}

func (e *Event) change(ctx context.Context, edit func() error) error {
	if err := edit(); errors.Is(err, store.ErrNotFound) {
		return ErrNotNow
	} else if err != nil {
		return err
	}
	data, err := e.st.LoadEvent(ctx, e.id)
	if err != nil {
		return err
	}
	e.data = data
	return e.publish(ctx)
}

func (e *Event) OpenUp(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.data.State == store.Live {
		return nil
	}
	return e.change(ctx, func() error { return e.st.OpenEvent(ctx, e.id) })
}

func (e *Event) End(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.data.State == store.Ended {
		return nil
	}
	if e.closing != 0 {
		return ErrNotNow
	}
	return e.change(ctx, func() error { return e.st.EndEvent(ctx, e.id, e.people()) })
}

func (e *Event) Reopen(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.data.State == store.Live {
		return nil
	}
	return e.change(ctx, func() error { return e.st.ReopenEvent(ctx, e.id) })
}

// Result is one finished question with its answers.
type Result struct {
	Question string   `json:"question"`
	Options  []option `json:"options"`
	Results  []int    `json:"results"`
}

// Results lists every question that was asked and is no longer open.
func (e *Event) Results(ctx context.Context) ([]Result, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := []Result{}
	for _, p := range e.data.Polls {
		if p.Phase != store.PhaseShown && p.Phase != store.PhaseHidden {
			continue
		}
		counts, err := e.st.Counts(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		r := Result{Question: p.Question}
		for i, o := range p.Options {
			r.Options = append(r.Options, option{o.ID, o.Label, letters[e.data.Lang][i]})
			r.Results = append(r.Results, counts[o.ID])
		}
		out = append(out, r)
	}
	return out, nil
}
