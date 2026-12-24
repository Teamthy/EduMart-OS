package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func day(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func days(ss ...string) []time.Time {
	out := make([]time.Time, len(ss))
	for i, s := range ss {
		out[i] = day(s)
	}
	return out
}

func TestStreaks(t *testing.T) {
	today := day("2026-12-24")
	for name, c := range map[string]struct {
		days             []time.Time
		current, longest int
	}{
		"no history":                         {nil, 0, 0},
		"only today":                         {days("2026-12-24"), 1, 1},
		"a run ending today":                 {days("2026-12-24", "2026-12-23", "2026-12-22"), 3, 3},
		"a run ending yesterday still lives": {days("2026-12-23", "2026-12-22"), 2, 2},
		"a run ending two days ago is over":  {days("2026-12-22", "2026-12-21", "2026-12-20"), 0, 3},
		"a gap starts the count again":       {days("2026-12-24", "2026-12-22", "2026-12-21", "2026-12-20", "2026-12-19"), 1, 4},
		"the longest run can be the current": {days("2026-12-24", "2026-12-23", "2026-12-20"), 2, 2},
		"runs cross month and year ends":     {days("2026-12-24", "2026-12-01", "2026-11-30", "2026-01-01", "2025-12-31", "2025-12-30"), 1, 3},
	} {
		current, longest := streaks(c.days, today)
		if current != c.current || longest != c.longest {
			t.Errorf("%s: got current %d longest %d, want %d and %d", name, current, longest, c.current, c.longest)
		}
	}
}

func TestActivityFillsEveryDay(t *testing.T) {
	today := day("2026-03-02")
	got := activity(map[time.Time]int{day("2026-03-02"): 7, day("2026-02-28"): 3, day("2026-01-01"): 99}, today, 5)
	want := []DayActivity{
		{day("2026-02-26"), 0}, {day("2026-02-27"), 0}, {day("2026-02-28"), 3}, {day("2026-03-01"), 0}, {day("2026-03-02"), 7},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d days, want %d", len(got), len(want))
	}
	for i := range want {
		if !got[i].Day.Equal(want[i].Day) || got[i].Answered != want[i].Answered {
			t.Errorf("day %d: got %v, want %v", i, got[i], want[i])
		}
	}
}

func TestChooseNext(t *testing.T) {
	mock, set, topic := uuid.New(), uuid.New(), uuid.New()
	open := &PracticeSetSummary{ID: set, ExamCode: "utme", SubjectSlug: "physics", SubjectName: "Physics", QuestionCount: 10, AnsweredCount: 4}
	subjects := []SubjectProgress{
		{ExamCode: "utme", SubjectSlug: "physics", SubjectName: "Physics", Missed: 5},
		{ExamCode: "utme", SubjectSlug: "chemistry", SubjectName: "Chemistry", Missed: 8},
		{ExamCode: "utme", SubjectSlug: "biology", SubjectName: "Biology", Missed: 4},
	}
	weak := []WeakTopic{{TopicID: topic, TopicName: "Waves", ExamCode: "utme", SubjectSlug: "physics", SubjectName: "Physics"}}

	if got := chooseNext(nextInputs{OpenMock: &mock, OpenSet: open, Subjects: subjects, WeakTopics: weak}); got.Kind != NextResumeMock || *got.MockID != mock {
		t.Errorf("a running exam comes first: %+v", got)
	}
	if got := chooseNext(nextInputs{OpenSet: open, Subjects: subjects, WeakTopics: weak}); got.Kind != NextResumePractice || *got.SetID != set || got.Count != 6 || got.SubjectName != "Physics" {
		t.Errorf("then an unfinished set, with what is left: %+v", got)
	}
	// A set with every question answered only needs closing; it is not what to do next.
	done := *open
	done.AnsweredCount = 10
	if got := chooseNext(nextInputs{OpenSet: &done, Subjects: subjects, WeakTopics: weak}); got.Kind != NextMissed || got.SubjectSlug != "chemistry" || got.Count != 8 {
		t.Errorf("then the subject with the most missed questions: %+v", got)
	}
	if got := chooseNext(nextInputs{Subjects: subjects[2:], WeakTopics: weak}); got.Kind != NextWeakTopic || *got.TopicID != topic || got.TopicName != "Waves" {
		t.Errorf("a few missed questions are not a set's worth, so the weakest topic: %+v", got)
	}
	if got := chooseNext(nextInputs{Subjects: subjects[2:]}); got.Kind != NextStart || got.SubjectSlug != "" {
		t.Errorf("otherwise, start: %+v", got)
	}

	// With subjects chosen at setup, start names one: the first never practised...
	chosen := []subjectChoice{{"utme", "english-language", "Use of English"}, {"utme", "physics", "Physics"}, {"utme", "chemistry", "Chemistry"}}
	now := time.Now()
	history := []SubjectProgress{
		{SubjectSlug: "english-language", LastPractisedAt: now.Add(-time.Hour)},
		{SubjectSlug: "chemistry", LastPractisedAt: now.Add(-48 * time.Hour)},
	}
	if got := chooseNext(nextInputs{Subjects: history, Chosen: chosen}); got.Kind != NextStart || got.SubjectSlug != "physics" || got.SubjectName != "Physics" || got.ExamCode != "utme" {
		t.Errorf("start with a subject never practised: %+v", got)
	}
	// ...and once all have been, the one left longest.
	history = append(history, SubjectProgress{SubjectSlug: "physics", LastPractisedAt: now.Add(-24 * time.Hour)})
	if got := chooseNext(nextInputs{Subjects: history, Chosen: chosen}); got.Kind != NextStart || got.SubjectSlug != "chemistry" {
		t.Errorf("start with the subject left longest: %+v", got)
	}
}
