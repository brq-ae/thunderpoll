package server

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"thunderpoll/internal/live"
)

// download gives the results as a spreadsheet file. It starts with a byte
// order mark, so Excel reads Arabic correctly.
func (a *app) download(w http.ResponseWriter, r *http.Request, e *live.Event) {
	sum, err := e.Results(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	ar := e.Lang() == "ar"
	say := func(en, arabic string) string {
		if ar {
			return arabic
		}
		return en
	}
	var b bytes.Buffer
	b.WriteString("\ufeff")
	out := csv.NewWriter(&b)
	row := func(cells ...string) {
		for i, c := range cells {
			cells[i] = safe(c)
		}
		out.Write(cells)
	}
	row(say("Question", "السؤال"), say("Type", "النوع"), say("Answer", "الإجابة"), say("People", "العدد"), "%")
	kinds := map[string][2]string{
		"": {"Poll", "استطلاع"}, "quiz": {"Quiz", "مسابقة"}, "typed": {"Typed quiz", "مسابقة كتابية"},
		"scale": {"Scale", "مقياس"}, "cloud": {"Word cloud", "سحابة كلمات"},
		"text": {"Open text", "إجابات مكتوبة"},
	}
	for _, q := range sum.Questions {
		kind := say(kinds[q.Kind][0], kinds[q.Kind][1])
		share := func(n int) string {
			if q.Total == 0 {
				return "0"
			}
			return strconv.Itoa((n*100 + q.Total/2) / q.Total)
		}
		switch {
		case q.Cancelled:
			row(q.Question, kind, say("(not counted)", "(لا يُحتسب)"), strconv.Itoa(q.Total), "")
		case q.Words != nil:
			for _, w := range q.Words {
				row(q.Question, kind, w.Text, strconv.Itoa(w.N), share(w.N))
			}
		case q.Accepted != nil:
			row(q.Question, kind, strings.Join(q.Accepted, " / ")+" ✓", strconv.Itoa(q.Right), share(q.Right))
			row(q.Question, kind, say("(other answers)", "(إجابات أخرى)"), strconv.Itoa(q.Total-q.Right), share(q.Total-q.Right))
		default:
			for i, o := range q.Options {
				label := o.Label
				if q.Kind == "scale" {
					label = o.Letter
				}
				if o.ID == q.Correct && q.Correct != 0 {
					label += " ✓"
				}
				row(q.Question, kind, label, strconv.Itoa(q.Results[i]), share(q.Results[i]))
			}
		}
		if len(q.Words) == 0 && q.Total == 0 {
			row(q.Question, kind, say("(no answers)", "(لا إجابات)"), "0", "")
		}
	}
	if len(sum.Winners) > 0 {
		row()
		row(say("Quiz winners", "الفائزون بالمسابقة"), say("Place", "المركز"), say("Name", "الاسم"), say("Points", "النقاط"))
		for _, p := range sum.Winners {
			row("", strconv.Itoa(p.Place), p.Name, strconv.Itoa(p.Score))
		}
	}
	if len(sum.Asked) > 0 {
		row()
		row(say("Audience questions", "أسئلة الجمهور"), say("Name", "الاسم"), say("Likes", "الإعجابات"))
		for _, q := range sum.Asked {
			row(q.Text, q.Name, strconv.Itoa(q.Likes))
		}
	}
	out.Flush()
	name := fmt.Sprintf("%s %s.csv", e.Title(), time.Now().Format("2006-01-02"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=\"results.csv\"; filename*=UTF-8''"+url.PathEscape(name))
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b.Bytes())
}

// safe stops a spreadsheet from running what someone typed as a formula.
func safe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
