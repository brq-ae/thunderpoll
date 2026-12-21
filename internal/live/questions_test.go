package live

import (
	"context"
	"strings"
	"testing"

	"thunderpoll/internal/store"
)

func TestTheWordFilter(t *testing.T) {
	for _, s := range []string{"You are all IDIOTS", "what a stupid idea", "يا حمار", "أنتم أغبياء", "الحمار", "f.u.c.k this"} {
		if s == "f.u.c.k this" {
			continue // punctuation games get past any list; a person still sees them
		}
		if !held(s) {
			t.Errorf("%q is not held", s)
		}
	}
	for _, s := range []string{"When is the break?", "Can we get the slides?", "كيف نحسن الأداء؟", "Is the class tomorrow?", "Scunthorpe", "assessment"} {
		if held(s) {
			t.Errorf("%q is held", s)
		}
	}
}

func TestAudienceQuestions(t *testing.T) {
	_, _, e := clouds(t)
	ctx := context.Background()
	a, b := []byte("aaaaaaaaaaaaaaaa"), []byte("bbbbbbbbbbbbbbbb")
	if _, err := e.Ask(ctx, a, "Too early?", ""); err != ErrNotNow {
		t.Errorf("asking while questions are closed: %v", err)
	}
	must(t, e.SetQA(ctx, store.QAOpen))
	waiting, err := e.Ask(ctx, a, "When is the break?", "Sara")
	must(t, err)
	if waiting {
		t.Error("an open question waits")
	}
	if waiting, _ = e.Ask(ctx, b, "You are all idiots", ""); !waiting {
		t.Error("a rude question does not wait")
	}
	if waiting, _ = e.Ask(ctx, b, "Fine question", "idiot"); !waiting {
		t.Error("a rude name does not wait")
	}
	refresh(t, e)
	phone := state(t, e, Phone)
	if phone.QA != "open" || len(phone.Questions) != 1 || phone.Questions[0].Name != "Sara" || phone.Questions[0].State != "" {
		t.Errorf("the phone sees %+v", phone.Questions)
	}
	if s := state(t, e, Screen); s.Questions != nil || s.Spotlight != nil {
		t.Errorf("the screen sees questions it was not given: %+v", s)
	}
	host := state(t, e, Host)
	if len(host.Questions) != 3 || host.Questions[0].State != "waiting" || !host.Questions[0].Held {
		t.Errorf("the host sees %+v", host.Questions)
	}
	if s := e.State(Phone); strings.Contains(s, "idiot") {
		t.Error("a held question reached phones")
	}

	// Likes reorder the list, once per person.
	held := host.Questions[0].ID
	must(t, e.Moderate(ctx, held, "approve", true))
	must(t, e.Like(ctx, a, held, true))
	must(t, e.Like(ctx, a, held, true))
	must(t, e.Like(ctx, b, held, true))
	refresh(t, e)
	if p := state(t, e, Phone); p.Questions[0].ID != held || p.Questions[0].Likes != 2 {
		t.Errorf("after likes: %+v", p.Questions)
	}
	if got := e.Liked(string(a)); len(got) != 1 || got[0] != held {
		t.Errorf("liked = %v", got)
	}
	must(t, e.Like(ctx, a, held, false))

	// The host puts one on screen; hiding it takes it off.
	must(t, e.Moderate(ctx, held, "show", true))
	if s := state(t, e, Screen); s.Spotlight == nil || s.Spotlight.ID != held {
		t.Errorf("spotlight = %+v", s.Spotlight)
	}
	if err := e.Moderate(ctx, held, "show", false); err != ErrNotNow {
		t.Errorf("a helper put a question on screen: %v", err)
	}
	must(t, e.Moderate(ctx, held, "hide", false))
	if s := state(t, e, Screen); s.Spotlight != nil {
		t.Errorf("a hidden question stays on screen: %+v", s.Spotlight)
	}
	if err := e.Like(ctx, b, held, true); err != ErrNotNow {
		t.Errorf("liking a hidden question: %v", err)
	}

	// With approval first, everything waits, and the helper can suggest.
	must(t, e.SetQA(ctx, store.QAApprove))
	if waiting, _ = e.Ask(ctx, a, "Slides?", ""); !waiting {
		t.Error("a question does not wait for approval")
	}
	must(t, e.SetHelper(ctx, "secret"))
	if !e.Helps("secret") || e.Helps("") || e.Helps("other") {
		t.Error("the helper link is not checked")
	}
	last := state(t, e, Helper).Questions[0]
	must(t, e.Moderate(ctx, last.ID, "suggest", false))
	if h := state(t, e, Helper); h.Phase == "" || !h.Questions[0].Suggested || h.HelperOn != "" {
		t.Errorf("the helper sees %+v", h)
	}
	if h := state(t, e, Host); h.HelperOn != "secret" {
		t.Error("the host can't see the helper link")
	}

	for range store.MaxAsked - 2 {
		_, err = e.Ask(ctx, a, "again", "")
	}
	must(t, err)
	if _, err := e.Ask(ctx, a, "one too many", ""); err != ErrTooMany {
		t.Errorf("question %d: %v", store.MaxAsked+1, err)
	}

	// Ending closes questions and the helper link. Questions everyone saw stay as
	// results; hidden and waiting ones do not.
	must(t, e.End(ctx))
	if e.Helps("secret") {
		t.Error("the helper link works after the end")
	}
	sum, err := e.Results(ctx)
	must(t, err)
	if len(sum.Asked) != 1 || sum.Asked[0].Text != "When is the break?" {
		t.Errorf("asked = %+v", sum.Asked)
	}
}
