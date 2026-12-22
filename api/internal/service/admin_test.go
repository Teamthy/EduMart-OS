package service

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func person(roles ...string) Profile {
	return Profile{ID: uuid.New(), Roles: append([]string{RoleStudent}, roles...)}
}

func TestRoleFor(t *testing.T) {
	tests := []struct {
		name    string
		holds   []string
		allowed []string
		want    string
		ok      bool
	}{
		{"a student is never staff", nil, anyStaff, "", false},
		{"student is not a role that opens anything", nil, []string{RoleStudent}, "", false},
		{"an editor may do editor work", []string{RoleEditor}, []string{RoleEditor}, RoleEditor, true},
		{"an editor may not do reviewer work", []string{RoleEditor}, []string{RoleReviewer}, "", false},
		{"a reviewer may not do editor work", []string{RoleReviewer}, []string{RoleEditor}, "", false},
		{"a reviewer may not do admin work", []string{RoleReviewer}, []string{RoleAdmin}, "", false},
		{"an admin may do anything", []string{RoleAdmin}, []string{RoleEditor}, RoleAdmin, true},
		{"the narrower role is the one recorded", []string{RoleAdmin, RoleEditor}, []string{RoleEditor}, RoleEditor, true},
		{"admin work is recorded as admin", []string{RoleAdmin, RoleEditor}, []string{RoleAdmin}, RoleAdmin, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := roleFor(person(tt.holds...), tt.allowed...)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("roleFor = %q, %v; want %q, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestTransitionRole(t *testing.T) {
	editor, reviewer, admin, both := person(RoleEditor), person(RoleReviewer), person(RoleAdmin), person(RoleEditor, RoleReviewer)
	someoneElse := uuid.New()
	tests := []struct {
		name     string
		actor    Profile
		from, to string
		author   *uuid.UUID
		wantRole string
		wantCode Code
	}{
		{"editor submits", editor, StatusDraft, StatusInReview, &editor.ID, RoleEditor, ""},
		{"admin submits", admin, StatusDraft, StatusInReview, &someoneElse, RoleAdmin, ""},
		{"reviewer cannot submit", reviewer, StatusDraft, StatusInReview, &someoneElse, "", CodeForbidden},
		{"reviewer publishes another's work", reviewer, StatusInReview, StatusPublished, &someoneElse, RoleReviewer, ""},
		{"reviewer publishes a question with no author", reviewer, StatusInReview, StatusPublished, nil, RoleReviewer, ""},
		{"reviewer cannot publish their own", both, StatusInReview, StatusPublished, &both.ID, "", CodeForbidden},
		{"editor cannot publish", editor, StatusInReview, StatusPublished, &someoneElse, "", CodeForbidden},
		{"admin publishes their own, as admin", admin, StatusInReview, StatusPublished, &admin.ID, RoleAdmin, ""},
		{"admin publishes another's, as admin", admin, StatusInReview, StatusPublished, &someoneElse, RoleAdmin, ""},
		{"reviewer sends back", reviewer, StatusInReview, StatusDraft, &someoneElse, RoleReviewer, ""},
		{"editor cannot send back", editor, StatusInReview, StatusDraft, &editor.ID, "", CodeForbidden},
		{"reviewer retires", reviewer, StatusPublished, StatusRetired, nil, RoleReviewer, ""},
		{"editor cannot retire", editor, StatusPublished, StatusRetired, nil, "", CodeForbidden},
		{"reviewer revives", reviewer, StatusRetired, StatusDraft, nil, RoleReviewer, ""},
		{"a draft cannot be published directly", admin, StatusDraft, StatusPublished, nil, "", CodeConflict},
		{"a published question cannot go back to draft", admin, StatusPublished, StatusDraft, nil, "", CodeConflict},
		{"a published question cannot go back to review", reviewer, StatusPublished, StatusInReview, nil, "", CodeConflict},
		{"a retired question cannot be published", admin, StatusRetired, StatusPublished, nil, "", CodeConflict},
		{"a draft cannot be retired", admin, StatusDraft, StatusRetired, nil, "", CodeConflict},
		{"moving to the same status is refused", admin, StatusDraft, StatusDraft, nil, "", CodeConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			role, err := transitionRole(tt.actor, tt.from, tt.to, tt.author)
			var code Code
			if err != nil {
				code = err.Code
			}
			if role != tt.wantRole || code != tt.wantCode {
				t.Fatalf("transitionRole = %q, %q; want %q, %q", role, code, tt.wantRole, tt.wantCode)
			}
		})
	}
}

func TestCheckRoleChange(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	tests := []struct {
		name string
		c    roleChange
		want string // a word from the refusal, or "" when allowed
	}{
		{"granting a role to a non-admin", roleChange{Actor: a, Target: c, Admins: []uuid.UUID{a}}, ""},
		{"an admin keeps admin", roleChange{Actor: a, Target: b, Admins: []uuid.UUID{a, b}, KeepsAdmin: true}, ""},
		{"removing another admin", roleChange{Actor: a, Target: b, Admins: []uuid.UUID{a, b}}, ""},
		{"removing your own admin role", roleChange{Actor: a, Target: a, Admins: []uuid.UUID{a, b}}, "your own"},
		{"removing the last admin", roleChange{Actor: a, Target: b, Admins: []uuid.UUID{b}}, "last admin"},
		{"removing an admin set by configuration", roleChange{Actor: a, Target: b, Admins: []uuid.UUID{a, b}, TargetBootstrap: true}, "ADMIN_USER_IDS"},
		{"a configured account that is not an admin can be changed", roleChange{Actor: a, Target: c, Admins: []uuid.UUID{a}, TargetBootstrap: true}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkRoleChange(tt.c)
			switch {
			case tt.want == "" && err != nil:
				t.Fatalf("refused: %v", err)
			case tt.want != "" && (err == nil || err.Code != CodeConflict || !strings.Contains(err.Message, tt.want)):
				t.Fatalf("error = %v, want a conflict mentioning %q", err, tt.want)
			}
		})
	}
}

func TestQuestionMissing(t *testing.T) {
	topic := uuid.New()
	complete := func() questionState {
		return questionState{
			TopicID: &topic, Explanation: "Because.", Source: "S", Licence: "L",
			Options: []optionState{{Label: "A", Body: "4", IsCorrect: true}, {Label: "B", Body: "5"}},
		}
	}
	tests := []struct {
		name   string
		change func(*questionState)
		want   string
	}{
		{"complete", func(*questionState) {}, ""},
		{"no topic", func(s *questionState) { s.TopicID = nil }, "topicId"},
		{"blank explanation", func(s *questionState) { s.Explanation = " \n" }, "explanation"},
		{"blank source and licence", func(s *questionState) { s.Source, s.Licence = "", " " }, "source,licence"},
		{"one option", func(s *questionState) { s.Options = s.Options[:1] }, "options"},
		{"no options", func(s *questionState) { s.Options = nil }, "options,options"},
		{"no correct option", func(s *questionState) { s.Options[0].IsCorrect = false }, "options"},
		{"two correct options", func(s *questionState) { s.Options[1].IsCorrect = true }, "options"},
		{"an empty option", func(s *questionState) { s.Options[1].Body = "  " }, "options"},
		{"everything missing", func(s *questionState) { *s = questionState{} }, "topicId,explanation,source,licence,options,options"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := complete()
			tt.change(&s)
			var fields []string
			for _, f := range s.missing() {
				fields = append(fields, f.Field)
			}
			if got := strings.Join(fields, ","); got != tt.want {
				t.Fatalf("missing = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCheckOptions(t *testing.T) {
	up := "up"
	tests := []struct {
		name    string
		options []OptionInput
		wantErr bool
	}{
		{"none, as in a new draft", nil, false},
		{"two, one correct", []OptionInput{{Label: "A", Body: "4", IsCorrect: true}, {Label: "B", Body: "5"}}, false},
		{"none correct yet", []OptionInput{{Label: "A", Body: "4"}, {Label: "B", Body: "5"}}, false},
		{"two correct", []OptionInput{{Label: "A", Body: "4", IsCorrect: true}, {Label: "B", Body: "5", IsCorrect: true}}, true},
		{"a repeated label", []OptionInput{{Label: "A", Body: "4"}, {Label: "A", Body: "5"}}, true},
		{"an unknown label", []OptionInput{{Label: "F", Body: "4"}}, true},
		{"a lower-case label", []OptionInput{{Label: "a", Body: "4"}}, true},
		{"a blank body", []OptionInput{{Label: "A", Body: " \t"}}, true},
		{"a bad direction", []OptionInput{{Label: "A", Body: "4", Dir: &up}}, true},
		{"six options", []OptionInput{{Label: "A", Body: "1"}, {Label: "B", Body: "2"}, {Label: "C", Body: "3"}, {Label: "D", Body: "4"}, {Label: "E", Body: "5"}, {Label: "E", Body: "6"}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := checkOptions(tt.options); (len(got) > 0) != tt.wantErr {
				t.Fatalf("checkOptions = %+v, wantErr %v", got, tt.wantErr)
			}
		})
	}
}

func TestPageLimit(t *testing.T) {
	for _, tt := range []struct{ in, want int }{{0, 20}, {-3, 20}, {1, 1}, {50, 50}, {51, 50}} {
		if got := pageLimit(tt.in, 20, 50); got != tt.want {
			t.Errorf("pageLimit(%d) = %d, want %d", tt.in, got, tt.want)
		}
	}
}
