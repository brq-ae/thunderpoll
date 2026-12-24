package server

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"rsc.io/qr"

	"thunderpoll/internal/live"
	"thunderpoll/internal/store"
)

// host wraps everything only the owner of an event may reach.
func (a *app) host(next func(http.ResponseWriter, *http.Request, *live.Event)) http.HandlerFunc {
	return a.user(func(w http.ResponseWriter, r *http.Request, user store.User) {
		e, err := a.owned(r, user)
		if err != nil {
			fail(w, err)
			return
		}
		next(w, r, e)
	})
}

// owned finds the event in the address. Someone else's looks like none at all.
func (a *app) owned(r *http.Request, user store.User) (*live.Event, error) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	e, err := a.live.Get(r.Context(), id)
	if err == nil && e.Owner() != user.ID {
		return nil, store.ErrNotFound
	}
	return e, err
}

// user wraps everything that needs a signed-in host.
func (a *app) user(next func(http.ResponseWriter, *http.Request, store.User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := a.signedIn(r)
		if errors.Is(err, store.ErrNotFound) {
			refuse(w, http.StatusUnauthorized, "signInFirst")
			return
		} else if err != nil {
			fail(w, err)
			return
		}
		next(w, r, user)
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
	Title    string
	Lang     string
	At       *int
	// For a quiz:
	Kind    string
	Correct *int // which of the options is right
	Seconds int
	Strict  bool
	Option  int64
	Text    string
	Player  int64
	// For a scale:
	Points    int
	Low, High string
	// For a word cloud or open text:
	Hidden bool
	// For audience questions:
	Asked int64
	Mode  string
	// For setting many timers at once; a missing strict keeps each one's own.
	Polls     []int64
	StrictSet *bool `json:"strictSet"`
	// For Undo: an edit only applies to this version of the question, and a
	// deleted question comes back from the bin.
	Expect string
	Bin    int64
}

// read decodes a request from the host's pages, or answers it with an error.
func read(w http.ResponseWriter, r *http.Request) (o order, ok bool) {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&o); err != nil {
		refuse(w, http.StatusBadRequest, "noConnection")
		return o, false
	}
	return o, true
}

func (a *app) act(w http.ResponseWriter, r *http.Request, e *live.Event) {
	o, ok := read(w, r)
	if !ok {
		return
	}
	// Once the host has pressed, finish the job even if their connection drops.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Second)
	defer cancel()
	place := -1
	if o.At != nil {
		place = *o.At
	}
	var err error
	var id int64 // a question added, restored or deleted, for Undo
	switch o.Do {
	case "open":
		err = e.OpenUp(ctx)
	case "end":
		err = e.End(ctx)
	case "reopen":
		err = e.Reopen(ctx)
	case "start":
		err = e.Start(ctx, o.Poll)
	case "hide":
		err = e.Hide(ctx, o.Poll)
	case "undo":
		err = e.UndoStart(ctx, o.Poll)
	case "go":
		err = e.Go(ctx, o.Poll)
	case "correct":
		err = e.Correct(ctx, o.Poll, o.Option)
	case "accept":
		text, good := words(o.Text, 100)
		if !good {
			refuse(w, http.StatusBadRequest, "addProblem")
			return
		}
		err = e.Accept(ctx, o.Poll, text)
	case "quick":
		err = e.Quick(ctx, o.Kind)
	case "joining":
		err = e.SetJoining(ctx, o.Mode == "open")
	case "newCode":
		err = e.NewCode(ctx, o.Mode == "clear")
	case "qa":
		err = e.SetQA(ctx, o.Mode)
	case "approve", "hideQuestion", "show", "unshow":
		if o.Do == "show" && o.Asked == 0 {
			err = e.Show(ctx, o.Poll)
			break
		}
		action := map[string]string{"hideQuestion": "hide", "show": "show"}[o.Do]
		err = e.Moderate(ctx, o.Asked, cmp.Or(action, o.Do), true)
	case "helper":
		err = e.SetHelper(ctx, rand.Text())
	case "noHelper":
		err = e.SetHelper(ctx, "")
	case "hideWord":
		err = e.HideWord(ctx, o.Poll, o.Text, o.Hidden)
	case "cancel":
		err = e.Cancel(ctx, o.Poll)
	case "replace":
		err = e.Rename(ctx, o.Player)
	case "rename":
		title := clean(o.Title)
		if n := utf8.RuneCountInString(title); n == 0 || n > 100 || o.Lang != "en" && o.Lang != "ar" {
			refuse(w, http.StatusBadRequest, "badTitle")
			return
		}
		err = e.Change(ctx, func() error { return a.st.Rename(ctx, e.ID(), title, o.Lang) })
	case "add", "edit":
		p, ok := o.poll()
		if !ok {
			refuse(w, http.StatusBadRequest, "addProblem")
			return
		}
		if o.Do == "edit" {
			err = e.ChangePoll(ctx, p.ID, o.Expect, func() error { return a.st.SavePoll(ctx, e.ID(), p) })
			break
		}
		err = e.Change(ctx, func() error {
			id, err = a.st.AddPoll(ctx, e.ID(), p, place)
			return err
		})
	case "timers":
		if o.Seconds != 0 && (o.Seconds < 5 || o.Seconds > 300) {
			refuse(w, http.StatusBadRequest, "addProblem")
			return
		}
		err = e.Change(ctx, func() error { return a.st.SetTimers(ctx, e.ID(), o.Polls, o.Seconds, o.StrictSet) })
	case "moreTime":
		// The new total, not an amount to add, so a second press changes nothing.
		if o.Seconds < 5 || o.Seconds > 600 {
			refuse(w, http.StatusBadRequest, "addProblem")
			return
		}
		err = e.Change(ctx, func() error { return a.st.MoreTime(ctx, e.ID(), o.Poll, o.Seconds) })
	case "remove":
		err = e.ChangePoll(ctx, o.Poll, o.Expect, func() error {
			id, err = a.st.DeletePoll(ctx, e.ID(), o.Poll)
			return err
		})
	case "restore":
		err = e.Change(ctx, func() error {
			id, err = a.st.RestorePoll(ctx, e.ID(), o.Bin)
			return err
		})
	case "place":
		err = e.Change(ctx, func() error { return a.st.PlacePoll(ctx, e.ID(), o.Poll, place) })
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, `{"state":`+e.State(live.Host)+`,"id":`+strconv.FormatInt(id, 10)+`}`)
}

// poll reads a question as far as it is written. Unfinished ones are kept, so
// nothing is lost while typing, but they cannot be started.
func (o order) poll() (store.Poll, bool) {
	p := store.Poll{ID: o.Poll, Question: clean(o.Question), Kind: o.Kind, Seconds: o.Seconds, Strict: o.Strict}
	switch o.Kind {
	case "", store.KindChoice:
		p.Live = o.Live
	case store.KindQuiz, store.KindTyped:
	case store.KindBoard, store.KindPodium, store.KindCloud, store.KindText:
		o.Options = nil
	case store.KindScale:
		p.Live = o.Live
		if o.Points < 2 || o.Points > store.MaxPoints {
			o.Points = 5
		}
		o.Options = nil
		for i := range o.Points {
			o.Options = append(o.Options, strconv.Itoa(i+1))
		}
		for _, end := range []*string{&o.Low, &o.High} {
			if strings.TrimSpace(*end) == "" {
				*end = ""
			} else if text, ok := words(*end, 40); ok {
				*end = text
			} else {
				return p, false
			}
		}
		p.Low, p.High = o.Low, o.High
	default:
		return p, false
	}
	if p.Seconds < 5 || p.Seconds > 300 {
		p.Seconds = 30
	}
	for i, label := range o.Options {
		if label = clean(label); label != "" {
			right := o.Kind == store.KindTyped || o.Kind == store.KindQuiz && o.Correct != nil && *o.Correct == i
			p.Options = append(p.Options, store.Option{Label: label, Correct: right})
			if utf8.RuneCountInString(label) > 100 {
				return p, false
			}
		}
	}
	return p, utf8.RuneCountInString(p.Question) <= 200 && (len(p.Options) <= store.MaxOptions || p.Kind == store.KindScale)
}

// invisible removes zero-width characters from names, so two names that look
// the same are the same. Characters that turn text around are refused by words.
var invisible = strings.NewReplacer("\u200b", "", "\u200c", "", "\u200d", "", "\u2060", "", "\ufeff", "")

// clean removes what nobody should see in a host's text: control and
// direction characters. Joiners stay, as Arabic and emoji need them.
func clean(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\u200c' || r == '\u200d' {
			return r
		}
		if unicode.Is(unicode.C, r) && r != '\n' {
			return -1
		}
		return r
	}, s))
}

// words cleans up something a person typed, or says it is empty, too long or
// not plain text.
func words(s string, most int) (string, bool) {
	s = strings.Join(strings.Fields(s), " ")
	return s, s != "" && utf8.ValidString(s) && utf8.RuneCountInString(s) <= most && !strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.C, r) && r != '\u200c' && r != '\u200d' })
}

func (a *app) cards(ctx context.Context, user store.User) (string, error) {
	list, err := a.st.Events(ctx, user.ID)
	if err != nil {
		return "", err
	}
	for i, c := range list {
		if c.State != store.Live {
			continue
		}
		list[i].People = 0
		if e := a.live.Find(c.ID); e != nil {
			list[i].People = e.People()
		}
	}
	b, err := json.Marshal(list)
	return string(b), err
}

func (a *app) listEvents(w http.ResponseWriter, r *http.Request, user store.User) {
	list, err := a.cards(r.Context(), user)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, list)
}

// untitled names a new event until the host names it.
var untitled = map[string]string{"en": "New event", "ar": "فعالية جديدة"}

func (a *app) newEvent(w http.ResponseWriter, r *http.Request, user store.User) {
	o, ok := read(w, r)
	if !ok {
		return
	}
	lang := a.language(r)
	title, polls := untitled[lang], []store.Poll(nil)
	if o.Do == "sample" {
		title, polls = sample(lang)
	}
	id, err := a.st.CreateEvent(r.Context(), user.ID, title, lang, polls)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, fmt.Sprintf(`{"id":%d}`, id))
}

func (a *app) copyEvent(w http.ResponseWriter, r *http.Request, e *live.Event) {
	data, err := a.st.LoadEvent(r.Context(), e.ID())
	if err != nil {
		fail(w, err)
		return
	}
	title := []rune(data.Title)
	mark := map[string]string{"en": " (copy)", "ar": " (نسخة)"}[data.Lang]
	title = title[:min(len(title), 100-utf8.RuneCountInString(mark))]
	id, err := a.st.CopyEvent(r.Context(), e.ID(), string(title)+mark)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, fmt.Sprintf(`{"id":%d}`, id))
}

func (a *app) rehearse(w http.ResponseWriter, r *http.Request, e *live.Event) {
	id, err := a.live.Rehearse(r.Context(), e.ID())
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, fmt.Sprintf(`{"id":%d}`, id))
}

func (a *app) deleteEvent(w http.ResponseWriter, r *http.Request, e *live.Event) {
	if err := a.live.Delete(r.Context(), e.ID()); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// rehearsal names the rehearsal of an event running now, or 0, so a second
// device can join the host's rehearsal instead of starting another.
func (a *app) rehearsal(w http.ResponseWriter, r *http.Request, e *live.Event) {
	ids, err := a.st.Rehearsals(r.Context(), e.ID())
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, fmt.Sprintf(`{"id":%d}`, slices.Max(append(ids, 0))))
}

// tidyEvent is sent when the host leaves an event: one left empty is removed.
func (a *app) tidyEvent(w http.ResponseWriter, r *http.Request, e *live.Event) {
	if err := a.live.Discard(r.Context(), e.ID(), []string{untitled["en"], untitled["ar"]}); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *app) restoreEvent(w http.ResponseWriter, r *http.Request, user store.User) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := a.st.RestoreEvent(r.Context(), id, user.ID); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *app) eventResults(w http.ResponseWriter, r *http.Request, e *live.Event) {
	list, err := e.Results(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	b, err := json.Marshal(list)
	if err != nil {
		fail(w, err)
		return
	}
	reply(w, string(b))
}

// sample is a ready-made event for trying things out.
func sample(lang string) (string, []store.Poll) {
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
		return "فعالية تجريبية", []store.Poll{
			ask("هل ننتقل إلى أسبوع عمل من أربعة أيام؟", "نعم، للجميع", "نعم، كتجربة أولاً", "لا، نبقى على خمسة أيام"),
			second,
			ask("كيف كانت هذه التجربة؟", "ممتازة", "جيدة", "تحتاج إلى تحسين"),
		}
	}
	second := ask("When do meetings work best?", "Morning", "Afternoon", "No meetings, please")
	second.Live = true
	return "Sample event", []store.Poll{
		ask("Should we move to a 4-day week?", "Yes, for everyone", "Yes, as a trial first", "No, keep five days"),
		second,
		ask("How did this trial feel?", "Excellent", "Good", "Needs work"),
	}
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
