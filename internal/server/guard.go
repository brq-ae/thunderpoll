package server

import (
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// visitor is the address a request really came from, or "" when the app
// cannot know it. Behind a proxy every request seems to come from the proxy,
// and anyone can write X-Forwarded-For, so that header is only believed when
// the proxy itself sent it. Reading it from the right skips proxies on the
// way, so a visitor who writes their own entry is still found.
func (a *app) visitor(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	from, err := netip.ParseAddr(host)
	if err != nil {
		return ""
	}
	from = from.Unmap()
	if a.cfg.Dev {
		return "" // on a developer's own machine everyone is the same visitor
	}
	if !a.trusted(from) {
		if a.cfg.BehindProxy {
			return "" // reached directly, or from a proxy nobody named
		}
		return from.String()
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			return ""
		}
		if hop = hop.Unmap(); !a.trusted(hop) {
			return hop.String()
		}
	}
	return ""
}

// fromProxy says whether the connection came from a trusted proxy, or from
// inside the container itself, and names where it came from.
func (a *app) fromProxy(r *http.Request) (string, bool) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	from, err := netip.ParseAddr(host)
	if err != nil {
		return host, false
	}
	from = from.Unmap()
	return from.String(), from.IsLoopback() || a.trusted(from)
}

// noteStranger writes a refused address to the log, once in ten minutes per
// address, so a proxy left off the list is easy to find and a scan cannot
// flood the log.
func (a *app) noteStranger(from string) {
	a.strangersMu.Lock()
	defer a.strangersMu.Unlock()
	now := time.Now()
	if a.strangers == nil || len(a.strangers) > 1000 {
		a.strangers = map[string]time.Time{}
	}
	if now.Sub(a.strangers[from]) < 10*time.Minute {
		return
	}
	a.strangers[from] = now
	slog.Warn("Refused a connection that did not come through a trusted proxy. If it is your proxy, add it to TRUSTED_PROXIES.", "from", from)
}

func (a *app) trusted(addr netip.Addr) bool {
	for _, p := range a.cfg.Proxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// slow limits failed tries at signing in, signing up and resetting a
// password per address, on top of the limit per name in account.Tries. Tries
// that work cost nothing, so a host is never slowed down by signing in.
func (a *app) slow(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		visitor := a.visitor(r)
		if a.signIns.spent(visitor, time.Now()) {
			w.Header().Set("Retry-After", "30")
			refuse(w, http.StatusTooManyRequests, "tooManyTries")
			return
		}
		rec := &status{ResponseWriter: w, code: http.StatusOK}
		next(rec, r)
		if rec.code >= 400 && rec.code != http.StatusTooManyRequests {
			a.signIns.allow(visitor, time.Now())
		}
	}
}

// status notes the reply's status code.
type status struct {
	http.ResponseWriter
	code int
}

func (s *status) WriteHeader(code int) {
	s.code = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *status) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// mostPeople is how many people one event gives a code to, far above a full
// hall, so a script cannot invent people without end.
const mostPeople = 3000

// limit allows bursts and then a steady pace for each key: an address, an
// event or a person. It remembers a bounded number of keys and forgets the
// quietest first, so it can never be filled up to lock others out.
type limit struct {
	mu    sync.Mutex
	rate  float64 // per second
	burst float64
	most  int
	keys  map[string]*bucket
}

type bucket struct {
	left float64
	at   time.Time
}

func newLimit(perMinute, burst, most int) *limit {
	return &limit{rate: float64(perMinute) / 60, burst: float64(burst), most: most, keys: map[string]*bucket{}}
}

// allow takes one go for key if there is one left. An empty key is never
// limited: it means the app cannot tell who is asking.
func (l *limit) allow(key string, now time.Time) bool {
	if key == "" {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.get(key, now)
	if b.left < 1 {
		return false
	}
	b.left--
	return true
}

// spent says whether key has nothing left, without taking a go.
func (l *limit) spent(key string, now time.Time) bool {
	if key == "" {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.get(key, now).left < 1
}

func (l *limit) get(key string, now time.Time) *bucket {
	b := l.keys[key]
	if b == nil {
		if len(l.keys) >= l.most {
			l.forget(now)
		}
		b = &bucket{left: l.burst, at: now}
		l.keys[key] = b
	}
	b.left = min(l.burst, b.left+now.Sub(b.at).Seconds()*l.rate)
	b.at = now
	return b
}

// forget drops keys that are full again, and if none are, the one heard from
// longest ago.
func (l *limit) forget(now time.Time) {
	var oldest string
	for k, b := range l.keys {
		if b.left+now.Sub(b.at).Seconds()*l.rate >= l.burst {
			delete(l.keys, k)
		} else if oldest == "" || b.at.Before(l.keys[oldest].at) {
			oldest = k
		}
	}
	if len(l.keys) >= l.most && oldest != "" {
		delete(l.keys, oldest)
	}
}
