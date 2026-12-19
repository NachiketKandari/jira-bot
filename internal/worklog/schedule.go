package worklog

import (
	"fmt"
	"strings"
)

const (
	// MinutesPerDay is the number of minutes in one day.
	MinutesPerDay     = 24 * 60
	defaultDayStart   = 9 * 60
	defaultLunchStart = 13*60 + 30
	defaultLunchEnd   = 14*60 + 30
)

// Span is one stretch of work: Minutes starting at Start (minutes after
// midnight).
type Span struct {
	Start   int
	Minutes int
}

// End returns the minute after the span ends.
func (s Span) End() int { return s.Start + s.Minutes }

// Scheduler places work sequentially across a working day, optionally
// skipping a lunch break.
type Scheduler struct {
	DayStart   int
	LunchStart int
	LunchEnd   int
	DayEnd     int
}

// DefaultScheduler returns the standard 09:00 start, 13:30-14:30 lunch and
// 24:00 day end used by the extracted tool.
func DefaultScheduler() Scheduler {
	return Scheduler{
		DayStart:   defaultDayStart,
		LunchStart: defaultLunchStart,
		LunchEnd:   defaultLunchEnd,
		DayEnd:     MinutesPerDay,
	}
}

// Validate checks that the schedule's boundaries are ordered and within a day.
func (s Scheduler) Validate() error {
	if s.DayStart < 0 || s.DayStart >= MinutesPerDay {
		return fmt.Errorf("worklog: day start %d is outside the day", s.DayStart)
	}
	if s.DayEnd <= s.DayStart || s.DayEnd > MinutesPerDay {
		return fmt.Errorf("worklog: day end %d must be after day start and within 24 hours", s.DayEnd)
	}
	if s.LunchStart < s.DayStart || s.LunchStart > s.DayEnd {
		return fmt.Errorf("worklog: lunch start %d is outside the working day", s.LunchStart)
	}
	if s.LunchEnd < s.LunchStart || s.LunchEnd > s.DayEnd {
		return fmt.Errorf("worklog: lunch end %d is outside the working day", s.LunchEnd)
	}
	return nil
}

// Spans places minutes of work after used minutes on the same day. Work that
// crosses lunch is split into two spans around the break. A schedule that
// would run past DayEnd is rejected instead of wrapping to the next day.
func (s Scheduler) Spans(used, minutes int) ([]Span, error) {
	if err := s.Validate(); err != nil {
		return nil, err
	}
	if used < 0 {
		return nil, fmt.Errorf("worklog: used minutes cannot be negative")
	}
	if minutes <= 0 {
		return nil, fmt.Errorf("worklog: duration must be positive")
	}
	if minutes >= MaxDurationMinutes {
		return nil, fmt.Errorf("worklog: duration must be less than 24 hours")
	}
	start := s.DayStart + used
	if start >= s.LunchStart {
		start += s.LunchEnd - s.LunchStart
	}
	if start < s.DayStart || start >= s.DayEnd {
		return nil, fmt.Errorf("worklog: no room left in the working day")
	}
	if s.LunchEnd > s.LunchStart && start < s.LunchStart && start+minutes > s.LunchStart {
		before := s.LunchStart - start
		after := minutes - before
		if s.LunchEnd+after > s.DayEnd {
			return nil, fmt.Errorf("worklog: %d minutes would run past day end %s", minutes, ClockLabel(s.DayEnd))
		}
		return []Span{
			{Start: start, Minutes: before},
			{Start: s.LunchEnd, Minutes: after},
		}, nil
	}
	if start+minutes > s.DayEnd {
		return nil, fmt.Errorf("worklog: %d minutes would run past day end %s", minutes, ClockLabel(s.DayEnd))
	}
	return []Span{{Start: start, Minutes: minutes}}, nil
}

// WorkSpans places e after the entries already logged on its date.
func (s Scheduler) WorkSpans(e Entry, done []LoggedLine) ([]Span, error) {
	if e.Minutes <= 0 {
		return nil, fmt.Errorf("worklog: entry has no duration")
	}
	return s.Spans(UsedMinutes(e.Date, done), e.Minutes)
}

// FormatTimes formats spans as 1:00 PM-1:30 PM, 2:30 PM-4:00 PM.
func FormatTimes(spans []Span) string {
	parts := make([]string, len(spans))
	for i, span := range spans {
		parts[i] = ClockLabel(span.Start) + "-" + ClockLabel(span.End())
	}
	return strings.Join(parts, ", ")
}

// ClockLabel formats minutes after midnight as a 12-hour clock time such as
// 2:45 PM. Values outside the day wrap modulo 24 hours.
func ClockLabel(minute int) string {
	minute %= MinutesPerDay
	if minute < 0 {
		minute += MinutesPerDay
	}
	h := minute / 60
	ap := "AM"
	if h >= 12 {
		ap = "PM"
	}
	h %= 12
	if h == 0 {
		h = 12
	}
	return fmt.Sprintf("%d:%02d %s", h, minute%60, ap)
}
