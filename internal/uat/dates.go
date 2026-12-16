package uat

import (
	"strings"
	"time"
)

const dateLayout = "2006-01-02"

// ParseDate parses a strict YYYY-MM-DD date-only value into midnight UTC.
// Other formats and impossible calendar dates are rejected.
func ParseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if len(s) != len(dateLayout) {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation(dateLayout, s, time.UTC)
	if err != nil {
		return time.Time{}, false
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), true
}

// DateOnly returns the calendar date of t in loc as midnight UTC. A nil loc
// defaults to time.Local. All returned values are UTC date-only timestamps so
// calendar-day comparisons and subtraction are not affected by DST.
func DateOnly(t time.Time, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.Local
	}
	local := t.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}

// normalizeDateOnly takes the Y/M/D already present on t and normalizes it to
// midnight UTC without applying another timezone conversion.
func normalizeDateOnly(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// LookaheadWindow returns the inclusive lookahead window starting tomorrow.
// Both returned dates are midnight UTC date-only values. today is treated as a
// date-only value (its Y/M/D fields are used directly). With
// weekendLookahead enabled, a Friday run spans Saturday..Monday, a Saturday
// run spans Sunday..Monday, and a Sunday run covers Monday; otherwise every
// run covers just tomorrow.
func LookaheadWindow(today time.Time, weekendLookahead bool) (start, end time.Time) {
	d := normalizeDateOnly(today)
	start = d.AddDate(0, 0, 1)
	if !weekendLookahead {
		return start, start
	}
	switch d.Weekday() {
	case time.Friday:
		return start, d.AddDate(0, 0, 3)
	case time.Saturday:
		return start, d.AddDate(0, 0, 2)
	case time.Sunday:
		return start, d.AddDate(0, 0, 1)
	default:
		return start, start
	}
}

// EffectiveDate resolves the UAT date: a valid amended date wins, otherwise a
// valid planned date is used. source is "amended", "planned" or "".
func EffectiveDate(planned, amended string) (date time.Time, source string, ok bool) {
	if d, valid := ParseDate(amended); valid {
		return d, "amended", true
	}
	if d, valid := ParseDate(planned); valid {
		return d, "planned", true
	}
	return time.Time{}, "", false
}
