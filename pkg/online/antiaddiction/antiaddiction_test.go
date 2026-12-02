package antiaddiction

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// makeValidResidentID builds a syntactically valid 18-digit PRC Resident ID with a valid ISO 7064 Mod 11-2 check digit for testing.
func makeValidResidentID(area6, birth8, seq3 string) string {
	body := area6 + birth8 + seq3
	sum := 0
	for i := range 17 {
		sum += int(body[i]-'0') * idWeights[i]
	}
	return body + string(idChecks[sum%11])
}

func TestWindowBoundaries(t *testing.T) {
	loc := BeijingLocation()
	fri := time.Date(2026, 11, 27, 20, 0, 0, 0, loc)
	if ok, until := Window(15, fri, nil); !ok || until.Hour() != 21 {
		t.Fatalf("start=%v until=%v", ok, until)
	}
	if ok, until := Window(15, fri.Add(time.Hour), nil); ok || !until.Equal(time.Date(2026, 11, 28, 0, 0, 0, 0, loc)) {
		t.Fatalf("after the window: ok=%v until=%v", ok, until)
	}
	if ok, until := Window(15, fri.Add(-time.Minute), nil); ok || !until.Equal(fri) {
		t.Fatalf("before the window: ok=%v until=%v, want the window's start", ok, until)
	}
	if ok, _ := Window(17, time.Date(2026, 11, 26, 20, 30, 0, 0, loc), map[string]bool{"2026-11-26": true}); !ok {
		t.Fatal("holiday denied")
	}
	mon := time.Date(2026, 11, 30, 20, 30, 0, 0, loc)
	if ok, _ := Window(15, mon, map[string]bool{"2026-11-30": false}); ok {
		t.Fatal("weekday accepted")
	}
	if ok, until := Window(18, mon, nil); !ok || !until.IsZero() {
		t.Fatalf("adult: ok=%v until=%v", ok, until)
	}
	if ok, _ := Window(-1, fri.Add(30*time.Minute), nil); ok {
		t.Fatal("unknown age accepted")
	}
}

func TestCalendarWindowsAndOverrides(t *testing.T) {
	loc := BeijingLocation()
	cal, err := ParseCalendar([]byte("version: 1\nholidays:\n  - \"2026-10-01\"\nworkdays:\n  - \"2026-10-10\"\n"))
	if err != nil {
		t.Fatalf("ParseCalendar: %v", err)
	}

	// 2026-10-01 is Thursday (statutory holiday -> allowed 20:00-21:00 CST).
	// 2026-10-02 is Friday (allowed 20:00-21:00 CST).
	// 2026-10-03 is Saturday (allowed).
	// 2026-10-04 is Sunday (allowed).
	// 2026-10-05 is Monday (denied).
	// 2026-10-10 is Saturday in workdays override (denied).
	cases := []struct {
		name      string
		age       int
		now       time.Time
		wantOK    bool
		wantUntil time.Time
	}{
		{
			name:      "friday 19:59:59 denied until 20:00:00",
			age:       15,
			now:       time.Date(2026, 10, 2, 19, 59, 59, 0, loc),
			wantOK:    false,
			wantUntil: time.Date(2026, 10, 2, 20, 0, 0, 0, loc),
		},
		{
			name:      "friday 20:00:00 allowed until 21:00:00",
			age:       15,
			now:       time.Date(2026, 10, 2, 20, 0, 0, 0, loc),
			wantOK:    true,
			wantUntil: time.Date(2026, 10, 2, 21, 0, 0, 0, loc),
		},
		{
			name:      "friday 20:59:59 allowed until 21:00:00",
			age:       15,
			now:       time.Date(2026, 10, 2, 20, 59, 59, 0, loc),
			wantOK:    true,
			wantUntil: time.Date(2026, 10, 2, 21, 0, 0, 0, loc),
		},
		{
			name:      "friday 21:00:00 denied until next midnight",
			age:       15,
			now:       time.Date(2026, 10, 2, 21, 0, 0, 0, loc),
			wantOK:    false,
			wantUntil: time.Date(2026, 10, 3, 0, 0, 0, 0, loc),
		},
		{
			name:      "saturday allowed via UTC input",
			age:       12,
			now:       time.Date(2026, 10, 3, 12, 30, 0, 0, time.UTC), // 20:30 CST
			wantOK:    true,
			wantUntil: time.Date(2026, 10, 3, 21, 0, 0, 0, loc),
		},
		{
			name:      "sunday allowed",
			age:       17,
			now:       time.Date(2026, 10, 4, 20, 0, 0, 0, loc),
			wantOK:    true,
			wantUntil: time.Date(2026, 10, 4, 21, 0, 0, 0, loc),
		},
		{
			name:      "thursday statutory holiday allowed",
			age:       10,
			now:       time.Date(2026, 10, 1, 20, 15, 0, 0, loc),
			wantOK:    true,
			wantUntil: time.Date(2026, 10, 1, 21, 0, 0, 0, loc),
		},
		{
			name:      "monday denied",
			age:       10,
			now:       time.Date(2026, 10, 5, 20, 30, 0, 0, loc),
			wantOK:    false,
			wantUntil: time.Date(2026, 10, 6, 0, 0, 0, 0, loc),
		},
		{
			name:      "saturday workday override denied",
			age:       14,
			now:       time.Date(2026, 10, 10, 20, 30, 0, 0, loc),
			wantOK:    false,
			wantUntil: time.Date(2026, 10, 11, 0, 0, 0, 0, loc),
		},
		{
			name:      "adult always allowed even on workday override",
			age:       18,
			now:       time.Date(2026, 10, 10, 20, 30, 0, 0, loc),
			wantOK:    true,
			wantUntil: time.Time{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok, until := cal.Allowed(tc.age, tc.now)
			if ok != tc.wantOK || !until.Equal(tc.wantUntil) {
				t.Fatalf("Allowed(%d, %s) = (%v, %s), want (%v, %s)", tc.age, tc.now, ok, until, tc.wantOK, tc.wantUntil)
			}
		})
	}

	// GraceRemaining countdown before 21:00 CST.
	rem, warn := cal.GraceRemaining(15, time.Date(2026, 10, 2, 20, 56, 0, 0, loc), 5*time.Minute)
	if !warn || rem != 4*time.Minute {
		t.Fatalf("GraceRemaining(20:56) = (%v, %v), want (4m, true)", rem, warn)
	}
	rem, warn = cal.GraceRemaining(15, time.Date(2026, 10, 2, 20, 30, 0, 0, loc), 5*time.Minute)
	if warn || rem != 30*time.Minute {
		t.Fatalf("GraceRemaining(20:30) = (%v, %v), want (30m, false)", rem, warn)
	}
	rem, warn = cal.GraceRemaining(18, time.Date(2026, 10, 2, 20, 56, 0, 0, loc), 5*time.Minute)
	if warn || rem != 0 {
		t.Fatalf("adult GraceRemaining = (%v, %v), want (0, false)", rem, warn)
	}

	// Nil calendar falls back to default Fri-Sun rule.
	var nilCal *Calendar
	if ok, _ := nilCal.Allowed(15, time.Date(2026, 10, 2, 20, 30, 0, 0, loc)); !ok {
		t.Fatal("nil calendar denied Friday 20:30")
	}
}

func TestLoadCalendarFromRoot(t *testing.T) {
	dir := t.TempDir()
	content := "version: 1\nholidays:\n  - \"2026-10-01\"\n"
	if err := os.WriteFile(filepath.Join(dir, "calendar.yaml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()

	cal, err := LoadCalendarFromRoot(root, "calendar.yaml")
	if err != nil {
		t.Fatalf("LoadCalendarFromRoot: %v", err)
	}
	if !cal.IsAllowedDay(time.Date(2026, 10, 1, 12, 0, 0, 0, BeijingLocation())) {
		t.Fatal("loaded calendar missing 2026-10-01 holiday")
	}
	if _, err := LoadCalendarFromRoot(root, "../calendar.yaml"); err == nil {
		t.Fatal("expected traversal path to be rejected")
	}
	if _, err := LoadCalendarFromRoot(nil, "calendar.yaml"); err == nil {
		t.Fatal("expected nil root to be rejected")
	}
}

func TestParseCalendarValidationEdgeCases(t *testing.T) {
	for _, tc := range []struct {
		name string
		yaml string
	}{
		{"empty", "   \n"},
		{"duplicate key", "version: 1\nversion: 1\n"},
		{"trailing doc", "version: 1\n---\nversion: 1\n"},
		{"short date", "version: 1\nholidays:\n  - \"2026-1-1\"\n"},
		{"duplicate workday", "version: 1\nworkdays:\n  - \"2026-10-10\"\n  - \"2026-10-10\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseCalendar([]byte(tc.yaml)); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestParseResidentIDAndAges(t *testing.T) {
	loc := BeijingLocation()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, loc)

	adultID := makeValidResidentID("110105", "19900315", "001")
	bd, err := ParseResidentID(adultID, now)
	if err != nil {
		t.Fatalf("ParseResidentID(adult): %v", err)
	}
	if bd != (BirthDate{Year: 1990, Month: 3, Day: 15}) {
		t.Fatalf("BirthDate = %+v, want 1990-03-15", bd)
	}

	// Lowercase 'x' check digit accepted when checksum is X.
	var xID string
	for seq := 0; seq < 100; seq++ {
		cand := makeValidResidentID("310101", "20080229", fmt.Sprintf("%03d", seq))
		if cand[17] == 'X' {
			xID = cand[:17] + "x"
			break
		}
	}
	if xID == "" {
		t.Fatal("failed to construct an X-checksum ID")
	}
	bd, err = ParseResidentID(xID, now)
	if err != nil || bd != (BirthDate{Year: 2008, Month: 2, Day: 29}) {
		t.Fatalf("leap-year lowercase x ID: bd=%+v err=%v", bd, err)
	}

	// Invalid IDs must fail without echoing the raw ID in the error.
	badChecksum := adultID[:17] + string((adultID[17]-'0'+1)%10+'0')
	if adultID[17] == 'X' {
		badChecksum = adultID[:17] + "0"
	}
	badIDs := []struct {
		name string
		id   string
	}{
		{"too short", "11010519900315001"},
		{"too long", adultID + "0"},
		{"non-digit body", "1101051990031500A" + string(adultID[17])},
		{"bad checksum", badChecksum},
		{"invalid province 00", makeValidResidentID("000101", "19900101", "001")},
		{"invalid province 99", makeValidResidentID("990101", "19900101", "001")},
		{"non-leap feb 29", makeValidResidentID("110101", "20250229", "001")},
		{"month 13", makeValidResidentID("110101", "20001301", "001")},
		{"april 31", makeValidResidentID("110101", "20000431", "001")},
		{"future birth date", makeValidResidentID("110101", "20261202", "001")},
		{"year before 1900", makeValidResidentID("110101", "18991231", "001")},
	}
	for _, tc := range badIDs {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseResidentID(tc.id, now)
			if !errors.Is(err, ErrInvalidResidentID) {
				t.Fatalf("ParseResidentID(%s) err = %v, want ErrInvalidResidentID", tc.name, err)
			}
			if strings.Contains(err.Error(), tc.id) {
				t.Fatalf("error message leaked raw ID: %q", err.Error())
			}
		})
	}

	// Exact age boundaries: 7/8, 15/16, 17/18 + leap-year Feb 29.
	ageCases := []struct {
		name     string
		y, m, d  int
		at       time.Time
		wantAge  int
		wantBand AgeBand
	}{
		{"day before 8th birthday", 2018, 12, 2, now, 7, Under8},
		{"on 8th birthday", 2018, 12, 1, now, 8, Age8To15},
		{"day before 16th birthday", 2010, 12, 2, now, 15, Age8To15},
		{"on 16th birthday", 2010, 12, 1, now, 16, Age16To17},
		{"day before 18th birthday", 2008, 12, 2, now, 17, Age16To17},
		{"on 18th birthday", 2008, 12, 1, now, 18, Adult},
		{"leap-year feb 29 on non-leap feb 28 is still 17", 2008, 2, 29, time.Date(2026, 2, 28, 23, 59, 0, 0, loc), 17, Age16To17},
		{"leap-year feb 29 on non-leap mar 1 is 18", 2008, 2, 29, time.Date(2026, 3, 1, 0, 0, 0, 0, loc), 18, Adult},
		{"leap-year feb 29 on leap feb 29 is 16", 2008, 2, 29, time.Date(2024, 2, 29, 0, 0, 0, 0, loc), 16, Age16To17},
	}
	for _, tc := range ageCases {
		t.Run(tc.name, func(t *testing.T) {
			got := AgeAt(tc.y, tc.m, tc.d, tc.at)
			if got != tc.wantAge || Band(got) != tc.wantBand {
				t.Fatalf("AgeAt = %d (%s), want %d (%s)", got, Band(got), tc.wantAge, tc.wantBand)
			}
		})
	}

	// Conservative AgeFromYearMonth: only turns 18 after birth month finishes.
	if got := AgeFromYearMonth(2008, 12, time.Date(2026, 12, 31, 23, 59, 0, 0, loc)); got != 17 {
		t.Fatalf("AgeFromYearMonth during birth month = %d, want 17", got)
	}
	if got := AgeFromYearMonth(2008, 12, time.Date(2027, 1, 1, 0, 0, 0, 0, loc)); got != 18 {
		t.Fatalf("AgeFromYearMonth after birth month = %d, want 18", got)
	}
	if got := AgeFromYearMonth(2027, 1, now); got != -1 {
		t.Fatalf("future AgeFromYearMonth = %d, want -1", got)
	}
}

func TestGuestPolicy(t *testing.T) {
	p := DefaultGuestPolicy()
	start := time.Date(2026, 12, 1, 10, 0, 0, 0, BeijingLocation())

	if ok, rem := p.Allowed(time.Time{}, start, 0); !ok || rem != time.Hour {
		t.Fatalf("fresh guest = (%v, %v), want (true, 1h)", ok, rem)
	}
	if ok, rem := p.Allowed(start, start.Add(20*time.Minute), 20*time.Minute); !ok || rem != 40*time.Minute {
		t.Fatalf("mid-trial = (%v, %v), want (true, 40m)", ok, rem)
	}
	if ok, rem := p.Allowed(start, start.Add(time.Hour), time.Hour); ok || rem != 0 {
		t.Fatalf("expired trial = (%v, %v), want (false, 0)", ok, rem)
	}
	if ok, rem := p.Allowed(start, start.Add(15*24*time.Hour), time.Hour); !ok || rem != time.Hour {
		t.Fatalf("after 15-day cooldown = (%v, %v), want (true, 1h)", ok, rem)
	}

	if ok, until := p.TrialActive(start, start.Add(59*time.Minute)); !ok || !until.Equal(start.Add(time.Hour)) {
		t.Fatalf("TrialActive before expiry = (%v, %v)", ok, until)
	}
	if ok, _ := p.TrialActive(start, start.Add(time.Hour)); ok {
		t.Fatal("TrialActive at exact expiry should be false")
	}
	if ok, _ := (GuestPolicy{}).Allowed(time.Time{}, start, 0); ok {
		t.Fatal("zero Duration should disable guest play")
	}
}

func TestSpendCaps(t *testing.T) {
	if SpendAllowed(7, 1, 0) || !SpendAllowed(10, 50, 150) || SpendAllowed(10, 51, 0) || !SpendAllowed(17, 100, 300) || SpendAllowed(17, 1, 400) {
		t.Fatal("spend caps")
	}
	if SpendAllowed(10, 1, 200) || SpendAllowed(-1, 1, 0) || SpendAllowed(10, -1, 0) || SpendAllowed(30, 1, -1) || !SpendAllowed(30, 1000, 5000) {
		t.Fatal("monthly total, unknown age, negative amounts or adult")
	}
	if p, m := SpendLimit(7); p != 0 || m != 0 {
		t.Fatalf("under 8: %d %d", p, m)
	}
}

func TestSpendFenAndMonthlyRollover(t *testing.T) {
	if p, m := SpendLimitFen(12); p != 5000 || m != 20000 {
		t.Fatalf("8-15 limits = (%d, %d), want (5000, 20000)", p, m)
	}
	if p, m := SpendLimitFen(16); p != 10000 || m != 40000 {
		t.Fatalf("16-17 limits = (%d, %d), want (10000, 40000)", p, m)
	}
	if SpendAllowedFen(-1, 100, 0) || SpendAllowedFen(7, 100, 0) || SpendAllowedFen(12, 5001, 0) || SpendAllowedFen(12, 100, math.MaxInt64) {
		t.Fatal("expected SpendAllowedFen refusal")
	}
	if !SpendAllowedFen(12, 5000, 15000) || !SpendAllowedFen(16, 10000, 30000) || !SpendAllowedFen(18, 1000000, 5000000) {
		t.Fatal("expected SpendAllowedFen acceptance")
	}

	// Beijing midnight rollover: 2026-03-31 15:59:59 UTC == 2026-03-31 23:59:59 CST -> "2026-03".
	// 2026-03-31 16:00:00 UTC == 2026-04-01 00:00:00 CST -> "2026-04".
	marchEnd := time.Date(2026, 3, 31, 15, 59, 59, 0, time.UTC)
	aprilStart := time.Date(2026, 3, 31, 16, 0, 0, 0, time.UTC)
	if MonthKey(marchEnd) != "2026-03" || MonthKey(aprilStart) != "2026-04" {
		t.Fatalf("MonthKey = %q / %q", MonthKey(marchEnd), MonthKey(aprilStart))
	}

	tracker := NewSpendTracker()
	for range 4 {
		if _, err := tracker.CheckAndRecord("p1", 12, 5000, marchEnd); err != nil {
			t.Fatalf("March payment failed: %v", err)
		}
	}
	if _, err := tracker.CheckAndRecord("p1", 12, 100, marchEnd); !errors.Is(err, ErrSpendCapExceeded) {
		t.Fatalf("5th March payment = %v, want ErrSpendCapExceeded", err)
	}
	// Rollover into April CST allows a fresh 20000 fen monthly budget.
	if total, err := tracker.CheckAndRecord("p1", 12, 5000, aprilStart); err != nil || total != 5000 {
		t.Fatalf("April rollover payment = (%d, %v), want (5000, nil)", total, err)
	}
	// Refund rolls back recorded spend.
	if rem := tracker.Refund("p1", 2000, aprilStart); rem != 3000 {
		t.Fatalf("Refund = %d, want 3000", rem)
	}
	// Under 8 and unverified are refused with ErrPaymentNotAllowed.
	if _, err := tracker.CheckAndRecord("kid", 7, 100, aprilStart); !errors.Is(err, ErrPaymentNotAllowed) {
		t.Fatalf("under-8 payment = %v, want ErrPaymentNotAllowed", err)
	}
	if _, err := tracker.CheckAndRecord("guest", -1, 100, aprilStart); !errors.Is(err, ErrPaymentNotAllowed) {
		t.Fatalf("unverified payment = %v, want ErrPaymentNotAllowed", err)
	}
}

func TestSpendTrackerConcurrentNoDoubleSpend(t *testing.T) {
	tracker := NewSpendTracker()
	now := time.Date(2026, 12, 1, 20, 15, 0, 0, BeijingLocation())
	// Age 12 has 20000 fen monthly cap. Launch 16 goroutines each attempting 5000 fen:
	// at most 4 may succeed (total == 20000 fen), zero TOCTOU double-spend.
	const goroutines = 16
	var succeeded atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range goroutines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if _, err := tracker.CheckAndRecord("minor-1", 12, 5000, now); err == nil {
				succeeded.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if got := succeeded.Load(); got != 4 {
		t.Fatalf("concurrent successes = %d, want 4", got)
	}
	if total := tracker.MonthTotal("minor-1", now); total != 20000 {
		t.Fatalf("MonthTotal = %d, want 20000", total)
	}
}
