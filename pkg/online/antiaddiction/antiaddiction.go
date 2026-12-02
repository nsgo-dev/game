// Package antiaddiction is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package antiaddiction contains server-side age-window, resident ID validation, guest trial, holiday calendar, and spending rules for mainland China publishing compliance. It has no NSGo dependency and uses a fixed UTC+8 zone for Beijing time so it needs no embedded time/tzdata on mobile or minimal servers. The NPPA real-name authentication and behavior reporting HTTP client lives in package antiaddiction/nppa.
package antiaddiction

import "time"

// beijingZone is China Standard Time (UTC+8). Mainland China does not observe daylight saving time, so a fixed +08:00 zone matches Asia/Shanghai without pulling time/tzdata into client or mobile binaries.
var beijingZone = time.FixedZone("CST", 8*3600)

// BeijingLocation returns the fixed UTC+8 time.Location used for mainland China anti-addiction windows and monthly spending boundaries.
func BeijingLocation() *time.Location { return beijingZone }

// AgeBand is the statutory age group of a verified player, which decides the play window and the spending caps.
type AgeBand int

// The age bands, from Unknown (a negative, unverified age) to Adult (18 and over).
const (
	Unknown AgeBand = iota
	Under8
	Age8To15
	Age16To17
	Adult
)

// String returns a stable lowercase name for the age band ("unknown", "under8", "8_to_15", "16_to_17", "adult").
func (b AgeBand) String() string {
	switch b {
	case Under8:
		return "under8"
	case Age8To15:
		return "8_to_15"
	case Age16To17:
		return "16_to_17"
	case Adult:
		return "adult"
	default:
		return "unknown"
	}
}

// Band returns the age band of a verified age; a negative age is Unknown.
func Band(age int) AgeBand {
	switch {
	case age < 0:
		return Unknown
	case age < 8:
		return Under8
	case age < 16:
		return Age8To15
	case age < 18:
		return Age16To17
	default:
		return Adult
	}
}

// Window reports whether a player of age may play at now: always for an adult, and for a minor only from 20:00 to 21:00 Beijing time (UTC+8) on Friday, Saturday, Sunday and the statutory holidays the caller supplies as "2006-01-02" dates in holidays. The returned until is the next boundary at which the answer may change: the end of the window while it is open, the start of today's window before it opens on an allowed day, and the next midnight otherwise; it is zero for an adult. A negative age is refused.
func Window(age int, now time.Time, holidays map[string]bool) (bool, time.Time) {
	if age >= 18 {
		return true, time.Time{}
	}
	if age < 0 {
		return false, time.Time{}
	}
	n := now.In(beijingZone)
	day := n.Weekday()
	allowed := holidays[n.Format("2006-01-02")] || day == time.Friday || day == time.Saturday || day == time.Sunday
	return evalDayWindow(n, allowed)
}

func evalDayWindow(n time.Time, allowedDay bool) (bool, time.Time) {
	start := time.Date(n.Year(), n.Month(), n.Day(), 20, 0, 0, 0, beijingZone)
	end := start.Add(time.Hour)
	switch {
	case !allowedDay || !n.Before(end):
		return false, nextDay(start)
	case n.Before(start):
		return false, start
	default:
		return true, end
	}
}

func nextDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
}

// SpendLimit returns the per-payment and per-calendar-month caps in yuan for a minor's age: 0 and 0 under 8, 50 and 200 from 8 to 15, 100 and 400 from 16 to 17. It returns 0 and 0 for an adult, who has no cap, and for a negative age; SpendAllowed tells the cases apart.
func SpendLimit(age int) (perPayment, perMonth int) {
	switch Band(age) {
	case Age8To15:
		return 50, 200
	case Age16To17:
		return 100, 400
	default:
		return 0, 0
	}
}

// SpendAllowed reports whether a player of age may pay amount yuan when the payments of the calendar month so far total monthTotal yuan. An adult may pay any amount, a player under 8 or of negative age none, and other minors at most SpendLimit per payment and per month. A negative amount or monthTotal is refused.
func SpendAllowed(age, amount, monthTotal int) bool {
	if amount < 0 || monthTotal < 0 {
		return false
	}
	if Band(age) == Adult {
		return true
	}
	p, m := SpendLimit(age)
	return amount <= p && monthTotal <= m-amount
}
