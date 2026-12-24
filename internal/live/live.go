// Package live runs events: it is the single place that decides what phones,
// the big screen and the host see, and tells them when it changes.
package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"thunderpoll/internal/store"
)

// ErrNotNow means the action does not fit the current moment.
var ErrNotNow = errors.New("that is not possible right now")

// ErrChanged means another device changed the question since this one saw it.
var ErrChanged = errors.New("changed on another device")

type Role int

const (
	Phone Role = iota
	Screen
	Host
	Helper // approves and hides questions, with a link instead of an account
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
	// Reading is how long people see a quiz question before its answers, so
	// that fast readers have no head start.
	Reading time.Duration

	mu     sync.Mutex
	events map[int64]*Event
}

func NewManager(st *store.Store) *Manager {
	return &Manager{st: st, Grace: 700 * time.Millisecond, Reading: 3500 * time.Millisecond, events: map[int64]*Event{}}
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
	e := &Event{id: data.ID, st: m.st, grace: m.Grace, reading: m.Reading, data: data, subs: map[*Sub]struct{}{}, streams: map[string]int{}, seen: map[string]time.Time{}}
	if err := e.loadPlayers(ctx); err != nil {
		return nil, err
	}
	if err := e.loadQuestions(ctx); err != nil {
		return nil, err
	}
	if err := e.publish(ctx); err != nil {
		return nil, err
	}
	if p := e.find(e.data.Current); p != nil {
		e.whenRead(p)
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

// Discard removes a new event that was left empty. Anything else is kept, and
// that is not a mistake, so it says nothing.
func (m *Manager) Discard(ctx context.Context, id int64, untitled []string) error {
	if err := m.st.TidyEvent(ctx, id, untitled); errors.Is(err, store.ErrNotFound) {
		return nil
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

// Both are promised on the privacy page.
const (
	keepBackups = 30 * 24 * time.Hour
	keepNames   = 30 * 24 * time.Hour // and typed answers, after the event
)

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
	if err := m.st.EmptyBin(ctx, now.Add(-store.KeepDeleted)); err != nil {
		return err
	}
	if err := m.st.Forget(ctx, now.Add(-store.ReopenFor), now.Add(-keepNames)); err != nil {
		return err
	}
	m.mu.Lock()
	for id, e := range m.events {
		if e.discarded(now.Add(-time.Hour)) || e.over(now.Add(-store.ReopenFor)) {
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

// ByCode finds an event by a join code. old says the code was replaced: it
// still works for people already in.
func (m *Manager) ByCode(ctx context.Context, code string) (e *Event, old bool, err error) {
	id, old, err := m.st.CodeOf(ctx, code)
	if err != nil {
		return nil, false, err
	}
	e, err = m.Get(ctx, id)
	return e, old, err
}

type view struct {
	body    string
	version int64
}

type Event struct {
	id      int64
	st      *store.Store
	grace   time.Duration
	reading time.Duration

	mu      sync.Mutex
	data    store.Event
	closing int64 // the poll whose last answers are being collected
	views   [roles]view
	version int64
	subs    map[*Sub]struct{}
	streams map[string]int       // open live channels per phone
	seen    map[string]time.Time // phones that check regularly or just left
	waiting bool                 // a refresh is already planned

	players map[string]*player // only in events with a quiz
	ranking []*player          // everyone with points, best first
	stale   bool               // the scores must be worked out again
	turn    int                // grows when phones must look at themselves again

	questions []store.Question
	liked     map[string]map[int64]bool // who liked which question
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
	Kind     string   `json:"kind,omitempty"` // empty for a plain question
	// Only for a scale:
	Low  string `json:"low,omitempty"`
	High string `json:"high,omitempty"`
	// Only for a quiz question:
	StartsAt int64 `json:"startsAt,omitempty"`
	Seconds  int   `json:"seconds,omitempty"`
	Strict   bool  `json:"strict,omitempty"`
	// Only once the answer is shown:
	Cancelled bool     `json:"cancelled,omitempty"`
	Correct   int64    `json:"correct,omitempty"`
	Accepted  []string `json:"accepted,omitempty"`
	Right     *int     `json:"right,omitempty"`
	Total     int      `json:"total,omitempty"`
	Final     bool     `json:"final,omitempty"` // too late to correct it
}

type listed struct {
	ID       int64  `json:"id"`
	Question string `json:"question"`
	Phase    string `json:"phase"`
	Live     bool   `json:"live"`
	// For editing:
	Options  []string `json:"options"`
	Complete bool     `json:"complete"`
	Kind     string   `json:"kind,omitempty"`
	Correct  int      `json:"correct"` // the place of the right answer, or -1
	Seconds  int      `json:"seconds,omitempty"`
	Strict   bool     `json:"strict,omitempty"`
	Low      string   `json:"low,omitempty"`
	High     string   `json:"high,omitempty"`
	// Ver changes whenever the question does, so Undo can tell.
	Ver string `json:"ver"`
}

// State is what a device draws. Phones never receive results early: the fields
// stay out of the message, rather than being hidden on the phone.
type State struct {
	Title    string `json:"title"`
	Phase    string `json:"phase"` // soon, waiting, reading, open, closing, shown, hidden, ended
	Poll     *poll  `json:"poll,omitempty"`
	Results  []int  `json:"results,omitempty"`
	Answered *int   `json:"answered,omitempty"`
	People   *int   `json:"people,omitempty"`
	Code     string `json:"code,omitempty"`
	Closed   bool   `json:"closed,omitempty"` // new people can't join
	// Rehearsal marks every screen, so nobody takes it for the real event.
	Rehearsal bool   `json:"rehearsal,omitempty"`
	Board     []line `json:"board,omitempty"`
	Words     []word `json:"words,omitempty"` // a word cloud, once it is shown
	// Questions from the audience, while they are open:
	QA        string     `json:"qa,omitempty"`
	Questions []question `json:"questions,omitempty"`
	Spotlight *question  `json:"spotlight,omitempty"` // only the screen and the host
	HelperOn  string     `json:"helper,omitempty"`    // only the host: the helper link
	Turn      int        `json:"turn,omitempty"`
	// Only for the host:
	Stage     string        `json:"stage,omitempty"` // draft, live, ended
	Lang      string        `json:"lang,omitempty"`
	EndedAt   int64         `json:"endedAt,omitempty"`
	Rehearses int64         `json:"rehearses,omitempty"`
	Polls     []listed      `json:"polls,omitempty"`
	Top       []line        `json:"top,omitempty"`   // who a leaderboard would show
	Given     []store.Given `json:"given,omitempty"` // typed answers not accepted
}

var letters = map[string][]string{
	"en": {"A", "B", "C", "D", "E", "F"},
	"ar": {"أ", "ب", "ج", "د", "هـ", "و"},
}

// letter names an option on screen. A scale's points are their own names.
func (e *Event) letter(p *store.Poll, i int) string {
	if p.Kind == store.KindScale {
		return p.Options[i].Label
	}
	return letters[e.data.Lang][i]
}

func (e *Event) ID() int64 { return e.id }

func (e *Event) Code() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.data.Code
}

// Joining says whether new people may join.
func (e *Event) Joining() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.data.Joining
}

// SetJoining lets new people join, or stops them. People already in stay.
func (e *Event) SetJoining(ctx context.Context, open bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.reload(ctx, e.st.SetJoining(ctx, e.id, open))
}

// NewCode gives the event a new join code. With clear, everyone has to join
// again with it.
func (e *Event) NewCode(ctx context.Context, clear bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.reload(ctx, e.st.NewCode(ctx, e.id, clear))
}
func (e *Event) Owner() int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.data.Owner
}

func (e *Event) Title() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.data.Title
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

// over says whether this ended before then and nobody is looking at it.
func (e *Event) over(then time.Time) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.data.State == store.Ended && e.data.EndedAt < then.Unix() && len(e.subs) == 0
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
	if err := e.savePlayers(ctx); err != nil {
		return err
	}
	if e.stale {
		if err := e.score(ctx); err != nil {
			return err
		}
	}
	phone := State{Title: e.data.Title, Phase: "waiting", Rehearsal: e.data.Rehearses != 0, Turn: e.turn}
	answered := 0
	var given []store.Given
	var review []word // the host sees every word as it comes in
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
		for _, n := range counts {
			answered += n
		}
		phone.Poll = &poll{ID: p.ID, Question: p.Question, Low: p.Low, High: p.High}
		if p.Kind != store.KindChoice {
			phone.Poll.Kind = p.Kind
		}
		results := make([]int, len(p.Options))
		if p.Kind == store.KindChoice || p.Kind == store.KindQuiz || p.Kind == store.KindScale {
			for i, o := range p.Options {
				phone.Poll.Options = append(phone.Poll.Options, option{o.ID, o.Label, e.letter(p, i)})
				results[i] = counts[o.ID]
			}
		}
		switch {
		case p.Quiz():
			if given, err = e.quizView(ctx, p, &phone, counts, answered, results); err != nil {
				return err
			}
		case p.Kind == store.KindBoard:
			phone.Board = e.top(5, false)
		case p.Kind == store.KindPodium:
			phone.Board = e.top(3, false)
		case p.Kind == store.KindCloud || p.Kind == store.KindText:
			if review, err = e.words(ctx, p, true); err != nil {
				return err
			}
			if p.Phase == store.PhaseShown {
				if phone.Words, err = e.words(ctx, p, false); err != nil {
					return err
				}
				phone.Words = most(phone.Words)
			}
		case p.Phase == store.PhaseShown || p.Live && p.Phase == store.PhaseOpen && answered >= minimumLive:
			phone.Results = results
		}
	}
	var all State // every question, for the host and the helper
	e.questionViews(&phone, &all)
	people := e.people()
	screen := phone
	screen.Questions = nil // the room sees only the one the host puts up
	screen.Spotlight = e.spotlight()
	screen.Answered, screen.People, screen.Code = &answered, &people, e.data.Code
	screen.Closed = e.data.State == store.Live && !e.data.Joining
	host := screen
	host.Questions = all.Questions
	host.HelperOn = e.data.Helper
	host.Stage, host.Lang, host.EndedAt = e.data.State, e.data.Lang, e.data.EndedAt
	host.Rehearses = e.data.Rehearses
	host.Given = given
	if review != nil {
		host.Words = review
	}
	if e.data.State == store.Live {
		host.Top = e.top(5, true)
	}
	for _, p := range e.data.Polls {
		l := listed{ID: p.ID, Question: p.Question, Phase: p.Phase, Live: p.Live, Options: []string{}, Complete: p.Complete(), Correct: -1, Ver: p.Version()}
		for i, o := range p.Options {
			l.Options = append(l.Options, o.Label)
			if o.Correct {
				l.Correct = i
			}
		}
		if p.Kind != store.KindChoice {
			l.Kind = p.Kind
		}
		if p.Quiz() {
			l.Seconds, l.Strict = p.Seconds, p.Strict
		}
		l.Low, l.High = p.Low, p.High
		host.Polls = append(host.Polls, l)
	}
	helper := State{Title: e.data.Title, Phase: phone.Phase, QA: all.QA, Questions: all.Questions, Rehearsal: phone.Rehearsal}
	if e.data.State != store.Live {
		helper.Phase = "ended"
	}
	for role, st := range [roles]State{Phone: phone, Screen: screen, Host: host, Helper: helper} {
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

// quizView fills in a quiz question. Until the host shows the answer, nothing
// that is sent gives it away.
func (e *Event) quizView(ctx context.Context, p *store.Poll, phone *State, counts map[int64]int, answered int, results []int) (given []store.Given, err error) {
	v := phone.Poll
	v.StartsAt, v.Seconds, v.Strict = p.StartedAt, p.Seconds, p.Strict
	if p.Phase == store.PhaseOpen && time.Now().UnixMilli() < p.StartedAt {
		phone.Phase, v.Options = "reading", nil
	}
	if p.Phase != store.PhaseShown {
		return nil, nil
	}
	v.Final = p.Settled
	if v.Cancelled = p.Cancelled; p.Cancelled {
		v.Options = nil
		return nil, nil
	}
	right := 0
	for _, o := range p.Options {
		if o.Correct {
			right += counts[o.ID]
			v.Correct = o.ID
		}
	}
	v.Right, v.Total = &right, answered
	if p.Kind == store.KindQuiz {
		phone.Results = results
		return nil, nil
	}
	v.Correct = 0
	for _, o := range p.Options {
		v.Accepted = append(v.Accepted, o.Label)
	}
	return e.given(ctx, p)
}

// whenRead shows the answers as soon as the reading time is over.
func (e *Event) whenRead(p *store.Poll) {
	if wait := time.Until(time.UnixMilli(p.StartedAt)); p.Quiz() && p.Phase == store.PhaseOpen && wait > 0 {
		time.AfterFunc(wait+5*time.Millisecond, func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			e.mu.Lock()
			defer e.mu.Unlock()
			if err := e.publish(ctx); err != nil {
				slog.Error("Showing the answers failed", "error", err)
			}
		})
	}
}

// State returns the newest view as JSON, with "v" growing on every change.
// "now" lets a device count down correctly even if its own clock is wrong.
func (e *Event) State(role Role) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	v := e.views[role]
	return fmt.Sprintf(`{"v":%d,"now":%d,%s`, v.version, time.Now().UnixMilli(), v.body[1:])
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

// ErrTooLong refuses an answer longer than its question takes: a few
// sentences for open text, a few words for anything else.
var ErrTooLong = errors.New("that answer is too long")

// ErrRude refuses a name the word filter catches. It would be on the big screen.
var ErrRude = errors.New("that name uses a word that is not allowed")

func (e *Event) Vote(ctx context.Context, v store.Vote) (store.Saved, error) {
	v.Event = e.id
	e.mu.Lock()
	if p := e.find(v.Poll); p != nil && p.Kind != store.KindText && utf8.RuneCountInString(v.Text) > 60 {
		e.mu.Unlock()
		return store.Saved{}, ErrTooLong
	}
	if p := e.find(v.Poll); p != nil && p.Quiz() {
		took, ok := e.inTime(p, string(v.Who))
		if !ok {
			e.mu.Unlock()
			return e.st.Choice(ctx, v.Poll, v.Who)
		}
		v.Took = took
	}
	e.mu.Unlock()
	saved, err := e.st.Vote(ctx, v)
	if err == nil {
		e.mu.Lock()
		e.refreshSoon()
		e.mu.Unlock()
	}
	return saved, err
}

// move saves a change first and only then tells anyone about it.
func (e *Event) move(ctx context.Context, p *store.Poll, to string, current, started int64) error {
	ok, err := e.st.Move(ctx, e.id, p.ID, p.Phase, to, current, started, e.people())
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotNow
	}
	p.Phase, p.StartedAt, e.data.Current = to, started, current
	e.stale = true
	e.whenRead(p)
	return e.publish(ctx)
}

// Every action names its poll and the result it wants. Repeating one, by a
// double press or a retry, therefore changes nothing.

func (e *Event) Start(ctx context.Context, id int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.find(id)
	if p != nil && e.data.Current == id && (p.Phase == store.PhaseOpen || p.Board() && p.Phase == store.PhaseShown) {
		return nil
	}
	if now := e.find(e.data.Current); p == nil || e.data.State != store.Live || !p.Complete() || p.Phase != store.PhaseReady || now != nil && now.Phase == store.PhaseOpen {
		return ErrNotNow
	}
	if p.Board() {
		return e.move(ctx, p, store.PhaseShown, id, 0)
	}
	start := time.Now()
	if p.Quiz() {
		start = start.Add(e.reading)
	}
	return e.move(ctx, p, store.PhaseOpen, id, start.UnixMilli())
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
	if err := e.move(ctx, p, store.PhaseShown, id, p.StartedAt); err != nil {
		// Still open: phones must not stay on "closing".
		return errors.Join(err, e.publish(ctx))
	}
	return nil
}

func (e *Event) Hide(ctx context.Context, id int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.find(id)
	if p == nil || e.data.State != store.Live || e.data.Current != id || p.Quiz() || p.Board() || p.Phase != store.PhaseShown && p.Phase != store.PhaseHidden {
		return ErrNotNow
	}
	if p.Phase == store.PhaseHidden {
		return nil
	}
	return e.move(ctx, p, store.PhaseHidden, id, p.StartedAt)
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
	if p == nil || p.Phase != store.PhaseOpen && !(p.Board() && p.Phase == store.PhaseShown && e.data.Current == id) || e.data.State != store.Live || e.closing == id {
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
	return e.move(ctx, p, store.PhaseReady, before, 0)
}

// Change saves an edit and then shows everyone the event as it is now.
func (e *Event) Change(ctx context.Context, edit func() error) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.change(ctx, edit)
}

// ChangePoll is Change for one question, only while it is still the version
// the host last saw, unless expect is empty.
func (e *Event) ChangePoll(ctx context.Context, id int64, expect string, edit func() error) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if expect != "" {
		if p := e.find(id); p == nil {
			return ErrNotNow
		} else if p.Version() != expect {
			return ErrChanged
		}
	}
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
	e.data, e.stale = data, true
	if err := e.loadQuestions(ctx); err != nil {
		return err
	}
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
	if p := e.find(e.data.Current); p != nil && p.Kind == store.KindTyped && p.Phase == store.PhaseOpen {
		if err := e.grade(ctx, p); err != nil {
			return err
		}
	}
	if err := e.score(ctx); err != nil {
		return err
	}
	totals := map[int64]int{}
	for _, p := range e.players {
		totals[p.ID] = p.total
	}
	return e.change(ctx, func() error {
		if err := e.st.EndEvent(ctx, e.id, e.people(), totals); err != nil {
			return err
		}
		return e.loadPlayers(ctx)
	})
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
	Question  string   `json:"question"`
	Kind      string   `json:"kind,omitempty"`
	Options   []option `json:"options,omitempty"`
	Results   []int    `json:"results,omitempty"`
	Total     int      `json:"total"`
	Right     int      `json:"right,omitempty"`
	Correct   int64    `json:"correct,omitempty"`
	Accepted  []string `json:"accepted,omitempty"`
	Cancelled bool     `json:"cancelled,omitempty"`
	Low       string   `json:"low,omitempty"`
	High      string   `json:"high,omitempty"`
	Words     []word   `json:"words,omitempty"`
}

type Summary struct {
	Questions []Result   `json:"questions"`
	Winners   []line     `json:"winners,omitempty"`
	Asked     []question `json:"asked,omitempty"` // by the audience, as everyone saw them
}

// Results lists every question that was asked and is no longer open, and who
// did best in the quiz.
func (e *Event) Results(ctx context.Context) (Summary, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := Summary{Questions: []Result{}, Winners: e.top(10, false)}
	asked, err := e.st.Questions(ctx, e.id)
	if err != nil {
		return out, err
	}
	for _, q := range asked {
		if q.State == store.Shown {
			out.Asked = append(out.Asked, question{ID: q.ID, Text: q.Text, Name: q.Name, Likes: q.Likes})
		}
	}
	slices.SortStableFunc(out.Asked, func(a, b question) int { return b.Likes - a.Likes })
	for _, p := range e.data.Polls {
		if p.Board() || p.Phase != store.PhaseShown && p.Phase != store.PhaseHidden {
			continue
		}
		counts, err := e.st.Counts(ctx, p.ID)
		if err != nil {
			return out, err
		}
		r := Result{Question: p.Question, Cancelled: p.Cancelled, Low: p.Low, High: p.High}
		if p.Kind == store.KindCloud || p.Kind == store.KindText {
			if r.Words, err = e.words(ctx, &p, false); err != nil {
				return out, err
			}
		}
		if p.Kind != store.KindChoice {
			r.Kind = p.Kind
		}
		for _, n := range counts {
			r.Total += n
		}
		for i, o := range p.Options {
			if o.Correct {
				r.Right += counts[o.ID]
			}
			if p.Kind == store.KindTyped {
				r.Accepted = append(r.Accepted, o.Label)
				continue
			}
			if o.Correct {
				r.Correct = o.ID
			}
			r.Options = append(r.Options, option{o.ID, o.Label, e.letter(&p, i)})
			r.Results = append(r.Results, counts[o.ID])
		}
		out.Questions = append(out.Questions, r)
	}
	return out, nil
}
