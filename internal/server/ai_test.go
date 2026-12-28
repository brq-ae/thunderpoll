package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"thunderpoll/internal/store"
)

func codes(bad []problem) string {
	var out []string
	for _, p := range bad {
		out = append(out, fmt.Sprintf("%d:%s", p.At, p.Code))
	}
	return strings.Join(out, " ")
}

func TestTheInstructionsExampleIsAccepted(t *testing.T) {
	text := instructions(nil)
	ev, polls, bad, _ := aiRead(text, nil)
	if len(bad) > 0 || len(polls) != len(aiExample.Questions) || ev.Title != aiExample.Title {
		t.Fatalf("the example in the instructions = %s, %d questions", codes(bad), len(polls))
	}
	for name := range aiKinds {
		if !strings.Contains(text, `"type": "`+name+`"`) {
			t.Errorf("the example leaves out %s", name)
		}
	}
}

func TestFindingTheEventInWhatAnAIWrote(t *testing.T) {
	event := `{"thunderpoll":1,"title":"T","language":"ar","questions":[{"type":"wordcloud","question":"كلمة؟"}]}`
	for _, text := range []string{
		event,
		"Here you go!\n```json\n" + event + "\n```\nIt is ready to paste into Thunderpoll.",
		"```" + event + "```",
		"Sure:\n" + event + "\nEnjoy {the event}.",
	} {
		if _, polls, bad, _ := aiRead(text, nil); len(bad) > 0 || len(polls) != 1 {
			t.Errorf("%q = %s", text, codes(bad))
		}
	}
}

func TestPastedProblemsAreNamed(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"no event here", "0:aiNoBlock"},
		{`{"title": "x",}`, "0:aiBrokenJSON"},
		{`{"title": 5, "questions": []}`, "0:aiWrongValue"},
		{`{"thunderpoll": 2, "title": "T", "language": "fr", "questions": []}`, "0:aiNewer 0:aiBadLanguage 0:aiNoQuestions"},
		{`{"title": "T", "language": "en", "questions": [
			{"type": "leaderboard"},
			{"type": "slider", "question": "?"},
			{"type": "quiz", "question": "2+2?", "answers": ["3", "4"], "correct": "5"},
			{"type": "poll", "question": "", "answers": ["a"]},
			{"type": "quiz", "question": "Long", "answers": ["a", "b"], "correct": "a", "seconds": 900},
			{"type": "scale", "question": "S", "points": 11},
			{"type": "poll", "question": "Same", "answers": ["a", " a "]},
			{"type": "podium"}, {"type": "podium"}]}`,
			"1:aiBoardFirst 2:aiBadType 3:aiNoCorrect 4:aiBadQuestion 4:aiFewAnswers 5:aiBadSeconds 6:aiBadPoints 7:aiSameAnswers 9:aiOnePodium"},
	} {
		if _, _, bad, _ := aiRead(c.text, nil); codes(bad) != c.want {
			t.Errorf("%s\n got %s\nwant %s", c.text, codes(bad), c.want)
		}
	}
	// Adding questions needs no title, and leaves out what the event has.
	have := store.Event{Polls: []store.Poll{{Kind: store.KindQuiz, Question: "Old"}, {Kind: store.KindPodium}}}
	_, polls, bad, known := aiRead(`{"questions": [{"type": "quiz", "question": "old", "answers": ["a", "b"], "correct": "a"},
		{"type": "quiz", "question": "Q", "answers": ["a", "b"], "correct": 2}, {"type": "leaderboard"}, {"type": "podium"}]}`, &have)
	if len(bad) > 0 || len(polls) != 2 || !polls[0].Options[1].Correct || fmt.Sprint(known) != "[1 4]" {
		t.Errorf("adding = %s %+v %v", codes(bad), polls, known)
	}
	if _, _, bad, _ = aiRead(`{"questions": [{"type": "podium"}]}`, &have); codes(bad) != "0:aiNothingNew" {
		t.Errorf("nothing new = %s", codes(bad))
	}
}

func TestCreatingCopyingAndAddingFromAI(t *testing.T) {
	srv, _ := running(t)
	host, _ := signIn(t, srv.URL)
	post := func(path string, text string) (int, string) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"text": text})
		code, out, err := host.read("POST", path, "application/json", string(body))
		if err != nil {
			t.Fatal(err)
		}
		return code, out
	}
	example := "```json\n" + pretty(aiExample) + "\n```"
	if code, body := post("/host/ai/check", example); code != 200 || !strings.Contains(body, `"problems":[]`) || strings.Contains(body, `"id"`) {
		t.Errorf("check = %d %s", code, body)
	}
	if code, body := post("/host/ai", `{"title":"","questions":[]}`); code != 400 || !strings.Contains(body, "aiBadTitle") {
		t.Errorf("a bad paste = %d %s", code, body)
	}
	code, body := post("/host/ai", example)
	var made struct{ ID int64 }
	if json.Unmarshal([]byte(body), &made); code != 200 || made.ID == 0 {
		t.Fatalf("create = %d %s", code, body)
	}
	path := fmt.Sprintf("/host/events/%d/ai", made.ID)
	_, copied, _ := host.read("GET", path, "", "")
	if !strings.Contains(copied, "MY CURRENT EVENT") {
		t.Fatalf("copy = %s", copied)
	}
	// What is copied out comes back in unchanged.
	again, polls, bad, _ := aiRead(copied[strings.Index(copied, "MY CURRENT EVENT"):], nil)
	if len(bad) > 0 || pretty(again) != pretty(aiExample) || len(polls) != 8 {
		t.Errorf("round trip = %s\n%s", codes(bad), pretty(again))
	}
	// The AI writes the whole event again, with one question more.
	more := aiExample
	more.Questions = append(append([]aiQuestion{}, aiExample.Questions...), aiQuestion{Type: "opentext", Question: "Anything else?"})
	if code, body = post(path+"/check", pretty(more)); code != 200 || !strings.Contains(body, `"known":[1,2,3,4,5,6,7,8]`) {
		t.Errorf("check before adding = %d %s", code, body)
	}
	if code, body = post(path, pretty(more)); code != 200 {
		t.Errorf("add = %d %s", code, body)
	}
	if _, again, _ := host.read("GET", path, "", ""); strings.Count(again, `"type": "quiz"`) != strings.Count(copied, `"type": "quiz"`) {
		t.Errorf("questions the event had were added again: %s", again)
	}
	_, copied, _ = host.read("GET", path, "", "")
	if !strings.Contains(copied, `"question": "Anything else?"`) || !strings.Contains(copied, `"type": "podium"`) {
		t.Errorf("after adding = %s", copied)
	}
	// The sample event is already running: nothing may be added to it.
	if code, body = post("/host/events/1/ai", `{"questions":[{"type":"opentext","question":"Late?"}]}`); code != 409 || body != "aiNotDraft" {
		t.Errorf("adding to a running event = %d %s", code, body)
	}
	other := newBrowser(srv.URL)
	if code, _, _ := other.read("GET", path, "", ""); code == 200 {
		t.Errorf("someone else copied the event")
	}
}

// The example teaches the AI: its right answers must not give themselves away.
func TestTheExampleQuizIsFair(t *testing.T) {
	for _, q := range aiExample.Questions {
		if q.Type != "quiz" {
			continue
		}
		var right string
		if err := json.Unmarshal(q.Correct, &right); err != nil {
			t.Fatal(err)
		}
		if q.Answers[0] == right {
			t.Errorf("%q: the right answer is first", q.Question)
		}
		for _, a := range q.Answers {
			if a != right && utf8.RuneCountInString(a) >= utf8.RuneCountInString(right) {
				right = "" // another answer is as long or longer
				break
			}
		}
		if right != "" {
			t.Errorf("%q: the right answer is the longest", q.Question)
		}
	}
	if text := instructions(nil); !strings.Contains(text, "about the same length") {
		t.Error("the instructions no longer ask for answers of the same length")
	}
}
