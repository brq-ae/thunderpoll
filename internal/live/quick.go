package live

import (
	"context"
	"errors"

	"thunderpoll/internal/store"
)

// Quick kinds of question the host can ask on the spot.
const (
	QuickYesNo = "yesno"
	QuickABCD  = "abcd"
	QuickScale = "scale"
	QuickCloud = "cloud"
	QuickText  = "text"
)

var quickWords = map[string]map[string][]string{
	"en": {"question": {"Quick question"}, QuickYesNo: {"Yes", "No"}, QuickABCD: {"A", "B", "C", "D"}},
	"ar": {"question": {"سؤال سريع"}, QuickYesNo: {"نعم", "لا"}, QuickABCD: {"أ", "ب", "ج", "د"}},
}

// Quick asks a question the host says aloud: it goes right after the one on
// screen and opens at once. The host can give it words later in the list.
func (e *Event) Quick(ctx context.Context, kind string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	words := quickWords[e.data.Lang]
	if words == nil {
		words = quickWords["en"]
	}
	p := store.Poll{Question: words["question"][0], Kind: store.KindChoice}
	switch kind {
	case QuickYesNo, QuickABCD:
		for _, w := range words[kind] {
			p.Options = append(p.Options, store.Option{Label: w})
		}
	case QuickScale:
		p.Kind = store.KindScale
		for _, n := range []string{"1", "2", "3", "4", "5"} {
			p.Options = append(p.Options, store.Option{Label: n})
		}
	case QuickCloud:
		p.Kind = store.KindCloud
	case QuickText:
		p.Kind = store.KindText
	default:
		return ErrNotNow
	}
	at := 0
	for i, q := range e.data.Polls {
		if q.ID == e.data.Current {
			at = i + 1
		}
	}
	if e.closing != 0 {
		return ErrNotNow
	}
	_, err := e.st.AddQuick(ctx, e.id, p, at, e.people())
	if errors.Is(err, store.ErrNotFound) {
		return ErrNotNow
	}
	return e.change(ctx, func() error { return err })
}
