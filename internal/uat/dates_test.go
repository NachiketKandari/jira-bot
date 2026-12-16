package uat

import (
	"testing"
	"time"
)

func TestParseDate(t *testing.T) {
	got, ok := ParseDate("2026-12-17")
	if !ok {
		t.Fatal("expected valid date")
	}
	want := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) || got.Location() != time.UTC {
		t.Fatalf("got %v, want %v UTC", got, want)
	}
	for _, bad := range []string{"", "2026-12-17T00:00:00Z", "17/12/2026", "2026-2-3", "2026-02-30", "2026-13-01", "garbage"} {
		if _, ok := ParseDate(bad); ok {
			t.Errorf("expected %q to be invalid", bad)
		}
	}
}

func TestDateOnly(t *testing.T) {
	ist := time.FixedZone("IST", 19800)
	// 2026-12-17 01:00 IST is still 2026-12-16 in UTC.
	now := time.Date(2026, 12, 17, 1, 0, 0, 0, ist)
	got := DateOnly(now, ist)
	want := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("DateOnly = %v, want %v", got, want)
	}
	if got.Location() != time.UTC {
		t.Fatalf("expected UTC location, got %v", got.Location())
	}
}

func TestLookaheadWindow(t *testing.T) {
	// 2026-12-14 is Monday.
	monday := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		day       time.Time
		weekend   bool
		wantStart string
		wantEnd   string
	}{
		{"Mon weekend", monday, true, "2026-12-15", "2026-12-15"},
		{"Tue weekend", monday.AddDate(0, 0, 1), true, "2026-12-16", "2026-12-16"},
		{"Wed weekend", monday.AddDate(0, 0, 2), true, "2026-12-17", "2026-12-17"},
		{"Thu weekend", monday.AddDate(0, 0, 3), true, "2026-12-18", "2026-12-18"},
		{"Fri weekend", monday.AddDate(0, 0, 4), true, "2026-12-19", "2026-12-21"},
		{"Sat weekend", monday.AddDate(0, 0, 5), true, "2026-12-20", "2026-12-21"},
		{"Sun weekend", monday.AddDate(0, 0, 6), true, "2026-12-21", "2026-12-21"},
		{"Fri no weekend", monday.AddDate(0, 0, 4), false, "2026-12-19", "2026-12-19"},
		{"Sat no weekend", monday.AddDate(0, 0, 5), false, "2026-12-20", "2026-12-20"},
		{"year boundary", time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), true, "2027-01-01", "2027-01-01"},
		{"year boundary Fri", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), true, "2027-01-02", "2027-01-04"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start, end := LookaheadWindow(tc.day, tc.weekend)
			if start.Format(dateLayout) != tc.wantStart || end.Format(dateLayout) != tc.wantEnd {
				t.Fatalf("got %s..%s, want %s..%s", start.Format(dateLayout), end.Format(dateLayout), tc.wantStart, tc.wantEnd)
			}
			if start.Location() != time.UTC || end.Location() != time.UTC {
				t.Fatalf("expected UTC date-only results")
			}
		})
	}
}

func TestEffectiveDate(t *testing.T) {
	ist := time.FixedZone("IST", 19800)
	_ = ist
	// Valid amended wins over planned, even when earlier.
	date, source, ok := EffectiveDate("2026-12-20", "2026-12-10")
	if !ok || source != "amended" || date.Format(dateLayout) != "2026-12-10" {
		t.Fatalf("amended precedence failed: %v %q %v", date, source, ok)
	}
	// Invalid amended falls back to planned.
	date, source, ok = EffectiveDate("2026-12-20", "not-a-date")
	if !ok || source != "planned" || date.Format(dateLayout) != "2026-12-20" {
		t.Fatalf("fallback failed: %v %q %v", date, source, ok)
	}
	// Valid planned only.
	date, source, ok = EffectiveDate("2026-12-20", "")
	if !ok || source != "planned" || date.Format(dateLayout) != "2026-12-20" {
		t.Fatalf("planned failed: %v %q %v", date, source, ok)
	}
	// Neither valid.
	if _, source, ok := EffectiveDate("bad", "bad"); ok || source != "" {
		t.Fatalf("expected no effective date, got source %q ok %v", source, ok)
	}
}
