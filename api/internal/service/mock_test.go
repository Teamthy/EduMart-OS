package service

import "testing"

func TestScaledDuration(t *testing.T) {
	for _, c := range []struct {
		name                   string
		full, drawn, fullCount int
		want                   int
	}{
		{"a full paper keeps its time", 7200, 180, 180, 7200},
		{"more than asked for never adds time", 7200, 200, 180, 7200},
		{"40 of 180 questions of two hours", 7200, 40, 180, 1620},
		{"10 of 50 questions of ninety minutes", 5400, 10, 50, 1080},
		{"never under a minute", 600, 1, 100, 60},
		{"a format with no questions keeps its time", 600, 0, 0, 600},
	} {
		if got := scaledDuration(c.full, c.drawn, c.fullCount); got != c.want {
			t.Errorf("%s: got %d s, want %d s", c.name, got, c.want)
		}
	}
}

func TestSubjectMax(t *testing.T) {
	for _, c := range []struct {
		name    string
		scoring examScoring
		drawn   int
		want    float64
	}{
		{"a fixed maximum per subject", examScoring{PerSubjectMax: 100}, 10, 100},
		{"marks per question", examScoring{MarksPerQuestion: 2}, 10, 20},
		{"one mark each when the format says nothing", examScoring{}, 10, 10},
	} {
		if got := subjectMax(c.scoring, c.drawn); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
