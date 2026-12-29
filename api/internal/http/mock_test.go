package http_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/service"
)

func (e *env) keyOf(question uuid.UUID) (right, wrong uuid.UUID) {
	e.t.Helper()
	return e.correctOption(api.PracticeQuestion{Id: question})
}

func (e *env) startMock(auth map[string]string, body map[string]any) api.MockExam {
	e.t.Helper()
	r := e.call("POST", "/v1/mock-exams", body, auth)
	if r.status != 201 {
		e.t.Fatalf("start mock: %d %s", r.status, r.body)
	}
	assertNoKeys(e.t, r.body)
	if bytes.Contains(r.body, []byte(`"key"`)) {
		e.t.Fatalf("a running mock exam reveals keys: %s", r.body)
	}
	var m api.MockExam
	r.decode(e.t, &m)
	return m
}

func (e *env) saveMock(auth map[string]string, id uuid.UUID, answers ...map[string]any) response {
	e.t.Helper()
	return e.call("PUT", "/v1/mock-exams/"+id.String()+"/answers", map[string]any{"answers": answers}, auth)
}

func (e *env) getMock(auth map[string]string, id uuid.UUID) api.MockExam {
	e.t.Helper()
	r := e.call("GET", "/v1/mock-exams/"+id.String(), nil, auth)
	if r.status != 200 {
		e.t.Fatalf("get mock: %d %s", r.status, r.body)
	}
	var m api.MockExam
	r.decode(e.t, &m)
	return m
}

func TestMockExam(t *testing.T) {
	e := newEnv(t, 100_000)
	sitting := []string{"english-language", "mathematics", "physics", "chemistry"}

	t.Run("the choice of subjects must fit the exam's format", func(t *testing.T) {
		me := bearer(token(t, uuid.New(), nil))
		for name, body := range map[string]map[string]any{
			"two subjects is neither a paper nor a sitting": {"examCode": "utme", "subjectSlugs": []string{"mathematics", "physics"}},
			"a sitting needs the compulsory subject":        {"examCode": "utme", "subjectSlugs": []string{"biology", "mathematics", "physics", "chemistry"}},
			"WASSCE is sat one subject at a time":           {"examCode": "wassce", "subjectSlugs": []string{"mathematics", "physics"}},
			"a subject cannot be chosen twice":              {"examCode": "utme", "subjectSlugs": []string{"physics", "physics"}},
			"the subject must be in the exam":               {"examCode": "utme", "subjectSlugs": []string{"no-such-subject"}},
		} {
			for _, path := range []string{"/v1/mock-exams/plan", "/v1/mock-exams"} {
				if r := e.call("POST", path, body, me); r.status != 422 {
					t.Errorf("%s (%s): got %d %s", name, path, r.status, r.body)
				}
			}
		}
		if r := e.call("POST", "/v1/guest-sessions", nil, nil); r.status == 201 {
			var g api.GuestSession
			r.decode(t, &g)
			if r := e.call("POST", "/v1/mock-exams", map[string]any{"examCode": "utme", "subjectSlugs": []string{"physics"}}, guest(g.Token)); r.status != 401 && r.status != 403 {
				t.Errorf("a guest started a mock exam: %d %s", r.status, r.body)
			}
		}
	})

	t.Run("a shortened sitting is planned, sat, scored on the server and reviewed", func(t *testing.T) {
		me := bearer(token(t, uuid.New(), nil))
		body := map[string]any{"examCode": "utme", "subjectSlugs": sitting}

		r := e.call("POST", "/v1/mock-exams/plan", body, me)
		var plan api.MockPlan
		r.decode(t, &plan)
		// 40 of the format's 180 questions: 7200 s x 40/180 = 1600 s, rounded up to the minute.
		if r.status != 200 || plan.Mode != api.MockModeSitting || !plan.Shortened || plan.QuestionCount != 40 ||
			plan.FullQuestionCount != 180 || plan.DurationSeconds != 1620 || plan.FullDurationSeconds != 7200 || plan.MaxScore != 400 {
			t.Fatalf("plan: %d %s", r.status, r.body)
		}

		reqID := uuid.New()
		body["clientRequestId"] = reqID
		m := e.startMock(me, body)
		if m.Status != api.MockStatusInProgress || m.QuestionCount != 40 || len(m.Questions) != 40 || len(m.Subjects) != 4 ||
			m.DurationSeconds != 1620 || m.RemainingSeconds < 1610 || m.RemainingSeconds > 1620 || m.Score != nil || len(m.Topics) != 0 {
			t.Fatalf("unexpected mock: %+v", m)
		}
		if got := m.DeadlineAt.Sub(m.StartedAt).Seconds(); got < 1619 || got > 1621 {
			t.Fatalf("deadline is %v s after the start", got)
		}
		if again := e.startMock(me, body); again.Id != m.Id {
			t.Fatalf("a repeated start made a second exam: %s then %s", m.Id, again.Id)
		}
		if r := e.call("POST", "/v1/mock-exams", map[string]any{"examCode": "utme", "subjectSlugs": []string{"biology"}}, me); r.status != 409 {
			t.Fatalf("a second exam started while one was running: %d %s", r.status, r.body)
		}

		// Mathematics all right, physics all wrong, chemistry left blank, English one right.
		version := map[uuid.UUID]int{}
		var answers []map[string]any
		var firstEnglish, firstPhysics uuid.UUID
		for _, q := range m.Questions {
			right, wrong := e.keyOf(q.Id)
			switch q.SubjectSlug {
			case "mathematics":
				answers = append(answers, map[string]any{"questionId": q.Id, "optionId": right, "version": 1})
			case "physics":
				if firstPhysics == uuid.Nil {
					firstPhysics = q.Id
				}
				answers = append(answers, map[string]any{"questionId": q.Id, "optionId": wrong, "version": 1})
			case "english-language":
				if firstEnglish == uuid.Nil {
					firstEnglish = q.Id
					// First a wrong answer, then changed to the right one.
					answers = append(answers, map[string]any{"questionId": q.Id, "optionId": wrong, "version": 1})
				}
			}
			version[q.Id] = 1
		}
		r = e.saveMock(me, m.Id, answers...)
		var saved api.MockSaveResult
		r.decode(t, &saved)
		if r.status != 200 || saved.AnsweredCount != 21 {
			t.Fatalf("save: %d %s", r.status, r.body)
		}
		assertNoKeys(t, r.body)
		right, wrong := e.keyOf(firstEnglish)
		if r := e.saveMock(me, m.Id, map[string]any{"questionId": firstEnglish, "optionId": right, "version": 3}); r.status != 200 {
			t.Fatalf("change answer: %d %s", r.status, r.body)
		}
		// A late copy of an older save must not undo the newer one.
		if r := e.saveMock(me, m.Id, map[string]any{"questionId": firstEnglish, "optionId": wrong, "version": 2}); r.status != 200 {
			t.Fatalf("stale save: %d %s", r.status, r.body)
		}
		// Clearing an answer.
		r = e.saveMock(me, m.Id, map[string]any{"questionId": firstPhysics, "version": 2})
		r.decode(t, &saved)
		if r.status != 200 || saved.AnsweredCount != 20 {
			t.Fatalf("clear answer: %d %s", r.status, r.body)
		}
		if r := e.saveMock(me, m.Id, map[string]any{"questionId": uuid.New(), "optionId": right, "version": 1}); r.status != 422 {
			t.Fatalf("answer to a foreign question: %d %s", r.status, r.body)
		}
		if r := e.saveMock(me, m.Id, map[string]any{"questionId": firstPhysics, "optionId": right, "version": 9}); r.status != 422 {
			t.Fatalf("another question's option: %d %s", r.status, r.body)
		}

		mid := e.call("GET", "/v1/mock-exams/"+m.Id.String(), nil, me)
		assertNoKeys(t, mid.body)
		var running api.MockExam
		mid.decode(t, &running)
		if running.AnsweredCount != 20 {
			t.Fatalf("answered %d, want 20", running.AnsweredCount)
		}
		for _, q := range running.Questions {
			if q.Id == firstEnglish && (q.SelectedOptionId == nil || *q.SelectedOptionId != right || q.Version != 3) {
				t.Fatalf("the stale save won: %+v", q)
			}
		}

		other := bearer(token(t, uuid.New(), nil))
		for _, call := range []response{
			e.call("GET", "/v1/mock-exams/"+m.Id.String(), nil, other),
			e.call("POST", "/v1/mock-exams/"+m.Id.String()+"/submit", nil, other),
			e.saveMock(other, m.Id, map[string]any{"questionId": firstEnglish, "optionId": right, "version": 5}),
		} {
			if call.status != 404 {
				t.Fatalf("someone else reached the exam: %d %s", call.status, call.body)
			}
		}

		r = e.call("POST", "/v1/mock-exams/"+m.Id.String()+"/submit", nil, me)
		var done api.MockExam
		r.decode(t, &done)
		if r.status != 200 || done.Status != api.MockStatusSubmitted || done.Score == nil || done.CorrectCount == nil || done.SubmittedAt == nil {
			t.Fatalf("submit: %d %s", r.status, r.body)
		}
		// Mathematics 10/10 = 100, English 1/10 = 10, physics and chemistry 0: 110 of 400.
		if *done.Score != 110 || done.MaxScore != 400 || *done.CorrectCount != 11 {
			t.Fatalf("score %v/%v with %d correct", *done.Score, done.MaxScore, *done.CorrectCount)
		}
		want := map[string]float32{"mathematics": 100, "english-language": 10, "physics": 0, "chemistry": 0}
		for _, s := range done.Subjects {
			if s.Score == nil || *s.Score != want[s.Slug] || s.MaxScore != 100 {
				t.Fatalf("subject %s scored %v", s.Slug, s.Score)
			}
		}
		for _, q := range done.Questions {
			if q.Key == nil || q.Key.Explanation == "" {
				t.Fatalf("question %d has no key after submission", q.Position)
			}
			if q.SubjectSlug == "mathematics" && !q.Key.IsCorrect || q.SubjectSlug == "chemistry" && q.Key.IsCorrect {
				t.Fatalf("question %d marked wrongly: %+v", q.Position, q.Key)
			}
		}
		if len(done.Topics) == 0 {
			t.Fatal("no topic breakdown after submission")
		}
		r = e.call("POST", "/v1/mock-exams/"+m.Id.String()+"/submit", nil, me)
		var again api.MockExam
		r.decode(t, &again)
		if r.status != 200 || *again.Score != *done.Score || !again.SubmittedAt.Equal(*done.SubmittedAt) {
			t.Fatalf("a second submit changed the result: %s", r.body)
		}
		if r := e.saveMock(me, m.Id, map[string]any{"questionId": firstEnglish, "optionId": wrong, "version": 50}); r.status != 409 {
			t.Fatalf("an answer was accepted after submission: %d %s", r.status, r.body)
		}
		// The nine physics questions answered wrongly are waiting in the missed bank.
		if b := e.bank(me, "physics"); b.Missed != 9 {
			t.Fatalf("missed physics questions: %d, want 9", b.Missed)
		}

		r = e.call("GET", "/v1/mock-exams", nil, me)
		var list api.MockExamList
		r.decode(t, &list)
		if r.status != 200 || len(list.Data) != 1 || list.Data[0].Id != m.Id || list.Data[0].Score == nil || len(list.Data[0].SubjectNames) != 4 {
			t.Fatalf("history: %d %s", r.status, r.body)
		}
		// With the first exam closed, another can start.
		e.startMock(me, map[string]any{"examCode": "utme", "subjectSlugs": []string{"biology"}})
	})

	t.Run("the clock is the server's: when time is up the exam is submitted with what was saved", func(t *testing.T) {
		me := bearer(token(t, uuid.New(), nil))
		m := e.startMock(me, map[string]any{"examCode": "wassce", "subjectSlugs": []string{"mathematics"}})
		// 10 of 50 questions of a 90-minute paper: 18 minutes. Marks are one per question.
		if m.Mode != api.MockModeSubject || m.DurationSeconds != 1080 || m.MaxScore != 10 {
			t.Fatalf("unexpected WASSCE paper: %d s, max %v", m.DurationSeconds, m.MaxScore)
		}
		right, _ := e.keyOf(m.Questions[0].Id)
		if r := e.saveMock(me, m.Id, map[string]any{"questionId": m.Questions[0].Id, "optionId": right, "version": 1}); r.status != 200 {
			t.Fatalf("save: %d %s", r.status, r.body)
		}
		if _, err := e.st.Pool().Exec(context.Background(), `UPDATE attempts SET deadline_at = now() - interval '1 minute' WHERE id = $1`, m.Id); err != nil {
			t.Fatal(err)
		}
		right2, _ := e.keyOf(m.Questions[1].Id)
		if r := e.saveMock(me, m.Id, map[string]any{"questionId": m.Questions[1].Id, "optionId": right2, "version": 1}); r.status != 409 {
			t.Fatalf("an answer was accepted after time ran out: %d %s", r.status, r.body)
		}
		done := e.getMock(me, m.Id)
		if done.Status != api.MockStatusAutoSubmitted || done.Score == nil || *done.Score != 1 || *done.CorrectCount != 1 || done.RemainingSeconds != 0 {
			t.Fatalf("auto-submitted exam: status %s score %v", done.Status, done.Score)
		}
		if !done.SubmittedAt.Equal(done.DeadlineAt) {
			t.Fatalf("submitted at %v, deadline %v", done.SubmittedAt, done.DeadlineAt)
		}
	})

	t.Run("the sweep closes exams nobody came back to", func(t *testing.T) {
		me := bearer(token(t, uuid.New(), nil))
		m := e.startMock(me, map[string]any{"examCode": "utme", "subjectSlugs": []string{"chemistry"}})
		running := e.startMock(bearer(token(t, uuid.New(), nil)), map[string]any{"examCode": "utme", "subjectSlugs": []string{"chemistry"}})
		ctx := context.Background()
		if _, err := e.st.Pool().Exec(ctx, `UPDATE attempts SET deadline_at = now() - interval '1 hour' WHERE id = $1`, m.Id); err != nil {
			t.Fatal(err)
		}
		n, err := service.SubmitOverdue(ctx, e.st, 100)
		if err != nil || n != 1 {
			t.Fatalf("sweep closed %d exams, err %v", n, err)
		}
		var status string
		if err := e.st.Pool().QueryRow(ctx, `SELECT status FROM attempts WHERE id = $1`, m.Id).Scan(&status); err != nil || status != "auto_submitted" {
			t.Fatalf("overdue exam is %q, err %v", status, err)
		}
		if err := e.st.Pool().QueryRow(ctx, `SELECT status FROM attempts WHERE id = $1`, running.Id).Scan(&status); err != nil || status != "in_progress" {
			t.Fatalf("an exam with time left is %q, err %v", status, err)
		}
	})
}

// Practice marks one answer at a time and shows the key. A mock exam draws on the same
// questions, so while one runs every way to a key has to be shut, whatever was open before it.
func TestNoAnswersAreShownWhileAMockRuns(t *testing.T) {
	e := newEnv(t, 5000)
	me := bearer(token(t, uuid.New(), nil))
	physics := map[string]any{"examCode": "utme", "subjectSlug": "physics", "count": 3}
	paper := map[string]any{"examCode": "utme", "subjectSlugs": []string{"physics"}}

	before := e.newSet(me, physics)
	right, _ := e.correctOption(before.Questions[0])
	e.answer(me, before.Id, before.Questions[0].Id, right)
	first := e.startMock(me, paper)
	if r := e.call("POST", "/v1/mock-exams/"+first.Id.String()+"/submit", nil, me); r.status != 200 {
		t.Fatalf("submit: %d %s", r.status, r.body)
	}
	running := e.startMock(me, paper)

	set := "/v1/practice-sets/" + before.Id.String()
	q := before.Questions[1]
	attempts := map[string]func() response{
		"a new set": func() response { return e.call("POST", "/v1/practice-sets", physics, me) },
		"a set from saved": func() response {
			return e.call("POST", "/v1/practice-sets", map[string]any{"examCode": "utme", "subjectSlug": "physics", "count": 3, "source": "bookmarks"}, me)
		},
		"answering an open set": func() response {
			return e.call("POST", set+"/answers", map[string]any{"questionId": q.Id, "optionId": q.Options[0].Id}, me)
		},
		"reading an open set":   func() response { return e.call("GET", set, nil, me) },
		"finishing an open set": func() response { return e.call("POST", set+"/finish", nil, me) },
		"an earlier mock":       func() response { return e.call("GET", "/v1/mock-exams/"+first.Id.String(), nil, me) },
		"submitting it again":   func() response { return e.call("POST", "/v1/mock-exams/"+first.Id.String()+"/submit", nil, me) },
	}
	refused := func(when string) {
		t.Helper()
		for name, try := range attempts {
			r := try()
			if r.status != 409 || !bytes.Contains(r.body, []byte("mock_running")) {
				t.Errorf("%s, %s: %d %s", when, name, r.status, r.body)
			}
			assertNoKeys(t, r.body)
		}
	}
	refused("while the clock runs")

	// A save is still accepted for a few seconds after the bell, so the answers stay shut too.
	if _, err := e.st.Pool().Exec(t.Context(), `UPDATE attempts SET deadline_at = now() - interval '1 second' WHERE id = $1`, running.Id); err != nil {
		t.Fatal(err)
	}
	refused("just after the bell")
	if r := e.call("GET", "/v1/mock-exams/"+running.Id.String(), nil, me); r.status != 200 {
		t.Fatalf("the running exam itself: %d %s", r.status, r.body)
	}

	if r := e.call("POST", "/v1/mock-exams/"+running.Id.String()+"/submit", nil, me); r.status != 200 {
		t.Fatalf("submit: %d %s", r.status, r.body)
	}
	for _, name := range []string{"reading an open set", "answering an open set", "an earlier mock"} {
		if r := attempts[name](); r.status != 200 {
			t.Errorf("once it is over, %s: %d %s", name, r.status, r.body)
		}
	}
}

func TestOnlyAQuestionTheStudentHasMetCanBeSaved(t *testing.T) {
	e := newEnv(t, 5000)
	set := e.newSet(bearer(token(t, uuid.New(), nil)), map[string]any{"examCode": "utme", "subjectSlug": "physics", "count": 1})
	stranger := bearer(token(t, uuid.New(), nil))
	if r := e.call("PUT", "/v1/bookmarks/"+set.Questions[0].Id.String(), nil, stranger); r.status != 404 {
		t.Fatalf("saved a question never served: %d", r.status)
	}
}
