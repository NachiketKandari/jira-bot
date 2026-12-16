package uat

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeSource struct {
	mu        sync.Mutex
	board     []byte
	boardErr  error
	issues    map[string][]byte
	issueErrs map[string]error
	calls     map[string]int
}

func newFakeSource(board []byte) *fakeSource {
	return &fakeSource{
		board:     board,
		issues:    map[string][]byte{},
		issueErrs: map[string]error{},
		calls:     map[string]int{},
	}
}

func (f *fakeSource) FetchBoard(ctx context.Context) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.boardErr != nil {
		return nil, f.boardErr
	}
	return f.board, nil
}

func (f *fakeSource) FetchIssue(ctx context.Context, key string) ([]byte, error) {
	f.mu.Lock()
	f.calls[key]++
	f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err, ok := f.issueErrs[key]; ok {
		return nil, err
	}
	data, ok := f.issues[key]
	if !ok {
		return nil, errors.New("no fixture for " + key)
	}
	return data, nil
}

func (f *fakeSource) callCount(key string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[key]
}

func mainBoardJSON() []byte {
	return []byte(`{
	  "entityData": {"statuses": {
	    "10202": {"statusName": "In Development"},
	    "10209": {"statusName": "InfoSec"},
	    "10212": {"statusName": "UAT Sign-Off"},
	    "10106": {"statusName": "Done"}
	  }},
	  "issues": [
	    {"key": "MRW-100", "statusId": "10202", "hidden": true},
	    {"key": "MRW-99", "statusId": "10202", "summary": "Older miss"},
	    {"key": "MRW-101", "statusId": "10202", "summary": "Due today issue"},
	    {"key": "MRW-102", "statusId": "10202", "summary": "Window issue"},
	    {"key": "MRW-103", "statusId": "10202", "summary": "Future issue"},
	    {"key": "MRW-104", "statusId": "10202", "summary": "No dates"},
	    {"key": "MRW-105", "statusId": "10202", "summary": "Broken issue"},
	    {"key": "MRW-106", "statusId": "10202", "summary": "Amended wins"},
	    {"key": "MRW-110", "statusId": "10202", "summary": "Invalid amended"},
	    {"key": "MRW-107", "statusId": "10209", "hidden": true},
	    {"key": "MRW-111", "statusId": "10209", "summary": "InfoSec visible"},
	    {"key": "MRW-108", "statusId": "10212", "summary": "Sign-off issue"},
	    {"key": "MRW-109", "statusId": "10106", "summary": "Done issue", "done": true},
	    {"key": "MRW-112", "statusId": "99999", "hidden": true}
	  ]
	}`)
}

func seededSource(t *testing.T) *fakeSource {
	t.Helper()
	src := newFakeSource(mainBoardJSON())
	add := func(key, summary, status, planned, amended string) {
		dates := `<span id="customfield_90415-val">`
		if planned != "" {
			dates += `<time datetime="` + planned + `">d</time>`
		}
		dates += `</span><span id="customfield_90416-val">`
		if amended != "" {
			dates += `<time datetime="` + amended + `">d</time>`
		}
		dates += `</span>`
		details := `<div id="customfield_90435-val">Required-Pending</div>`
		src.issues[key] = makeIssueJSON(key, summary, status, dates, details)
	}
	add("MRW-99", "Details older miss", "In Development", "2026-12-10", "")
	add("MRW-100", "Details hidden summary", "In Development", "2026-12-10", "")
	add("MRW-101", "Details due today", "In Development", "2026-12-17", "")
	add("MRW-102", "Details window", "In Development", "2026-12-18", "")
	add("MRW-103", "Details future", "In Development", "2026-12-25", "")
	add("MRW-104", "Details no dates", "In Development", "2026-13-45", "2026-02-30")
	add("MRW-106", "Details amended wins", "In Development", "2026-12-17", "2026-12-18")
	add("MRW-110", "Details invalid amended", "In Development", "2026-12-17", "2026-02-30")
	src.issueErrs["MRW-105"] = errors.New("boom")
	return src
}

func baseOptions(now time.Time) Options {
	return Options{
		Now:                 now,
		Location:            time.FixedZone("IST", 19800),
		BaseURL:             "https://jira.example.test/",
		InDevelopmentStatus: "In Development",
		InfoSecStatus:       "InfoSec",
		UATSignOffStatus:    "UAT Sign-Off",
		PlannedField:        "customfield_90415",
		AmendedField:        "customfield_90416",
		WeekendLookahead:    true,
		FetchConcurrency:    4,
	}
}

func findIssue(issues []ReportIssue, key string) *ReportIssue {
	for i := range issues {
		if issues[i].Key == key {
			return &issues[i]
		}
	}
	return nil
}

func TestBuildThursdayWindowAndCategories(t *testing.T) {
	// Thursday 17 Dec 2026, 10:00 IST.
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.FixedZone("IST", 19800))
	src := seededSource(t)
	opts := baseOptions(now)
	opts.IssueLimit = 14 // equals number of board issues -> truncation warning

	report, err := Build(context.Background(), src, opts)
	if err != nil {
		t.Fatalf("Build error: %v", err)
	}

	if report.Today != "2026-12-17" {
		t.Errorf("Today = %q", report.Today)
	}
	if report.WindowStart != "2026-12-18" || report.WindowEnd != "2026-12-18" {
		t.Errorf("window = %s..%s", report.WindowStart, report.WindowEnd)
	}
	if report.WindowLabel != "Tomorrow: Fri 18 Dec 2026" {
		t.Errorf("WindowLabel = %q", report.WindowLabel)
	}

	// Only In Development issues fetched: 9 calls, one per key.
	indevKeys := []string{"MRW-99", "MRW-100", "MRW-101", "MRW-102", "MRW-103", "MRW-104", "MRW-105", "MRW-106", "MRW-110"}
	totalCalls := 0
	for key, count := range src.calls {
		totalCalls += count
		if count != 1 {
			t.Errorf("expected 1 fetch for %s, got %d", key, count)
		}
	}
	if totalCalls != len(indevKeys) {
		t.Errorf("total fetch calls = %d, want %d", totalCalls, len(indevKeys))
	}
	for _, key := range []string{"MRW-107", "MRW-111", "MRW-108", "MRW-109", "MRW-112"} {
		if src.callCount(key) != 0 {
			t.Errorf("expected no fetch for non-In-Development %s, got %d", key, src.callCount(key))
		}
	}

	// Counts.
	wantCounts := SummaryCounts{
		InDevelopment: 9,
		UATMiss:       2,
		DueToday:      2,
		UATWindow:     2,
		NoUATDate:     1,
		InfoSec:       2,
		UATSignOff:    1,
		FetchFailed:   1,
	}
	if report.Counts != wantCounts {
		t.Errorf("counts = %+v, want %+v", report.Counts, wantCounts)
	}

	// UAT Miss sorted by effective date then numeric key: MRW-99 before MRW-100.
	if len(report.UATMiss) != 2 || report.UATMiss[0].Key != "MRW-99" || report.UATMiss[1].Key != "MRW-100" {
		t.Fatalf("UATMiss order = %+v", report.UATMiss)
	}
	miss := report.UATMiss[0]
	if miss.EffectiveUAT != "2026-12-10" || miss.EffectiveSource != "planned" || !miss.HasEffective || miss.DeltaDays != -7 {
		t.Errorf("unexpected miss: %+v", miss)
	}
	if miss.JiraURL != "https://jira.example.test/browse/MRW-99" {
		t.Errorf("JiraURL = %q", miss.JiraURL)
	}
	// Hidden board issue falls back to details summary.
	hiddenMiss := report.UATMiss[1]
	if hiddenMiss.Summary != "Details hidden summary" {
		t.Errorf("hidden summary fallback = %q", hiddenMiss.Summary)
	}

	// Due today: key sort MRW-101 before MRW-110.
	if len(report.DueToday) != 2 || report.DueToday[0].Key != "MRW-101" || report.DueToday[1].Key != "MRW-110" {
		t.Fatalf("DueToday order = %+v", report.DueToday)
	}
	if report.DueToday[0].DeltaDays != 0 || report.DueToday[0].Status != "In Development" {
		t.Errorf("unexpected due today issue: %+v", report.DueToday[0])
	}
	invalidAmended := report.DueToday[1]
	if invalidAmended.EffectiveSource != "planned" || invalidAmended.EffectiveUAT != "2026-12-17" {
		t.Errorf("invalid amended fallback failed: %+v", invalidAmended)
	}
	if len(invalidAmended.Notes) < 2 {
		t.Errorf("expected notes for invalid amended/fallback, got %#v", invalidAmended.Notes)
	}
	foundFallbackNote := false
	for _, n := range invalidAmended.Notes {
		if strings.Contains(n, "fell back to planned") {
			foundFallbackNote = true
		}
	}
	if !foundFallbackNote {
		t.Errorf("expected fallback note, got %#v", invalidAmended.Notes)
	}

	// UAT Window: MRW-102 (planned) and MRW-106 (amended wins over planned today).
	if len(report.UATWindow) != 2 {
		t.Fatalf("UATWindow = %+v", report.UATWindow)
	}
	if report.UATWindow[0].Key != "MRW-102" || report.UATWindow[1].Key != "MRW-106" {
		t.Errorf("UATWindow order = %+v", report.UATWindow)
	}
	amended := findIssue(report.UATWindow, "MRW-106")
	if amended == nil || amended.EffectiveUAT != "2026-12-18" || amended.EffectiveSource != "amended" || amended.DeltaDays != 1 {
		t.Errorf("amended precedence wrong: %+v", amended)
	}
	if amended.PlannedUAT != "2026-12-17" || amended.AmendedUAT != "2026-12-18" {
		t.Errorf("raw dates wrong: %+v", amended)
	}

	// No UAT date with both invalid.
	if len(report.NoUATDate) != 1 {
		t.Fatalf("NoUATDate = %+v", report.NoUATDate)
	}
	noDate := report.NoUATDate[0]
	if noDate.Key != "MRW-104" || noDate.HasEffective || noDate.EffectiveUAT != "" || noDate.EffectiveSource != "" {
		t.Errorf("unexpected NoUATDate issue: %+v", noDate)
	}
	if len(noDate.Notes) < 2 {
		t.Errorf("expected notes for invalid dates, got %#v", noDate.Notes)
	}

	// Fetch failure.
	if len(report.FetchFailed) != 1 || report.FetchFailed[0].Key != "MRW-105" {
		t.Fatalf("FetchFailed = %+v", report.FetchFailed)
	}
	if !strings.Contains(report.FetchFailed[0].Error, "boom") || report.FetchFailed[0].Summary != "Broken issue" {
		t.Errorf("unexpected failure: %+v", report.FetchFailed[0])
	}

	// Future issue MRW-103 not listed anywhere, but counted.
	for _, list := range [][]ReportIssue{report.UATMiss, report.DueToday, report.UATWindow, report.NoUATDate, report.InfoSec, report.UATSignOff} {
		if findIssue(list, "MRW-103") != nil {
			t.Error("future issue MRW-103 should not be listed in any section")
		}
	}

	// InfoSec and UAT Sign-Off preserve board order and have no effective dates.
	if len(report.InfoSec) != 2 || report.InfoSec[0].Key != "MRW-107" || report.InfoSec[1].Key != "MRW-111" {
		t.Fatalf("InfoSec order = %+v", report.InfoSec)
	}
	if report.InfoSec[0].Summary != "" || report.InfoSec[0].HasEffective || report.InfoSec[1].JiraURL != "https://jira.example.test/browse/MRW-111" {
		t.Errorf("unexpected InfoSec rows: %+v", report.InfoSec)
	}
	if len(report.UATSignOff) != 1 || report.UATSignOff[0].Key != "MRW-108" || report.UATSignOff[0].Status != "UAT Sign-Off" {
		t.Fatalf("UATSignOff = %+v", report.UATSignOff)
	}

	// Warnings: unknown status warning from board + count warning + truncation.
	foundTruncation := false
	foundUnknown := false
	for _, w := range report.Warnings {
		if strings.Contains(w, "truncated") {
			foundTruncation = true
		}
		if strings.Contains(w, "unknown status") {
			foundUnknown = true
		}
	}
	if !foundTruncation || !foundUnknown {
		t.Errorf("expected truncation and unknown warnings, got %#v", report.Warnings)
	}
	if strings.Contains(report.GeneratedAt.Format(time.RFC3339), "Z") {
		// GeneratedAt is the supplied now (IST), not the normalized date.
		t.Errorf("GeneratedAt unexpectedly UTC: %v", report.GeneratedAt)
	}
}

func TestBuildFridayWindow(t *testing.T) {
	now := time.Date(2026, 12, 18, 16, 30, 0, 0, time.FixedZone("IST", 19800))
	board := []byte(`{
	  "entityData": {"statuses": {"10202": {"statusName": "In Development"}}},
	  "issues": [
	    {"key": "MRW-1", "statusId": "10202", "summary": "Saturday"},
	    {"key": "MRW-2", "statusId": "10202", "summary": "Monday"},
	    {"key": "MRW-3", "statusId": "10202", "summary": "Tuesday"}
	  ]
	}`)
	src := newFakeSource(board)
	src.issues["MRW-1"] = makeIssueJSON("MRW-1", "Saturday", "In Development", dateSpan("customfield_90415", "2026-12-19"), "")
	src.issues["MRW-2"] = makeIssueJSON("MRW-2", "Monday", "In Development", dateSpan("customfield_90415", "2026-12-21"), "")
	src.issues["MRW-3"] = makeIssueJSON("MRW-3", "Tuesday", "In Development", dateSpan("customfield_90415", "2026-12-22"), "")

	report, err := Build(context.Background(), src, baseOptions(now))
	if err != nil {
		t.Fatalf("Build error: %v", err)
	}
	if report.WindowStart != "2026-12-19" || report.WindowEnd != "2026-12-21" {
		t.Fatalf("Friday window = %s..%s", report.WindowStart, report.WindowEnd)
	}
	if report.WindowLabel != "Sat 19 Dec 2026 – Mon 21 Dec 2026" {
		t.Errorf("WindowLabel = %q", report.WindowLabel)
	}
	if len(report.UATWindow) != 2 || report.UATWindow[0].Key != "MRW-1" || report.UATWindow[1].Key != "MRW-2" {
		t.Fatalf("UATWindow = %+v", report.UATWindow)
	}
	if report.Counts.InDevelopment != 3 || report.Counts.UATWindow != 2 {
		t.Errorf("counts = %+v", report.Counts)
	}
}

func dateSpan(field, value string) string {
	if value == "" {
		return `<span id="` + field + `-val"></span>`
	}
	return `<span id="` + field + `-val"><span title="x"><time datetime="` + value + `">x</time></span></span>`
}

func TestBuildDefaultConcurrencyAndErrors(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	src := seededSource(t)
	opts := baseOptions(now)
	opts.FetchConcurrency = 0 // defaults to 1
	opts.IssueLimit = 0
	report, err := Build(context.Background(), src, opts)
	if err != nil {
		t.Fatalf("Build error: %v", err)
	}
	if report.Counts.InDevelopment != 9 {
		t.Errorf("InDevelopment count = %d, want 9", report.Counts.InDevelopment)
	}
	for _, w := range report.Warnings {
		if strings.Contains(w, "truncated") {
			t.Errorf("unexpected truncation warning with IssueLimit 0: %q", w)
		}
	}

	// Board fetch error propagates.
	src.boardErr = errors.New("network down")
	if _, err := Build(context.Background(), src, baseOptions(now)); err == nil || !strings.Contains(err.Error(), "network down") {
		t.Errorf("expected board fetch error, got %v", err)
	}

	// Board parse error propagates.
	src.boardErr = nil
	src.board = []byte("{not json")
	if _, err := Build(context.Background(), src, baseOptions(now)); err == nil {
		t.Error("expected board parse error")
	}
}

func TestBuildCanceledContextMarksFetchFailed(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	board := []byte(`{
	  "entityData": {"statuses": {"10202": {"statusName": "In Development"}}},
	  "issues": [{"key": "MRW-1", "statusId": "10202", "summary": "S"}]
	}`)
	src := newFakeSource(board)
	// FetchBoard is bypassed by canceling after board is fetched via custom
	// source wrapper.
	wrap := &cancelAfterBoard{fakeSource: src}
	ctx, cancel := context.WithCancel(context.Background())
	wrap.cancel = cancel
	report, err := Build(ctx, wrap, baseOptions(now))
	if err != nil {
		t.Fatalf("Build error: %v", err)
	}
	if len(report.FetchFailed) != 1 || report.FetchFailed[0].Key != "MRW-1" {
		t.Fatalf("expected fetch failure on canceled context, got %+v", report.FetchFailed)
	}
}

type cancelAfterBoard struct {
	*fakeSource
	cancel context.CancelFunc
}

func (c *cancelAfterBoard) FetchBoard(ctx context.Context) ([]byte, error) {
	data, err := c.fakeSource.FetchBoard(ctx)
	if err == nil {
		c.cancel()
	}
	return data, err
}
