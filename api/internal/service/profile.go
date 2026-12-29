package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// Role names. Everyone is a student; the others are staff roles stored in the roles table.
const (
	RoleStudent  = "student"
	RoleEditor   = "editor"
	RoleReviewer = "reviewer"
	RoleAdmin    = "admin"
)

// Settings are a student's display preferences.
type Settings struct {
	FontScale float64 `json:"fontScale"`
	DataSaver bool    `json:"dataSaver"`
}

// DefaultSettings apply until the student changes them.
var DefaultSettings = Settings{FontScale: 1, DataSaver: false}

// Plan is kept for clients written before points: there are no plans to be on any more, and
// everyone gets the same free allowance. See Profile.Points for what a student holds.
type Plan struct {
	Code, Name string
}

// Profile is a signed-in student.
type Profile struct {
	ID              uuid.UUID
	FirstName       string
	TargetExam      *string
	ExamYear        *int
	IsUnder18       *bool
	GuardianConsent bool
	TermsAccepted   bool
	SubjectIDs      []uuid.UUID
	Roles           []string
	Plan            Plan
	// Points is the wallet balance.
	Points    int64
	Settings  Settings
	Onboarded bool
}

// HasRole reports whether the profile holds a role.
func (p Profile) HasRole(role string) bool {
	for _, r := range p.Roles {
		if r == role {
			return true
		}
	}
	return false
}

// ProfileUpdate carries the fields a student is changing. Nil means "leave as it is".
type ProfileUpdate struct {
	FirstName       *string
	TargetExam      *string
	ExamYear        *int
	IsUnder18       *bool
	GuardianConsent *bool
	TermsAccepted   *bool
	SubjectIDs      *[]uuid.UUID
	Settings        *Settings
}

// ProfileStore is the data the profile service needs.
type ProfileStore interface {
	db.Querier
	InTx(ctx context.Context, fn func(q db.Querier) error) error
}

// Profiles manages the signed-in student's own record.
type Profiles struct {
	store   ProfileStore
	admins  map[uuid.UUID]bool
	signIns SignInRemover
}

// ProfileOption adjusts the profile service.
type ProfileOption func(*Profiles)

// WithBootstrapAdmins names the accounts (auth user IDs, the token's `sub`) that are given
// the admin role the first time they are seen. It is how the first admin comes to exist.
// User IDs are used rather than emails because an email claim proves nothing where sign-up
// does not confirm addresses.
func WithBootstrapAdmins(ids []uuid.UUID) ProfileOption {
	return func(s *Profiles) {
		for _, id := range ids {
			s.admins[id] = true
		}
	}
}

// NewProfiles builds the service.
func NewProfiles(s ProfileStore, opts ...ProfileOption) *Profiles {
	p := &Profiles{store: s, admins: map[uuid.UUID]bool{}}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Current returns the caller's profile, creating it the first time they are seen.
// A suspended account gets account_suspended from here, which every authenticated route
// passes through.
func (s *Profiles) Current(ctx context.Context, who auth.Identity) (Profile, error) {
	p, err := s.current(ctx, who)
	if err != nil || !s.admins[who.UserID] || p.HasRole(RoleAdmin) {
		return p, err
	}
	return s.bootstrapAdmin(ctx, p)
}

func (s *Profiles) current(ctx context.Context, who auth.Identity) (Profile, error) {
	p, err := s.load(ctx, s.store, who.UserID)
	if err == nil {
		return p, nil
	}
	if !store.NotFound(err) {
		return Profile{}, err
	}
	err = s.store.InTx(ctx, func(q db.Querier) error {
		if err := q.LockAccount(ctx, who.UserID); err != nil {
			return fmt.Errorf("lock account: %w", err)
		}
		// Asked after taking the lock, so a deletion that has just finished is seen.
		gone, err := q.IsAccountDeleted(ctx, who.UserID)
		if err != nil {
			return fmt.Errorf("check deleted accounts: %w", err)
		}
		if gone {
			return errAccountDeleted
		}
		if err := q.EnsureProfile(ctx, db.EnsureProfileParams{ID: who.UserID, FirstName: who.FirstName}); err != nil {
			return fmt.Errorf("create profile: %w", err)
		}
		p, err = s.load(ctx, q, who.UserID)
		return err
	})
	return p, err
}

// bootstrapAdmin grants the admin role to an account named in the configuration and records
// it. Two requests arriving together grant it once and audit it once.
func (s *Profiles) bootstrapAdmin(ctx context.Context, p Profile) (Profile, error) {
	var out Profile
	err := s.store.InTx(ctx, func(q db.Querier) error {
		granted, err := q.GrantRole(ctx, db.GrantRoleParams{ProfileID: p.ID, Role: RoleAdmin})
		if err != nil {
			return fmt.Errorf("grant bootstrap admin: %w", err)
		}
		if out, err = s.load(ctx, q, p.ID); err != nil {
			return err
		}
		if granted == 0 {
			return nil
		}
		return audit(ctx, q, auditEntry{
			Role: roleSystem, Action: "role.bootstrap", EntityType: "profile", EntityID: p.ID.String(),
			Before: map[string]any{"roles": staffRoles(p.Roles)}, After: map[string]any{"roles": staffRoles(out.Roles)},
		})
	})
	return out, err
}

// staffRoles drops "student", which everyone has and no row records.
func staffRoles(roles []string) []string {
	out := make([]string, 0, len(roles))
	for _, r := range roles {
		if r != RoleStudent {
			out = append(out, r)
		}
	}
	return out
}

func (s *Profiles) load(ctx context.Context, q db.Querier, id uuid.UUID) (Profile, error) {
	row, err := q.GetProfile(ctx, id)
	if err != nil {
		if store.NotFound(err) {
			return Profile{}, err
		}
		return Profile{}, fmt.Errorf("get profile: %w", err)
	}
	if row.Status == "suspended" {
		return Profile{}, &Error{Code: CodeAccountSuspended, Message: "This account has been suspended. Contact support."}
	}
	p := Profile{
		ID: row.ID, FirstName: row.FirstName, TargetExam: row.TargetExamCode, IsUnder18: row.IsUnder18,
		GuardianConsent: row.GuardianConsentAt != nil, TermsAccepted: row.TermsAcceptedAt != nil,
		Onboarded: row.OnboardedAt != nil, Settings: DefaultSettings,
	}
	p.Plan = Plan{Code: "free", Name: "Free"}
	if p.Points, err = q.GetWalletBalance(ctx, id); err != nil {
		return Profile{}, fmt.Errorf("get wallet balance: %w", err)
	}
	if row.ExamYear != nil {
		y := int(*row.ExamYear)
		p.ExamYear = &y
	}
	if len(row.Settings) > 0 {
		// Unknown or missing keys keep their defaults.
		_ = json.Unmarshal(row.Settings, &p.Settings)
		if p.Settings.FontScale == 0 {
			p.Settings.FontScale = DefaultSettings.FontScale
		}
	}
	roles, err := q.ListRoles(ctx, id)
	if err != nil {
		return Profile{}, fmt.Errorf("list roles: %w", err)
	}
	p.Roles = append([]string{RoleStudent}, roles...)
	p.SubjectIDs, err = q.ListProfileSubjectIDs(ctx, id)
	if err != nil {
		return Profile{}, fmt.Errorf("list profile subjects: %w", err)
	}
	return p, nil
}

// Update applies the changes and returns the new profile.
func (s *Profiles) Update(ctx context.Context, who auth.Identity, u ProfileUpdate) (Profile, error) {
	current, err := s.Current(ctx, who)
	if err != nil {
		return Profile{}, err
	}

	var fields []FieldError
	params := db.UpdateProfileParams{ID: who.UserID, IsUnder18: u.IsUnder18, GuardianConsent: u.GuardianConsent, TermsAccepted: u.TermsAccepted}

	if u.FirstName != nil {
		name := strings.Join(strings.Fields(*u.FirstName), " ")
		if name == "" || utf8.RuneCountInString(name) > 60 {
			fields = append(fields, FieldError{"firstName", "Enter a first name of up to 60 characters."})
		}
		params.FirstName = &name
		current.FirstName = name
	}
	if u.ExamYear != nil {
		if *u.ExamYear < 2020 || *u.ExamYear > 2100 {
			fields = append(fields, FieldError{"examYear", "Enter a valid exam year."})
		}
		y := int32(*u.ExamYear) //nolint:gosec // range-checked just above; an out-of-range year is refused below
		params.ExamYear = &y
	}
	if u.TargetExam != nil {
		exam, err := s.store.GetActiveExamByCode(ctx, *u.TargetExam)
		switch {
		case store.NotFound(err):
			fields = append(fields, FieldError{"targetExam", "Choose one of the listed exams."})
		case err != nil:
			return Profile{}, fmt.Errorf("get exam %q: %w", *u.TargetExam, err)
		default:
			params.TargetExamID = &exam.ID
			current.TargetExam = &exam.Code
		}
	}
	if u.SubjectIDs != nil && len(*u.SubjectIDs) > 0 {
		n, err := s.store.CountListedExamSubjects(ctx, *u.SubjectIDs)
		if err != nil {
			return Profile{}, fmt.Errorf("check subjects: %w", err)
		}
		if int(n) != len(*u.SubjectIDs) {
			fields = append(fields, FieldError{"subjectIds", "One or more of those subjects is not available."})
		}
	}
	if u.Settings != nil {
		if u.Settings.FontScale < 0.85 || u.Settings.FontScale > 1.6 {
			fields = append(fields, FieldError{"settings.fontScale", "Text size must be between 0.85 and 1.6."})
		}
		raw, err := json.Marshal(u.Settings)
		if err != nil {
			return Profile{}, fmt.Errorf("encode settings: %w", err)
		}
		params.Settings = raw
	}

	// Parental consent: a student who says they are under 18 must also record that a parent or
	// guardian agrees, either now or earlier. Withdrawing consent while under 18 is refused too.
	under18 := current.IsUnder18
	if u.IsUnder18 != nil {
		under18 = u.IsUnder18
	}
	consent := current.GuardianConsent
	if u.GuardianConsent != nil {
		consent = *u.GuardianConsent
	}
	if under18 != nil && *under18 && !consent {
		fields = append(fields, FieldError{"guardianConsent", "If you are under 18, a parent or guardian must agree before you continue."})
	}
	if len(fields) > 0 {
		return Profile{}, Invalid(fields...)
	}

	terms := current.TermsAccepted || (u.TermsAccepted != nil && *u.TermsAccepted)
	params.MarkOnboarded = current.FirstName != "" && current.TargetExam != nil && terms && under18 != nil

	var out Profile
	err = s.store.InTx(ctx, func(q db.Querier) error {
		if err := q.UpdateProfile(ctx, params); err != nil {
			return fmt.Errorf("update profile: %w", err)
		}
		if u.SubjectIDs != nil {
			if err := q.DeleteProfileSubjects(ctx, who.UserID); err != nil {
				return fmt.Errorf("clear profile subjects: %w", err)
			}
			if len(*u.SubjectIDs) > 0 {
				if err := q.AddProfileSubjects(ctx, db.AddProfileSubjectsParams{ProfileID: who.UserID, ExamSubjectIds: *u.SubjectIDs}); err != nil {
					return fmt.Errorf("save profile subjects: %w", err)
				}
			}
		}
		out, err = s.load(ctx, q, who.UserID)
		return err
	})
	return out, err
}
