package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"thunderpoll/internal/store"
)

func (a *app) privacyPage(w http.ResponseWriter, r *http.Request) {
	p, err := a.st.Privacy(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	boot, err := json.Marshal(p)
	if err != nil {
		fail(w, err)
		return
	}
	a.serve(w, r, http.StatusOK, "privacy", a.language(r), "", string(boot))
}

// setPrivacy saves who runs this site. Only the admin may.
func (a *app) setPrivacy(w http.ResponseWriter, r *http.Request, user store.User) {
	if !user.Admin {
		fail(w, store.ErrNotFound)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	p := store.Privacy{
		Name:       strings.TrimSpace(r.FormValue("name")),
		Contact:    strings.TrimSpace(r.FormValue("contact")),
		Cloudflare: r.FormValue("cloudflare") == "true",
	}
	for _, s := range []string{p.Name, p.Contact} {
		if !utf8.ValidString(s) || utf8.RuneCountInString(s) > 100 || strings.ContainsFunc(s, unicode.IsControl) {
			refuse(w, http.StatusBadRequest, "badPrivacy")
			return
		}
	}
	if err := a.st.SetPrivacy(r.Context(), p); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
