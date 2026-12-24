package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/auth"
	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// What the dashboard shows and when.
const (
	// A topic is judged only after this many answers; fewer says little about the student.
	weakTopicMinAttempted = 3
	// A topic is weak while fewer than this share of answers in it were right.
	weakTopicBelowPercent = 60
	weakTopicsShown       = 5
	// How many days of activity are returned, today last.
	activityDays     = 14
	recentMocksShown = 6
	// From this many missed questions in one subject, going over them is suggested before
	// anything else new.
	missedWorthASet = 5
	// Enough history to find the longest run of days in any one exam season.
	streakHistoryDays = 400
)

// The kinds of next step the dashboard can suggest.
const (
	NextResumeMock     = "resume_mock"
	NextResumePractice = "resume_practice"
	NextMissed         = "missed"
	NextWeakTopic      = "weak_topic"
	NextStart          = "start"
)

// ProgressTotals counts everything the student has done.
type ProgressTotals struct {
	QuestionsAnswered, CorrectAnswers       int
	PracticeSetsFinished, MockExamsFinished int
}

// Streak is the run of days in a row with at least one answer. A run that reached yesterday
// is still alive: Current counts it and AnsweredToday is zero.
type Streak struct {
	Current, Longest, AnsweredToday int
}

// DayActivity is how many questions were answered on one calendar day (Africa/Lagos).
type DayActivity struct {
	Day      time.Time
	Answered int
}

// SubjectProgress is the student's record in one subject.
type SubjectProgress struct {
	ExamCode, SubjectSlug, SubjectName string
	Attempted, Correct, Missed         int
	LastPractisedAt                    time.Time
}

// WeakTopic is a topic the student gets wrong more often than not.
type WeakTopic struct {
	TopicID                            uuid.UUID
	TopicName                          string
	ExamCode, SubjectSlug, SubjectName string
	Attempted, Correct                 int
}

// MockScore is one finished mock exam, for the trend.
type MockScore struct {
	ID              uuid.UUID
	Mode, ExamCode  string
	SubjectNames    []string
	Score, MaxScore float64
	FinishedAt      time.Time
}

// NextStep is the one thing the dashboard suggests doing now. Only the fields its Kind needs
// are set.
type NextStep struct {
	Kind                               string
	MockID, SetID                      *uuid.UUID
	ExamCode, SubjectSlug, SubjectName string
	TopicID                            *uuid.UUID
	TopicName                          string
	// Count is the questions left in a set to resume, or waiting in the missed bank.
	Count int
}

// ProgressReport is the whole dashboard.
type ProgressReport struct {
	Totals      ProgressTotals
	Streak      Streak
	Activity    []DayActivity
	Subjects    []SubjectProgress
	WeakTopics  []WeakTopic
	RecentMocks []MockScore
	Next        NextStep
}

// ProgressStore is the data the dashboard needs.
type ProgressStore interface {
	db.Querier
}

// Progress builds the student's dashboard from the running totals kept as answers are scored.
type Progress struct {
	store    ProgressStore
	profiles ProfileResolver
	now      func() time.Time
}

// NewProgress builds the service.
func NewProgress(s ProgressStore, p ProfileResolver) *Progress {
	return &Progress{store: s, profiles: p, now: time.Now}
}

// streaks works out the current and longest runs of consecutive days. days must be distinct
// and newest first; today is the student's calendar date. A run counts as current if its
// last day is today or yesterday, so a student is not told their streak is gone on the
// morning of a day they have not practised yet.
func streaks(days []time.Time, today time.Time) (current, longest int) {
	const day = 24 * time.Hour
	run := 0
	for i, d := range days {
		if i > 0 && days[i-1].Sub(d) == day {
			run++
		} else {
			run = 1
		}
		if run > longest {
			longest = run
		}
	}
	if len(days) == 0 || today.Sub(days[0]) > day {
		return 0, longest
	}
	current = 1
	for i := 1; i < len(days) && days[i-1].Sub(days[i]) == day; i++ {
		current++
	}
	return current, longest
}

// activity lays the answered counts out as one entry per day for the last n days, oldest
// first and ending today, with zero for days nothing was answered.
func activity(answered map[time.Time]int, today time.Time, n int) []DayActivity {
	out := make([]DayActivity, 0, n)
	for i := n - 1; i >= 0; i-- {
		d := today.AddDate(0, 0, -i)
		out = append(out, DayActivity{Day: d, Answered: answered[d]})
	}
	return out
}

// subjectChoice is a subject the student picked at setup.
type subjectChoice struct {
	ExamCode, SubjectSlug, SubjectName string
}

// nextInputs is what chooseNext decides from.
type nextInputs struct {
	OpenMock   *uuid.UUID
	OpenSet    *PracticeSetSummary
	Subjects   []SubjectProgress
	WeakTopics []WeakTopic
	// Chosen is the student's own subjects, in syllabus order.
	Chosen []subjectChoice
}

// chooseNext picks the one suggestion, in this order: finish what is running (an exam on the
// clock first), then go over missed questions once a subject has a set's worth, then the
// weakest topic, and otherwise one of the student's own subjects: the first never practised,
// or failing that the one left longest. A student who chose no subjects is just told to start.
func chooseNext(in nextInputs) NextStep {
	if in.OpenMock != nil {
		return NextStep{Kind: NextResumeMock, MockID: in.OpenMock}
	}
	if s := in.OpenSet; s != nil && s.AnsweredCount < s.QuestionCount {
		return NextStep{Kind: NextResumePractice, SetID: &s.ID, ExamCode: s.ExamCode, SubjectSlug: s.SubjectSlug,
			SubjectName: s.SubjectName, Count: s.QuestionCount - s.AnsweredCount}
	}
	var most *SubjectProgress
	for i := range in.Subjects {
		if s := &in.Subjects[i]; s.Missed >= missedWorthASet && (most == nil || s.Missed > most.Missed) {
			most = s
		}
	}
	if most != nil {
		return NextStep{Kind: NextMissed, ExamCode: most.ExamCode, SubjectSlug: most.SubjectSlug, SubjectName: most.SubjectName, Count: most.Missed}
	}
	if len(in.WeakTopics) > 0 {
		t := in.WeakTopics[0]
		return NextStep{Kind: NextWeakTopic, ExamCode: t.ExamCode, SubjectSlug: t.SubjectSlug, SubjectName: t.SubjectName,
			TopicID: &t.TopicID, TopicName: t.TopicName}
	}
	var pick *subjectChoice
	var pickedAt time.Time
	for i := range in.Chosen {
		c := &in.Chosen[i]
		var last *time.Time
		for j := range in.Subjects {
			if in.Subjects[j].SubjectSlug == c.SubjectSlug {
				last = &in.Subjects[j].LastPractisedAt
			}
		}
		if last == nil {
			pick = c
			break
		}
		if pick == nil || last.Before(pickedAt) {
			pick, pickedAt = c, *last
		}
	}
	if pick != nil {
		return NextStep{Kind: NextStart, ExamCode: pick.ExamCode, SubjectSlug: pick.SubjectSlug, SubjectName: pick.SubjectName}
	}
	return NextStep{Kind: NextStart}
}

// Get returns the signed-in student's dashboard.
func (p *Progress) Get(ctx context.Context, who auth.Identity) (ProgressReport, error) {
	prof, err := p.profiles.Current(ctx, who)
	if err != nil {
		return ProgressReport{}, err
	}
	var out ProgressReport

	totals, err := p.store.GetProgressTotals(ctx, prof.ID)
	if err != nil {
		return out, fmt.Errorf("progress totals: %w", err)
	}
	out.Totals = ProgressTotals{
		QuestionsAnswered: int(totals.Attempted), CorrectAnswers: int(totals.Correct),
		PracticeSetsFinished: int(totals.PracticeSets), MockExamsFinished: int(totals.MockExams),
	}
	today := totals.Today.Time

	days, err := p.store.ListActiveDays(ctx, db.ListActiveDaysParams{ProfileID: prof.ID, MaxRows: streakHistoryDays})
	if err != nil {
		return out, fmt.Errorf("active days: %w", err)
	}
	dates := make([]time.Time, 0, len(days))
	answered := make(map[time.Time]int, len(days))
	for _, d := range days {
		dates = append(dates, d.Day.Time)
		answered[d.Day.Time] = int(d.QuestionsAnswered)
	}
	out.Streak.Current, out.Streak.Longest = streaks(dates, today)
	out.Streak.AnsweredToday = answered[today]
	out.Activity = activity(answered, today, activityDays)

	subjects, err := p.store.ListSubjectProgress(ctx, db.ListSubjectProgressParams{ProfileID: prof.ID, TargetExamCode: prof.TargetExam})
	if err != nil {
		return out, fmt.Errorf("subject progress: %w", err)
	}
	out.Subjects = make([]SubjectProgress, 0, len(subjects))
	for _, s := range subjects {
		out.Subjects = append(out.Subjects, SubjectProgress{
			ExamCode: s.ExamCode, SubjectSlug: s.SubjectSlug, SubjectName: s.SubjectName,
			Attempted: int(s.Attempted), Correct: int(s.Correct), Missed: int(s.Missed), LastPractisedAt: s.LastPractisedAt,
		})
	}

	weak, err := p.store.ListWeakTopics(ctx, db.ListWeakTopicsParams{
		ProfileID: prof.ID, TargetExamCode: prof.TargetExam,
		MinAttempted: weakTopicMinAttempted, BelowPercent: weakTopicBelowPercent, MaxRows: weakTopicsShown,
	})
	if err != nil {
		return out, fmt.Errorf("weak topics: %w", err)
	}
	out.WeakTopics = make([]WeakTopic, 0, len(weak))
	for _, t := range weak {
		out.WeakTopics = append(out.WeakTopics, WeakTopic{
			TopicID: t.TopicID, TopicName: t.TopicName, ExamCode: t.ExamCode, SubjectSlug: t.SubjectSlug, SubjectName: t.SubjectName,
			Attempted: int(t.Attempted), Correct: int(t.Correct),
		})
	}

	mocks, err := p.store.ListRecentMockScores(ctx, db.ListRecentMockScoresParams{ProfileID: prof.ID, MaxRows: recentMocksShown})
	if err != nil {
		return out, fmt.Errorf("recent mock exams: %w", err)
	}
	out.RecentMocks = make([]MockScore, 0, len(mocks))
	for _, m := range mocks {
		score, outOf := floatPtr(m.Score), floatPtr(m.MaxScore)
		if score == nil || outOf == nil || m.SubmittedAt == nil {
			continue
		}
		out.RecentMocks = append(out.RecentMocks, MockScore{
			ID: m.ID, Mode: m.Mode, ExamCode: m.ExamCode, SubjectNames: m.SubjectNames,
			Score: *score, MaxScore: *outOf, FinishedAt: *m.SubmittedAt,
		})
	}

	in := nextInputs{Subjects: out.Subjects, WeakTopics: out.WeakTopics}
	// An exam whose time has run out is closed by the next request to it or by the worker;
	// it is not something to go back to.
	open, err := p.store.GetOpenMockForProfile(ctx, &prof.ID)
	switch {
	case err == nil:
		if open.DeadlineAt != nil && open.DeadlineAt.After(p.now()) {
			in.OpenMock = &open.ID
		}
	case !store.NotFound(err):
		return out, fmt.Errorf("look up open mock: %w", err)
	}
	sets, err := p.store.ListPracticeSets(ctx, db.ListPracticeSetsParams{ProfileID: &prof.ID, Statuses: []string{"in_progress"}, MaxRows: 1})
	if err != nil {
		return out, fmt.Errorf("look up open practice set: %w", err)
	}
	if len(sets) > 0 {
		r := sets[0]
		in.OpenSet = &PracticeSetSummary{ID: r.ID, Status: r.Status, ExamCode: r.ExamCode, SubjectSlug: r.SubjectSlug, SubjectName: r.SubjectName,
			QuestionCount: int(r.QuestionCount), AnsweredCount: int(r.AnsweredCount), StartedAt: r.StartedAt}
	}
	chosen, err := p.store.ListChosenSubjects(ctx, prof.ID)
	if err != nil {
		return out, fmt.Errorf("chosen subjects: %w", err)
	}
	for _, c := range chosen {
		in.Chosen = append(in.Chosen, subjectChoice{ExamCode: c.ExamCode, SubjectSlug: c.SubjectSlug, SubjectName: c.SubjectName})
	}
	out.Next = chooseNext(in)
	return out, nil
}
