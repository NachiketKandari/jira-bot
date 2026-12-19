package worklog

import (
	"strings"
	"testing"
)

func TestDefaultSchedulerSpansAndLunch(t *testing.T) {
	s := DefaultScheduler()
	cases := []struct {
		name    string
		used    int
		minutes int
		want    []Span
	}{
		{name: "morning", used: 0, minutes: 60, want: []Span{{Start: 540, Minutes: 60}}},
		{name: "cross lunch split", used: 0, minutes: 300, want: []Span{{Start: 540, Minutes: 270}, {Start: 870, Minutes: 30}}},
		{name: "start at lunch shifts", used: 270, minutes: 30, want: []Span{{Start: 870, Minutes: 30}}},
		{name: "after lunch start", used: 300, minutes: 60, want: []Span{{Start: 900, Minutes: 60}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := s.Spans(tc.used, tc.minutes)
			if err != nil {
				t.Fatalf("Spans: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("spans = %+v, want %+v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("span %d = %+v, want %+v", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestSchedulerRejectsOverflowAndBadInput(t *testing.T) {
	s := DefaultScheduler()
	cases := []struct {
		name    string
		used    int
		minutes int
	}{
		{name: "negative used", used: -1, minutes: 30},
		{name: "zero duration", used: 0, minutes: 0},
		{name: "too large", used: 0, minutes: MaxDurationMinutes},
		{name: "past midnight", used: 480, minutes: 480},
		{name: "day end passed", used: 900, minutes: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if spans, err := s.Spans(tc.used, tc.minutes); err == nil {
				t.Fatalf("Spans(%d, %d) = %+v, want error", tc.used, tc.minutes, spans)
			}
		})
	}

	bad := []Scheduler{
		{DayStart: -1, LunchStart: 0, LunchEnd: 0, DayEnd: 1440},
		{DayStart: 540, LunchStart: 800, LunchEnd: 870, DayEnd: 540},
		{DayStart: 540, LunchStart: 400, LunchEnd: 870, DayEnd: 1440},
		{DayStart: 540, LunchStart: 810, LunchEnd: 800, DayEnd: 1440},
		{DayStart: 540, LunchStart: 810, LunchEnd: 1500, DayEnd: 1440},
	}
	for i, sched := range bad {
		if err := sched.Validate(); err == nil {
			t.Errorf("scheduler %d Validate() = nil, want error", i)
		}
	}
}

func TestSchedulerWorkSpansAndFormatting(t *testing.T) {
	e, err := ParseLine("2026-12-14 MRW-1 3h DEV review")
	if err != nil {
		t.Fatal(err)
	}
	done := []LoggedLine{
		{Date: "2026-12-14", Issue: "MRW-2", Time: "3h", Rest: "TEST"},
		{Date: "2026-12-14", Issue: "MRW-3", Time: "bad", Rest: "TEST"},
	}
	spans, err := DefaultScheduler().WorkSpans(e, done)
	if err != nil {
		t.Fatalf("WorkSpans: %v", err)
	}
	if len(spans) != 2 || spans[0] != (Span{Start: 12 * 60, Minutes: 90}) || spans[1] != (Span{Start: 14*60 + 30, Minutes: 90}) {
		t.Fatalf("spans = %+v", spans)
	}
	if got := FormatTimes(spans); got != "12:00 PM-1:30 PM, 2:30 PM-4:00 PM" {
		t.Errorf("FormatTimes = %q", got)
	}
	if got := ClockLabel(0); got != "12:00 AM" {
		t.Errorf("ClockLabel(0) = %q", got)
	}
	if got := ClockLabel(12*60 + 45); got != "12:45 PM" {
		t.Errorf("ClockLabel noon = %q", got)
	}
	if got := ClockLabel(1440); got != "12:00 AM" {
		t.Errorf("ClockLabel(1440) = %q", got)
	}
	if got := ClockLabel(-60); got != "11:00 PM" {
		t.Errorf("ClockLabel(-60) = %q", got)
	}
	noDuration := Entry{Date: "2026-12-14"}
	if _, err := DefaultScheduler().WorkSpans(noDuration, nil); err == nil {
		t.Error("expected error for zero-duration entry")
	}
}

func TestSpansWithoutLunch(t *testing.T) {
	s := Scheduler{DayStart: 540, LunchStart: 600, LunchEnd: 600, DayEnd: 720}
	spans, err := s.Spans(0, 120)
	if err != nil {
		t.Fatalf("Spans: %v", err)
	}
	if len(spans) != 1 || spans[0] != (Span{Start: 540, Minutes: 120}) {
		t.Fatalf("spans = %+v", spans)
	}
	err = s.Validate()
	if err != nil {
		t.Fatalf("zero-length lunch should validate: %v", err)
	}
	overflow := Scheduler{DayStart: 540, LunchStart: 810, LunchEnd: 870, DayEnd: 900}
	if _, err := overflow.Spans(0, 500); err == nil || !strings.Contains(err.Error(), "past day end") {
		t.Fatalf("error = %v, want past day end", err)
	}
}
