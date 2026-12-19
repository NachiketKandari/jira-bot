package worklog

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const maxLedgerBytes = 10 << 20

// LoggedLine is one line of logged.txt: DATE ISSUE TIME REST.
type LoggedLine struct {
	Date  string
	Issue string
	Time  string
	Rest  string
}

// String renders the line in the logged.txt format.
func (l LoggedLine) String() string {
	return strings.TrimSpace(strings.Join([]string{l.Date, l.Issue, l.Time, l.Rest}, " "))
}

// ParseLedger reads logged lines. A missing reader or empty input yields no
// entries. Blank lines and lines starting with # are ignored; malformed lines
// are reported as LineErrors.
func ParseLedger(r io.Reader) ([]LoggedLine, []LineError, error) {
	if r == nil {
		return nil, nil, fmt.Errorf("worklog: nil ledger reader")
	}
	data, err := io.ReadAll(io.LimitReader(r, maxLedgerBytes+1))
	if err != nil {
		return nil, nil, fmt.Errorf("worklog: read ledger: %w", err)
	}
	if len(data) > maxLedgerBytes {
		return nil, nil, fmt.Errorf("worklog: ledger exceeds %d bytes", maxLedgerBytes)
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	var done []LoggedLine
	var problems []LineError
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		d, err := parseLoggedLine(line)
		if err != nil {
			problems = append(problems, LineError{Line: i + 1, Raw: line, Err: err})
			continue
		}
		done = append(done, d)
	}
	return done, problems, nil
}

func parseLoggedLine(raw string) (LoggedLine, error) {
	var d LoggedLine
	rest := raw
	d.Date, rest = splitToken(rest)
	d.Issue, rest = splitToken(rest)
	d.Time, rest = splitToken(rest)
	d.Rest = strings.TrimRight(rest, " \t")
	if d.Date == "" || d.Issue == "" || d.Time == "" || d.Rest == "" {
		return LoggedLine{}, fmt.Errorf("expected DATE ISSUE TIME TYPE COMMENT")
	}
	if !reDate.MatchString(d.Date) {
		return LoggedLine{}, fmt.Errorf("date must look like YYYY-MM-DD")
	}
	d.Issue = strings.ToUpper(d.Issue)
	if !reIssue.MatchString(d.Issue) {
		return LoggedLine{}, fmt.Errorf("issue key must look like ABC-123")
	}
	return d, nil
}

// ReadLedgerFile reads logged.txt at path. A missing file is treated as an
// empty ledger.
func ReadLedgerFile(path string) ([]LoggedLine, []LineError, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	return ParseLedger(f)
}

// AppendLedger appends one logged entry line, syncing the file before return.
// The file is created with mode 0600 when it does not exist.
func AppendLedger(path string, e Entry) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("worklog: ledger path is empty")
	}
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("worklog: create ledger directory: %w", err)
		}
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := fmt.Fprintf(f, "%s %s %s %s\r\n", e.Date, e.Issue, e.Time, e.Key())
	if writeErr == nil {
		writeErr = f.Sync()
	}
	if closeErr := f.Close(); writeErr == nil {
		writeErr = closeErr
	}
	return writeErr
}

// IsLogged reports whether e matches an existing ledger line. Date and issue
// match exactly (issue case-insensitively); durations compare by minutes so
// equivalent spellings such as 1h and 60m are recognized as the same entry.
func IsLogged(e Entry, done []LoggedLine) bool {
	wantRest := e.Key()
	for _, d := range done {
		if d.Date != e.Date || !strings.EqualFold(d.Issue, e.Issue) {
			continue
		}
		if d.Rest != wantRest {
			continue
		}
		if d.Time == e.Time {
			return true
		}
		dm, derr := ParseMinutes(d.Time)
		em, eerr := ParseMinutes(e.Time)
		if derr == nil && eerr == nil && dm == em {
			return true
		}
	}
	return false
}

// UsedMinutes sums the duration of ledger entries on date. Ledger lines with
// unparseable durations are ignored.
func UsedMinutes(date string, done []LoggedLine) int {
	used := 0
	for _, d := range done {
		if d.Date != date {
			continue
		}
		if m, err := ParseMinutes(d.Time); err == nil {
			used += m
		}
	}
	return used
}
