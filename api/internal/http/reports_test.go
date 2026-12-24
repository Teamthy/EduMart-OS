package http_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/service"
)

func (e *env) report(auth map[string]string, question uuid.UUID, reason, note string) api.QuestionReport {
	e.t.Helper()
	r := e.call("POST", "/v1/questions/"+question.String()+"/reports", map[string]any{"reason": reason, "note": note}, auth)
	if r.status != 201 {
		e.t.Fatalf("report: %d %s", r.status, r.body)
	}
	assertNoKeys(e.t, r.body)
	var out api.QuestionReport
	r.decode(e.t, &out)
	return out
}

func (e *env) myReports(auth map[string]string) []api.QuestionReport {
	e.t.Helper()
	r := e.call("GET", "/v1/me/reports", nil, auth)
	if r.status != 200 {
		e.t.Fatalf("my reports: %d %s", r.status, r.body)
	}
	var out struct{ Data []api.QuestionReport }
	r.decode(e.t, &out)
	return out.Data
}

func (e *env) reportQueue(auth map[string]string, query string) api.AdminReportList {
	e.t.Helper()
	r := e.call("GET", "/v1/admin/reports?"+query, nil, auth)
	if r.status != 200 {
		e.t.Fatalf("report queue: %d %s", r.status, r.body)
	}
	var out api.AdminReportList
	r.decode(e.t, &out)
	return out
}

func TestQuestionReports(t *testing.T) {
	e := newEnv(t, 100_000)
	_, tolu := e.person("Tolu")
	_, bisi := e.person("Bisi")
	_, reviewer := e.person("Rahila", service.RoleReviewer)
	_, editor := e.person("Emeka", service.RoleEditor)

	set := e.newSet(tolu, map[string]any{"examCode": "utme", "subjectSlug": "mathematics", "count": 10})
	q1, q2 := set.Questions[0].Id, set.Questions[1].Id
	resolve := func(auth map[string]string, id uuid.UUID, outcome, text string) response {
		return e.call("POST", "/v1/admin/reports/"+id.String()+"/resolve", map[string]any{"outcome": outcome, "resolution": text}, auth)
	}

	var first api.QuestionReport
	t.Run("a student reports a question they were given", func(t *testing.T) {
		first = e.report(tolu, q1, "wrong_answer", "  The key says B but the working gives C.  ")
		if first.Status != "open" || first.Reason != "wrong_answer" || first.Note != "The key says B but the working gives C." ||
			first.QuestionId != q1 || first.Resolution != "" || first.ResolvedAt != nil || first.SubjectName != "Mathematics" || first.QuestionExcerpt == "" {
			t.Fatalf("report: %+v", first)
		}
		// Reporting it again while the first is open is the same report, whatever is sent.
		again := e.report(tolu, q1, "typo", "")
		if again.Id != first.Id || again.Reason != "wrong_answer" {
			t.Fatalf("a second report was filed: %+v", again)
		}
		if n := e.count(`SELECT count(*) FROM question_reports`); n != 1 {
			t.Fatalf("%d reports stored", n)
		}
	})

	t.Run("who may report, and what", func(t *testing.T) {
		path := "/v1/questions/" + q1.String() + "/reports"
		body := map[string]any{"reason": "typo"}
		if r := e.call("POST", path, body, nil); r.status != 401 {
			t.Fatalf("no credentials: %d", r.status)
		}
		var g api.GuestSession
		e.call("POST", "/v1/guest-sessions", nil, nil).decode(t, &g)
		if r := e.call("POST", path, body, guest(g.Token)); r.status != 401 {
			t.Fatalf("guest: %d %s", r.status, r.body)
		}
		if r := e.call("GET", "/v1/me/reports", nil, guest(g.Token)); r.status != 401 {
			t.Fatalf("guest list: %d", r.status)
		}
		// Bisi was never given this question: knowing its id is not enough.
		if r := e.call("POST", path, body, bisi); r.status != 404 {
			t.Fatalf("a question never served: %d %s", r.status, r.body)
		}
		if r := e.call("POST", "/v1/questions/"+uuid.New().String()+"/reports", body, tolu); r.status != 404 {
			t.Fatalf("a question that does not exist: %d %s", r.status, r.body)
		}
		for name, bad := range map[string]map[string]any{
			"no reason":          {},
			"unknown reason":     {"reason": "boring"},
			"other without note": {"reason": "other", "note": "   "},
			"note too long":      {"reason": "typo", "note": strings.Repeat("x", 501)},
		} {
			if r := e.call("POST", "/v1/questions/"+q2.String()+"/reports", bad, tolu); r.status != 400 && r.status != 422 {
				t.Errorf("%s: %d %s", name, r.status, r.body)
			}
		}
		if n := e.count(`SELECT count(*) FROM question_reports`); n != 1 {
			t.Fatalf("refused reports were stored: %d", n)
		}
	})

	t.Run("a question met in a mock exam can be reported too", func(t *testing.T) {
		// Another subject than Tolu's set, so the two students cannot be reporting the same question.
		mock := e.startMock(bisi, map[string]any{"examCode": "utme", "subjectSlugs": []string{"physics"}})
		if len(mock.Questions) == 0 {
			t.Fatalf("the mock has no questions: %+v", mock)
		}
		qid := mock.Questions[0].Id
		r := e.report(bisi, qid, "unclear", "")
		if r.Status != "open" {
			t.Fatalf("report: %+v", r)
		}
	})

	t.Run("students see only their own reports", func(t *testing.T) {
		e.report(tolu, q2, "other", "The diagram is missing.")
		mine := e.myReports(tolu)
		if len(mine) != 2 || mine[0].QuestionId != q2 || mine[1].Id != first.Id {
			t.Fatalf("Tolu's reports: %+v", mine)
		}
		if theirs := e.myReports(bisi); len(theirs) != 1 || theirs[0].Reason != "unclear" {
			t.Fatalf("Bisi's reports: %+v", theirs)
		}
		r := e.call("GET", "/v1/me/reports", nil, tolu)
		for _, leak := range []string{"reporterName", "resolverName", "questionStatus", "openForQuestion"} {
			if strings.Contains(string(r.body), leak) {
				t.Fatalf("a student's list carries %s: %s", leak, r.body)
			}
		}
	})

	t.Run("reviewers work the queue, oldest first", func(t *testing.T) {
		if r := e.call("GET", "/v1/admin/reports", nil, editor); r.status != 403 {
			t.Fatalf("an editor read the queue: %d %s", r.status, r.body)
		}
		if r := resolve(editor, first.Id, "resolved", "Fixed."); r.status != 403 {
			t.Fatalf("an editor answered a report: %d %s", r.status, r.body)
		}
		open := e.reportQueue(reviewer, "")
		if len(open.Data) != 3 || open.Data[0].Id != first.Id || open.Data[0].ReporterName == nil || *open.Data[0].ReporterName != "Tolu" ||
			open.Data[0].OpenForQuestion != 1 || open.Data[0].QuestionStatus != "published" {
			t.Fatalf("queue: %+v", open.Data)
		}
		one := e.reportQueue(reviewer, "questionId="+q2.String())
		if len(one.Data) != 1 || one.Data[0].QuestionId != q2 {
			t.Fatalf("filtered by question: %+v", one.Data)
		}
		// Paging walks the whole queue without repeats.
		seen := map[uuid.UUID]bool{}
		cursor := ""
		for range 5 {
			page := e.reportQueue(reviewer, "limit=2"+cursor)
			for _, r := range page.Data {
				if seen[r.Id] {
					t.Fatalf("%s came back twice", r.Id)
				}
				seen[r.Id] = true
			}
			if page.NextCursor == nil {
				break
			}
			cursor = "&cursor=" + *page.NextCursor
		}
		if len(seen) != 3 {
			t.Fatalf("paging saw %d of 3", len(seen))
		}
		if r := e.call("GET", "/v1/admin/reports?cursor=nonsense", nil, reviewer); r.status != 422 {
			t.Fatalf("bad cursor: %d %s", r.status, r.body)
		}
		var o api.AdminOverview
		e.call("GET", "/v1/admin/overview", nil, reviewer).decode(t, &o)
		if o.OpenReports != 3 {
			t.Fatalf("overview counts %d open reports", o.OpenReports)
		}
	})

	t.Run("an answer reaches the student, once, and is audited", func(t *testing.T) {
		for name, bad := range map[string][2]string{"no answer": {"resolved", "  "}, "unknown outcome": {"open", "Hello"}} {
			if r := resolve(reviewer, first.Id, bad[0], bad[1]); r.status != 400 && r.status != 422 {
				t.Errorf("%s: %d %s", name, r.status, r.body)
			}
		}
		if r := resolve(reviewer, uuid.New(), "resolved", "Fixed."); r.status != 404 {
			t.Fatalf("a report that does not exist: %d %s", r.status, r.body)
		}
		r := resolve(reviewer, first.Id, "resolved", " You were right: the key is now C. Thank you. ")
		if r.status != 200 {
			t.Fatalf("resolve: %d %s", r.status, r.body)
		}
		var done api.AdminQuestionReport
		r.decode(t, &done)
		if done.Status != "resolved" || done.Resolution != "You were right: the key is now C. Thank you." || done.ResolvedAt == nil ||
			done.ResolverName == nil || *done.ResolverName != "Rahila" || done.OpenForQuestion != 0 {
			t.Fatalf("resolved: %+v", done)
		}
		if r := resolve(reviewer, first.Id, "rejected", "Changed my mind."); r.status != 409 {
			t.Fatalf("answered twice: %d %s", r.status, r.body)
		}

		mine := e.myReports(tolu)
		if mine[1].Id != first.Id || mine[1].Status != "resolved" || mine[1].Resolution != done.Resolution || mine[1].ResolvedAt == nil {
			t.Fatalf("the student does not see the answer: %+v", mine[1])
		}
		if open := e.reportQueue(reviewer, ""); len(open.Data) != 2 {
			t.Fatalf("the queue still has %d", len(open.Data))
		}
		if closed := e.reportQueue(reviewer, "status=resolved"); len(closed.Data) != 1 || closed.Data[0].Id != first.Id {
			t.Fatalf("resolved list: %+v", closed.Data)
		}
		var n int
		err := e.st.Pool().QueryRow(t.Context(),
			`SELECT count(*) FROM audit_log WHERE action = 'report.resolve' AND entity_type = 'question_report' AND entity_id = $1`, first.Id.String()).Scan(&n)
		if err != nil || n != 1 {
			t.Fatalf("audit entries: %d %v", n, err)
		}
		// Once answered, the same question can be reported afresh.
		if again := e.report(tolu, q1, "typo", ""); again.Id == first.Id || again.Status != "open" {
			t.Fatalf("a new report after the answer: %+v", again)
		}
	})

	t.Run("one student cannot bury the queue", func(t *testing.T) {
		_, kemi := e.person("Kemi")
		var ids []uuid.UUID
		for _, subject := range []string{"mathematics", "physics", "chemistry"} {
			s := e.newSet(kemi, map[string]any{"examCode": "utme", "subjectSlug": subject, "count": 10})
			for _, q := range s.Questions {
				ids = append(ids, q.Id)
			}
		}
		if len(ids) < 21 {
			t.Skipf("the seed gives only %d questions", len(ids))
		}
		for i, id := range ids[:20] {
			e.report(kemi, id, "typo", fmt.Sprint("report ", i))
		}
		r := e.call("POST", "/v1/questions/"+ids[20].String()+"/reports", map[string]any{"reason": "typo"}, kemi)
		if r.status != 409 {
			t.Fatalf("the twenty-first open report: %d %s", r.status, r.body)
		}
		// An already-open report still comes back rather than being refused.
		if again := e.report(kemi, ids[0], "typo", ""); again.Status != "open" {
			t.Fatalf("existing report at the limit: %+v", again)
		}
	})
}
