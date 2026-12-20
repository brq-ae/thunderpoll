package server

import (
	"strings"
	"testing"
)

func TestPrivacyPage(t *testing.T) {
	srv, _ := running(t)
	admin, _ := signIn(t, srv.URL)
	visitor := newBrowser(srv.URL)
	boot := func() string {
		t.Helper()
		code, body, err := visitor.read("GET", "/privacy", "", "")
		_, after, ok := strings.Cut(body, `id="boot">`)
		if err != nil || code != 200 || !ok {
			t.Fatalf("privacy page = %d %s", code, body)
		}
		data, _, _ := strings.Cut(after, "</script>")
		return data
	}
	if got := boot(); got != `{"name":"","contact":"","cloudflare":false}` {
		t.Errorf("before it is filled in = %s", got)
	}

	if code, _ := visitor.form(t, "/host/privacy", "name", "Stranger"); code != 401 {
		t.Errorf("a stranger's change = %d", code)
	}
	mona := newBrowser(srv.URL)
	invite := inviteCode(t, admin.hosts(t, "invite").Link)
	code, body := mona.form(t, "/host/join", "code", invite, "username", "Mona", "password", password)
	expect(t, "joining", code, body, 204, "")
	if code, _ := mona.form(t, "/host/privacy", "name", "Mona"); code != 404 {
		t.Errorf("another host's change = %d", code)
	}
	if _, body, _ := mona.read("GET", "/host", "", ""); !strings.Contains(body, `"privacy":null`) {
		t.Error("another host is offered the form")
	}
	for _, bad := range []string{strings.Repeat("م", 101), "two\nlines"} {
		code, body := admin.form(t, "/host/privacy", "name", bad)
		expect(t, "a bad name", code, body, 400, "badPrivacy")
	}

	code, body = admin.form(t, "/host/privacy", "name", " </script><b>Samir ", "contact", "hello@example.com", "cloudflare", "true")
	expect(t, "saving", code, body, 204, "")
	if got := boot(); got != `{"name":"\u003c/script\u003e\u003cb\u003eSamir","contact":"hello@example.com","cloudflare":true}` {
		t.Errorf("after saving = %s", got)
	}
	code, body = admin.form(t, "/host/privacy", "name", "", "contact", "")
	expect(t, "clearing", code, body, 204, "")
	if got := boot(); got != `{"name":"","contact":"","cloudflare":false}` {
		t.Errorf("after clearing = %s", got)
	}
}
