package http_test

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/service"
)

func (e *env) downloads(auth map[string]string) api.DownloadList {
	e.t.Helper()
	r := e.call("GET", "/v1/downloads", nil, auth)
	if r.status != 200 {
		e.t.Fatalf("downloads: %d %s", r.status, r.body)
	}
	var out api.DownloadList
	r.decode(e.t, &out)
	return out
}

func downloadOf(subject string, count int, extra map[string]any) map[string]any {
	body := map[string]any{"examCode": "utme", "subjectSlug": subject, "count": count, "clientRequestId": uuid.New()}
	for k, v := range extra {
		body[k] = v
	}
	return body
}

func (e *env) download(auth map[string]string, body map[string]any) api.DownloadContent {
	e.t.Helper()
	r := e.call("POST", "/v1/downloads", body, auth)
	if r.status != 201 {
		e.t.Fatalf("download: %d %s", r.status, r.body)
	}
	var out api.DownloadContent
	r.decode(e.t, &out)
	return out
}

type offlineAnswer struct {
	QuestionID uuid.UUID `json:"questionId"`
	OptionID   uuid.UUID `json:"optionId"`
	TimeSpent  int       `json:"timeSpentMs"`
	AnsweredAt time.Time `json:"answeredAt"`
}

func (e *env) sync(auth map[string]string, download uuid.UUID, finished bool, answers ...offlineAnswer) api.SyncOutcome {
	e.t.Helper()
	if answers == nil {
		answers = []offlineAnswer{}
	}
	r := e.call("POST", "/v1/sync/attempts", map[string]any{"attempts": []any{map[string]any{"downloadId": download, "finished": finished, "answers": answers}}}, auth)
	if r.status != 200 {
		e.t.Fatalf("sync: %d %s", r.status, r.body)
	}
	var out struct {
		Data []api.SyncOutcome `json:"data"`
	}
	r.decode(e.t, &out)
	if len(out.Data) != 1 || out.Data[0].DownloadId != download {
		e.t.Fatalf("sync answered for something else: %s", r.body)
	}
	return out.Data[0]
}

func TestOffline(t *testing.T) {
	e := newPayEnv(t)
	// payer is a student who has topped up once, which is what opens offline practice.
	payer := func() (uuid.UUID, map[string]string) {
		id, me := e.student()
		p := e.checkout(me, topup(200))
		e.fake.set(p.Reference, func(tx *fakeTx) { tx.Status = "success" })
		if r := e.deliver(event("charge.success", nextEventID(), p.Reference)); r.status != 200 {
			t.Fatalf("webhook: %d %s", r.status, r.body)
		}
		return id, me
	}
	scenario := func(name string, fn func(t *testing.T)) {
		t.Run(name, func(t *testing.T) {
			fn(t)
			e.ledgersBalance(t)
		})
	}
	answered := func(id uuid.UUID) int {
		return e.count(`SELECT coalesce(sum(questions_answered), 0)::int FROM daily_usage WHERE profile_id = $1`, id)
	}

	scenario("only someone who has topped up, or staff, may download", func(t *testing.T) {
		id, me := e.student()
		e.give(e.admin, id, 100) // points alone do not open it
		if e.downloads(me).Allowed {
			t.Fatal("a student who never topped up is told they may download")
		}
		r := e.call("POST", "/v1/downloads", downloadOf("physics", 5, nil), me)
		if r.status != 403 || strings.Contains(string(r.body), "correctOptionId") {
			t.Fatalf("download without a top-up: %d %s", r.status, r.body)
		}
		// An open or failed payment is not a top-up.
		e.checkout(me, topup(200))
		if r := e.call("POST", "/v1/downloads", downloadOf("physics", 5, nil), me); r.status != 403 {
			t.Fatalf("download with an unpaid top-up: %d", r.status)
		}
		if n := e.count(`SELECT count(*) FROM attempts WHERE profile_id = $1`, id); n != 0 {
			t.Fatalf("a refused download left %d sets", n)
		}
		_, paid := payer()
		if !e.downloads(paid).Allowed {
			t.Fatal("a student who topped up is refused")
		}
		_, staff := e.person("Ife", service.RoleEditor)
		e.download(staff, downloadOf("physics", 5, nil))
		for _, auth := range []map[string]string{nil, guest("x")} {
			if r := e.call("POST", "/v1/downloads", downloadOf("physics", 5, nil), auth); r.status != 401 {
				t.Fatalf("download without an account: %d", r.status)
			}
			if r := e.call("GET", "/v1/downloads", nil, auth); r.status != 401 {
				t.Fatalf("downloads without an account: %d", r.status)
			}
		}
	})

	scenario("a download holds every answer and the online copy still holds none", func(t *testing.T) {
		_, me := payer()
		d := e.download(me, downloadOf("mathematics", 10, nil))
		if len(d.Set.Questions) != 10 || len(d.Keys) != 10 || d.Download.QuestionCount != 10 || d.Download.ByteSize < 1000 {
			t.Fatalf("download: %d questions, %d keys, %d bytes", len(d.Set.Questions), len(d.Keys), d.Download.ByteSize)
		}
		if days := time.Until(d.Download.ExpiresAt).Hours() / 24; days < 29.9 || days > 30.1 {
			t.Fatalf("expires in %.1f days", days)
		}
		for i, q := range d.Set.Questions {
			right, _ := e.correctOption(q)
			if d.Keys[i].QuestionId != q.Id || d.Keys[i].CorrectOptionId != right || d.Keys[i].Explanation == "" || q.Result != nil {
				t.Fatalf("key %d does not match its question", i)
			}
		}
		assertNoKeys(t, e.call("GET", "/v1/practice-sets/"+d.Set.Id.String(), nil, me).body)
		// It is carried on from the phone, so it is not offered as a set to continue online.
		var list api.PracticeSetList
		e.call("GET", "/v1/practice-sets", nil, me).decode(t, &list)
		if len(list.Data) != 0 {
			t.Fatalf("an offline set is offered online: %+v", list.Data)
		}
		// Building many sets online does not close it either.
		for range 7 {
			e.newSet(me, setOf("physics", 1))
		}
		if got := e.downloads(me).Data; len(got) != 1 || got[0].Status != "in_progress" {
			t.Fatalf("after other sets: %+v", got)
		}
	})

	scenario("downloads use the free questions, then points, and a repeat costs nothing", func(t *testing.T) {
		id, me := payer()
		e.download(me, downloadOf("mathematics", 10, nil))
		e.newSet(me, setOf("physics", 5))
		// Five are free, five are not, and nothing is spent unasked.
		short := e.download(me, downloadOf("chemistry", 10, nil))
		if short.Download.QuestionCount != 5 || short.Set.ShortenedByLimit == nil || e.wallet(me).Balance != 200 {
			t.Fatalf("without agreeing to pay: %d questions, balance %d", short.Download.QuestionCount, e.wallet(me).Balance)
		}
		if r := e.call("POST", "/v1/downloads", downloadOf("biology", 10, nil), me); r.status == 201 {
			t.Fatal("a download past the free questions was given away")
		}
		if r := e.call("POST", "/v1/downloads", downloadOf("biology", 10, map[string]any{"usePoints": true, "maxPoints": 9}), me); r.errorCode(t) != "points_required" {
			t.Fatalf("past the agreed price: %d %s", r.status, r.body)
		}
		body := downloadOf("biology", 10, map[string]any{"usePoints": true, "maxPoints": 10})
		var wg sync.WaitGroup
		ids := make([]uuid.UUID, 6)
		for i := range ids {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ids[i] = e.download(me, body).Download.Id
			}()
		}
		wg.Wait()
		for _, got := range ids {
			if got != ids[0] {
				t.Fatalf("one request made several downloads: %v", ids)
			}
		}
		if b := e.wallet(me).Balance; b != 190 {
			t.Fatalf("balance %d after one paid download", b)
		}
		if n := e.count(`SELECT count(*) FROM downloads WHERE profile_id = $1`, id); n != 3 {
			t.Fatalf("%d downloads", n)
		}
		// An id already used for an online set is not a download.
		online := uuid.New()
		e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "physics", "count": 1, "usePoints": true, "clientRequestId": online})
		if r := e.call("POST", "/v1/downloads", downloadOf("physics", 1, map[string]any{"clientRequestId": online}), me); r.status != 409 {
			t.Fatalf("a reused id: %d %s", r.status, r.body)
		}
	})

	scenario("results are marked here, in any order, in parts and repeated, and count once", func(t *testing.T) {
		id, me := payer()
		d := e.download(me, downloadOf("mathematics", 10, nil))
		e.exec(`UPDATE downloads SET created_at = now() - interval '5 days' WHERE id = $1`, d.Download.Id)
		q := d.Set.Questions
		right0, _ := e.correctOption(q[0])
		_, wrong1 := e.correctOption(q[1])
		yesterday := time.Now().Add(-24 * time.Hour)
		first := offlineAnswer{q[0].Id, right0, 4000, yesterday}
		second := offlineAnswer{q[1].Id, wrong1, 5000, yesterday}
		foreign := offlineAnswer{q[2].Id, right0, 0, yesterday}     // another question's option
		stranger := offlineAnswer{uuid.New(), right0, 0, yesterday} // not in the set

		got := e.sync(me, d.Download.Id, false, first, foreign, stranger)
		if got.Outcome != "saved" || *got.AnsweredCount != 1 || *got.CorrectCount != 1 || *got.Status != "in_progress" {
			t.Fatalf("first part: %+v", got)
		}
		var wg sync.WaitGroup
		for range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				e.sync(me, d.Download.Id, true, first, second)
			}()
		}
		wg.Wait()
		got = e.sync(me, d.Download.Id, true, first, second)
		if *got.AnsweredCount != 2 || *got.CorrectCount != 1 || *got.Status != "submitted" || *got.QuestionCount != 10 {
			t.Fatalf("after repeats: %+v", got)
		}
		if n := answered(id); n != 2 {
			t.Fatalf("%d answers counted, want 2", n)
		}
		if n := e.count(`SELECT questions_answered FROM daily_usage WHERE profile_id = $1 AND day = ($2::timestamptz AT TIME ZONE 'Africa/Lagos')::date`, id, yesterday); n != 2 {
			t.Fatalf("%d answers on the day they were given", n)
		}
		if n := e.count(`SELECT coalesce(sum(attempted), 0)::int FROM topic_stats WHERE profile_id = $1`, id); n != 2 {
			t.Fatalf("topic scores count %d answers", n)
		}
		if b := e.bank(me, "mathematics"); b.Missed != 1 {
			t.Fatalf("missed bank: %+v", b)
		}
		// The set is closed: a later answer is not added, and the first one is not replaced.
		right2, _ := e.correctOption(q[2])
		got = e.sync(me, d.Download.Id, false, offlineAnswer{q[2].Id, right2, 0, time.Now()}, offlineAnswer{q[1].Id, right2, 0, time.Now()})
		if *got.AnsweredCount != 2 || *got.CorrectCount != 1 {
			t.Fatalf("a closed set changed: %+v", got)
		}
	})

	scenario("a wrong clock on the phone cannot date an answer before the download or in the future", func(t *testing.T) {
		id, me := payer()
		d := e.download(me, downloadOf("physics", 2, nil))
		a, _ := e.correctOption(d.Set.Questions[0])
		b, _ := e.correctOption(d.Set.Questions[1])
		e.sync(me, d.Download.Id, true, offlineAnswer{d.Set.Questions[0].Id, a, 0, time.Now().AddDate(-3, 0, 0)}, offlineAnswer{d.Set.Questions[1].Id, b, 0, time.Now().AddDate(3, 0, 0)})
		if n := e.count(`SELECT count(*) FROM attempt_answers aa JOIN attempts t ON t.id = aa.attempt_id WHERE t.profile_id = $1 AND aa.answered_at BETWEEN now() - interval '1 hour' AND now() + interval '5 seconds'`, id); n != 2 {
			t.Fatalf("%d answers have a believable time, want 2", n)
		}
	})

	scenario("another student's download does not exist, and an expired one still takes results", func(t *testing.T) {
		_, me := payer()
		otherID, other := payer()
		d := e.download(me, downloadOf("physics", 3, nil))
		path := "/v1/downloads/" + d.Download.Id.String() + "/content"
		if r := e.call("GET", path, nil, other); r.status != 404 {
			t.Fatalf("someone else's questions: %d", r.status)
		}
		right, _ := e.correctOption(d.Set.Questions[0])
		mine := offlineAnswer{d.Set.Questions[0].Id, right, 0, time.Now()}
		if got := e.sync(other, d.Download.Id, true, mine); got.Outcome != "not_found" || got.Status != nil {
			t.Fatalf("someone else's results: %+v", got)
		}
		if n := answered(otherID); n != 0 {
			t.Fatalf("%d answers counted for the wrong student", n)
		}
		if r := e.call("GET", path, nil, me); r.status != 200 {
			t.Fatalf("my own again: %d %s", r.status, r.body)
		}
		e.exec(`UPDATE downloads SET expires_at = now() - interval '1 minute' WHERE id = $1`, d.Download.Id)
		if r := e.call("GET", path, nil, me); r.status != 404 {
			t.Fatalf("an expired download was sent again: %d", r.status)
		}
		if got := e.downloads(me).Data; len(got) != 0 {
			t.Fatalf("an expired download is listed: %+v", got)
		}
		if got := e.sync(me, d.Download.Id, true, mine); got.Outcome != "saved" || *got.CorrectCount != 1 {
			t.Fatalf("results for an expired download: %+v", got)
		}
	})

	scenario("no answers are handed out while a mock exam is running", func(t *testing.T) {
		_, me := payer()
		d := e.download(me, downloadOf("physics", 2, nil))
		if r := e.call("POST", "/v1/mock-exams", map[string]any{"examCode": "utme", "subjectSlugs": []string{"physics"}}, me); r.status != 201 {
			t.Fatalf("mock: %d %s", r.status, r.body)
		}
		for _, r := range []response{
			e.call("POST", "/v1/downloads", downloadOf("physics", 2, nil), me),
			e.call("GET", "/v1/downloads/"+d.Download.Id.String()+"/content", nil, me),
		} {
			if r.status != 409 || strings.Contains(string(r.body), "correctOptionId") {
				t.Fatalf("during a mock: %d %s", r.status, r.body)
			}
		}
	})

	scenario("the options are the student's own subjects with a size, whole and by year", func(t *testing.T) {
		id, me := payer()
		if got := e.downloads(me); len(got.Options) != 0 || got.LifetimeDays != 30 {
			t.Fatalf("no exam or subjects chosen: %+v", got)
		}
		e.exec(`UPDATE profiles SET target_exam_id = (SELECT id FROM exams WHERE code = 'utme') WHERE id = $1`, id)
		if got := e.downloads(me).Options; len(got) < 3 || got[0].ExamCode != "utme" {
			t.Fatalf("no subjects chosen, so all of the exam's: %+v", got)
		}
		e.exec(`INSERT INTO profile_subjects (profile_id, exam_subject_id)
			SELECT $1, es.id FROM exam_subjects es JOIN exams x ON x.id = es.exam_id JOIN subjects s ON s.id = es.subject_id
			WHERE x.code = 'utme' AND s.slug IN ('physics', 'chemistry')`, id)
		e.exec(`UPDATE questions SET year = 2019 WHERE id IN (SELECT q.id FROM questions q JOIN subjects s ON s.id = q.subject_id WHERE s.slug = 'physics' ORDER BY q.id LIMIT 3)`)
		got := e.downloads(me).Options
		if len(got) != 3 {
			t.Fatalf("options: %+v", got)
		}
		for _, o := range got {
			want := 10
			if o.Year != nil {
				want = 3
			}
			if o.QuestionCount != want || o.EstimatedBytes < int64(want)*900 {
				t.Fatalf("option: %+v", o)
			}
		}
		d := e.download(me, downloadOf("physics", 50, map[string]any{"year": 2019}))
		if d.Download.QuestionCount != 3 || d.Download.Year == nil || *d.Download.Year != 2019 {
			t.Fatalf("a year: %+v", d.Download)
		}
	})

	scenario("malformed requests are refused", func(t *testing.T) {
		_, me := payer()
		for name, body := range map[string]map[string]any{
			"no questions": downloadOf("physics", 0, nil), "too many": downloadOf("physics", 501, nil),
			"no such subject": downloadOf("alchemy", 5, nil), "an unknown field": downloadOf("physics", 5, map[string]any{"free": true}),
		} {
			if r := e.call("POST", "/v1/downloads", body, me); r.status != 422 {
				t.Errorf("%s: %d %s", name, r.status, r.body)
			}
		}
		if r := e.call("POST", "/v1/sync/attempts", map[string]any{"attempts": []any{}}, me); r.status != 422 {
			t.Errorf("an empty batch: %d", r.status)
		}
	})
}
