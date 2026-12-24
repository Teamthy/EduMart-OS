package http_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/service"
)

func TestPastPaperYears(t *testing.T) {
	e := newEnv(t, 100_000)
	_, editor := e.person("Emeka", service.RoleEditor)
	_, reviewer := e.person("Rahila", service.RoleReviewer)
	topic := e.topic("government", "basic-concepts")
	if topic == uuid.Nil {
		t.Fatal("no topic")
	}
	years := func() []api.PaperYear {
		t.Helper()
		var d api.ExamSubjectDetail
		r := e.call("GET", "/v1/exams/utme/subjects/government", nil, nil)
		if r.status != 200 {
			t.Fatalf("subject: %d %s", r.status, r.body)
		}
		r.decode(t, &d)
		return d.Years
	}
	write := func(stem string, extra map[string]any, publish bool) uuid.UUID {
		t.Helper()
		body := completeQuestion("government", topic, stem)
		for k, v := range extra {
			body[k] = v
		}
		q := e.createQuestion(editor, body)
		if publish {
			e.move(editor, q.Id, "in_review", "")
			e.move(reviewer, q.Id, "published", "")
		}
		return q.Id
	}

	if y := years(); y == nil || len(y) != 0 {
		t.Fatalf("the seed has no past papers, yet the catalogue lists %+v", y)
	}

	// Stems are mostly random so the duplicate check leaves them alone.
	stem := func(label string) string { return fmt.Sprintf("%s %s %s", label, uuid.NewString(), uuid.NewString()) }
	in2019 := map[uuid.UUID]bool{}
	for range 3 {
		in2019[write(stem("UTME 2019"), map[string]any{"examCode": "utme", "year": 2019}, true)] = true
	}
	write(stem("UTME 2021"), map[string]any{"examCode": "utme", "year": 2021}, true)
	write(stem("Any exam 2021"), map[string]any{"year": 2021}, true)
	write(stem("WASSCE 2018"), map[string]any{"examCode": "wassce", "year": 2018}, true) // another exam's paper
	write(stem("Draft 2017"), map[string]any{"examCode": "utme", "year": 2017}, false)   // not published

	got := years()
	if len(got) != 2 || got[0].Year != 2021 || got[0].PublishedQuestions != 2 || got[1].Year != 2019 || got[1].PublishedQuestions != 3 {
		t.Fatalf("years, newest first: %+v", got)
	}

	// A set for a year holds that year's questions and nothing else.
	me := bearer(token(t, uuid.New(), nil))
	set := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "government", "count": 50, "year": 2019})
	if len(set.Questions) != 3 {
		t.Fatalf("the 2019 set has %d questions", len(set.Questions))
	}
	for _, q := range set.Questions {
		if !in2019[q.Id] || q.Year == nil || *q.Year != 2019 {
			t.Fatalf("a question from outside 2019 is in the set: %+v", q)
		}
	}
	for _, year := range []int{2017, 2018} {
		body := map[string]any{"examCode": "utme", "subjectSlug": "government", "count": 5, "year": year}
		if r := e.call("POST", "/v1/practice-sets", body, me); r.status != 422 {
			t.Fatalf("a set for %d, which the catalogue does not list: %d %s", year, r.status, r.body)
		}
	}
}
