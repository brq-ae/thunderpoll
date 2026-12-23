package live

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"thunderpoll/internal/store"
)

// question is what people see of a question from the audience. Who sent it is
// never part of it.
type question struct {
	ID        int64  `json:"id"`
	Text      string `json:"text"`
	Name      string `json:"name,omitempty"`
	Likes     int    `json:"likes"`
	State     string `json:"state,omitempty"`     // only for the host and the helper
	Held      bool   `json:"held,omitempty"`      // caught by the word filter
	Suggested bool   `json:"suggested,omitempty"` // by the helper
}

// mostShown is how many questions phones get: enough to scroll, not a flood.
const mostShown = 100

func (e *Event) loadQuestions(ctx context.Context) error {
	if e.data.State != store.Live {
		e.questions, e.liked = nil, nil
		return nil
	}
	var err error
	if e.questions, err = e.st.Questions(ctx, e.id); err != nil {
		return err
	}
	e.liked, err = e.st.Likes(ctx, e.id)
	return err
}

// questionViews fills in the questions for phones, the screen and the host.
func (e *Event) questionViews(phone, host *State) {
	if e.data.QA == store.QAClosed || e.data.State != store.Live {
		return
	}
	phone.QA, host.QA = e.data.QA, e.data.QA
	phone.Questions, host.Questions = []question{}, []question{}
	for _, q := range e.questions {
		v := question{ID: q.ID, Text: q.Text, Name: q.Name, Likes: q.Likes}
		if q.State == store.Shown {
			phone.Questions = append(phone.Questions, v)
		}
		v.State, v.Held, v.Suggested = q.State, q.Held, q.Suggested
		host.Questions = append(host.Questions, v)
	}
	popular := func(a, b question) int { return cmp.Or(cmp.Compare(b.Likes, a.Likes), cmp.Compare(a.ID, b.ID)) }
	slices.SortStableFunc(phone.Questions, popular)
	phone.Questions = phone.Questions[:min(len(phone.Questions), mostShown)]
	// Waiting ones first, so none is missed, then the rest by likes.
	slices.SortStableFunc(host.Questions, func(a, b question) int {
		return cmp.Or(cmp.Compare(rank(a.State), rank(b.State)), popular(a, b))
	})
}

func rank(state string) int {
	return map[string]int{store.Waiting: 0, store.Shown: 1, store.Gone: 2}[state]
}

func (e *Event) spotlight() *question {
	for _, q := range e.questions {
		if q.ID == e.data.OnScreen && q.State == store.Shown {
			return &question{ID: q.ID, Text: q.Text, Name: q.Name, Likes: q.Likes}
		}
	}
	return nil
}

// ErrTooMany means that person has sent all the questions they may.
var ErrTooMany = errors.New("enough questions from that person")

// MostQuestions is how many audience questions one event takes.
const MostQuestions = 1000

// Ask takes a question from the audience. Questions the word filter catches
// always wait for approval.
func (e *Event) Ask(ctx context.Context, who []byte, text, name string) (waiting bool, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.data.State != store.Live || e.data.QA == store.QAClosed {
		return false, ErrNotNow
	}
	// Far more than a room can read, so a flood cannot fill the server.
	if len(e.questions) >= MostQuestions {
		return false, ErrTooMany
	}
	q := store.Question{Who: who, Text: text, Name: name, State: store.Shown, Held: held(text) || held(name)}
	if q.Held || e.data.QA == store.QAApprove {
		q.State = store.Waiting
	}
	if _, err := e.st.Ask(ctx, e.id, q); errors.Is(err, store.ErrTooMany) {
		return false, ErrTooMany
	} else if errors.Is(err, store.ErrNotFound) {
		return false, ErrNotNow
	} else if err != nil {
		return false, err
	}
	if err := e.loadQuestions(ctx); err != nil {
		return false, err
	}
	e.refreshSoon()
	return q.State == store.Waiting, nil
}

// Like adds or takes back a like.
func (e *Event) Like(ctx context.Context, who []byte, id int64, like bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if err := e.st.Like(ctx, e.id, id, who, like); errors.Is(err, store.ErrNotFound) {
		return ErrNotNow
	} else if err != nil {
		return err
	}
	if err := e.loadQuestions(ctx); err != nil {
		return err
	}
	e.refreshSoon()
	return nil
}

// Liked lists the questions a phone liked.
func (e *Event) Liked(who string) []int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := []int64{}
	for id := range e.liked[who] {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

// Moderate is what the host or the helper does with a question: approve, hide,
// suggest (only the helper) or put it on screen (only the host).
func (e *Event) Moderate(ctx context.Context, id int64, action string, host bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	var q *store.Question
	for i := range e.questions {
		if e.questions[i].ID == id {
			q = &e.questions[i]
		}
	}
	if q == nil && action != "unshow" {
		return ErrNotNow
	}
	var err error
	switch {
	case action == "approve":
		err = e.st.Moderate(ctx, e.id, id, store.Shown, q.Suggested)
	case action == "hide":
		err = e.st.Moderate(ctx, e.id, id, store.Gone, false)
	case action == "suggest" && !host:
		err = e.st.Moderate(ctx, e.id, id, q.State, !q.Suggested)
	case action == "show" && host && q.State == store.Shown:
		err = e.st.ShowQuestion(ctx, e.id, id)
	case action == "unshow" && host:
		err = e.st.ShowQuestion(ctx, e.id, 0)
	default:
		return ErrNotNow
	}
	if errors.Is(err, store.ErrNotFound) {
		return ErrNotNow
	}
	return e.reload(ctx, err)
}

// SetQA opens questions to everyone, with approval first, or closes them.
func (e *Event) SetQA(ctx context.Context, mode string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if mode != store.QAClosed && mode != store.QAOpen && mode != store.QAApprove {
		return ErrNotNow
	}
	return e.reload(ctx, e.st.SetQA(ctx, e.id, mode))
}

// SetHelper makes a new helper link, or cancels it with "".
func (e *Event) SetHelper(ctx context.Context, token string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.reload(ctx, e.st.SetHelper(ctx, e.id, token))
}

// Helps says whether token is this event's helper link.
func (e *Event) Helps(token string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return token != "" && e.data.Helper == token && e.data.State == store.Live
}

// reload follows a saved change, or passes on why it failed.
func (e *Event) reload(ctx context.Context, err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return ErrNotNow
	}
	return e.change(ctx, func() error { return err })
}
