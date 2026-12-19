package server

import (
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"thunderpoll/internal/config"
)

type db struct{ err error }

func (d db) Ping(context.Context) error { return d.err }

func handler(t *testing.T, d db) http.Handler {
	t.Helper()
	h, err := New(config.Config{Domain: "quiz.example.com", BehindProxy: true}, d, fstest.MapFS{
		"index.html":     {Data: []byte("<!doctype html>" + htmlTag + strings.Repeat("page ", 50) + "</html>")},
		"assets/app.js":  {Data: []byte(strings.Repeat("let a = 1;", 50))},
		"assets/app.css": {Data: []byte("a{}")},
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func get(h http.Handler, path string, change func(*http.Request)) *http.Response {
	r := httptest.NewRequest("GET", "http://quiz.example.com"+path, nil)
	r.Header.Set("X-Forwarded-Proto", "https")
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
	h := handler(t, db{})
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
	h := handler(t, db{})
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
	h := handler(t, db{})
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
	h := handler(t, db{})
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
	for _, p := range []string{"/assets/", "/assets/missing.js", "/assets/../index.html", "/nothing"} {
		if code := get(h, p, nil).StatusCode; code == 200 {
			t.Errorf("%s was served", p)
		}
	}
}

func TestSafetyHeadersEverywhere(t *testing.T) {
	h := handler(t, db{})
	for _, p := range []string{"/", "/assets/app.js", "/nothing", "/healthz"} {
		res := get(h, p, nil)
		if !strings.Contains(res.Header.Get("Content-Security-Policy"), "default-src 'self'") || res.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s is missing safety headers", p)
		}
	}
}

func TestHealth(t *testing.T) {
	inside := func(r *http.Request) { r.Host = "127.0.0.1:12103"; r.Header.Del("X-Forwarded-Proto") }
	if code := get(handler(t, db{}), "/healthz", inside).StatusCode; code != 200 {
		t.Fatalf("healthy = %d", code)
	}
	res := get(handler(t, db{errors.New("secret detail")}), "/healthz", inside)
	if res.StatusCode != 503 || strings.Contains(text(t, res), "secret") {
		t.Fatalf("unhealthy = %d", res.StatusCode)
	}
}

func TestMissingScreensAreExplained(t *testing.T) {
	if _, err := New(config.Config{}, db{}, fstest.MapFS{}); err == nil || !strings.Contains(err.Error(), "screens are missing") {
		t.Fatalf("error = %v", err)
	}
}
