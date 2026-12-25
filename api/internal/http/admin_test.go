package http_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/http/api"
	"github.com/teamthy/edumart/api/internal/service"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// person signs someone in for the first time and gives them staff roles the way only the
// database can: no token says what role its holder has.
func (e *env) person(name string, roles ...string) (uuid.UUID, map[string]string) {
	e.t.Helper()
	id := uuid.New()
	auth := bearer(token(e.t, id, func(c jwt.MapClaims) { c["user_metadata"] = map[string]any{"first_name": name} }))
	if r := e.call("GET", "/v1/me", nil, auth); r.status != 200 {
		e.t.Fatalf("create %s: %d %s", name, r.status, r.body)
	}
	for _, role := range roles {
		if _, err := e.st.GrantRole(context.Background(), db.GrantRoleParams{ProfileID: id, Role: role}); err != nil {
			e.t.Fatal(err)
		}
	}
	return id, auth
}

func (e *env) topic(subject, slug string) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	err := e.st.Pool().QueryRow(context.Background(),
		`SELECT t.id FROM topics t JOIN subjects s ON s.id = t.subject_id WHERE s.slug = $1 AND t.slug = $2`, subject, slug).Scan(&id)
	if err != nil {
		e.t.Fatalf("topic %s/%s: %v", subject, slug, err)
	}
	return id
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.st.Pool().QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// completeQuestion is a question with everything review asks for: option A is correct.
func completeQuestion(subject string, topic uuid.UUID, stem string) map[string]any {
	return map[string]any{
		"subjectSlug": subject, "topicId": topic, "type": "objective", "stem": stem, "lang": "en", "dir": "ltr",
		"difficulty": 2, "explanation": "Because it is.", "source": "Written for the admin tests", "licence": "Original work",
		"options": []map[string]any{
			{"label": "A", "body": "The first choice", "isCorrect": true},
			{"label": "B", "body": "The second choice", "isCorrect": false},
			{"label": "C", "body": "The third choice", "isCorrect": false},
			{"label": "D", "body": "The fourth choice", "isCorrect": false},
		},
	}
}

func (e *env) createQuestion(auth map[string]string, body map[string]any) api.AdminQuestion {
	e.t.Helper()
	r := e.call("POST", "/v1/admin/questions", body, auth)
	if r.status != 201 {
		e.t.Fatalf("create question: %d %s", r.status, r.body)
	}
	var q api.AdminQuestion
	r.decode(e.t, &q)
	return q
}

func (e *env) getQuestion(auth map[string]string, id uuid.UUID) api.AdminQuestion {
	e.t.Helper()
	r := e.call("GET", "/v1/admin/questions/"+id.String(), nil, auth)
	if r.status != 200 {
		e.t.Fatalf("get question: %d %s", r.status, r.body)
	}
	var q api.AdminQuestion
	r.decode(e.t, &q)
	return q
}

func (e *env) transition(auth map[string]string, id uuid.UUID, to, note string) response {
	e.t.Helper()
	body := map[string]any{"to": to}
	if note != "" {
		body["note"] = note
	}
	return e.call("POST", "/v1/admin/questions/"+id.String()+"/transition", body, auth)
}

// move makes a transition that must succeed.
func (e *env) move(auth map[string]string, id uuid.UUID, to, note string) api.AdminQuestion {
	e.t.Helper()
	r := e.transition(auth, id, to, note)
	if r.status != 200 {
		e.t.Fatalf("move %s to %s: %d %s", id, to, r.status, r.body)
	}
	var q api.AdminQuestion
	r.decode(e.t, &q)
	if string(q.Status) != to {
		e.t.Fatalf("moved to %s but the question says %s", to, q.Status)
	}
	return q
}

func (e *env) auditLog(auth map[string]string, query string) []api.AuditEntry {
	e.t.Helper()
	r := e.call("GET", "/v1/admin/audit-log?"+query, nil, auth)
	if r.status != 200 {
		e.t.Fatalf("audit log: %d %s", r.status, r.body)
	}
	var list api.AuditEntryList
	r.decode(e.t, &list)
	return list.Data
}

func actions(entries []api.AuditEntry) string {
	out := make([]string, 0, len(entries))
	for _, a := range entries {
		out = append(out, a.Action)
	}
	return strings.Join(out, " ")
}

// drawn asks, as a brand new student, for every question the subject can serve and reports
// whether the given one is among them. The response is checked for keys on the way.
func (e *env) drawn(subject string, question uuid.UUID) bool {
	e.t.Helper()
	set := e.newSet(bearer(token(e.t, uuid.New(), nil)), map[string]any{"examCode": "utme", "subjectSlug": subject, "count": 50})
	for _, q := range set.Questions {
		if q.Id == question {
			return true
		}
	}
	return false
}

func fieldNames(t *testing.T, r response) string {
	t.Helper()
	var body api.ErrorResponse
	r.decode(t, &body)
	if body.Error.Fields == nil {
		return ""
	}
	names := make([]string, 0, len(*body.Error.Fields))
	for _, f := range *body.Error.Fields {
		names = append(names, f.Field)
	}
	return strings.Join(names, ",")
}

func errorMessage(t *testing.T, r response) string {
	t.Helper()
	var body api.ErrorResponse
	r.decode(t, &body)
	msg := body.Error.Message
	if body.Error.Fields != nil {
		for _, f := range *body.Error.Fields {
			msg += " | " + f.Message
		}
	}
	return msg
}

func TestAdmin(t *testing.T) {
	e := newEnv(t, 1_000_000)
	admin := bearer(token(t, bootstrapAdminID, func(c jwt.MapClaims) { c["user_metadata"] = map[string]any{"first_name": "Ngozi"} }))
	adaID, ada := e.person("Ada", service.RoleEditor)
	_, emeka := e.person("Emeka", service.RoleEditor)
	ritaID, rita := e.person("Rita", service.RoleReviewer)
	studentID, student := e.person("Chidi")

	mechanics := e.topic("physics", "mechanics")

	t.Run("the first admin comes from configuration, once, and it is recorded", func(t *testing.T) {
		var p api.Profile
		for i := 0; i < 3; i++ {
			r := e.call("GET", "/v1/me", nil, admin)
			r.decode(t, &p)
			if r.status != 200 || len(p.Roles) != 2 || p.Roles[0] != api.RoleStudent || p.Roles[1] != api.RoleAdmin {
				t.Fatalf("the configured admin's roles: %d %s", r.status, r.body)
			}
		}
		entries := e.auditLog(admin, "entityType=profile&entityId="+bootstrapAdminID.String())
		if len(entries) != 1 {
			t.Fatalf("the bootstrap was recorded %d times: %+v", len(entries), entries)
		}
		a := entries[0]
		if a.Action != "role.bootstrap" || a.ActorRole != "system" || a.ActorId != nil || a.RequestId == "" || a.After == nil ||
			fmt.Sprint((*a.After)["roles"]) != "[admin]" || fmt.Sprint((*a.Before)["roles"]) != "[]" {
			t.Fatalf("bootstrap entry: %+v", a)
		}

		// Claiming to be an admin in the token changes nothing.
		liar := bearer(token(t, uuid.New(), func(c jwt.MapClaims) {
			c["role"] = "admin"
			c["email"] = "admin@edumart.test"
			c["app_metadata"] = map[string]any{"roles": []string{"admin"}}
		}))
		if r := e.call("GET", "/v1/admin/staff", nil, liar); r.status != 403 {
			t.Fatalf("a token claiming admin was believed: %d %s", r.status, r.body)
		}
	})

	t.Run("every admin route refuses anyone who is not staff", func(t *testing.T) {
		id := uuid.New().String()
		question := completeQuestion("physics", mechanics, "A question nobody may create")
		move := map[string]any{"to": "in_review"}
		routes := []struct {
			method, path, pattern string
			body                  any
		}{
			{"GET", "/v1/admin/overview", "/v1/admin/overview", nil},
			{"GET", "/v1/admin/questions", "/v1/admin/questions", nil},
			{"POST", "/v1/admin/questions", "/v1/admin/questions", question},
			{"POST", "/v1/admin/questions/bulk-transition", "/v1/admin/questions/bulk-transition", map[string]any{"ids": []string{id}, "to": "in_review"}},
			{"GET", "/v1/admin/questions/" + id, "/v1/admin/questions/{questionId}", nil},
			{"PUT", "/v1/admin/questions/" + id, "/v1/admin/questions/{questionId}", question},
			{"POST", "/v1/admin/questions/" + id + "/transition", "/v1/admin/questions/{questionId}/transition", move},
			{"GET", "/v1/admin/questions/" + id + "/duplicates", "/v1/admin/questions/{questionId}/duplicates", nil},
			{"GET", "/v1/admin/imports", "/v1/admin/imports", nil},
			{"POST", "/v1/admin/imports", "/v1/admin/imports", map[string]any{"filename": "q.csv", "format": "csv", "content": "subject\n"}},
			{"GET", "/v1/admin/imports/" + id, "/v1/admin/imports/{importId}", nil},
			{"POST", "/v1/admin/imports/" + id + "/commit", "/v1/admin/imports/{importId}/commit", map[string]any{}},
			{"POST", "/v1/admin/imports/" + id + "/discard", "/v1/admin/imports/{importId}/discard", nil},
			{"GET", "/v1/admin/staff", "/v1/admin/staff", nil},
			{"PUT", "/v1/admin/staff/" + id, "/v1/admin/staff/{profileId}", map[string]any{"roles": []string{"admin"}}},
			{"GET", "/v1/admin/audit-log", "/v1/admin/audit-log", nil},
			{"GET", "/v1/admin/reports", "/v1/admin/reports", nil},
			{"POST", "/v1/admin/reports/" + id + "/resolve", "/v1/admin/reports/{reportId}/resolve", map[string]any{"outcome": "resolved", "resolution": "Fixed."}},
			{"GET", "/v1/admin/payments", "/v1/admin/payments", nil},
			{"GET", "/v1/admin/payments/" + id, "/v1/admin/payments/{paymentId}", nil},
			{"POST", "/v1/admin/payments/" + id + "/reconcile", "/v1/admin/payments/{paymentId}/reconcile", nil},
			{"POST", "/v1/admin/payments/" + id + "/resolve-review", "/v1/admin/payments/{paymentId}/resolve-review", map[string]any{"reviewReason": "refund.processed", "note": "Done"}},
			{"GET", "/v1/admin/wallets/" + id, "/v1/admin/wallets/{profileId}", nil},
			{"POST", "/v1/admin/wallets/" + id + "/adjust", "/v1/admin/wallets/{profileId}/adjust", map[string]any{"deltaPoints": 500, "note": "A gift nobody may give"}},
		}

		// The table must name every admin operation the contract has, so a route added later
		// cannot escape this test.
		covered := map[string]bool{}
		for _, r := range routes {
			covered[r.method+" "+r.pattern] = true
		}
		inSpec := 0
		for path, item := range e.spec.Paths.Map() {
			if !strings.HasPrefix(path, "/v1/admin/") {
				continue
			}
			for method, op := range item.Operations() {
				inSpec++
				if !covered[method+" "+path] {
					t.Errorf("%s %s is an admin route this test does not cover", method, path)
				}
				if op.Security != nil {
					t.Errorf("%s %s overrides the default security; admin routes take a bearer token only", method, path)
				}
			}
		}
		if inSpec != len(routes) {
			t.Fatalf("the contract has %d admin operations, the table has %d", inSpec, len(routes))
		}

		r := e.call("POST", "/v1/guest-sessions", nil, nil)
		var g api.GuestSession
		r.decode(t, &g)
		studentWithGuestToken := map[string]string{"Authorization": student["Authorization"], "X-Guest-Token": g.Token}
		before := e.count(`SELECT count(*) FROM audit_log`) + e.count(`SELECT count(*) FROM questions`) + e.count(`SELECT count(*) FROM import_batches`) +
			e.count(`SELECT count(*) FROM wallet_entries`) + e.count(`SELECT coalesce(sum(balance), 0) FROM wallets`)

		for _, rt := range routes {
			name := rt.method + " " + rt.pattern
			if r := e.call(rt.method, rt.path, rt.body, nil); r.status != 401 || r.errorCode(t) != "unauthenticated" {
				t.Errorf("%s without a token: %d %s", name, r.status, r.body)
			}
			if r := e.call(rt.method, rt.path, rt.body, bearer("not-a-token")); r.status != 401 {
				t.Errorf("%s with a bad token: %d %s", name, r.status, r.body)
			}
			// A guest trial token is not a sign-in: it is refused before any role is looked at.
			if r := e.call(rt.method, rt.path, rt.body, guest(g.Token)); r.status != 401 {
				t.Errorf("%s with a guest token: %d %s", name, r.status, r.body)
			}
			if r := e.call(rt.method, rt.path, rt.body, student); r.status != 403 || r.errorCode(t) != "forbidden" {
				t.Errorf("%s as a student: %d %s", name, r.status, r.body)
			}
			if r := e.call(rt.method, rt.path, rt.body, studentWithGuestToken); r.status != 403 {
				t.Errorf("%s as a student who also holds a guest token: %d %s", name, r.status, r.body)
			}
		}
		after := e.count(`SELECT count(*) FROM audit_log`) + e.count(`SELECT count(*) FROM questions`) + e.count(`SELECT count(*) FROM import_batches`) +
			e.count(`SELECT count(*) FROM wallet_entries`) + e.count(`SELECT coalesce(sum(balance), 0) FROM wallets`)
		if after != before {
			t.Fatalf("refused requests changed the database: %d rows before, %d after", before, after)
		}
	})

	t.Run("each staff role is held to its own work", func(t *testing.T) {
		draft := e.createQuestion(ada, completeQuestion("physics", mechanics, "Which quantity is a vector, for the roles test?"))
		body := completeQuestion("physics", mechanics, "Which quantity is a scalar, for the roles test?")
		csv := map[string]any{"filename": "q.csv", "format": "csv", "content": "subject\n"}
		forbidden := []struct {
			who          string
			auth         map[string]string
			method, path string
			body         any
		}{
			{"editor lists staff", ada, "GET", "/v1/admin/staff", nil},
			{"editor changes roles", ada, "PUT", "/v1/admin/staff/" + adaID.String(), map[string]any{"roles": []string{"admin"}}},
			{"editor reads the audit log", ada, "GET", "/v1/admin/audit-log", nil},
			{"reviewer lists staff", rita, "GET", "/v1/admin/staff", nil},
			{"reviewer changes roles", rita, "PUT", "/v1/admin/staff/" + ritaID.String(), map[string]any{"roles": []string{"admin"}}},
			{"reviewer reads the audit log", rita, "GET", "/v1/admin/audit-log", nil},
			{"reviewer creates a question", rita, "POST", "/v1/admin/questions", body},
			{"reviewer edits a draft", rita, "PUT", "/v1/admin/questions/" + draft.Id.String(), body},
			{"reviewer submits a draft", rita, "POST", "/v1/admin/questions/" + draft.Id.String() + "/transition", map[string]any{"to": "in_review"}},
			{"reviewer uploads an import", rita, "POST", "/v1/admin/imports", csv},
			{"reviewer lists imports", rita, "GET", "/v1/admin/imports", nil},
		}
		for _, f := range forbidden {
			if r := e.call(f.method, f.path, f.body, f.auth); r.status != 403 || r.errorCode(t) != "forbidden" {
				t.Errorf("%s: %d %s", f.who, r.status, r.body)
			}
		}
		// What every staff role may read.
		for name, auth := range map[string]map[string]string{"editor": ada, "reviewer": rita, "admin": admin} {
			for _, path := range []string{"/v1/admin/overview", "/v1/admin/questions", "/v1/admin/questions/" + draft.Id.String(), "/v1/admin/questions/" + draft.Id.String() + "/duplicates"} {
				if r := e.call("GET", path, nil, auth); r.status != 200 {
					t.Errorf("%s reading %s: %d %s", name, path, r.status, r.body)
				}
			}
		}

		// An editor cannot publish, send back, retire or revive.
		e.move(ada, draft.Id, "in_review", "")
		for _, to := range []string{"published", "draft"} {
			if r := e.transition(ada, draft.Id, to, "a note"); r.status != 403 {
				t.Errorf("an editor moved a question in review to %s: %d %s", to, r.status, r.body)
			}
		}
		e.move(rita, draft.Id, "published", "")
		if r := e.transition(ada, draft.Id, "retired", ""); r.status != 403 {
			t.Errorf("an editor retired a question: %d %s", r.status, r.body)
		}
		if r := e.call("PUT", "/v1/admin/questions/"+draft.Id.String(), body, ada); r.status != 403 {
			t.Errorf("an editor changed a published question: %d %s", r.status, r.body)
		}
		e.move(rita, draft.Id, "retired", "")
		if r := e.transition(ada, draft.Id, "draft", ""); r.status != 403 {
			t.Errorf("an editor revived a retired question: %d %s", r.status, r.body)
		}
	})

	t.Run("a reviewer cannot publish their own question; an admin can, and it is recorded", func(t *testing.T) {
		bolaID, bola := e.person("Bola", service.RoleEditor, service.RoleReviewer)
		own := e.createQuestion(bola, completeQuestion("physics", mechanics, "What is the SI unit of force, asked by Bola?"))
		e.move(bola, own.Id, "in_review", "")
		r := e.transition(bola, own.Id, "published", "")
		if r.status != 403 || !strings.Contains(errorMessage(t, r), "you wrote") {
			t.Fatalf("a reviewer published their own question: %d %s", r.status, r.body)
		}
		if got := e.getQuestion(bola, own.Id); got.Status != "in_review" || got.ReviewedBy != nil {
			t.Fatalf("after the refusal: %+v", got)
		}
		// Another reviewer may.
		if got := e.move(rita, own.Id, "published", ""); got.ReviewedBy == nil || got.ReviewedBy.Id != ritaID || got.CreatedBy.Id != bolaID {
			t.Fatalf("published by Rita: %+v", got)
		}

		mine := e.createQuestion(admin, completeQuestion("physics", mechanics, "What is the SI unit of work, asked by the admin?"))
		e.move(admin, mine.Id, "in_review", "")
		got := e.move(admin, mine.Id, "published", "")
		if got.ReviewedBy == nil || got.ReviewedBy.Id != bootstrapAdminID || got.CreatedBy.Id != bootstrapAdminID || got.PublishedAt == nil {
			t.Fatalf("an admin's own question: %+v", got)
		}
		log := e.auditLog(admin, "entityType=question&entityId="+mine.Id.String())
		if actions(log) != "question.transition question.transition question.create" {
			t.Fatalf("audit trail: %s", actions(log))
		}
		publish := log[0]
		if publish.ActorRole != "admin" || publish.ActorId == nil || *publish.ActorId != bootstrapAdminID ||
			(*publish.Before)["status"] != "in_review" || (*publish.After)["status"] != "published" {
			t.Fatalf("the publish entry: %+v", publish)
		}
	})

	t.Run("a question's life: draft, edit, review, send back, publish, correct, retire", func(t *testing.T) {
		// A first draft may be unfinished.
		rough := map[string]any{
			"subjectSlug": "physics", "type": "objective", "stem": "Which law explains inertias?", "lang": "en", "dir": "ltr",
			"difficulty": 1, "explanation": "", "source": "Written for the admin tests", "licence": "Original work",
			"options": []map[string]any{{"label": "A", "body": "Newton's first law", "isCorrect": false}},
		}
		q := e.createQuestion(ada, rough)
		if q.Status != "draft" || q.IsSample || q.CreatedBy == nil || q.CreatedBy.FirstName != "Ada" || q.TopicId != nil ||
			len(q.Options) != 1 || len(q.Revisions) != 0 || q.SubjectName == "" || q.PublishedAt != nil {
			t.Fatalf("new draft: %+v", q)
		}
		path := "/v1/admin/questions/" + q.Id.String()

		// What cannot be saved even as a draft.
		for name, change := range map[string]func(map[string]any){
			"theory questions are not supported yet": func(b map[string]any) { b["type"] = "theory" },
			"an unknown subject":                     func(b map[string]any) { b["subjectSlug"] = "alchemy" },
			"a topic from another subject":           func(b map[string]any) { b["topicId"] = e.topic("economics", "basic-concepts") },
			"an exam that does not exist":            func(b map[string]any) { b["examCode"] = "sat" },
			"a passage that does not exist":          func(b map[string]any) { b["passageId"] = uuid.New() },
			"a blank source":                         func(b map[string]any) { b["source"] = "   " },
			"two correct options": func(b map[string]any) {
				b["options"] = []map[string]any{{"label": "A", "body": "x", "isCorrect": true}, {"label": "B", "body": "y", "isCorrect": true}}
			},
			"the same label twice": func(b map[string]any) {
				b["options"] = []map[string]any{{"label": "A", "body": "x", "isCorrect": true}, {"label": "A", "body": "y", "isCorrect": false}}
			},
		} {
			body := completeQuestion("physics", mechanics, "A question that must be refused")
			change(body)
			r := e.call("POST", "/v1/admin/questions", body, ada)
			if r.status != 422 || r.errorCode(t) != "validation_failed" {
				t.Errorf("%s: %d %s", name, r.status, r.body)
			}
			if name == "theory questions are not supported yet" && !strings.Contains(errorMessage(t, r), "not supported yet") {
				t.Errorf("theory refusal does not say why: %s", r.body)
			}
		}

		// An edit keeps the previous version.
		rough["stem"] = "Which law explains inertia?"
		r := e.call("PUT", path, rough, emeka) // any editor may edit a draft
		if r.status != 200 {
			t.Fatalf("edit: %d %s", r.status, r.body)
		}
		r.decode(t, &q)
		if q.Stem != "Which law explains inertia?" || len(q.Revisions) != 1 || q.Revisions[0].ChangedByName == nil || *q.Revisions[0].ChangedByName != "Emeka" || q.Status != "draft" {
			t.Fatalf("after the edit: %+v", q)
		}
		var snapshot []byte
		if err := e.st.Pool().QueryRow(context.Background(), `SELECT snapshot FROM question_revisions WHERE id = $1`, q.Revisions[0].Id).Scan(&snapshot); err != nil {
			t.Fatal(err)
		}
		var old struct {
			Stem    string
			Status  string
			Options []struct {
				Label     string
				IsCorrect bool
			}
		}
		if err := json.Unmarshal(snapshot, &old); err != nil {
			t.Fatal(err)
		}
		if old.Stem != "Which law explains inertias?" || old.Status != "draft" || len(old.Options) != 1 || old.Options[0].Label != "A" {
			t.Fatalf("the revision does not hold the previous version: %s", snapshot)
		}

		// An unfinished question cannot be sent for review, and the reply says what is missing.
		r = e.transition(ada, q.Id, "in_review", "")
		if r.status != 422 || fieldNames(t, r) != "topicId,explanation,options,options" {
			t.Fatalf("submitting an unfinished draft: %d %s", r.status, r.body)
		}
		if e.getQuestion(ada, q.Id).Status != "draft" {
			t.Fatal("the refused submission still moved the question")
		}

		finished := completeQuestion("physics", mechanics, "Which law explains inertia?")
		if r := e.call("PUT", path, finished, ada); r.status != 200 {
			t.Fatalf("finishing the draft: %d %s", r.status, r.body)
		}
		e.move(ada, q.Id, "in_review", "")
		if e.drawn("physics", q.Id) {
			t.Fatal("a question in review was served to a student")
		}

		// Sending back needs a reason, and the editor can read it.
		r = e.transition(rita, q.Id, "draft", "  ")
		if r.status != 422 || fieldNames(t, r) != "note" {
			t.Fatalf("sending back without a note: %d %s", r.status, r.body)
		}
		back := e.move(rita, q.Id, "draft", "Option C is also true; please change it.")
		if back.ReviewNote == nil || back.ReviewNote.Note != "Option C is also true; please change it." || back.ReviewNote.ByName == nil || *back.ReviewNote.ByName != "Rita" {
			t.Fatalf("the review note: %+v", back.ReviewNote)
		}
		if got := e.getQuestion(ada, q.Id); got.ReviewNote == nil || got.Status != "draft" {
			t.Fatalf("the editor cannot see why it came back: %+v", got)
		}

		// A draft cannot jump straight to published.
		if r := e.transition(admin, q.Id, "published", ""); r.status != 409 || r.errorCode(t) != "conflict" {
			t.Fatalf("draft to published: %d %s", r.status, r.body)
		}

		e.move(ada, q.Id, "in_review", "")
		// An editor may still edit in review; if that leaves it unfinished it cannot be published.
		unfinished := completeQuestion("physics", mechanics, "Which law explains inertia?")
		unfinished["explanation"] = " "
		if r := e.call("PUT", path, unfinished, ada); r.status != 200 {
			t.Fatalf("editing in review: %d %s", r.status, r.body)
		}
		if r := e.transition(rita, q.Id, "published", ""); r.status != 422 || fieldNames(t, r) != "explanation" {
			t.Fatalf("publishing an unfinished question: %d %s", r.status, r.body)
		}
		if r := e.call("PUT", path, finished, ada); r.status != 200 {
			t.Fatalf("finishing again: %d %s", r.status, r.body)
		}

		pub := e.move(rita, q.Id, "published", "")
		if pub.PublishedAt == nil || pub.ReviewedBy == nil || pub.ReviewedBy.FirstName != "Rita" || pub.ReviewNote != nil {
			t.Fatalf("published: %+v", pub)
		}
		if !e.drawn("physics", q.Id) {
			t.Fatal("a published question was not served")
		}

		// A correction keeps it published, keeps the old version, and must leave it complete.
		revisions := len(pub.Revisions)
		corrected := completeQuestion("physics", mechanics, "Which of Newton's laws explains inertia?")
		corrected["explanation"] = "The first law: a body keeps its state of rest or uniform motion unless a force acts on it."
		r = e.call("PUT", path, corrected, rita)
		if r.status != 200 {
			t.Fatalf("correcting a published question: %d %s", r.status, r.body)
		}
		r.decode(t, &q)
		if q.Status != "published" || q.Stem != "Which of Newton's laws explains inertia?" || len(q.Revisions) != revisions+1 || q.PublishedAt == nil {
			t.Fatalf("after the correction: %+v", q)
		}
		broken := completeQuestion("physics", mechanics, "Which of Newton's laws explains inertia?")
		broken["options"].([]map[string]any)[0]["isCorrect"] = false
		if r := e.call("PUT", path, broken, rita); r.status != 422 || fieldNames(t, r) != "options" {
			t.Fatalf("a correction that removes the key: %d %s", r.status, r.body)
		}
		if got := e.getQuestion(rita, q.Id); got.Status != "published" || !got.Options[0].IsCorrect || len(got.Revisions) != revisions+1 {
			t.Fatalf("the refused correction changed the question: %+v", got)
		}
		if !e.drawn("physics", q.Id) {
			t.Fatal("the corrected question is no longer served")
		}

		for _, to := range []string{"draft", "in_review", "published"} {
			if r := e.transition(admin, q.Id, to, "note"); r.status != 409 {
				t.Errorf("published to %s: %d %s", to, r.status, r.body)
			}
		}
		e.move(rita, q.Id, "retired", "")
		if e.drawn("physics", q.Id) {
			t.Fatal("a retired question was served")
		}
		if r := e.call("PUT", path, corrected, admin); r.status != 409 {
			t.Fatalf("editing a retired question: %d %s", r.status, r.body)
		}
		if r := e.transition(admin, q.Id, "published", ""); r.status != 409 {
			t.Fatalf("retired to published: %d %s", r.status, r.body)
		}
		if again := e.move(rita, q.Id, "draft", ""); again.ReviewNote != nil {
			t.Fatalf("a revived question shows a note from an earlier review: %+v", again.ReviewNote)
		}

		// The whole story is in the audit log, newest first, each line tied to a request.
		log := e.auditLog(admin, "limit=50&entityType=question&entityId="+q.Id.String())
		want := "question.transition question.transition question.update question.transition question.update question.update " +
			"question.transition question.transition question.transition question.update question.update question.create"
		if actions(log) != want {
			t.Fatalf("audit trail:\n got %s\nwant %s", actions(log), want)
		}
		for _, a := range log {
			if a.RequestId == "" || a.ActorId == nil || a.ActorName == nil || a.EntityType != "question" {
				t.Fatalf("incomplete audit entry: %+v", a)
			}
		}
		correction := log[2]
		if correction.ActorRole != "reviewer" || (*correction.Before)["stem"] != "Which law explains inertia?" ||
			(*correction.After)["stem"] != "Which of Newton's laws explains inertia?" || (*correction.After)["status"] != "published" {
			t.Fatalf("the correction's audit entry: %+v", correction)
		}
		sentBack := log[7]
		if (*sentBack.After)["note"] != "Option C is also true; please change it." || (*sentBack.Before)["status"] != "in_review" || sentBack.ActorRole != "reviewer" {
			t.Fatalf("the send-back's audit entry: %+v", sentBack)
		}
		if first := log[len(log)-1]; first.ActorRole != "editor" || *first.ActorId != adaID || first.Before != nil {
			t.Fatalf("the creation's audit entry: %+v", first)
		}

		if r := e.call("GET", "/v1/admin/questions/"+uuid.NewString(), nil, ada); r.status != 404 {
			t.Fatalf("an unknown question: %d", r.status)
		}
		if r := e.transition(rita, uuid.New(), "retired", ""); r.status != 404 {
			t.Fatalf("moving an unknown question: %d", r.status)
		}
	})

	t.Run("students never see unpublished questions, and a retired one stays in sets already built", func(t *testing.T) {
		biology := e.topic("biology", "cell-biology")
		draft := e.createQuestion(ada, completeQuestion("biology", biology, "Which organelle makes ATP, as a draft?"))
		review := e.createQuestion(ada, completeQuestion("biology", biology, "Which organelle holds the genome, in review?"))
		e.move(ada, review.Id, "in_review", "")

		seeded := e.count(`SELECT count(*) FROM questions q JOIN subjects s ON s.id = q.subject_id WHERE s.slug = 'biology' AND q.status = 'published'`)
		me := bearer(token(t, uuid.New(), nil))
		set := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "biology", "count": 50})
		if len(set.Questions) != seeded {
			t.Fatalf("the set has %d questions; %d are published", len(set.Questions), seeded)
		}
		mock := e.startMock(me, map[string]any{"examCode": "utme", "subjectSlugs": []string{"biology"}})
		if len(mock.Questions) != seeded {
			t.Fatalf("the mock has %d questions; %d are published", len(mock.Questions), seeded)
		}
		for _, hidden := range []uuid.UUID{draft.Id, review.Id} {
			for _, q := range set.Questions {
				if q.Id == hidden {
					t.Fatal("an unpublished question is in a practice set")
				}
			}
			for _, q := range mock.Questions {
				if q.Id == hidden {
					t.Fatal("an unpublished question is in a mock exam")
				}
			}
			// Nor can it be bookmarked into a set.
			if r := e.call("PUT", "/v1/bookmarks/"+hidden.String(), nil, me); r.status != 404 {
				t.Fatalf("bookmarking an unpublished question: %d %s", r.status, r.body)
			}
		}
		var subject api.ExamSubjectDetail
		e.call("GET", "/v1/exams/utme/subjects/biology", nil, nil).decode(t, &subject)
		if subject.Subject.PublishedQuestions != seeded {
			t.Fatalf("the catalogue counts %d biology questions; %d are published", subject.Subject.PublishedQuestions, seeded)
		}

		// Published, it is served; a student starts a set and a mock that hold it.
		e.move(rita, review.Id, "published", "")
		holder := bearer(token(t, uuid.New(), nil))
		held := e.newSet(holder, map[string]any{"examCode": "utme", "subjectSlug": "biology", "count": 50})
		heldMock := e.startMock(holder, map[string]any{"examCode": "utme", "subjectSlugs": []string{"biology"}})
		if len(held.Questions) != seeded+1 || len(heldMock.Questions) != seeded+1 {
			t.Fatalf("after publishing: %d in the set, %d in the mock, want %d", len(held.Questions), len(heldMock.Questions), seeded+1)
		}

		// Retired, it is drawn no more, but the sets built before still work to the end.
		e.move(rita, review.Id, "retired", "")
		if e.drawn("biology", review.Id) {
			t.Fatal("a retired question was drawn into a new set")
		}
		right, _ := e.keyOf(review.Id)
		got := e.answer(holder, held.Id, review.Id, right)
		if !got.Result.IsCorrect || got.Result.Explanation != "Because it is." {
			t.Fatalf("answering a retired question in an existing set: %+v", got)
		}
		if r := e.call("POST", "/v1/practice-sets/"+held.Id.String()+"/finish", nil, holder); r.status != 200 {
			t.Fatalf("finishing a set that holds a retired question: %d %s", r.status, r.body)
		}
		if r := e.saveMock(holder, heldMock.Id, map[string]any{"questionId": review.Id, "optionId": right, "version": 1}); r.status != 200 {
			t.Fatalf("answering a retired question in a running mock: %d %s", r.status, r.body)
		}
		r := e.call("POST", "/v1/mock-exams/"+heldMock.Id.String()+"/submit", nil, holder)
		var done api.MockExam
		r.decode(t, &done)
		if r.status != 200 || done.CorrectCount == nil || *done.CorrectCount != 1 {
			t.Fatalf("submitting a mock that holds a retired question: %d %s", r.status, r.body)
		}
	})

	t.Run("options are changed in place and never lost once answered", func(t *testing.T) {
		chemistry := e.topic("chemistry", "atomic-structure-and-bonding")
		q := e.createQuestion(admin, completeQuestion("chemistry", chemistry, "Which particle carries no charge, for the options test?"))
		e.move(admin, q.Id, "in_review", "")
		e.move(admin, q.Id, "published", "")
		ids := map[string]uuid.UUID{}
		for _, o := range q.Options {
			ids[string(o.Label)] = o.Id
		}

		me := bearer(token(t, uuid.New(), nil))
		set := e.newSet(me, map[string]any{"examCode": "utme", "subjectSlug": "chemistry", "count": 50})
		res := e.answer(me, set.Id, q.Id, ids["D"])
		if res.Result.IsCorrect || res.Result.CorrectOptionId != ids["A"] {
			t.Fatalf("answer: %+v", res)
		}

		path := "/v1/admin/questions/" + q.Id.String()
		options := func(correct string, labels ...string) map[string]any {
			body := completeQuestion("chemistry", chemistry, "Which particle carries no charge, for the options test?")
			var opts []map[string]any
			for _, l := range labels {
				opts = append(opts, map[string]any{"label": l, "body": "Choice " + l + " rewritten", "isCorrect": l == correct})
			}
			body["options"] = opts
			return body
		}

		// D was chosen by a student: it cannot be removed, and nothing else changes either.
		r := e.call("PUT", path, options("A", "A", "B", "C"), admin)
		if r.status != 409 || !strings.Contains(errorMessage(t, r), "answered by students and cannot be removed") {
			t.Fatalf("removing an answered option: %d %s", r.status, r.body)
		}
		if got := e.getQuestion(admin, q.Id); len(got.Options) != 4 || got.Options[0].Body != "The first choice" || len(got.Revisions) != 0 {
			t.Fatalf("the refused edit left its mark: %+v", got)
		}

		// The key moves from A to B: same rows, exactly one correct.
		r = e.call("PUT", path, options("B", "A", "B", "C", "D"), admin)
		if r.status != 200 {
			t.Fatalf("switching the correct option: %d %s", r.status, r.body)
		}
		var got api.AdminQuestion
		r.decode(t, &got)
		correct := 0
		for _, o := range got.Options {
			if o.Id != ids[string(o.Label)] {
				t.Fatalf("option %s was replaced instead of updated", o.Label)
			}
			if o.Body != "Choice "+string(o.Label)+" rewritten" {
				t.Fatalf("option %s was not updated: %q", o.Label, o.Body)
			}
			if o.IsCorrect {
				correct++
				if o.Label != "B" {
					t.Fatalf("the correct option is %s", o.Label)
				}
			}
		}
		if correct != 1 || len(got.Options) != 4 {
			t.Fatalf("options after the switch: %+v", got.Options)
		}

		// C was never chosen, so it can go.
		r = e.call("PUT", path, options("B", "A", "B", "D"), admin)
		r.decode(t, &got)
		if r.status != 200 || len(got.Options) != 3 || got.Options[2].Label != "D" || got.Options[2].Id != ids["D"] {
			t.Fatalf("removing an unanswered option: %d %s", r.status, r.body)
		}

		// The student's set still shows the question as it was when they sat it.
		r = e.call("GET", "/v1/practice-sets/"+set.Id.String(), nil, me)
		var again api.PracticeSet
		r.decode(t, &again)
		for _, sq := range again.Questions {
			if sq.Id != q.Id {
				continue
			}
			if len(sq.Options) != 4 || sq.Result == nil || sq.Result.CorrectOptionId != ids["A"] || sq.Result.SelectedOptionId != ids["D"] {
				t.Fatalf("the snapshot changed under the student: %+v", sq)
			}
		}
		if r.status != 200 {
			t.Fatalf("reading the set again: %d", r.status)
		}
	})

	t.Run("several questions are moved at once, each judged on its own", func(t *testing.T) {
		var ready []uuid.UUID
		for i := 1; i <= 3; i++ {
			ready = append(ready, e.createQuestion(ada, completeQuestion("physics", mechanics, fmt.Sprintf("Bulk question number %d about momentum?", i))).Id)
		}
		unfinished := completeQuestion("physics", mechanics, "An unfinished bulk question about impulse?")
		delete(unfinished, "topicId")
		rough := e.createQuestion(ada, unfinished).Id
		missing := uuid.New()

		ids := append(append([]uuid.UUID{}, ready...), rough, missing)
		r := e.call("POST", "/v1/admin/questions/bulk-transition", map[string]any{"ids": ids, "to": "in_review"}, ada)
		var out api.BulkQuestionTransitionResult
		r.decode(t, &out)
		if r.status != 200 || len(out.Results) != 5 {
			t.Fatalf("bulk submit: %d %s", r.status, r.body)
		}
		for i, res := range out.Results {
			if res.Id != ids[i] {
				t.Fatalf("results are out of order: %+v", out.Results)
			}
			switch {
			case i < 3:
				if !res.Ok || res.Error != nil || res.Status == nil || *res.Status != "in_review" {
					t.Fatalf("result %d: %+v", i, res)
				}
			case i == 3:
				if res.Ok || res.Error == nil || res.Error.Code != "validation_failed" || res.Status != nil {
					t.Fatalf("the unfinished question: %+v", res)
				}
			default:
				if res.Ok || res.Error == nil || res.Error.Code != "not_found" {
					t.Fatalf("the unknown question: %+v", res)
				}
			}
		}
		if e.getQuestion(ada, rough).Status != "draft" || e.getQuestion(ada, ready[0]).Status != "in_review" {
			t.Fatal("the bulk result does not match the questions")
		}

		// The same rules as one at a time: an editor's bulk publish publishes nothing.
		r = e.call("POST", "/v1/admin/questions/bulk-transition", map[string]any{"ids": ready, "to": "published"}, ada)
		r.decode(t, &out)
		for _, res := range out.Results {
			if r.status != 200 || res.Ok || res.Error.Code != "forbidden" {
				t.Fatalf("an editor's bulk publish: %d %+v", r.status, res)
			}
		}
		// A reviewer publishes two and gets a conflict for one already retired... or not there.
		r = e.call("POST", "/v1/admin/questions/bulk-transition", map[string]any{"ids": []uuid.UUID{ready[0], ready[1], rough}, "to": "published"}, rita)
		r.decode(t, &out)
		if r.status != 200 || !out.Results[0].Ok || !out.Results[1].Ok || out.Results[2].Ok || out.Results[2].Error.Code != "conflict" {
			t.Fatalf("a reviewer's bulk publish: %d %s", r.status, r.body)
		}
		if n := len(e.auditLog(admin, "entityType=question&entityId="+ready[0].String())); n != 3 {
			t.Fatalf("a bulk move must be audited per question: %d entries", n)
		}

		for name, body := range map[string]map[string]any{
			"no ids":        {"ids": []uuid.UUID{}, "to": "in_review"},
			"too many ids":  {"ids": make([]uuid.UUID, 201), "to": "in_review"},
			"not a status":  {"ids": ready, "to": "deleted"},
			"repeated ids":  {"ids": []uuid.UUID{ready[0], ready[0]}, "to": "retired"},
			"missing field": {"ids": ready},
		} {
			if name == "too many ids" {
				many := body["ids"].([]uuid.UUID)
				for i := range many {
					many[i] = uuid.New()
				}
			}
			if r := e.call("POST", "/v1/admin/questions/bulk-transition", body, rita); r.status != 422 {
				t.Errorf("%s: %d %s", name, r.status, r.body)
			}
		}
	})

	t.Run("the question list filters, searches and pages", func(t *testing.T) {
		geo := e.topic("geography", "map-reading")
		mine := e.createQuestion(emeka, completeQuestion("geography", geo, "What does a contour line on a topographical map join, Ọ̀ṣun?"))
		other := e.createQuestion(ada, completeQuestion("geography", geo, "Which instrument measures atmospheric pressure?"))
		e.move(ada, other.Id, "in_review", "")

		list := func(auth map[string]string, query string) api.AdminQuestionList {
			t.Helper()
			r := e.call("GET", "/v1/admin/questions?"+query, nil, auth)
			if r.status != 200 {
				t.Fatalf("list %s: %d %s", query, r.status, r.body)
			}
			var l api.AdminQuestionList
			r.decode(t, &l)
			return l
		}
		if l := list(emeka, "mine=true"); len(l.Data) != 1 || l.Data[0].Id != mine.Id || l.Data[0].CreatedByName == nil || *l.Data[0].CreatedByName != "Emeka" ||
			l.Data[0].TopicName == nil || l.Data[0].SubjectSlug != "geography" || l.Data[0].Status != "draft" {
			t.Fatalf("mine: %+v", l.Data)
		}
		if l := list(rita, "subjectSlug=geography&status=in_review"); len(l.Data) != 1 || l.Data[0].Id != other.Id {
			t.Fatalf("in review in geography: %+v", l.Data)
		}
		if l := list(rita, "subjectSlug=geography&topicId="+geo.String()+"&status=draft"); len(l.Data) != 1 || l.Data[0].Id != mine.Id {
			t.Fatalf("by topic: %+v", l.Data)
		}
		// Search ignores case and punctuation, and finds text with diacritics.
		for _, q := range []string{"CONTOUR line", "topographical, map!", "Ọ̀ṣun"} {
			if l := list(rita, "q="+url.QueryEscape(q)); len(l.Data) != 1 || l.Data[0].Id != mine.Id {
				t.Fatalf("search %q: %+v", q, l.Data)
			}
		}
		// % and _ are not wildcards: this would match the contour question if they were.
		if l := list(rita, "q="+url.QueryEscape("contour%map")); len(l.Data) != 0 {
			t.Fatalf("a wildcard in a search matched %d questions", len(l.Data))
		}
		if l := list(rita, "subjectSlug=geography&examCode=wassce"); len(l.Data) != 0 {
			t.Fatalf("no geography question is tied to WASSCE: %+v", l.Data)
		}
		if l := list(rita, "subjectSlug=geography&year=2019"); len(l.Data) != 0 {
			t.Fatalf("no geography question is from 2019: %+v", l.Data)
		}

		// Paging walks every geography question exactly once, most recently changed first.
		total := e.count(`SELECT count(*) FROM questions q JOIN subjects s ON s.id = q.subject_id WHERE s.slug = 'geography'`)
		seen := map[uuid.UUID]bool{}
		query, pages := "subjectSlug=geography&limit=5", 0
		for {
			l := list(rita, query)
			pages++
			for i, q := range l.Data {
				if seen[q.Id] {
					t.Fatalf("question %s appeared twice", q.Id)
				}
				seen[q.Id] = true
				if i > 0 && q.UpdatedAt.After(l.Data[i-1].UpdatedAt) {
					t.Fatal("the list is not ordered by last change")
				}
			}
			if l.NextCursor == nil {
				break
			}
			query = "subjectSlug=geography&limit=5&cursor=" + url.QueryEscape(*l.NextCursor)
		}
		if len(seen) != total || pages != (total+4)/5 {
			t.Fatalf("paging saw %d of %d questions in %d pages", len(seen), total, pages)
		}
		if r := e.call("GET", "/v1/admin/questions?cursor=nonsense", nil, rita); r.status != 422 {
			t.Fatalf("a bad cursor: %d", r.status)
		}
		if r := e.call("GET", "/v1/admin/questions?limit=51", nil, rita); r.status != 422 {
			t.Fatalf("a page of 51: %d", r.status)
		}
	})

	t.Run("likely duplicates are found within the subject", func(t *testing.T) {
		gov := e.topic("government", "basic-concepts")
		original := e.createQuestion(ada, completeQuestion("government", gov, "Which arm of government interprets the laws made by the legislature of a state?"))
		same := e.createQuestion(ada, completeQuestion("government", gov, "  which ARM of government interprets the laws, made by the legislature of a state"))
		near := e.createQuestion(ada, completeQuestion("government", gov, "Which arm of government interprets the laws made by the legislature of a country?"))
		e.createQuestion(ada, completeQuestion("government", gov, "Who is the head of the executive in a presidential system?"))
		// The same text in another subject is not a duplicate.
		e.createQuestion(ada, completeQuestion("civic-education", e.topic("civic-education", "citizenship"), "Which arm of government interprets the laws made by the legislature of a state?"))

		r := e.call("GET", "/v1/admin/questions/"+original.Id.String()+"/duplicates", nil, rita)
		var dups api.QuestionDuplicateList
		r.decode(t, &dups)
		if r.status != 200 || len(dups.Data) != 2 {
			t.Fatalf("duplicates: %d %s", r.status, r.body)
		}
		if d := dups.Data[0]; d.Id != same.Id || d.Similarity < 0.999 || d.Status != "draft" || d.StemExcerpt == "" {
			t.Fatalf("the exact duplicate: %+v", d)
		}
		if d := dups.Data[1]; d.Id != near.Id || d.Similarity < 0.6 || d.Similarity >= 0.999 {
			t.Fatalf("the near duplicate: %+v", d)
		}
	})

	t.Run("an import is checked, previewed and committed once", func(t *testing.T) {
		var bankID uuid.UUID
		var bankStem string
		if err := e.st.Pool().QueryRow(context.Background(), `SELECT q.id, q.stem FROM questions q JOIN subjects s ON s.id = q.subject_id
			WHERE s.slug = 'economics' AND q.is_sample ORDER BY length(q.stem) DESC, q.id LIMIT 1`).Scan(&bankID, &bankStem); err != nil {
			t.Fatal(err)
		}
		quote := func(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

		// Text that must survive byte for byte: Yoruba written with combining marks (not the
		// precomposed letters), and Arabic with its vowel marks.
		yoruba := "Ki\u0301 ni i\u0300tumo\u0300 o\u0300ro\u0300 «o\u0323mo\u0323» ni\u0301 e\u0300de\u0300 Yoru\u0300ba\u0301?"
		yorubaOption := "O\u0323mo\u0323de\u0301"
		arabic := "مَا هُوَ جَمْعُ كَلِمَةِ «كِتَاب»؟"
		latex := "Solve for $x$:\n$$\\frac{x}{2} + \\frac{3}{4} = \\sqrt{16}$$\nGive your answer as a fraction, \"exactly\"."
		passage := "The harmattan came early that year.\nIt covered the compound in fine dust."

		lines := []string{
			"Subject,Topic,Exam,Year,Stem,Option_A,Option_B,Option_C,Option_D,Answer,Explanation,Difficulty,Source,Licence,Lang,Dir,Passage_Title,Passage",
			/* 2 valid, multi-line  */ "mathematics,algebraic-processes,utme,2019," + quote(latex) + `,$\frac{13}{2}$,$\frac{5}{2}$,$\frac{19}{4}$,$13$,a,"$x/2 = 4 - 3/4$, so $x = 13/2$.",3,Test file,Original work,,,,`,
			/* 3 valid, Yoruba      */ "yoruba,tone,,," + quote(yoruba) + "," + quote(yorubaOption) + ",Àgbàlagbà,Ilé,,A,Ọ̀rọ̀ náà túmọ̀ sí ọmọdé.,1,Test file,Original work,,,,",
			/* 4 valid, Arabic      */ "arabic,grammar,wassce,2021," + quote(arabic) + ",كُتُب,كَاتِب,مَكْتَبَة,كِتَابَة,A,جَمْعُ كِتَاب هُوَ كُتُب.,2,Test file,Original work,ar,rtl,,",
			/* 5 no answer          */ "economics,basic-concepts,,,What is opportunity cost in the import test?,The next best alternative forgone,The price paid,,,,It is what you give up.,,Test file,Original work,,,,",
			/* 6 unknown subject    */ "alchemy,transmutation,,,How is lead turned into gold?,Slowly,Never,,,B,It is not.,,Test file,Original work,,,,",
			/* 7 repeats row 2      */ "mathematics,algebraic-processes,,," + quote(strings.ToUpper(latex)+"!!") + ",1,2,,,A,Same question again.,,Test file,Original work,,,,",
			/* 8 same as the bank   */ "economics,basic-concepts,,," + quote(bankStem) + ",Yes,No,,,A,Already in the bank.,,Test file,Original work,,,,",
			/* 9 close to the bank  */ "economics,basic-concepts,,," + quote(bankStem+" Explain.") + ",Yes,No,,,A,Nearly in the bank.,,Test file,Original work,,,,",
			/* 10 unknown topic     */ "economics,alchemy,sat,,What is scarcity in the import test?,Limited resources,Plenty,,,A,Wants exceed resources.,,Test file,Original work,,,,",
			/* 11 valid, passage    */ "english-language,comprehension,,,When did the harmattan come in the import test?,Early,Late,Never,,A,The first sentence says so.,,Test file,Original work,,,The Dust," + quote(passage),
			/* 12 valid, same passage */ "english-language,comprehension,,,What covered the compound in the import test?,Rain,Fine dust,Snow,,B,The second sentence says so.,,Test file,Original work,,,The Dust," + quote(passage),
		}
		// As a spreadsheet on Windows saves it: a byte order mark and CRLF line endings.
		file := "\uFEFF" + strings.Join(lines, "\r\n") + "\r\n"

		r := e.call("POST", "/v1/admin/imports", map[string]any{"filename": "term-one.csv", "format": "csv", "content": file}, ada)
		var batch api.ImportBatch
		r.decode(t, &batch)
		if r.status != 201 || batch.Status != "preview" || batch.Filename != "term-one.csv" || batch.ImportedRows != 0 ||
			batch.CreatedBy == nil || batch.CreatedBy.FirstName != "Ada" {
			t.Fatalf("upload: %d %s", r.status, r.body)
		}
		if c := batch.Counts; c.Total != 11 || c.Valid != 5 || c.Error != 3 || c.Duplicate != 3 {
			t.Fatalf("counts: %+v", c)
		}
		path := "/v1/admin/imports/" + batch.Id.String()
		questionsBefore := e.count(`SELECT count(*) FROM questions`)

		var detail api.ImportBatchDetail
		r = e.call("GET", path+"?limit=100", nil, emeka) // any editor may look
		r.decode(t, &detail)
		if r.status != 200 || len(detail.Rows) != 11 || detail.NextCursor != nil || detail.Batch.Id != batch.Id {
			t.Fatalf("preview: %d %s", r.status, r.body)
		}
		rows := map[int]api.ImportRow{}
		for _, row := range detail.Rows {
			rows[row.RowNumber] = row
		}
		wantStatus := map[int]string{2: "valid", 3: "valid", 4: "valid", 5: "error", 6: "error", 7: "duplicate", 8: "duplicate", 9: "duplicate", 10: "error", 11: "valid", 12: "valid"}
		for n, want := range wantStatus {
			if got := string(rows[n].Status); got != want {
				t.Errorf("row %d is %s, want %s (%+v)", n, got, want, rows[n].Errors)
			}
		}
		rowErrors := func(n int) string {
			var names []string
			for _, fe := range rows[n].Errors {
				names = append(names, fe.Field)
			}
			return strings.Join(names, ",")
		}
		if rowErrors(5) != "answer" || rowErrors(6) != "subject" || rowErrors(10) != "topic,exam" {
			t.Fatalf("row errors: 5=%q 6=%q 10=%q", rowErrors(5), rowErrors(6), rowErrors(10))
		}
		// The preview is a staff view: it shows the answer.
		if q := rows[2].Question; *q.Stem != latex || *q.Answer != "A" || len(q.Options) != 4 || q.Options[0].Body != `$\frac{13}{2}$` ||
			*q.Year != 2019 || *q.Exam != "utme" || *q.Difficulty != 3 || *q.Lang != "en" || *q.Dir != "ltr" {
			t.Fatalf("row 2: %+v", q)
		}
		if q := rows[3].Question; *q.Stem != yoruba || q.Options[0].Body != yorubaOption || *q.Lang != "yo" || *q.Dir != "ltr" || *q.Difficulty != 1 {
			t.Fatalf("row 3 changed: %x", *q.Stem)
		}
		if q := rows[4].Question; *q.Stem != arabic || *q.Dir != "rtl" || *q.Lang != "ar" || q.Options[0].Body != "كُتُب" {
			t.Fatalf("row 4 changed: %+v", q)
		}
		if d := rows[7]; d.DuplicateOfRow == nil || *d.DuplicateOfRow != 2 || d.DuplicateOf != nil {
			t.Fatalf("row 7 should repeat row 2: %+v", d)
		}
		if d := rows[8].DuplicateOf; d == nil || d.Id != bankID || d.Similarity < 0.999 || d.Status == nil || *d.Status != "published" || d.StemExcerpt == nil {
			t.Fatalf("row 8 should match the bank exactly: %+v", rows[8])
		}
		if d := rows[9].DuplicateOf; d == nil || d.Id != bankID || d.Similarity < 0.6 || d.Similarity >= 0.999 {
			t.Fatalf("row 9 should be close to the bank: %+v", rows[9])
		}

		for kind, want := range map[string]int{"errors": 3, "duplicates": 3, "valid": 5, "all": 11} {
			r := e.call("GET", path+"?limit=100&rows="+kind, nil, ada)
			var d api.ImportBatchDetail
			r.decode(t, &d)
			if len(d.Rows) != want {
				t.Errorf("rows=%s returned %d rows, want %d", kind, len(d.Rows), want)
			}
		}
		var paged []int
		for query := path + "?limit=4"; ; {
			r := e.call("GET", query, nil, ada)
			var d api.ImportBatchDetail
			r.decode(t, &d)
			for _, row := range d.Rows {
				paged = append(paged, row.RowNumber)
			}
			if d.NextCursor == nil {
				break
			}
			query = path + "?limit=4&cursor=" + *d.NextCursor
		}
		if fmt.Sprint(paged) != "[2 3 4 5 6 7 8 9 10 11 12]" {
			t.Fatalf("paging through the rows: %v", paged)
		}
		if e.count(`SELECT count(*) FROM questions`) != questionsBefore {
			t.Fatal("a preview added questions to the bank")
		}

		// Only the uploader or an admin may commit.
		if r := e.call("POST", path+"/commit", nil, emeka); r.status != 403 {
			t.Fatalf("another editor committed the batch: %d %s", r.status, r.body)
		}
		if r := e.call("POST", path+"/discard", nil, emeka); r.status != 403 {
			t.Fatalf("another editor discarded the batch: %d %s", r.status, r.body)
		}

		r = e.call("POST", path+"/commit", nil, ada)
		r.decode(t, &batch)
		if r.status != 200 || batch.Status != "committed" || batch.ImportedRows != 5 || batch.Counts.Valid != 5 {
			t.Fatalf("commit: %d %s", r.status, r.body)
		}
		imported := func() int {
			return e.count(`SELECT count(*) FROM questions WHERE external_key LIKE 'import:' || $1 || ':%'`, batch.Id.String())
		}
		if imported() != 5 || e.count(`SELECT count(*) FROM questions`) != questionsBefore+5 {
			t.Fatalf("the commit created %d questions", imported())
		}

		// Again, and again asking for the duplicates too: nothing more happens.
		for _, body := range []any{nil, map[string]any{"includeDuplicates": true}} {
			var again api.ImportBatch
			r = e.call("POST", path+"/commit", body, ada)
			r.decode(t, &again)
			if r.status != 200 || again.Status != "committed" || again.ImportedRows != 5 || again.Counts != batch.Counts || !again.UpdatedAt.Equal(batch.UpdatedAt) {
				t.Fatalf("a repeated commit: %d %s", r.status, r.body)
			}
		}
		if imported() != 5 || e.count(`SELECT count(*) FROM questions`) != questionsBefore+5 {
			t.Fatal("a repeated commit created more questions")
		}
		if r := e.call("POST", path+"/discard", nil, ada); r.status != 409 {
			t.Fatalf("discarding a committed batch: %d %s", r.status, r.body)
		}

		// What was created: drafts by the uploader, text intact, keys right, one shared passage.
		r = e.call("GET", path+"?limit=100", nil, ada)
		r.decode(t, &detail)
		created := map[int]api.AdminQuestion{}
		for _, row := range detail.Rows {
			if (row.QuestionId != nil) != (row.Status == "valid") {
				t.Fatalf("row %d (%s) has a question: %v", row.RowNumber, row.Status, row.QuestionId != nil)
			}
			if row.QuestionId != nil {
				created[row.RowNumber] = e.getQuestion(ada, *row.QuestionId)
			}
		}
		for n, q := range created {
			if q.Status != "draft" || q.IsSample || q.CreatedBy == nil || q.CreatedBy.Id != adaID || q.Source != "Test file" || q.TopicId == nil {
				t.Fatalf("question from row %d: %+v", n, q)
			}
		}
		if q := created[2]; q.Stem != latex || q.Difficulty != 3 || *q.Year != 2019 || *q.ExamCode != "utme" || !q.Options[0].IsCorrect || q.Options[1].IsCorrect || len(q.Options) != 4 {
			t.Fatalf("row 2 as a question: %+v", q)
		}
		if q := created[3]; q.Stem != yoruba || q.Options[0].Body != yorubaOption || q.Lang != "yo" || q.Explanation != "Ọ̀rọ̀ náà túmọ̀ sí ọmọdé." {
			t.Fatalf("the Yoruba question changed: %x", q.Stem)
		}
		if q := created[4]; q.Stem != arabic || q.Dir != "rtl" || q.Lang != "ar" || q.Options[0].Body != "كُتُب" || q.Explanation != "جَمْعُ كِتَاب هُوَ كُتُب." {
			t.Fatalf("the Arabic question changed: %+v", q)
		}
		a, b := created[11], created[12]
		if a.Passage == nil || b.Passage == nil || a.Passage.Id != b.Passage.Id || a.Passage.Body != passage || a.Passage.Title != "The Dust" {
			t.Fatalf("the two rows do not share one passage: %+v / %+v", a.Passage, b.Passage)
		}
		if !b.Options[1].IsCorrect || b.Options[0].IsCorrect {
			t.Fatalf("row 12's key: %+v", b.Options)
		}
		// Imported drafts go through review like any other, and are not served until then.
		if e.drawn("mathematics", created[2].Id) {
			t.Fatal("an imported draft was served to a student")
		}
		e.move(ada, created[2].Id, "in_review", "")
		e.move(rita, created[2].Id, "published", "")
		if !e.drawn("mathematics", created[2].Id) {
			t.Fatal("an imported question was not served after review")
		}

		log := e.auditLog(admin, "entityType=import&entityId="+batch.Id.String())
		if actions(log) != "import.commit import.create" || (*log[0].After)["questions"] != float64(5) || log[0].ActorRole != "editor" {
			t.Fatalf("the import's audit trail: %+v", log)
		}

		// The same file again: everything that went in is now a duplicate of the bank.
		r = e.call("POST", "/v1/admin/imports", map[string]any{"filename": "term-one-again.csv", "format": "csv", "content": file}, ada)
		var second api.ImportBatch
		r.decode(t, &second)
		if c := second.Counts; r.status != 201 || c.Total != 11 || c.Valid != 0 || c.Error != 3 || c.Duplicate != 8 {
			t.Fatalf("the same file again: %d %+v", r.status, c)
		}
		again := "/v1/admin/imports/" + second.Id.String()
		if r := e.call("POST", again+"/commit", nil, ada); r.status != 409 {
			t.Fatalf("committing a batch with nothing new: %d %s", r.status, r.body)
		}
		// An admin may commit someone else's batch, and may ask for the duplicates.
		r = e.call("POST", again+"/commit", map[string]any{"includeDuplicates": true}, admin)
		r.decode(t, &second)
		if r.status != 200 || second.Status != "committed" || second.ImportedRows != 8 {
			t.Fatalf("committing with duplicates: %d %s", r.status, r.body)
		}

		r = e.call("GET", "/v1/admin/imports?limit=1", nil, emeka)
		var list api.ImportBatchList
		r.decode(t, &list)
		if r.status != 200 || len(list.Data) != 1 || list.Data[0].Id != second.Id || list.NextCursor == nil {
			t.Fatalf("import list: %d %s", r.status, r.body)
		}
		r = e.call("GET", "/v1/admin/imports?limit=1&cursor="+url.QueryEscape(*list.NextCursor), nil, emeka)
		r.decode(t, &list)
		if len(list.Data) != 1 || list.Data[0].Id != batch.Id {
			t.Fatalf("second page of imports: %s", r.body)
		}
	})

	t.Run("an import can be discarded, in JSON, and bad files are refused whole", func(t *testing.T) {
		doc := `[{"subject": "mathematics", "topic": "mensuration", "stem": "What is the area of a 3 by 4 rectangle, from JSON?",
			"options": [{"label": "A", "body": "7"}, {"label": "B", "body": "12"}], "answer": "B",
			"explanation": "Area is length times breadth.", "difficulty": 1, "source": "JSON test", "licence": "Original work"},
			{"subject": "mathematics", "topic": "mensuration", "stem": "Broken", "options": [], "answer": "A", "marks": 3}]`
		r := e.call("POST", "/v1/admin/imports", map[string]any{"filename": "q.json", "format": "json", "content": doc}, ada)
		var batch api.ImportBatch
		r.decode(t, &batch)
		if c := batch.Counts; r.status != 201 || batch.Format != "json" || c.Total != 2 || c.Valid != 1 || c.Error != 1 {
			t.Fatalf("JSON upload: %d %s", r.status, r.body)
		}
		path := "/v1/admin/imports/" + batch.Id.String()
		r = e.call("POST", path+"/discard", nil, ada)
		r.decode(t, &batch)
		if r.status != 200 || batch.Status != "discarded" {
			t.Fatalf("discard: %d %s", r.status, r.body)
		}
		if r := e.call("POST", path+"/discard", nil, ada); r.status != 200 {
			t.Fatalf("discarding twice: %d %s", r.status, r.body)
		}
		if r := e.call("POST", path+"/commit", nil, ada); r.status != 409 {
			t.Fatalf("committing a discarded batch: %d %s", r.status, r.body)
		}
		if n := e.count(`SELECT count(*) FROM questions WHERE external_key LIKE 'import:' || $1 || ':%'`, batch.Id.String()); n != 0 {
			t.Fatalf("a discarded batch created %d questions", n)
		}
		if r := e.call("GET", "/v1/admin/imports/"+uuid.NewString(), nil, ada); r.status != 404 {
			t.Fatalf("an unknown batch: %d", r.status)
		}
		if r := e.call("POST", "/v1/admin/imports/"+uuid.NewString()+"/commit", nil, ada); r.status != 404 {
			t.Fatalf("committing an unknown batch: %d", r.status)
		}

		// The template the documentation hands to editors is itself a clean import.
		template, err := os.ReadFile("../../../docs/v1/import/questions-template.csv")
		if err != nil {
			t.Fatal(err)
		}
		r = e.call("POST", "/v1/admin/imports", map[string]any{"filename": "questions-template.csv", "format": "csv", "content": string(template)}, ada)
		r.decode(t, &batch)
		if c := batch.Counts; r.status != 201 || c.Total != 4 || c.Valid != 4 {
			var d api.ImportBatchDetail
			e.call("GET", "/v1/admin/imports/"+batch.Id.String()+"?rows=errors", nil, ada).decode(t, &d)
			t.Fatalf("the template: %d %+v %+v", r.status, c, d.Rows)
		}
		if r := e.call("POST", "/v1/admin/imports/"+batch.Id.String()+"/discard", nil, ada); r.status != 200 {
			t.Fatalf("discarding the template: %d", r.status)
		}

		batches := e.count(`SELECT count(*) FROM import_batches`)
		required := "subject,topic,stem,option_a,option_b,answer,explanation,source,licence\n"
		row := "mathematics,mensuration,What is the perimeter of a square of side %d?,%d,%d,A,Four times the side.,Test file,Original work\n"
		var many strings.Builder
		many.WriteString(required)
		for i := 1; i <= 2001; i++ {
			fmt.Fprintf(&many, row, i, 4*i, 2*i)
		}
		refused := []struct{ name, format, content, want string }{
			{"more than 2000 rows", "csv", many.String(), "more than 2000"},
			{"unknown columns", "csv", "subject,topic,stem,option_a,option_b,answer,explanation,source,licence,marks,Hint\nx\n", `"marks", "Hint"`},
			{"missing columns", "csv", "subject,stem\nmathematics,What?\n", "missing required columns"},
			{"a header and nothing else", "csv", required, "no questions"},
			{"broken quotation marks", "csv", required + "mathematics,mensuration,\"What?,1,2,A,x,y,z\n", "quotation marks"},
			{"JSON that is not an array", "json", `{"subject": "mathematics"}`, "not a JSON array"},
			{"CSV sent as JSON", "json", required, "not a JSON array"},
		}
		for _, f := range refused {
			r := e.call("POST", "/v1/admin/imports", map[string]any{"filename": "bad", "format": f.format, "content": f.content}, ada)
			if r.status != 422 || fieldNames(t, r) != "content" || !strings.Contains(errorMessage(t, r), f.want) {
				t.Errorf("%s: %d %s", f.name, r.status, r.body)
			}
		}
		// The schema refuses a format it does not know and a file over 2 MB.
		if r := e.call("POST", "/v1/admin/imports", map[string]any{"filename": "q.txt", "format": "text", "content": "x"}, ada); r.status != 422 {
			t.Errorf("an unknown format: %d %s", r.status, r.body)
		}
		huge := required + strings.Repeat("x", 2<<20)
		if r := e.call("POST", "/v1/admin/imports", map[string]any{"filename": "huge.csv", "format": "csv", "content": huge}, ada); r.status != 422 {
			t.Errorf("a file over 2 MB: %d", r.status)
		}
		if got := e.count(`SELECT count(*) FROM import_batches`); got != batches {
			t.Fatalf("refused files left %d batches behind", got-batches)
		}

		// A file larger than the 1 MB limit on other routes, but within 2 MB, is accepted. Exactly
		// 2000 rows is the most a file may hold.
		var full strings.Builder
		full.WriteString(required)
		padding := strings.Repeat("Four times the side. ", 30)
		for i := 1; i <= 2000; i++ {
			fmt.Fprintf(&full, "mathematics,mensuration,What is the perimeter of a square whose side is %d units long?,%d,%d,A,%s,Test file,Original work\n", i, 4*i, 2*i, padding)
		}
		if full.Len() <= 1<<20 || full.Len() >= 2<<20 {
			t.Fatalf("the large test file is %d bytes; it should be between 1 and 2 MB", full.Len())
		}
		r = e.call("POST", "/v1/admin/imports", map[string]any{"filename": "full.csv", "format": "csv", "content": full.String()}, ada)
		r.decode(t, &batch)
		if r.status != 201 || batch.Counts.Total != 2000 || batch.Counts.Error != 0 {
			t.Fatalf("a full-size file: %d %s", r.status, r.body)
		}
		// Committing 2000 rows is one transaction and a handful of statements.
		r = e.call("POST", "/v1/admin/imports/"+batch.Id.String()+"/commit", map[string]any{"includeDuplicates": true}, ada)
		r.decode(t, &batch)
		if r.status != 200 || batch.ImportedRows != 2000 {
			t.Fatalf("committing a full-size file: %d %s", r.status, r.body)
		}
		if n := e.count(`SELECT count(*) FROM options o JOIN questions q ON q.id = o.question_id WHERE q.external_key LIKE 'import:' || $1 || ':%' AND o.is_correct`, batch.Id.String()); n != 2000 {
			t.Fatalf("%d of 2000 imported questions have a key", n)
		}
		// The larger body is for the import route alone.
		big := `{"firstName":"` + strings.Repeat("a", 1<<20) + `"}`
		if r := e.call("PATCH", "/v1/me", big, ada); r.status < 400 || r.status >= 500 {
			t.Fatalf("a body over 1 MB on another route: %d", r.status)
		}
	})

	t.Run("admins give and take roles, within limits, and it is recorded", func(t *testing.T) {
		tundeID, tunde := e.person("Tunde")
		path := "/v1/admin/staff/" + tundeID.String()

		r := e.call("PUT", path, map[string]any{"roles": []string{"reviewer", "editor"}}, admin)
		var m api.StaffMember
		r.decode(t, &m)
		if r.status != 200 || m.ProfileId != tundeID || m.FirstName != "Tunde" || fmt.Sprint(m.Roles) != "[editor reviewer]" || m.GrantedAt == nil {
			t.Fatalf("grant: %d %s", r.status, r.body)
		}
		var p api.Profile
		e.call("GET", "/v1/me", nil, tunde).decode(t, &p)
		if fmt.Sprint(p.Roles) != "[student editor reviewer]" {
			t.Fatalf("Tunde's own view of his roles: %v", p.Roles)
		}
		if r := e.call("GET", "/v1/admin/overview", nil, tunde); r.status != 200 {
			t.Fatalf("a new editor cannot use the panel: %d", r.status)
		}
		if r := e.call("GET", "/v1/admin/staff", nil, tunde); r.status != 403 {
			t.Fatalf("a new editor can manage staff: %d", r.status)
		}

		// Exactly the roles sent: reviewer goes, admin comes.
		r = e.call("PUT", path, map[string]any{"roles": []string{"editor", "admin"}}, admin)
		r.decode(t, &m)
		if r.status != 200 || fmt.Sprint(m.Roles) != "[admin editor]" {
			t.Fatalf("change: %d %s", r.status, r.body)
		}

		r = e.call("GET", "/v1/admin/staff", nil, tunde) // Tunde is an admin now
		var staff api.StaffList
		r.decode(t, &staff)
		byID := map[uuid.UUID]api.StaffMember{}
		for _, s := range staff.Data {
			byID[s.ProfileId] = s
		}
		if r.status != 200 || fmt.Sprint(byID[tundeID].Roles) != "[admin editor]" || fmt.Sprint(byID[bootstrapAdminID].Roles) != "[admin]" ||
			fmt.Sprint(byID[adaID].Roles) != "[editor]" || byID[ritaID].FirstName != "Rita" || byID[adaID].GrantedAt == nil {
			t.Fatalf("staff list: %d %s", r.status, r.body)
		}
		if _, listed := byID[studentID]; listed {
			t.Fatal("a student with no staff role is listed as staff")
		}

		// The limits.
		r = e.call("PUT", path, map[string]any{"roles": []string{"editor"}}, tunde)
		if r.status != 409 || !strings.Contains(errorMessage(t, r), "your own admin role") {
			t.Fatalf("an admin removed their own admin role: %d %s", r.status, r.body)
		}
		r = e.call("PUT", "/v1/admin/staff/"+bootstrapAdminID.String(), map[string]any{"roles": []string{}}, tunde)
		if r.status != 409 || !strings.Contains(errorMessage(t, r), "ADMIN_USER_IDS") {
			t.Fatalf("an admin set by configuration was removed: %d %s", r.status, r.body)
		}
		if r := e.call("PUT", "/v1/admin/staff/"+bootstrapAdminID.String(), map[string]any{"roles": []string{"editor"}}, admin); r.status != 409 {
			t.Fatalf("the configured admin removed their own admin role: %d %s", r.status, r.body)
		}
		if r := e.call("PUT", "/v1/admin/staff/"+uuid.NewString(), map[string]any{"roles": []string{"editor"}}, admin); r.status != 404 {
			t.Fatalf("roles for someone who does not exist: %d %s", r.status, r.body)
		}
		for name, body := range map[string]any{
			"student is not a staff role": map[string]any{"roles": []string{"student"}},
			"an unknown role":             map[string]any{"roles": []string{"owner"}},
			"a role twice":                map[string]any{"roles": []string{"editor", "editor"}},
			"no roles field":              map[string]any{},
		} {
			if r := e.call("PUT", path, body, admin); r.status != 422 {
				t.Errorf("%s: %d %s", name, r.status, r.body)
			}
		}
		if n := e.count(`SELECT count(*) FROM roles WHERE role = 'admin'`); n != 2 {
			t.Fatalf("after the refusals there are %d admins", n)
		}

		// Another admin can remove Tunde entirely; he is then a student again.
		r = e.call("PUT", path, map[string]any{"roles": []string{}}, admin)
		var gone api.StaffMember
		r.decode(t, &gone)
		if r.status != 200 || len(gone.Roles) != 0 || gone.GrantedAt != nil || gone.FirstName != "Tunde" {
			t.Fatalf("removing every role: %d %s", r.status, r.body)
		}
		if r := e.call("GET", "/v1/admin/overview", nil, tunde); r.status != 403 {
			t.Fatalf("a former admin still has access: %d", r.status)
		}
		if r := e.call("PUT", path, map[string]any{"roles": []string{}}, admin); r.status != 200 {
			t.Fatalf("removing roles from someone with none: %d", r.status)
		}

		// Every change is in the log with who made it and what it was before and after.
		log := e.auditLog(admin, "entityType=profile&entityId="+tundeID.String())
		if actions(log) != "role.update role.update role.update role.update" {
			t.Fatalf("role audit trail: %s", actions(log))
		}
		first, second, third := log[3], log[2], log[1]
		if fmt.Sprint((*first.Before)["roles"]) != "[]" || fmt.Sprint((*first.After)["roles"]) != "[editor reviewer]" ||
			fmt.Sprint((*second.Before)["roles"]) != "[editor reviewer]" || fmt.Sprint((*second.After)["roles"]) != "[admin editor]" ||
			fmt.Sprint((*third.After)["roles"]) != "[]" {
			t.Fatalf("role changes: %+v %+v %+v", first, second, third)
		}
		for _, a := range log {
			if a.ActorRole != "admin" || a.ActorId == nil || *a.ActorId != bootstrapAdminID || a.ActorName == nil || *a.ActorName != "Ngozi" || a.RequestId == "" {
				t.Fatalf("role audit entry: %+v", a)
			}
		}

		// The log pages, filters by actor, and has no way to be changed.
		r = e.call("GET", "/v1/admin/audit-log?limit=2", nil, admin)
		var page1, page2 api.AuditEntryList
		r.decode(t, &page1)
		if len(page1.Data) != 2 || page1.NextCursor == nil || page1.Data[0].Id <= page1.Data[1].Id {
			t.Fatalf("first page of the log: %s", r.body)
		}
		e.call("GET", "/v1/admin/audit-log?limit=2&cursor="+*page1.NextCursor, nil, admin).decode(t, &page2)
		if len(page2.Data) != 2 || page2.Data[0].Id >= page1.Data[1].Id {
			t.Fatalf("second page of the log: %+v", page2.Data)
		}
		for _, a := range e.auditLog(admin, "limit=50&actorId="+ritaID.String()) {
			if a.ActorId == nil || *a.ActorId != ritaID {
				t.Fatalf("the actor filter let through %+v", a)
			}
		}
		if len(e.auditLog(admin, "actorId="+ritaID.String())) == 0 {
			t.Fatal("Rita's work is not in the log")
		}
		if r := e.call("GET", "/v1/admin/audit-log?cursor=abc", nil, admin); r.status != 422 {
			t.Fatalf("a bad cursor: %d", r.status)
		}
		for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
			if r := e.call(method, "/v1/admin/audit-log", nil, admin); r.status != http.StatusBadRequest && r.status != http.StatusNotFound {
				t.Fatalf("%s on the audit log: %d", method, r.status)
			}
		}
	})

	t.Run("the overview counts the bank and shows where mocks fall short", func(t *testing.T) {
		r := e.call("GET", "/v1/admin/overview", nil, rita)
		var o api.AdminOverview
		r.decode(t, &o)
		if r.status != 200 {
			t.Fatalf("overview: %d %s", r.status, r.body)
		}
		for status, got := range map[string]int{"draft": o.Questions.Draft, "in_review": o.Questions.InReview, "published": o.Questions.Published, "retired": o.Questions.Retired} {
			if want := e.count(`SELECT count(*) FROM questions WHERE status = $1`, status); got != want {
				t.Errorf("%s: overview says %d, the bank has %d", status, got, want)
			}
		}
		if o.Questions.InReview == 0 || o.ReviewableByMe != o.Questions.InReview {
			t.Fatalf("Rita wrote nothing, so she may review all %d in review; got %d", o.Questions.InReview, o.ReviewableByMe)
		}
		// An editor reviews nothing. A reviewer's own questions are not theirs to publish; an
		// admin's are.
		var forAda, forBoth, forAdmin api.AdminOverview
		e.call("GET", "/v1/admin/overview", nil, ada).decode(t, &forAda)
		if forAda.ReviewableByMe != 0 {
			t.Fatalf("an editor has a review queue of %d", forAda.ReviewableByMe)
		}
		_, both := e.person("Kemi", service.RoleEditor, service.RoleReviewer)
		own := e.createQuestion(both, completeQuestion("physics", mechanics, "What is the SI unit of power, for the overview test?"))
		e.move(both, own.Id, "in_review", "")
		e.call("GET", "/v1/admin/overview", nil, both).decode(t, &forBoth)
		e.call("GET", "/v1/admin/overview", nil, admin).decode(t, &forAdmin)
		if forBoth.ReviewableByMe != forBoth.Questions.InReview-1 || forAdmin.ReviewableByMe != forAdmin.Questions.InReview {
			t.Fatalf("review queues: Kemi %d of %d, admin %d of %d", forBoth.ReviewableByMe, forBoth.Questions.InReview, forAdmin.ReviewableByMe, forAdmin.Questions.InReview)
		}

		listed := e.count(`SELECT count(*) FROM exam_subjects es JOIN exams e ON e.id = es.exam_id WHERE es.is_listed AND e.is_active`)
		if len(o.Coverage) != listed {
			t.Fatalf("coverage has %d rows; %d subjects are listed", len(o.Coverage), listed)
		}
		coverage := map[string]api.SubjectCoverage{}
		for _, c := range o.Coverage {
			coverage[c.ExamCode+"/"+c.SubjectSlug] = c
		}
		english := coverage["utme/english-language"]
		if english.FormatQuestionCount != 60 || english.PublishedQuestions != 10 || !english.Shortened || english.SubjectName != "Use of English" {
			t.Fatalf("UTME English: %+v", english)
		}
		for key, c := range coverage {
			slug := strings.SplitN(key, "/", 2)[1]
			want := e.count(`SELECT count(*) FROM questions q JOIN subjects s ON s.id = q.subject_id LEFT JOIN exams e ON e.id = q.exam_id
				WHERE s.slug = $1 AND q.status = 'published' AND q.type = 'objective' AND (q.exam_id IS NULL OR e.code = $2)`, slug, c.ExamCode)
			if c.PublishedQuestions != want || c.Shortened != (c.PublishedQuestions < c.FormatQuestionCount) || c.FormatQuestionCount <= 0 {
				t.Fatalf("%s: %+v, the bank has %d", key, c, want)
			}
		}
		// The count is what a mock would really draw on.
		r = e.call("POST", "/v1/mock-exams/plan", map[string]any{"examCode": "utme", "subjectSlugs": []string{"physics"}}, student)
		var plan api.MockPlan
		r.decode(t, &plan)
		physics := coverage["utme/physics"]
		if plan.QuestionCount != physics.PublishedQuestions || plan.FullQuestionCount != physics.FormatQuestionCount || plan.Shortened != physics.Shortened {
			t.Fatalf("the overview says %+v, the mock plan says %d of %d", physics, plan.QuestionCount, plan.FullQuestionCount)
		}
	})
}
