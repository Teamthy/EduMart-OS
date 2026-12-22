package http_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/seed"
	seeddata "github.com/teamthy/edumart/api/seed"
)

// keyWords are JSON field names that reveal an answer. None may appear for a question the
// student has not answered yet.
var keyWords = []string{`"correctOptionId"`, `"explanation"`, `"isCorrect"`, `"result"`, `"is_correct"`}

func assertNoKeys(t *testing.T, body []byte) {
	t.Helper()
	for _, w := range keyWords {
		if bytes.Contains(body, []byte(w)) {
			t.Fatalf("response reveals an answer key (%s) before any answer: %s", w, body)
		}
	}
}

func guest(tok string) map[string]string { return map[string]string{"X-Guest-Token": tok} }

// correctOption looks the key up in the database, the way no client can.
func (e *env) correctOption(q api.PracticeQuestion) (right, wrong uuid.UUID) {
	e.t.Helper()
	rows, err := e.st.GetOptionsWithKeys(context.Background(), []uuid.UUID{q.Id})
	if err != nil {
		e.t.Fatal(err)
	}
	for _, r := range rows {
		if r.IsCorrect {
			right = r.ID
		} else {
			wrong = r.ID
		}
	}
	if right == uuid.Nil || wrong == uuid.Nil {
		e.t.Fatalf("question %s has no usable options", q.Id)
	}
	return right, wrong
}

func (e *env) newSet(auth map[string]string, body map[string]any) api.PracticeSet {
	e.t.Helper()
	r := e.call("POST", "/v1/practice-sets", body, auth)
	if r.status != 201 {
		e.t.Fatalf("create set: %d %s", r.status, r.body)
	}
	assertNoKeys(e.t, r.body)
	var set api.PracticeSet
	r.decode(e.t, &set)
	return set
}

func (e *env) answer(auth map[string]string, set, question, option uuid.UUID) api.PracticeAnswerResult {
	e.t.Helper()
	r := e.call("POST", "/v1/practice-sets/"+set.String()+"/answers",
		map[string]any{"questionId": question, "optionId": option, "timeSpentMs": 4200}, auth)
	if r.status != 200 {
		e.t.Fatalf("answer: %d %s", r.status, r.body)
	}
	var out api.PracticeAnswerResult
	r.decode(e.t, &out)
	return out
}

func (e *env) bank(auth map[string]string, subject string) api.StudyBank {
	e.t.Helper()
	r := e.call("GET", "/v1/me/study-bank?examCode=utme&subjectSlug="+subject, nil, auth)
	if r.status != 200 {
		e.t.Fatalf("study bank: %d %s", r.status, r.body)
	}
	var b api.StudyBank
	r.decode(e.t, &b)
	return b
}

func TestPractice(t *testing.T) {
	e := newEnv(t, 100_000)
	maths := map[string]any{"examCode": "utme", "subjectSlug": "mathematics", "count": 10}

	t.Run("a set never carries keys until a question is answered, then only that one", func(t *testing.T) {
		me := bearer(token(t, uuid.New(), nil))
		set := e.newSet(me, maths)
		if set.QuestionCount != 10 || len(set.Questions) != 10 || set.Status != "in_progress" {
			t.Fatalf("unexpected set: %d questions, status %s", len(set.Questions), set.Status)
		}
		for i, q := range set.Questions {
			if q.Position != i+1 || len(q.Options) != 4 || !q.IsSample || q.TopicName == "" {
				t.Fatalf("question %d is malformed: %+v", i, q)
			}
		}
		q1, q2 := set.Questions[0], set.Questions[1]
		right1, wrong1 := e.correctOption(q1)

		got := e.answer(me, set.Id, q1.Id, wrong1)
		if got.Result.IsCorrect || got.Result.CorrectOptionId != right1 || got.Result.SelectedOptionId != wrong1 || got.Result.Explanation == "" {
			t.Fatalf("wrong answer was marked badly: %+v", got)
		}
		if got.AnsweredCount != 1 || got.CorrectCount != 0 || got.QuestionCount != 10 {
			t.Fatalf("counts after one wrong answer: %+v", got)
		}

		// The first answer is final: a retry, even with the right option, changes nothing.
		again := e.answer(me, set.Id, q1.Id, right1)
		if again.Result.IsCorrect || again.Result.SelectedOptionId != wrong1 || again.AnsweredCount != 1 {
			t.Fatalf("a repeated answer changed the result: %+v", again)
		}

		// An option from another question is refused.
		right2, _ := e.correctOption(q2)
		r := e.call("POST", "/v1/practice-sets/"+set.Id.String()+"/answers", map[string]any{"questionId": q1.Id, "optionId": right2}, me)
		if r.status != 200 { // q1 is already answered, so this is still the stored result
			t.Fatalf("repeat with a foreign option: %d", r.status)
		}
		r = e.call("POST", "/v1/practice-sets/"+set.Id.String()+"/answers", map[string]any{"questionId": q2.Id, "optionId": right1}, me)
		if r.status != 422 || r.errorCode(t) != "validation_failed" {
			t.Fatalf("an option from another question was accepted: %d %s", r.status, r.body)
		}
		r = e.call("POST", "/v1/practice-sets/"+set.Id.String()+"/answers", map[string]any{"questionId": uuid.New(), "optionId": right1}, me)
		if r.status != 422 {
			t.Fatalf("a question outside the set was accepted: %d", r.status)
		}

		// Resuming: the set comes back with one result and nine questions still sealed.
		r = e.call("GET", "/v1/practice-sets/"+set.Id.String(), nil, me)
		if r.status != 200 {
			t.Fatalf("get set: %d", r.status)
		}
		if n := bytes.Count(r.body, []byte(`"explanation"`)); n != 1 {
			t.Fatalf("expected exactly one explanation in a set with one answer, found %d", n)
		}
		var resumed api.PracticeSet
		r.decode(t, &resumed)
		if resumed.AnsweredCount != 1 || resumed.Questions[0].Result == nil || resumed.Questions[1].Result != nil {
			t.Fatalf("resumed set is wrong: answered=%d", resumed.AnsweredCount)
		}
		if resumed.Questions[1].Id != q2.Id {
			t.Fatal("the order of questions changed between requests")
		}

		r = e.call("GET", "/v1/practice-sets?status=in_progress", nil, me)
		var list api.PracticeSetList
		r.decode(t, &list)
		if len(list.Data) != 1 || list.Data[0].Id != set.Id || list.Data[0].AnsweredCount != 1 || list.Data[0].SubjectSlug != "mathematics" {
			t.Fatalf("unfinished sets: %s", r.body)
		}

		if ok := e.answer(me, set.Id, q2.Id, right2); !ok.Result.IsCorrect || ok.CorrectCount != 1 {
			t.Fatalf("right answer was marked badly: %+v", ok)
		}

		r = e.call("POST", "/v1/practice-sets/"+set.Id.String()+"/finish", nil, me)
		var done api.PracticeSet
		r.decode(t, &done)
		if r.status != 200 || done.Status != "submitted" || done.FinishedAt == nil || done.AnsweredCount != 2 || done.CorrectCount != 1 {
			t.Fatalf("finish: %d %+v", r.status, done.Status)
		}
		total := 0
		for _, ts := range done.Topics {
			total += ts.Total
		}
		if total != 10 {
			t.Fatalf("topic scores cover %d questions, want 10", total)
		}
		// Unanswered questions stay sealed even after finishing.
		if n := bytes.Count(r.body, []byte(`"explanation"`)); n != 2 {
			t.Fatalf("a finished set revealed %d explanations for 2 answers", n)
		}
		if r2 := e.call("POST", "/v1/practice-sets/"+set.Id.String()+"/finish", nil, me); r2.status != 200 || !bytes.Equal(r2.body, r.body) {
			t.Fatalf("finishing twice gave a different answer")
		}
		q3 := set.Questions[2]
		right3, _ := e.correctOption(q3)
		r = e.call("POST", "/v1/practice-sets/"+set.Id.String()+"/answers", map[string]any{"questionId": q3.Id, "optionId": right3}, me)
		if r.status != 409 || r.errorCode(t) != "conflict" {
			t.Fatalf("a finished set accepted a new answer: %d", r.status)
		}
		if r := e.call("POST", "/v1/practice-sets/"+set.Id.String()+"/answers", map[string]any{"questionId": q1.Id, "optionId": wrong1}, me); r.status != 200 {
			t.Fatalf("a retried answer after finishing should still return the stored result: %d", r.status)
		}
	})

	t.Run("missed questions return until answered correctly twice in a row", func(t *testing.T) {
		me := bearer(token(t, uuid.New(), nil))
		set := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "physics", "count": 3})
		q := set.Questions[0]
		right, wrong := e.correctOption(q)
		e.answer(me, set.Id, q.Id, wrong)
		if b := e.bank(me, "physics"); b.Missed != 1 {
			t.Fatalf("missed after one wrong answer: %d", b.Missed)
		}
		for round, wantMissed := range []int{1, 0} {
			s := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "physics", "count": 10, "source": "missed"})
			if len(s.Questions) != 1 || s.Questions[0].Id != q.Id {
				t.Fatalf("round %d: the missed set should hold exactly the missed question", round)
			}
			e.answer(me, s.Id, q.Id, right)
			if b := e.bank(me, "physics"); b.Missed != wantMissed {
				t.Fatalf("round %d: missed = %d, want %d", round, b.Missed, wantMissed)
			}
		}
		r := e.call("POST", "/v1/practice-sets", map[string]any{"examCode": "utme", "subjectSlug": "physics", "count": 5, "source": "missed"}, me)
		if r.status != 422 {
			t.Fatalf("an empty missed bank should not build a set: %d", r.status)
		}
		// A wrong answer after one right one starts the count again.
		s := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "chemistry", "count": 1})
		cq := s.Questions[0]
		cRight, cWrong := e.correctOption(cq)
		e.answer(me, s.Id, cq.Id, cWrong)
		for _, opt := range []uuid.UUID{cRight, cWrong, cRight} {
			m := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "chemistry", "count": 1, "source": "missed"})
			e.answer(me, m.Id, cq.Id, opt)
		}
		if b := e.bank(me, "chemistry"); b.Missed != 1 {
			t.Fatalf("right, wrong, right should leave the question in the bank; missed = %d", b.Missed)
		}
	})

	t.Run("bookmarks", func(t *testing.T) {
		me := bearer(token(t, uuid.New(), nil))
		set := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "biology", "count": 4})
		q := set.Questions[2]
		for range 2 { // saving twice is the same as saving once
			if r := e.call("PUT", "/v1/bookmarks/"+q.Id.String(), nil, me); r.status != 204 {
				t.Fatalf("save: %d %s", r.status, r.body)
			}
		}
		if b := e.bank(me, "biology"); b.Bookmarked != 1 {
			t.Fatalf("bookmarked = %d", b.Bookmarked)
		}
		var again api.PracticeSet
		e.call("GET", "/v1/practice-sets/"+set.Id.String(), nil, me).decode(t, &again)
		if !again.Questions[2].Bookmarked || again.Questions[0].Bookmarked {
			t.Fatal("the saved flag is on the wrong question")
		}
		saved := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "biology", "count": 10, "source": "bookmarks"})
		if len(saved.Questions) != 1 || saved.Questions[0].Id != q.Id {
			t.Fatal("a set from saved questions should hold exactly the saved question")
		}
		if r := e.call("DELETE", "/v1/bookmarks/"+q.Id.String(), nil, me); r.status != 204 {
			t.Fatalf("remove: %d", r.status)
		}
		if b := e.bank(me, "biology"); b.Bookmarked != 0 {
			t.Fatalf("bookmarked after removal = %d", b.Bookmarked)
		}
		if r := e.call("PUT", "/v1/bookmarks/"+uuid.NewString(), nil, me); r.status != 404 {
			t.Fatalf("saving a question that does not exist: %d", r.status)
		}
	})

	t.Run("a set belongs to one student", func(t *testing.T) {
		owner, other := bearer(token(t, uuid.New(), nil)), bearer(token(t, uuid.New(), nil))
		set := e.newSet(owner, maths)
		right, _ := e.correctOption(set.Questions[0])
		path := "/v1/practice-sets/" + set.Id.String()
		for name, r := range map[string]response{
			"get":    e.call("GET", path, nil, other),
			"answer": e.call("POST", path+"/answers", map[string]any{"questionId": set.Questions[0].Id, "optionId": right}, other),
			"finish": e.call("POST", path+"/finish", nil, other),
		} {
			if r.status != 404 || r.errorCode(t) != "not_found" {
				t.Fatalf("%s on another student's set: %d %s", name, r.status, r.body)
			}
		}
		if r := e.call("GET", path, nil, nil); r.status != 401 {
			t.Fatalf("no credentials: %d", r.status)
		}
		var mine api.PracticeSet
		e.call("GET", path, nil, owner).decode(t, &mine)
		if mine.AnsweredCount != 0 || mine.Status != "in_progress" {
			t.Fatal("another student changed the set")
		}
	})

	t.Run("a repeated create request returns the same set", func(t *testing.T) {
		me := bearer(token(t, uuid.New(), nil))
		body := map[string]any{"examCode": "utme", "subjectSlug": "mathematics", "count": 5, "clientRequestId": uuid.New()}
		a, b := e.newSet(me, body), e.newSet(me, body)
		if a.Id != b.Id {
			t.Fatal("the same clientRequestId created two sets")
		}
		c := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "mathematics", "count": 5})
		if c.Id == a.Id {
			t.Fatal("a request without clientRequestId reused a set")
		}
	})

	t.Run("requests that cannot build a set are refused with a reason", func(t *testing.T) {
		me := bearer(token(t, uuid.New(), nil))
		var physics api.ExamSubjectDetail
		e.call("GET", "/v1/exams/utme/subjects/physics", nil, nil).decode(t, &physics)
		for name, body := range map[string]map[string]any{
			"zero questions":             {"examCode": "utme", "subjectSlug": "mathematics", "count": 0},
			"too many questions":         {"examCode": "utme", "subjectSlug": "mathematics", "count": 51},
			"unknown subject":            {"examCode": "utme", "subjectSlug": "astrology", "count": 5},
			"unknown exam":               {"examCode": "gcse", "subjectSlug": "mathematics", "count": 5},
			"topic from another subject": {"examCode": "utme", "subjectSlug": "mathematics", "count": 5, "topicIds": []any{physics.Topics[0].Id}},
			"a year with no questions":   {"examCode": "utme", "subjectSlug": "mathematics", "count": 5, "year": 2019},
			"unknown field":              {"examCode": "utme", "subjectSlug": "mathematics", "count": 5, "revealAnswers": true},
		} {
			if r := e.call("POST", "/v1/practice-sets", body, me); r.status != 422 || r.errorCode(t) != "validation_failed" {
				t.Fatalf("%s: %d %s", name, r.status, r.body)
			}
		}
	})

	t.Run("topics filter the set", func(t *testing.T) {
		me := bearer(token(t, uuid.New(), nil))
		var d api.ExamSubjectDetail
		e.call("GET", "/v1/exams/utme/subjects/mathematics", nil, nil).decode(t, &d)
		topic := d.Topics[0]
		set := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "mathematics", "count": 50, "topicIds": []any{topic.Id}})
		if len(set.Questions) != topic.PublishedQuestions {
			t.Fatalf("got %d questions for a topic with %d", len(set.Questions), topic.PublishedQuestions)
		}
		for _, q := range set.Questions {
			if q.TopicId != topic.Id {
				t.Fatal("a question from another topic is in the set")
			}
		}
	})

	t.Run("every content type is delivered", func(t *testing.T) {
		me := bearer(token(t, uuid.New(), nil))

		english := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "english-language", "count": 10})
		if len(english.Passages) != 1 || english.Passages[0].Body == "" {
			t.Fatalf("english set has %d passages", len(english.Passages))
		}
		var positions []int
		for _, q := range english.Questions {
			if q.PassageId != nil {
				if *q.PassageId != english.Passages[0].Id {
					t.Fatal("a question points at a passage that was not sent")
				}
				positions = append(positions, q.Position)
			}
		}
		if len(positions) != 3 || positions[2]-positions[0] != 2 {
			t.Fatalf("questions sharing a passage should be next to each other, got positions %v", positions)
		}

		mathsSet := e.newSet(me, maths)
		var image *api.QuestionImage
		formulas, tables := 0, 0
		for _, q := range mathsSet.Questions {
			if q.Image != nil {
				image = q.Image
			}
			if strings.Contains(q.Stem, "$") {
				formulas++
			}
			if strings.Contains(q.Stem, "|---") || strings.Contains(q.Stem, "| ---") {
				tables++
			}
		}
		if image == nil || image.Alt == "" || formulas == 0 || tables == 0 {
			t.Fatalf("maths set: image=%v formulas=%d tables=%d", image != nil, formulas, tables)
		}
		r := e.call("GET", image.Url, nil, nil)
		if r.status != 200 || r.header.Get("Content-Type") != "image/svg+xml" || !bytes.Contains(r.body, []byte("<svg")) {
			t.Fatalf("image: %d %s", r.status, r.header.Get("Content-Type"))
		}
		if r.header.Get("Cross-Origin-Resource-Policy") != "cross-origin" || !strings.Contains(r.header.Get("Cache-Control"), "immutable") ||
			r.header.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(r.header.Get("Content-Security-Policy"), "default-src 'none'") {
			t.Fatalf("image headers: %v", r.header)
		}
		if r := e.call("GET", "/v1/media/"+uuid.NewString(), nil, nil); r.status != 404 {
			t.Fatalf("unknown image: %d", r.status)
		}

		arabic := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "arabic", "count": 10})
		rtl := 0
		for _, q := range arabic.Questions {
			for _, o := range q.Options {
				if o.Dir != nil && *o.Dir == "rtl" && o.Lang != nil && *o.Lang == "ar" {
					rtl++
				}
			}
		}
		if rtl == 0 {
			t.Fatal("no right-to-left options were delivered for Arabic")
		}

		yoruba := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "yoruba", "count": 10})
		joined := ""
		for _, q := range yoruba.Questions {
			joined += q.Stem
			for _, o := range q.Options {
				joined += o.Body
			}
		}
		if !strings.ContainsAny(joined, "ẹọṣ") {
			t.Fatal("Yoruba diacritics did not survive the round trip")
		}
	})

	t.Run("finished sets are listed in pages", func(t *testing.T) {
		me := bearer(token(t, uuid.New(), nil))
		made := map[uuid.UUID]bool{}
		for range 3 {
			s := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "mathematics", "count": 1})
			e.call("POST", "/v1/practice-sets/"+s.Id.String()+"/finish", nil, me)
			made[s.Id] = true
		}
		var page api.PracticeSetList
		e.call("GET", "/v1/practice-sets?status=submitted&limit=2", nil, me).decode(t, &page)
		if len(page.Data) != 2 || page.NextCursor == nil {
			t.Fatalf("first page: %d rows, cursor %v", len(page.Data), page.NextCursor)
		}
		seen := map[uuid.UUID]bool{page.Data[0].Id: true, page.Data[1].Id: true}
		var rest api.PracticeSetList
		e.call("GET", "/v1/practice-sets?status=submitted&limit=2&cursor="+*page.NextCursor, nil, me).decode(t, &rest)
		if len(rest.Data) != 1 || rest.NextCursor != nil || seen[rest.Data[0].Id] || !made[rest.Data[0].Id] {
			t.Fatalf("second page is wrong: %+v", rest)
		}
		if r := e.call("GET", "/v1/practice-sets?cursor=not-a-cursor", nil, me); r.status != 422 {
			t.Fatalf("bad cursor: %d", r.status)
		}
	})

	t.Run("only a handful of unfinished sets are kept", func(t *testing.T) {
		me := bearer(token(t, uuid.New(), nil))
		first := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "mathematics", "count": 1})
		for range 5 {
			e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "mathematics", "count": 1})
		}
		var open api.PracticeSetList
		e.call("GET", "/v1/practice-sets", nil, me).decode(t, &open)
		if len(open.Data) != 5 {
			t.Fatalf("%d unfinished sets kept, want 5", len(open.Data))
		}
		var old api.PracticeSet
		e.call("GET", "/v1/practice-sets/"+first.Id.String(), nil, me).decode(t, &old)
		if old.Status != "abandoned" {
			t.Fatalf("the oldest set is %s, want abandoned", old.Status)
		}
	})

	t.Run("guest trial: one set, then sign up and keep it", func(t *testing.T) {
		r := e.call("POST", "/v1/guest-sessions", nil, nil)
		if r.status != 201 {
			t.Fatalf("guest session: %d %s", r.status, r.body)
		}
		var g api.GuestSession
		r.decode(t, &g)
		if len(g.Token) < 40 {
			t.Fatalf("guest token is too short to be unguessable: %q", g.Token)
		}
		var stored int
		if err := e.st.Pool().QueryRow(context.Background(), "SELECT count(*) FROM guest_sessions WHERE token_hash = convert_to($1, 'UTF8')", g.Token).Scan(&stored); err != nil || stored != 0 {
			t.Fatalf("the guest token is stored in the clear (err=%v)", err)
		}
		as := guest(g.Token)

		set := e.newSet(as, map[string]any{"examCode": "utme", "subjectSlug": "mathematics", "count": 50})
		if len(set.Questions) != 10 {
			t.Fatalf("a guest set has %d questions, want 10", len(set.Questions))
		}
		_, wrong := e.correctOption(set.Questions[0])
		right, _ := e.correctOption(set.Questions[1])
		e.answer(as, set.Id, set.Questions[0].Id, wrong)
		e.answer(as, set.Id, set.Questions[1].Id, right)

		if r := e.call("POST", "/v1/practice-sets", maths, as); r.status != 403 || r.errorCode(t) != "forbidden" {
			t.Fatalf("a second guest set: %d %s", r.status, r.body)
		}
		for name, r := range map[string]response{
			"bookmark":   e.call("PUT", "/v1/bookmarks/"+set.Questions[0].Id.String(), nil, as),
			"list":       e.call("GET", "/v1/practice-sets", nil, as),
			"profile":    e.call("GET", "/v1/me", nil, as),
			"study bank": e.call("GET", "/v1/me/study-bank?examCode=utme&subjectSlug=mathematics", nil, as),
		} {
			if r.status != 401 {
				t.Fatalf("guest reached %s: %d", name, r.status)
			}
		}
		if r := e.call("GET", "/v1/practice-sets/"+set.Id.String(), nil, guest(strings.Repeat("x", 43))); r.status != 401 {
			t.Fatalf("an invented guest token: %d", r.status)
		}
		var other api.GuestSession
		e.call("POST", "/v1/guest-sessions", nil, nil).decode(t, &other)
		if r := e.call("GET", "/v1/practice-sets/"+set.Id.String(), nil, guest(other.Token)); r.status != 404 {
			t.Fatalf("another guest read the set: %d", r.status)
		}
		if r := e.call("POST", "/v1/practice-sets", map[string]any{"examCode": "utme", "subjectSlug": "mathematics", "count": 5, "source": "missed"}, guest(other.Token)); r.status != 403 {
			t.Fatalf("guest used the missed bank: %d", r.status)
		}

		me := bearer(token(t, uuid.New(), nil))
		r = e.call("POST", "/v1/me/claim-guest", map[string]any{"token": g.Token}, me)
		if r.status != 200 || !bytes.Contains(r.body, []byte(`"claimedSets":1`)) {
			t.Fatalf("claim: %d %s", r.status, r.body)
		}
		var mine api.PracticeSet
		e.call("GET", "/v1/practice-sets/"+set.Id.String(), nil, me).decode(t, &mine)
		if mine.AnsweredCount != 2 || mine.CorrectCount != 1 {
			t.Fatalf("claimed set lost its answers: %+v", mine.AnsweredCount)
		}
		if b := e.bank(me, "mathematics"); b.Missed != 1 {
			t.Fatalf("the guest's wrong answer should be in the student's missed bank; missed = %d", b.Missed)
		}
		if r := e.call("GET", "/v1/practice-sets/"+set.Id.String(), nil, as); r.status != 401 {
			t.Fatalf("the guest token still works after being claimed: %d", r.status)
		}
		thief := bearer(token(t, uuid.New(), nil))
		if r := e.call("POST", "/v1/me/claim-guest", map[string]any{"token": g.Token}, thief); !bytes.Contains(r.body, []byte(`"claimedSets":0`)) {
			t.Fatalf("a token was claimed twice: %s", r.body)
		}
		// The student carries on with the same set.
		right3, _ := e.correctOption(set.Questions[2])
		if got := e.answer(me, set.Id, set.Questions[2].Id, right3); got.AnsweredCount != 3 {
			t.Fatalf("answering after the claim: %+v", got)
		}
	})

	t.Run("an expired guest token is refused", func(t *testing.T) {
		var g api.GuestSession
		e.call("POST", "/v1/guest-sessions", nil, nil).decode(t, &g)
		if _, err := e.st.Pool().Exec(context.Background(), "UPDATE guest_sessions SET expires_at = now() - interval '1 minute' WHERE claimed_by IS NULL AND id NOT IN (SELECT guest_session_id FROM attempts WHERE guest_session_id IS NOT NULL)"); err != nil {
			t.Fatal(err)
		}
		if r := e.call("POST", "/v1/practice-sets", maths, guest(g.Token)); r.status != 401 {
			t.Fatalf("expired guest token: %d", r.status)
		}
	})

	t.Run("history and stats are recorded", func(t *testing.T) {
		id := uuid.New()
		me := bearer(token(t, id, nil))
		set := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "economics", "count": 3})
		for i, q := range set.Questions {
			right, wrong := e.correctOption(q)
			opt := right
			if i == 0 {
				opt = wrong
			}
			e.answer(me, set.Id, q.Id, opt)
		}
		e.call("POST", "/v1/practice-sets/"+set.Id.String()+"/finish", nil, me)
		var attempted, correct, served, answered, score, timeUsed int
		ctx := context.Background()
		if err := e.st.Pool().QueryRow(ctx, "SELECT coalesce(sum(attempted),0), coalesce(sum(correct),0) FROM topic_stats WHERE profile_id = $1", id).Scan(&attempted, &correct); err != nil {
			t.Fatal(err)
		}
		if err := e.st.Pool().QueryRow(ctx, "SELECT questions_served, questions_answered FROM daily_usage WHERE profile_id = $1", id).Scan(&served, &answered); err != nil {
			t.Fatal(err)
		}
		if err := e.st.Pool().QueryRow(ctx, "SELECT score::int, time_used_seconds FROM attempts WHERE id = $1", set.Id).Scan(&score, &timeUsed); err != nil {
			t.Fatal(err)
		}
		got := fmt.Sprint(attempted, correct, served, answered, score, timeUsed)
		if got != fmt.Sprint(3, 2, 3, 3, 2, 12) {
			t.Fatalf("attempted, correct, served, answered, score, seconds = %s", got)
		}
	})

	t.Run("the seed can run again after students have answered", func(t *testing.T) {
		if _, err := seed.Run(context.Background(), e.st, seeddata.FS); err != nil {
			t.Fatalf("re-seeding with answers in place: %v", err)
		}
	})
}
