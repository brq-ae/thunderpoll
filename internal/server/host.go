package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"rsc.io/qr"

	"thunderpoll/internal/live"
	"thunderpoll/internal/store"
)

// NewHostCode makes the code printed in the log at every start. It stands in
// for host accounts until those exist.
func NewHostCode() string {
	t := rand.Text()
	return t[:4] + "-" + t[4:8] + "-" + t[8:12]
}

func (a *app) signedIn(r *http.Request) (bool, error) {
	c, err := r.Cookie("host")
	if err != nil {
		return false, nil
	}
	return a.st.HostSession(r.Context(), hash(c.Value))
}

func (a *app) enter(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	given := strings.ToUpper(strings.Join(strings.Fields(strings.ReplaceAll(r.FormValue("code"), "-", "")), ""))
	if subtle.ConstantTimeCompare([]byte(given), []byte(strings.ReplaceAll(a.hostCode, "-", ""))) != 1 {
		http.Error(w, "wrong code", http.StatusForbidden)
		return
	}
	const keep = 30 * 24 * time.Hour
	token := rand.Text()
	if err := a.st.AddHostSession(r.Context(), hash(token), time.Now().Add(keep)); err != nil {
		fail(w, err)
		return
	}
	http.SetCookie(w, a.cookie("host", token, keep))
	w.WriteHeader(http.StatusNoContent)
}

// host wraps everything only a signed-in host may reach.
func (a *app) host(next func(http.ResponseWriter, *http.Request, *live.Event)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ok, err := a.signedIn(r)
		if err != nil {
			fail(w, err)
			return
		}
		if !ok {
			http.Error(w, "sign in first", http.StatusUnauthorized)
			return
		}
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		e, err := a.live.Get(r.Context(), id)
		if err != nil {
			fail(w, err)
			return
		}
		next(w, r, e)
	}
}

func (a *app) hostLive(w http.ResponseWriter, r *http.Request, e *live.Event) {
	a.stream(w, r, e, live.Host, nil)
}

func (a *app) screenLive(w http.ResponseWriter, r *http.Request, e *live.Event) {
	a.stream(w, r, e, live.Screen, nil)
}

func (a *app) hostState(w http.ResponseWriter, r *http.Request, e *live.Event) {
	reply(w, `{"state":`+e.State(live.Host)+`}`)
}

func (a *app) screenState(w http.ResponseWriter, r *http.Request, e *live.Event) {
	reply(w, `{"state":`+e.State(live.Screen)+`}`)
}

type order struct {
	Do       string
	Poll     int64
	Question string
	Options  []string
	Live     bool
}

func (a *app) act(w http.ResponseWriter, r *http.Request, e *live.Event) {
	var o order
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&o); err != nil {
		http.Error(w, "unreadable request", http.StatusBadRequest)
		return
	}
	// Once the host has pressed, finish the job even if their connection drops.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Second)
	defer cancel()
	var err error
	switch o.Do {
	case "start":
		err = e.Start(ctx, o.Poll)
	case "show":
		err = e.Show(ctx, o.Poll)
	case "hide":
		err = e.Hide(ctx, o.Poll)
	case "undo":
		err = e.UndoStart(ctx, o.Poll)
	case "add":
		p, ok := o.newPoll()
		if !ok {
			http.Error(w, "a question needs 2 to 6 different answers", http.StatusBadRequest)
			return
		}
		err = e.AddPoll(ctx, p)
	case "fresh":
		if _, err = a.sampleEvent(ctx, a.language(r)); err == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, `{"state":`+e.State(live.Host)+`}`)
}

func (o order) newPoll() (store.Poll, bool) {
	p := store.Poll{Question: strings.TrimSpace(o.Question), Live: o.Live}
	used := map[string]bool{}
	for _, label := range o.Options {
		label = strings.TrimSpace(label)
		if label == "" {
			continue
		}
		if used[label] || utf8.RuneCountInString(label) > 100 {
			return p, false
		}
		used[label] = true
		p.Options = append(p.Options, store.Option{Label: label})
	}
	n := utf8.RuneCountInString(p.Question)
	return p, n > 0 && n <= 200 && len(p.Options) >= 2 && len(p.Options) <= live.MaxOptions
}

func (a *app) latest(ctx context.Context, lang string) (*live.Event, error) {
	id, err := a.st.LatestEvent(ctx)
	if errors.Is(err, store.ErrNotFound) {
		id, err = a.sampleEvent(ctx, lang)
	}
	if err != nil {
		return nil, err
	}
	return a.live.Get(ctx, id)
}

func (a *app) sampleEvent(ctx context.Context, lang string) (int64, error) {
	ask := func(q string, options ...string) store.Poll {
		p := store.Poll{Question: q}
		for _, o := range options {
			p.Options = append(p.Options, store.Option{Label: o})
		}
		return p
	}
	if lang == "ar" {
		second := ask("ما أفضل وقت للاجتماعات؟", "الصباح", "بعد الظهر", "لا اجتماعات من فضلك")
		second.Live = true
		return a.st.CreateEvent(ctx, "فعالية تجريبية", "ar", []store.Poll{
			ask("هل ننتقل إلى أسبوع عمل من أربعة أيام؟", "نعم، للجميع", "نعم، كتجربة أولاً", "لا، نبقى على خمسة أيام"),
			second,
			ask("كيف كانت هذه التجربة؟", "ممتازة", "جيدة", "تحتاج إلى تحسين"),
		})
	}
	second := ask("When do meetings work best?", "Morning", "Afternoon", "No meetings, please")
	second.Live = true
	return a.st.CreateEvent(ctx, "Trial event", "en", []store.Poll{
		ask("Should we move to a 4-day week?", "Yes, for everyone", "Yes, as a trial first", "No, keep five days"),
		second,
		ask("How did this trial feel?", "Excellent", "Good", "Needs work"),
	})
}

func (a *app) qrCode(w http.ResponseWriter, r *http.Request, e *live.Event) {
	c, err := qr.Encode(a.cfg.URL()+"/"+e.Code(), qr.M)
	if err != nil {
		fail(w, err)
		return
	}
	const quiet = 4 // the blank border scanners need
	var path strings.Builder
	for y := range c.Size {
		for x := range c.Size {
			if c.Black(x, y) {
				fmt.Fprintf(&path, "M%d %dh1v1h-1z", x+quiet, y+quiet)
			}
		}
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-store")
	side := c.Size + 2*quiet
	fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" shape-rendering="crispEdges"><rect width="100%%" height="100%%" fill="#fff"/><path fill="#1A102E" d="%s"/></svg>`, side*10, side*10, side, side, path.String())
}
