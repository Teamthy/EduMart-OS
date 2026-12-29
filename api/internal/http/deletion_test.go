package http_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/google/uuid"
)

// authService stands for the auth service's admin API.
type authService struct {
	mu      sync.Mutex
	down    bool
	deleted []uuid.UUID
}

func (a *authService) DeleteUser(_ context.Context, id uuid.UUID) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.down {
		return errors.New("connection refused")
	}
	a.deleted = append(a.deleted, id)
	return nil
}

// mentions lists every place in the database that still holds this account's id.
func (e *env) mentions(id uuid.UUID) []string {
	e.t.Helper()
	ctx := context.Background()
	rows, err := e.st.Pool().Query(ctx, `
		SELECT c.table_name, c.column_name FROM information_schema.columns c
		JOIN information_schema.tables t USING (table_schema, table_name)
		WHERE c.table_schema = 'public' AND t.table_type = 'BASE TABLE' AND c.data_type IN ('uuid', 'text', 'jsonb')
		ORDER BY 1, 2`)
	if err != nil {
		e.t.Fatal(err)
	}
	var columns [][2]string
	for rows.Next() {
		var c [2]string
		if err := rows.Scan(&c[0], &c[1]); err != nil {
			e.t.Fatal(err)
		}
		columns = append(columns, c)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, c := range columns {
		if e.count(fmt.Sprintf(`SELECT count(*) FROM %q WHERE %q::text LIKE '%%' || $1 || '%%'`, c[0], c[1]), id.String()) > 0 {
			out = append(out, c[0]+"."+c[1])
		}
	}
	return out
}

func TestAccountDeletion(t *testing.T) {
	e := newEnv(t, 100000)
	ctx := context.Background()
	signIns := &authService{}
	_, admin := e.person("Ada", "admin")
	goodbye := func(auth map[string]string, points int64) response {
		return e.call("POST", "/v1/me/deletion", map[string]any{"pointsLost": points}, auth)
	}

	t.Run("refused where the sign-in cannot be deleted", func(t *testing.T) {
		id, me := e.student()
		if r := goodbye(me, 0); r.status != 503 || r.errorCode(t) != "deletion_unavailable" {
			t.Fatalf("%d %s", r.status, r.body)
		}
		if e.count(`SELECT count(*) FROM profiles WHERE id = $1`, id) != 1 {
			t.Fatal("the account was deleted")
		}
	})

	e.signIns = signIns
	e.server.Config.Handler = e.handler(e.verifier, e.rateLimit)

	t.Run("everything goes, and the old token cannot bring it back", func(t *testing.T) {
		id, me := e.student()
		_, other := e.student()
		e.give(admin, id, 300)

		// A guest trial moved into the account, answers, a bookmark, a report, a mock exam and
		// a payment.
		set := e.newSet(me, setOf("mathematics", 5))
		q := set.Questions[0]
		_, wrong := e.correctOption(q)
		e.answer(me, set.Id, q.Id, wrong)
		if r := e.call("PUT", "/v1/bookmarks/"+q.Id.String(), nil, me); r.status >= 300 {
			t.Fatalf("bookmark: %d %s", r.status, r.body)
		}
		rep := e.report(me, q.Id, "typo", "A spelling mistake")
		e.startMock(me, map[string]any{"examCode": "utme", "subjectSlugs": []string{"physics"}})
		for _, sql := range []string{
			`INSERT INTO guest_sessions (token_hash, claimed_by, claimed_at, expires_at) VALUES ('\x01', $1, now(), now())`,
			`INSERT INTO payments (profile_id, reference, amount_kobo, points, status, client_request_id) VALUES ($1, 'edm_kept', 20000, 200, 'succeeded', gen_random_uuid())`,
			`INSERT INTO wallet_entries (profile_id, delta, balance_after, kind, payment_id) SELECT $1, 200, 500, 'topup', id FROM payments WHERE reference = 'edm_kept'`,
			`UPDATE wallets SET balance = 500 WHERE profile_id = $1`,
		} {
			if _, err := e.st.Pool().Exec(ctx, sql, id); err != nil {
				t.Fatal(err)
			}
		}
		if found := e.mentions(id); len(found) < 8 {
			t.Fatalf("the check for leftovers finds too little to be trusted: %v", found)
		}

		if r := goodbye(me, 300); r.status != 409 {
			t.Fatalf("deleted although the balance was not the one shown: %d %s", r.status, r.body)
		}
		signIns.down = true
		if r := goodbye(me, 500); r.status != 503 || r.errorCode(t) != "deletion_unavailable" {
			t.Fatalf("auth service down: %d %s", r.status, r.body)
		}
		signIns.down = false
		if w := e.wallet(me); w.Balance != 500 {
			t.Fatalf("a deletion that failed changed something: %+v", w)
		}
		if r := goodbye(me, 500); r.status != 204 {
			t.Fatalf("delete: %d %s", r.status, r.body)
		}
		if len(signIns.deleted) != 1 || signIns.deleted[0] != id {
			t.Fatalf("sign-ins deleted: %v", signIns.deleted)
		}

		for _, path := range []string{"/v1/me", "/v1/me/wallet", "/v1/me/progress"} {
			if r := e.call("GET", path, nil, me); r.status != 401 {
				t.Errorf("%s with the old token: %d %s", path, r.status, r.body)
			}
		}
		if r := goodbye(me, 500); r.status != 401 {
			t.Errorf("deleting twice: %d", r.status)
		}

		// Only the note that it happened, and what staff did to the balance, still name the id.
		for _, where := range e.mentions(id) {
			if where != "deleted_accounts.profile_id" && where != "audit_log.entity_id" {
				t.Errorf("%s still names the account", where)
			}
		}
		if e.count(`SELECT count(*) FROM payments WHERE reference = 'edm_kept' AND profile_id IS NULL AND amount_kobo = 20000`) != 1 {
			t.Error("the payment record was not kept without its owner")
		}
		if e.count(`SELECT count(*) FROM question_reports WHERE id = $1 AND reporter_id IS NULL`, rep.Id) != 1 {
			t.Error("the report was not kept without its reporter")
		}
		if e.count(`SELECT count(*) FROM audit_log WHERE action = 'account.delete' AND entity_id = $1`, id.String()) != 1 {
			t.Error("the deletion is not in the audit log exactly once")
		}
		if r := e.call("GET", "/v1/me", nil, other); r.status != 200 {
			t.Errorf("another student: %d", r.status)
		}
		e.ledgersBalance(t)
	})

	t.Run("staff give up their role first", func(t *testing.T) {
		id, me := e.person("Bola", "editor")
		if r := goodbye(me, 0); r.status != 403 {
			t.Fatalf("%d %s", r.status, r.body)
		}
		if e.count(`SELECT count(*) FROM profiles WHERE id = $1`, id) != 1 {
			t.Fatal("the account was deleted")
		}
	})

	t.Run("requests arriving meanwhile never leave a live account", func(t *testing.T) {
		for range 10 {
			id, me := e.student()
			var wg sync.WaitGroup
			for i := range 6 {
				wg.Go(func() {
					if i == 3 {
						if r := goodbye(me, 0); r.status != 204 {
							t.Errorf("delete: %d %s", r.status, r.body)
						}
						return
					}
					if r := e.call("GET", "/v1/me", nil, me); r.status != 200 && r.status != 401 {
						t.Errorf("read: %d %s", r.status, r.body)
					}
				})
			}
			wg.Wait()
			if e.count(`SELECT count(*) FROM profiles WHERE id = $1`, id) != 0 {
				t.Fatal("the account came back")
			}
		}
	})

	t.Run("signed out", func(t *testing.T) {
		if r := goodbye(nil, 0); r.status != 401 {
			t.Fatalf("%d", r.status)
		}
	})
}

// Deleting an account must not read whole tables to find what refers to it.
func TestAccountReferencesAreIndexed(t *testing.T) {
	e := newEnv(t, 1000)
	rows, err := e.st.Pool().Query(context.Background(), `
		SELECT c.conrelid::regclass::text || '.' || a.attname
		FROM pg_constraint c
		JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = c.conkey[1]
		WHERE c.contype = 'f'
		  AND c.confrelid::regclass::text IN ('profiles', 'wallets', 'attempts', 'guest_sessions', 'devices', 'study_plans')
		  AND NOT EXISTS (SELECT 1 FROM pg_index i WHERE i.indrelid = c.conrelid AND i.indkey[0] = c.conkey[1]
		                  AND (i.indpred IS NULL OR pg_get_expr(i.indpred, i.indrelid) = '(' || a.attname || ' IS NOT NULL)'))`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var where string
		if err := rows.Scan(&where); err != nil {
			t.Fatal(err)
		}
		t.Errorf("%s has no index", where)
	}
}
