// Package server answers every web request.
package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"thunderpoll/internal/config"
)

type Pinger interface{ Ping(context.Context) error }

type asset struct {
	kind      string
	raw, gzip []byte
}

type app struct {
	cfg    config.Config
	db     Pinger
	assets map[string]asset
	pages  map[string]asset
}

const htmlTag = `<html lang="en" dir="ltr">`

func New(cfg config.Config, db Pinger, dist fs.FS) (http.Handler, error) {
	a := &app{cfg: cfg, db: db, assets: map[string]asset{}, pages: map[string]asset{}}
	index, err := fs.ReadFile(dist, "index.html")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("the screens are missing from this build; run scripts/build.sh")
	} else if err != nil {
		return nil, err
	}
	if bytes.Count(index, []byte(htmlTag)) != 1 {
		return nil, errors.New("index.html has no replaceable language tag")
	}
	a.pages["en"] = pack("text/html; charset=utf-8", index)
	a.pages["ar"] = pack("text/html; charset=utf-8", bytes.Replace(index, []byte(htmlTag), []byte(`<html lang="ar" dir="rtl">`), 1))
	err = fs.WalkDir(dist, "assets", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := fs.ReadFile(dist, name)
		if err != nil {
			return err
		}
		kind := mime.TypeByExtension(path.Ext(name))
		if kind == "" {
			return fmt.Errorf("unknown file type: %s", name)
		}
		a.assets["/"+name] = pack(kind, body)
		return nil
	})
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.page)
	mux.HandleFunc("GET /assets/", a.asset)
	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", a.health)
	root.Handle("/", a.onlyThroughProxy(mux))
	return headers(root), nil
}

func pack(kind string, raw []byte) asset {
	var b bytes.Buffer
	z, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
	z.Write(raw)
	z.Close()
	p := asset{kind: kind, raw: raw}
	if b.Len() < len(raw) {
		p.gzip = b.Bytes()
	}
	return p
}

func (p asset) send(w http.ResponseWriter, r *http.Request) {
	body := p.raw
	w.Header().Set("Content-Type", p.kind)
	w.Header().Add("Vary", "Accept-Encoding")
	if p.gzip != nil && acceptsGzip(r.Header.Get("Accept-Encoding")) {
		w.Header().Set("Content-Encoding", "gzip")
		body = p.gzip
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Write(body)
}

func acceptsGzip(header string) bool {
	for part := range strings.SplitSeq(header, ",") {
		if name, q := weighted(part); name == "gzip" && q > 0 {
			return true
		}
	}
	return false
}

func (a *app) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	w.Header().Set("Cache-Control", "no-store")
	if err := a.db.Ping(ctx); err != nil {
		slog.Error("Database check failed", "error", err)
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Write([]byte("ok\n"))
}

func (a *app) asset(w http.ResponseWriter, r *http.Request) {
	f, ok := a.assets[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	// File names change whenever their contents do, so they can be kept for good.
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	f.send(w, r)
}

func (a *app) page(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	if l := r.URL.Query().Get("lang"); a.pages[l].raw != nil {
		http.SetCookie(w, &http.Cookie{Name: "lang", Value: l, Path: "/", MaxAge: 31536000, HttpOnly: true, Secure: !a.cfg.Dev, SameSite: http.SameSiteLaxMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	w.Header().Add("Vary", "Accept-Language")
	w.Header().Add("Vary", "Cookie")
	a.pages[a.language(r)].send(w, r)
}

func (a *app) language(r *http.Request) string {
	if c, err := r.Cookie("lang"); err == nil && a.pages[c.Value].raw != nil {
		return c.Value
	}
	best, bestQ := "en", 0.0
	for part := range strings.SplitSeq(r.Header.Get("Accept-Language"), ",") {
		tag, q := weighted(part)
		base, _, _ := strings.Cut(tag, "-")
		if a.pages[base].raw != nil && q > bestQ {
			best, bestQ = base, q
		}
	}
	return best
}

// weighted reads one "value;q=0.8" item from a request header.
func weighted(item string) (string, float64) {
	name, rest, _ := strings.Cut(item, ";")
	q := 1.0
	if v, ok := strings.CutPrefix(strings.TrimSpace(rest), "q="); ok {
		var err error
		if q, err = strconv.ParseFloat(v, 64); err != nil {
			q = 0
		}
	}
	return strings.ToLower(strings.TrimSpace(name)), q
}

// onlyThroughProxy turns a setup mistake into a clear message. It is not a
// security boundary: someone on the same network can send the same headers.
func (a *app) onlyThroughProxy(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.cfg.BehindProxy {
			host := r.Host
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			if !strings.EqualFold(host, a.cfg.Domain) {
				http.Error(w, "Please open "+a.cfg.URL()+" instead. If that is the address you used, your proxy is not passing the Host header on.", http.StatusMisdirectedRequest)
				return
			}
			if !strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
				http.Error(w, "Please open "+a.cfg.URL()+" instead. If that is the address you used, your proxy must use HTTPS and send X-Forwarded-Proto: https.", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
