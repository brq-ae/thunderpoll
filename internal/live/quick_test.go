package live

import (
	"context"
	"testing"

	"thunderpoll/internal/store"
)

func TestQuickQuestions(t *testing.T) {
	st, _, e := clouds(t)
	ctx := context.Background()
	first := e.data.Polls[0].ID
	must(t, e.Start(ctx, first))
	if err := e.Quick(ctx, QuickYesNo); err != ErrNotNow {
		t.Errorf("a quick question while another is open: %v", err)
	}
	must(t, e.Show(ctx, first))
	must(t, e.Quick(ctx, QuickYesNo))
	p := state(t, e, Phone).Poll
	if p == nil || p.Question != "سؤال سريع" || len(p.Options) != 2 || p.Options[0].Label != "نعم" {
		t.Fatalf("the phone sees %+v", p)
	}
	// It goes right after the question before it, ahead of what was planned.
	if got := state(t, e, Host).Polls; len(got) != 3 || got[1].ID != p.ID || got[1].Phase != "open" || got[2].Kind != "scale" {
		t.Errorf("the list is %+v", got)
	}
	answer(t, e, "a", 1, 0, "")
	must(t, e.Show(ctx, p.ID))
	for _, kind := range []string{QuickABCD, QuickScale, QuickCloud} {
		must(t, e.Quick(ctx, kind))
		must(t, e.Show(ctx, e.data.Current))
	}
	if err := e.Quick(ctx, "other"); err != ErrNotNow {
		t.Errorf("an unknown kind: %v", err)
	}

	// Rehearsals are for trying this out, so it works there too.
	draft, err := st.CreateEvent(ctx, 0, "Draft", "en", []store.Poll{{Question: "Q", Options: []store.Option{{Label: "a"}, {Label: "b"}}}})
	must(t, err)
	r, err := st.Rehearse(ctx, draft)
	must(t, err)
	m := NewManager(st)
	re, err := m.Get(ctx, r)
	must(t, err)
	must(t, re.Quick(ctx, QuickCloud))
	if s := state(t, re, Phone); s.Poll == nil || s.Poll.Kind != "cloud" || s.Poll.Question != "Quick question" {
		t.Errorf("in a rehearsal: %+v", s.Poll)
	}
}
