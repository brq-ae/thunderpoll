package live

import "testing"

func TestTheFilterSeesThroughDisguises(t *testing.T) {
	for _, text := range []string{"sh1t", "SH!T happens", "ѕhit", "f u c k", "what the f.u.c.k", "b1tch"} {
		if !held(text) {
			t.Errorf("%q got through", text)
		}
	}
	for _, text := range []string{"class act", "2024", "a b c", "Cairo 4 ever", "I am OK", "سؤال جيد"} {
		if held(text) {
			t.Errorf("%q was held", text)
		}
	}
}
