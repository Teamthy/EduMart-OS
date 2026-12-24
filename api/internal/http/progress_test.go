package http_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/http/api"
)

func (e *env) progress(auth map[string]string) api.Progress {
	e.t.Helper()
	r := e.call("GET", "/v1/me/progress", nil, auth)
	if r.status != 200 {
		e.t.Fatalf("get progress: %d %s", r.status, r.body)
	}
	assertNoKeys(e.t, r.body)
	var p api.Progress
	r.decode(e.t, &p)
	return p
}

func TestProgress(t *testing.T) {
	e := newEnv(t, 100_000)
	maths := map[string]any{"examCode": "utme", "subjectSlug": "mathematics", "count": 10}

	t.Run("a new student sees zeros, fourteen empty days and is told to start", func(t *testing.T) {
		p := e.progress(bearer(token(t, uuid.New(), nil)))
		if p.Totals.QuestionsAnswered != 0 || p.Totals.CorrectAnswers != 0 || p.Totals.PracticeSetsFinished != 0 || p.Totals.MockExamsFinished != 0 {
			t.Fatalf("totals: %+v", p.Totals)
		}
		if p.Streak.CurrentDays != 0 || p.Streak.LongestDays != 0 || p.Streak.AnsweredToday != 0 {
			t.Fatalf("streak: %+v", p.Streak)
		}
		if len(p.Activity) != 14 {
			t.Fatalf("activity has %d days", len(p.Activity))
		}
		// The last day is today in Lagos, which is never more than a day from the UTC date.
		last := p.Activity[13].Day.Time
		if d := time.Since(last); d < -24*time.Hour || d > 48*time.Hour {
			t.Fatalf("activity ends on %s", last)
		}
		for i := 1; i < len(p.Activity); i++ {
			if p.Activity[i].Day.Sub(p.Activity[i-1].Day.Time) != 24*time.Hour || p.Activity[i].QuestionsAnswered != 0 {
				t.Fatalf("activity is not one empty entry per day: %+v", p.Activity)
			}
		}
		if len(p.Subjects) != 0 || len(p.WeakTopics) != 0 || len(p.RecentMocks) != 0 || p.Next.Kind != "start" {
			t.Fatalf("lists or next step: %+v", p)
		}
	})

	t.Run("it is for signed-in students only", func(t *testing.T) {
		if r := e.call("GET", "/v1/me/progress", nil, nil); r.status != 401 {
			t.Fatalf("no credentials: %d", r.status)
		}
		var g api.GuestSession
		e.call("POST", "/v1/guest-sessions", nil, nil).decode(t, &g)
		if r := e.call("GET", "/v1/me/progress", nil, guest(g.Token)); r.status != 401 {
			t.Fatalf("a guest token: %d", r.status)
		}
	})

	t.Run("answers move the totals, the streak, the subject, weak topics and the next step", func(t *testing.T) {
		me := bearer(token(t, uuid.New(), nil))
		other := bearer(token(t, uuid.New(), nil))
		set := e.newSet(me, maths)

		// Three answers in: two wrong, one right. The set is unfinished, so that comes next.
		for i, q := range set.Questions[:3] {
			right, wrong := e.correctOption(q)
			pick := wrong
			if i == 2 {
				pick = right
			}
			e.answer(me, set.Id, q.Id, pick)
		}
		p := e.progress(me)
		if p.Totals.QuestionsAnswered != 3 || p.Totals.CorrectAnswers != 1 || p.Totals.PracticeSetsFinished != 0 {
			t.Fatalf("totals after three answers: %+v", p.Totals)
		}
		if p.Streak.CurrentDays != 1 || p.Streak.LongestDays != 1 || p.Streak.AnsweredToday != 3 || p.Activity[13].QuestionsAnswered != 3 {
			t.Fatalf("streak after three answers: %+v, today %+v", p.Streak, p.Activity[13])
		}
		if len(p.Subjects) != 1 {
			t.Fatalf("subjects: %+v", p.Subjects)
		}
		if s := p.Subjects[0]; s.SubjectSlug != "mathematics" || s.ExamCode != "utme" || s.SubjectName == "" || s.Attempted != 3 || s.Correct != 1 || s.Missed != 2 {
			t.Fatalf("subject: %+v", s)
		}
		if n := p.Next; n.Kind != "resume_practice" || n.SetId == nil || *n.SetId != set.Id || n.Count == nil || *n.Count != 7 || n.SubjectName == nil {
			t.Fatalf("next step with a set open: %+v", n)
		}

		// The rest wrong, and the set finished: nine missed questions are worth going over.
		for _, q := range set.Questions[3:] {
			_, wrong := e.correctOption(q)
			e.answer(me, set.Id, q.Id, wrong)
		}
		if r := e.call("POST", "/v1/practice-sets/"+set.Id.String()+"/finish", nil, me); r.status != 200 {
			t.Fatalf("finish: %d %s", r.status, r.body)
		}
		p = e.progress(me)
		if p.Totals.QuestionsAnswered != 10 || p.Totals.CorrectAnswers != 1 || p.Totals.PracticeSetsFinished != 1 {
			t.Fatalf("totals after the set: %+v", p.Totals)
		}
		if n := p.Next; n.Kind != "missed" || n.SubjectSlug == nil || *n.SubjectSlug != "mathematics" || n.Count == nil || *n.Count != 9 || n.SetId != nil {
			t.Fatalf("next step with nine missed: %+v", n)
		}

		// Weak topics are exactly the set's topics with three or more answers and under 60% right.
		want := map[uuid.UUID]bool{}
		for _, ts := range set.Topics {
			correct := 0
			for _, q := range set.Questions[2:3] {
				if q.TopicId == ts.TopicId {
					correct = 1
				}
			}
			if ts.Total >= 3 && correct*100 < ts.Total*60 {
				want[ts.TopicId] = true
			}
		}
		if len(want) > 5 {
			t.Fatalf("the seed spreads ten questions over %d weak topics; this test assumes at most five", len(want))
		}
		if len(p.WeakTopics) != len(want) {
			t.Fatalf("weak topics: got %+v, want %d of them", p.WeakTopics, len(want))
		}
		for i, w := range p.WeakTopics {
			if !want[w.TopicId] || w.SubjectSlug != "mathematics" || w.ExamCode != "utme" || w.TopicName == "" || w.Attempted < 3 || w.Correct*100 >= w.Attempted*60 {
				t.Fatalf("weak topic: %+v", w)
			}
			if i > 0 {
				prev := p.WeakTopics[i-1]
				if prev.Correct*w.Attempted > w.Correct*prev.Attempted {
					t.Fatalf("weak topics are not weakest first: %+v", p.WeakTopics)
				}
			}
		}

		// Nobody else sees any of it.
		if o := e.progress(other); o.Totals.QuestionsAnswered != 0 || len(o.Subjects) != 0 || o.Next.Kind != "start" {
			t.Fatalf("another student sees this one's progress: %+v", o)
		}
	})

	t.Run("a subject outside the student's exam is named by an exam that has it", func(t *testing.T) {
		id := uuid.New()
		me := bearer(token(t, id, nil))
		if r := e.call("PATCH", "/v1/me", map[string]any{"targetExam": "utme"}, me); r.status != 200 {
			t.Fatalf("set exam: %d %s", r.status, r.body)
		}
		set := e.newSet(me, map[string]any{"examCode": "wassce", "subjectSlug": "civic-education", "count": 2})
		right, _ := e.correctOption(set.Questions[0])
		e.answer(me, set.Id, set.Questions[0].Id, right)
		p := e.progress(me)
		if len(p.Subjects) != 1 || p.Subjects[0].ExamCode != "wassce" || p.Subjects[0].SubjectSlug != "civic-education" || p.Subjects[0].Correct != 1 {
			t.Fatalf("subjects: %+v", p.Subjects)
		}
	})

	t.Run("start names one of the student's own subjects, the unpractised one first", func(t *testing.T) {
		me := bearer(token(t, uuid.New(), nil))
		var list api.ExamSubjectList
		e.call("GET", "/v1/exams/utme/subjects", nil, nil).decode(t, &list)
		ids := map[string]uuid.UUID{}
		for _, s := range list.Data {
			ids[s.Slug] = s.Id
		}
		body := map[string]any{"targetExam": "utme", "subjectIds": []uuid.UUID{ids["english-language"], ids["physics"]}}
		if r := e.call("PATCH", "/v1/me", body, me); r.status != 200 {
			t.Fatalf("choose subjects: %d %s", r.status, r.body)
		}
		if n := e.progress(me).Next; n.Kind != "start" || n.SubjectSlug == nil || *n.SubjectSlug != "english-language" || n.ExamCode == nil || *n.ExamCode != "utme" {
			t.Fatalf("first suggestion: %+v", n)
		}
		// One right answer in English, set closed: nothing is weak or missed, so on to Physics.
		set := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "english-language", "count": 1})
		right, _ := e.correctOption(set.Questions[0])
		e.answer(me, set.Id, set.Questions[0].Id, right)
		e.call("POST", "/v1/practice-sets/"+set.Id.String()+"/finish", nil, me)
		if n := e.progress(me).Next; n.Kind != "start" || n.SubjectSlug == nil || *n.SubjectSlug != "physics" || n.SubjectName == nil {
			t.Fatalf("second suggestion: %+v", n)
		}
	})

	t.Run("a claimed guest trial counts from the day it was done", func(t *testing.T) {
		var g api.GuestSession
		e.call("POST", "/v1/guest-sessions", nil, nil).decode(t, &g)
		set := e.newSet(guest(g.Token), maths)
		for _, q := range set.Questions[:2] {
			right, _ := e.correctOption(q)
			e.answer(guest(g.Token), set.Id, q.Id, right)
		}
		me := bearer(token(t, uuid.New(), nil))
		if r := e.call("POST", "/v1/me/claim-guest", map[string]any{"token": g.Token}, me); r.status != 200 {
			t.Fatalf("claim: %d %s", r.status, r.body)
		}
		p := e.progress(me)
		if p.Totals.QuestionsAnswered != 2 || p.Totals.CorrectAnswers != 2 || p.Streak.CurrentDays != 1 || p.Streak.AnsweredToday != 2 {
			t.Fatalf("after claiming a trial: totals %+v streak %+v", p.Totals, p.Streak)
		}
		if n := p.Next; n.Kind != "resume_practice" || n.SetId == nil || *n.SetId != set.Id {
			t.Fatalf("next step after claiming: %+v", n)
		}
	})

	t.Run("a running mock exam comes first, and a finished one joins the trend", func(t *testing.T) {
		me := bearer(token(t, uuid.New(), nil))
		e.newSet(me, maths) // an open practice set, which the exam outranks
		m := e.startMock(me, map[string]any{"examCode": "utme", "subjectSlugs": []string{"physics"}})
		if n := e.progress(me).Next; n.Kind != "resume_mock" || n.MockId == nil || *n.MockId != m.Id {
			t.Fatalf("next step with an exam running: %+v", n)
		}
		right, _ := e.keyOf(m.Questions[0].Id)
		if r := e.saveMock(me, m.Id, map[string]any{"questionId": m.Questions[0].Id, "optionId": right, "version": 1}); r.status != 200 {
			t.Fatalf("save: %d %s", r.status, r.body)
		}
		if r := e.call("POST", "/v1/mock-exams/"+m.Id.String()+"/submit", nil, me); r.status != 200 {
			t.Fatalf("submit: %d %s", r.status, r.body)
		}
		p := e.progress(me)
		if p.Totals.MockExamsFinished != 1 || p.Totals.QuestionsAnswered != 1 || p.Totals.CorrectAnswers != 1 {
			t.Fatalf("totals after a mock: %+v", p.Totals)
		}
		if len(p.RecentMocks) != 1 {
			t.Fatalf("recent mocks: %+v", p.RecentMocks)
		}
		if got := p.RecentMocks[0]; got.Id != m.Id || got.MaxScore <= 0 || got.Score <= 0 || got.Score > got.MaxScore || len(got.SubjectNames) != 1 || got.ExamCode != "utme" {
			t.Fatalf("mock score: %+v", got)
		}
		if p.Next.Kind != "resume_practice" {
			t.Fatalf("next step once the exam is over: %+v", p.Next)
		}
	})
}
