package server

import (
	"encoding/json"
	"fmt"
	"testing"

	"thunderpoll/internal/live"
)

func TestSettingTimersAndGivingMoreTime(t *testing.T) {
	srv, _ := running(t)
	b, _ := signIn(t, srv.URL)
	b.post(t, "/host/events", `{}`)
	do := func(order string, want int) live.State {
		t.Helper()
		code, body := b.post(t, "/host/events/2/do", order)
		var got struct{ State live.State }
		if code != want || code == 200 && json.Unmarshal([]byte(body), &got) != nil {
			t.Fatalf("%s = %d %s", order, code, body)
		}
		return got.State
	}
	do(`{"do":"add","kind":"quiz","question":"q1","options":["a","b"],"correct":0,"seconds":30}`, 200)
	do(`{"do":"add","kind":"typed","question":"q2","options":["x"],"seconds":30}`, 200)
	do(`{"do":"add","kind":"quiz","question":"q3","options":["a","b"],"correct":1,"seconds":30}`, 200)
	s := do(`{"do":"add","question":"plain","options":["a","b"]}`, 200)
	id := func(i int) int64 { return s.Polls[i].ID }

	// Many at once: only the ones chosen, and a plain question is left alone.
	s = do(fmt.Sprintf(`{"do":"timers","polls":[%d,%d,%d],"seconds":60,"strictSet":true}`, id(0), id(1), id(3)), 200)
	if p := s.Polls; p[0].Seconds != 60 || !p[0].Strict || p[1].Seconds != 60 || !p[1].Strict || p[2].Seconds != 30 || p[2].Strict {
		t.Fatalf("after setting timers = %+v", p)
	}
	// The strict tick alone keeps the time.
	s = do(fmt.Sprintf(`{"do":"timers","polls":[%d],"strictSet":false}`, id(1)), 200)
	if p := s.Polls[1]; p.Seconds != 60 || p.Strict {
		t.Fatalf("after the strict tick = %+v", p)
	}
	do(fmt.Sprintf(`{"do":"timers","polls":[%d],"seconds":1000}`, id(0)), 400)
	do(fmt.Sprintf(`{"do":"timers","polls":[%d],"seconds":20}`, id(3)), 409)

	// Running: more time grows the limit, a repeat changes nothing, and the
	// question that is open can no longer be changed with the timers.
	do(`{"do":"open"}`, 200)
	do(fmt.Sprintf(`{"do":"start","poll":%d}`, id(0)), 200)
	s = do(fmt.Sprintf(`{"do":"moreTime","poll":%d,"seconds":75}`, id(0)), 200)
	if s.Poll == nil || s.Poll.Seconds != 75 {
		t.Fatalf("after more time = %+v", s.Poll)
	}
	do(fmt.Sprintf(`{"do":"moreTime","poll":%d,"seconds":75}`, id(0)), 409)
	do(fmt.Sprintf(`{"do":"timers","polls":[%d],"seconds":10}`, id(0)), 409)
	do(fmt.Sprintf(`{"do":"moreTime","poll":%d,"seconds":90}`, id(2)), 409)
	// Questions still to come can be changed during the event.
	s = do(fmt.Sprintf(`{"do":"timers","polls":[%d],"seconds":20,"strictSet":true}`, id(2)), 200)
	if p := s.Polls[2]; p.Seconds != 20 || !p.Strict {
		t.Fatalf("a question still to come = %+v", p)
	}
}

func TestEmptyNewEventsAreTidied(t *testing.T) {
	srv, _ := running(t)
	b, _ := signIn(t, srv.URL)
	for range 4 {
		b.post(t, "/host/events", `{}`)
	}
	b.post(t, "/host/events/3/do", `{"do":"rename","title":"Named","lang":"en"}`)
	b.post(t, "/host/events/4/do", `{"do":"add","question":"q","options":["a","b"]}`)
	for _, id := range []int{2, 3, 4, 5} {
		if code, body := b.post(t, fmt.Sprintf("/host/events/%d/tidy", id), ``); code != 204 {
			t.Fatalf("tidy %d = %d %s", id, code, body)
		}
	}
	left := map[int64]bool{}
	for _, c := range b.list(t) {
		left[c.ID] = true
	}
	if left[2] || left[5] || !left[3] || !left[4] {
		t.Fatalf("left = %v", left)
	}
	// Removed like any other, so it can be brought back.
	if code, _ := b.post(t, "/host/events/2/restore", `{}`); code != 204 {
		t.Fatalf("restore = %d", code)
	}
}

func TestASecondDeviceFindsTheRehearsal(t *testing.T) {
	srv, _ := running(t)
	b, _ := signIn(t, srv.URL)
	b.post(t, "/host/events", `{"do":"sample"}`)
	running := func() string {
		t.Helper()
		_, body, err := b.read("GET", "/host/events/2/rehearsal", "", "")
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	if got := running(); got != `{"id":0}` {
		t.Fatalf("before = %s", got)
	}
	_, made := b.post(t, "/host/events/2/rehearse", `{}`)
	var r struct{ ID int64 }
	json.Unmarshal([]byte(made), &r)
	if got := running(); got != fmt.Sprintf(`{"id":%d}`, r.ID) {
		t.Fatalf("during = %s, made %s", got, made)
	}
	for _, c := range b.list(t) {
		if c.ID == 2 && c.Rehearsal != r.ID {
			t.Fatalf("the list = %+v", c)
		}
	}
	b.post(t, fmt.Sprintf("/host/events/%d/do", r.ID), `{"do":"end"}`)
	if got := running(); got != `{"id":0}` {
		t.Fatalf("after = %s", got)
	}
}
