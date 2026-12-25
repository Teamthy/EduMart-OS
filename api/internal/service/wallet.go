package service

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/teamthy/edumart/api/internal/store"
	"github.com/teamthy/edumart/api/internal/store/db"
)

// lagos is Nigeria's clock: one hour ahead of UTC all year, with no daylight saving. A fixed
// zone is used so the service does not depend on a time zone database being installed. The
// SQL that picks today's daily_usage row uses 'Africa/Lagos', which is the same offset.
var lagos = time.FixedZone("WAT", 3600)

// nextLagosMidnight is when the calendar day that contains now ends in Nigeria, which is when
// the free daily questions start again.
func nextLagosMidnight(now time.Time) time.Time {
	l := now.In(lagos)
	return time.Date(l.Year(), l.Month(), l.Day()+1, 0, 0, 0, 0, lagos).UTC()
}

// Kinds of wallet entry.
const (
	EntryTopup      = "topup"
	EntrySpend      = "spend"
	EntryRefund     = "refund"
	EntryAdjustment = "adjustment"
)

// Pricing is every number the points model runs on. It is read from the pricing table each
// time it is needed; none of it is a constant in this code.
type Pricing struct {
	PointsPerNaira         int
	TopupMinNaira          int
	TopupMaxNaira          int
	TopupPresetsNaira      []int
	FreeQuestionsPerDay    int
	FreeMockExams          int
	PointsPerExtraQuestion int
	PointsPerSittingMock   int
	PointsPerSubjectMock   int
}

func loadPricing(ctx context.Context, q db.Querier) (Pricing, error) {
	r, err := q.GetPricing(ctx)
	if store.NotFound(err) {
		return Pricing{}, errors.New("the pricing table has no row: migration 6 inserts it and nothing may delete it")
	}
	if err != nil {
		return Pricing{}, fmt.Errorf("get pricing: %w", err)
	}
	p := Pricing{
		PointsPerNaira: int(r.PointsPerNaira), TopupMinNaira: int(r.TopupMinNaira), TopupMaxNaira: int(r.TopupMaxNaira),
		TopupPresetsNaira:   make([]int, 0, len(r.TopupPresetsNaira)),
		FreeQuestionsPerDay: int(r.FreeQuestionsPerDay), FreeMockExams: int(r.FreeMockExams),
		PointsPerExtraQuestion: int(r.PointsPerExtraQuestion), PointsPerSittingMock: int(r.PointsPerSittingMock),
		PointsPerSubjectMock: int(r.PointsPerSubjectMock),
	}
	for _, n := range r.TopupPresetsNaira {
		// A preset outside the allowed range would be a button that cannot work.
		if int(n) >= p.TopupMinNaira && int(n) <= p.TopupMaxNaira {
			p.TopupPresetsNaira = append(p.TopupPresetsNaira, int(n))
		}
	}
	return p, nil
}

// mockCost is the price of a mock exam of the given mode, in points.
func (p Pricing) mockCost(mode string) int64 {
	if mode == MockSitting {
		return int64(p.PointsPerSittingMock)
	}
	return int64(p.PointsPerSubjectMock)
}

// questionQuote is what serving a practice set of a given size would mean for one student.
type questionQuote struct {
	// Serve is how many questions to serve; Cost is what that costs in points.
	Serve int
	Cost  int64
	// Refuse is true when nothing can be served without spending points and the request did
	// not say to spend them. FullCost is then the price of the whole request.
	Refuse   bool
	FullCost int64
}

// quoteQuestions works out a practice set against the day's free questions.
//
// The free questions are used first. Past them each question costs pricePerQuestion points,
// but points are spent only when the request says so (usePoints). Without that, the student
// is served what is left of the free questions, or refused if none are.
func quoteQuestions(freePerDay, servedToday, requested, pricePerQuestion int, usePoints bool) questionQuote {
	if requested <= 0 {
		return questionQuote{Refuse: true}
	}
	freeLeft := max(0, freePerDay-servedToday)
	extra := max(0, requested-freeLeft)
	switch {
	case extra == 0 || pricePerQuestion == 0:
		return questionQuote{Serve: requested}
	case usePoints:
		return questionQuote{Serve: requested, Cost: int64(extra) * int64(pricePerQuestion)}
	case freeLeft == 0:
		return questionQuote{Refuse: true, FullCost: int64(requested) * int64(pricePerQuestion)}
	}
	return questionQuote{Serve: freeLeft}
}

// isStaff reports whether a profile holds a staff role. Staff are exempt from the free
// allowance and from charges: they have to be able to try the product they manage.
func isStaff(ctx context.Context, q db.Querier, profileID uuid.UUID) (bool, error) {
	roles, err := q.ListRoles(ctx, profileID)
	if err != nil {
		return false, fmt.Errorf("list roles: %w", err)
	}
	return len(roles) > 0, nil
}

func pointsError(code Code, message string, cost, balance int64) *Error {
	return &Error{Code: code, Message: message, CostPoints: &cost, BalancePoints: &balance}
}

func errInsufficientPoints(cost, balance int64) *Error {
	return pointsError(CodeInsufficientPoints,
		"You do not have enough points for this. It costs "+strconv.FormatInt(cost, 10)+" and you have "+strconv.FormatInt(balance, 10)+". Nothing was charged.", cost, balance)
}

// errNegativeBalance is moveWallet refusing to take a balance below zero.
var errNegativeBalance = errors.New("the wallet does not hold that many points")

// walletMove is one change to a wallet.
type walletMove struct {
	ProfileID uuid.UUID
	Delta     int64
	Kind      string
	PaymentID *uuid.UUID
	AttemptID *uuid.UUID
	ActorID   *uuid.UUID
	Note      string
	// RequestID, where set, lets a repeat of the same request be recognised.
	RequestID *uuid.UUID
}

// moveWallet is the only code that changes a balance. It must run inside a transaction. It
// locks the wallet row, refuses a change that would take the balance below zero, and writes
// the ledger entry and the new balance together, so the ledger always adds up to the balance.
func moveWallet(ctx context.Context, q db.Querier, m walletMove) (balance int64, err error) {
	if m.Delta == 0 {
		return 0, errors.New("a wallet entry must change the balance")
	}
	before, err := q.LockWallet(ctx, m.ProfileID)
	if err != nil {
		return 0, fmt.Errorf("lock wallet: %w", err)
	}
	after := before + m.Delta
	if after < 0 {
		return before, errNegativeBalance
	}
	if _, err := q.InsertWalletEntry(ctx, db.InsertWalletEntryParams{
		ProfileID: m.ProfileID, Delta: m.Delta, BalanceAfter: after, Kind: m.Kind,
		PaymentID: m.PaymentID, AttemptID: m.AttemptID, ActorID: m.ActorID, Note: m.Note, ClientRequestID: m.RequestID,
	}); err != nil {
		return before, fmt.Errorf("write wallet entry: %w", err)
	}
	if err := q.SetWalletBalance(ctx, db.SetWalletBalanceParams{ProfileID: m.ProfileID, Balance: after}); err != nil {
		return before, fmt.Errorf("set wallet balance: %w", err)
	}
	return after, nil
}

// holdPoints locks the wallet and checks that cost is no more than the student agreed to
// (maxPoints, where they named a limit) and that the wallet can pay it. The charge itself is made with
// spendPoints once the thing being paid for exists; the lock is held in between.
func holdPoints(ctx context.Context, q db.Querier, profileID uuid.UUID, cost int64, maxPoints *int64) error {
	balance, err := q.LockWallet(ctx, profileID)
	if err != nil {
		return fmt.Errorf("lock wallet: %w", err)
	}
	if maxPoints != nil && cost > *maxPoints {
		return pointsError(CodePointsRequired, "This now costs more than you agreed to. Nothing was charged; confirm the new price to go on.", cost, balance)
	}
	if balance < cost {
		return errInsufficientPoints(cost, balance)
	}
	return nil
}

// spendPoints charges a practice set or mock exam that has just been created in this
// transaction. If the transaction fails for any reason the charge goes with it.
func spendPoints(ctx context.Context, q db.Querier, profileID, attemptID uuid.UUID, cost int64) error {
	if cost <= 0 {
		return nil
	}
	balance, err := moveWallet(ctx, q, walletMove{ProfileID: profileID, Delta: -cost, Kind: EntrySpend, AttemptID: &attemptID})
	if errors.Is(err, errNegativeBalance) {
		return errInsufficientPoints(cost, balance)
	}
	return err
}

// reserveQuestions is called inside the transaction that creates a practice set. It locks the
// student's count for today, so sets started at the same moment are counted one after the
// other, and returns how many questions to serve and what to charge for them. When there is a
// charge the wallet is locked and known to cover it.
func reserveQuestions(ctx context.Context, q db.Querier, profileID uuid.UUID, requested int, usePoints bool, maxPoints *int64) (serve int, cost int64, err error) {
	staff, err := isStaff(ctx, q, profileID)
	if err != nil {
		return 0, 0, err
	}
	if staff {
		return requested, 0, nil
	}
	pricing, err := loadPricing(ctx, q)
	if err != nil {
		return 0, 0, err
	}
	usage, err := q.LockDailyUsage(ctx, profileID)
	if err != nil {
		return 0, 0, fmt.Errorf("lock daily usage: %w", err)
	}
	quote := quoteQuestions(pricing.FreeQuestionsPerDay, int(usage.QuestionsServed), requested, pricing.PointsPerExtraQuestion, usePoints)
	if quote.Refuse {
		balance, err := q.GetWalletBalance(ctx, profileID)
		if err != nil {
			return 0, 0, fmt.Errorf("get wallet balance: %w", err)
		}
		resets := nextLagosMidnight(usage.ServerTime)
		e := pointsError(CodeDailyLimit, "You have used today's free questions. More arrive at midnight, or use your points to keep practising now.", quote.FullCost, balance)
		e.ResetsAt = &resets
		return 0, 0, e
	}
	if quote.Cost > 0 {
		if err := holdPoints(ctx, q, profileID, quote.Cost, maxPoints); err != nil {
			return 0, 0, err
		}
	}
	return quote.Serve, quote.Cost, nil
}

// mockQuote is what starting a mock exam would mean for one student right now.
type mockQuote struct {
	// Cost is zero for staff, for a free mock, and where mock exams cost nothing.
	Cost          int64
	FreeMocksLeft int
	Staff         bool
}

func quoteMock(ctx context.Context, q db.Querier, profileID uuid.UUID, mode string) (mockQuote, error) {
	staff, err := isStaff(ctx, q, profileID)
	if err != nil {
		return mockQuote{}, err
	}
	pricing, err := loadPricing(ctx, q)
	if err != nil {
		return mockQuote{}, err
	}
	started, err := q.CountMockAttempts(ctx, profileID)
	if err != nil {
		return mockQuote{}, fmt.Errorf("count mock exams: %w", err)
	}
	out := mockQuote{FreeMocksLeft: max(0, pricing.FreeMockExams-int(started)), Staff: staff}
	if !staff && out.FreeMocksLeft == 0 {
		out.Cost = pricing.mockCost(mode)
	}
	return out, nil
}

// reserveMock is called inside the transaction that starts a mock exam. It locks the profile,
// so two starts at once cannot both take the free mock, and returns what to charge. When
// there is a charge the wallet is locked and known to cover it.
func reserveMock(ctx context.Context, q db.Querier, profileID uuid.UUID, mode string, usePoints bool, maxPoints *int64) (int64, error) {
	if _, err := q.LockProfile(ctx, profileID); err != nil {
		return 0, fmt.Errorf("lock profile: %w", err)
	}
	quote, err := quoteMock(ctx, q, profileID, mode)
	if err != nil || quote.Cost == 0 {
		return 0, err
	}
	if !usePoints {
		balance, err := q.GetWalletBalance(ctx, profileID)
		if err != nil {
			return 0, fmt.Errorf("get wallet balance: %w", err)
		}
		return 0, pointsError(CodePointsRequired, "You have used your free mock exam. Another one costs points; confirm to use them.", quote.Cost, balance)
	}
	if err := holdPoints(ctx, q, profileID, quote.Cost, maxPoints); err != nil {
		return 0, err
	}
	return quote.Cost, nil
}

// Wallet is a student's points and what is left of what they get free.
type Wallet struct {
	Balance int64
	// FreeQuestionsLeftToday and FreeMocksLeft count what can still be had without points.
	FreeQuestionsPerDay    int
	QuestionsServedToday   int
	FreeQuestionsLeftToday int
	FreeMocksLeft          int
	// Staff is true when a staff role means nothing is counted or charged.
	Staff bool
	// ResetsAt is the next midnight in Nigeria, when the free questions start again.
	ResetsAt time.Time
}

func loadWallet(ctx context.Context, q db.Querier, profileID uuid.UUID) (Wallet, error) {
	pricing, err := loadPricing(ctx, q)
	if err != nil {
		return Wallet{}, err
	}
	usage, err := q.GetDailyUsage(ctx, profileID)
	if err != nil {
		return Wallet{}, fmt.Errorf("get daily usage: %w", err)
	}
	balance, err := q.GetWalletBalance(ctx, profileID)
	if err != nil {
		return Wallet{}, fmt.Errorf("get wallet balance: %w", err)
	}
	quote, err := quoteMock(ctx, q, profileID, MockSubject)
	if err != nil {
		return Wallet{}, err
	}
	served := int(usage.QuestionsServed)
	return Wallet{
		Balance: balance, FreeQuestionsPerDay: pricing.FreeQuestionsPerDay, QuestionsServedToday: served,
		FreeQuestionsLeftToday: max(0, pricing.FreeQuestionsPerDay-served), FreeMocksLeft: quote.FreeMocksLeft,
		Staff: quote.Staff, ResetsAt: nextLagosMidnight(usage.ServerTime),
	}, nil
}

// WalletEntry is one line of a wallet's ledger.
type WalletEntry struct {
	ID           int64
	Delta        int64
	BalanceAfter int64
	Kind         string
	PaymentID    *uuid.UUID
	AttemptID    *uuid.UUID
	// ActorID and Note are set on an admin's adjustment. They are shown to admins only.
	ActorID   *uuid.UUID
	Note      string
	CreatedAt time.Time
}

// listEntries returns one page of a wallet's ledger, newest first.
func listEntries(ctx context.Context, q db.Querier, profileID uuid.UUID, limit int, cursor string) ([]WalletEntry, string, error) {
	limit = pageLimit(limit, 20, 50)
	arg := db.ListWalletEntriesParams{ProfileID: profileID, MaxRows: int32(limit + 1)} //nolint:gosec // limit is at most 50
	if cursor != "" {
		id, err := strconv.ParseInt(cursor, 10, 64)
		if err != nil || id < 1 {
			return nil, "", errBadCursor
		}
		arg.BeforeID = &id
	}
	rows, err := q.ListWalletEntries(ctx, arg)
	if err != nil {
		return nil, "", fmt.Errorf("list wallet entries: %w", err)
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		next = strconv.FormatInt(rows[len(rows)-1].ID, 10)
	}
	out := make([]WalletEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, WalletEntry{ID: r.ID, Delta: r.Delta, BalanceAfter: r.BalanceAfter, Kind: r.Kind,
			PaymentID: r.PaymentID, AttemptID: r.AttemptID, ActorID: r.ActorID, Note: r.Note, CreatedAt: r.CreatedAt})
	}
	return out, next, nil
}
