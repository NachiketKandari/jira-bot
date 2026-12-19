package timetracker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"jira-automation/internal/worklog"
)

// Options configures planning and submission of a single pasted worklog item.
type Options struct {
	Location   *time.Location
	Scheduler  worklog.Scheduler
	LedgerPath string
}

// Result describes what was planned or sent for one worklog item.
type Result struct {
	Entry         worklog.Entry
	Spans         []worklog.Span
	Payloads      []Payload
	AlreadyLogged bool
	Sent          int
}

func (o Options) normalized() (Options, error) {
	if o.Location == nil {
		return Options{}, errors.New("timetracker: location is required")
	}
	if o.Scheduler == (worklog.Scheduler{}) {
		o.Scheduler = worklog.DefaultScheduler()
	}
	if err := o.Scheduler.Validate(); err != nil {
		return Options{}, err
	}
	return o, nil
}

// PlanItem parses one pasted worklog line, checks the ledger, schedules its
// spans and builds payloads without making any network request.
func PlanItem(raw string, opts Options) (Result, error) {
	opts, err := opts.normalized()
	if err != nil {
		return Result{}, err
	}
	entry, err := worklog.ParseLine(raw)
	if err != nil {
		return Result{}, fmt.Errorf("timetracker: parse worklog item: %w", err)
	}
	var done []worklog.LoggedLine
	if strings.TrimSpace(opts.LedgerPath) != "" {
		done, err = loadLedger(opts.LedgerPath)
		if err != nil {
			return Result{}, err
		}
	}
	result := Result{Entry: entry}
	if worklog.IsLogged(entry, done) {
		result.AlreadyLogged = true
		return result, nil
	}
	spans, err := opts.Scheduler.WorkSpans(entry, done)
	if err != nil {
		return Result{}, err
	}
	payloads := make([]Payload, 0, len(spans))
	for _, span := range spans {
		payload, err := BuildPayload(entry, span, opts.Location)
		if err != nil {
			return Result{}, err
		}
		payloads = append(payloads, payload)
	}
	result.Spans = spans
	result.Payloads = payloads
	return result, nil
}

func loadLedger(path string) ([]worklog.LoggedLine, error) {
	done, problems, err := worklog.ReadLedgerFile(path)
	if err != nil {
		return nil, fmt.Errorf("timetracker: read ledger: %w", err)
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("timetracker: ledger %s has %d malformed line(s): line %d: %v",
			path, len(problems), problems[0].Line, problems[0].Err)
	}
	return done, nil
}

// LogItem parses one pasted worklog line, saves its spans to Jira and appends
// the entry to the ledger. It stops at the first failed span and reports
// partial progress without appending the ledger line.
func (c *Client) LogItem(ctx context.Context, raw string, opts Options) (Result, error) {
	if c == nil || c.jira == nil {
		return Result{}, errors.New("timetracker: jira client is nil")
	}
	if strings.TrimSpace(opts.LedgerPath) == "" {
		return Result{}, errors.New("timetracker: ledger path is required")
	}
	result, err := PlanItem(raw, opts)
	if err != nil {
		return Result{}, err
	}
	if result.AlreadyLogged {
		return result, nil
	}
	for i, payload := range result.Payloads {
		if _, err := c.Save(ctx, payload); err != nil {
			if i > 0 {
				return result, fmt.Errorf("timetracker: logged %s but span %s failed: %w; update the ledger manually before retrying",
					worklog.FormatTimes(result.Spans[:i]), worklog.FormatTimes(result.Spans[i:i+1]), err)
			}
			return result, err
		}
		result.Sent++
	}
	if err := worklog.AppendLedger(opts.LedgerPath, result.Entry); err != nil {
		return result, fmt.Errorf("timetracker: Jira accepted the worklog but writing ledger failed: %w", err)
	}
	return result, nil
}
