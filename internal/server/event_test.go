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
	if code, body := b.form(t, "/host/signup", "code", "abcd efgh-jklm", "username", "Samir", "password", password); code != 204 {
		t.Fatalf("signing up = %d %s", code, body)
	}
	if code, body, err := b.read("POST", "/host/events", "", `{"do":"sample"}`); err != nil || code != 200 || body != `{"id":1}` {
		t.Fatalf("sample event = %d %s %v", code, body, err)
	}
	if code, body, err := b.read("POST", "/host/events/1/do", "", `{"do":"open"}`); err != nil || code != 200 {
		t.Fatalf("opening = %d %s %v", code, body, err)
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
		{"GET", "/host/events"}, {"POST", "/host/events"}, {"POST", "/host/events/1/copy"}, {"POST", "/host/events/1/rehearse"}, {"GET", "/host/hosts"}, {"POST", "/host/hosts/invite"}, {"POST", "/host/hosts/invites/1/cancel"}, {"POST", "/host/hosts/1/remove"}, {"POST", "/host/events/1/delete"}, {"POST", "/host/events/1/tidy"}, {"POST", "/host/events/1/restore"}, {"GET", "/host/events/1/results"},
	} {
		if code, _, err := stranger.read(c.method, c.path, "", `{"do":"start","poll":1}`); err != nil || code != 401 {
			t.Errorf("%s %s = %d, %v", c.method, c.path, code, err)
		}
	}
	for _, path := range []string{"/", "/host", "/host/events/1", "/screen/1"} {
		if _, page, _ := stranger.read("GET", path, "", ""); strings.Contains(page, s.Code) || strings.Contains(page, s.Title) {
			t.Errorf("%s tells strangers about the event", path)
		}
	}
	if _, page, _ := stranger.read("GET", "/"+s.Code, "", ""); strings.Contains(page, "Afternoon") || strings.Contains(page, `"polls"`) {
		t.Error("phones are told about later questions")
	}
}

func TestOtherSitesCannotPress(t *testing.T) {
	h := handler(t)
	r := httptest.NewRequest("POST", "http://quiz.example.com/host/signup", strings.NewReader("username=evil&password=correct+horse+battery&code="+testCode))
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
	b, do := signIn(t, srv.URL)
	for name, o := range map[string]order{
		"too many": {Question: "q", Options: []string{"1", "2", "3", "4", "5", "6", "7"}},
		"too long": {Question: strings.Repeat("س", 201), Options: []string{"a", "b"}},
	} {
		o.Do = "add"
		body, _ := json.Marshal(o)
		if code, _, _ := b.read("POST", "/host/events/1/do", "", string(body)); code != 400 {
			t.Errorf("%s = %d", name, code)
		}
	}
	// Unfinished questions are kept while typing, but cannot be started.
	for name, o := range map[string]order{
		"no question":  {Question: " ", Options: []string{"a", "b"}},
		"one answer":   {Question: "q", Options: []string{"a", " "}},
		"same answers": {Question: "q", Options: []string{"a", "a "}},
	} {
		o.Do = "add"
		body, _ := json.Marshal(o)
		s := do(string(body))
		last := s.Polls[len(s.Polls)-1]
		if last.Complete {
			t.Errorf("%s counts as finished", name)
		}
		if code, _, _ := b.read("POST", "/host/events/1/do", "", fmt.Sprintf(`{"do":"start","poll":%d}`, last.ID)); code != 409 {
			t.Errorf("starting one with %s = %d", name, code)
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
	// A quiz later on means that everyone gets a name while joining.
	first := do(`{"do":"add","kind":"quiz","question":"2 + 2?","options":["3","4","5"],"correct":1}`)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	type news struct {
		phase string
		at    time.Time
		s     live.State
		score int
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
				var s struct {
					live.State
					Me struct {
						Name  string
						Total int
					}
				}
				if json.Unmarshal([]byte(`{"v"`+data), &s) == nil && s.Me.Name != "" {
					all[i] <- news{s.Phase, time.Now(), s.State, s.Me.Total}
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
		if err != nil || code != 200 || !strings.Contains(body, fmt.Sprintf(`"option":%d,"seq":1,"text":"","open":true`, o)) {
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

	quiz := first.Polls[len(first.Polls)-1].ID
	do(fmt.Sprintf(`{"do":"start","poll":%d}`, quiz))
	slowest("reading", time.Now())
	options = do(fmt.Sprintf(`{"do":"go","poll":%d}`, quiz)).Poll.Options
	slowest("open", time.Now())
	each(func(i int) error {
		_, _, err := people[i].read("POST", "/p/"+first.Code+"/vote", "application/json", fmt.Sprintf(`{"poll":%d,"option":%d,"seq":1}`, quiz, options[i%3].ID))
		return err
	})
	pressed = time.Now()
	end = do(fmt.Sprintf(`{"do":"show","poll":%d}`, quiz))
	each(func(i int) error {
		n, err := wait(i, "shown")
		if err == nil && (n.score > 0) != (i%3 == 1) {
			err = fmt.Errorf("has %d points", n.score)
		}
		return err
	})
	scored := time.Since(pressed)
	t.Logf("quiz: every phone knew its points in %v", scored.Round(time.Millisecond))
	if *end.Poll.Right != phones/3 || len(end.Top) < 5 || len(end.Top) > 8 || scored > 4*time.Second {
		t.Errorf("right = %d, top = %v, after %v", *end.Poll.Right, end.Top, scored)
	}
}

func TestQuizOverTheWeb(t *testing.T) {
	srv, _ := running(t)
	_, do := signIn(t, srv.URL)
	s := do(`{"do":"add","kind":"typed","question":"Capital of Egypt?","options":["Cairo"," ","القاهرة"],"seconds":1}`)
	s = do(`{"do":"add","kind":"quiz","question":"2 + 2?","options":["","3","4"],"correct":2,"strict":true,"seconds":60}`)
	typed, choice := s.Polls[3], s.Polls[4]
	if !typed.Complete || len(typed.Options) != 2 || typed.Seconds != 30 || choice.Correct != 1 || choice.Seconds != 60 || !choice.Strict {
		t.Fatalf("saved as %+v and %+v", typed, choice)
	}
	if s = do(`{"do":"add","kind":"quiz","question":"No answer marked","options":["a","b"]}`); s.Polls[5].Complete {
		t.Error("a quiz question without a right answer can be started")
	}
	phone := newBrowser(srv.URL)
	_, page, _ := phone.read("GET", "/"+s.Code, "", "")
	if !strings.Contains(page, `"me":{"name":"`) || strings.Contains(page, "Cairo") {
		t.Errorf("page = %s", page)
	}
	post := func(path, body string) (int, string) {
		t.Helper()
		code, body, err := phone.read("POST", "/p/"+s.Code+"/"+path, "application/json", body)
		if err != nil {
			t.Fatal(err)
		}
		return code, body
	}
	if code, body := post("name", `{"name":"  Sara   Ali "}`); code != 200 || !strings.Contains(body, `"name":"Sara Ali"`) {
		t.Errorf("name = %d %s", code, body)
	}
	if code, body := post("name", `{}`); code != 200 || strings.Contains(body, "Sara") {
		t.Errorf("another name = %d %s", code, body)
	}
	for _, bad := range []string{strings.Repeat("a", 21), "a\u0000b", "a\u202eb", " "} {
		if code, body := post("name", `{"name":"`+bad+`"}`); code != 400 || body != "badName" {
			t.Errorf("name %q = %d %s", bad, code, body)
		}
	}
	if code, body := post("more", ``); code != 200 || !strings.Contains(body, `"more":true`) {
		t.Errorf("more time = %d %s", code, body)
	}
	do(fmt.Sprintf(`{"do":"start","poll":%d}`, typed.ID))
	do(fmt.Sprintf(`{"do":"go","poll":%d}`, typed.ID))
	if _, page, _ := phone.read("GET", "/"+s.Code, "", ""); strings.Contains(page, "Cairo") || strings.Contains(page, "<form") {
		t.Errorf("typed question page = %s", page)
	}
	if code, body := post("vote", fmt.Sprintf(`{"poll":%d,"seq":1,"text":" cairo. "}`, typed.ID)); code != 200 || !strings.Contains(body, `"text":"cairo."`) {
		t.Errorf("typed answer = %d %s", code, body)
	}
	if code, _ := post("vote", fmt.Sprintf(`{"poll":%d,"seq":2,"text":"%s"}`, typed.ID, strings.Repeat("a", 61))); code != 400 {
		t.Errorf("a very long answer = %d", code)
	}
	if s = do(fmt.Sprintf(`{"do":"show","poll":%d}`, typed.ID)); *s.Poll.Right != 1 || len(s.Top) != 1 {
		t.Errorf("shown = %+v", s)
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

func TestScaleAndWordCloudOverTheWeb(t *testing.T) {
	srv, _ := running(t)
	_, do := signIn(t, srv.URL)
	s := do(`{"do":"add","kind":"scale","question":"Ready?","points":7,"low":" Not   at all ","high":"Fully","options":["x"]}`)
	scale := s.Polls[3]
	if !scale.Complete || len(scale.Options) != 7 || scale.Options[6] != "7" || scale.Low != "Not at all" || scale.High != "Fully" {
		t.Fatalf("scale = %+v", scale)
	}
	if s = do(`{"do":"add","kind":"scale","question":"Default","points":99}`); len(s.Polls[4].Options) != 5 {
		t.Errorf("a scale of 99 points became %v", s.Polls[4].Options)
	}
	s = do(`{"do":"add","kind":"cloud","question":"One word?","options":["a","b"]}`)
	cloud := s.Polls[5]
	if !cloud.Complete || len(cloud.Options) != 0 {
		t.Fatalf("cloud = %+v", cloud)
	}
	phone := newBrowser(srv.URL)
	phone.read("GET", "/"+s.Code, "", "")
	do(fmt.Sprintf(`{"do":"start","poll":%d}`, cloud.ID))
	if code, body, err := phone.read("POST", "/p/"+s.Code+"/vote", "application/json", fmt.Sprintf(`{"poll":%d,"seq":1,"text":"  Busy  "}`, cloud.ID)); err != nil || code != 200 || !strings.Contains(body, `"text":"Busy"`) {
		t.Errorf("word = %d %s %v", code, body, err)
	}
	s = do(fmt.Sprintf(`{"do":"hideWord","poll":%d,"text":"busy","hidden":true}`, cloud.ID))
	if len(s.Words) != 1 || !s.Words[0].Hidden {
		t.Errorf("host words = %+v", s.Words)
	}
	if s = do(fmt.Sprintf(`{"do":"show","poll":%d}`, cloud.ID)); s.Poll == nil || len(s.Words) != 1 {
		t.Errorf("shown = %+v", s)
	}
	if _, page, _ := phone.read("GET", "/"+s.Code, "", ""); strings.Contains(page, `"words"`) || !strings.Contains(page, `"text":"Busy"`) {
		t.Errorf("the phone page shows a hidden word, or lost its own: %s", page)
	}
}

func TestOpenTextOverTheWeb(t *testing.T) {
	srv, _ := running(t)
	_, do := signIn(t, srv.URL)
	s := do(`{"do":"add","kind":"text","question":"What did you learn?","options":["a"]}`)
	text := s.Polls[len(s.Polls)-1]
	if !text.Complete || len(text.Options) != 0 || text.Kind != "text" {
		t.Fatalf("open text = %+v", text)
	}
	one, two := newBrowser(srv.URL), newBrowser(srv.URL)
	one.read("GET", "/"+s.Code, "", "")
	two.read("GET", "/"+s.Code, "", "")
	do(fmt.Sprintf(`{"do":"start","poll":%d}`, text.ID))
	seq := 0 // each answer newer than the last, even within one millisecond
	send := func(b browser, words string) (int, string) {
		t.Helper()
		seq++
		code, body, err := b.read("POST", "/p/"+s.Code+"/vote", "application/json", fmt.Sprintf(`{"poll":%d,"seq":%d,"text":%q}`, text.ID, seq, words))
		if err != nil {
			t.Fatal(err)
		}
		return code, body
	}
	if code, _ := send(one, strings.Repeat("a", 201)); code != 400 {
		t.Errorf("201 letters = %d", code)
	}
	long := strings.Repeat("ب", 200)
	if code, body := send(one, long); code != 200 || !strings.Contains(body, long) {
		t.Errorf("200 letters = %d %s", code, body)
	}
	if code, body := send(one, "  Phishing   looks real "); code != 200 || !strings.Contains(body, `"text":"Phishing looks real"`) {
		t.Errorf("answer = %d %s", code, body)
	}
	send(two, "this is stupid")
	var host []string
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end) && len(s.Words) < 2; time.Sleep(50 * time.Millisecond) {
		s = do(`{"do":"helper"}`)
	}
	for _, w := range s.Words {
		host = append(host, fmt.Sprintf("%s/%t/%t", w.Text, w.Hidden, w.Held))
	}
	if strings.Join(host, " ") != "Phishing looks real/false/false this is stupid/true/true" {
		t.Errorf("host sees %v", host)
	}
	if _, page, _ := two.read("GET", "/"+s.Code, "", ""); strings.Contains(page, "Phishing") {
		t.Errorf("an answer reached another phone before it was shown: %s", page)
	}
	do(fmt.Sprintf(`{"do":"show","poll":%d}`, text.ID))
	_, page, _ := two.read("GET", "/"+s.Code, "", "")
	if !strings.Contains(page, "Phishing looks real") || strings.Contains(page, `"text":"this is stupid","n"`) {
		t.Errorf("shown page = %s", page)
	}
	if code, body, _ := one.read("POST", "/p/"+s.Code+"/vote", "application/json", fmt.Sprintf(`{"poll":%d,"seq":%d,"text":"late"}`, text.ID, seq+1)); code == 200 && strings.Contains(body, `"open":true`) {
		t.Errorf("an answer was taken after showing: %s", body)
	}
	s = do(fmt.Sprintf(`{"do":"hideWord","poll":%d,"text":"This is STUPID","hidden":false}`, text.ID))
	if len(s.Words) != 2 || s.Words[1].Hidden || !s.Words[1].Held {
		t.Errorf("showing a held answer: %+v", s.Words)
	}
	s = do(fmt.Sprintf(`{"do":"hideWord","poll":%d,"text":"Phishing looks real","hidden":true}`, text.ID))
	if !s.Words[0].Hidden || s.Words[1].Hidden {
		t.Errorf("hiding an answer: %+v", s.Words)
	}
	if _, page, _ = two.read("GET", "/"+s.Code, "", ""); strings.Contains(page, "Phishing") || !strings.Contains(page, "this is stupid") {
		t.Errorf("after the host's choices the phone shows %s", page)
	}
}

func TestAudienceQuestionsOverTheWeb(t *testing.T) {
	srv, _ := running(t)
	_, do := signIn(t, srv.URL)
	s := do(`{"do":"open"}`)
	phone := newBrowser(srv.URL)
	phone.read("GET", "/"+s.Code, "", "")
	post := func(b browser, path, body string) (int, string) {
		t.Helper()
		code, out, err := b.read("POST", path, "application/json", body)
		if err != nil {
			t.Fatal(err)
		}
		return code, out
	}
	if code, body := post(phone, "/p/"+s.Code+"/ask", `{"text":"Closed?"}`); code != 409 || body != "questionsClosed" {
		t.Errorf("asking while closed = %d %s", code, body)
	}
	do(`{"do":"qa","mode":"approve"}`)
	if code, body := post(phone, "/p/"+s.Code+"/ask", `{"text":"  When is   the break? ","name":"Sara"}`); code != 200 || body != `{"waiting":true}` {
		t.Errorf("ask = %d %s", code, body)
	}
	for _, bad := range []string{`{"text":""}`, `{"text":"` + strings.Repeat("a", 161) + `"}`, `{"text":"ok","name":"` + strings.Repeat("a", 31) + `"}`} {
		if code, body := post(phone, "/p/"+s.Code+"/ask", bad); code != 400 || body != "badQuestion" {
			t.Errorf("%s = %d %s", bad, code, body)
		}
	}
	s = do(`{"do":"helper"}`)
	if len(s.Questions) != 1 || s.Questions[0].Text != "When is the break?" || s.HelperOn == "" {
		t.Fatalf("host sees %+v", s)
	}
	asked, link := s.Questions[0].ID, s.HelperOn

	// The link's secret comes after #, so proxies never log it. The page hands
	// it over once; a cookie keeps it.
	helper := newBrowser(srv.URL)
	if code, page, _ := helper.read("GET", "/help", "", ""); code != 200 || !strings.Contains(page, `{"enter":true}`) {
		t.Errorf("helper page before entering = %d %s", code, page)
	}
	if code, _ := post(helper, "/h/enter", `{"token":"not-the-link"}`); code != 404 {
		t.Errorf("a made-up link = %d", code)
	}
	if code, _ := post(helper, "/h/enter", fmt.Sprintf(`{"token":%q}`, link)); code != 204 {
		t.Fatalf("entering = %d", code)
	}
	if code, page, _ := helper.read("GET", "/help", "", ""); code != 200 || !strings.Contains(page, "When is the break?") {
		t.Errorf("helper page = %d %s", code, page)
	}
	if code, _ := post(helper, "/h/do", fmt.Sprintf(`{"do":"show","asked":%d}`, asked)); code != 409 {
		t.Errorf("the helper put a question on screen: %d", code)
	}
	if code, body := post(helper, "/h/do", fmt.Sprintf(`{"do":"approve","asked":%d}`, asked)); code != 200 || !strings.Contains(body, `"state":"live"`) {
		t.Errorf("approve = %d %s", code, body)
	}
	if code, _ := post(helper, "/h/do", `{"do":"end"}`); code != 409 {
		t.Errorf("the helper did something else: %d", code)
	}
	if code, body := post(phone, "/p/"+s.Code+"/like", fmt.Sprintf(`{"question":%d,"like":true}`, asked)); code != 200 || body != fmt.Sprintf(`{"liked":[%d]}`, asked) {
		t.Errorf("like = %d %s", code, body)
	}
	// Likes reach everyone with the next grouped update.
	page := ""
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end) && !strings.Contains(page, `"likes":1`); time.Sleep(50 * time.Millisecond) {
		_, page, _ = phone.read("GET", "/"+s.Code, "", "")
	}
	if !strings.Contains(page, fmt.Sprintf(`"liked":[%d]`, asked)) || !strings.Contains(page, `"likes":1`) {
		t.Errorf("phone page = %s", page)
	}
	s = do(fmt.Sprintf(`{"do":"show","asked":%d}`, asked))
	if s.Spotlight == nil || s.Spotlight.ID != asked {
		t.Errorf("spotlight = %+v", s.Spotlight)
	}
	do(`{"do":"noHelper"}`)
	if code, _, _ := helper.read("GET", "/h/state", "", ""); code != 404 {
		t.Errorf("a cancelled helper link = %d", code)
	}
	if code, _ := post(helper, "/h/do", fmt.Sprintf(`{"do":"hide","asked":%d}`, asked)); code != 404 {
		t.Errorf("a cancelled helper acted: %d", code)
	}
}

func TestDownloadingResults(t *testing.T) {
	srv, _ := running(t)
	host, do := signIn(t, srv.URL)
	s := do(`{"do":"add","kind":"cloud","question":"=1+1"}`)
	phone := newBrowser(srv.URL)
	phone.read("GET", "/"+s.Code, "", "")
	first, cloud := s.Polls[0], s.Polls[3]
	option := do(fmt.Sprintf(`{"do":"start","poll":%d}`, first.ID)).Poll.Options[0].ID
	phone.read("POST", "/p/"+s.Code+"/vote", "application/json", fmt.Sprintf(`{"poll":%d,"option":%d,"seq":1}`, first.ID, option))
	do(fmt.Sprintf(`{"do":"show","poll":%d}`, first.ID))
	do(fmt.Sprintf(`{"do":"start","poll":%d}`, cloud.ID))
	phone.read("POST", "/p/"+s.Code+"/vote", "application/json", fmt.Sprintf(`{"poll":%d,"seq":2,"text":"@busy"}`, cloud.ID))
	do(fmt.Sprintf(`{"do":"show","poll":%d}`, cloud.ID))
	code, body, err := host.read("GET", "/host/events/1/results.csv", "", "")
	if err != nil || code != 200 || !strings.HasPrefix(body, "\ufeffQuestion,Type,Answer,People,%") {
		t.Fatalf("download = %d %v %q", code, err, body)
	}
	for _, want := range []string{"'=1+1,Word cloud,'@busy,1,100", "Should we move to a 4-day week?,Poll,"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in\n%s", want, body)
		}
	}
	if code, _, _ := newBrowser(srv.URL).read("GET", "/host/events/1/results.csv", "", ""); code != 401 {
		t.Errorf("someone signed out downloaded the results: %d", code)
	}
}

func TestStoppingAndChangingTheJoinCode(t *testing.T) {
	srv, _ := running(t)
	_, do := signIn(t, srv.URL)
	s := do("")
	inside := newBrowser(srv.URL)
	if code, _, _ := inside.read("GET", "/"+s.Code, "", ""); code != 200 {
		t.Fatalf("joining = %d", code)
	}
	old := s.Code
	s = do(`{"do":"joining","mode":"stop"}`)
	if !s.Closed {
		t.Error("the host isn't told joining stopped")
	}
	if code, body, _ := newBrowser(srv.URL).read("GET", "/"+old, "", ""); code != 403 || !strings.Contains(body, `"stopped":true`) {
		t.Errorf("a newcomer while stopped = %d", code)
	}
	if code, _, _ := newBrowser(srv.URL).read("GET", "/p/"+old+"/state", "", ""); code != 403 {
		t.Errorf("a newcomer's phone call while stopped = %d", code)
	}
	if code, _, _ := inside.read("GET", "/p/"+old+"/state", "", ""); code != 200 {
		t.Errorf("someone already in while stopped = %d", code)
	}
	s = do(`{"do":"newCode"}`)
	if s.Code == old || s.Closed {
		t.Fatalf("new code = %s, closed = %t", s.Code, s.Closed)
	}
	if code, _, _ := inside.read("GET", "/p/"+old+"/state", "", ""); code != 200 {
		t.Errorf("the old code for someone already in = %d", code)
	}
	if code, _, _ := newBrowser(srv.URL).read("GET", "/"+old, "", ""); code != 403 {
		t.Errorf("the old code for a newcomer = %d", code)
	}
	if code, _, _ := newBrowser(srv.URL).read("GET", "/"+s.Code, "", ""); code != 200 {
		t.Errorf("the new code for a newcomer = %d", code)
	}
	s = do(`{"do":"newCode","mode":"clear"}`)
	if code, _, _ := inside.read("GET", "/p/"+old+"/state", "", ""); code != 404 {
		t.Errorf("an old code after clearing the room = %d", code)
	}
	if code, _, _ := inside.read("GET", "/"+s.Code, "", ""); code != 200 {
		t.Errorf("joining again with the newest code = %d", code)
	}
}
