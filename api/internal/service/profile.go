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

// Plan is the student's current plan. Until payments exist everyone is on the free plan.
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
	Settings        Settings
	Onboarded       bool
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
	store ProfileStore
}

// NewProfiles builds the service.
func NewProfiles(s ProfileStore) *Profiles { return &Profiles{store: s} }

// Current returns the caller's profile, creating it the first time they are seen.
// A suspended account gets account_suspended from here, which every authenticated route
// passes through.
func (s *Profiles) Current(ctx context.Context, who auth.Identity) (Profile, error) {
	p, err := s.load(ctx, s.store, who.UserID)
	if err == nil {
		return p, nil
	}
	if !store.NotFound(err) {
		return Profile{}, err
	}
	if err := s.store.EnsureProfile(ctx, db.EnsureProfileParams{ID: who.UserID, FirstName: who.FirstName}); err != nil {
		return Profile{}, fmt.Errorf("create profile: %w", err)
	}
	return s.load(ctx, s.store, who.UserID)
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
		Plan: Plan{Code: "free", Name: "Free"},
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
