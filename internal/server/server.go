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
	"sync"
	"time"

	"thunderpoll/internal/account"
	"thunderpoll/internal/config"
	"thunderpoll/internal/live"
	"thunderpoll/internal/store"
)

type asset struct {
	kind      string
	raw, gzip []byte
}

type app struct {
	cfg          config.Config
	st           *store.Store
	live         *live.Manager
	setupCode    string
	deviceSecret string
	peopleSecret string
	tries        account.Tries
	// Limits, so one machine or script cannot take over an event or the site.
	signIns   *limit // sign-in, sign-up and reset tries, per address
	badCodes  *limit // join codes that lead nowhere, per address
	newcomers *limit // new people, per address
	arrivals  *limit // new people, per event
	actions   *limit // answers, questions and likes, per person
	peopleMu  sync.Mutex
	people    map[int64]int // people given a code so far, per event
	// Addresses refused for not being a trusted proxy, to log each rarely.
	strangersMu sync.Mutex
	strangers   map[string]time.Time
	stopping    <-chan struct{} // closed when live channels must end
	assets      map[string]asset
	pages       map[string][]byte
}

const htmlTag = `<html lang="en" dir="ltr">`

// New builds the whole site. Live channels end when stopping is closed.
func New(cfg config.Config, st *store.Store, events *live.Manager, setupCode string, dist fs.FS, stopping <-chan struct{}) (http.Handler, error) {
	// Go does not know fonts by itself, and the container has no list of types.
	if err := mime.AddExtensionType(".woff2", "font/woff2"); err != nil {
		return nil, err
	}
	a := &app{cfg: cfg, st: st, live: events, setupCode: setupCode, stopping: stopping, assets: map[string]asset{}, pages: map[string][]byte{}}
	for _, name := range []string{"home", "phone", "host", "event", "screen", "privacy", "helper"} {
		page, err := fs.ReadFile(dist, name+".html")
		if errors.Is(err, fs.ErrNotExist) {
			return nil, errors.New("the screens are missing from this build; run scripts/build.sh")
		} else if err != nil {
			return nil, err
		}
		for _, part := range []string{htmlTag, bootMark} {
			if bytes.Count(page, []byte(part)) != 1 {
				return nil, fmt.Errorf("%s.html must contain %s once", name, part)
			}
		}
		a.pages[name] = page
	}
	err := fs.WalkDir(dist, "assets", func(name string, d fs.DirEntry, err error) error {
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
	if a.deviceSecret, err = st.Secret(context.Background(), "device"); err != nil {
		return nil, err
	}
	if a.peopleSecret, err = st.Secret(context.Background(), "participant"); err != nil {
		return nil, err
	}
	a.signIns = newLimit(20, 10, 50_000)
	// A whole room may share one address and some will mistype the code; a
	// script trying 900,000 codes still gets nowhere.
	a.badCodes = newLimit(60, 100, 50_000)
	// A whole room may share one address, so these are generous.
	a.newcomers = newLimit(600, 400, 50_000)
	a.arrivals = newLimit(1200, 600, 10_000)
	a.actions = newLimit(60, 30, 200_000)
	a.people = map[int64]int{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.homePage)
	mux.HandleFunc("GET /{code}", a.phonePage)
	mux.HandleFunc("GET /privacy", a.privacyPage)
	mux.HandleFunc("POST /host/privacy", a.user(a.setPrivacy))
	mux.HandleFunc("GET /p/{code}/live", a.phone(a.phoneLive))
	mux.HandleFunc("GET /p/{code}/state", a.phone(a.phoneState))
	mux.HandleFunc("POST /p/{code}/vote", a.phone(a.vote))
	mux.HandleFunc("POST /p/{code}/name", a.phone(a.name))
	mux.HandleFunc("POST /p/{code}/more", a.phone(a.more))
	mux.HandleFunc("POST /p/{code}/ask", a.phone(a.ask))
	mux.HandleFunc("POST /p/{code}/like", a.phone(a.like))
	mux.HandleFunc("GET /help", a.helperPage)
	mux.HandleFunc("GET /help/{token}", a.oldHelperLink)
	mux.HandleFunc("POST /h/enter", a.slow(a.helperEnter))
	mux.HandleFunc("GET /h/live", a.helper(a.helperLive))
	mux.HandleFunc("GET /h/state", a.helper(a.helperState))
	mux.HandleFunc("POST /h/do", a.helper(a.helperAct))
	mux.HandleFunc("GET /host", a.hostPage)
	mux.HandleFunc("GET /host/events/{id}", a.eventPage)
	mux.HandleFunc("GET /screen/{id}", a.screenPage)
	mux.HandleFunc("GET /host/events", a.user(a.listEvents))
	mux.HandleFunc("POST /host/events", a.user(a.newEvent))
	mux.HandleFunc("POST /host/events/{id}/copy", a.host(a.copyEvent))
	mux.HandleFunc("POST /host/events/{id}/rehearse", a.host(a.rehearse))
	mux.HandleFunc("GET /host/events/{id}/rehearsal", a.host(a.rehearsal))
	mux.HandleFunc("POST /host/events/{id}/delete", a.host(a.deleteEvent))
	mux.HandleFunc("POST /host/events/{id}/tidy", a.host(a.tidyEvent))
	mux.HandleFunc("POST /host/events/{id}/restore", a.user(a.restoreEvent))
	mux.HandleFunc("GET /host/events/{id}/results", a.host(a.eventResults))
	mux.HandleFunc("GET /host/events/{id}/results.csv", a.host(a.download))
	mux.HandleFunc("GET /host/events/{id}/ai", a.host(a.aiCopy))
	mux.HandleFunc("POST /host/events/{id}/ai", a.host(a.aiAdd))
	mux.HandleFunc("POST /host/events/{id}/ai/check", a.host(a.aiCheckAdd))
	mux.HandleFunc("GET /host/ai", a.user(a.aiInstructions))
	mux.HandleFunc("POST /host/ai/check", a.user(a.aiCheck))
	mux.HandleFunc("POST /host/ai", a.user(a.aiCreate))
	mux.HandleFunc("POST /host/signup", a.slow(a.signUp))
	mux.HandleFunc("POST /host/invited", a.slow(a.invited))
	mux.HandleFunc("POST /host/join", a.slow(a.join))
	mux.HandleFunc("GET /host/hosts", a.admin(a.listHosts))
	mux.HandleFunc("POST /host/hosts/invite", a.admin(a.invite))
	mux.HandleFunc("POST /host/hosts/invites/{id}/cancel", a.admin(a.cancelInvite))
	mux.HandleFunc("POST /host/hosts/{id}/remove", a.admin(a.removeHost))
	mux.HandleFunc("POST /host/hosts/{id}/reset", a.admin(a.resetLink))
	mux.HandleFunc("POST /host/resetting", a.slow(a.resetting))
	mux.HandleFunc("POST /host/reset", a.slow(a.reset))
	mux.HandleFunc("POST /host/enter", a.slow(a.enter))
	mux.HandleFunc("POST /host/leave", a.leave)
	mux.HandleFunc("POST /host/password", a.changePassword)
	mux.HandleFunc("GET /host/events/{id}/live", a.host(a.hostLive))
	mux.HandleFunc("GET /host/events/{id}/state", a.host(a.hostState))
	mux.HandleFunc("POST /host/events/{id}/do", a.host(a.act))
	mux.HandleFunc("GET /host/events/{id}/qr.svg", a.host(a.qrCode))
	mux.HandleFunc("GET /screen/events/{id}/live", a.host(a.screenLive))
	mux.HandleFunc("GET /screen/events/{id}/state", a.host(a.screenState))
	mux.HandleFunc("GET /assets/", a.asset)
	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", a.health)
	root.Handle("/", a.onlyThroughProxy(http.NewCrossOriginProtection().Handler(mux)))
	return headers(root, !cfg.Dev), nil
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

func (p asset) send(w http.ResponseWriter, r *http.Request, status int) {
	body := p.raw
	w.Header().Set("Content-Type", p.kind)
	w.Header().Add("Vary", "Accept-Encoding")
	if p.gzip != nil && acceptsGzip(r.Header.Get("Accept-Encoding")) {
		w.Header().Set("Content-Encoding", "gzip")
		body = p.gzip
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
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
	if err := a.st.Ping(ctx); err != nil {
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
	f.send(w, r, http.StatusOK)
}

func (a *app) language(r *http.Request) string {
	if c, err := r.Cookie("lang"); err == nil && (c.Value == "en" || c.Value == "ar") {
		return c.Value
	}
	best, bestQ := "en", 0.0
	for part := range strings.SplitSeq(r.Header.Get("Accept-Language"), ",") {
		tag, q := weighted(part)
		base, _, _ := strings.Cut(tag, "-")
		if (base == "en" || base == "ar") && q > bestQ {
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

// onlyThroughProxy answers only the proxies in TRUSTED_PROXIES, so a port
// that is open by mistake gives a stranger nothing, and turns setup mistakes
// into clear messages.
func (a *app) onlyThroughProxy(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.cfg.BehindProxy {
			if from, ok := a.fromProxy(r); !ok {
				a.noteStranger(from)
				http.Error(w, "This server only answers its own proxy. This connection came from "+from+". If that is your proxy, add it to TRUSTED_PROXIES.", http.StatusForbidden)
				return
			}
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

func headers(next http.Handler, https bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		if https {
			// Browsers then never try this site over plain HTTP again.
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
