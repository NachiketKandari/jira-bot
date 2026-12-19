// Package worklog parses personal worklog entries into Jira Timetracker
// payloads, tracks logged entries in a local ledger, and schedules entries
// across a working day with a lunch break.
package worklog

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// MaxDurationMinutes is the exclusive upper bound for a single entry.
	MaxDurationMinutes = 24 * 60
	// maxWorklogBytes bounds worklog reads to avoid unbounded memory use.
	maxWorklogBytes = 1 << 20
)

// WorkType maps a worklog abbreviation to the Jira Timetracker category name.
type WorkType struct {
	Abbr string
	Name string
}

var defaultWorkTypes = []WorkType{
	{Abbr: "DEV", Name: "Development"},
	{Abbr: "TEST", Name: "Testing"},
	{Abbr: "REL", Name: "Release Management"},
	{Abbr: "PS", Name: "Production Support"},
	{Abbr: "NPS", Name: "Non-Production Support"},
}

// DefaultWorkTypes returns a copy of the standard work type abbreviations.
func DefaultWorkTypes() []WorkType {
	return append([]WorkType(nil), defaultWorkTypes...)
}

// Entry is one validated line of worklog.txt:
// DATE ISSUE TIME TYPE COMMENT.
type Entry struct {
	Raw     string
	Date    string // YYYY-MM-DD
	Issue   string // canonical upper-case Jira issue key
	Time    string // original duration token such as 1h30m
	Abbr    string // canonical abbreviation such as DEV
	Type    string // full category name such as Development
	Comment string
	Minutes int
	Line    int // 1-based source line when parsed from a reader; 0 otherwise
}

// Key is what follows DATE ISSUE TIME in logged.txt.
func (e Entry) Key() string {
	if e.Comment == "" {
		return e.Abbr
	}
	return e.Abbr + " " + e.Comment
}

// LineError describes one malformed input line.
type LineError struct {
	Line int
	Raw  string
	Err  error
}

func (e *LineError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("line %d: %v", e.Line, e.Err)
	}
	return e.Err.Error()
}

func (e *LineError) Unwrap() error { return e.Err }

var (
	reDate      = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	reIssue     = regexp.MustCompile(`^[A-Z][A-Z0-9_]*-[0-9]+$`)
	reHours     = regexp.MustCompile(`(?i)^([0-9]+)h$`)
	reHalfHours = regexp.MustCompile(`(?i)^([0-9]+)\.5h$`)
	reMinutes   = regexp.MustCompile(`(?i)^([0-9]+)m$`)
	reHoursMins = regexp.MustCompile(`(?i)^([0-9]+)h([0-9]+)m$`)
)

// ParseMinutes turns a duration such as 3h, 2.5h, 45m or 1h30m into minutes.
// Durations must be positive and less than 24 hours.
func ParseMinutes(token string) (int, error) {
	if token == "" || len(token) > 32 {
		return 0, fmt.Errorf("time should look like 3h, 2.5h, 45m or 1h30m")
	}
	if m := reHours.FindStringSubmatch(token); m != nil {
		hours, err := parseBounded(m[1], 24)
		if err != nil {
			return 0, durationError()
		}
		total := hours * 60
		if total <= 0 || total >= MaxDurationMinutes {
			return 0, durationError()
		}
		return total, nil
	}
	if m := reHalfHours.FindStringSubmatch(token); m != nil {
		hours, err := parseBounded(m[1], 24)
		if err != nil {
			return 0, durationError()
		}
		total := hours*60 + 30
		if total <= 0 || total >= MaxDurationMinutes {
			return 0, durationError()
		}
		return total, nil
	}
	if m := reMinutes.FindStringSubmatch(token); m != nil {
		mins, err := parseBounded(m[1], MaxDurationMinutes-1)
		if err != nil || mins <= 0 {
			return 0, durationError()
		}
		return mins, nil
	}
	if m := reHoursMins.FindStringSubmatch(token); m != nil {
		hours, err := parseBounded(m[1], 24)
		if err != nil {
			return 0, durationError()
		}
		mins, err := parseBounded(m[2], 59)
		if err != nil {
			return 0, durationError()
		}
		total := hours*60 + mins
		if total <= 0 || total >= MaxDurationMinutes {
			return 0, durationError()
		}
		return total, nil
	}
	return 0, fmt.Errorf("time should look like 3h, 2.5h, 45m or 1h30m")
}

func durationError() error {
	return fmt.Errorf("time must be positive and less than 24 hours")
}

func parseBounded(s string, max int) (int, error) {
	if s == "" || len(s) > 9 {
		return 0, fmt.Errorf("value out of range")
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > max {
		return 0, fmt.Errorf("value out of range")
	}
	return n, nil
}

// ParseLine validates one worklog line using the default work types.
func ParseLine(raw string) (Entry, error) {
	return ParseLineWithTypes(raw, defaultWorkTypes)
}

// ParseLineWithTypes validates one worklog line against types.
func ParseLineWithTypes(raw string, types []WorkType) (Entry, error) {
	e := Entry{Raw: raw}
	rest := raw
	var abbr string
	e.Date, rest = splitToken(rest)
	e.Issue, rest = splitToken(rest)
	e.Time, rest = splitToken(rest)
	abbr, rest = splitToken(rest)
	e.Comment = strings.TrimRight(rest, " \t")

	if e.Date == "" || e.Issue == "" || e.Time == "" || abbr == "" {
		return Entry{}, fmt.Errorf("expected DATE ISSUE TIME TYPE COMMENT, such as 2026-12-14 ABC-123 1h30m DEV Code review")
	}
	if !reDate.MatchString(e.Date) {
		return Entry{}, fmt.Errorf("date must look like YYYY-MM-DD")
	}
	if _, err := time.Parse("2006-01-02", e.Date); err != nil {
		return Entry{}, fmt.Errorf("the date does not exist")
	}
	e.Issue = strings.ToUpper(e.Issue)
	if !reIssue.MatchString(e.Issue) {
		return Entry{}, fmt.Errorf("issue key must look like ABC-123")
	}
	min, err := ParseMinutes(e.Time)
	if err != nil {
		return Entry{}, err
	}
	if types == nil {
		types = defaultWorkTypes
	}
	for _, t := range types {
		if strings.EqualFold(abbr, t.Abbr) {
			e.Abbr, e.Type = strings.ToUpper(t.Abbr), t.Name
			break
		}
	}
	if e.Type == "" {
		names := make([]string, 0, len(types))
		for _, t := range types {
			if strings.TrimSpace(t.Abbr) != "" {
				names = append(names, strings.ToUpper(t.Abbr))
			}
		}
		return Entry{}, fmt.Errorf("TYPE should be one of %s", strings.Join(names, ", "))
	}
	e.Minutes = min
	return e, nil
}

// splitToken returns the first space- or tab-separated word of s, and the rest.
func splitToken(s string) (string, string) {
	s = strings.TrimLeft(s, " \t")
	i := strings.IndexAny(s, " \t")
	if i < 0 {
		return s, ""
	}
	return s[:i], strings.TrimLeft(s[i:], " \t")
}

// Parse reads worklog lines from r. Blank lines and lines starting with #
// are ignored. Malformed lines are returned as LineErrors while valid lines
// remain available in entries.
func Parse(r io.Reader) ([]Entry, []LineError, error) {
	return ParseWithTypes(r, defaultWorkTypes)
}

// ParseWithTypes is Parse with a custom work type mapping.
func ParseWithTypes(r io.Reader, types []WorkType) ([]Entry, []LineError, error) {
	if r == nil {
		return nil, nil, fmt.Errorf("worklog: nil reader")
	}
	data, err := io.ReadAll(io.LimitReader(r, maxWorklogBytes+1))
	if err != nil {
		return nil, nil, fmt.Errorf("worklog: read: %w", err)
	}
	if len(data) > maxWorklogBytes {
		return nil, nil, fmt.Errorf("worklog: input exceeds %d bytes", maxWorklogBytes)
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	var entries []Entry
	var problems []LineError
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		e, err := ParseLineWithTypes(line, types)
		if err != nil {
			problems = append(problems, LineError{Line: i + 1, Raw: line, Err: err})
			continue
		}
		e.Line = i + 1
		entries = append(entries, e)
	}
	return entries, problems, nil
}

// ReadFile parses the worklog file at path.
func ReadFile(path string) ([]Entry, []LineError, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	return Parse(f)
}
