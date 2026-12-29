package http_test

import (
	"context"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/service"
)

func (e *env) wallet(auth map[string]string) api.Wallet {
	e.t.Helper()
	r := e.call("GET", "/v1/me/wallet", nil, auth)
	if r.status != 200 {
		e.t.Fatalf("wallet: %d %s", r.status, r.body)
	}
	var out api.Wallet
	r.decode(e.t, &out)
	return out
}

func (e *env) entries(auth map[string]string, query string) api.WalletEntryList {
	e.t.Helper()
	r := e.call("GET", "/v1/me/wallet/entries"+query, nil, auth)
	if r.status != 200 {
		e.t.Fatalf("wallet entries: %d %s", r.status, r.body)
	}
	var out api.WalletEntryList
	r.decode(e.t, &out)
	return out
}

// student makes a new signed-in student whose profile exists.
func (e *env) student() (uuid.UUID, map[string]string) {
	e.t.Helper()
	return e.person("Chidi")
}

// give changes a wallet the way an admin does, through the API.
func (e *env) give(admin map[string]string, profile uuid.UUID, points int) {
	e.t.Helper()
	r := e.call("POST", "/v1/admin/wallets/"+profile.String()+"/adjust", map[string]any{"deltaPoints": points, "note": "Set up for a test"}, admin)
	if r.status != 200 {
		e.t.Fatalf("give %d points: %d %s", points, r.status, r.body)
	}
}

// ledgersBalance is the invariant of the whole points model, checked after every scenario:
// for every wallet the entries add up to the balance, each entry's balance_after is the sum
// of everything up to it, no balance is negative, a payment is credited at most once and a
// set or exam is charged at most once.
func (e *env) ledgersBalance(t *testing.T) {
	t.Helper()
	checks := map[string]string{
		"wallets whose balance is not the sum of their entries": `
			SELECT count(*) FROM wallets w
			WHERE w.balance <> coalesce((SELECT sum(x.delta) FROM wallet_entries x WHERE x.profile_id = w.profile_id), 0)`,
		"wallets whose newest entry does not show the balance": `
			SELECT count(*) FROM wallets w
			WHERE w.balance <> coalesce((SELECT x.balance_after FROM wallet_entries x WHERE x.profile_id = w.profile_id ORDER BY x.id DESC LIMIT 1), 0)`,
		"entries whose balance_after is not the running sum": `
			SELECT count(*) FROM (SELECT balance_after, sum(delta) OVER (PARTITION BY profile_id ORDER BY id) AS running FROM wallet_entries) x
			WHERE x.balance_after <> x.running`,
		"negative balances":                `SELECT (SELECT count(*) FROM wallets WHERE balance < 0) + (SELECT count(*) FROM wallet_entries WHERE balance_after < 0)`,
		"payments credited more than once": `SELECT count(*) FROM (SELECT payment_id FROM wallet_entries WHERE kind = 'topup' GROUP BY payment_id HAVING count(*) > 1) x`,
		"attempts charged more than once":  `SELECT count(*) FROM (SELECT attempt_id FROM wallet_entries WHERE kind = 'spend' GROUP BY attempt_id HAVING count(*) > 1) x`,
		"paid payments whose points are not in the ledger": `
			SELECT count(*) FROM payments p
			WHERE p.status = 'succeeded' AND p.profile_id IS NOT NULL
			  AND NOT EXISTS (SELECT 1 FROM wallet_entries x WHERE x.payment_id = p.id AND x.kind = 'topup' AND x.delta = p.points)`,
		"credits for payments that are not paid": `
			SELECT count(*) FROM wallet_entries x JOIN payments p ON p.id = x.payment_id
			WHERE x.kind = 'topup' AND p.status <> 'succeeded'`,
	}
	for what, sql := range checks {
		if n := e.count(sql); n != 0 {
			t.Errorf("the ledger does not balance: %d %s", n, what)
		}
	}
}

func setOf(subject string, count int) map[string]any {
	return map[string]any{"examCode": "utme", "subjectSlug": subject, "count": count}
}

func paidSetOf(subject string, count int) map[string]any {
	return map[string]any{"examCode": "utme", "subjectSlug": subject, "count": count, "usePoints": true}
}

// pointsError reads the cost and balance an error about points carries.
func pointsError(t *testing.T, r response) (cost, balance int64, resetsAt *time.Time) {
	t.Helper()
	var out api.ErrorResponse
	r.decode(t, &out)
	if out.Error.CostPoints == nil || out.Error.BalancePoints == nil {
		t.Fatalf("the refusal does not say what it costs and what the student has: %s", r.body)
	}
	return *out.Error.CostPoints, *out.Error.BalancePoints, out.Error.ResetsAt
}

// TestFreeAllowanceAndPoints runs with the pricing as it ships: 20 free practice questions a
// day by Nigeria's calendar and one free mock exam; after that 1 point a question, 20 points
// a single-subject mock and 50 a sitting, and only when the request says to spend.
func TestFreeAllowanceAndPoints(t *testing.T) {
	e := newEnv(t, 1_000_000)
	e.shippedPricing()
	_, admin := e.person("Root", service.RoleAdmin)
	paper := map[string]any{"examCode": "utme", "subjectSlugs": []string{"mathematics"}}
	sitting := map[string]any{"examCode": "utme", "subjectSlugs": []string{"english-language", "mathematics", "physics", "chemistry"}}
	with := func(body map[string]any, extra map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range body {
			out[k] = v
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	spend := map[string]any{"usePoints": true}
	scenario := func(name string, fn func(t *testing.T)) {
		t.Run(name, func(t *testing.T) {
			fn(t)
			e.ledgersBalance(t)
		})
	}

	scenario("a student gets exactly 20 free questions a day, and the 21st only for a point they agree to spend", func(t *testing.T) {
		id, me := e.student()
		w := e.wallet(me)
		if w.Balance != 0 || w.FreeQuestionsPerDay != 20 || w.QuestionsServedToday != 0 || w.FreeQuestionsLeftToday != 20 || w.FreeMocksLeft != 1 || w.Staff {
			t.Fatalf("a new student's wallet: %+v", w)
		}
		// The reset is the next midnight in Nigeria: 23:00 UTC, within the next 24 hours.
		if h, m, s := w.ResetsAt.UTC().Clock(); h != 23 || m != 0 || s != 0 || !w.ResetsAt.After(time.Now()) || time.Until(w.ResetsAt) > 24*time.Hour {
			t.Fatalf("resetsAt = %s", w.ResetsAt)
		}

		first := e.newSet(me, setOf("mathematics", 10))
		second := e.newSet(me, setOf("physics", 9))
		if first.QuestionCount != 10 || second.QuestionCount != 9 || first.ShortenedByLimit != nil || second.ShortenedByLimit != nil {
			t.Fatalf("19 questions inside the allowance: %d + %d", first.QuestionCount, second.QuestionCount)
		}
		// Saying "use points" costs nothing while free questions are left.
		twentieth := e.newSet(me, paidSetOf("chemistry", 1))
		if twentieth.QuestionCount != 1 || twentieth.ShortenedByLimit != nil || twentieth.PointsCharged != nil {
			t.Fatalf("the 20th question: %+v", twentieth)
		}

		r := e.call("POST", "/v1/practice-sets", setOf("economics", 1), me)
		if r.status != 403 || r.errorCode(t) != "daily_limit_reached" {
			t.Fatalf("the 21st question without usePoints: %d %s", r.status, r.body)
		}
		if cost, balance, resets := pointsError(t, r); cost != 1 || balance != 0 || resets == nil || !resets.Equal(w.ResetsAt) {
			t.Fatalf("the refusal: cost %d balance %d resetsAt %v: %s", cost, balance, resets, r.body)
		}
		r = e.call("POST", "/v1/practice-sets", paidSetOf("economics", 1), me)
		if r.status != 403 || r.errorCode(t) != "insufficient_points" {
			t.Fatalf("the 21st question with usePoints and no points: %d %s", r.status, r.body)
		}
		if cost, balance, _ := pointsError(t, r); cost != 1 || balance != 0 {
			t.Fatalf("insufficient: cost %d balance %d", cost, balance)
		}
		if n := e.count(`SELECT count(*) FROM attempts WHERE profile_id = $1`, id); n != 3 {
			t.Fatalf("%d sets stored, want 3: a refused one must not be kept", n)
		}
		if n := e.count(`SELECT questions_served FROM daily_usage WHERE profile_id = $1`, id); n != 20 {
			t.Fatalf("refusals were counted: %d served", n)
		}

		e.give(admin, id, 5)
		// Still never silent: points in the wallet are not spent without the flag.
		if r := e.call("POST", "/v1/practice-sets", setOf("economics", 1), me); r.status != 403 || r.errorCode(t) != "daily_limit_reached" {
			t.Fatalf("points were spent without being asked: %d %s", r.status, r.body)
		} else if cost, balance, _ := pointsError(t, r); cost != 1 || balance != 5 {
			t.Fatalf("the refusal with points in hand: cost %d balance %d", cost, balance)
		}
		paid := e.newSet(me, paidSetOf("economics", 1))
		if paid.QuestionCount != 1 || paid.PointsCharged == nil || *paid.PointsCharged != 1 || paid.ShortenedByLimit != nil {
			t.Fatalf("the paid 21st question: %+v", paid)
		}
		after := e.wallet(me)
		if after.Balance != 4 || after.QuestionsServedToday != 21 || after.FreeQuestionsLeftToday != 0 {
			t.Fatalf("after one paid question: %+v", after)
		}
		list := e.entries(me, "")
		if len(list.Data) != 2 || list.Data[0].Kind != api.Spend || list.Data[0].Delta != -1 || list.Data[0].BalanceAfter != 4 ||
			list.Data[0].AttemptId == nil || *list.Data[0].AttemptId != paid.Id || list.Data[1].Kind != api.Adjustment || list.Data[1].Delta != 5 {
			t.Fatalf("the ledger: %+v", list.Data)
		}
		// The student is not shown which admin adjusted their balance, or the admin's note.
		if list.Data[1].ActorId != nil || list.Data[1].Note != nil {
			t.Fatalf("the student's ledger shows staff details: %+v", list.Data[1])
		}

		// Coming back to a set already served costs nothing, and neither does answering it.
		r = e.call("GET", "/v1/practice-sets/"+paid.Id.String(), nil, me)
		var again api.PracticeSet
		r.decode(t, &again)
		if r.status != 200 || again.PointsCharged == nil || *again.PointsCharged != 1 {
			t.Fatalf("resume: %d %s", r.status, r.body)
		}
		right, _ := e.correctOption(first.Questions[0])
		e.answer(me, first.Id, first.Questions[0].Id, right)
		if w := e.wallet(me); w.Balance != 4 || w.QuestionsServedToday != 21 {
			t.Fatalf("resuming or answering cost something: %+v", w)
		}
		// /v1/me carries the balance.
		var prof api.Profile
		e.call("GET", "/v1/me", nil, me).decode(t, &prof)
		if prof.Wallet == nil || prof.Wallet.Balance != 4 {
			t.Fatalf("/v1/me wallet: %+v", prof.Wallet)
		}
	})

	scenario("without usePoints a set is cut to the free questions left, and says so", func(t *testing.T) {
		id, me := e.student()
		e.give(admin, id, 50)
		e.newSet(me, setOf("mathematics", 10))
		e.newSet(me, setOf("physics", 6))
		short := e.newSet(me, setOf("chemistry", 10))
		if short.QuestionCount != 4 || len(short.Questions) != 4 || short.ShortenedByLimit == nil || !*short.ShortenedByLimit || short.PointsCharged != nil {
			t.Fatalf("the last set: %d questions, shortened=%v charged=%v", short.QuestionCount, short.ShortenedByLimit, short.PointsCharged)
		}
		r := e.call("GET", "/v1/practice-sets/"+short.Id.String(), nil, me)
		var again api.PracticeSet
		r.decode(t, &again)
		if again.ShortenedByLimit == nil || !*again.ShortenedByLimit || again.QuestionCount != 4 {
			t.Fatalf("read again: %s", r.body)
		}
		if w := e.wallet(me); w.QuestionsServedToday != 20 || w.Balance != 50 {
			t.Fatalf("a shortened set must cost nothing: %+v", w)
		}
	})

	scenario("a 10-question set with 4 free left and usePoints is served whole and charges 6", func(t *testing.T) {
		id, me := e.student()
		e.give(admin, id, 10)
		e.newSet(me, setOf("mathematics", 10))
		e.newSet(me, setOf("physics", 6))
		set := e.newSet(me, paidSetOf("chemistry", 10))
		if set.QuestionCount != 10 || set.ShortenedByLimit != nil || set.PointsCharged == nil || *set.PointsCharged != 6 {
			t.Fatalf("the set: %d questions, charged %v", set.QuestionCount, set.PointsCharged)
		}
		if w := e.wallet(me); w.Balance != 4 || w.QuestionsServedToday != 26 || w.FreeQuestionsLeftToday != 0 {
			t.Fatalf("after: %+v", w)
		}
		if n := e.count(`SELECT count(*) FROM wallet_entries WHERE profile_id = $1 AND kind = 'spend' AND delta = -6 AND attempt_id = $2`, id, set.Id); n != 1 {
			t.Fatalf("%d spend entries for the set, want 1", n)
		}
	})

	scenario("a set or exam that costs more than the student agreed to is refused with the price now, and charges nothing", func(t *testing.T) {
		id, me := e.student()
		e.give(admin, id, 100)
		e.newSet(me, setOf("physics", 9))
		e.newSet(me, setOf("chemistry", 9))
		// The student saw "8 points" for ten questions; another device has since taken a free one.
		e.newSet(me, setOf("biology", 1))
		body := with(paidSetOf("mathematics", 10), map[string]any{"maxPoints": 8, "clientRequestId": uuid.New()})
		r := e.call("POST", "/v1/practice-sets", body, me)
		if r.status != 403 || r.errorCode(t) != "points_required" {
			t.Fatalf("over the limit: %d %s", r.status, r.body)
		}
		if cost, balance, _ := pointsError(t, r); cost != 9 || balance != 100 {
			t.Fatalf("cost %d, balance %d", cost, balance)
		}
		if w := e.wallet(me); w.Balance != 100 || w.FreeQuestionsLeftToday != 1 {
			t.Fatalf("a refused set changed the wallet: %+v", w)
		}
		// Agreeing to the new price goes through under the same request id, at exactly that price.
		body["maxPoints"] = 9
		if set := e.newSet(me, body); set.QuestionCount != 10 || set.PointsCharged == nil || *set.PointsCharged != 9 {
			t.Fatalf("after agreeing: %+v", set)
		}

		r = e.call("POST", "/v1/mock-exams", paper, me)
		if r.status != 201 {
			t.Fatalf("the free mock: %d %s", r.status, r.body)
		}
		var free api.MockExam
		r.decode(t, &free)
		if r := e.call("POST", "/v1/mock-exams/"+free.Id.String()+"/submit", nil, me); r.status != 200 {
			t.Fatalf("submit: %d %s", r.status, r.body)
		}
		r = e.call("POST", "/v1/mock-exams", with(paper, map[string]any{"usePoints": true, "maxPoints": 19}), me)
		if r.status != 403 || r.errorCode(t) != "points_required" {
			t.Fatalf("a mock over the limit: %d %s", r.status, r.body)
		}
		if w := e.wallet(me); w.Balance != 91 {
			t.Fatalf("balance %d", w.Balance)
		}
		if r := e.call("POST", "/v1/mock-exams", with(paper, map[string]any{"usePoints": true, "maxPoints": 20}), me); r.status != 201 {
			t.Fatalf("a mock at the limit: %d %s", r.status, r.body)
		}
		if w := e.wallet(me); w.Balance != 71 {
			t.Fatalf("balance %d", w.Balance)
		}
	})

	scenario("too few points: nothing is served and nothing is charged", func(t *testing.T) {
		id, me := e.student()
		e.give(admin, id, 3)
		e.newSet(me, setOf("mathematics", 10))
		e.newSet(me, setOf("physics", 6))
		r := e.call("POST", "/v1/practice-sets", paidSetOf("chemistry", 10), me)
		if r.status != 403 || r.errorCode(t) != "insufficient_points" {
			t.Fatalf("6 points needed, 3 held: %d %s", r.status, r.body)
		}
		if cost, balance, _ := pointsError(t, r); cost != 6 || balance != 3 {
			t.Fatalf("needed %d, balance %d; want 6 and 3", cost, balance)
		}
		if w := e.wallet(me); w.Balance != 3 || w.QuestionsServedToday != 16 || w.FreeQuestionsLeftToday != 4 {
			t.Fatalf("a refused set changed something: %+v", w)
		}
		if n := e.count(`SELECT count(*) FROM attempts WHERE profile_id = $1`, id); n != 2 {
			t.Fatalf("%d sets stored, want 2", n)
		}
		// The four free ones are still there to be had.
		if s := e.newSet(me, setOf("chemistry", 10)); s.QuestionCount != 4 {
			t.Fatalf("the free remainder: %d questions", s.QuestionCount)
		}
	})

	scenario("a repeated request is charged once", func(t *testing.T) {
		id, me := e.student()
		e.give(admin, id, 30)
		e.newSet(me, setOf("mathematics", 10))
		e.newSet(me, setOf("physics", 10))
		body := paidSetOf("chemistry", 10)
		body["clientRequestId"] = uuid.New()
		made := e.newSet(me, body)
		for range 3 {
			if again := e.newSet(me, body); again.Id != made.Id || again.PointsCharged == nil || *again.PointsCharged != 10 {
				t.Fatalf("the repeat made another set or lost its charge: %+v", again.PointsCharged)
			}
		}
		if w := e.wallet(me); w.Balance != 20 || w.QuestionsServedToday != 30 {
			t.Fatalf("the repeats were charged or counted: %+v", w)
		}
		// A repeat with the wallet now empty is still the same set, not a refusal.
		e.give(admin, id, -20)
		if again := e.newSet(me, body); again.Id != made.Id {
			t.Fatal("a repeat with an empty wallet was not recognised")
		}
	})

	scenario("the same paid request sent many times at once makes one set and one charge", func(t *testing.T) {
		id, me := e.student()
		e.give(admin, id, 10)
		e.newSet(me, setOf("mathematics", 10))
		e.newSet(me, setOf("physics", 10))
		body := paidSetOf("chemistry", 10)
		body["clientRequestId"] = uuid.New()
		var wg sync.WaitGroup
		ids := make(chan uuid.UUID, 8)
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r := e.call("POST", "/v1/practice-sets", body, me)
				if r.status != 201 {
					t.Errorf("a copy of the request: %d %s", r.status, r.body)
					return
				}
				var s api.PracticeSet
				r.decode(t, &s)
				ids <- s.Id
			}()
		}
		wg.Wait()
		close(ids)
		seen := map[uuid.UUID]bool{}
		for id := range ids {
			seen[id] = true
		}
		if len(seen) != 1 {
			t.Fatalf("%d different sets answered, want 1", len(seen))
		}
		if w := e.wallet(me); w.Balance != 0 || w.QuestionsServedToday != 30 {
			t.Fatalf("after 8 copies: %+v", w)
		}
		if n := e.count(`SELECT count(*) FROM wallet_entries WHERE profile_id = $1 AND kind = 'spend'`, id); n != 1 {
			t.Fatalf("%d charges, want 1", n)
		}
	})

	scenario("paid sets started at the same moment cannot overdraw the wallet", func(t *testing.T) {
		id, me := e.student()
		e.give(admin, id, 10)
		e.newSet(me, setOf("mathematics", 10))
		e.newSet(me, setOf("physics", 10))
		subjects := []string{"mathematics", "physics", "chemistry", "economics", "biology", "english-language", "government", "geography"}
		var (
			wg              sync.WaitGroup
			mu              sync.Mutex
			served, refused int
		)
		for _, subject := range subjects {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r := e.call("POST", "/v1/practice-sets", paidSetOf(subject, 3), me)
				mu.Lock()
				defer mu.Unlock()
				switch {
				case r.status == 201:
					served++
				case r.status == 403 && r.errorCode(t) == "insufficient_points":
					refused++
				default:
					t.Errorf("%s: %d %s", subject, r.status, r.body)
				}
			}()
		}
		wg.Wait()
		// 10 points buy three sets of 3; the other five are refused and one point is left.
		if served != 3 || refused != 5 {
			t.Fatalf("%d served and %d refused, want 3 and 5", served, refused)
		}
		if w := e.wallet(me); w.Balance != 1 || w.QuestionsServedToday != 29 {
			t.Fatalf("after the race: %+v", w)
		}
		if n := e.count(`SELECT coalesce(sum(delta), 0) FROM wallet_entries WHERE profile_id = $1 AND kind = 'spend'`, id); n != -9 {
			t.Fatalf("spent %d, want -9", n)
		}
	})

	scenario("free sets started at the same moment cannot pass the allowance", func(t *testing.T) {
		id, me := e.student()
		subjects := []string{"mathematics", "physics", "chemistry", "economics", "biology", "english-language", "government", "geography"}
		var (
			wg      sync.WaitGroup
			mu      sync.Mutex
			served  int
			refused int
		)
		for _, subject := range subjects {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r := e.call("POST", "/v1/practice-sets", setOf(subject, 6), me)
				mu.Lock()
				defer mu.Unlock()
				switch r.status {
				case 201:
					var s api.PracticeSet
					r.decode(t, &s)
					served += s.QuestionCount
				case 403:
					refused++
				default:
					t.Errorf("%s: %d %s", subject, r.status, r.body)
				}
			}()
		}
		wg.Wait()
		// 8 requests for 6: three whole sets, one of 2, four refusals.
		if served != 20 || refused != 4 {
			t.Fatalf("served %d questions and refused %d requests, want 20 and 4", served, refused)
		}
		if n := e.count(`SELECT questions_served FROM daily_usage WHERE profile_id = $1`, id); n != 20 {
			t.Fatalf("the count for today is %d, want 20", n)
		}
		if n := e.count(`SELECT coalesce(sum(question_count), 0) FROM attempts WHERE profile_id = $1`, id); n != 20 {
			t.Fatalf("the stored sets hold %d questions, want 20", n)
		}
	})

	scenario("a new day in Nigeria brings the free questions back", func(t *testing.T) {
		id, me := e.student()
		e.newSet(me, setOf("mathematics", 10))
		e.newSet(me, setOf("physics", 10))
		if r := e.call("POST", "/v1/practice-sets", setOf("chemistry", 5), me); r.status != 403 {
			t.Fatalf("at the limit: %d", r.status)
		}
		// Yesterday's count is yesterday's.
		if _, err := e.st.Pool().Exec(context.Background(), `UPDATE daily_usage SET day = day - 1 WHERE profile_id = $1`, id); err != nil {
			t.Fatal(err)
		}
		if w := e.wallet(me); w.QuestionsServedToday != 0 || w.FreeQuestionsLeftToday != 20 {
			t.Fatalf("after midnight: %+v", w)
		}
		if s := e.newSet(me, paidSetOf("chemistry", 5)); s.QuestionCount != 5 || s.PointsCharged != nil {
			t.Fatalf("the first set of the new day: %d questions, charged %v", s.QuestionCount, s.PointsCharged)
		}
	})

	scenario("questions from the missed bank count, and cost, like any others", func(t *testing.T) {
		id, me := e.student()
		e.give(admin, id, 5)
		set := e.newSet(me, setOf("physics", 10))
		_, wrong := e.correctOption(set.Questions[0])
		e.answer(me, set.Id, set.Questions[0].Id, wrong)
		e.newSet(me, setOf("mathematics", 10))
		retry := map[string]any{"examCode": "utme", "subjectSlug": "physics", "count": 10, "source": "missed"}
		if r := e.call("POST", "/v1/practice-sets", retry, me); r.status != 403 || r.errorCode(t) != "daily_limit_reached" {
			t.Fatalf("a missed set past the allowance: %d %s", r.status, r.body)
		}
		s := e.newSet(me, with(retry, spend))
		if s.QuestionCount != 1 || s.PointsCharged == nil || *s.PointsCharged != 1 {
			t.Fatalf("the paid missed set: %d questions, charged %v", s.QuestionCount, s.PointsCharged)
		}
		if w := e.wallet(me); w.Balance != 4 {
			t.Fatalf("balance %d, want 4", w.Balance)
		}
	})

	plan := func(t *testing.T, me map[string]string, body map[string]any) api.MockPlan {
		t.Helper()
		r := e.call("POST", "/v1/mock-exams/plan", body, me)
		if r.status != 200 {
			t.Fatalf("plan: %d %s", r.status, r.body)
		}
		var p api.MockPlan
		r.decode(t, &p)
		if p.CostPoints == nil || p.BalancePoints == nil || p.FreeMocksLeft == nil {
			t.Fatalf("the plan does not say what the exam costs: %s", r.body)
		}
		return p
	}

	scenario("the first mock exam is free; after it a subject mock costs 20 points and a sitting 50", func(t *testing.T) {
		id, me := e.student()
		if p := plan(t, me, sitting); *p.CostPoints != 0 || *p.FreeMocksLeft != 1 || *p.BalancePoints != 0 {
			t.Fatalf("before the first mock: cost %d, free left %d", *p.CostPoints, *p.FreeMocksLeft)
		}
		// usePoints on the free one spends nothing.
		first := e.startMock(me, with(paper, spend))
		if first.PointsCharged != nil {
			t.Fatalf("the free mock was charged: %v", *first.PointsCharged)
		}
		// The mock's questions are not taken out of the day's practice questions.
		if w := e.wallet(me); w.QuestionsServedToday != 0 || w.FreeMocksLeft != 0 || w.Balance != 0 {
			t.Fatalf("after the free mock: %+v", w)
		}
		if r := e.call("POST", "/v1/mock-exams/"+first.Id.String()+"/submit", nil, me); r.status != 200 {
			t.Fatalf("submit: %d %s", r.status, r.body)
		}

		// Finished or not, it was the free one. The plan now quotes a price for each kind.
		if p := plan(t, me, paper); *p.CostPoints != 20 || *p.FreeMocksLeft != 0 {
			t.Fatalf("a subject mock after the free one: cost %d", *p.CostPoints)
		}
		if p := plan(t, me, sitting); *p.CostPoints != 50 {
			t.Fatalf("a sitting after the free one: cost %d", *p.CostPoints)
		}
		r := e.call("POST", "/v1/mock-exams", paper, me)
		if r.status != 403 || r.errorCode(t) != "points_required" {
			t.Fatalf("the second mock without usePoints: %d %s", r.status, r.body)
		}
		if cost, balance, _ := pointsError(t, r); cost != 20 || balance != 0 {
			t.Fatalf("points_required: cost %d balance %d", cost, balance)
		}
		e.give(admin, id, 19)
		r = e.call("POST", "/v1/mock-exams", with(paper, spend), me)
		if r.status != 403 || r.errorCode(t) != "insufficient_points" {
			t.Fatalf("the second mock with 19 points: %d %s", r.status, r.body)
		}
		if cost, balance, _ := pointsError(t, r); cost != 20 || balance != 19 {
			t.Fatalf("insufficient_points: cost %d balance %d", cost, balance)
		}
		if n := e.count(`SELECT count(*) FROM attempts WHERE profile_id = $1 AND kind = 'mock'`, id); n != 1 {
			t.Fatalf("%d mock exams stored, want 1: a refused start must leave nothing", n)
		}
		// A start that fails for another reason charges nothing either.
		bad := map[string]any{"examCode": "utme", "subjectSlugs": []string{"no-such-subject"}, "usePoints": true}
		if r := e.call("POST", "/v1/mock-exams", bad, me); r.status != 422 {
			t.Fatalf("a mock in a subject that does not exist: %d %s", r.status, r.body)
		}
		if w := e.wallet(me); w.Balance != 19 {
			t.Fatalf("refused starts were charged: balance %d", w.Balance)
		}

		e.give(admin, id, 81) // 100 in hand
		// Points in hand are still not spent without the flag.
		if r := e.call("POST", "/v1/mock-exams", paper, me); r.status != 403 || r.errorCode(t) != "points_required" {
			t.Fatalf("points were spent without being asked: %d %s", r.status, r.body)
		}
		subject := e.startMock(me, with(paper, spend))
		if subject.PointsCharged == nil || *subject.PointsCharged != 20 {
			t.Fatalf("a subject mock charged %v, want 20", subject.PointsCharged)
		}
		if p := plan(t, me, sitting); *p.CostPoints != 50 || *p.BalancePoints != 80 {
			t.Fatalf("the plan after paying: cost %d balance %d", *p.CostPoints, *p.BalancePoints)
		}
		// Coming back to it is free, and handing it in early brings nothing back.
		if got := e.getMock(me, subject.Id); got.PointsCharged == nil || *got.PointsCharged != 20 {
			t.Fatalf("read again: charged %v", got.PointsCharged)
		}
		if r := e.call("POST", "/v1/mock-exams/"+subject.Id.String()+"/submit", nil, me); r.status != 200 {
			t.Fatalf("submit: %d %s", r.status, r.body)
		}
		if w := e.wallet(me); w.Balance != 80 {
			t.Fatalf("after a subject mock, read and handed in: balance %d, want 80", w.Balance)
		}
		whole := e.startMock(me, with(sitting, spend))
		if whole.PointsCharged == nil || *whole.PointsCharged != 50 {
			t.Fatalf("a sitting charged %v, want 50", whole.PointsCharged)
		}
		if w := e.wallet(me); w.Balance != 30 {
			t.Fatalf("after a sitting: balance %d, want 30", w.Balance)
		}
		if n := e.count(`SELECT count(*) FROM wallet_entries WHERE profile_id = $1 AND kind = 'spend' AND attempt_id IN ($2, $3)`, id, subject.Id, whole.Id); n != 2 {
			t.Fatalf("%d charges for the two exams, want 2", n)
		}
		// Practice is untouched by any of it, once the exam is over.
		if r := e.call("POST", "/v1/mock-exams/"+whole.Id.String()+"/submit", nil, me); r.status != 200 {
			t.Fatalf("submit: %d %s", r.status, r.body)
		}
		if s := e.newSet(me, setOf("mathematics", 10)); s.QuestionCount != 10 || s.PointsCharged != nil {
			t.Fatalf("practice after the mocks: %d questions", s.QuestionCount)
		}
	})

	scenario("mock exams started at the same moment: one is free and the rest are refused", func(t *testing.T) {
		id, me := e.student()
		var (
			wg      sync.WaitGroup
			mu      sync.Mutex
			started int
		)
		for range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r := e.call("POST", "/v1/mock-exams", paper, me)
				mu.Lock()
				defer mu.Unlock()
				switch {
				case r.status == 201:
					started++
				case r.status == 403 && r.errorCode(t) == "points_required":
				default:
					t.Errorf("unexpected answer: %d %s", r.status, r.body)
				}
			}()
		}
		wg.Wait()
		if n := e.count(`SELECT count(*) FROM attempts WHERE profile_id = $1 AND kind = 'mock'`, id); started != 1 || n != 1 {
			t.Fatalf("%d starts answered 201 and %d exams are stored, want 1 and 1", started, n)
		}
	})

	finish := func(t *testing.T, me map[string]string, id uuid.UUID) {
		t.Helper()
		if r := e.call("POST", "/v1/mock-exams/"+id.String()+"/submit", nil, me); r.status != 200 {
			t.Fatalf("submit: %d %s", r.status, r.body)
		}
	}

	scenario("paid mock exams started at the same moment are charged for exactly the one that starts", func(t *testing.T) {
		id, me := e.student()
		finish(t, me, e.startMock(me, paper).Id) // the free one
		e.give(admin, id, 45)
		var (
			wg      sync.WaitGroup
			mu      sync.Mutex
			started []uuid.UUID
		)
		for range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r := e.call("POST", "/v1/mock-exams", with(paper, spend), me)
				mu.Lock()
				defer mu.Unlock()
				switch {
				case r.status == 201:
					var m api.MockExam
					r.decode(t, &m)
					started = append(started, m.Id)
				case r.status == 409 && r.errorCode(t) == "conflict":
					// One exam at a time: the others find the first in progress.
				default:
					t.Errorf("unexpected answer: %d %s", r.status, r.body)
				}
			}()
		}
		wg.Wait()
		if len(started) != 1 {
			t.Fatalf("%d exams started, want 1", len(started))
		}
		if w := e.wallet(me); w.Balance != 25 {
			t.Fatalf("balance %d, want 25: the refused starts must not be charged", w.Balance)
		}
		// One more can be paid for, and then the wallet cannot cover another.
		finish(t, me, started[0])
		finish(t, me, e.startMock(me, with(paper, spend)).Id)
		r := e.call("POST", "/v1/mock-exams", with(paper, spend), me)
		if r.status != 403 || r.errorCode(t) != "insufficient_points" {
			t.Fatalf("a mock with 5 points: %d %s", r.status, r.body)
		}
		if w := e.wallet(me); w.Balance != 5 {
			t.Fatalf("balance %d, want 5", w.Balance)
		}
		if n := e.count(`SELECT count(*) FROM attempts WHERE profile_id = $1 AND kind = 'mock'`, id); n != 3 {
			t.Fatalf("%d mock exams stored, want 3", n)
		}
	})

	scenario("a repeated mock start returns the exam and is charged once", func(t *testing.T) {
		id, me := e.student()
		free := map[string]any{"examCode": "utme", "subjectSlugs": []string{"mathematics"}, "clientRequestId": uuid.New()}
		first := e.startMock(me, free)
		if again := e.startMock(me, free); again.Id != first.Id {
			t.Fatal("the repeat of the free start made another exam")
		}
		finish(t, me, first.Id)
		e.give(admin, id, 20)
		paid := map[string]any{"examCode": "utme", "subjectSlugs": []string{"physics"}, "clientRequestId": uuid.New(), "usePoints": true}
		var wg sync.WaitGroup
		ids := make(chan uuid.UUID, 6)
		for range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r := e.call("POST", "/v1/mock-exams", paid, me)
				if r.status != 201 {
					t.Errorf("a copy of the start: %d %s", r.status, r.body)
					return
				}
				var m api.MockExam
				r.decode(t, &m)
				ids <- m.Id
			}()
		}
		wg.Wait()
		close(ids)
		seen := map[uuid.UUID]bool{}
		for id := range ids {
			seen[id] = true
		}
		if len(seen) != 1 {
			t.Fatalf("%d different exams answered, want 1", len(seen))
		}
		// And once more with the wallet empty: still the same exam, not a refusal.
		if again := e.startMock(me, paid); !seen[again.Id] {
			t.Fatal("a later repeat started another exam")
		}
		if w := e.wallet(me); w.Balance != 0 {
			t.Fatalf("balance %d, want 0", w.Balance)
		}
		if n := e.count(`SELECT count(*) FROM wallet_entries WHERE profile_id = $1 AND kind = 'spend'`, id); n != 1 {
			t.Fatalf("%d charges, want 1", n)
		}
	})

	scenario("staff are neither limited nor charged", func(t *testing.T) {
		id, editor := e.person("Ada", service.RoleEditor)
		e.give(admin, id, 7)
		for _, subject := range []string{"mathematics", "physics", "chemistry"} {
			if s := e.newSet(editor, paidSetOf(subject, 10)); s.QuestionCount != 10 || s.ShortenedByLimit != nil || s.PointsCharged != nil {
				t.Fatalf("%s: %d questions, charged %v", subject, s.QuestionCount, s.PointsCharged)
			}
		}
		for range 2 {
			m := e.startMock(editor, with(paper, spend))
			if m.PointsCharged != nil {
				t.Fatalf("staff were charged for a mock exam: %d", *m.PointsCharged)
			}
			if r := e.call("POST", "/v1/mock-exams/"+m.Id.String()+"/submit", nil, editor); r.status != 200 {
				t.Fatalf("submit: %d %s", r.status, r.body)
			}
		}
		if p := plan(t, editor, sitting); *p.CostPoints != 0 {
			t.Fatalf("the plan quotes staff a price: %d", *p.CostPoints)
		}
		if w := e.wallet(editor); !w.Staff || w.Balance != 7 || w.QuestionsServedToday != 30 {
			t.Fatalf("an editor's wallet: %+v", w)
		}
	})

	scenario("a guest's one free set is as it was, and a guest holds no points", func(t *testing.T) {
		r := e.call("POST", "/v1/guest-sessions", nil, nil)
		var g api.GuestSession
		r.decode(t, &g)
		set := e.newSet(guest(g.Token), paidSetOf("mathematics", 50))
		if set.QuestionCount != service.GuestPracticeQuestions || set.ShortenedByLimit != nil || set.PointsCharged != nil {
			t.Fatalf("the guest set: %d questions", set.QuestionCount)
		}
		if r := e.call("POST", "/v1/practice-sets", paidSetOf("physics", 5), guest(g.Token)); r.status != 403 || r.errorCode(t) != "forbidden" {
			t.Fatalf("a guest's second set: %d %s", r.status, r.body)
		}
		for _, path := range []string{"/v1/me/wallet", "/v1/me/wallet/entries", "/v1/payments"} {
			if r := e.call("GET", path, nil, guest(g.Token)); r.status != 401 {
				t.Fatalf("a guest read %s: %d", path, r.status)
			}
		}
		body := map[string]any{"amountNaira": 200, "clientRequestId": uuid.New()}
		if r := e.call("POST", "/v1/payments", body, guest(g.Token)); r.status != 401 {
			t.Fatalf("a guest opened a top-up: %d %s", r.status, r.body)
		}
	})

	scenario("the ledger is read newest first, a page at a time, and only by its owner", func(t *testing.T) {
		id, me := e.student()
		otherID, other := e.student()
		e.give(admin, otherID, 9)
		for i := 1; i <= 5; i++ {
			e.give(admin, id, i)
		}
		page := e.entries(me, "?limit=2")
		if len(page.Data) != 2 || page.NextCursor == nil || page.Data[0].Delta != 5 || page.Data[1].Delta != 4 || page.Data[0].BalanceAfter != 15 {
			t.Fatalf("the first page: %+v", page)
		}
		var deltas []int64
		for cursor := page.NextCursor; cursor != nil; {
			next := e.entries(me, "?limit=2&cursor="+*cursor)
			for _, x := range next.Data {
				deltas = append(deltas, x.Delta)
			}
			cursor = next.NextCursor
		}
		if len(deltas) != 3 || deltas[0] != 3 || deltas[1] != 2 || deltas[2] != 1 {
			t.Fatalf("the later pages: %v", deltas)
		}
		if got := e.entries(other, ""); len(got.Data) != 1 || got.Data[0].Delta != 9 {
			t.Fatalf("another student's ledger: %+v", got.Data)
		}
		for _, bad := range []string{"abc", "-1", "0", "1.5"} {
			if r := e.call("GET", "/v1/me/wallet/entries?cursor="+bad, nil, me); r.status != 422 {
				t.Fatalf("cursor %q: %d %s", bad, r.status, r.body)
			}
		}
	})

	scenario("every number is whatever the pricing row says", func(t *testing.T) {
		_, err := e.st.Pool().Exec(context.Background(),
			`UPDATE pricing SET free_questions_per_day = 3, points_per_extra_question = 2, points_per_subject_mock = 7, points_per_sitting_mock = 11, free_mock_exams = 0`)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := e.st.Pool().Exec(context.Background(),
				`UPDATE pricing SET points_per_extra_question = 1, points_per_subject_mock = 20, points_per_sitting_mock = 50`); err != nil {
				t.Fatal(err)
			}
			e.shippedPricing()
		}()
		id, me := e.student()
		e.give(admin, id, 30)
		if s := e.newSet(me, setOf("mathematics", 10)); s.QuestionCount != 3 || s.ShortenedByLimit == nil {
			t.Fatalf("with 3 free questions: %d questions", s.QuestionCount)
		}
		if s := e.newSet(me, paidSetOf("physics", 4)); s.PointsCharged == nil || *s.PointsCharged != 8 {
			t.Fatalf("4 questions at 2 points: charged %v", s.PointsCharged)
		}
		if p := plan(t, me, paper); *p.CostPoints != 7 || *p.FreeMocksLeft != 0 {
			t.Fatalf("a subject mock: cost %d", *p.CostPoints)
		}
		if m := e.startMock(me, with(sitting, spend)); m.PointsCharged == nil || *m.PointsCharged != 11 {
			t.Fatalf("a sitting: charged %v", m.PointsCharged)
		}
		if w := e.wallet(me); w.Balance != 11 || w.FreeQuestionsPerDay != 3 {
			t.Fatalf("the wallet: %+v", w)
		}
		var prices api.Pricing
		e.call("GET", "/v1/pricing", nil, nil).decode(t, &prices)
		if prices.FreeQuestionsPerDay != 3 || prices.PointsPerExtraQuestion != 2 || prices.PointsPerSubjectMock != 7 || prices.PointsPerSittingMock != 11 || prices.FreeMockExams != 0 {
			t.Fatalf("the public pricing: %+v", prices)
		}
	})

	scenario("the wallet table itself refuses a negative balance", func(t *testing.T) {
		id, _ := e.student()
		e.give(admin, id, 5)
		_, err := e.st.Pool().Exec(context.Background(), `UPDATE wallets SET balance = -1 WHERE profile_id = $1`, id)
		if err == nil {
			t.Fatal("the database accepted a negative balance")
		}
		_, err = e.st.Pool().Exec(context.Background(),
			`INSERT INTO wallet_entries (profile_id, delta, balance_after, kind) VALUES ($1, -6, -1, 'adjustment')`, id)
		if err == nil {
			t.Fatal("the database accepted an entry that leaves a negative balance")
		}
		if n := e.count(`SELECT balance FROM wallets WHERE profile_id = $1`, id); n != 5 {
			t.Fatalf("balance %s", strconv.Itoa(n))
		}
	})
}
