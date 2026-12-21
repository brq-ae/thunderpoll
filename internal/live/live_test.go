package live

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"thunderpoll/internal/store"
)

func setup(t *testing.T, liveResults bool) (*store.Store, *Event) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	two := []store.Option{{Label: "one"}, {Label: "two"}}
	id, err := st.CreateEvent(ctx, 0, "Test", "ar", []store.Poll{{Question: "First?", Live: liveResults, Options: two}, {Question: "Second?", Options: two}})
	if err != nil {
		t.Fatal(err)
	}
	must(t, st.OpenEvent(ctx, id))
	m := NewManager(st)
	m.Grace = 300 * time.Millisecond
	e, err := m.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return st, e
}

func state(t *testing.T, e *Event, r Role) State {
	t.Helper()
	var s State
	if err := json.Unmarshal([]byte(e.State(r)), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func vote(t *testing.T, e *Event, person byte, option int) store.Saved {
	t.Helper()
	p := e.data.Polls[0]
	got, err := e.Vote(context.Background(), store.Vote{Poll: p.ID, Option: p.Options[option].ID, Seq: 1, Who: []byte{person}})
	must(t, err)
	return got
}

// refresh waits for the next grouped update by asking for it directly.
func refresh(t *testing.T, e *Event) {
	t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	must(t, e.publish(context.Background()))
}

func TestHiddenResultsNeverReachPhonesOrScreens(t *testing.T) {
	_, e := setup(t, false)
	p := e.data.Polls[0].ID
	must(t, e.Start(context.Background(), p))
	for i := range byte(8) {
		vote(t, e, i, 0)
	}
	refresh(t, e)
	if s := state(t, e, Phone); s.Results != nil || s.Answered != nil || s.Poll.Options[0].Letter != "أ" {
		t.Fatalf("phone sees %+v", s)
	}
	for _, r := range []Role{Screen, Host} {
		if s := state(t, e, r); s.Results != nil || *s.Answered != 8 {
			t.Fatalf("role %d sees %+v", r, s)
		}
	}
	must(t, e.Show(context.Background(), p))
	if s := state(t, e, Phone); s.Phase != "shown" || s.Results[0] != 8 {
		t.Fatalf("after showing: %+v", s)
	}
	must(t, e.Hide(context.Background(), p))
	if s := state(t, e, Phone); s.Phase != "hidden" || s.Results != nil {
		t.Fatalf("after hiding: %+v", s)
	}
}

func TestLiveResultsWaitForFiveAnswers(t *testing.T) {
	_, e := setup(t, true)
	must(t, e.Start(context.Background(), e.data.Polls[0].ID))
	for i := range byte(5) {
		refresh(t, e)
		if s := state(t, e, Phone); s.Results != nil {
			t.Fatalf("results visible after %d answers", i)
		}
		vote(t, e, i, 1)
	}
	refresh(t, e)
	if s := state(t, e, Phone); len(s.Results) != 2 || s.Results[1] != 5 {
		t.Fatalf("after five answers: %+v", s)
	}
}

func TestAnswersOnTheirWayStillCount(t *testing.T) {
	_, e := setup(t, false)
	ctx, p := context.Background(), e.data.Polls[0].ID
	must(t, e.Start(ctx, p))
	sub := e.Subscribe(Phone, "x")
	defer sub.Close()
	shown := make(chan error, 2)
	go func() { shown <- e.Show(ctx, p) }()
	for state(t, e, Phone).Phase != "closing" {
		<-sub.C
	}
	if err := e.UndoStart(ctx, p); !errors.Is(err, ErrNotNow) {
		t.Fatalf("undo while closing = %v", err)
	}
	must(t, e.Show(ctx, p)) // a second press
	if got := vote(t, e, 1, 1); !got.Open {
		t.Fatal("an answer sent just in time was refused")
	}
	must(t, <-shown)
	if s := state(t, e, Phone); s.Phase != "shown" || s.Results[1] != 1 {
		t.Fatalf("results = %+v", s)
	}
	if got := vote(t, e, 2, 0); got.Open || got.Option != 0 {
		t.Fatalf("an answer after the results was counted: %+v", got)
	}
}

func TestRepeatedAndWrongOrders(t *testing.T) {
	_, e := setup(t, false)
	ctx, p, q := context.Background(), e.data.Polls[0].ID, e.data.Polls[1].ID
	refused := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, ErrNotNow) {
			t.Errorf("%s = %v, want a refusal", name, err)
		}
	}
	refused("show before start", e.Show(ctx, p))
	refused("unknown question", e.Start(ctx, 999))
	must(t, e.Start(ctx, p))
	must(t, e.Start(ctx, p))
	refused("second question while one is open", e.Start(ctx, q))
	vote(t, e, 1, 0)
	must(t, e.UndoStart(ctx, p))
	must(t, e.UndoStart(ctx, p))
	if s := state(t, e, Phone); s.Phase != "waiting" || s.Poll != nil {
		t.Fatalf("after undo: %+v", s)
	}
	must(t, e.Start(ctx, p))
	must(t, e.Show(ctx, p))
	must(t, e.Show(ctx, p))
	refused("reopening a finished question", e.Start(ctx, p))
	refused("undo after the results", e.UndoStart(ctx, p))
	if s := state(t, e, Phone); s.Results[0] != 1 {
		t.Fatalf("the answer from before the undo was lost: %+v", s)
	}
	must(t, e.Start(ctx, q))
	must(t, e.UndoStart(ctx, q))
	if s := state(t, e, Phone); s.Poll.ID != p || s.Phase != "shown" {
		t.Fatalf("undo should return to the results before it: %+v", s)
	}
}

func TestRestartInTheMiddleOfAQuestion(t *testing.T) {
	st, e := setup(t, false)
	ctx, p := context.Background(), e.data.Polls[0].ID
	must(t, e.Start(ctx, p))
	vote(t, e, 1, 1)
	again, _, err := NewManager(st).ByCode(ctx, e.Code())
	must(t, err)
	if s := state(t, again, Host); s.Phase != "open" || *s.Answered != 1 {
		t.Fatalf("after a restart: %+v", s)
	}
}

func TestPeopleAreCountedOnce(t *testing.T) {
	_, e := setup(t, false)
	a, b := e.Subscribe(Phone, "a"), e.Subscribe(Phone, "a")
	c := e.Subscribe(Phone, "c")
	defer b.Close()
	defer e.Subscribe(Screen, "").Close()
	e.Seen("a")
	e.Seen("polling")
	a.Close()
	c.Close()
	refresh(t, e)
	if n := *state(t, e, Host).People; n != 3 { // a, polling, and c, who only just left
		t.Fatalf("people = %d, want 3", n)
	}
	e.mu.Lock()
	for who := range e.seen {
		e.seen[who] = time.Now().Add(-time.Minute)
	}
	e.mu.Unlock()
	refresh(t, e)
	if n := *state(t, e, Host).People; n != 1 {
		t.Fatalf("people later = %d, want 1", n)
	}
}

func TestQuietEventsEndByThemselves(t *testing.T) {
	st, e := setup(t, false)
	ctx := context.Background()
	m := NewManager(st)
	tomorrow := time.Now().Add(25 * time.Hour)
	held, err := m.Get(ctx, e.ID())
	must(t, err)
	phone := held.Subscribe(Phone, "a")
	must(t, m.tidy(ctx, time.Now()))
	must(t, m.tidy(ctx, tomorrow))
	if s := state(t, held, Host); s.Stage != "live" {
		t.Fatalf("ended while someone was there: %+v", s)
	}
	phone.Close()
	held.mu.Lock()
	clear(held.seen)
	held.mu.Unlock()
	must(t, m.tidy(ctx, tomorrow))
	if s := state(t, held, Host); s.Stage != "ended" {
		t.Fatalf("still live after a quiet day: %+v", s)
	}
}

func TestFinishedRehearsalsDisappear(t *testing.T) {
	st, e := setup(t, false)
	ctx := context.Background()
	m := NewManager(st)
	draft, err := st.CopyEvent(ctx, e.ID(), "Draft")
	must(t, err)
	id, err := m.Rehearse(ctx, draft)
	must(t, err)
	r, err := m.Get(ctx, id)
	must(t, err)
	must(t, r.End(ctx))
	must(t, m.tidy(ctx, time.Now()))
	if _, err := st.LoadEvent(ctx, id); err != nil {
		t.Fatalf("gone too early: %v", err)
	}
	must(t, m.tidy(ctx, time.Now().Add(2*time.Hour)))
	if _, err := m.Get(ctx, id); err != store.ErrNotFound {
		t.Fatalf("still there: %v", err)
	}
	if _, err := st.LoadEvent(ctx, draft); err != nil {
		t.Fatalf("the event itself is gone: %v", err)
	}
}
