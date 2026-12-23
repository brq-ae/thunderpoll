package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"

	"thunderpoll/internal/live"
	"thunderpoll/internal/store"
)

// firstQuestion lets people answer before the page's code has loaded. It uses
// the same classes as Phone.svelte, so nothing jumps when that takes over.
var firstQuestion = template.Must(template.New("").Parse(
	`<main class="phone">{{with .Mark}}<p class="mark">{{.}}</p>{{end}}<p class="event" dir="auto">{{.Title}}</p><h1 dir="auto">{{.Poll.Question}}</h1>` +
		`<form class="options" method="post" action="/p/{{.Code}}/vote"><input type="hidden" name="poll" value="{{.Poll.ID}}">` +
		`{{range $i, $o := .Poll.Options}}<button class="option c{{$i}}" name="option" value="{{$o.ID}}" aria-pressed="{{eq $o.ID $.Choice}}">` +
		`<b aria-hidden="true">{{$o.Letter}}</b><span dir="auto">{{$o.Label}}</span></button>{{end}}</form></main>`))

const bootMark = "<!--boot-->"

// serve sends a page in the visitor's language with its first data inside.
// boot must be JSON from encoding/json, which keeps "<" out of the page.
func (a *app) serve(w http.ResponseWriter, r *http.Request, status int, name, lang, first, boot string) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Add("Vary", "Accept-Language")
	h.Add("Vary", "Cookie")
	if l := r.URL.Query().Get("lang"); r.Method == http.MethodGet && (l == "en" || l == "ar") {
		http.SetCookie(w, a.cookie("lang", l, 365*24*time.Hour))
		http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
		return
	}
	page := a.pages[name]
	if lang == "ar" {
		page = bytes.Replace(page, []byte(htmlTag), []byte(`<html lang="ar" dir="rtl">`), 1)
	}
	body := `<div id="first">` + first + `</div><script type="application/json" id="boot">` + boot + `</script>`
	page = bytes.Replace(page, []byte(bootMark), []byte(body), 1)
	pack("text/html; charset=utf-8", page).send(w, r, status)
}

func (a *app) homePage(w http.ResponseWriter, r *http.Request) {
	if code := strings.TrimSpace(r.URL.Query().Get("code")); code != "" {
		if !joinCode(code) {
			a.serve(w, r, http.StatusNotFound, "home", a.language(r), "", `{"missing":true}`)
			return
		}
		http.Redirect(w, r, "/"+code, http.StatusSeeOther)
		return
	}
	a.serve(w, r, http.StatusOK, "home", a.language(r), "", `{}`)
}

// quoted writes a string as JSON that is safe inside a page.
func quoted(s string) string {
	b, _ := json.Marshal(s) // a string always works
	return string(b)
}

func joinCode(s string) bool {
	return len(s) == 6 && strings.Trim(s, "0123456789") == ""
}

func (a *app) phonePage(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	visitor := a.visitor(r)
	if a.badCodes.spent(visitor, time.Now()) {
		w.Header().Set("Retry-After", "60")
		a.serve(w, r, http.StatusTooManyRequests, "home", a.language(r), "", `{"busy":true}`)
		return
	}
	e, old, err := a.live.ByCode(r.Context(), code)
	if errors.Is(err, store.ErrNotFound) {
		a.badCodes.allow(visitor, time.Now())
	}
	if err == nil && !a.mayJoin(r, e, old) {
		a.serve(w, r, http.StatusForbidden, "home", a.language(r), "", `{"stopped":true}`)
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		a.serve(w, r, http.StatusNotFound, "home", a.language(r), "", fmt.Sprintf(`{"missing":%t}`, joinCode(code)))
		return
	} else if err != nil {
		fail(w, err)
		return
	}
	who := a.participant(w, r, e)
	if who == nil {
		w.Header().Set("Retry-After", "5")
		a.serve(w, r, http.StatusTooManyRequests, "home", a.language(r), "", `{"busy":true}`)
		return
	}
	you, err := a.you(r, e, who)
	if err != nil {
		fail(w, err)
		return
	}
	var first bytes.Buffer
	if s, open := e.Open(); open && len(s.Poll.Options) > 0 {
		got, err := a.st.Choice(r.Context(), s.Poll.ID, who)
		if err != nil {
			fail(w, err)
			return
		}
		s.Code = code
		mark := ""
		if s.Rehearsal {
			mark = map[string]string{"en": "Rehearsal", "ar": "تجربة"}[a.language(r)]
		}
		if err := firstQuestion.Execute(&first, struct {
			live.State
			Choice int64
			Mark   string
		}{s, got.Option, mark}); err != nil {
			fail(w, err)
			return
		}
	}
	boot := fmt.Sprintf(`{"code":%q,"state":%s,"you":%s}`, e.Code(), e.PhoneState(string(who)), you)
	a.serve(w, r, http.StatusOK, "phone", a.language(r), first.String(), boot)
}

// hostPage is the list of events, or the way in.
func (a *app) hostPage(w http.ResponseWriter, r *http.Request) {
	user, err := a.signedIn(r)
	if errors.Is(err, store.ErrNotFound) {
		done, err := a.st.HasUsers(r.Context())
		if err != nil {
			fail(w, err)
			return
		}
		a.serve(w, r, http.StatusOK, "host", a.language(r), "", fmt.Sprintf(`{"setup":%t}`, !done))
		return
	} else if err != nil {
		fail(w, err)
		return
	}
	list, err := a.cards(r.Context(), user)
	if err != nil {
		fail(w, err)
		return
	}
	hosts, privacy := "null", []byte("null")
	if user.Admin {
		if hosts, err = a.hosts(r.Context(), ""); err != nil {
			fail(w, err)
			return
		}
		p, err := a.st.Privacy(r.Context())
		if err == nil {
			privacy, err = json.Marshal(p)
		}
		if err != nil {
			fail(w, err)
			return
		}
	}
	a.serve(w, r, http.StatusOK, "host", a.language(r), "", fmt.Sprintf(`{"username":%s,"events":%s,"hosts":%s,"privacy":%s}`, quoted(user.Username), list, hosts, privacy))
}

// eventPage is one event, for its owner: to prepare it, run it or look back.
func (a *app) eventPage(w http.ResponseWriter, r *http.Request) { a.ownPage(w, r, "event", live.Host) }

func (a *app) screenPage(w http.ResponseWriter, r *http.Request) {
	a.ownPage(w, r, "screen", live.Screen)
}

func (a *app) ownPage(w http.ResponseWriter, r *http.Request, name string, role live.Role) {
	user, err := a.signedIn(r)
	var e *live.Event
	if err == nil {
		e, err = a.owned(r, user)
	}
	if errors.Is(err, store.ErrNotFound) {
		// Signed out, deleted, or not theirs: the list explains all three.
		http.Redirect(w, r, "/host", http.StatusSeeOther)
		return
	} else if err != nil {
		fail(w, err)
		return
	}
	lang := a.language(r)
	if name == "screen" {
		lang = e.Lang() // the room reads it, so it follows the event
	}
	a.serve(w, r, http.StatusOK, name, lang, "", fmt.Sprintf(`{"id":%d,"site":%s,"state":%s}`, e.ID(), quoted(a.cfg.URL()), e.State(role)))
}
