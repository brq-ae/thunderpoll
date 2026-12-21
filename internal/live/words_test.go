package live

import (
	"context"
	"testing"
	"time"

	"thunderpoll/internal/store"
)

func clouds(t *testing.T) (*store.Store, *Manager, *Event) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, t.TempDir())
	must(t, err)
	t.Cleanup(func() { st.Close() })
	scale := store.Poll{Kind: "scale", Question: "How ready are you?", Low: "Not at all", High: "Fully", Live: true}
	for _, n := range []string{"1", "2", "3", "4", "5"} {
		scale.Options = append(scale.Options, store.Option{Label: n})
	}
	id, err := st.CreateEvent(ctx, 0, "Words", "ar", []store.Poll{{Kind: "cloud", Question: "One word for this year?"}, scale})
	must(t, err)
	must(t, st.OpenEvent(ctx, id))
	m := NewManager(st)
	m.Grace = time.Millisecond
	e, err := m.Get(ctx, id)
	must(t, err)
	return st, m, e
}

func TestWordCloud(t *testing.T) {
	_, _, e := clouds(t)
	ctx := context.Background()
	cloud := e.data.Polls[0].ID
	must(t, e.Start(ctx, cloud))
	for i, w := range []string{"Busy", "busy!", " BUSY", "Growth", "growth", "idiot", "Idiot", "تعاون"} {
		answer(t, e, string(rune('a'+i)), 0, 0, w)
	}
	if _, err := e.Vote(ctx, store.Vote{Poll: cloud, Seq: 99, Who: []byte("z")}); err == nil {
		if got, _ := e.st.Choice(ctx, cloud, []byte("z")); got.Seq != 0 {
			t.Error("an empty word was saved")
		}
	}
	refresh(t, e)
	host := state(t, e, Host)
	if len(host.Words) != 4 || host.Words[0].N != 3 || host.Words[0].Text == "" || host.Words[1].N != 2 {
		t.Errorf("the host sees %+v", host.Words)
	}
	for _, r := range []Role{Phone, Screen} {
		if s := state(t, e, r); s.Words != nil {
			t.Errorf("role %d sees words before they are shown: %+v", r, s.Words)
		}
	}
	must(t, e.HideWord(ctx, cloud, "IDIOT", true))
	must(t, e.Show(ctx, cloud))
	for _, r := range []Role{Phone, Screen} {
		s := state(t, e, r)
		for _, w := range s.Words {
			if w.Hidden || plain(w.Text) == "idiot" {
				t.Errorf("role %d sees a hidden word: %+v", r, s.Words)
			}
		}
		if len(s.Words) != 3 {
			t.Errorf("role %d sees %+v", r, s.Words)
		}
	}
	host = state(t, e, Host)
	hidden := 0
	for _, w := range host.Words {
		if w.Hidden {
			hidden++
		}
	}
	if len(host.Words) != 4 || hidden != 1 {
		t.Errorf("the host sees %+v", host.Words)
	}
	// Answering is over once the cloud is shown.
	answer(t, e, "late", 0, 0, "late")
	if got, _ := e.st.Choice(ctx, cloud, []byte("late")); got.Text != "" {
		t.Error("a word was taken after the cloud was shown")
	}
	// A word can also be taken out while it is on screen, and put back.
	must(t, e.HideWord(ctx, cloud, "growth", true))
	if s := state(t, e, Screen); len(s.Words) != 2 {
		t.Errorf("after hiding: %+v", s.Words)
	}
	must(t, e.HideWord(ctx, cloud, "growth", false))
	if s := state(t, e, Screen); len(s.Words) != 3 {
		t.Errorf("after putting it back: %+v", s.Words)
	}
	if err := e.HideWord(ctx, e.data.Polls[1].ID, "x", true); err != ErrNotNow {
		t.Errorf("hiding a word of a scale: %v", err)
	}
	must(t, e.End(ctx))
	sum, err := e.Results(ctx)
	must(t, err)
	if len(sum.Questions) != 1 || len(sum.Questions[0].Words) != 3 || sum.Questions[0].Total != 8 {
		t.Errorf("results = %+v", sum)
	}
}

func TestCloudWordsAreKeptAsResults(t *testing.T) {
	st, m, e := clouds(t)
	ctx := context.Background()
	must(t, e.Start(ctx, e.data.Polls[0].ID))
	answer(t, e, "a", 0, 0, "busy")
	must(t, e.Show(ctx, e.data.Polls[0].ID))
	must(t, e.End(ctx))
	must(t, m.tidy(ctx, time.Now().Add(60*24*time.Hour)))
	e2, err := NewManager(st).Get(ctx, e.id)
	must(t, err)
	sum, err := e2.Results(ctx)
	must(t, err)
	if len(sum.Questions) != 1 || len(sum.Questions[0].Words) != 1 {
		t.Errorf("after 60 days: %+v", sum)
	}
}

func TestScale(t *testing.T) {
	_, _, e := clouds(t)
	ctx := context.Background()
	scale := e.data.Polls[1].ID
	must(t, e.Start(ctx, scale))
	s := state(t, e, Phone)
	if s.Poll.Low != "Not at all" || s.Poll.High != "Fully" || len(s.Poll.Options) != 5 || s.Poll.Options[4].Letter != "5" {
		t.Errorf("the phone sees %+v", s.Poll)
	}
	for i := range 5 {
		answer(t, e, string(rune('a'+i)), 1, i%2, "")
	}
	refresh(t, e)
	if s := state(t, e, Phone); len(s.Results) != 5 || s.Results[0] != 3 {
		t.Errorf("live results = %v", s.Results)
	}
}
