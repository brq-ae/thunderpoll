package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"thunderpoll/internal/store"
)

type hostList struct {
	People  []store.Person
	Invites []store.Invite
	Link    string
}

func (b browser) hosts(t *testing.T, path string) hostList {
	t.Helper()
	code, body := b.post(t, "/host/hosts/"+path, "")
	var l hostList
	if code != 200 || json.Unmarshal([]byte(body), &l) != nil {
		t.Fatalf("%s = %d %s", path, code, body)
	}
	return l
}

func inviteCode(t *testing.T, link string) string {
	t.Helper()
	_, code, ok := strings.Cut(link, "/host#invite-")
	if !ok || len(code) < 20 {
		t.Fatalf("link = %q", link)
	}
	return code
}

func TestInvitingAHost(t *testing.T) {
	srv, _ := running(t)
	admin, _ := signIn(t, srv.URL)
	l := admin.hosts(t, "invite")
	invite := inviteCode(t, l.Link)
	if len(l.Invites) != 1 || len(l.People) != 1 {
		t.Fatalf("after inviting = %+v", l)
	}
	b := newBrowser(srv.URL)
	code, body := b.form(t, "/host/invited", "code", invite)
	expect(t, "good link", code, body, 204, "")
	for _, c := range []struct{ name, code, user, pass, want string }{
		{"wrong link", invite + "x", "Mona", password, "badInvite"},
		{"bad username", invite, "a b", password, "badUsername"},
		{"short password", invite, "Mona", "short", "badPassword"},
		{"same name as the admin", invite, "SAMIR", password, "nameTaken"},
	} {
		if code, body := b.form(t, "/host/join", "code", c.code, "username", c.user, "password", c.pass); code < 400 || body != c.want {
			t.Errorf("%s = %d %q", c.name, code, body)
		}
	}
	// One link, several people at once: exactly one gets in.
	var wg sync.WaitGroup
	results := make([]int, 4)
	for i := range results {
		wg.Go(func() {
			results[i], _ = newBrowser(srv.URL).form(t, "/host/join", "code", invite, "username", "Mona"+string(rune('a'+i)), "password", password)
		})
	}
	wg.Wait()
	made := 0
	for _, r := range results {
		if r == 204 {
			made++
		} else if r != 403 {
			t.Errorf("joining = %d", r)
		}
	}
	if made != 1 {
		t.Fatalf("%d accounts from one link", made)
	}
	code, body = b.form(t, "/host/invited", "code", invite)
	expect(t, "used link", code, body, 403, "badInvite")

	l = admin.hosts(t, "invite")
	if len(l.People) != 2 || l.People[1].Admin {
		t.Fatalf("people = %+v", l.People)
	}
	second := inviteCode(t, l.Link)
	if l = admin.hosts(t, "invites/"+id(l.Invites[0].ID)+"/cancel"); len(l.Invites) != 0 || l.Link != "" {
		t.Errorf("after cancelling = %+v", l)
	}
	code, body = b.form(t, "/host/join", "code", second, "username", "Late", "password", password)
	expect(t, "cancelled link", code, body, 403, "badInvite")
}

func id(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestInvitationsRunOut(t *testing.T) {
	_, st, _ := site(t, devConfig)
	ctx := context.Background()
	if err := st.AddInvite(ctx, []byte("old"), time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if good, err := st.GoodInvite(ctx, []byte("old")); err != nil || good {
		t.Errorf("an old invitation works: %v", err)
	}
	if _, err := st.CreateHost(ctx, []byte("old"), "Mona", "mona", "x"); err != store.ErrNotFound {
		t.Errorf("joining with it = %v", err)
	}
	if l, err := st.Invites(ctx); err != nil || len(l) != 0 {
		t.Errorf("still listed: %v %v", l, err)
	}
}

func TestHostsArePrivateAndCanBeRemoved(t *testing.T) {
	srv, _ := running(t)
	admin, _ := signIn(t, srv.URL)
	mona := newBrowser(srv.URL)
	if code, body := mona.form(t, "/host/join", "code", inviteCode(t, admin.hosts(t, "invite").Link), "username", "Mona", "password", password); code != 204 {
		t.Fatalf("joining = %d %s", code, body)
	}
	if code, body := mona.post(t, "/host/events", `{"do":"sample"}`); code != 200 || body != `{"id":2}` {
		t.Fatalf("new event = %d %s", code, body)
	}
	_, body := mona.post(t, "/host/events/2/do", `{"do":"open"}`)
	var got struct{ State struct{ Code string } }
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if l := mona.list(t); len(l) != 1 || l[0].ID != 2 {
		t.Errorf("Mona's list = %+v", l)
	}
	// Neither can reach the other's, and the admin is no exception.
	if l := admin.list(t); len(l) != 1 || l[0].ID != 1 {
		t.Errorf("the admin's list = %+v", l)
	}
	for name, c := range map[string]struct {
		b     browser
		event string
	}{"admin": {admin, "2"}, "Mona": {mona, "1"}} {
		for _, path := range []string{"/state", "/results", "/qr.svg"} {
			if code, _, _ := c.b.read("GET", "/host/events/"+c.event+path, "", ""); code != 404 {
				t.Errorf("%s reading %s = %d", name, path, code)
			}
		}
		for _, path := range []string{"/do", "/copy", "/rehearse", "/delete", "/restore"} {
			if code, _ := c.b.post(t, "/host/events/"+c.event+path, `{"do":"end"}`); code != 404 {
				t.Errorf("%s posting to %s = %d", name, path, code)
			}
		}
	}
	for _, path := range []string{"invite", "invites/1/cancel", "1/remove", "2/remove"} {
		if code, _ := mona.post(t, "/host/hosts/"+path, ""); code != 404 {
			t.Errorf("Mona posting to %s = %d", path, code)
		}
	}
	if _, page, _ := mona.read("GET", "/host", "", ""); !strings.Contains(page, `"hosts":null`) || strings.Contains(page, "Samir") {
		t.Error("Mona's page lists the hosts")
	}

	if code, _ := admin.post(t, "/host/hosts/1/remove", ""); code != 404 {
		t.Errorf("removing the admin = %d", code)
	}
	phone := newBrowser(srv.URL)
	phone.read("GET", "/"+got.State.Code, "", "")
	if l := admin.hosts(t, "2/remove"); len(l.People) != 1 {
		t.Errorf("people = %+v", l.People)
	}
	if code, _, _ := mona.read("GET", "/host/events", "", ""); code != 401 {
		t.Errorf("Mona is still in: %d", code)
	}
	if code, body := mona.form(t, "/host/enter", "username", "Mona", "password", password); code != 403 {
		t.Errorf("Mona signs in again = %d %s", code, body)
	}
	if code, _, _ := phone.read("GET", "/p/"+got.State.Code+"/state", "", ""); code != 404 {
		t.Errorf("her event is still there: %d", code)
	}
}

func TestNewPasswordLink(t *testing.T) {
	srv, _ := running(t)
	admin, _ := signIn(t, srv.URL)
	mona := newBrowser(srv.URL)
	if code, body := mona.form(t, "/host/join", "code", inviteCode(t, admin.hosts(t, "invite").Link), "username", "Mona", "password", password); code != 204 {
		t.Fatalf("joining = %d %s", code, body)
	}
	var l hostList
	if _, body, _ := admin.read("GET", "/host/hosts", "", ""); json.Unmarshal([]byte(body), &l) != nil {
		t.Fatalf("hosts = %s", body)
	}
	var id int64
	for _, p := range l.People {
		if p.Username == "Mona" {
			id = p.ID
		}
	}
	if code, _ := admin.post(t, fmt.Sprintf("/host/hosts/%d/reset", l.People[0].ID), ""); code != 404 {
		t.Errorf("a link for the admin = %d", code)
	}
	l = admin.hosts(t, fmt.Sprintf("%d/reset", id))
	_, reset, ok := strings.Cut(l.Link, "/host#reset-")
	if !ok || len(reset) < 20 || len(l.Invites) != 0 {
		t.Fatalf("after making a link = %+v", l)
	}
	other := newBrowser(srv.URL)
	if code, body := other.form(t, "/host/resetting", "code", reset); code != 200 || body != `{"username":"Mona"}` {
		t.Errorf("looking at the link = %d %s", code, body)
	}
	if code, body := other.form(t, "/host/join", "code", reset, "username", "Eve", "password", password); code != 403 || body != "badInvite" {
		t.Errorf("using the link as an invitation = %d %s", code, body)
	}
	if code, body := other.form(t, "/host/reset", "code", reset, "password", "short"); code != 400 || body != "badPassword" {
		t.Errorf("a short password = %d %s", code, body)
	}
	if code, body := other.form(t, "/host/reset", "code", reset, "password", "a whole new password"); code != 204 {
		t.Fatalf("reset = %d %s", code, body)
	}
	if code, _, _ := other.read("GET", "/host/events", "", ""); code != 200 {
		t.Errorf("not signed in after the reset: %d", code)
	}
	if code, _, _ := mona.read("GET", "/host/events", "", ""); code != 401 {
		t.Errorf("Mona's other device is still signed in: %d", code)
	}
	if code, body := newBrowser(srv.URL).form(t, "/host/reset", "code", reset, "password", "yet another password"); code != 403 || body != "badReset" {
		t.Errorf("using the link twice = %d %s", code, body)
	}
	if code, _ := newBrowser(srv.URL).form(t, "/host/enter", "username", "mona", "password", "a whole new password"); code != 204 {
		t.Errorf("signing in with the new password = %d", code)
	}
}
