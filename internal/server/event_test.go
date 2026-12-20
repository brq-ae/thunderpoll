package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"thunderpoll/internal/config"
	"thunderpoll/internal/live"
)

type browser struct {
	*http.Client
	base string
}

func newBrowser(base string) browser {
	jar, _ := cookiejar.New(nil)
	return browser{&http.Client{Jar: jar, Transport: shared}, base}
}

var shared = &http.Transport{MaxIdleConnsPerHost: 400}

func (b browser) read(method, path, kind, body string) (int, string, error) {
	req, err := http.NewRequest(method, b.base+path, strings.NewReader(body))
	if err != nil {
		return 0, "", err
	}
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	res, err := b.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	text, err := io.ReadAll(res.Body)
	return res.StatusCode, string(text), err
}

func running(t *testing.T) (*httptest.Server, chan struct{}) {
	h, _, stopping := site(t, config.Config{Dev: true})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv, stopping
}

func signIn(t *testing.T, base string) (browser, func(string) live.State) {
	t.Helper()
	b := newBrowser(base)
	if code, _, err := b.read("POST", "/host/enter", "application/x-www-form-urlencoded", "code=abcd+efgh-jklm"); err != nil || code != 204 {
		t.Fatalf("signing in = %d, %v", code, err)
	}
	if code, _, err := b.read("GET", "/host", "", ""); err != nil || code != 200 {
		t.Fatalf("host page = %d, %v", code, err)
	}
	return b, func(order string) live.State {
		t.Helper()
		method, path := "POST", "/host/events/1/do"
		if order == "" {
			method, path = "GET", "/host/events/1/state"
		}
		code, body, err := b.read(method, path, "", order)
		var got struct{ State live.State }
		if err != nil || code != 200 || json.Unmarshal([]byte(body), &got) != nil {
			t.Fatalf("%s = %d %s %v", order, code, body, err)
		}
		return got.State
	}
}

func TestOnlyHostsCanRunEvents(t *testing.T) {
	srv, _ := running(t)
	_, do := signIn(t, srv.URL)
	s := do("")
	stranger := newBrowser(srv.URL)
	for _, c := range []struct{ method, path string }{
		{"POST", "/host/events/1/do"}, {"GET", "/host/events/1/state"}, {"GET", "/host/events/1/live"},
		{"GET", "/host/events/1/qr.svg"}, {"GET", "/screen/events/1/state"}, {"GET", "/screen/events/1/live"},
	} {
		if code, _, err := stranger.read(c.method, c.path, "", `{"do":"start","poll":1}`); err != nil || code != 401 {
			t.Errorf("%s %s = %d, %v", c.method, c.path, code, err)
		}
	}
	for _, guess := range []string{"", "ABCD", "ABCD-EFGH-JKLN"} {
		if code, _, _ := stranger.read("POST", "/host/enter", "application/x-www-form-urlencoded", "code="+guess); code != 403 {
			t.Errorf("code %q = %d", guess, code)
		}
	}
	if _, page, _ := stranger.read("GET", "/host", "", ""); strings.Contains(page, s.Code) {
		t.Error("the host page tells strangers about the event")
	}
	if _, page, _ := stranger.read("GET", "/"+s.Code, "", ""); strings.Contains(page, "Afternoon") || strings.Contains(page, `"polls"`) {
		t.Error("phones are told about later questions")
	}
}

func TestOtherSitesCannotPress(t *testing.T) {
	h := handler(t)
	r := httptest.NewRequest("POST", "http://quiz.example.com/host/enter", strings.NewReader("code="+testCode))
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "https://evil.example")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 || len(w.Result().Cookies()) != 0 {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestQuestionTextCannotBreakThePage(t *testing.T) {
	srv, _ := running(t)
	_, do := signIn(t, srv.URL)
	const nasty = `</script><script>alert(1)</script>`
	body, _ := json.Marshal(order{Do: "add", Question: nasty, Options: []string{nasty, `" onclick="x`}})
	s := do(string(body))
	last := s.Polls[len(s.Polls)-1].ID
	s = do(fmt.Sprintf(`{"do":"start","poll":%d}`, last))
	_, page, _ := newBrowser(srv.URL).read("GET", "/"+s.Code, "", "")
	if strings.Contains(page, "<script>alert") || strings.Contains(page, `" onclick="x`) || !strings.Contains(page, "&lt;script&gt;alert") {
		t.Fatalf("unsafe page: %s", page)
	}
}

func TestAddingQuestions(t *testing.T) {
	srv, _ := running(t)
	b, _ := signIn(t, srv.URL)
	for name, o := range map[string]order{
		"no question":  {Question: " ", Options: []string{"a", "b"}},
		"one answer":   {Question: "q", Options: []string{"a", " "}},
		"same answers": {Question: "q", Options: []string{"a", "a "}},
		"too many":     {Question: "q", Options: []string{"1", "2", "3", "4", "5", "6", "7"}},
		"too long":     {Question: strings.Repeat("س", 201), Options: []string{"a", "b"}},
	} {
		o.Do = "add"
		body, _ := json.Marshal(o)
		if code, _, _ := b.read("POST", "/host/events/1/do", "", string(body)); code != 400 {
			t.Errorf("%s = %d", name, code)
		}
	}
}

func TestLiveChannelsEndWhenTheAppStops(t *testing.T) {
	srv, stopping := running(t)
	_, do := signIn(t, srv.URL)
	res, err := newBrowser(srv.URL).Get(srv.URL + "/p/" + do("").Code + "/live")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.Header.Get("X-Accel-Buffering") != "no" || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("headers = %v", res.Header)
	}
	close(stopping)
	done := make(chan struct{})
	go func() { io.Copy(io.Discard, res.Body); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the live channel stayed open")
	}
}

// TestCrowd joins 300 phones over real connections and has them all answer at
// the same moment. The limits are generous because test machines vary; run it
// alone with -v to read the real times.
func TestCrowd(t *testing.T) {
	const phones = 300
	srv, _ := running(t)
	_, do := signIn(t, srv.URL)
	first := do("")
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	type news struct {
		phase string
		at    time.Time
		s     live.State
	}
	var all [phones]chan news
	var people [phones]browser
	var wg sync.WaitGroup
	each := func(f func(i int) error) {
		t.Helper()
		for i := range phones {
			wg.Go(func() {
				if err := f(i); err != nil {
					t.Errorf("phone %d: %v", i, err)
				}
			})
		}
		wg.Wait()
		if t.Failed() {
			t.FailNow()
		}
	}
	wait := func(i int, phase string) (news, error) {
		for {
			select {
			case n, ok := <-all[i]:
				if !ok {
					return n, fmt.Errorf("live channel ended before %q", phase)
				}
				if n.phase == phase {
					return n, nil
				}
			case <-ctx.Done():
				return news{}, fmt.Errorf("never heard %q", phase)
			}
		}
	}

	began := time.Now()
	each(func(i int) error {
		b := newBrowser(srv.URL)
		people[i], all[i] = b, make(chan news, 100)
		if code, _, err := b.read("GET", "/"+first.Code, "", ""); err != nil || code != 200 {
			return fmt.Errorf("page = %d, %v", code, err)
		}
		req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/p/"+first.Code+"/live", nil)
		res, err := b.Do(req)
		if err != nil {
			return err
		}
		go func() {
			defer close(all[i])
			defer res.Body.Close()
			lines := bufio.NewScanner(res.Body)
			for lines.Scan() {
				data, ok := strings.CutPrefix(lines.Text(), `data: {"v"`)
				if !ok {
					continue
				}
				var s live.State
				if json.Unmarshal([]byte(`{"v"`+data), &s) == nil {
					all[i] <- news{s.Phase, time.Now(), s}
				}
			}
		}()
		_, err = wait(i, "waiting")
		return err
	})
	joined := time.Since(began)

	slowest := func(phase string, from time.Time) time.Duration {
		var mu sync.Mutex
		var worst time.Duration
		each(func(i int) error {
			n, err := wait(i, phase)
			mu.Lock()
			defer mu.Unlock()
			worst = max(worst, n.at.Sub(from))
			return err
		})
		return worst
	}

	poll := first.Polls[0].ID
	pressed := time.Now()
	started := do(fmt.Sprintf(`{"do":"start","poll":%d}`, poll))
	opened := slowest("open", pressed)

	options := started.Poll.Options
	began = time.Now()
	each(func(i int) error {
		o := options[i%len(options)].ID
		code, body, err := people[i].read("POST", "/p/"+first.Code+"/vote", "application/json", fmt.Sprintf(`{"poll":%d,"option":%d,"seq":1}`, poll, o))
		if err != nil || code != 200 || !strings.Contains(body, fmt.Sprintf(`"option":%d,"seq":1,"open":true`, o)) {
			return fmt.Errorf("vote = %d %s %v", code, body, err)
		}
		return nil
	})
	voted := time.Since(began)

	pressed = time.Now()
	end := do(fmt.Sprintf(`{"do":"show","poll":%d}`, poll))
	shown := slowest("shown", pressed)
	t.Logf("%d phones: all joined in %v, question on every phone in %v, all answers saved in %v, results on every phone in %v (700ms of it is waiting for late answers)",
		phones, joined.Round(time.Millisecond), opened.Round(time.Millisecond), voted.Round(time.Millisecond), shown.Round(time.Millisecond))

	for i, n := range end.Results {
		if n != phones/len(options) {
			t.Errorf("option %d has %d answers", i, n)
		}
	}
	if *end.People != phones || *end.Answered != phones {
		t.Errorf("people = %d, answered = %d", *end.People, *end.Answered)
	}
	if joined > 20*time.Second || opened > 3*time.Second || voted > 10*time.Second || shown > 4*time.Second {
		t.Error("too slow")
	}
}

func TestPlainFormVote(t *testing.T) {
	srv, _ := running(t)
	_, do := signIn(t, srv.URL)
	s := do(`{"do":"start","poll":1}`)
	b := newBrowser(srv.URL)
	if _, page, _ := b.read("GET", "/"+s.Code, "", ""); !strings.Contains(page, `action="/p/`+s.Code+`/vote"`) {
		t.Fatalf("no plain form: %s", page)
	}
	form := url.Values{"poll": {"1"}, "option": {fmt.Sprint(s.Poll.Options[1].ID)}}
	code, page, err := b.read("POST", "/p/"+s.Code+"/vote", "application/x-www-form-urlencoded", form.Encode())
	if err != nil || code != 200 || strings.Count(page, `aria-pressed="true"`) != 1 {
		t.Fatalf("after voting = %d %v %s", code, err, page)
	}
}
