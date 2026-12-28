package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"thunderpoll/internal/live"
	"thunderpoll/internal/store"
)

// An event written as one block of JSON, so any AI can write it from a host's
// material and the host can paste it in. Hosts can copy an event out the same
// way. The instructions for the AI are made here too, so they always match
// what the app can do.

const (
	aiVersion  = 1
	aiMost     = 100 // questions in one paste
	aiMaxBytes = 256 << 10
)

type aiEvent struct {
	Thunderpoll int          `json:"thunderpoll"`
	Title       string       `json:"title,omitempty"`
	Language    string       `json:"language,omitempty"`
	Questions   []aiQuestion `json:"questions"`
}

type aiQuestion struct {
	Type        string          `json:"type"`
	Question    string          `json:"question,omitempty"`
	Answers     []string        `json:"answers,omitempty"`
	Correct     json.RawMessage `json:"correct,omitempty"`
	Accepted    []string        `json:"accepted,omitempty"`
	Seconds     int             `json:"seconds,omitempty"`
	Strict      bool            `json:"strict,omitempty"`
	Points      int             `json:"points,omitempty"`
	Low         string          `json:"low,omitempty"`
	High        string          `json:"high,omitempty"`
	LiveResults bool            `json:"liveResults,omitempty"`
}

// The types an AI may use, and the kind of question each one makes.
var aiKinds = map[string]string{
	"poll": store.KindChoice, "quiz": store.KindQuiz, "typed": store.KindTyped, "scale": store.KindScale,
	"wordcloud": store.KindCloud, "opentext": store.KindText, "leaderboard": store.KindBoard, "podium": store.KindPodium,
}

// problem is one thing wrong with a pasted event. At is the question's number,
// or 0 for the event itself. Pages put Code into words.
type problem struct {
	At   int    `json:"at"`
	Code string `json:"code"`
}

// aiBlock finds the event in what an AI wrote: inside its code block if it
// made one, from the first { to the last }.
func aiBlock(text string) string {
	if i := strings.Index(text, "```"); i >= 0 {
		rest := text[i+3:]
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 && !strings.Contains(rest[:nl], "{") {
			rest = rest[nl+1:] // the language name after the fence
		}
		if j := strings.Index(rest, "```"); j >= 0 {
			rest = rest[:j]
		}
		text = rest
	}
	start, end := strings.IndexByte(text, '{'), strings.LastIndexByte(text, '}')
	if start < 0 || end < start {
		return ""
	}
	return text[start : end+1]
}

// aiKey says when a pasted question is one an event has already.
func aiKey(kind, question string) string {
	if kind == "" {
		kind = store.KindChoice
	}
	if kind == store.KindBoard || kind == store.KindPodium {
		question = ""
	}
	return kind + "\x00" + strings.ToLower(question)
}

// aiRead turns pasted text into questions the editor would accept, and lists
// everything wrong in words a host can pass back to the AI. The event it
// returns is tidied, for the preview.
//
// To add to an event, have is that event: its title and language stay, and
// questions it has already are left out and listed in known.
func aiRead(text string, have *store.Event) (ev aiEvent, polls []store.Poll, bad []problem, known []int) {
	whole := have == nil
	block := aiBlock(text)
	if block == "" {
		return ev, nil, []problem{{0, "aiNoBlock"}}, nil
	}
	d := json.NewDecoder(strings.NewReader(block))
	if err := d.Decode(&ev); err != nil {
		// A number where words belong, or the other way round.
		if kind := (*json.UnmarshalTypeError)(nil); errors.As(err, &kind) {
			return aiEvent{}, nil, []problem{{0, "aiWrongValue"}}, nil
		}
		return aiEvent{}, nil, []problem{{0, "aiBrokenJSON"}}, nil
	}
	say := func(at int, code string) { bad = append(bad, problem{at, code}) }
	if ev.Thunderpoll > aiVersion {
		say(0, "aiNewer")
	}
	ev.Thunderpoll = aiVersion
	if whole {
		if title, ok := words(ev.Title, 100); ok {
			ev.Title = title
		} else {
			say(0, "aiBadTitle")
		}
		if ev.Language != "en" && ev.Language != "ar" {
			say(0, "aiBadLanguage")
		}
	} else {
		ev.Title, ev.Language = "", ""
	}
	switch n := len(ev.Questions); {
	case n == 0:
		say(0, "aiNoQuestions")
	case n > aiMost:
		say(0, "aiTooMany")
		ev.Questions = ev.Questions[:aiMost]
	}
	quiz, podium := false, false
	seen := map[string]bool{}
	if have != nil {
		for _, p := range have.Polls {
			seen[aiKey(p.Kind, p.Question)] = true
			quiz = quiz || p.Quiz()
			podium = podium || p.Kind == store.KindPodium
		}
	}
	for i := range ev.Questions {
		q, at := &ev.Questions[i], i+1
		q.Type = strings.ToLower(strings.TrimSpace(q.Type))
		kind, real := aiKinds[q.Type]
		if !real {
			say(at, "aiBadType")
			continue
		}
		o := order{Kind: kind, Seconds: q.Seconds, Strict: q.Strict, Points: q.Points, Low: q.Low, High: q.High, Live: q.LiveResults}
		before := len(bad)
		switch kind {
		case store.KindBoard, store.KindPodium:
			if !quiz {
				say(at, "aiBoardFirst")
			}
			if kind == store.KindPodium && podium && !(have != nil && seen[aiKey(kind, "")]) {
				say(at, "aiOnePodium")
			}
			podium = podium || kind == store.KindPodium
			*q = aiQuestion{Type: q.Type}
		default:
			if text, ok := words(q.Question, 200); ok {
				q.Question = text
			} else {
				say(at, "aiBadQuestion")
			}
			o.Question = q.Question
		}
		answers := func(list []string, least int) []string {
			if len(list) < least || len(list) > store.MaxOptions {
				say(at, map[bool]string{true: "aiFewAnswers", false: "aiManyAnswers"}[len(list) < least])
			}
			seen := map[string]bool{}
			out := []string{}
			for _, a := range list {
				text, ok := words(a, 100)
				if !ok {
					say(at, "aiBadAnswer")
					return list
				}
				if seen[text] {
					say(at, "aiSameAnswers")
					return list
				}
				seen[text] = true
				out = append(out, text)
			}
			return out
		}
		timed := func() {
			if q.Seconds == 0 {
				q.Seconds = 30
			} else if q.Seconds < 5 || q.Seconds > 300 {
				say(at, "aiBadSeconds")
			}
			o.Seconds = q.Seconds
		}
		switch kind {
		case store.KindChoice:
			q.Answers = answers(q.Answers, 2)
			o.Options = q.Answers
		case store.KindQuiz:
			q.Answers = answers(q.Answers, 2)
			o.Options = q.Answers
			timed()
			right := -1
			var text string
			var number int
			switch {
			case len(q.Correct) == 0:
			case json.Unmarshal(q.Correct, &text) == nil:
				text, _ = words(text, 100)
				for j, a := range q.Answers {
					if a == text {
						right = j
					}
				}
			case json.Unmarshal(q.Correct, &number) == nil && number >= 1 && number <= len(q.Answers):
				right = number - 1 // the answer's number, as some AIs write it
			}
			if right < 0 {
				say(at, "aiNoCorrect")
			} else {
				o.Correct = &right
				q.Correct, _ = json.Marshal(q.Answers[right])
			}
		case store.KindTyped:
			q.Accepted = answers(q.Accepted, 1)
			o.Options = q.Accepted
			timed()
		case store.KindScale:
			if q.Points == 0 {
				q.Points = 5
			} else if q.Points < 2 || q.Points > store.MaxPoints {
				say(at, "aiBadPoints")
			}
			o.Points = q.Points
			for _, end := range []*string{&q.Low, &q.High} {
				if text := strings.Join(strings.Fields(*end), " "); utf8.RuneCountInString(text) > 40 {
					say(at, "aiLongEnd")
				} else {
					*end = text
				}
			}
			o.Low, o.High = q.Low, q.High
		}
		if kind != store.KindQuiz && kind != store.KindTyped {
			q.Seconds, q.Strict = 0, false
		}
		if kind != store.KindChoice && kind != store.KindScale {
			q.LiveResults = false
		}
		if kind != store.KindQuiz {
			q.Correct = nil
		}
		if kind == store.KindQuiz || kind == store.KindTyped {
			quiz = true
		}
		if len(bad) > before {
			continue
		}
		if have != nil && seen[aiKey(kind, q.Question)] {
			known = append(known, at)
			continue
		}
		p, ok := o.poll()
		if !ok || !p.Complete() {
			say(at, "aiBadQuestion")
			continue
		}
		polls = append(polls, p)
	}
	if have != nil && len(bad) == 0 && len(polls) == 0 && len(ev.Questions) > 0 {
		say(0, "aiNothingNew")
	}
	return ev, polls, bad, known
}

// aiOut writes an event in the same format, for an AI to work on. Results
// and answers never go with it.
func aiOut(e store.Event) aiEvent {
	out := aiEvent{Thunderpoll: aiVersion, Title: e.Title, Language: e.Lang, Questions: []aiQuestion{}}
	types := map[string]string{}
	for name, kind := range aiKinds {
		types[kind] = name
	}
	for _, p := range e.Polls {
		kind := p.Kind
		if kind == "" {
			kind = store.KindChoice
		}
		q := aiQuestion{Type: types[kind], Question: p.Question}
		labels := []string{}
		for _, o := range p.Options {
			labels = append(labels, o.Label)
			if o.Correct && kind == store.KindQuiz {
				q.Correct, _ = json.Marshal(o.Label)
			}
		}
		switch kind {
		case store.KindChoice:
			q.Answers, q.LiveResults = labels, p.Live
		case store.KindQuiz:
			q.Answers, q.Seconds, q.Strict = labels, p.Seconds, p.Strict
		case store.KindTyped:
			q.Accepted, q.Seconds, q.Strict = labels, p.Seconds, p.Strict
		case store.KindScale:
			q.Points, q.Low, q.High, q.LiveResults = len(labels), p.Low, p.High, p.Live
		}
		out.Questions = append(out.Questions, q)
	}
	return out
}

func pretty(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	enc.Encode(v)
	return strings.TrimSpace(b.String())
}

// aiPaste reads what a host pasted, or answers with an error.
func aiPaste(w http.ResponseWriter, r *http.Request) (string, bool) {
	var in struct{ Text string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, aiMaxBytes+4096)).Decode(&in); err != nil {
		refuse(w, http.StatusBadRequest, "aiTooLong")
		return "", false
	}
	return in.Text, true
}

func aiReply(w http.ResponseWriter, status int, ev aiEvent, bad []problem, known []int, id int64) {
	if bad == nil {
		bad = []problem{}
	}
	if known == nil {
		known = []int{}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(struct {
		Event    aiEvent   `json:"event"`
		Problems []problem `json:"problems"`
		Known    []int     `json:"known"` // questions the event has already
		ID       int64     `json:"id,omitempty"`
	}{ev, bad, known, id})
}

// aiCheck shows what a paste would make, without saving anything.
func (a *app) aiCheck(w http.ResponseWriter, r *http.Request, user store.User) {
	text, ok := aiPaste(w, r)
	if !ok {
		return
	}
	ev, _, bad, _ := aiRead(text, nil)
	aiReply(w, http.StatusOK, ev, bad, nil, 0)
}

// aiCreate makes a new draft event from a paste.
func (a *app) aiCreate(w http.ResponseWriter, r *http.Request, user store.User) {
	text, ok := aiPaste(w, r)
	if !ok {
		return
	}
	ev, polls, bad, _ := aiRead(text, nil)
	if len(bad) > 0 {
		aiReply(w, http.StatusBadRequest, ev, bad, nil, 0)
		return
	}
	id, err := a.st.CreateEvent(r.Context(), user.ID, ev.Title, ev.Language, polls)
	if err != nil {
		fail(w, err)
		return
	}
	aiReply(w, http.StatusOK, ev, nil, nil, id)
}

// aiAdding reads a paste against the event it would be added to.
func (a *app) aiAdding(w http.ResponseWriter, r *http.Request, e *live.Event) (aiEvent, []store.Poll, []problem, []int, bool) {
	text, ok := aiPaste(w, r)
	if !ok {
		return aiEvent{}, nil, nil, nil, false
	}
	data, err := a.st.LoadEvent(r.Context(), e.ID())
	if err != nil {
		fail(w, err)
		return aiEvent{}, nil, nil, nil, false
	}
	if data.State != store.Draft {
		refuse(w, http.StatusConflict, "aiNotDraft")
		return aiEvent{}, nil, nil, nil, false
	}
	ev, polls, bad, known := aiRead(text, &data)
	return ev, polls, bad, known, true
}

func (a *app) aiCheckAdd(w http.ResponseWriter, r *http.Request, e *live.Event) {
	if ev, _, bad, known, ok := a.aiAdding(w, r, e); ok {
		aiReply(w, http.StatusOK, ev, bad, known, 0)
	}
}

// aiAdd puts pasted questions after an event's own, before it starts.
func (a *app) aiAdd(w http.ResponseWriter, r *http.Request, e *live.Event) {
	ev, polls, bad, known, ok := a.aiAdding(w, r, e)
	if !ok {
		return
	}
	if len(bad) > 0 {
		aiReply(w, http.StatusBadRequest, ev, bad, known, 0)
		return
	}
	err := e.Change(r.Context(), func() error { return a.st.AddPolls(r.Context(), e.ID(), polls) })
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, live.ErrNotNow) {
		refuse(w, http.StatusConflict, "aiNotDraft")
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	aiReply(w, http.StatusOK, ev, nil, known, e.ID())
}

// aiInstructions is what a host gives an AI, with an event to start from when
// they copy one out.
func (a *app) aiInstructions(w http.ResponseWriter, r *http.Request, user store.User) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	io.WriteString(w, instructions(nil))
}

func (a *app) aiCopy(w http.ResponseWriter, r *http.Request, e *live.Event) {
	data, err := a.st.LoadEvent(r.Context(), e.ID())
	if err != nil {
		fail(w, err)
		return
	}
	out := aiOut(data)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	io.WriteString(w, instructions(&out))
}

var aiExample = aiEvent{Thunderpoll: aiVersion, Title: "Staying safe online", Language: "en", Questions: []aiQuestion{
	{Type: "poll", Question: "How often do you change your passwords?", Answers: []string{"Every few months", "Once a year", "Only when asked", "Never"}},
	// The right answer is neither the longest nor the first, as the rules ask.
	{Type: "quiz", Question: "What best protects an account if its password leaks?", Answers: []string{"A longer password", "Two-step sign-in", "A security question", "Changing it monthly"}, Correct: json.RawMessage(`"Two-step sign-in"`), Seconds: 30},
	{Type: "typed", Question: "What do we call an email that tricks you into giving away your password?", Accepted: []string{"phishing", "a phishing email"}, Seconds: 45},
	{Type: "leaderboard"},
	{Type: "scale", Question: "How confident do you feel about spotting a fake email?", Points: 5, Low: "Not at all", High: "Very confident"},
	{Type: "wordcloud", Question: "One word that comes to mind when you hear \"hacker\"?"},
	{Type: "opentext", Question: "What is one thing you will do differently after today?"},
	{Type: "podium"},
}}

func instructions(current *aiEvent) string {
	var b strings.Builder
	b.WriteString(`You are helping me prepare a live event in Thunderpoll, an app for live polls and quizzes. People answer on their phones and the results appear on a big screen.

HOW TO WORK WITH ME
1. Read everything I give you: documents, slides, notes, or just a topic.
2. Reply with ONE short plan and nothing else. The plan says: the event title; the language people will see (English or Arabic); how many questions; and the type of each question, in order. Suggest a good mix for my material, for example a warm-up poll, quiz questions, a leaderboard after a few quiz questions, a word cloud or open text, a scale for feedback, and a podium at the end.
3. If the plan has "quiz" or "typed" questions, end the plan by asking me these two questions about their timer, in plain words:
   a. How many seconds should people get to answer? Suggest 30, and more for long questions.
   b. Should the time limit be strict? Explain: strict means answers stop the moment the timer ends; not strict means the timer is only a guide, and late answers still count until I move on.
   I may answer once for all of them, or name questions that differ. Then end with: "Reply OK, or tell me what to change."
4. Talk to me in the language I write to you in. Do not write the event yet.
5. When I agree, in any words, write the event: ONE code block marked json that contains only the event, in the exact format below. Use my answers for "seconds" and "strict" on every "quiz" and "typed" question; if I did not answer, use 30 seconds and not strict. Outside the code block write only one short line saying it is ready to paste into Thunderpoll.
6. If I ask for changes afterwards, write the whole event again, in a new code block.

STRICT RULES FOR THE EVENT
- Use exactly this format. Never add fields, types or comments of your own, and never leave out a required field.
- Write valid JSON: double quotes, no comments, no trailing commas, nothing before or after the outer { }.
- "thunderpoll" is always 1.
- "language" is "en" or "ar": the language of the big screen. Write the title, every question and every answer in that language.
- Plain text only: no Markdown, no HTML, no line breaks inside text.
- Title: up to 100 characters. Question: up to 200 characters. Answer: up to 100 characters, and the answers to one question must all differ.
- At most `)
	b.WriteString(strconv.Itoa(aiMost))
	b.WriteString(` questions.
- Base the questions on my material. Never make up facts.

QUESTION TYPES
- "poll": an opinion question with no right answer. "answers": 2 to 6 answers. Optional "liveResults": true shows the results while people vote.
- "quiz": one right answer. "answers": 2 to 6 answers. "correct": the exact text of the right answer, copied from "answers". "seconds": time to answer, 5 to 300 (30 suits most questions). Optional "strict": true stops answers when the time is up.
  Fair quiz answers, so nobody can guess without knowing:
  * Make all answers to one question about the same length, with the same level of detail and the same style. The right answer must never stand out as the longest, the most precise, the only one with a qualifier such as "usually", or the only one that repeats words from the question.
  * Every wrong answer must sound believable to someone who does not know. No joke answers, and no "all of the above" or "none of the above".
  * Spread the right answer over different places: across the quiz, it should be first, second, third and so on about equally often, in no pattern.
  * Before writing the event, check every quiz question against these points and rewrite any that fail.
- "typed": people type a short answer, up to 60 characters. "accepted": 1 to 6 answers that count as right, such as other spellings or a word in the other language. "seconds" and "strict" as for "quiz".
- "scale": people choose a number. "points": 2 to 10 (5 suits most questions). Optional "low" and "high": what the lowest and highest number mean, up to 40 characters each. Optional "liveResults" as for "poll".
- "wordcloud": everyone sends a word or two, shown as a cloud. Only "question".
- "opentext": everyone writes a few sentences, up to 200 characters. The host chooses when to show them. Only "question".
- "leaderboard": shows the quiz scores so far. Only "type". Use it only after at least one "quiz" or "typed" question.
- "podium": shows the top three players. Only "type". Use it once, at the end, after the quiz questions.

EXAMPLE, showing every type
` + "```json\n")
	b.WriteString(pretty(aiExample))
	b.WriteString("\n```\n")
	if current != nil {
		b.WriteString("\nMY CURRENT EVENT\nHere is my event as it is now, in the same format. Treat it as the starting point: ask me in one short message what I would like, and suggest what you could add or improve, then wait for my answer. When you write the event, write it whole, keeping the questions I already have word for word unless I ask you to change them.\n```json\n")
		b.WriteString(pretty(current))
		b.WriteString("\n```\n")
	} else {
		b.WriteString("\nNow ask me for my material, or read it if I have already given it to you, and reply with your plan.\n")
	}
	return b.String()
}
