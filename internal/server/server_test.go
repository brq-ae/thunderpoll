package server

import (
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"thunderpoll/internal/config"
	"thunderpoll/internal/live"
	"thunderpoll/internal/store"
)

var dist = fstest.MapFS{
	"home.html":      {Data: []byte("<!doctype html>" + htmlTag + "home " + strings.Repeat("page ", 50) + bootMark + "</html>")},
	"phone.html":     {Data: []byte("<!doctype html>" + htmlTag + "phone " + bootMark + "</html>")},
	"host.html":      {Data: []byte("<!doctype html>" + htmlTag + "host " + bootMark + "</html>")},
	"event.html":     {Data: []byte("<!doctype html>" + htmlTag + "event " + bootMark + "</html>")},
	"screen.html":    {Data: []byte("<!doctype html>" + htmlTag + "screen " + bootMark + "</html>")},
	"privacy.html":   {Data: []byte("<!doctype html>" + htmlTag + "privacy " + bootMark + "</html>")},
	"helper.html":    {Data: []byte("<!doctype html>" + htmlTag + "helper " + bootMark + "</html>")},
	"assets/app.js":  {Data: []byte(strings.Repeat("let a = 1;", 50))},
	"assets/app.css": {Data: []byte("a{}")},
	"assets/f.woff2": {Data: []byte("font")},
}

const testCode = "ABCD-EFGH-JKLM"

func site(t *testing.T, cfg config.Config) (http.Handler, *store.Store, chan struct{}) {
	t.Helper()
	st, err := store.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	stopping := make(chan struct{})
	h, err := New(cfg, st, live.NewManager(st), testCode, dist, stopping)
	if err != nil {
		t.Fatal(err)
	}
	return h, st, stopping
}

func handler(t *testing.T) http.Handler {
	cfg, err := config.Load(func(k string) string {
		return map[string]string{"DOMAIN": "quiz.example.com", "BEHIND_PROXY": "true"}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	h, _, _ := site(t, cfg)
	return h
}

func get(h http.Handler, path string, change func(*http.Request)) *http.Response {
	r := httptest.NewRequest("GET", "http://quiz.example.com"+path, nil)
	r.Header.Set("X-Forwarded-Proto", "https")
	r.RemoteAddr = "10.0.0.2:1234" // the proxy
	if change != nil {
		change(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result()
}

func text(t *testing.T, r *http.Response) string {
	t.Helper()
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLanguage(t *testing.T) {
	h := handler(t)
	cases := []struct{ name, accept, cookie, want string }{
		{"nothing", "", "", "en"},
		{"arabic phone", "ar-AE,ar;q=0.9,en;q=0.8", "", "ar"},
		{"english first", "en-GB,ar;q=0.5", "", "en"},
		{"weights matter more than order", "en;q=0.3,ar;q=0.9", "", "ar"},
		{"unsupported", "fr,de;q=0.9", "", "en"},
		{"choice wins", "ar", "en", "en"},
		{"broken choice", "ar", "xx", "ar"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			body := text(t, get(h, "/", func(r *http.Request) {
				r.Header.Set("Accept-Language", c.accept)
				if c.cookie != "" {
					r.AddCookie(&http.Cookie{Name: "lang", Value: c.cookie})
				}
			}))
			dir := map[string]string{"en": "ltr", "ar": "rtl"}[c.want]
			if !strings.Contains(body, `<html lang="`+c.want+`" dir="`+dir+`">`) {
				t.Fatalf("wrong language: %.80s", body)
			}
		})
	}
}

func TestChoosingLanguage(t *testing.T) {
	h := handler(t)
	res := get(h, "/?lang=ar", nil)
	if res.StatusCode != 303 || res.Header.Get("Location") != "/" {
		t.Fatalf("got %d to %q", res.StatusCode, res.Header.Get("Location"))
	}
	c := res.Cookies()
	if len(c) != 1 || c[0].Value != "ar" || !c[0].Secure || !c[0].HttpOnly {
		t.Fatalf("cookie = %+v", c)
	}
	if res := get(h, "/?lang=xx", nil); res.StatusCode != 200 || len(res.Cookies()) != 0 {
		t.Fatal("an unknown language was accepted")
	}
}

func TestProxyMistakesAreExplained(t *testing.T) {
	h := handler(t)
	cases := []struct {
		name   string
		change func(*http.Request)
		code   int
	}{
		{"right", nil, 200},
		{"right with port", func(r *http.Request) { r.Host = "Quiz.Example.com:443" }, 200},
		{"opened by number", func(r *http.Request) { r.Host = "192.0.2.10:12103" }, 421},
		{"not https", func(r *http.Request) { r.Header.Set("X-Forwarded-Proto", "http") }, 403},
		{"skipped the proxy", func(r *http.Request) { r.Header.Del("X-Forwarded-Proto") }, 403},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := get(h, "/", c.change)
			if res.StatusCode != c.code {
				t.Fatalf("status = %d, want %d", res.StatusCode, c.code)
			}
			if c.code != 200 && !strings.Contains(text(t, res), "https://quiz.example.com") {
				t.Fatal("the message does not say which address to open")
			}
		})
	}
}

func TestAssets(t *testing.T) {
	h := handler(t)
	res := get(h, "/assets/app.js", func(r *http.Request) { r.Header.Set("Accept-Encoding", "br, gzip") })
	if res.Header.Get("Content-Encoding") != "gzip" || !strings.Contains(res.Header.Get("Cache-Control"), "immutable") || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/javascript") {
		t.Fatalf("headers = %v", res.Header)
	}
	z, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(z); err != nil || string(b) != strings.Repeat("let a = 1;", 50) {
		t.Fatalf("damaged file: %v", err)
	}
	res = get(h, "/assets/app.js", func(r *http.Request) { r.Header.Set("Accept-Encoding", "gzip;q=0") })
	if res.Header.Get("Content-Encoding") != "" {
		t.Fatal("compressed for a browser that refused it")
	}
	if kind := get(h, "/assets/f.woff2", nil).Header.Get("Content-Type"); kind != "font/woff2" {
		t.Errorf("font type = %q", kind)
	}
	for _, p := range []string{"/assets/", "/assets/missing.js", "/assets/../home.html", "/nothing", "/123456"} {
		if code := get(h, p, nil).StatusCode; code == 200 {
			t.Errorf("%s was served", p)
		}
	}
}

func TestSafetyHeadersEverywhere(t *testing.T) {
	h := handler(t)
	for _, p := range []string{"/", "/assets/app.js", "/nothing", "/healthz"} {
		res := get(h, p, nil)
		if !strings.Contains(res.Header.Get("Content-Security-Policy"), "default-src 'self'") || res.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s is missing safety headers", p)
		}
	}
}

func TestHealth(t *testing.T) {
	inside := func(r *http.Request) { r.Host = "127.0.0.1:12103"; r.Header.Del("X-Forwarded-Proto") }
	if code := get(handler(t), "/healthz", inside).StatusCode; code != 200 {
		t.Fatalf("healthy = %d", code)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // the database cannot answer a request that is already over
	res := get(handler(t), "/healthz", func(r *http.Request) { *r = *r.WithContext(ctx) })
	if res.StatusCode != 503 || strings.Contains(text(t, res), "cancel") {
		t.Fatalf("unhealthy = %d", res.StatusCode)
	}
}

func TestMissingScreensAreExplained(t *testing.T) {
	if _, err := New(config.Config{}, nil, nil, "", fstest.MapFS{}, nil); err == nil || !strings.Contains(err.Error(), "screens are missing") {
		t.Fatalf("error = %v", err)
	}
}
