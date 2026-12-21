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
}

// cloudSize is the most words on the big screen; the rest would be unreadable.
const cloudSize = 60

// words lists a word cloud, the most common first. Hidden words stay in only
// when all is true.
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
		if key == "" || hidden[key] && !all {
			continue
		}
		if i, ok := at[key]; ok {
			out[i].N += g.N
			continue
		}
		at[key] = len(out)
		out = append(out, word{Text: g.Text, N: g.N, Hidden: hidden[key]})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].N > out[j].N })
	if !all && len(out) > cloudSize {
		out = out[:cloudSize]
	}
	return out, nil
}

// HideWord takes a word, in all its spellings, out of a word cloud, or puts it
// back.
func (e *Event) HideWord(ctx context.Context, poll int64, text string, hide bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.find(poll)
	key := plain(text)
	if p == nil || p.Kind != store.KindCloud || p.Phase == store.PhaseReady || e.data.State != store.Live || key == "" {
		return ErrNotNow
	}
	if err := e.st.HideWord(ctx, poll, key, hide); err != nil {
		return err
	}
	return e.publish(ctx)
}
