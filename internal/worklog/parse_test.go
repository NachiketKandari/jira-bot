package worklog

import (
	"strings"
	"testing"
)

func TestParseMinutes(t *testing.T) {
	valid := map[string]int{
		"3h":    180,
		"2.5h":  150,
		"10.5h": 630,
		"0.5h":  30,
		"45m":   45,
		"90m":   90,
		"1h30m": 90,
		"1H":    60,
		"30M":   30,
		"0h30m": 30,
	}
	for input, want := range valid {
		got, err := ParseMinutes(input)
		if err != nil {
			t.Errorf("ParseMinutes(%q) error: %v", input, err)
			continue
		}
		if got != want {
			t.Errorf("ParseMinutes(%q) = %d, want %d", input, got, want)
		}
	}

	invalid := []string{
		"", "0m", "0h", "0h0m", "0.0h", "24h", "25h", "1440m",
		"1h60m", "1h90m", "2.3h", "1.25h", "1h 30m", "-1h", "abc",
		"999999999999999999999h",
	}
	for _, input := range invalid {
		if got, err := ParseMinutes(input); err == nil {
			t.Errorf("ParseMinutes(%q) = %d, want error", input, got)
		}
	}
}

func TestParseLine(t *testing.T) {
	e, err := ParseLine("2026-12-14 MRW-123 1h30m dev Code review\tand release  ")
	if err != nil {
		t.Fatalf("ParseLine: %v", err)
	}
	if e.Date != "2026-12-14" || e.Issue != "MRW-123" || e.Time != "1h30m" ||
		e.Abbr != "DEV" || e.Type != "Development" || e.Comment != "Code review\tand release" ||
		e.Minutes != 90 {
		t.Fatalf("entry = %+v", e)
	}
	if e.Key() != "DEV Code review\tand release" {
		t.Errorf("Key() = %q", e.Key())
	}
	noComment, err := ParseLine("2026-12-14 mrw-1 45m test")
	if err != nil {
		t.Fatalf("ParseLine no comment: %v", err)
	}
	if noComment.Issue != "MRW-1" || noComment.Abbr != "TEST" || noComment.Comment != "" {
		t.Errorf("noComment = %+v", noComment)
	}
	if noComment.Key() != "TEST" {
		t.Errorf("empty comment Key() = %q", noComment.Key())
	}
}

func TestParseLineErrors(t *testing.T) {
	cases := []string{
		"",
		"2026-12-14 MRW-1 1h",
		"2026-13-40 MRW-1 1h DEV x",
		"14/12/2026 MRW-1 1h DEV x",
		"2026-12-14 BAD 1h DEV x",
		"2026-12-14 123-1 1h DEV x",
		"2026-12-14 MRW-1 nope DEV x",
		"2026-12-14 MRW-1 1h OPS x",
	}
	for _, raw := range cases {
		if e, err := ParseLine(raw); err == nil {
			t.Errorf("ParseLine(%q) = %+v, want error", raw, e)
		}
	}
}

func TestParseWithTypesAndProblems(t *testing.T) {
	input := "\xef\xbb\xbf# comment\n\n2026-12-14 MRW-1 1h DEV okay\r\nbad line\n\t2026-12-15 MRW-2 30m ARCH design\n"
	entries, problems, err := ParseWithTypes(strings.NewReader(input), []WorkType{
		{Abbr: "DEV", Name: "Development"},
		{Abbr: "ARCH", Name: "Architecture"},
	})
	if err != nil {
		t.Fatalf("ParseWithTypes: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %+v, want 2", entries)
	}
	if entries[0].Line != 3 || entries[0].Comment != "okay" {
		t.Errorf("first entry = %+v", entries[0])
	}
	if entries[1].Line != 5 || entries[1].Abbr != "ARCH" || entries[1].Type != "Architecture" {
		t.Errorf("second entry = %+v", entries[1])
	}
	if len(problems) != 1 || problems[0].Line != 4 || !strings.Contains(problems[0].Error(), "line 4") {
		t.Fatalf("problems = %+v", problems)
	}
}

func TestParseRejectsOversizedInput(t *testing.T) {
	big := strings.Repeat("x", maxWorklogBytes+1)
	if _, _, err := Parse(strings.NewReader(big)); err == nil {
		t.Fatal("expected input size error")
	}
	if _, _, err := Parse(nil); err == nil {
		t.Fatal("expected nil reader error")
	}
}
