package uat

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Options configures report building.
type Options struct {
	Now                 time.Time
	Location            *time.Location
	BaseURL             string
	InDevelopmentStatus string
	InfoSecStatus       string
	UATSignOffStatus    string
	PlannedField        string
	AmendedField        string
	InfoSecField        string
	WeekendLookahead    bool
	ReportTitle         string
	FetchConcurrency    int
	IssueLimit          int
}

// Source supplies raw Jira payloads.
type Source interface {
	FetchBoard(ctx context.Context) ([]byte, error)
	FetchIssue(ctx context.Context, key string) ([]byte, error)
}

// ReportIssue is a single row in the generated report.
type ReportIssue struct {
	Key             string
	Summary         string
	Status          string
	PlannedUAT      string // ISO YYYY-MM-DD or ""
	AmendedUAT      string // ISO YYYY-MM-DD or ""
	EffectiveUAT    string // ISO YYYY-MM-DD or ""
	EffectiveSource string // amended|planned|""
	HasEffective    bool
	DeltaDays       int // effective - today in calendar days
	JiraURL         string
	Notes           []string
}

// FetchFailure records a per-issue fetch or parse failure.
type FetchFailure struct {
	Key     string
	Summary string
	Error   string
}

// SummaryCounts holds summary card counts.
type SummaryCounts struct {
	InDevelopment int
	UATMiss       int
	DueToday      int
	UATWindow     int
	NoUATDate     int
	InfoSec       int
	UATSignOff    int
	FetchFailed   int
}

// Report is the fully computed daily UAT report model.
type Report struct {
	Title       string
	GeneratedAt time.Time
	Today       string // YYYY-MM-DD
	WindowStart string // YYYY-MM-DD
	WindowEnd   string // YYYY-MM-DD
	WindowLabel string
	BaseURL     string
	UATMiss     []ReportIssue
	DueToday    []ReportIssue
	UATWindow   []ReportIssue
	NoUATDate   []ReportIssue
	InfoSec     []ReportIssue
	UATSignOff  []ReportIssue
	FetchFailed []FetchFailure
	Warnings    []string
	Counts      SummaryCounts
}

// Build fetches the board and, for In Development issues only, per-issue
// details, then categorizes and sorts the results.
func Build(ctx context.Context, src Source, opts Options) (*Report, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	loc := opts.Location
	if loc == nil {
		loc = time.Local
	}
	concurrency := opts.FetchConcurrency
	if concurrency <= 0 {
		concurrency = 1
	}

	data, err := src.FetchBoard(ctx)
	if err != nil {
		return nil, fmt.Errorf("fetch board: %w", err)
	}
	board, err := ParseBoard(data)
	if err != nil {
		return nil, err
	}

	today := DateOnly(now, loc)
	winStart, winEnd := LookaheadWindow(today, opts.WeekendLookahead)
	baseURL := strings.TrimRight(opts.BaseURL, "/")

	title := strings.TrimSpace(opts.ReportTitle)
	if title == "" {
		title = "Daily UAT Checker"
	}
	report := &Report{
		Title:       title,
		GeneratedAt: now,
		Today:       today.Format(dateLayout),
		WindowStart: winStart.Format(dateLayout),
		WindowEnd:   winEnd.Format(dateLayout),
		WindowLabel: windowLabel(winStart, winEnd),
		BaseURL:     opts.BaseURL,
		Warnings:    append([]string(nil), board.Warnings...),
	}
	if opts.IssueLimit > 0 && len(board.Issues) >= opts.IssueLimit {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"Board may be truncated: returned %d issues, issue_limit is %d", len(board.Issues), opts.IssueLimit))
	}

	inDev := make([]BoardIssue, 0)
	unknownCount := 0
	for _, issue := range board.Issues {
		status := strings.TrimSpace(issue.Status)
		switch {
		case status == "Unknown":
			unknownCount++
		case matchesStatus(status, opts.InDevelopmentStatus):
			inDev = append(inDev, issue)
		case matchesStatus(status, opts.InfoSecStatus):
			report.InfoSec = append(report.InfoSec, boardOnlyIssue(issue, baseURL))
		case matchesStatus(status, opts.UATSignOffStatus):
			report.UATSignOff = append(report.UATSignOff, boardOnlyIssue(issue, baseURL))
		}
	}
	if unknownCount > 0 {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%d issue(s) had an unknown status and were skipped", unknownCount))
	}
	report.Counts.InDevelopment = len(inDev)

	type outcome struct {
		issue   ReportIssue
		failure *FetchFailure
	}
	outcomes := make([]outcome, len(inDev))
	if len(inDev) > 0 {
		workers := concurrency
		if workers > len(inDev) {
			workers = len(inDev)
		}
		jobs := make(chan int)
		done := make(chan struct{})
		for w := 0; w < workers; w++ {
			go func() {
				defer func() { done <- struct{}{} }()
				for idx := range jobs {
					bi := inDev[idx]
					summary := bi.Summary
					if err := ctx.Err(); err != nil {
						outcomes[idx] = outcome{failure: &FetchFailure{
							Key: bi.Key, Summary: summary, Error: err.Error(),
						}}
						continue
					}
					raw, err := src.FetchIssue(ctx, bi.Key)
					if err != nil {
						outcomes[idx] = outcome{failure: &FetchFailure{
							Key: bi.Key, Summary: summary, Error: err.Error(),
						}}
						continue
					}
					details, err := ParseIssueDetails(raw, opts.PlannedField, opts.AmendedField, opts.InfoSecField)
					if err != nil {
						outcomes[idx] = outcome{failure: &FetchFailure{
							Key: bi.Key, Summary: summary, Error: err.Error(),
						}}
						continue
					}
					outcomes[idx] = outcome{issue: buildInDevIssue(bi, details, today, baseURL)}
				}
			}()
		}
		for idx := range inDev {
			jobs <- idx
		}
		close(jobs)
		for w := 0; w < workers; w++ {
			<-done
		}
	}

	for _, o := range outcomes {
		if o.failure != nil {
			report.FetchFailed = append(report.FetchFailed, *o.failure)
			continue
		}
		ri := o.issue
		if !ri.HasEffective {
			report.NoUATDate = append(report.NoUATDate, ri)
			continue
		}
		if ri.EffectiveUAT < report.Today {
			report.UATMiss = append(report.UATMiss, ri)
		} else if ri.EffectiveUAT == report.Today {
			report.DueToday = append(report.DueToday, ri)
		} else if ri.EffectiveUAT >= report.WindowStart && ri.EffectiveUAT <= report.WindowEnd {
			report.UATWindow = append(report.UATWindow, ri)
		}
		// Effective dates in the future beyond the lookahead window are not
		// listed in any section, though they still count toward InDevelopment.
	}

	sort.SliceStable(report.UATMiss, func(i, j int) bool {
		if report.UATMiss[i].EffectiveUAT != report.UATMiss[j].EffectiveUAT {
			return report.UATMiss[i].EffectiveUAT < report.UATMiss[j].EffectiveUAT
		}
		return keyLess(report.UATMiss[i].Key, report.UATMiss[j].Key)
	})
	sort.SliceStable(report.DueToday, func(i, j int) bool {
		return keyLess(report.DueToday[i].Key, report.DueToday[j].Key)
	})
	sort.SliceStable(report.UATWindow, func(i, j int) bool {
		if report.UATWindow[i].EffectiveUAT != report.UATWindow[j].EffectiveUAT {
			return report.UATWindow[i].EffectiveUAT < report.UATWindow[j].EffectiveUAT
		}
		return keyLess(report.UATWindow[i].Key, report.UATWindow[j].Key)
	})
	sort.SliceStable(report.NoUATDate, func(i, j int) bool {
		return keyLess(report.NoUATDate[i].Key, report.NoUATDate[j].Key)
	})
	sort.SliceStable(report.FetchFailed, func(i, j int) bool {
		return keyLess(report.FetchFailed[i].Key, report.FetchFailed[j].Key)
	})

	report.Counts.UATMiss = len(report.UATMiss)
	report.Counts.DueToday = len(report.DueToday)
	report.Counts.UATWindow = len(report.UATWindow)
	report.Counts.NoUATDate = len(report.NoUATDate)
	report.Counts.InfoSec = len(report.InfoSec)
	report.Counts.UATSignOff = len(report.UATSignOff)
	report.Counts.FetchFailed = len(report.FetchFailed)
	return report, nil
}

func matchesStatus(status, target string) bool {
	target = strings.TrimSpace(target)
	return target != "" && status == target
}

func boardOnlyIssue(bi BoardIssue, baseURL string) ReportIssue {
	return ReportIssue{
		Key:     bi.Key,
		Summary: bi.Summary,
		Status:  bi.Status,
		JiraURL: jiraURL(baseURL, bi.Key),
	}
}

func jiraURL(baseURL, key string) string {
	return baseURL + "/browse/" + url.PathEscape(key)
}

func buildInDevIssue(bi BoardIssue, details IssueDetails, today time.Time, baseURL string) ReportIssue {
	summary := bi.Summary
	if strings.TrimSpace(summary) == "" {
		summary = details.Summary
	}
	status := bi.Status
	if strings.TrimSpace(status) == "" {
		status = details.Status
	}
	ri := ReportIssue{
		Key:        bi.Key,
		Summary:    summary,
		Status:     status,
		PlannedUAT: details.PlannedUAT,
		AmendedUAT: details.AmendedUAT,
		JiraURL:    jiraURL(baseURL, bi.Key),
	}

	_, amendedOK := ParseDate(details.AmendedUAT)
	_, plannedOK := ParseDate(details.PlannedUAT)
	if details.AmendedUAT != "" && !amendedOK {
		ri.Notes = append(ri.Notes, fmt.Sprintf("invalid amended UAT date %q", details.AmendedUAT))
	}
	if details.PlannedUAT != "" && !plannedOK {
		ri.Notes = append(ri.Notes, fmt.Sprintf("invalid planned UAT date %q", details.PlannedUAT))
	}
	if details.AmendedUAT != "" && !amendedOK && plannedOK {
		ri.Notes = append(ri.Notes, "amended date invalid; fell back to planned UAT date")
	}

	eff, source, ok := EffectiveDate(details.PlannedUAT, details.AmendedUAT)
	if !ok {
		return ri
	}
	ri.EffectiveUAT = eff.Format(dateLayout)
	ri.EffectiveSource = source
	ri.HasEffective = true
	ri.DeltaDays = int(eff.Sub(today) / (24 * time.Hour))
	return ri
}

func windowLabel(start, end time.Time) string {
	const layout = "Mon 02 Jan 2006"
	if start.Equal(end) {
		return "Tomorrow: " + start.Format(layout)
	}
	return start.Format(layout) + " – " + end.Format(layout)
}

// keyLess compares Jira keys, ordering numeric suffixes numerically so that
// MRW-99 sorts before MRW-100.
func keyLess(a, b string) bool {
	pa, na, oka := splitKey(a)
	pb, nb, okb := splitKey(b)
	if oka && okb && pa == pb {
		if na != nb {
			return na < nb
		}
	}
	return a < b
}

func splitKey(key string) (prefix string, num int, ok bool) {
	i := strings.LastIndexByte(key, '-')
	if i <= 0 || i == len(key)-1 {
		return "", 0, false
	}
	n, err := strconv.Atoi(key[i+1:])
	if err != nil {
		return "", 0, false
	}
	return key[:i], n, true
}
