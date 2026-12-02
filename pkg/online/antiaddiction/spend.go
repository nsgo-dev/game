package antiaddiction

import (
	"errors"
	"math"
	"sync"
	"time"
)

// FenPerYuan is the number of integer minor currency units (fen) in one Chinese yuan (CNY).
const FenPerYuan int64 = 100

var (
	// ErrInvalidSpendAmount reports a non-positive spend amount.
	ErrInvalidSpendAmount = errors.New("antiaddiction: spend amount must be positive")
	// ErrPaymentNotAllowed reports a payment attempt by an unverified player or a minor under 8.
	ErrPaymentNotAllowed = errors.New("antiaddiction: payments are not allowed for unverified or under-8 players")
	// ErrSpendCapExceeded reports a payment that exceeds the minor's per-payment or calendar-month cap.
	ErrSpendCapExceeded = errors.New("antiaddiction: spending cap exceeded")
)

// SpendLimitFen returns the statutory per-payment and per-calendar-month spending caps in fen (1 CNY = 100 fen): 0 and 0 for unknown or under 8, 5000 and 20000 (50 and 200 CNY) for ages 8 to 15, and 10000 and 40000 (100 and 400 CNY) for ages 16 to 17. Adults return 0 and 0 because they have no cap; SpendAllowedFen distinguishes adults from capped bands.
func SpendLimitFen(age int) (perPaymentFen, perMonthFen int64) {
	switch Band(age) {
	case Age8To15:
		return 50 * FenPerYuan, 200 * FenPerYuan
	case Age16To17:
		return 100 * FenPerYuan, 400 * FenPerYuan
	default:
		return 0, 0
	}
}

// SpendAllowedFen reports whether a player of age may make a payment of amountFen when their payments in the current Beijing-time calendar month total monthTotalFen. Adults may pay any non-negative amount; unverified players (age < 0) and players under 8 may not pay; other minors must satisfy both the per-payment and per-month caps in SpendLimitFen. Negative values and totals that would overflow int64 are refused.
func SpendAllowedFen(age int, amountFen, monthTotalFen int64) bool {
	if amountFen < 0 || monthTotalFen < 0 {
		return false
	}
	if amountFen > math.MaxInt64-monthTotalFen {
		return false
	}
	switch Band(age) {
	case Adult:
		return true
	case Age8To15, Age16To17:
		p, m := SpendLimitFen(age)
		return amountFen <= p && monthTotalFen <= m-amountFen
	default:
		return false
	}
}

// MonthKey returns the Beijing-time (UTC+8) calendar month key ("YYYY-MM") for now, used to roll over monthly minor spending totals at midnight CST on the first of each month.
func MonthKey(now time.Time) string {
	return now.In(beijingZone).Format("2006-01")
}

// SpendTracker atomically enforces per-payment and per-month minor spending caps in memory without TOCTOU races across concurrent purchase requests.
type SpendTracker struct {
	mu     sync.Mutex
	totals map[string]map[string]int64 // accountID -> monthKey -> totalFen
}

// NewSpendTracker returns an empty SpendTracker.
func NewSpendTracker() *SpendTracker {
	return &SpendTracker{totals: make(map[string]map[string]int64)}
}

// CheckAndRecord atomically verifies that accountID (of verified age, or < 0 if unverified) may spend amountFen at now (Beijing calendar month) and records the amount on success. It returns the resulting monthly total in fen, or ErrInvalidSpendAmount, ErrPaymentNotAllowed, or ErrSpendCapExceeded without modifying the stored total.
func (t *SpendTracker) CheckAndRecord(accountID string, age int, amountFen int64, now time.Time) (int64, error) {
	if amountFen <= 0 {
		return 0, ErrInvalidSpendAmount
	}
	month := MonthKey(now)

	t.mu.Lock()
	defer t.mu.Unlock()

	var current int64
	if byMonth := t.totals[accountID]; byMonth != nil {
		current = byMonth[month]
	}

	band := Band(age)
	switch band {
	case Unknown, Under8:
		return current, ErrPaymentNotAllowed
	case Adult:
		if amountFen > math.MaxInt64-current {
			return current, ErrSpendCapExceeded
		}
	default:
		if !SpendAllowedFen(age, amountFen, current) {
			return current, ErrSpendCapExceeded
		}
	}

	byMonth := t.totals[accountID]
	if byMonth == nil {
		byMonth = make(map[string]int64)
		t.totals[accountID] = byMonth
	}
	next := current + amountFen
	byMonth[month] = next
	return next, nil
}

// Refund subtracts amountFen from accountID's recorded total for the Beijing calendar month of at (clamping at 0), for rolling back a reservation when a store payment fails or is cancelled.
func (t *SpendTracker) Refund(accountID string, amountFen int64, at time.Time) int64 {
	if amountFen <= 0 {
		return t.MonthTotal(accountID, at)
	}
	month := MonthKey(at)

	t.mu.Lock()
	defer t.mu.Unlock()

	byMonth := t.totals[accountID]
	if byMonth == nil {
		return 0
	}
	next := byMonth[month] - amountFen
	if next <= 0 {
		delete(byMonth, month)
		if len(byMonth) == 0 {
			delete(t.totals, accountID)
		}
		return 0
	}
	byMonth[month] = next
	return next
}

// MonthTotal returns the total fen recorded for accountID in the Beijing calendar month of now.
func (t *SpendTracker) MonthTotal(accountID string, now time.Time) int64 {
	month := MonthKey(now)
	t.mu.Lock()
	defer t.mu.Unlock()
	if byMonth := t.totals[accountID]; byMonth != nil {
		return byMonth[month]
	}
	return 0
}
