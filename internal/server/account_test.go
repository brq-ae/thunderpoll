package server

import (
	"context"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"thunderpoll/internal/config"
	"thunderpoll/internal/store"
)

const password = "correct horse battery"

var farFuture = time.Now().Add(1000 * time.Hour)

func (b browser) form(t *testing.T, path string, pairs ...string) (int, string) {
	t.Helper()
	v := url.Values{}
	for i := 0; i < len(pairs); i += 2 {
		v.Set(pairs[i], pairs[i+1])
	}
	code, body, err := b.read("POST", path, "application/x-www-form-urlencoded", v.Encode())
	if err != nil {
		t.Fatal(err)
	}
	return code, body
}

func (b browser) inside(t *testing.T) bool {
	t.Helper()
	_, page, err := b.read("GET", "/host", "", "")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Contains(page, `"username":"Samir"`)
}

func expect(t *testing.T, name string, code int, body string, wantCode int, want string) {
	t.Helper()
	if code != wantCode || body != want {
		t.Errorf("%s = %d %q, want %d %q", name, code, body, wantCode, want)
	}
}

func TestSignUpOnlyOnceAndOnlyWithTheCode(t *testing.T) {
	srv, _ := running(t)
	b := newBrowser(srv.URL)
	if _, page, _ := b.read("GET", "/host", "", ""); !strings.Contains(page, `{"setup":true}`) {
		t.Fatal("no sign-up page on a new server")
	}
	for _, c := range []struct{ name, code, user, pass, want string }{
		{"no code", "", "Samir", password, "wrongCode"},
		{"wrong code", "ABCD-EFGH-JKLN", "Samir", password, "wrongCode"},
		{"bad username", testCode, "a b", password, "badUsername"},
		{"short password", testCode, "Samir", "short", "badPassword"},
		{"username as password", testCode, "samir.example", "Samir.Example", "badPassword"},
	} {
		code, body := b.form(t, "/host/signup", "code", c.code, "username", c.user, "password", c.pass)
		if body != c.want || code < 400 {
			t.Errorf("%s = %d %q", c.name, code, body)
		}
	}
	// Several people pressing at once: exactly one account may come out.
	var wg sync.WaitGroup
	var mu sync.Mutex
	made := 0
	for range 5 {
		wg.Go(func() {
			code, _ := newBrowser(srv.URL).form(t, "/host/signup", "code", "abcd efgh jklm", "username", "Samir", "password", password)
			mu.Lock()
			defer mu.Unlock()
			if code == 204 {
				made++
			} else if code != 409 {
				t.Errorf("sign-up = %d", code)
			}
		})
	}
	wg.Wait()
	if made != 1 {
		t.Fatalf("%d first accounts", made)
	}
	code, body := b.form(t, "/host/signup", "code", testCode, "username", "stranger", "password", password)
	expect(t, "second sign-up", code, body, 409, "setupDone")
	if _, page, _ := b.read("GET", "/host", "", ""); !strings.Contains(page, `{"setup":false}`) {
		t.Error("the sign-up page is still open")
	}
}

func TestSignInAndOut(t *testing.T) {
	srv, _ := running(t)
	signIn(t, srv.URL)
	b := newBrowser(srv.URL)
	code, body := b.form(t, "/host/enter", "username", "Samir", "password", "wrong password")
	expect(t, "wrong password", code, body, 403, "wrongSignIn")
	code, body = b.form(t, "/host/enter", "username", "nobody", "password", password)
	expect(t, "unknown name", code, body, 403, "wrongSignIn")
	code, body = b.form(t, "/host/enter", "username", " SAMIR ", "password", password)
	expect(t, "right password", code, body, 204, "")
	if !b.inside(t) {
		t.Fatal("not signed in")
	}
	b.form(t, "/host/leave")
	if b.inside(t) {
		t.Fatal("still signed in")
	}
}

func TestSignedOutSessionsCannotBeReused(t *testing.T) {
	srv, _ := running(t)
	b, _ := signIn(t, srv.URL)
	at, _ := url.Parse(srv.URL)
	stolen := b.Jar.Cookies(at)
	b.form(t, "/host/leave")
	thief := newBrowser(srv.URL)
	thief.Jar.(*cookiejar.Jar).SetCookies(at, stolen)
	if thief.inside(t) {
		t.Fatal("an old session still works after signing out")
	}
}

func TestGuessingIsSlowedWithoutLockingTheOwnerOut(t *testing.T) {
	srv, _ := running(t)
	owner, _ := signIn(t, srv.URL)
	owner.form(t, "/host/leave")
	stranger := newBrowser(srv.URL)
	limited := false
	for range 8 {
		code, body := stranger.form(t, "/host/enter", "username", "samir", "password", "guess guess")
		limited = limited || code == 429 && body == "tooManyTries"
	}
	if !limited {
		t.Fatal("guessing was never slowed")
	}
	code, body := owner.form(t, "/host/enter", "username", "Samir", "password", password)
	expect(t, "the owner on a known device", code, body, 204, "")
}

func TestChangingThePassword(t *testing.T) {
	srv, _ := running(t)
	b, _ := signIn(t, srv.URL)
	other := newBrowser(srv.URL)
	other.form(t, "/host/enter", "username", "samir", "password", password)
	const fresh = "another good password"
	code, body := newBrowser(srv.URL).form(t, "/host/password", "old", password, "password", fresh)
	expect(t, "a stranger", code, body, 401, "signInFirst")
	code, body = b.form(t, "/host/password", "old", "not this one", "password", fresh)
	expect(t, "wrong current password", code, body, 403, "wrongPassword")
	code, body = b.form(t, "/host/password", "old", password, "password", "short")
	expect(t, "short password", code, body, 400, "badPassword")
	code, body = b.form(t, "/host/password", "old", password, "password", fresh)
	expect(t, "changing it", code, body, 204, "")
	if !b.inside(t) || other.inside(t) {
		t.Error("only the device that changed it should stay signed in")
	}
	code, body = other.form(t, "/host/enter", "username", "samir", "password", password)
	expect(t, "the old password", code, body, 403, "wrongSignIn")
}

func TestResetFromTheServer(t *testing.T) {
	_, st, _ := site(t, config.Config{Dev: true})
	ctx := context.Background()
	if _, err := ResetPassword(ctx, st, "samir"); err == nil {
		t.Fatal("reset an account that does not exist")
	}
	id, err := st.CreateFirstUser(ctx, "Samir", "samir", "old")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddSession(ctx, []byte("token"), id, farFuture); err != nil {
		t.Fatal(err)
	}
	if fresh, err := ResetPassword(ctx, st, " SAMIR"); err != nil || len(fresh) < 10 {
		t.Fatalf("reset = %q, %v", fresh, err)
	}
	if _, err := st.UserBySession(ctx, []byte("token")); err != store.ErrNotFound {
		t.Fatalf("the old session still works: %v", err)
	}
}
