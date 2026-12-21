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
			state := ""
			if role == live.Phone {
				state = e.PhoneState(string(who))
			} else {
				state = e.State(role)
			}
			err = send("event: state\ndata: %s\n\n", state)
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
	got, err := a.st.Choice(r.Context(), poll, who)
	return fmt.Sprintf(`{"poll":%d,"option":%d,"seq":%d,"text":%s}`, poll, got.Option, got.Seq, quoted(got.Text)), err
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
		e, old, err := a.live.ByCode(r.Context(), r.PathValue("code"))
		if err != nil {
			fail(w, err)
			return
		}
		if !a.mayJoin(r, e, old) {
			refuse(w, http.StatusForbidden, "joiningStopped")
			return
		}
		next(w, r, e, a.participant(w, r, e))
	}
}

// mayJoin says whether this phone may use the event: always once it is in,
// and for newcomers only while joining is open and with the current code.
func (a *app) mayJoin(r *http.Request, e *live.Event, old bool) bool {
	if c, err := r.Cookie("p" + strconv.FormatInt(e.ID(), 10)); err == nil && len(c.Value) == 26 {
		return true
	}
	return !old && e.Joining()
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
	reply(w, fmt.Sprintf(`{"state":%s,"you":%s}`, e.PhoneState(string(who)), you))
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
		var in struct {
			Poll, Option, Seq int64
			Text              string
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, "unreadable answer", http.StatusBadRequest)
			return
		}
		v.Poll, v.Option, v.Seq = in.Poll, in.Option, in.Seq
		if in.Text != "" {
			var ok bool
			if v.Text, ok = words(in.Text, 200); !ok {
				http.Error(w, "unreadable answer", http.StatusBadRequest)
				return
			}
		}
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
	reply(w, fmt.Sprintf(`{"poll":%d,"option":%d,"seq":%d,"text":%s,"open":%t}`, v.Poll, saved.Option, saved.Seq, quoted(saved.Text), saved.Open))
}

// name gives a player the name they typed, or another random one.
func (a *app) name(w http.ResponseWriter, r *http.Request, e *live.Event, who []byte) {
	var in struct{ Name string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in); err != nil {
		refuse(w, http.StatusBadRequest, "badName")
		return
	}
	name := ""
	if in.Name != "" {
		var ok bool
		if name, ok = words(in.Name, 20); !ok {
			refuse(w, http.StatusBadRequest, "badName")
			return
		}
	}
	if err := e.Name(r.Context(), string(who), name); errors.Is(err, live.ErrTaken) {
		refuse(w, http.StatusConflict, "takenName")
	} else if errors.Is(err, live.ErrNotNow) {
		refuse(w, http.StatusConflict, "fixedName")
	} else if err != nil {
		fail(w, err)
	} else {
		reply(w, e.PhoneState(string(who)))
	}
}

func (a *app) more(w http.ResponseWriter, r *http.Request, e *live.Event, who []byte) {
	if err := e.More(r.Context(), string(who)); err != nil {
		fail(w, err)
		return
	}
	reply(w, e.PhoneState(string(who)))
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
	case errors.Is(err, live.ErrTooLong):
		http.Error(w, "unreadable answer", http.StatusBadRequest)
	default:
		slog.Error("Request failed", "error", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
	}
}

// ask takes a question from the audience.
func (a *app) ask(w http.ResponseWriter, r *http.Request, e *live.Event, who []byte) {
	var in struct{ Text, Name string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		refuse(w, http.StatusBadRequest, "noConnection")
		return
	}
	text, ok := words(in.Text, 160)
	name := ""
	if ok && strings.TrimSpace(in.Name) != "" {
		name, ok = words(in.Name, 30)
	}
	if !ok {
		refuse(w, http.StatusBadRequest, "badQuestion")
		return
	}
	waiting, err := e.Ask(r.Context(), who, text, name)
	switch {
	case errors.Is(err, live.ErrTooMany):
		refuse(w, http.StatusTooManyRequests, "tooManyQuestions")
	case errors.Is(err, live.ErrNotNow):
		refuse(w, http.StatusConflict, "questionsClosed")
	case err != nil:
		fail(w, err)
	default:
		reply(w, fmt.Sprintf(`{"waiting":%t}`, waiting))
	}
}

// like adds or takes back a like of a question.
func (a *app) like(w http.ResponseWriter, r *http.Request, e *live.Event, who []byte) {
	var in struct {
		Question int64
		Like     bool
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in); err != nil {
		http.Error(w, "unreadable", http.StatusBadRequest)
		return
	}
	if err := e.Like(r.Context(), who, in.Question, in.Like); err != nil {
		fail(w, err)
		return
	}
	b, _ := json.Marshal(e.Liked(string(who)))
	reply(w, fmt.Sprintf(`{"liked":%s}`, b))
}

// helper wraps what the helper link may reach. A cancelled link looks like no
// link at all.
func (a *app) helper(next func(http.ResponseWriter, *http.Request, *live.Event)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := r.PathValue("token")
		id, err := a.st.EventByHelper(r.Context(), token)
		var e *live.Event
		if err == nil {
			e, err = a.live.Get(r.Context(), id)
		}
		if err == nil && !e.Helps(token) {
			err = store.ErrNotFound
		}
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		next(w, r, e)
	}
}

func (a *app) helperPage(w http.ResponseWriter, r *http.Request) {
	a.helper(func(w http.ResponseWriter, r *http.Request, e *live.Event) {
		a.serve(w, r, http.StatusOK, "helper", e.Lang(), "", fmt.Sprintf(`{"token":%s,"state":%s}`, quoted(r.PathValue("token")), e.State(live.Helper)))
	})(w, r)
}

func (a *app) helperLive(w http.ResponseWriter, r *http.Request, e *live.Event) {
	a.stream(w, r, e, live.Helper, nil)
}

func (a *app) helperState(w http.ResponseWriter, r *http.Request, e *live.Event) {
	reply(w, `{"state":`+e.State(live.Helper)+`}`)
}

// helperAct approves, hides and suggests questions. Nothing else.
func (a *app) helperAct(w http.ResponseWriter, r *http.Request, e *live.Event) {
	o, ok := read(w, r)
	if !ok {
		return
	}
	if err := e.Moderate(r.Context(), o.Asked, o.Do, false); err != nil {
		fail(w, err)
		return
	}
	reply(w, `{"state":`+e.State(live.Helper)+`}`)
}
