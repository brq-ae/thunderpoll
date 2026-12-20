package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	mrand "math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"thunderpoll/internal/live"
	"thunderpoll/internal/store"
)

const beat = 15 * time.Second

// stream is the live channel: it sends the current state at once, then every
// change, and a regular beat so proxies and phones know it is alive.
func (a *app) stream(w http.ResponseWriter, r *http.Request, e *live.Event, role live.Role, who []byte) {
	sub := e.Subscribe(role, string(who))
	defer sub.Close()
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("X-Accel-Buffering", "no") // Nginx would otherwise hold updates back
	send := func(format string, args ...any) error {
		// A phone that stopped listening must not hold anything up.
		if err := rc.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, format, args...); err != nil {
			return err
		}
		return rc.Flush()
	}
	// After a restart, phones come back spread over three seconds, not together.
	if send("retry: %d\n\n", 300+mrand.IntN(2700)) != nil {
		return
	}
	if role == live.Phone {
		you, err := a.you(r, e, who)
		if err != nil || send("event: you\ndata: %s\n\n", you) != nil {
			return
		}
	}
	tick := time.NewTicker(beat)
	defer tick.Stop()
	for {
		var err error
		select {
		case <-sub.C:
			err = send("event: state\ndata: %s\n\n", e.State(role))
		case <-tick.C:
			err = send("event: beat\ndata: 1\n\n")
		case <-r.Context().Done():
			return
		case <-a.stopping:
			return
		}
		if err != nil {
			return
		}
	}
}

// you is this phone's own saved answer to the current question.
func (a *app) you(r *http.Request, e *live.Event, who []byte) (string, error) {
	poll := e.Current()
	option, seq, err := a.st.Choice(r.Context(), poll, who)
	return fmt.Sprintf(`{"poll":%d,"option":%d,"seq":%d}`, poll, option, seq), err
}

// participant returns the random code this phone uses in one event. Each event
// gets its own, so answers cannot be linked from one event to another.
func (a *app) participant(w http.ResponseWriter, r *http.Request, e *live.Event) []byte {
	name := "p" + strconv.FormatInt(e.ID(), 10)
	token := ""
	if c, err := r.Cookie(name); err == nil && len(c.Value) == 26 {
		token = c.Value
	} else {
		token = rand.Text()
		http.SetCookie(w, a.cookie(name, token, 7*24*time.Hour))
	}
	return hash(token)
}

func (a *app) cookie(name, value string, keep time.Duration) *http.Cookie {
	return &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: int(keep.Seconds()), HttpOnly: true, Secure: !a.cfg.Dev, SameSite: http.SameSiteLaxMode}
}

func hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:16]
}

func (a *app) phone(next func(http.ResponseWriter, *http.Request, *live.Event, []byte)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		e, err := a.live.ByCode(r.Context(), r.PathValue("code"))
		if err != nil {
			fail(w, err)
			return
		}
		next(w, r, e, a.participant(w, r, e))
	}
}

func (a *app) phoneLive(w http.ResponseWriter, r *http.Request, e *live.Event, who []byte) {
	a.stream(w, r, e, live.Phone, who)
}

// phoneState is the backup for networks that block the live channel.
func (a *app) phoneState(w http.ResponseWriter, r *http.Request, e *live.Event, who []byte) {
	you, err := a.you(r, e, who)
	if err != nil {
		fail(w, err)
		return
	}
	e.Seen(string(who))
	reply(w, fmt.Sprintf(`{"state":%s,"you":%s}`, e.State(live.Phone), you))
}

func (a *app) vote(w http.ResponseWriter, r *http.Request, e *live.Event, who []byte) {
	v := store.Vote{Who: who}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	form := !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json")
	if form {
		// Sent by the plain page, before its code has loaded.
		v.Poll, _ = strconv.ParseInt(r.FormValue("poll"), 10, 64)
		v.Option, _ = strconv.ParseInt(r.FormValue("option"), 10, 64)
		v.Seq = time.Now().UnixMilli()
	} else {
		var in struct{ Poll, Option, Seq int64 }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, "unreadable answer", http.StatusBadRequest)
			return
		}
		v.Poll, v.Option, v.Seq = in.Poll, in.Option, in.Seq
	}
	saved, err := e.Vote(r.Context(), v)
	if err != nil {
		fail(w, err)
		return
	}
	if form {
		http.Redirect(w, r, "/"+e.Code(), http.StatusSeeOther)
		return
	}
	reply(w, fmt.Sprintf(`{"poll":%d,"option":%d,"seq":%d,"open":%t}`, v.Poll, saved.Option, saved.Seq, saved.Open))
}

func reply(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	io.WriteString(w, body)
}

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		http.Error(w, "not found", http.StatusNotFound)
	case errors.Is(err, live.ErrNotNow):
		http.Error(w, "not possible right now", http.StatusConflict)
	default:
		slog.Error("Request failed", "error", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
	}
}
