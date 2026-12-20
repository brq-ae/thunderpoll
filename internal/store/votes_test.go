package store

import (
	"context"
	"sync"
	"testing"
)

func sample(t *testing.T) (*Store, Event) {
	t.Helper()
	ctx := context.Background()
	s, err := Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	two := []Option{{Label: "one"}, {Label: "two"}}
	id, err := s.CreateEvent(ctx, 0, "Test", "en", []Poll{{Question: "First?", Options: two}, {Question: "Second?", Options: two}})
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.LoadEvent(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return s, e
}

func TestVoteRules(t *testing.T) {
	ctx := context.Background()
	s, e := sample(t)
	p, other := e.Polls[0], e.Polls[1]
	one, two := p.Options[0].ID, p.Options[1].ID
	who := []byte("person")
	vote := func(v Vote) Saved {
		t.Helper()
		v.Who = who
		got, err := s.Vote(ctx, v)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := vote(Vote{e.ID, p.ID, one, 10, nil, "", 0}); got != (Saved{}) {
		t.Fatalf("vote before the start = %+v", got)
	}
	if ok, err := s.Move(ctx, e.ID, p.ID, PhaseReady, PhaseOpen, p.ID, 0, 1); !ok || err != nil {
		t.Fatal(ok, err)
	}
	steps := []struct {
		name string
		vote Vote
		want Saved
	}{
		{"first answer", Vote{e.ID, p.ID, one, 10, nil, "", 0}, Saved{one, 10, true, ""}},
		{"same answer sent twice", Vote{e.ID, p.ID, one, 10, nil, "", 0}, Saved{one, 10, true, ""}},
		{"changed answer", Vote{e.ID, p.ID, two, 11, nil, "", 0}, Saved{two, 11, true, ""}},
		{"late retry of the old answer", Vote{e.ID, p.ID, one, 10, nil, "", 0}, Saved{two, 11, true, ""}},
		{"option from another question", Vote{e.ID, p.ID, other.Options[0].ID, 12, nil, "", 0}, Saved{two, 11, true, ""}},
		{"another event's number", Vote{e.ID + 1, p.ID, one, 12, nil, "", 0}, Saved{}},
		{"question not open", Vote{e.ID, other.ID, other.Options[0].ID, 12, nil, "", 0}, Saved{}},
	}
	for _, c := range steps {
		if got := vote(c.vote); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
	if ok, err := s.Move(ctx, e.ID, p.ID, PhaseOpen, PhaseShown, p.ID, 0, 1); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if got := vote(Vote{e.ID, p.ID, one, 99, nil, "", 0}); got != (Saved{two, 11, false, ""}) {
		t.Errorf("vote after the results: %+v", got)
	}
	if counts, err := s.Counts(ctx, p.ID); err != nil || len(counts) != 1 || counts[two] != 1 {
		t.Errorf("counts = %v, %v", counts, err)
	}
}

func TestManyVotesAtOnceAreAllKept(t *testing.T) {
	ctx := context.Background()
	s, e := sample(t)
	p := e.Polls[0]
	if ok, err := s.Move(ctx, e.ID, p.ID, PhaseReady, PhaseOpen, p.ID, 0, 1); !ok || err != nil {
		t.Fatal(ok, err)
	}
	var wg sync.WaitGroup
	for i := range 1000 {
		wg.Go(func() {
			got, err := s.Vote(ctx, Vote{e.ID, p.ID, p.Options[i%2].ID, 1, []byte{byte(i), byte(i >> 8)}, "", 0})
			if err != nil || got.Option != p.Options[i%2].ID {
				t.Errorf("vote %d = %+v, %v", i, got, err)
			}
		})
	}
	wg.Wait()
	counts, err := s.Counts(ctx, p.ID)
	if err != nil || counts[p.Options[0].ID] != 500 || counts[p.Options[1].ID] != 500 {
		t.Fatalf("counts = %v, %v", counts, err)
	}
}
