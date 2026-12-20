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
	e := &Event{st: m.st, grace: m.Grace, data: data, subs: map[*Sub]struct{}{}, streams: map[string]int{}, seen: map[string]time.Time{}}
	if err := e.publish(ctx); err != nil {
		return nil, err
	}
	m.events[id] = e
	return e, nil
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
}

// State is what a device draws. Phones never receive results early: the fields
// stay out of the message, rather than being hidden on the phone.
type State struct {
	Title    string   `json:"title"`
	Phase    string   `json:"phase"` // waiting, open, closing, shown, hidden
	Poll     *poll    `json:"poll,omitempty"`
	Results  []int    `json:"results,omitempty"`
	Answered *int     `json:"answered,omitempty"`
	People   *int     `json:"people,omitempty"`
	Code     string   `json:"code,omitempty"`
	Polls    []listed `json:"polls,omitempty"`
}

var letters = map[string][]string{
	"en": {"A", "B", "C", "D", "E", "F"},
	"ar": {"أ", "ب", "ج", "د", "هـ", "و"},
}

// MaxOptions is the most choices one poll can have.
const MaxOptions = 6

func (e *Event) ID() int64    { return e.data.ID }
func (e *Event) Code() string { return e.data.Code }
func (e *Event) Lang() string { return e.data.Lang }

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
	phone := State{Title: e.data.Title, Phase: "waiting"}
	answered := 0
	if p := e.find(e.data.Current); p != nil {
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
	screen.Answered, screen.People, screen.Code = &answered, &people, e.data.Code
	host := screen
	for _, p := range e.data.Polls {
		host.Polls = append(host.Polls, listed{p.ID, p.Question, p.Phase, p.Live})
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
	v.Event = e.data.ID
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
	ok, err := e.st.Move(ctx, e.data.ID, p.ID, p.Phase, to, current)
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
	if now := e.find(e.data.Current); p == nil || p.Phase != store.PhaseReady || now != nil && now.Phase == store.PhaseOpen {
		return ErrNotNow
	}
	return e.move(ctx, p, store.PhaseOpen, id)
}

func (e *Event) Show(ctx context.Context, id int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.find(id)
	if p == nil || e.data.Current != id || p.Phase == store.PhaseReady {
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
			p = e.find(id) // the list may have grown meanwhile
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
	if p == nil || e.data.Current != id || p.Phase != store.PhaseShown && p.Phase != store.PhaseHidden {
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

func (e *Event) AddPoll(ctx context.Context, p store.Poll) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.st.AddPoll(ctx, e.data.ID, p); err != nil {
		return err
	}
	data, err := e.st.LoadEvent(ctx, e.data.ID)
	if err != nil {
		return err
	}
	e.data = data
	return e.publish(ctx)
}
