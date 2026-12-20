package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"thunderpoll/internal/store"
)

func TestPoints(t *testing.T) {
	for _, c := range []struct {
		took          int64
		seconds, want int
	}{{0, 30, 1000}, {1000, 30, 1000}, {11750, 30, 900}, {22500, 30, 800}, {90000, 30, 800}, {3000, 5, 855}, {0, 300, 1000}} {
		if got := points(c.took, c.seconds); got != c.want {
			t.Errorf("points(%d, %d) = %d, want %d", c.took, c.seconds, got, c.want)
		}
	}
}

func TestTypedAnswersAreComparedKindly(t *testing.T) {
	for _, same := range [][]string{
		{"Cairo", " cairo ", "CAIRO!", "Caïro"},
		{"القاهرة", "القاهره", "القَاهِرة", "القـاهرة"},
		{"أحمد", "احمد", "إحمد"}, {"على", "علي"},
		{"New York", "new-york", "New  York."}, {"12", "١٢"}, {"C++", "c++"},
	} {
		for _, s := range same[1:] {
			if plain(s) != plain(same[0]) {
				t.Errorf("%q is not taken for %q", s, same[0])
			}
		}
	}
	for _, c := range [][2]string{{"Cairo", "Cairns"}, {"C++", "C#"}, {"مصر", "قطر"}, {"?", "!"}} {
		if plain(c[0]) == plain(c[1]) {
			t.Errorf("%q is taken for %q", c[0], c[1])
		}
	}
}

func right(label string) store.Option { return store.Option{Label: label, Correct: true} }

func quiz(t *testing.T, strict bool) (*store.Store, *Manager, *Event) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	must(t, err)
	t.Cleanup(func() { st.Close() })
	id, err := st.CreateEvent(ctx, 0, "Quiz", "en", []store.Poll{
		{Kind: "quiz", Question: "Capital of Australia?", Seconds: 10, Strict: strict, Options: []store.Option{{Label: "Sydney"}, right("Canberra")}},
		{Kind: "typed", Question: "Capital of Egypt?", Seconds: 10, Strict: strict, Options: []store.Option{right("Cairo")}},
		{Kind: "board"},
		{Kind: "podium"},
	})
	must(t, err)
	must(t, st.OpenEvent(ctx, id))
	m := NewManager(st)
	m.Grace, m.Reading = time.Millisecond, 0
	e, err := m.Get(ctx, id)
	must(t, err)
	return st, m, e
}

func (e *Event) about(t *testing.T, who string) (s struct {
	State
	Me *me
}) {
	t.Helper()
	must(t, json.Unmarshal([]byte(e.PhoneState(who)), &s))
	return s
}

// later pretends that a question started some time ago.
func (e *Event) later(d time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.find(e.data.Current).StartedAt -= d.Milliseconds()
}

var seq int64

func answer(t *testing.T, e *Event, who string, poll, option int, text string) store.Saved {
	t.Helper()
	seq++
	v := store.Vote{Poll: e.data.Polls[poll].ID, Seq: seq, Who: []byte(who), Text: text}
	if text == "" {
		v.Option = e.data.Polls[poll].Options[option].ID
	}
	got, err := e.Vote(context.Background(), v)
	must(t, err)
	return got
}

func TestAWholeQuiz(t *testing.T) {
	st, m, e := quiz(t, false)
	ctx := context.Background()
	id := func(i int) int64 { return e.data.Polls[i].ID }
	names := map[string]bool{}
	for i := range 40 {
		name := e.about(t, fmt.Sprintf("%016d", i)).Me.Name
		if names[name] || name == "" {
			t.Fatalf("name %q twice", name)
		}
		names[name] = true
	}
	const fast, slow, wrong = "fast-fast-fast-f", "slow-slow-slow-s", "wrong-wrong-wron"

	must(t, e.Start(ctx, id(0)))
	for _, role := range []Role{Phone, Screen} {
		if body := e.State(role); strings.Contains(body, "correct") || strings.Contains(body, "right") || strings.Contains(body, "results") {
			t.Fatalf("the answer leaks: %s", body)
		}
	}
	answer(t, e, fast, 0, 1, "")
	answer(t, e, wrong, 0, 0, "")
	e.later(20 * time.Second)
	if got := answer(t, e, slow, 0, 1, ""); !got.Open {
		t.Fatal("after the bonus, an answer must still count")
	}
	answer(t, e, fast, 0, 1, "") // sending it again costs nothing
	must(t, e.Show(ctx, id(0)))
	if s := e.about(t, fast); !s.Me.Right || s.Me.Points != 1000 || s.Me.Place != 1 || s.Poll.Correct != e.data.Polls[0].Options[1].ID || *s.Poll.Right != 2 || s.Poll.Total != 3 {
		t.Fatalf("fast = %+v %+v", s.Me, s.Poll)
	}
	if s := e.about(t, slow); s.Me.Points != 800 || s.Me.Place != 2 {
		t.Fatalf("slow = %+v", s.Me)
	}
	if s := e.about(t, wrong); s.Me.Right || s.Me.Points != 0 || s.Me.Place != 0 {
		t.Fatalf("wrong = %+v", s.Me)
	}
	if err := e.Hide(ctx, id(0)); !errors.Is(err, ErrNotNow) {
		t.Errorf("hiding a quiz answer = %v", err)
	}
	// The host got it wrong: scores follow the correction.
	must(t, e.Correct(ctx, id(0), e.data.Polls[0].Options[0].ID))
	if a, b := e.about(t, fast).Me, e.about(t, wrong).Me; a.Total != 0 || b.Total != 1000 || !b.Right {
		t.Fatalf("after correcting: %+v %+v", a, b)
	}
	must(t, e.Correct(ctx, id(0), e.data.Polls[0].Options[1].ID))

	must(t, e.Start(ctx, id(1)))
	if body := e.State(Phone) + e.State(Screen); strings.Contains(body, "Cairo") {
		t.Fatalf("the accepted answer leaks: %s", body)
	}
	if got := answer(t, e, fast, 1, 0, "caïro"); got.Text != "caïro" || got.Option != 0 {
		t.Fatalf("typed = %+v", got)
	}
	answer(t, e, slow, 1, 0, "Al Qahira")
	answer(t, e, wrong, 1, 0, "Al-Qahira")
	must(t, e.Show(ctx, id(1)))
	if s := state(t, e, Host); len(s.Given) != 1 || s.Given[0].N != 2 || *s.Poll.Right != 1 {
		t.Fatalf("host sees %+v %+v", s.Given, s.Poll)
	}
	if strings.Contains(e.State(Screen)+e.PhoneState(fast), "Qahira") {
		t.Fatal("typed answers reach the room")
	}
	must(t, e.Accept(ctx, id(1), "al qahira"))
	if s := e.about(t, slow); s.Me.Total != 1800 || !s.Me.Right || *s.Poll.Right != 3 || len(s.Poll.Accepted) != 2 {
		t.Fatalf("after accepting: %+v %+v", s.Me, s.Poll)
	}
	must(t, e.Cancel(ctx, id(1)))
	if s := e.about(t, slow); s.Me.Total != 800 || !s.Poll.Cancelled || s.Poll.Accepted != nil {
		t.Fatalf("after cancelling: %+v %+v", s.Me, s.Poll)
	}

	// The host checks the names; what they saw must stay true.
	top := state(t, e, Host).Top
	if len(top) != 2 || top[0].Score != 1000 || top[0].ID == 0 {
		t.Fatalf("preview = %+v", top)
	}
	if err := e.Name(ctx, fast, "Rude"); !errors.Is(err, ErrNotNow) {
		t.Errorf("changing a name during the check = %v", err)
	}
	must(t, e.Rename(ctx, top[0].ID))
	if s := e.about(t, fast); s.Me.Name == top[0].Name || s.Me.Rename {
		t.Errorf("after replacing the name: %+v", s.Me)
	}
	must(t, e.Start(ctx, id(2)))
	must(t, e.Start(ctx, id(2)))
	if s := state(t, e, Screen); s.Phase != "shown" || len(s.Board) != 2 || s.Board[0].Score != 1000 || s.Board[0].ID != 0 {
		t.Fatalf("board = %+v", s)
	}
	must(t, e.UndoStart(ctx, id(2)))
	must(t, e.Start(ctx, id(2)))

	// A restart loses nothing, and ending keeps the scores without the answers.
	again, err := func() (*Event, error) { m2 := NewManager(st); return m2.Get(ctx, e.ID()) }()
	must(t, err)
	if s := again.about(t, slow); s.Me.Total != 800 || s.Me.Name != e.about(t, slow).Me.Name {
		t.Fatalf("after a restart: %+v", s.Me)
	}
	must(t, e.End(ctx))
	if s := e.about(t, slow); s.Phase != "ended" || s.Me.Total != 800 {
		t.Fatalf("after the end: %+v", s)
	}
	sum, err := e.Results(ctx)
	must(t, err)
	if len(sum.Questions) != 2 || sum.Questions[0].Right != 2 || !sum.Questions[1].Cancelled || len(sum.Winners) != 2 || sum.Winners[0].Score != 1000 {
		t.Fatalf("summary = %+v", sum)
	}
	must(t, e.Reopen(ctx))
	if s := e.about(t, fast); s.Me.Total != 1000 {
		t.Fatalf("after opening it again: %+v", s.Me)
	}
	must(t, e.UndoStart(ctx, id(2)))
	if err := e.Correct(ctx, id(1), 1); !errors.Is(err, ErrNotNow) {
		t.Errorf("correcting a settled question = %v", err)
	}
	if !e.about(t, fast).Poll.Final {
		t.Error("the host is offered a correction that can't be made")
	}
	must(t, e.Start(ctx, id(3)))
	if s := state(t, e, Screen); len(s.Board) != 2 {
		t.Fatalf("podium = %+v", s)
	}
	must(t, e.End(ctx))

	// Later, the app forgets who the players were, and then their names.
	must(t, m.tidy(ctx, time.Now().Add(25*time.Hour)))
	e, err = m.Get(ctx, e.ID())
	must(t, err)
	if s := e.about(t, fast); s.Me != nil {
		t.Fatalf("still known after a day: %+v", s.Me)
	}
	if sum, _ = e.Results(ctx); len(sum.Winners) != 2 {
		t.Fatalf("winners after a day = %+v", sum.Winners)
	}
	must(t, m.tidy(ctx, time.Now().Add(31*24*time.Hour)))
	e, err = m.Get(ctx, e.ID())
	must(t, err)
	if sum, _ = e.Results(ctx); len(sum.Winners) != 0 || sum.Questions[0].Right != 2 {
		t.Fatalf("after a month = %+v", sum)
	}
	if left, err := st.Unmatched(ctx, id(1)); err != nil || len(left) != 0 {
		t.Fatalf("typed answers after a month = %v, %v", left, err)
	}
}

func TestStrictQuizAndMoreTime(t *testing.T) {
	_, _, e := quiz(t, true)
	ctx, p := context.Background(), e.data.Polls[0].ID
	const a, b = "aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb"
	e.about(t, a)
	must(t, e.More(ctx, b))
	if !e.about(t, b).Me.More || e.about(t, a).Me.More {
		t.Fatal("more time went to the wrong person")
	}
	must(t, e.Start(ctx, p))
	e.later(12 * time.Second)
	if got := answer(t, e, a, 0, 1, ""); got.Open || got.Option != 0 {
		t.Fatalf("an answer after the time = %+v", got)
	}
	if got := answer(t, e, b, 0, 1, ""); !got.Open || got.Option == 0 {
		t.Fatalf("an answer with more time = %+v", got)
	}
	e.later(20 * time.Second)
	if got := answer(t, e, b, 0, 0, ""); got.Open || got.Option != e.data.Polls[0].Options[1].ID {
		t.Fatalf("a change after three times the limit = %+v", got)
	}
}

func TestReadingTime(t *testing.T) {
	_, _, e := quiz(t, false)
	ctx, p := context.Background(), e.data.Polls[0].ID
	e.reading = 200 * time.Millisecond
	must(t, e.Start(ctx, p))
	if s := state(t, e, Phone); s.Phase != "reading" || s.Poll.Question == "" || s.Poll.Options != nil {
		t.Fatalf("while reading: %+v", s)
	}
	if got := answer(t, e, "aaaaaaaaaaaaaaaa", 0, 1, ""); got.Open {
		t.Fatal("an answer came in before the options were shown")
	}
	sub := e.Subscribe(Screen, "")
	defer sub.Close()
	for until := time.After(3 * time.Second); state(t, e, Phone).Phase != "open"; {
		select {
		case <-sub.C:
		case <-until:
			t.Fatal("the options never appeared")
		}
	}
	must(t, e.UndoStart(ctx, p))
	e.reading = time.Hour
	must(t, e.Start(ctx, p))
	must(t, e.Go(ctx, p))
	must(t, e.Go(ctx, p))
	if s := state(t, e, Phone); s.Phase != "open" || len(s.Poll.Options) != 2 {
		t.Fatalf("after skipping the reading time: %+v", s)
	}
}

func TestTiesShareAPlace(t *testing.T) {
	_, _, e := quiz(t, false)
	ctx := context.Background()
	must(t, e.Start(ctx, e.data.Polls[0].ID))
	for i := range 7 {
		answer(t, e, fmt.Sprintf("%016d", i), 0, 1, "")
	}
	e.later(5 * time.Second)
	answer(t, e, "slowslowslowslow", 0, 1, "")
	must(t, e.Show(ctx, e.data.Polls[0].ID))
	top := state(t, e, Host).Top
	if len(top) != 7 || top[0].Place != 1 || top[6].Place != 1 {
		t.Errorf("seven people with the same score = %+v", top)
	}
	if m := e.about(t, "slowslowslowslow").Me; m.Place != 8 {
		t.Errorf("the next one = %+v", m)
	}
}

func TestNames(t *testing.T) {
	_, _, e := quiz(t, false)
	ctx := context.Background()
	const a, b = "aaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbb"
	must(t, e.Name(ctx, a, "Sara"))
	if err := e.Name(ctx, b, "SARA"); !errors.Is(err, ErrTaken) {
		t.Errorf("a name twice = %v", err)
	}
	must(t, e.Name(ctx, a, "sara"))
	must(t, e.Name(ctx, b, ""))
	if n := e.about(t, b).Me.Name; n == "" {
		t.Error("no new name")
	}
	if e.about(t, "").Me != nil {
		t.Error("nobody got a name")
	}
}
