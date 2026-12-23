package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"thunderpoll/internal/store"
)

const (
	forRight = 800
	forSpeed = 200
	// More time multiplies the limit of a strict question for one person.
	moreTime = 3
	// late allows for the way from a phone whose own clock just reached zero.
	late = time.Second
)

// points gives the full bonus in the first second. It shrinks to nothing when
// three quarters of the time have passed.
func points(took int64, seconds int) int {
	gone := (float64(took)/1000 - 1) / max(float64(seconds)*0.75-1, 1)
	return forRight + int(forSpeed*(1-min(max(gone, 0), 1))+0.5)
}

type player struct {
	store.Player
	total  int
	place  int
	points int // for the question on screen
	right  bool
}

// line is one row of a leaderboard. Only the host gets the id.
type line struct {
	ID    int64  `json:"id,omitempty"`
	Name  string `json:"name"`
	Score int    `json:"score"`
	Place int    `json:"place"`
}

// me is what one phone is told about its own part in the quiz.
type me struct {
	Name   string `json:"name"`
	Rename bool   `json:"rename,omitempty"`
	More   bool   `json:"more,omitempty"`
	Total  int    `json:"total"`
	Place  int    `json:"place,omitempty"`
	Points int    `json:"points"`
	Right  bool   `json:"right,omitempty"`
}

func (e *Event) hasQuiz() bool {
	return slices.ContainsFunc(e.data.Polls, store.Poll.Quiz)
}

func (e *Event) taken(name string) bool {
	for _, p := range e.players {
		if plain(p.Name) == plain(name) {
			return true
		}
	}
	return false
}

// player finds someone, or lets them in with a new name. The caller holds the
// lock. New people are saved with the next refresh, all together.
func (e *Event) player(who string) *player {
	p := e.players[who]
	if p == nil {
		p = &player{Player: store.Player{Who: []byte(who), Name: newName(e.data.Lang, e.taken)}}
		e.players[who] = p
		e.refreshSoon()
	}
	return p
}

func (e *Event) loadPlayers(ctx context.Context) error {
	list, err := e.st.Players(ctx, e.id)
	if err != nil {
		return err
	}
	e.players = make(map[string]*player, len(list))
	for _, p := range list {
		e.players[string(p.Who)] = &player{Player: p}
	}
	e.stale = true
	return nil
}

func (e *Event) savePlayers(ctx context.Context) error {
	var fresh []*player
	var rows []store.Player
	for _, p := range e.players {
		if p.ID == 0 {
			fresh = append(fresh, p)
			rows = append(rows, p.Player)
		}
	}
	if len(fresh) == 0 {
		return nil
	}
	ids, err := e.st.AddPlayers(ctx, e.id, rows)
	if err != nil {
		return err
	}
	for i, p := range fresh {
		p.ID = ids[i]
	}
	return nil
}

func (e *Event) grade(ctx context.Context, p *store.Poll) error {
	accepted := map[string]int64{}
	for _, o := range p.Options {
		accepted[plain(o.Label)] = o.ID
	}
	return e.st.Grade(ctx, p.ID, func(text string) int64 { return accepted[plain(text)] })
}

// score works out everyone's points again from the answers, so a corrected
// question is right for everybody. The caller holds the lock.
func (e *Event) score(ctx context.Context) error {
	for i := range e.data.Polls {
		if p := &e.data.Polls[i]; p.Kind == store.KindTyped && p.Phase == store.PhaseShown && !p.Settled {
			if err := e.grade(ctx, p); err != nil {
				return err
			}
		}
	}
	marks, err := e.st.Marks(ctx, e.id)
	if err != nil {
		return err
	}
	for _, p := range e.players {
		p.total, p.place, p.points, p.right = p.Score, 0, 0, false
	}
	for _, m := range marks {
		p, got := e.player(string(m.Who)), points(m.Took, m.Seconds)
		p.total += got
		if m.Poll == e.data.Current {
			p.points, p.right = got, true
		}
	}
	if err := e.savePlayers(ctx); err != nil {
		return err
	}
	e.ranking = e.ranking[:0]
	for _, p := range e.players {
		if p.total > 0 {
			e.ranking = append(e.ranking, p)
		}
	}
	slices.SortFunc(e.ranking, func(a, b *player) int {
		if a.total != b.total {
			return b.total - a.total
		}
		return int(a.ID - b.ID)
	})
	for i, p := range e.ranking {
		p.place = i + 1
		if i > 0 && e.ranking[i-1].total == p.total {
			p.place = e.ranking[i-1].place
		}
	}
	e.stale = false
	return nil
}

// top lists the first n places. People with the same score share a place, so
// there can be a few more names than places.
func (e *Event) top(n int, ids bool) []line {
	out := []line{}
	for _, p := range e.ranking {
		if p.place > n || len(out) == n+3 {
			break
		}
		l := line{Name: p.Name, Score: p.total, Place: p.place}
		if ids {
			l.ID = p.ID
		}
		out = append(out, l)
	}
	return out
}

func (e *Event) next() *store.Poll {
	for i := range e.data.Polls {
		if p := &e.data.Polls[i]; p.Phase == store.PhaseReady && p.Complete() {
			return p
		}
	}
	return nil
}

// naming says whether people may change their names now. Once the host is
// checking the names for the leaderboard, what they saw must stay true.
func (e *Event) naming() bool {
	if e.data.State != store.Live {
		return false
	}
	now, next := e.find(e.data.Current), e.next()
	if now == nil {
		return true
	}
	return !now.Board() && (now.Phase == store.PhaseOpen || next == nil || !next.Board())
}

// me is nil when there is no quiz, or the person took no part in it.
func (e *Event) me(who string) *me {
	if who == "" || !e.hasQuiz() || e.data.State == store.Draft {
		return nil
	}
	p := e.players[who]
	if p == nil && e.data.State == store.Ended {
		return nil
	}
	if p == nil {
		p = e.player(who)
	}
	m := &me{Name: p.Name, Rename: !p.Fixed && e.naming(), More: p.More, Total: p.total, Place: p.place}
	if now := e.find(e.data.Current); now != nil && now.Phase == store.PhaseShown {
		m.Points, m.Right = p.points, p.right
	}
	return m
}

// PhoneState is the newest view for one phone, with its own name and points.
func (e *Event) PhoneState(who string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	mine := ""
	if m := e.me(who); m != nil {
		if b, err := json.Marshal(m); err == nil {
			mine = `"me":` + string(b) + ","
		}
	}
	if e.data.QA != store.QAClosed && len(e.liked[who]) > 0 {
		ids := []int64{}
		for id := range e.liked[who] {
			ids = append(ids, id)
		}
		b, _ := json.Marshal(ids)
		mine += `"liked":` + string(b) + ","
	}
	v := e.views[Phone]
	return fmt.Sprintf(`{"v":%d,"now":%d,%s%s`, v.version, time.Now().UnixMilli(), mine, v.body[1:])
}

var ErrTaken = errors.New("someone has that name")

// Name gives a person another name: the one they typed, or a new friendly one.
func (e *Event) Name(ctx context.Context, who, name string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.hasQuiz() || !e.naming() {
		return ErrNotNow
	}
	p := e.player(who)
	if p.Fixed {
		return ErrNotNow
	}
	if name == "" {
		name = newName(e.data.Lang, e.taken)
	} else if held(name) {
		return ErrRude
	} else if plain(name) != plain(p.Name) && e.taken(name) {
		return ErrTaken
	}
	return e.savePlayer(ctx, p, func(s *store.Player) { s.Name = name })
}

// More notes that someone asked for more time. Nobody else is told.
func (e *Event) More(ctx context.Context, who string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.hasQuiz() || e.data.State != store.Live {
		return ErrNotNow
	}
	return e.savePlayer(ctx, e.player(who), func(s *store.Player) { s.More = true })
}

// Rename replaces a name the host does not want to show. It then stays.
func (e *Event) Rename(ctx context.Context, id int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, p := range e.players {
		if p.ID == id && id != 0 {
			if err := e.savePlayer(ctx, p, func(s *store.Player) { s.Name, s.Fixed = newName(e.data.Lang, e.taken), true }); err != nil {
				return err
			}
			e.turn++
			return e.publish(ctx)
		}
	}
	return ErrNotNow
}

func (e *Event) savePlayer(ctx context.Context, p *player, change func(*store.Player)) error {
	if err := e.savePlayers(ctx); err != nil { // they may be new
		return err
	}
	next := p.Player
	change(&next)
	if err := e.st.SavePlayer(ctx, next); err != nil {
		return err
	}
	p.Player = next
	return nil
}

// inTime says whether a quiz answer arriving now still counts, and how long it
// took. The server's clock decides, so changing a phone's clock gains nothing.
func (e *Event) inTime(p *store.Poll, who string) (took int64, ok bool) {
	took = time.Now().UnixMilli() - p.StartedAt
	if took < 0 {
		return 0, false // still reading
	}
	if !p.Strict {
		return took, true
	}
	limit := time.Duration(p.Seconds) * time.Second
	if e.player(who).More {
		limit *= moreTime
	}
	return took, took <= (limit + late).Milliseconds()
}

// Go opens the answers before the reading time is over.
func (e *Event) Go(ctx context.Context, id int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	p, now := e.find(id), time.Now().UnixMilli()
	if p == nil || !p.Quiz() || p.Phase != store.PhaseOpen || e.data.Current != id {
		return ErrNotNow
	}
	if p.StartedAt <= now {
		return nil
	}
	if err := e.st.StartNow(ctx, id, now); err != nil {
		return err
	}
	p.StartedAt = now
	return e.publish(ctx)
}

// fix corrects the question whose answer is on screen.
func (e *Event) fix(ctx context.Context, id int64, change func(*store.Poll) error) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	p := e.find(id)
	if p == nil || e.data.Current != id || p.Phase != store.PhaseShown || p.Cancelled {
		return ErrNotNow
	}
	return e.change(ctx, func() error { return change(p) })
}

func (e *Event) Correct(ctx context.Context, id, option int64) error {
	return e.fix(ctx, id, func(*store.Poll) error { return e.st.SetCorrect(ctx, id, option) })
}

func (e *Event) Accept(ctx context.Context, id int64, text string) error {
	return e.fix(ctx, id, func(p *store.Poll) error {
		for _, o := range p.Options {
			if plain(o.Label) == plain(text) {
				return nil
			}
		}
		return e.st.Accept(ctx, id, text)
	})
}

func (e *Event) Cancel(ctx context.Context, id int64) error {
	return e.fix(ctx, id, func(*store.Poll) error { return e.st.CancelPoll(ctx, id) })
}

// given lists the typed answers that were not accepted, most common first, so
// the host can accept one more.
func (e *Event) given(ctx context.Context, p *store.Poll) ([]store.Given, error) {
	all, err := e.st.Unmatched(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	var out []store.Given
	at := map[string]int{}
	for _, g := range all {
		if i, ok := at[plain(g.Text)]; ok {
			out[i].N += g.N
		} else {
			at[plain(g.Text)] = len(out)
			out = append(out, g)
		}
	}
	slices.SortStableFunc(out, func(a, b store.Given) int { return b.N - a.N })
	return out[:min(8, len(out))], nil
}
