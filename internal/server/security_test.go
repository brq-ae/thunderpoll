package server

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"thunderpoll/internal/account"
	"thunderpoll/internal/config"
)

// A phone needs a code the server gave it. A made-up one is a stranger, so
// it cannot get past "stop joining".
func TestMadeUpParticipantsAreStrangers(t *testing.T) {
	srv, _ := running(t)
	_, do := signIn(t, srv.URL)
	s := do("")
	inside := newBrowser(srv.URL)
	if code, _, _ := inside.read("GET", "/"+s.Code, "", ""); code != 200 {
		t.Fatalf("joining = %d", code)
	}
	do(`{"do":"joining","mode":"stop"}`)
	for _, made := range []string{strings.Repeat("A", 26), strings.Repeat("A", 26) + "." + strings.Repeat("0", 32)} {
		req, _ := http.NewRequest("GET", srv.URL+"/p/"+s.Code+"/state", nil)
		req.AddCookie(&http.Cookie{Name: "p1", Value: made})
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 403 {
			t.Errorf("a made-up code %q while joining is stopped = %d", made, res.StatusCode)
		}
	}
	if code, _, _ := inside.read("GET", "/p/"+s.Code+"/state", "", ""); code != 200 {
		t.Errorf("someone the server let in = %d", code)
	}
}

func TestLimitsAllowBurstsAndForgetTheQuietest(t *testing.T) {
	now := time.Now()
	l := newLimit(60, 3, 2)
	for i := range 3 {
		if !l.allow("a", now) {
			t.Fatalf("go %d refused", i+1)
		}
	}
	if l.allow("a", now) || !l.spent("a", now) {
		t.Fatal("a fourth go at once was allowed")
	}
	if !l.allow("a", now.Add(time.Second)) {
		t.Fatal("no go after a second")
	}
	// Filling the list never locks a newcomer out.
	l.allow("b", now)
	if !l.allow("c", now) {
		t.Fatal("a newcomer was refused because the list was full")
	}
	if !l.allow("", now) || l.spent("", now) {
		t.Fatal("an unknown visitor was limited")
	}
}

// Made-up names can no longer fill the list of sign-in tries and keep the
// real hosts waiting.
func TestSignInTriesCannotLockOthersOut(t *testing.T) {
	var tries account.Tries
	now := time.Now()
	for i := range 10_000 {
		tries.Begin(strings.Repeat("x", i%7)+string(rune('a'+i%26))+time.Duration(i).String(), now)
	}
	if wait := tries.Begin("the real host", now); wait != 0 {
		t.Fatalf("the real host waits %s", wait)
	}
}

func TestFailedSignInsAreLimitedPerAddress(t *testing.T) {
	cfg, err := config.Load(func(k string) string {
		return map[string]string{"DOMAIN": "quiz.example.com", "BEHIND_PROXY": "true", "TRUSTED_PROXIES": "private"}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	h, _, _ := site(t, cfg)
	try := func(i int, from string) (int, string) {
		r := httptest.NewRequest("POST", "/host/enter", strings.NewReader("username=nobody"+string(rune('a'+i))+"&password=wrong+wrong+wrong"))
		r.Host = "quiz.example.com"
		r.RemoteAddr = "10.0.0.2:1234"
		r.Header.Set("X-Forwarded-Proto", "https")
		r.Header.Set("X-Forwarded-For", from)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	refused := false
	for i := range 15 {
		code, body := try(i, "203.0.113.9")
		refused = refused || code == 429 && body == "tooManyTries"
	}
	if !refused {
		t.Fatal("15 failed sign-ins in a row from one address were all tried")
	}
	if code, _ := try(20, "203.0.113.10"); code == 429 {
		t.Fatal("someone else was refused too")
	}
}

func TestTheRealVisitorBehindAProxy(t *testing.T) {
	proxies, err := config.Load(func(k string) string {
		return map[string]string{"DOMAIN": "quiz.example.com", "BEHIND_PROXY": "true", "TRUSTED_PROXIES": "private, cloudflare"}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	a := &app{cfg: proxies}
	for _, c := range []struct{ from, forwarded, want string }{
		{"10.0.0.2:1", "203.0.113.9", "203.0.113.9"},
		{"10.0.0.2:1", "1.1.1.1, 203.0.113.9, 162.158.1.1", "203.0.113.9"}, // a visitor's own entry is skipped
		{"203.0.113.50:1", "1.1.1.1", ""},                                  // reached directly: nobody to believe
		{"10.0.0.2:1", "", ""},
		{"10.0.0.2:1", "not an address", ""},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.from
		if c.forwarded != "" {
			r.Header.Set("X-Forwarded-For", c.forwarded)
		}
		if got := a.visitor(r); got != c.want {
			t.Errorf("from %s with %q = %q, want %q", c.from, c.forwarded, got, c.want)
		}
	}
	if (&app{cfg: config.Config{BehindProxy: true}}).visitor(httptest.NewRequest("GET", "/", nil)) != "" {
		t.Error("without named proxies every visitor would share one limit")
	}
	if _, err := config.Load(func(k string) string {
		return map[string]string{"DOMAIN": "quiz.example.com", "BEHIND_PROXY": "true", "TRUSTED_PROXIES": "everyone"}[k]
	}); err == nil {
		t.Error("a wrong TRUSTED_PROXIES was accepted")
	}
	if !netip.MustParsePrefix("162.158.0.0/15").Contains(netip.MustParseAddr("162.158.1.1")) {
		t.Fatal("the test's Cloudflare address is wrong")
	}
}

func TestBrowsersAreToldToUseHTTPSOnly(t *testing.T) {
	h, _, _ := site(t, config.Config{Domain: "quiz.example.com", BehindProxy: true})
	r := httptest.NewRequest("GET", "/healthz", nil)
	r.Host = "quiz.example.com"
	r.Header.Set("X-Forwarded-Proto", "https")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if got := w.Header().Get("Strict-Transport-Security"); got != "max-age=31536000" {
		t.Errorf("HSTS = %q", got)
	}
}

// Behind a proxy the app answers only its proxies, so an open port gives a
// stranger nothing, and says plainly what to fix when the proxy is missing.
func TestOnlyTheProxyIsAnswered(t *testing.T) {
	for _, c := range []struct {
		proxies, from string
		ok            bool
	}{
		{"10.0.0.2", "10.0.0.2:5000", true},
		{"10.0.0.2", "10.0.0.3:5000", false}, // another device on the same network
		{"10.0.0.2", "127.0.0.1:5000", true}, // the container itself
		{"", "192.168.1.5:5000", true},       // by default, a proxy on the same network
		{"", "203.0.113.5:5000", false},      // but never the open internet
		{"private, cloudflare", "[2001:db8::1]:5000", false},
	} {
		cfg, err := config.Load(func(k string) string {
			return map[string]string{"DOMAIN": "quiz.example.com", "BEHIND_PROXY": "true", "TRUSTED_PROXIES": c.proxies}[k]
		})
		if err != nil {
			t.Fatal(err)
		}
		h, _, _ := site(t, cfg)
		for _, path := range []string{"/", "/healthz"} {
			r := httptest.NewRequest("GET", path, nil)
			r.Host = "quiz.example.com"
			r.RemoteAddr = c.from
			r.Header.Set("X-Forwarded-Proto", "https")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			want := 200
			if !c.ok && path == "/" {
				want = 403
			}
			if w.Code != want {
				t.Errorf("%s from %s with %q = %d, want %d", path, c.from, c.proxies, w.Code, want)
			}
			if w.Code == 403 && !strings.Contains(w.Body.String(), "TRUSTED_PROXIES") {
				t.Errorf("the refusal does not say what to fix: %s", w.Body.String())
			}
		}
	}
}
