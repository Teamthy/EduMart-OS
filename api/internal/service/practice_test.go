package service

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/store/db"
)

func testSnapshot() (snapshot, []uuid.UUID) {
	topicA, topicB := uuid.New(), uuid.New()
	snap := snapshot{Version: 1, ExamCode: "utme", SubjectSlug: "maths", SubjectName: "Mathematics"}
	var correct []uuid.UUID
	for i, topic := range []uuid.UUID{topicA, topicA, topicB} {
		right, wrong := uuid.New(), uuid.New()
		snap.Questions = append(snap.Questions, snapQuestion{
			ID: uuid.New(), TopicID: topic, TopicName: []string{"Algebra", "Algebra", "Geometry"}[i], Stem: "stem",
			Options:         []PracticeOption{{ID: right, Label: "A", Body: "a"}, {ID: wrong, Label: "B", Body: "b"}},
			CorrectOptionID: right, Explanation: "SECRET-EXPLANATION",
		})
		correct = append(correct, right)
	}
	return snap, correct
}

func TestViewRevealsOnlyAnsweredQuestions(t *testing.T) {
	snap, correct := testSnapshot()
	now := time.Now()
	wrong := snap.Questions[1].Options[1].ID
	yes, no := true, false

	cases := []struct {
		name                      string
		answers                   []db.ListAttemptAnswersRow
		wantAnswered, wantCorrect int
		wantRevealed              []bool
	}{
		{"nothing answered", nil, 0, 0, []bool{false, false, false}},
		{"rows exist but are unanswered", []db.ListAttemptAnswersRow{{QuestionID: snap.Questions[0].ID}}, 0, 0, []bool{false, false, false}},
		{"one right", []db.ListAttemptAnswersRow{{QuestionID: snap.Questions[0].ID, SelectedOptionID: &correct[0], IsCorrect: &yes, AnsweredAt: &now}}, 1, 1, []bool{true, false, false}},
		{"one right, one wrong", []db.ListAttemptAnswersRow{
			{QuestionID: snap.Questions[0].ID, SelectedOptionID: &correct[0], IsCorrect: &yes, AnsweredAt: &now},
			{QuestionID: snap.Questions[1].ID, SelectedOptionID: &wrong, IsCorrect: &no, AnsweredAt: &now},
		}, 2, 1, []bool{true, true, false}},
		// The stored flag is not trusted: correctness is recomputed from the snapshot.
		{"stored flag disagrees with the key", []db.ListAttemptAnswersRow{{QuestionID: snap.Questions[1].ID, SelectedOptionID: &wrong, IsCorrect: &yes, AnsweredAt: &now}}, 1, 0, []bool{false, true, false}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			set := view(attemptRow{ID: uuid.New(), Status: "in_progress"}, snap, tc.answers, nil)
			if set.AnsweredCount != tc.wantAnswered || set.CorrectCount != tc.wantCorrect || set.QuestionCount != 3 {
				t.Fatalf("answered=%d correct=%d", set.AnsweredCount, set.CorrectCount)
			}
			for i, q := range set.Questions {
				if (q.Result != nil) != tc.wantRevealed[i] {
					t.Fatalf("question %d revealed=%v, want %v", i, q.Result != nil, tc.wantRevealed[i])
				}
			}
			raw, err := json.Marshal(set)
			if err != nil {
				t.Fatal(err)
			}
			revealed := 0
			for _, r := range tc.wantRevealed {
				if r {
					revealed++
				}
			}
			if got := strings.Count(string(raw), "SECRET-EXPLANATION"); got != revealed {
				t.Fatalf("%d explanations left the service for %d answered questions", got, revealed)
			}
			if len(set.Topics) != 2 || set.Topics[0].Total != 2 || set.Topics[1].Total != 1 {
				t.Fatalf("topic totals: %+v", set.Topics)
			}
		})
	}
}

func TestCursorRoundTrip(t *testing.T) {
	at, id := time.Date(2026, 12, 22, 9, 30, 0, 123456000, time.UTC), uuid.New()
	gotAt, gotID, err := decodeCursor(encodeCursor(at, id))
	if err != nil || !gotAt.Equal(at) || gotID != id {
		t.Fatalf("round trip: %v %v %v", gotAt, gotID, err)
	}
	for _, bad := range []string{"", "!!!", "bm90LWEtY3Vyc29y", "MjAyNnxub3QtYS11dWlk"} {
		if _, _, err := decodeCursor(bad); err == nil {
			t.Fatalf("cursor %q was accepted", bad)
		}
	}
}

func TestOwner(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	student, guest := owner{profileID: &a}, owner{guestID: &a}
	if !student.owns(&a, nil) || student.owns(&b, nil) || student.owns(nil, &a) || student.owns(nil, nil) {
		t.Fatal("student ownership is wrong")
	}
	// A guest id equal to a profile id must not cross over.
	if !guest.owns(nil, &a) || guest.owns(&a, nil) || guest.owns(nil, &b) {
		t.Fatal("guest ownership is wrong")
	}
	if (owner{}).owns(nil, nil) {
		t.Fatal("an empty owner owns nothing")
	}
}
