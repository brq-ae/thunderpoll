package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"thunderpoll/internal/account"
	"thunderpoll/internal/store"
)

const staySignedIn = 30 * 24 * time.Hour

// NewSetupCode makes the code that proves someone can read the server's log.
// It is needed once, for the first account.
func NewSetupCode() string {
	t := rand.Text()
	return t[:4] + "-" + t[4:8] + "-" + t[8:12]
}

// refuse answers with the name of the message the page should show.
func refuse(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write([]byte(message))
}

func sessionToken(r *http.Request) []byte {
	c, err := r.Cookie("host")
	if err != nil {
		return nil
	}
	return hash(c.Value)
}

// signedIn returns store.ErrNotFound if nobody is.
func (a *app) signedIn(r *http.Request) (store.User, error) {
	token := sessionToken(r)
	if token == nil {
		return store.User{}, store.ErrNotFound
	}
	return a.st.UserBySession(r.Context(), token)
}

func (a *app) begin(w http.ResponseWriter, r *http.Request, user int64) {
	token := rand.Text()
	if err := a.st.AddSession(r.Context(), hash(token), user, time.Now().Add(staySignedIn)); err != nil {
		fail(w, err)
		return
	}
	http.SetCookie(w, a.cookie("host", token, staySignedIn))
	http.SetCookie(w, a.cookie("device", a.deviceMark(user, rand.Text()), 365*24*time.Hour))
	w.WriteHeader(http.StatusNoContent)
}

func (a *app) signUp(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if done, err := a.st.HasUsers(r.Context()); err != nil {
		fail(w, err)
		return
	} else if done {
		refuse(w, http.StatusConflict, "setupDone")
		return
	}
	plain := func(s string) []byte {
		return []byte(strings.ToUpper(strings.Join(strings.Fields(strings.ReplaceAll(s, "-", " ")), "")))
	}
	username, password := strings.TrimSpace(r.FormValue("username")), r.FormValue("password")
	switch {
	case subtle.ConstantTimeCompare(plain(r.FormValue("code")), plain(a.setupCode)) != 1:
		refuse(w, http.StatusForbidden, "wrongCode")
		return
	case !account.GoodUsername(username):
		refuse(w, http.StatusBadRequest, "badUsername")
		return
	case !account.GoodPassword(password, username):
		refuse(w, http.StatusBadRequest, "badPassword")
		return
	}
	id, err := a.st.CreateFirstUser(r.Context(), username, account.Login(username), account.Hash(password))
	if errors.Is(err, store.ErrSetupDone) {
		refuse(w, http.StatusConflict, "setupDone")
		return
	} else if err != nil {
		fail(w, err)
		return
	}
	if err := a.live.Reload(r.Context()); err != nil {
		fail(w, err)
		return
	}
	a.begin(w, r, id)
}

func (a *app) enter(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	login := account.Login(r.FormValue("username"))
	user, err := a.st.UserByLogin(r.Context(), login)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		fail(w, err)
		return
	}
	// A device that signed in before is counted separately. Otherwise a stranger
	// guessing at someone's name could keep the real person waiting outside.
	name := string(hash(login)) + a.knownDevice(r, user.ID)
	if wait := a.tries.Begin(name, time.Now()); wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		refuse(w, http.StatusTooManyRequests, "tooManyTries")
		return
	}
	if !account.Check(r.FormValue("password"), user.Password) {
		refuse(w, http.StatusForbidden, "wrongSignIn")
		return
	}
	a.tries.Passed(name)
	a.begin(w, r, user.ID)
}

func (a *app) leave(w http.ResponseWriter, r *http.Request) {
	if token := sessionToken(r); token != nil {
		if err := a.st.EndSession(r.Context(), token); err != nil {
			fail(w, err)
			return
		}
	}
	http.SetCookie(w, a.cookie("host", "", -time.Second))
	w.WriteHeader(http.StatusNoContent)
}

func (a *app) changePassword(w http.ResponseWriter, r *http.Request) {
	user, err := a.signedIn(r)
	if errors.Is(err, store.ErrNotFound) {
		refuse(w, http.StatusUnauthorized, "signInFirst")
		return
	} else if err != nil {
		fail(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	name := "change" + strconv.FormatInt(user.ID, 10)
	if wait := a.tries.Begin(name, time.Now()); wait > 0 {
		refuse(w, http.StatusTooManyRequests, "tooManyTries")
		return
	}
	if !account.Check(r.FormValue("old"), user.Password) {
		refuse(w, http.StatusForbidden, "wrongPassword")
		return
	}
	a.tries.Passed(name)
	password := r.FormValue("password")
	if !account.GoodPassword(password, user.Username) {
		refuse(w, http.StatusBadRequest, "badPassword")
		return
	}
	if err := a.st.SetPassword(r.Context(), user.ID, account.Hash(password), sessionToken(r)); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deviceMark is a signed note saying this browser once signed in as user.
func (a *app) deviceMark(user int64, id string) string {
	m := hmac.New(sha256.New, []byte(a.deviceSecret))
	m.Write([]byte(strconv.FormatInt(user, 10) + "." + id))
	return id + "." + hex.EncodeToString(m.Sum(nil))
}

func (a *app) knownDevice(r *http.Request, user int64) string {
	c, err := r.Cookie("device")
	if err != nil || user == 0 {
		return ""
	}
	id, _, _ := strings.Cut(c.Value, ".")
	if !hmac.Equal([]byte(c.Value), []byte(a.deviceMark(user, id))) {
		return ""
	}
	return id
}

// ResetPassword gives someone a new random password, for the person who runs
// the server. It signs that account out everywhere.
func ResetPassword(ctx context.Context, st *store.Store, username string) (string, error) {
	user, err := st.UserByLogin(ctx, account.Login(username))
	if errors.Is(err, store.ErrNotFound) {
		return "", errors.New("there is no account with that username")
	} else if err != nil {
		return "", err
	}
	password := NewSetupCode()
	return password, st.SetPassword(ctx, user.ID, account.Hash(password), nil)
}
