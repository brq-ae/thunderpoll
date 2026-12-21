package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"thunderpoll/internal/account"
	"thunderpoll/internal/store"
)

const inviteLasts = 7 * 24 * time.Hour

// admin wraps what only the admin may do. Others are told it does not exist.
func (a *app) admin(next func(http.ResponseWriter, *http.Request) (link string, err error)) http.HandlerFunc {
	return a.user(func(w http.ResponseWriter, r *http.Request, user store.User) {
		if !user.Admin {
			fail(w, store.ErrNotFound)
			return
		}
		link, err := next(w, r)
		if err != nil {
			fail(w, err)
			return
		}
		list, err := a.hosts(r.Context(), link)
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, list)
	})
}

// hosts is what the admin's page shows. It never mentions anyone's events.
func (a *app) hosts(ctx context.Context, link string) (string, error) {
	people, err := a.st.People(ctx)
	if err != nil {
		return "", err
	}
	invites, err := a.st.Invites(ctx)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(struct {
		People  []store.Person `json:"people"`
		Invites []store.Invite `json:"invites"`
		Link    string         `json:"link,omitempty"`
	}{people, invites, link})
	return string(b), err
}

func (a *app) listHosts(http.ResponseWriter, *http.Request) (string, error) { return "", nil }

func (a *app) invite(w http.ResponseWriter, r *http.Request) (string, error) {
	code := rand.Text()
	// The part after # stays in the browser, so it never reaches a proxy's log.
	return a.cfg.URL() + "/host#invite-" + code, a.st.AddInvite(r.Context(), hash(code), time.Now().Add(inviteLasts))
}

func (a *app) cancelInvite(w http.ResponseWriter, r *http.Request) (string, error) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return "", a.st.CancelInvite(r.Context(), id)
}

func (a *app) removeHost(w http.ResponseWriter, r *http.Request) (string, error) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Second)
	defer cancel()
	return "", a.live.RemoveHost(ctx, id)
}

// invited lets the page say at once that a link no longer works, before
// someone has chosen a name and password.
func (a *app) invited(w http.ResponseWriter, r *http.Request) {
	if a.goodInvite(w, r) {
		w.WriteHeader(http.StatusNoContent)
	}
}

func (a *app) goodInvite(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	good, err := a.st.GoodInvite(r.Context(), hash(r.FormValue("code")))
	if err != nil {
		fail(w, err)
	} else if !good {
		refuse(w, http.StatusForbidden, "badInvite")
	}
	return good && err == nil
}

func (a *app) join(w http.ResponseWriter, r *http.Request) {
	if !a.goodInvite(w, r) {
		return
	}
	username, password, ok := newAccount(w, r)
	if !ok {
		return
	}
	id, err := a.st.CreateHost(r.Context(), hash(r.FormValue("code")), username, account.Login(username), account.Hash(password))
	switch {
	case errors.Is(err, store.ErrNotFound):
		refuse(w, http.StatusForbidden, "badInvite")
	case errors.Is(err, store.ErrNameTaken):
		refuse(w, http.StatusConflict, "nameTaken")
	case err != nil:
		fail(w, err)
	default:
		a.begin(w, r, id)
	}
}

// newAccount reads the chosen name and password, or says what is wrong.
func newAccount(w http.ResponseWriter, r *http.Request) (username, password string, ok bool) {
	username, password = strings.TrimSpace(r.FormValue("username")), r.FormValue("password")
	switch {
	case !account.GoodUsername(username):
		refuse(w, http.StatusBadRequest, "badUsername")
	case !account.GoodPassword(password, username):
		refuse(w, http.StatusBadRequest, "badPassword")
	default:
		return username, password, true
	}
	return "", "", false
}

// resetLink makes a new-password link for a host. It works once.
func (a *app) resetLink(w http.ResponseWriter, r *http.Request) (string, error) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	code := rand.Text()
	if err := a.st.AddReset(r.Context(), hash(code), id, time.Now().Add(inviteLasts)); err != nil {
		return "", err
	}
	return a.cfg.URL() + "/host#reset-" + code, nil
}

// resetting says at once whether a new-password link still works, and whose
// it is.
func (a *app) resetting(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	user, err := a.st.ResetUser(r.Context(), hash(r.FormValue("code")))
	if errors.Is(err, store.ErrNotFound) {
		refuse(w, http.StatusForbidden, "badReset")
		return
	} else if err != nil {
		fail(w, err)
		return
	}
	reply(w, `{"username":`+quoted(user.Username)+`}`)
}

// reset uses a new-password link and signs the host in.
func (a *app) reset(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	token := hash(r.FormValue("code"))
	user, err := a.st.ResetUser(r.Context(), token)
	if errors.Is(err, store.ErrNotFound) {
		refuse(w, http.StatusForbidden, "badReset")
		return
	} else if err != nil {
		fail(w, err)
		return
	}
	password := r.FormValue("password")
	if !account.GoodPassword(password, user.Username) {
		refuse(w, http.StatusBadRequest, "badPassword")
		return
	}
	if err := a.st.UseReset(r.Context(), token, user.ID, account.Hash(password)); errors.Is(err, store.ErrNotFound) {
		refuse(w, http.StatusForbidden, "badReset")
		return
	} else if err != nil {
		fail(w, err)
		return
	}
	a.begin(w, r, user.ID)
}
