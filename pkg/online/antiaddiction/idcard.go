package antiaddiction

import (
	"errors"
	"time"
)

// ErrInvalidResidentID reports a Chinese 18-digit Resident Identity Card number that fails length, area-code, birth-date, or ISO 7064 Mod 11-2 checksum validation. The error never echoes the supplied ID number.
var ErrInvalidResidentID = errors.New("antiaddiction: invalid resident identity number")

// BirthDate is a calendar birth date extracted from a validated resident ID.
type BirthDate struct {
	Year  int
	Month int
	Day   int
}

// ISO 7064 Mod 11-2 weights and check characters for 18-digit PRC Resident Identity Cards (GB 11643-1999).
var (
	idWeights = [17]int{7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2}
	idChecks  = [11]byte{'1', '0', 'X', '9', '8', '7', '6', '5', '4', '3', '2'}
)

// validProvinceCodes holds the GB/T 2260 two-digit province/municipality/region prefixes (mainland, HK, MO, TW).
var validProvinceCodes = map[int]bool{
	11: true, 12: true, 13: true, 14: true, 15: true,
	21: true, 22: true, 23: true,
	31: true, 32: true, 33: true, 34: true, 35: true, 36: true, 37: true,
	41: true, 42: true, 43: true, 44: true, 45: true, 46: true,
	50: true, 51: true, 52: true, 53: true, 54: true,
	61: true, 62: true, 63: true, 64: true, 65: true,
	71: true, 81: true, 82: true, 83: true,
}

// ParseResidentID validates an 18-digit PRC Resident Identity Card number (GB 11643-1999) and returns its birth date. It checks the 18-character format, province prefix, valid calendar birth date (including leap years), that the birth date is not in the future relative to now in Beijing time, and the ISO 7064 Mod 11-2 checksum (accepting lowercase 'x' or uppercase 'X'). It never puts id into any returned error.
func ParseResidentID(id string, now time.Time) (BirthDate, error) {
	if len(id) != 18 {
		return BirthDate{}, ErrInvalidResidentID
	}
	sum := 0
	for i := range 17 {
		c := id[i]
		if c < '0' || c > '9' {
			return BirthDate{}, ErrInvalidResidentID
		}
		sum += int(c-'0') * idWeights[i]
	}
	last := id[17]
	if last == 'x' {
		last = 'X'
	}
	if last != idChecks[sum%11] {
		return BirthDate{}, ErrInvalidResidentID
	}

	province := int(id[0]-'0')*10 + int(id[1]-'0')
	if !validProvinceCodes[province] {
		return BirthDate{}, ErrInvalidResidentID
	}

	year := parseDigits(id[6:10])
	month := parseDigits(id[10:12])
	day := parseDigits(id[12:14])
	if year < 1900 || month < 1 || month > 12 || day < 1 || day > 31 {
		return BirthDate{}, ErrInvalidResidentID
	}
	birth := time.Date(year, time.Month(month), day, 0, 0, 0, 0, beijingZone)
	if birth.Year() != year || int(birth.Month()) != month || birth.Day() != day {
		return BirthDate{}, ErrInvalidResidentID
	}
	if !now.IsZero() {
		n := now.In(beijingZone)
		today := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, beijingZone)
		if birth.After(today) {
			return BirthDate{}, ErrInvalidResidentID
		}
	}
	return BirthDate{Year: year, Month: month, Day: day}, nil
}

func parseDigits(s string) int {
	n := 0
	for i := range len(s) {
		n = n*10 + int(s[i]-'0')
	}
	return n
}

// AgeAt computes a player's completed age in years at now in Beijing time (UTC+8) from an exact birth date. Invalid or future birth dates return -1 (Unknown). For February 29 birthdays in non-leap years, the player reaches the next year on March 1.
func AgeAt(birthYear, birthMonth, birthDay int, now time.Time) int {
	if birthYear < 1900 || birthMonth < 1 || birthMonth > 12 || birthDay < 1 || birthDay > 31 {
		return -1
	}
	birth := time.Date(birthYear, time.Month(birthMonth), birthDay, 0, 0, 0, 0, beijingZone)
	if birth.Year() != birthYear || int(birth.Month()) != birthMonth || birth.Day() != birthDay {
		return -1
	}
	n := now.In(beijingZone)
	today := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, beijingZone)
	if birth.After(today) {
		return -1
	}
	age := n.Year() - birthYear
	if int(n.Month()) < birthMonth || (int(n.Month()) == birthMonth && n.Day() < birthDay) {
		age--
	}
	return age
}

// AgeFromYearMonth computes a conservative compliance age in years at now in Beijing time (UTC+8) when only the birth year and month are stored (avoiding storing the exact birthday). A player is treated as having reached the next year only after their birth month has completely passed (current month > birthMonth), so a minor whose birthday falls later in the current month is never prematurely granted adult access or a higher spending tier. Invalid or future year/month values return -1 (Unknown).
func AgeFromYearMonth(birthYear, birthMonth int, now time.Time) int {
	if birthYear < 1900 || birthMonth < 1 || birthMonth > 12 {
		return -1
	}
	n := now.In(beijingZone)
	if birthYear > n.Year() || (birthYear == n.Year() && birthMonth > int(n.Month())) {
		return -1
	}
	age := n.Year() - birthYear
	if int(n.Month()) <= birthMonth {
		age--
	}
	if age < 0 {
		return 0
	}
	return age
}
