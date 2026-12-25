package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNextLagosMidnight(t *testing.T) {
	utc := func(s string) time.Time {
		at, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return at
	}
	tests := []struct {
		name, now, want string
	}{
		{"midday in Lagos", "2026-12-25T11:00:00Z", "2026-12-25T23:00:00Z"},
		{"one second before midnight in Lagos", "2026-12-25T22:59:59Z", "2026-12-25T23:00:00Z"},
		{"exactly midnight in Lagos starts a new day", "2026-12-25T23:00:00Z", "2026-12-26T23:00:00Z"},
		{"late evening UTC is already tomorrow in Lagos", "2026-12-25T23:30:00Z", "2026-12-26T23:00:00Z"},
		{"the last day of the year", "2026-12-31T23:30:00Z", "2027-01-01T23:00:00Z"},
		{"the end of February in a leap year", "2028-02-28T23:30:00Z", "2028-02-29T23:00:00Z"},
		{"a clock given in another zone", "2026-06-01T02:00:00+05:00", "2026-05-31T23:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := nextLagosMidnight(utc(tt.now))
			if !got.Equal(utc(tt.want)) {
				t.Fatalf("nextLagosMidnight(%s) = %s, want %s", tt.now, got.Format(time.RFC3339), tt.want)
			}
			if !got.After(utc(tt.now)) || got.Sub(utc(tt.now)) > 24*time.Hour {
				t.Fatalf("the reset must be within the next 24 hours: %s after %s", got, tt.now)
			}
		})
	}
}

func TestQuoteQuestions(t *testing.T) {
	tests := []struct {
		name                           string
		free, served, requested, price int
		usePoints                      bool
		want                           questionQuote
	}{
		{"all inside the free questions", 20, 0, 10, 1, false, questionQuote{Serve: 10}},
		{"exactly the last free questions", 20, 10, 10, 1, false, questionQuote{Serve: 10}},
		{"free questions never cost, whatever the flag", 20, 0, 20, 1, true, questionQuote{Serve: 20}},
		{"past the free ones without the flag: cut to what is free", 20, 16, 10, 1, false, questionQuote{Serve: 4}},
		{"past the free ones with the flag: 4 free, 6 paid", 20, 16, 10, 1, true, questionQuote{Serve: 10, Cost: 6}},
		{"none free, no flag: refused with the price of it all", 20, 20, 10, 1, false, questionQuote{Refuse: true, FullCost: 10}},
		{"none free, flag: all paid", 20, 20, 10, 1, true, questionQuote{Serve: 10, Cost: 10}},
		{"the 21st question", 20, 20, 1, 1, true, questionQuote{Serve: 1, Cost: 1}},
		{"the free number was lowered below what is served", 20, 35, 5, 1, true, questionQuote{Serve: 5, Cost: 5}},
		{"a price other than one", 20, 18, 5, 3, true, questionQuote{Serve: 5, Cost: 9}},
		{"extra questions priced at nothing are simply served", 20, 20, 10, 0, false, questionQuote{Serve: 10}},
		{"no free questions at all", 0, 0, 3, 2, true, questionQuote{Serve: 3, Cost: 6}},
		{"a nonsense request", 20, 0, -3, 1, true, questionQuote{Refuse: true}},
		{"nothing asked for", 20, 0, 0, 1, true, questionQuote{Refuse: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := quoteQuestions(tt.free, tt.served, tt.requested, tt.price, tt.usePoints); got != tt.want {
				t.Fatalf("quoteQuestions = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestMockCost(t *testing.T) {
	p := Pricing{PointsPerSittingMock: 50, PointsPerSubjectMock: 20}
	if got := p.mockCost(MockSitting); got != 50 {
		t.Fatalf("a sitting costs %d, want 50", got)
	}
	if got := p.mockCost(MockSubject); got != 20 {
		t.Fatalf("a subject mock costs %d, want 20", got)
	}
}

func TestSnapshotTrimmed(t *testing.T) {
	p1, p2 := uuid.New(), uuid.New()
	snap := snapshot{
		Passages: []Passage{{ID: p1}, {ID: p2}},
		Questions: []snapQuestion{
			{ID: uuid.New(), PassageID: &p1}, {ID: uuid.New(), PassageID: &p1}, {ID: uuid.New()}, {ID: uuid.New(), PassageID: &p2},
		},
	}
	if same := snap.trimmed(4); same.ShortenedByLimit || len(same.Questions) != 4 || len(same.Passages) != 2 {
		t.Fatalf("a set that fits is left alone: %+v", same)
	}
	cut := snap.trimmed(3)
	if !cut.ShortenedByLimit || len(cut.Questions) != 3 || len(cut.Passages) != 1 || cut.Passages[0].ID != p1 {
		t.Fatalf("trimmed to 3: shortened=%v questions=%d passages=%d", cut.ShortenedByLimit, len(cut.Questions), len(cut.Passages))
	}
	if len(snap.Questions) != 4 || len(snap.Passages) != 2 || snap.ShortenedByLimit {
		t.Fatal("trimming changed the original")
	}
}

func TestNewPaymentReference(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		ref, err := NewPaymentReference()
		if err != nil {
			t.Fatal(err)
		}
		if len(ref) != len(ReferencePrefix)+24 || ref[:len(ReferencePrefix)] != ReferencePrefix {
			t.Fatalf("reference %q is not the prefix and 24 characters", ref)
		}
		for _, c := range ref[len(ReferencePrefix):] {
			if (c < 'a' || c > 'z') && (c < '2' || c > '7') {
				t.Fatalf("reference %q has a character outside lower-case base32", ref)
			}
		}
		if seen[ref] {
			t.Fatalf("reference %q came up twice", ref)
		}
		seen[ref] = true
	}
}

func TestClipTextIsAlwaysStorable(t *testing.T) {
	for _, c := range []struct {
		in   string
		n    int
		want string
	}{
		{"Declined", 200, "Declined"},
		{"₦₦", 4, "₦"},
		{"a\x00b", 10, "ab"},
		{"\xff!", 10, "!"},
	} {
		if got := clipText(c.in, c.n); got != c.want {
			t.Errorf("clipText(%q, %d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}
