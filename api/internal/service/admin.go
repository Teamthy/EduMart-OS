package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// AdminStore is the data the staff tooling needs.
type AdminStore interface {
	db.Querier
	InTx(ctx context.Context, fn func(q db.Querier) error) error
}

// Admin is the staff tooling: the question bank and its review workflow, imports, staff roles
// and the audit log. Every exported method starts by checking the caller's role with staff();
// nothing here trusts the transport to have done so.
type Admin struct {
	store     AdminStore
	profiles  ProfileResolver
	bootstrap map[uuid.UUID]bool
	payments  *Payments
}

// NewAdmin builds the service. bootstrapAdmins are the accounts the configuration makes
// admins; their admin role is not removable from the panel, because the next request they
// made would grant it again.
func NewAdmin(s AdminStore, p ProfileResolver, bootstrapAdmins []uuid.UUID) *Admin {
	a := &Admin{store: s, profiles: p, bootstrap: map[uuid.UUID]bool{}}
	for _, id := range bootstrapAdmins {
		a.bootstrap[id] = true
	}
	return a
}

var errNotStaff = &Error{Code: CodeForbidden, Message: "You do not have access to this."}

// anyStaff is every staff role, for actions open to all of them.
var anyStaff = []string{RoleEditor, RoleReviewer}

// roleFor returns the role that lets this profile do something open to the allowed roles.
// An admin may do anything; the more specific role is reported when the profile holds both,
// so the audit log shows the least privilege that was enough.
func roleFor(p Profile, allowed ...string) (string, bool) {
	for _, r := range allowed {
		if r != RoleStudent && p.HasRole(r) {
			return r, true
		}
	}
	if p.HasRole(RoleAdmin) {
		return RoleAdmin, true
	}
	return "", false
}

// staff resolves the caller and refuses anyone who holds none of the allowed roles (or
// admin). It is the one gate every admin action passes through. The role returned is the one
// that authorised the action.
func (a *Admin) staff(ctx context.Context, who auth.Identity, allowed ...string) (Profile, string, error) {
	p, err := a.profiles.Current(ctx, who)
	if err != nil {
		return Profile{}, "", err
	}
	role, ok := roleFor(p, allowed...)
	if !ok {
		return Profile{}, "", errNotStaff
	}
	return p, role, nil
}

// pageLimit applies the default and the ceiling to a requested page size.
func pageLimit(limit, fallback, ceiling int) int {
	if limit < 1 {
		return fallback
	}
	if limit > ceiling {
		return ceiling
	}
	return limit
}

var errBadCursor = Invalid(FieldError{Field: "cursor", Message: "That cursor is not valid."})

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// ---- Overview ----

// QuestionCounts is the number of questions in each status.
type QuestionCounts struct {
	Draft, InReview, Published, Retired int
}

// SubjectCoverage compares a subject's published bank with what its exam's format asks for.
type SubjectCoverage struct {
	ExamCode, SubjectSlug, SubjectName      string
	PublishedQuestions, FormatQuestionCount int
	Shortened                               bool
}

// AdminOverview is what staff see first.
type AdminOverview struct {
	Questions      QuestionCounts
	ReviewableByMe int
	// OpenReports is students' reports waiting for an answer; zero for those who cannot answer.
	OpenReports int
	// Payments is the payments work waiting; nil for those who are not admins.
	Payments *PaymentCounts
	Coverage []SubjectCoverage
}

// Overview returns the counts staff plan their work from.
func (a *Admin) Overview(ctx context.Context, who auth.Identity) (AdminOverview, error) {
	p, _, err := a.staff(ctx, who, anyStaff...)
	if err != nil {
		return AdminOverview{}, err
	}
	var out AdminOverview
	counts, err := a.store.AdminQuestionCounts(ctx)
	if err != nil {
		return out, fmt.Errorf("count questions: %w", err)
	}
	for _, c := range counts {
		switch c.Status {
		case StatusDraft:
			out.Questions.Draft = int(c.Total)
		case StatusInReview:
			out.Questions.InReview = int(c.Total)
		case StatusPublished:
			out.Questions.Published = int(c.Total)
		case StatusRetired:
			out.Questions.Retired = int(c.Total)
		}
	}
	if _, canReview := roleFor(p, RoleReviewer); canReview {
		n, err := a.store.CountReviewQueue(ctx, db.CountReviewQueueParams{IncludeOwn: p.HasRole(RoleAdmin), ProfileID: p.ID})
		if err != nil {
			return out, fmt.Errorf("count review queue: %w", err)
		}
		out.ReviewableByMe = int(n)
		open, err := a.store.CountOpenReports(ctx)
		if err != nil {
			return out, fmt.Errorf("count open reports: %w", err)
		}
		out.OpenReports = int(open)
	}
	if p.HasRole(RoleAdmin) {
		pc, err := a.store.AdminPaymentCounts(ctx)
		if err != nil {
			return out, fmt.Errorf("count payments: %w", err)
		}
		out.Payments = &PaymentCounts{Pending: int(pc.Pending), NeedsReview: int(pc.NeedsReview)}
	}
	rows, err := a.store.AdminCoverage(ctx)
	if err != nil {
		return out, fmt.Errorf("bank coverage: %w", err)
	}
	out.Coverage = make([]SubjectCoverage, 0, len(rows))
	for _, r := range rows {
		out.Coverage = append(out.Coverage, SubjectCoverage{
			ExamCode: r.ExamCode, SubjectSlug: r.SubjectSlug, SubjectName: r.SubjectName,
			PublishedQuestions: int(r.PublishedQuestions), FormatQuestionCount: int(r.FormatQuestionCount),
			Shortened: r.PublishedQuestions < r.FormatQuestionCount,
		})
	}
	return out, nil
}

// ---- Staff ----

// StaffMember is a person and the staff roles they hold.
type StaffMember struct {
	ProfileID uuid.UUID
	FirstName string
	Roles     []string
	GrantedAt *time.Time
}

// ListStaff returns everyone holding a staff role. Admins only.
func (a *Admin) ListStaff(ctx context.Context, who auth.Identity) ([]StaffMember, error) {
	if _, _, err := a.staff(ctx, who, RoleAdmin); err != nil {
		return nil, err
	}
	return a.listStaff(ctx, a.store)
}

func (a *Admin) listStaff(ctx context.Context, q db.Querier) ([]StaffMember, error) {
	rows, err := q.ListStaff(ctx)
	if err != nil {
		return nil, fmt.Errorf("list staff: %w", err)
	}
	out := make([]StaffMember, 0, len(rows))
	for _, r := range rows {
		at := r.GrantedAt
		out = append(out, StaffMember{ProfileID: r.ID, FirstName: r.FirstName, Roles: r.Roles, GrantedAt: &at})
	}
	return out, nil
}

// roleChange describes a proposed change to one person's roles, for checkRoleChange.
type roleChange struct {
	Actor, Target   uuid.UUID
	Admins          []uuid.UUID // everyone who is an admin now
	KeepsAdmin      bool        // whether the target is an admin afterwards
	TargetBootstrap bool        // whether the configuration makes the target an admin
}

// checkRoleChange holds the rules that keep the panel from locking everyone out.
func checkRoleChange(c roleChange) *Error {
	isAdmin := false
	for _, id := range c.Admins {
		if id == c.Target {
			isAdmin = true
		}
	}
	if !isAdmin || c.KeepsAdmin {
		return nil
	}
	switch {
	case c.Actor == c.Target:
		return &Error{Code: CodeConflict, Message: "You cannot remove your own admin role. Ask another admin to do it."}
	case len(c.Admins) <= 1:
		return &Error{Code: CodeConflict, Message: "This is the last admin. Make someone else an admin first."}
	case c.TargetBootstrap:
		return &Error{Code: CodeConflict, Message: "This admin is set in the server's configuration (ADMIN_USER_IDS) and can only be removed there."}
	}
	return nil
}

// SetRoles makes a person hold exactly the given staff roles. Admins only.
func (a *Admin) SetRoles(ctx context.Context, who auth.Identity, profileID uuid.UUID, roles []string) (StaffMember, error) {
	actor, role, err := a.staff(ctx, who, RoleAdmin)
	if err != nil {
		return StaffMember{}, err
	}
	want := map[string]bool{}
	for _, r := range roles {
		if r != RoleEditor && r != RoleReviewer && r != RoleAdmin {
			return StaffMember{}, Invalid(FieldError{Field: "roles", Message: "Roles are editor, reviewer and admin."})
		}
		want[r] = true
	}

	out := StaffMember{ProfileID: profileID, Roles: []string{}}
	err = a.store.InTx(ctx, func(q db.Querier) error {
		name, err := q.GetProfileName(ctx, profileID)
		if store.NotFound(err) {
			return NotFound("That person")
		}
		if err != nil {
			return fmt.Errorf("get profile %s: %w", profileID, err)
		}
		out.FirstName = name
		admins, err := q.LockAdminIDs(ctx)
		if err != nil {
			return fmt.Errorf("lock admins: %w", err)
		}
		if e := checkRoleChange(roleChange{
			Actor: actor.ID, Target: profileID, Admins: admins, KeepsAdmin: want[RoleAdmin], TargetBootstrap: a.bootstrap[profileID],
		}); e != nil {
			return e
		}
		before, err := q.ListRoles(ctx, profileID)
		if err != nil {
			return fmt.Errorf("list roles: %w", err)
		}
		had := map[string]bool{}
		for _, r := range before {
			had[r] = true
			if !want[r] {
				if _, err := q.RevokeRole(ctx, db.RevokeRoleParams{ProfileID: profileID, Role: r}); err != nil {
					return fmt.Errorf("revoke role %s: %w", r, err)
				}
			}
		}
		for r := range want {
			if !had[r] {
				if _, err := q.GrantRole(ctx, db.GrantRoleParams{ProfileID: profileID, Role: r, GrantedBy: &actor.ID}); err != nil {
					return fmt.Errorf("grant role %s: %w", r, err)
				}
			}
		}
		after, err := q.ListRoles(ctx, profileID)
		if err != nil {
			return fmt.Errorf("list roles: %w", err)
		}
		if len(after) > 0 {
			staff, err := a.listStaff(ctx, q)
			if err != nil {
				return err
			}
			for _, m := range staff {
				if m.ProfileID == profileID {
					out = m
				}
			}
		}
		sort.Strings(before)
		return audit(ctx, q, auditEntry{
			Actor: &actor.ID, Role: role, Action: "role.update", EntityType: "profile", EntityID: profileID.String(),
			Before: map[string]any{"roles": before}, After: map[string]any{"roles": after},
		})
	})
	return out, err
}

// ---- Audit log ----

// AuditEntry is one line of the audit log.
type AuditEntry struct {
	ID            int64
	ActorID       *uuid.UUID
	ActorName     string
	ActorRole     string
	Action        string
	EntityType    string
	EntityID      string
	Before, After map[string]any
	RequestID     string
	CreatedAt     time.Time
}

// AuditFilter narrows the audit log. Empty fields match everything.
type AuditFilter struct {
	EntityType, EntityID string
	ActorID              *uuid.UUID
	Limit                int
	Cursor               string
}

// AuditLog returns one page of the audit log, newest first. Admins only.
func (a *Admin) AuditLog(ctx context.Context, who auth.Identity, f AuditFilter) ([]AuditEntry, string, error) {
	if _, _, err := a.staff(ctx, who, RoleAdmin); err != nil {
		return nil, "", err
	}
	limit := pageLimit(f.Limit, 20, 50)
	arg := db.ListAuditLogParams{ActorID: f.ActorID, MaxRows: int32(limit + 1)} //nolint:gosec // limit is at most 50
	if f.EntityType != "" {
		arg.EntityType = &f.EntityType
	}
	if f.EntityID != "" {
		arg.EntityID = &f.EntityID
	}
	if f.Cursor != "" {
		id, err := strconv.ParseInt(f.Cursor, 10, 64)
		if err != nil || id < 1 {
			return nil, "", errBadCursor
		}
		arg.BeforeID = &id
	}
	rows, err := a.store.ListAuditLog(ctx, arg)
	if err != nil {
		return nil, "", fmt.Errorf("list audit log: %w", err)
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		next = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	}
	out := make([]AuditEntry, 0, len(rows))
	for _, r := range rows {
		e := AuditEntry{
			ID: r.ID, ActorID: r.ActorID, ActorName: deref(r.ActorName), ActorRole: r.ActorRole, Action: r.Action,
			EntityType: r.EntityType, EntityID: r.EntityID, RequestID: r.RequestID, CreatedAt: r.CreatedAt,
		}
		// Entries are written by audit() as JSON objects; anything else is shown as absent.
		if len(r.Before) > 0 {
			_ = json.Unmarshal(r.Before, &e.Before)
		}
		if len(r.After) > 0 {
			_ = json.Unmarshal(r.After, &e.After)
		}
		out = append(out, e)
	}
	return out, next, nil
}
