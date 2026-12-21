package live

import (
	"context"
	"sort"

	"thunderpoll/internal/store"
)

// word is one entry of a word cloud: every spelling of the same word counts
// together, under the spelling most people used.
type word struct {
	Text   string `json:"text"`
	N      int    `json:"n"`
	Hidden bool   `json:"hidden,omitempty"` // only the host sees these
	Held   bool   `json:"held,omitempty"`   // open text the word filter hid
}

// cloudSize is the most words on the big screen; the rest would be unreadable.
const cloudSize = 60

// words lists a word cloud or open text answers, the most common first. Hidden
// ones stay in only when all is true. Open text with a rude word is hidden
// until the host shows it; a stored mark turns the filter's choice around.
func (e *Event) words(ctx context.Context, p *store.Poll, all bool) ([]word, error) {
	given, err := e.st.Unmatched(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	hidden, err := e.st.HiddenWords(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	at := map[string]int{}
	out := []word{}
	for _, g := range given { // the most common spelling comes first
		key := plain(g.Text)
		rude := p.Kind == store.KindText && held(g.Text)
		gone := hidden[key] != rude
		if key == "" || gone && !all {
			continue
		}
		if i, ok := at[key]; ok {
			out[i].N += g.N
			continue
		}
		at[key] = len(out)
		out = append(out, word{Text: g.Text, N: g.N, Hidden: gone, Held: rude})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].N > out[j].N })
	return out, nil
}

// most shortens a list for a screen; downloads keep every answer.
func most(w []word) []word {
	if len(w) > cloudSize {
		return w[:cloudSize]
	}
	return w
}

// HideWord takes a word, in all its spellings, out of a word cloud, or puts it
// back. The same goes for an open text answer.
func (e *Event) HideWord(ctx context.Context, poll int64, text string, hide bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.find(poll)
	key := plain(text)
	if p == nil || p.Kind != store.KindCloud && p.Kind != store.KindText || p.Phase == store.PhaseReady || e.data.State != store.Live || key == "" {
		return ErrNotNow
	}
	if p.Kind == store.KindText && held(text) {
		hide = !hide // the mark means the host showed it after all
	}
	if err := e.st.HideWord(ctx, poll, key, hide); err != nil {
		return err
	}
	return e.publish(ctx)
}
