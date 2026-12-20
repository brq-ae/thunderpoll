package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"thunderpoll/internal/config"
	"thunderpoll/internal/live"
	"thunderpoll/internal/store"
)

var devConfig = config.Config{Dev: true}

func newRequest(event int64) *http.Request {
	r := httptest.NewRequest("GET", "/", nil)
	r.SetPathValue("id", strconv.FormatInt(event, 10))
	return r
}

func (b browser) list(t *testing.T) []store.Card {
	t.Helper()
	code, body, err := b.read("GET", "/host/events", "", "")
	var l []store.Card
	if err != nil || code != 200 || json.Unmarshal([]byte(body), &l) != nil {
		t.Fatalf("list = %d %s %v", code, body, err)
	}
	return l
}

func (b browser) post(t *testing.T, path, body string) (int, string) {
	t.Helper()
	code, got, err := b.read("POST", path, "", body)
	if err != nil {
		t.Fatal(err)
	}
	return code, got
}

func questions(s live.State) string {
	var q []string
	for _, p := range s.Polls {
		q = append(q, p.Question)
	}
	return strings.Join(q, ",")
}

func TestPreparingAnEvent(t *testing.T) {
	srv, _ := running(t)
	b, _ := signIn(t, srv.URL)
	if code, body := b.post(t, "/host/events", `{}`); code != 200 || body != `{"id":2}` {
		t.Fatalf("new event = %d %s", code, body)
	}
	do := func(order string) live.State {
		t.Helper()
		code, body := b.post(t, "/host/events/2/do", order)
		var got struct{ State live.State }
		if code != 200 || json.Unmarshal([]byte(body), &got) != nil {
			t.Fatalf("%s = %d %s", order, code, body)
		}
		return got.State
	}
	s := do(`{"do":"rename","title":" يومنا ","lang":"ar"}`)
	if s.Title != "يومنا" || s.Lang != "ar" || s.Stage != "draft" {
		t.Fatalf("renamed = %+v", s)
	}
	for _, q := range []string{"one", "two", "three"} {
		s = do(`{"do":"add","question":"` + q + `","options":["a","b"]}`)
	}
	s = do(`{"do":"add","question":"first","options":["a","b"],"at":0}`)
	if questions(s) != "first,one,two,three" {
		t.Fatalf("order = %s", questions(s))
	}
	id := func(i int) string { b, _ := json.Marshal(s.Polls[i].ID); return string(b) }
	s = do(`{"do":"place","poll":` + id(3) + `,"at":1}`)
	s = do(`{"do":"place","poll":` + id(0) + `,"at":99}`)
	if questions(s) != "three,one,two,first" {
		t.Fatalf("order = %s", questions(s))
	}
	s = do(`{"do":"edit","poll":` + id(1) + `,"question":"uno","options":["x","y","z"],"live":true}`)
	if p := s.Polls[1]; p.Question != "uno" || len(p.Options) != 3 || !p.Live || !p.Complete {
		t.Fatalf("edited = %+v", p)
	}
	s = do(`{"do":"remove","poll":` + id(2) + `}`)
	if questions(s) != "three,uno,first" {
		t.Fatalf("order = %s", questions(s))
	}
	for name, order := range map[string]string{
		"empty title": `{"do":"rename","title":" ","lang":"ar"}`, "long title": `{"do":"rename","title":"` + strings.Repeat("a", 101) + `","lang":"ar"}`, "unknown language": `{"do":"rename","title":"a","lang":"xx"}`,
	} {
		if code, body := b.post(t, "/host/events/2/do", order); code != 400 || body != "badTitle" {
			t.Errorf("%s = %d %s", name, code, body)
		}
	}
	if code, _ := b.post(t, "/host/events/2/do", `{"do":"start","poll":`+id(0)+`}`); code != 409 {
		t.Errorf("starting a question before opening = %d", code)
	}
	// Someone who scans too early waits, and is let in when the event opens.
	_, page, _ := newBrowser(srv.URL).read("GET", "/"+s.Code, "", "")
	if !strings.Contains(page, `"phase":"soon"`) || strings.Contains(page, "uno") {
		t.Errorf("early page = %s", page)
	}
	if s = do(`{"do":"open"}`); s.Stage != "live" || s.Phase != "waiting" {
		t.Fatalf("opened = %+v", s)
	}
	s = do(`{"do":"start","poll":` + id(0) + `}`)
	for _, order := range []string{`{"do":"edit","poll":` + id(0) + `,"question":"changed","options":["a","b"]}`, `{"do":"remove","poll":` + id(0) + `}`} {
		if code, _ := b.post(t, "/host/events/2/do", order); code != 409 {
			t.Errorf("%s on an open question = %d", order, code)
		}
	}
}

func TestEndingAnEvent(t *testing.T) {
	srv, _ := running(t)
	b, do := signIn(t, srv.URL)
	s := do(`{"do":"start","poll":1}`)
	phone := newBrowser(srv.URL)
	option, _ := json.Marshal(s.Poll.Options[1].ID)
	if code, body, _ := phone.read("POST", "/p/"+s.Code+"/vote", "application/json", `{"poll":1,"option":`+string(option)+`,"seq":5}`); code != 200 {
		t.Fatalf("vote = %d %s", code, body)
	}
	if code, _ := b.post(t, "/host/events/1/delete", ""); code != 409 {
		t.Errorf("deleting a live event = %d", code)
	}
	if s = do(`{"do":"end"}`); s.Stage != "ended" || s.Phase != "ended" || s.EndedAt == 0 {
		t.Fatalf("ended = %+v", s)
	}
	if _, body, _ := phone.read("GET", "/p/"+s.Code+"/state", "", ""); !strings.Contains(body, `"phase":"ended"`) || !strings.Contains(body, `"option":0`) {
		t.Errorf("the phone's answer is still linked to it: %s", body)
	}
	if code, body, _ := phone.read("POST", "/p/"+s.Code+"/vote", "application/json", `{"poll":1,"option":`+string(option)+`,"seq":9}`); code != 200 || !strings.Contains(body, `"open":false`) {
		t.Errorf("voting afterwards = %d %s", code, body)
	}
	_, body, _ := b.read("GET", "/host/events/1/results", "", "")
	var got []live.Result
	if err := json.Unmarshal([]byte(body), &got); err != nil || len(got) != 1 || got[0].Results[1] != 1 {
		t.Fatalf("results = %s, %v", body, err)
	}
	if code, _ := b.post(t, "/host/events/1/do", `{"do":"add","question":"q","options":["a","b"]}`); code != 409 {
		t.Errorf("editing an ended event = %d", code)
	}
	if s = do(`{"do":"reopen"}`); s.Stage != "live" || s.Polls[0].Phase != "hidden" {
		t.Fatalf("reopened = %+v", s)
	}
}

func TestCopyDeleteAndUndo(t *testing.T) {
	srv, _ := running(t)
	b, do := signIn(t, srv.URL)
	first := do(`{"do":"start","poll":1}`)
	do(`{"do":"end"}`)
	if code, body := b.post(t, "/host/events/1/copy", ""); code != 200 || body != `{"id":2}` {
		t.Fatalf("copy = %d %s", code, body)
	}
	var copied store.Card
	for _, c := range b.list(t) {
		if c.ID == 2 {
			copied = c
		}
	}
	if copied.Title != "Sample event (copy)" || copied.State != "draft" || copied.Questions != 3 || copied.Asked != 0 {
		t.Fatalf("copy = %+v", copied)
	}
	if code, _ := b.post(t, "/host/events/1/delete", ""); code != 204 || len(b.list(t)) != 1 {
		t.Fatalf("delete = %d, %+v", code, b.list(t))
	}
	if code, _, _ := b.read("GET", "/"+first.Code, "", ""); code != 404 {
		t.Errorf("a deleted event's page = %d", code)
	}
	if code, _ := b.post(t, "/host/events/1/restore", ""); code != 204 || len(b.list(t)) != 2 {
		t.Fatalf("restore = %d", code)
	}
	if s := do(""); s.Stage != "ended" || len(s.Polls) != 3 {
		t.Fatalf("restored = %+v", s)
	}
}

func TestHostsCannotReachEachOthersEvents(t *testing.T) {
	_, st, _ := site(t, devConfig)
	ctx := context.Background()
	mine, err := st.CreateFirstUser(ctx, "One", "one", "x")
	if err != nil {
		t.Fatal(err)
	}
	id, err := st.CreateEvent(ctx, mine, "Private", "en", nil)
	if err != nil {
		t.Fatal(err)
	}
	m := live.NewManager(st)
	a := &app{st: st, live: m}
	r := newRequest(id)
	if _, err := a.owned(r, store.User{ID: mine}); err != nil {
		t.Errorf("the owner = %v", err)
	}
	if _, err := a.owned(r, store.User{ID: mine + 1}); err != store.ErrNotFound {
		t.Errorf("someone else = %v", err)
	}
	if list, err := st.Events(ctx, mine+1); err != nil || len(list) != 0 {
		t.Errorf("someone else's list = %v, %v", list, err)
	}
	if err := st.DeleteEvent(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := st.RestoreEvent(ctx, id, mine+1); err != store.ErrNotFound {
		t.Errorf("restoring someone else's = %v", err)
	}
}
