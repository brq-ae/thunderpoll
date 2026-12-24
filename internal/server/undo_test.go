package server

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"thunderpoll/internal/live"
	"thunderpoll/internal/store"
)

func TestUndo(t *testing.T) {
	srv, _ := running(t)
	b, _ := signIn(t, srv.URL)
	if code, _ := b.post(t, "/host/events", `{}`); code != 200 {
		t.Fatal("no new event")
	}
	type answer struct {
		State live.State
		ID    int64
	}
	do := func(order string) answer {
		t.Helper()
		code, body := b.post(t, "/host/events/2/do", order)
		var got answer
		if code != 200 || json.Unmarshal([]byte(body), &got) != nil {
			t.Fatalf("%s = %d %s", order, code, body)
		}
		return got
	}
	n := func(id int64) string { return strconv.FormatInt(id, 10) }
	var ids []int64
	for _, q := range []string{"one", "two", "three"} {
		ids = append(ids, do(`{"do":"add","question":"`+q+`","options":["a","b"]}`).ID)
	}
	if ids[0] == 0 || ids[1] == ids[0] {
		t.Fatalf("added = %v", ids)
	}

	// A deleted question comes back in its place, with its old id and words.
	quiz := do(`{"do":"add","kind":"quiz","question":"pick","options":["x","y"],"correct":1,"seconds":45,"strict":true,"at":1}`)
	gone := do(`{"do":"remove","poll":` + n(quiz.ID) + `}`)
	if questions(gone.State) != "one,two,three" || gone.ID == 0 {
		t.Fatalf("deleted = %s %d", questions(gone.State), gone.ID)
	}
	back := do(`{"do":"restore","bin":` + n(gone.ID) + `}`)
	if questions(back.State) != "one,pick,two,three" || back.ID != quiz.ID {
		t.Fatalf("restored = %s %d", questions(back.State), back.ID)
	}
	if p := back.State.Polls[1]; p.Kind != "quiz" || p.Correct != 1 || p.Seconds != 45 || !p.Strict || p.Ver != quiz.State.Polls[1].Ver {
		t.Fatalf("restored as %+v", p)
	}
	// Once only.
	if code, _ := b.post(t, "/host/events/2/do", `{"do":"restore","bin":`+n(gone.ID)+`}`); code != 409 {
		t.Errorf("second restore = %d", code)
	}

	// The last question's id may be taken again by a new one: it comes back under a new id.
	last := do(`{"do":"add","question":"last","options":["a","b"]}`)
	gone = do(`{"do":"remove","poll":` + n(last.ID) + `}`)
	again := do(`{"do":"add","question":"newer","options":["a","b"]}`)
	back = do(`{"do":"restore","bin":` + n(gone.ID) + `}`)
	if questions(back.State) != "one,pick,two,three,last,newer" || back.ID == again.ID {
		t.Fatalf("restored = %s %d (new one %d)", questions(back.State), back.ID, again.ID)
	}

	// An edit is undone only while the question is as this device left it.
	before := back.State.Polls[0]
	edited := do(`{"do":"edit","poll":` + n(ids[0]) + `,"question":"uno","options":["a","b"]}`)
	after := edited.State.Polls[0].Ver
	if after == before.Ver {
		t.Fatal("the version did not change")
	}
	other := do(`{"do":"edit","poll":` + n(ids[0]) + `,"question":"eins","options":["a","b"]}`) // another device
	if code, body := b.post(t, "/host/events/2/do", `{"do":"edit","poll":`+n(ids[0])+`,"question":"one","options":["a","b"],"expect":"`+after+`"}`); code != 409 || body != "changedElsewhere" {
		t.Fatalf("undo over another device's edit = %d %s", code, body)
	}
	undone := do(`{"do":"edit","poll":` + n(ids[0]) + `,"question":"one","options":["a","b"],"expect":"` + other.State.Polls[0].Ver + `"}`)
	if undone.State.Polls[0].Question != "one" || undone.State.Polls[0].Ver != before.Ver {
		t.Fatalf("undone = %+v", undone.State.Polls[0])
	}

	// A bin entry belongs to its own event only.
	kept := do(`{"do":"remove","poll":` + n(ids[2]) + `}`).ID
	if code, _ := b.post(t, "/host/events/1/do", `{"do":"restore","bin":`+n(kept)+`}`); code != 409 {
		t.Errorf("restore into another event = %d", code)
	}
}

func TestTheBinEmpties(t *testing.T) {
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	event, err := st.CreateEvent(ctx, 0, "t", "en", []store.Poll{{Question: "a"}})
	if err != nil {
		t.Fatal(err)
	}
	e, _ := st.LoadEvent(ctx, event)
	kept, err := st.DeletePoll(ctx, event, e.Polls[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EmptyBin(ctx, time.Now().Add(-store.KeepDeleted)); err != nil {
		t.Fatal(err)
	}
	if err := st.EmptyBin(ctx, time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RestorePoll(ctx, event, kept); err != store.ErrNotFound {
		t.Fatalf("restore after the bin was emptied = %v", err)
	}
}
