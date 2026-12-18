package uat

import (
	"context"
	"errors"
	"fmt"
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
		dates := `<span id="customfield_10415-val">`
		if planned != "" {
			dates += `<time datetime="` + planned + `">d</time>`
		}
		dates += `</span><span id="customfield_10416-val">`
		if amended != "" {
			dates += `<time datetime="` + amended + `">d</time>`
		}
		dates += `</span>`
		details := `<div id="customfield_10435-val">Required-Pending</div>`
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
	addBoard := func(key, summary, status, planned, actual, signoff, assigneeName string) {
		dates := `<span id="customfield_10415-val">`
		if planned != "" {
			dates += `<time datetime="` + planned + `">d</time>`
		}
		dates += `</span><span id="customfield_10416-val"></span>`
		if actual != "" {
			dates += `<span id="customfield_10420-val"><time datetime="` + actual + `">x</time></span>`
		}
		if signoff != "" {
			dates += `<span id="customfield_10421-val"><time datetime="` + signoff + `">x</time></span>`
		}
		details := `<div id="customfield_10435-val">Required-Pending</div>`
		people := `<div id="assignee-val"><span id="issue_summary_assignee_acct-1" rel="acct-1">` + assigneeName + `</span></div>`
		src.issues[key] = makeIssueJSONPanels(key, summary, status, dates, details, people)
	}
	addBoard("MRW-107", "Details InfoSec hidden", "InfoSec", "", "2026-10-24", "2026-10-20", "Alice")
	addBoard("MRW-111", "Details InfoSec visible", "InfoSec", "", "2026-10-25", "", "Bob")
	addBoard("MRW-108", "Details sign-off", "UAT Sign-Off", "", "2026-10-26", "2026-10-21", "Carol")
	add("MRW-109", "Details done", "Done", "", "")
	src.issueErrs["MRW-105"] = errors.New("boom")
	return src
}

func baseOptions(now time.Time) Options {
	return Options{
		Now:                     now,
		Location:                time.FixedZone("IST", 19800),
		BaseURL:                 "https://jira.example.test/",
		InDevelopmentStatus:     "In Development",
		InfoSecStatus:           "InfoSec",
		UATSignOffStatus:        "UAT Sign-Off",
		PlannedField:            "customfield_10415",
		AmendedField:            "customfield_10416",
		InfoSecField:            "customfield_10435",
		ActualUATField:          "customfield_10420",
		InfoSecSignOffDateField: "customfield_10421",
		DeliveryTeamField:       "customfield_10401",
		BusinessFeatureField:    "customfield_10338",
		RequestCategoryField:    "customfield_10409",
		ProductField:            "customfield_10450",
		PlannedDevEffortField:   "customfield_10411",
		PlannedQAEffortField:    "customfield_10412",
		TotalEffortField:        "customfield_10500",
		ActualEffortField:       "customfield_10451",
		SprintField:             "customfield_10109",
		WeekendLookahead:        true,
		FetchConcurrency:        4,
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

	// All scoped statuses fetched once: 9 In Development + 2 InfoSec +
	// 1 UAT Sign-Off + 1 Done; unknown-status MRW-112 is skipped.
	trackedKeys := []string{"MRW-99", "MRW-100", "MRW-101", "MRW-102", "MRW-103", "MRW-104", "MRW-105", "MRW-106", "MRW-110", "MRW-107", "MRW-111", "MRW-108", "MRW-109"}
	totalCalls := 0
	for key, count := range src.calls {
		totalCalls += count
		if count != 1 {
			t.Errorf("expected 1 fetch for %s, got %d", key, count)
		}
	}
	if totalCalls != len(trackedKeys) {
		t.Errorf("total fetch calls = %d, want %d", totalCalls, len(trackedKeys))
	}
	if src.callCount("MRW-112") != 0 {
		t.Errorf("expected no fetch for unknown status MRW-112, got %d", src.callCount("MRW-112"))
	}

	// Counts.
	wantCounts := SummaryCounts{
		Total:         13,
		InDevelopment: 9,
		UATMiss:       2,
		DueToday:      2,
		UATWindow:     2,
		FutureUAT:     1,
		NoUATDate:     1,
		InfoSec:       2,
		UATSignOff:    1,
		FetchFailed:   1,
	}
	if report.Counts != wantCounts {
		t.Errorf("counts = %+v, want %+v", report.Counts, wantCounts)
	}
	if len(report.AllIssues) != 13 {
		t.Errorf("AllIssues len = %d, want 13", len(report.AllIssues))
	}
	if findIssue(report.AllIssues, "MRW-109") == nil {
		t.Error("AllIssues should include Done issue MRW-109")
	}
	if len(report.StatusCounts) != 4 {
		t.Errorf("StatusCounts = %+v, want 4 statuses", report.StatusCounts)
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
	failedAll := findIssue(report.AllIssues, "MRW-105")
	if failedAll == nil || failedAll.Summary != "Broken issue" || failedAll.Status != "In Development" {
		t.Errorf("failed issue missing from AllIssues: %+v", failedAll)
	}
	if failedAll != nil && !strings.Contains(strings.Join(failedAll.Notes, " "), "details fetch failed") {
		t.Errorf("failed issue notes = %v", failedAll.Notes)
	}

	// Future issue MRW-103 is listed in the Future UAT section and master table.
	if len(report.FutureUAT) != 1 || report.FutureUAT[0].Key != "MRW-103" ||
		report.FutureUAT[0].EffectiveUAT != "2026-12-25" {
		t.Fatalf("FutureUAT = %+v", report.FutureUAT)
	}
	if findIssue(report.AllIssues, "MRW-103") == nil {
		t.Error("AllIssues should include future issue MRW-103")
	}
	for _, list := range [][]ReportIssue{report.UATMiss, report.DueToday, report.UATWindow, report.NoUATDate, report.InfoSec, report.UATSignOff} {
		if findIssue(list, "MRW-103") != nil {
			t.Error("future issue MRW-103 should not be listed in risk sections")
		}
	}

	// InfoSec and UAT Sign-Off preserve board order, are enriched from details,
	// and have no effective dates.
	if len(report.InfoSec) != 2 || report.InfoSec[0].Key != "MRW-107" || report.InfoSec[1].Key != "MRW-111" {
		t.Fatalf("InfoSec order = %+v", report.InfoSec)
	}
	if report.InfoSec[0].Summary != "Details InfoSec hidden" || report.InfoSec[0].ActualUAT != "2026-10-24" ||
		report.InfoSec[0].InfoSecSignOffDate != "2026-10-20" || report.InfoSec[0].AssigneeName != "Alice" ||
		report.InfoSec[0].HasEffective {
		t.Errorf("unexpected InfoSec row: %+v", report.InfoSec[0])
	}
	if report.InfoSec[1].ActualUAT != "2026-10-25" || report.InfoSec[1].InfoSecSignOffDate != "" ||
		report.InfoSec[1].AssigneeName != "Bob" || report.InfoSec[1].JiraURL != "https://jira.example.test/browse/MRW-111" {
		t.Errorf("unexpected InfoSec row: %+v", report.InfoSec[1])
	}
	if len(report.UATSignOff) != 1 || report.UATSignOff[0].Key != "MRW-108" || report.UATSignOff[0].Status != "UAT Sign-Off" {
		t.Fatalf("UATSignOff = %+v", report.UATSignOff)
	}
	if report.UATSignOff[0].ActualUAT != "2026-10-26" || report.UATSignOff[0].InfoSecSignOffDate != "2026-10-21" ||
		report.UATSignOff[0].AssigneeName != "Carol" {
		t.Errorf("unexpected UATSignOff row: %+v", report.UATSignOff[0])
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
	src.issues["MRW-1"] = makeIssueJSON("MRW-1", "Saturday", "In Development", dateSpan("customfield_10415", "2026-12-19"), "")
	src.issues["MRW-2"] = makeIssueJSON("MRW-2", "Monday", "In Development", dateSpan("customfield_10415", "2026-12-21"), "")
	src.issues["MRW-3"] = makeIssueJSON("MRW-3", "Tuesday", "In Development", dateSpan("customfield_10415", "2026-12-22"), "")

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

func makeScopeIssueJSON(key, summary, status, planned, amended, deliveryTeamHTML string) []byte {
	dates := `<span id="customfield_10415-val">`
	if planned != "" {
		dates += `<time datetime="` + planned + `">d</time>`
	}
	dates += `</span><span id="customfield_10416-val">`
	if amended != "" {
		dates += `<time datetime="` + amended + `">d</time>`
	}
	dates += `</span>`
	details := `<span id="type-val">Story</span>`
	if deliveryTeamHTML != "" {
		details += deliveryTeamHTML
	}
	people := `<div id="assignee-val"><span id="issue_summary_assignee_acct-1">Test User</span></div>`
	return []byte(fmt.Sprintf(
		`{"issue":{"key":%q,"summary":%q,"status":{"name":%q}},"panels":{"leftPanels":[{"id":"details-module","html":%q}],"rightPanels":[{"id":"datesmodule","html":%q},{"id":"peoplemodule","html":%q}]},"fields":[]}`,
		key, summary, status, details, dates, people))
}

func TestBuildManagerIncludesAllStatusesTeamsAndFutureDates(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.FixedZone("IST", 19800))
	board := []byte(`{
	  "entityData": {
	    "statuses": {
	      "10202": {"statusName": "In Development"},
	      "10209": {"statusName": "InfoSec"},
	      "10212": {"statusName": "UAT Sign-Off"},
	      "10208": {"statusName": "IN UAT"},
	      "10213": {"statusName": "UAT Wait"},
	      "10206": {"statusName": "Dev Hold"},
	      "10106": {"statusName": "Done"}
	    },
	    "types": {"10001": {"typeName": "Story"}, "10002": {"typeName": "Bug"}},
	    "priorities": {"2": {"priorityName": "High"}, "3": {"priorityName": "Medium"}}
	  },
	  "projects": [{"id": 1, "key": "MRW", "name": "Example"}],
	  "issues": [
	    {"key": "MRW-1", "statusId": "10202", "hidden": true, "epic": "EPIC-1", "projectId": 1, "priorityId": "2", "estimateStatistic": {"statFieldValue": {"value": 8.0, "text": "8"}}},
	    {"key": "MRW-2", "statusId": "10208", "summary": "IN UAT issue", "assignee": "acct-2", "assigneeName": "Bob", "typeId": "10001", "projectId": 1},
	    {"key": "MRW-3", "statusId": "10213", "summary": "UAT wait issue", "typeId": "10002", "projectId": 1},
	    {"key": "MRW-4", "statusId": "10206", "summary": "Dev hold issue", "assignee": "acct-1", "projectId": 1},
	    {"key": "MRW-5", "statusId": "10106", "summary": "Done issue", "assignee": "acct-3", "projectId": 1},
	    {"key": "MRW-6", "statusId": "10202", "summary": "No date dev issue", "assignee": "acct-1", "projectId": 1},
	    {"key": "MRW-7", "statusId": "10209", "summary": "InfoSec issue", "assignee": "acct-2", "projectId": 1},
	    {"key": "MRW-8", "statusId": "10212", "summary": "Sign-off issue", "assignee": "acct-1", "projectId": 1}
	  ]
	}`)
	src := newFakeSource(board)
	add := func(key, summary, status, assigneeName, team, feature, category, product, planned, actual, signoff string) {
		dates := dateSpan("customfield_10415", planned) + dateSpan("customfield_10420", actual) + dateSpan("customfield_10421", signoff)
		details := `<span id="type-val">Story</span>` +
			`<div id="customfield_10401-val">` + team + `</div>` +
			`<div id="customfield_10338-val">` + feature + `</div>` +
			`<div id="customfield_10409-val">` + category + `</div>` +
			`<div id="customfield_10450-val">` + product + `</div>` +
			`<div id="customfield_10435-val">Required-Pending</div>` +
			`<div id="customfield_10411-val">8</div>` +
			`<div id="customfield_10412-val">2</div>` +
			`<div id="customfield_10500-val">10</div>` +
			`<div id="customfield_10451-val">6</div>`
		people := `<div id="assignee-val"><span id="issue_summary_assignee_acct-1">` + assigneeName + `</span></div>`
		src.issues[key] = makeIssueJSONPanels(key, summary, status, dates, details, people)
	}
	add("MRW-1", "Future MF New", "In Development", "Alice", "MF New", "MF", "Technical Improvements", "MF-FI", "2026-12-25", "", "")
	add("MRW-2", "IN UAT issue", "IN UAT", "Bob", "MF", "MF", "Technical Improvements", "MF-FI", "2026-12-10", "2026-12-11", "2026-12-09")
	add("MRW-3", "UAT wait issue", "UAT Wait", "", "Other Team", "", "", "", "", "", "")
	add("MRW-4", "Dev hold issue", "Dev Hold", "Alice", "MF New", "MF", "", "", "", "", "")
	add("MRW-5", "Done issue", "Done", "Carol", "Core", "MF", "", "", "", "", "")
	add("MRW-6", "No date dev issue", "In Development", "Alice", "MF New", "MF", "Technical Improvements", "", "", "", "")
	add("MRW-7", "InfoSec issue", "InfoSec", "Bob", "MF New", "MF", "", "", "", "2026-10-24", "2026-10-20")
	add("MRW-8", "Sign-off issue", "UAT Sign-Off", "Alice", "MF", "MF", "", "", "", "2026-10-26", "2026-10-21")

	opts := baseOptions(now)
	opts.Scope = Scope{
		FullBoard:           true,
		DeliveryTeamAliases: map[string]string{"MF": "MF Legacy"},
	}
	report, err := Build(context.Background(), src, opts)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if report.Counts.Total != 8 || len(report.AllIssues) != 8 {
		t.Fatalf("Total/AllIssues = %d/%d, want 8/8", report.Counts.Total, len(report.AllIssues))
	}
	for _, key := range []string{"MRW-1", "MRW-2", "MRW-3", "MRW-4", "MRW-5", "MRW-6", "MRW-7", "MRW-8"} {
		if findIssue(report.AllIssues, key) == nil {
			t.Errorf("AllIssues missing %s", key)
		}
	}
	if len(report.FutureUAT) != 1 || report.FutureUAT[0].Key != "MRW-1" || report.Counts.FutureUAT != 1 {
		t.Fatalf("FutureUAT = %+v", report.FutureUAT)
	}
	if report.AllIssues[0].Epic != "EPIC-1" || report.AllIssues[0].Priority != "High" || report.AllIssues[0].StoryPoints != "8" {
		t.Errorf("hidden issue did not keep epic/priority/story points: %+v", report.AllIssues[0])
	}
	if report.AllIssues[0].AssigneeName != "Alice" || report.AllIssues[0].DeliveryTeam != "MF New" ||
		report.AllIssues[0].BusinessFeature != "MF" || report.AllIssues[0].RequestCategory != "Technical Improvements" ||
		report.AllIssues[0].Product != "MF-FI" || report.AllIssues[0].IssueType != "Story" ||
		report.AllIssues[0].PlannedDevEffort != "8" || report.AllIssues[0].PlannedQAEffort != "2" ||
		report.AllIssues[0].PlannedEffort != "10" || report.AllIssues[0].DoneEffort != "6" ||
		report.AllIssues[0].EffortDelta != "+4" {
		t.Errorf("details enrichment failed: %+v", report.AllIssues[0])
	}
	if findIssue(report.AllIssues, "MRW-2").DeliveryTeam != "MF Legacy" {
		t.Errorf("raw MF alias not labeled MF Legacy: %+v", findIssue(report.AllIssues, "MRW-2"))
	}
	statusMap := map[string]int{}
	for _, sc := range report.StatusCounts {
		statusMap[sc.Status] = sc.Count
	}
	for status, want := range map[string]int{
		"In Development": 2, "InfoSec": 1, "UAT Sign-Off": 1, "IN UAT": 1, "UAT Wait": 1, "Dev Hold": 1, "Done": 1,
	} {
		if statusMap[status] != want {
			t.Errorf("status count %q = %d, want %d (all=%v)", status, statusMap[status], want, statusMap)
		}
	}
	teamMap := map[string]TeamCount{}
	for _, tc := range report.TeamCounts {
		teamMap[tc.Team] = tc
	}
	if tc := teamMap["MF New"]; tc.Total != 4 || tc.InDevelopment != 2 || tc.InfoSec != 1 {
		t.Errorf("MF New team count = %+v", tc)
	}
	if tc := teamMap["MF Legacy"]; tc.Total != 2 || tc.UATSignOff != 1 {
		t.Errorf("MF Legacy team count = %+v", tc)
	}
	if tc := teamMap["Core"]; tc.Total != 1 || tc.Other != 1 {
		t.Errorf("Core team count = %+v", tc)
	}
	if report.ScopeLabel != "manager view (full board)" {
		t.Errorf("ScopeLabel = %q", report.ScopeLabel)
	}

	// Explicit team filter narrows via per-issue details (board has no extraFields).
	opts.Scope.DeliveryTeams = []string{"MF New", "MF Legacy"}
	filtered, err := Build(context.Background(), src, opts)
	if err != nil {
		t.Fatalf("Build filtered: %v", err)
	}
	if filtered.Counts.Total != 6 {
		t.Errorf("filtered Total = %d, want 6 (%+v)", filtered.Counts.Total, filtered.AllIssues)
	}
	for _, key := range []string{"MRW-3", "MRW-5"} {
		if findIssue(filtered.AllIssues, key) != nil {
			t.Errorf("filtered AllIssues unexpectedly contains %s", key)
		}
	}
}

func TestBuildSprintMappingAndSummaries(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.FixedZone("IST", 19800))
	board := []byte(`{
	  "entityData": {"statuses": {
	    "10202": {"statusName": "In Development"},
	    "10106": {"statusName": "Done"}
	  }},
	  "sprints": [
	    {"id": 1496, "sequence": 1496, "name": "Sprint 72", "state": "CLOSED",
	     "startDate": "23/Nov/26 12:30 AM", "endDate": "06/Dec/26 11:30 PM", "issuesIds": [101]},
	    {"id": 1497, "sequence": 1497, "name": "Sprint 73", "state": "ACTIVE",
	     "startDate": "07/Dec/26 12:30 AM", "endDate": "20/Dec/26 11:30 PM", "issuesIds": [102, 103]},
	    {"id": 1498, "sequence": 1498, "name": "Sprint 74", "state": "FUTURE", "issuesIds": []}
	  ],
	  "issues": [
	    {"id": 101, "key": "MRW-101", "statusId": "10106", "summary": "Old done"},
	    {"id": 102, "key": "MRW-102", "statusId": "10202", "summary": "Active board"},
	    {"id": 103, "key": "MRW-103", "statusId": "10202", "summary": "Active detail only"},
	    {"id": 104, "key": "MRW-104", "statusId": "10202", "summary": "Issue sprint field"},
	    {"id": 105, "key": "MRW-105", "statusId": "10202", "summary": "No sprint"}
	  ]
	}`)
	src := newFakeSource(board)
	add := func(key, status, sprint string) {
		dates := `<span id="customfield_10415-val"><time datetime="2026-12-18">d</time></span>`
		details := ""
		if sprint != "" {
			details = `<div id="customfield_10109-val">` + sprint + `</div>`
		}
		src.issues[key] = makeIssueJSONPanels(key, "S", status, dates, details, "")
	}
	add("MRW-101", "Done", "")
	add("MRW-102", "In Development", "Sprint 72")
	add("MRW-103", "In Development", "")
	add("MRW-104", "In Development", "Sprint 71")
	add("MRW-105", "In Development", "")

	report, err := Build(context.Background(), src, baseOptions(now))
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	wantSprints := map[string]string{
		"MRW-101": "Sprint 72",
		"MRW-102": "Sprint 73",
		"MRW-103": "Sprint 73",
		"MRW-104": "Sprint 71",
		"MRW-105": "",
	}
	for key, want := range wantSprints {
		issue := findIssue(report.AllIssues, key)
		if issue == nil {
			t.Fatalf("missing issue %s", key)
		}
		if issue.Sprint != want {
			t.Errorf("%s Sprint = %q, want %q", key, issue.Sprint, want)
		}
	}
	if len(report.Sprints) != 4 {
		t.Fatalf("Sprints = %+v, want 4 sprint summaries", report.Sprints)
	}
	byName := map[string]SprintSummary{}
	for _, sprint := range report.Sprints {
		byName[sprint.Name] = sprint
	}
	if got := byName["Sprint 72"]; got.State != "CLOSED" || got.StartDate != "2026-11-23" ||
		got.EndDate != "2026-12-06" || got.IssueCount != 1 {
		t.Errorf("Sprint 72 summary = %+v", got)
	}
	if got := byName["Sprint 73"]; got.State != "ACTIVE" || got.StartDate != "2026-12-07" ||
		got.EndDate != "2026-12-20" || got.IssueCount != 2 {
		t.Errorf("Sprint 73 summary = %+v", got)
	}
	if got := byName["Sprint 74"]; got.State != "FUTURE" || got.IssueCount != 0 {
		t.Errorf("Sprint 74 summary = %+v", got)
	}
	if got := byName["Sprint 71"]; got.State != "" || got.IssueCount != 1 || got.StartDate != "" {
		t.Errorf("Sprint 71 summary = %+v", got)
	}
	if report.Sprints[0].Name != "Sprint 72" || report.Sprints[1].Name != "Sprint 73" {
		t.Errorf("dated sprints should be chronological: %+v", report.Sprints)
	}
	if report.NoSprintCount != 1 {
		t.Errorf("NoSprintCount = %d, want 1", report.NoSprintCount)
	}
}

func TestParseEffortNumberAndFormatters(t *testing.T) {
	cases := []struct {
		raw  string
		want float64
		ok   bool
	}{
		{"", 0, false},
		{"n/a", 0, false},
		{"28", 28, true},
		{" 28h ", 28, true},
		{"1,234.5 hours", 1234.5, true},
		{"45m", 0.75, true},
		{"7h 30m", 7.5, true},
		{"1d", 8, true},
		{"-2", -2, true},
		{"0", 0, true},
	}
	for _, tc := range cases {
		got, ok := ParseEffortNumber(tc.raw)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("ParseEffortNumber(%q) = %v, %v; want %v, %v", tc.raw, got, ok, tc.want, tc.ok)
		}
	}
	if got := formatEffortNumber(10); got != "10" {
		t.Errorf("formatEffortNumber(10) = %q", got)
	}
	if got := formatEffortNumber(12.50); got != "12.5" {
		t.Errorf("formatEffortNumber(12.5) = %q", got)
	}
	if got := formatEffortNumber(-0.0); got != "0" {
		t.Errorf("formatEffortNumber(-0) = %q", got)
	}
	if got := formatEffortDelta(4); got != "+4" {
		t.Errorf("formatEffortDelta(4) = %q", got)
	}
	if got := formatEffortDelta(-2.5); got != "-2.5" {
		t.Errorf("formatEffortDelta(-2.5) = %q", got)
	}
}

func TestBuildScopeFiltersAndAliases(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.FixedZone("IST", 19800))
	board := []byte(`{
	  "entityData": {
	    "statuses": {"10202": {"statusName": "In Development"}, "10209": {"statusName": "InfoSec"}},
	    "types": {"10001": {"typeName": "Story"}, "10002": {"typeName": "Bug"}}
	  },
	  "projects": [{"id": 1, "key": "MRW", "name": "Example"}],
	  "issues": [
	    {"key": "MRW-1", "statusId": "10202", "summary": "MF new", "assignee": "acct-1", "typeId": "10001", "projectId": 1, "hidden": false,
	     "extraFields": [{"id": "customfield_10401", "label": "Delivery Team", "html": "<p>MF New</p>"}]},
	    {"key": "MRW-2", "statusId": "10202", "summary": "MF legacy", "assignee": "acct-1", "typeId": "10001", "projectId": 1, "hidden": false,
	     "extraFields": [{"id": "customfield_10401", "label": "Delivery Team", "html": "MF"}]},
	    {"key": "MRW-3", "statusId": "10202", "summary": "Other team", "assignee": "acct-1", "typeId": "10001", "projectId": 1, "hidden": false,
	     "extraFields": [{"id": "customfield_10401", "label": "Delivery Team", "html": "Other"}]},
	    {"key": "MRW-4", "statusId": "10202", "summary": "Other user", "assignee": "acct-2", "typeId": "10001", "projectId": 1, "hidden": false,
	     "extraFields": [{"id": "customfield_10401", "label": "Delivery Team", "html": "MF New"}]},
	    {"key": "MRW-5", "statusId": "10202", "hidden": true, "projectId": 1},
	    {"key": "MRW-6", "statusId": "10202", "summary": "Bug issue", "assignee": "acct-1", "typeId": "10002", "projectId": 1, "hidden": false,
	     "extraFields": [{"id": "customfield_10401", "label": "Delivery Team", "html": "MF New"}]},
	    {"key": "MRW-7", "statusId": "10202", "summary": "Detail-only team", "assignee": "acct-1", "typeId": "10001", "projectId": 1, "hidden": false}
	  ]
	}`)
	src := newFakeSource(board)
	for _, key := range []string{"MRW-1", "MRW-3", "MRW-4", "MRW-5", "MRW-7"} {
		src.issues[key] = makeScopeIssueJSON(key, "Detail summary", "In Development", "2026-12-18", "", `<div id="customfield_10401-val">MF New</div>`)
	}
	src.issues["MRW-2"] = makeScopeIssueJSON("MRW-2", "Detail summary", "In Development", "2026-12-18", "", `<div id="customfield_10401-val">MF</div>`)
	src.issues["MRW-6"] = makeScopeIssueJSON("MRW-6", "Bug", "In Development", "2026-12-18", "", "")
	opts := baseOptions(now)
	opts.Scope = Scope{
		UserAccountID:       "acct-1",
		OnlyMyIssues:        true,
		ActiveQuickFilter:   true,
		ProjectKey:          "MRW",
		IssueTypes:          []string{"Story"},
		DeliveryTeams:       []string{"MF New", "MF Legacy"},
		DeliveryTeamAliases: map[string]string{"MF": "MF Legacy"},
	}
	report, err := Build(context.Background(), src, opts)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	// MRW-1 (MF New), MRW-2 (MF alias), MRW-7 (details fallback) pass.
	// MRW-3 team mismatch, MRW-4 user mismatch, MRW-5 hidden quick-filter issue, MRW-6 type mismatch.
	if len(report.UATWindow) != 3 {
		t.Fatalf("UATWindow = %+v, want MRW-1, MRW-2, MRW-7", report.UATWindow)
	}
	for _, key := range []string{"MRW-1", "MRW-2", "MRW-7"} {
		if findIssue(report.UATWindow, key) == nil {
			t.Errorf("missing %s in UATWindow", key)
		}
	}
	if src.callCount("MRW-4") != 0 || src.callCount("MRW-5") != 0 || src.callCount("MRW-6") != 0 || src.callCount("MRW-3") != 0 {
		t.Errorf("filtered issues fetched: calls=%v", src.calls)
	}
	if report.Counts.InDevelopment != 3 {
		t.Errorf("InDevelopment count = %d, want 3", report.Counts.InDevelopment)
	}
	if report.ScopeLabel == "" || !strings.Contains(report.ScopeLabel, "only my issues") || !strings.Contains(report.ScopeLabel, "user=") {
		t.Errorf("ScopeLabel = %q", report.ScopeLabel)
	}
	if team := findIssue(report.UATWindow, "MRW-2").DeliveryTeam; team != "MF Legacy" {
		t.Errorf("delivery team label = %q, want MF Legacy", team)
	}
}

func TestBuildScopeDefersTypeIDToDetails(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	board := []byte(`{
	  "entityData": {"statuses": {"10202": {"statusName": "In Development"}}},
	  "issues": [{"key": "MRW-1", "statusId": "10202", "summary": "Type only id", "typeId": "10001", "assignee": "acct-1"}]
	}`)
	src := newFakeSource(board)
	src.issues["MRW-1"] = makeScopeIssueJSON("MRW-1", "Type only id", "In Development", "2026-12-18", "", "")
	opts := baseOptions(now)
	opts.Scope = Scope{IssueTypes: []string{"Story"}, UserAccountID: "acct-1"}
	report, err := Build(context.Background(), src, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.UATWindow) != 1 || report.UATWindow[0].Key != "MRW-1" {
		t.Fatalf("UATWindow = %+v, want MRW-1", report.UATWindow)
	}
}

func TestBuildScopeDimensionFilters(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	board := []byte(`{
	  "entityData": {"statuses": {"10202": {"statusName": "In Development"}}},
	  "issues": [
	    {"key": "MRW-1", "statusId": "10202", "summary": "Match", "typeId": "10001", "assignee": "acct-1"},
	    {"key": "MRW-2", "statusId": "10202", "summary": "Wrong feature", "typeId": "10001", "assignee": "acct-1"},
	    {"key": "MRW-3", "statusId": "10202", "summary": "Wrong category", "typeId": "10001", "assignee": "acct-1"},
	    {"key": "MRW-4", "statusId": "10202", "summary": "Wrong product", "typeId": "10001", "assignee": "acct-1"}
	  ]
	}`)
	src := newFakeSource(board)
	issue := func(key, feature, category, product string) []byte {
		dates := dateSpan("customfield_10415", "2026-12-18")
		details := `<span id="type-val">Story</span>` +
			`<div id="customfield_10338-val">` + feature + `</div>` +
			`<div id="customfield_10409-val">` + category + `</div>` +
			`<div id="customfield_10450-val">` + product + `</div>`
		people := `<span id="issue_summary_assignee_acct-1">Test User</span>`
		return makeIssueJSONPanels(key, key, "In Development", dates, details, people)
	}
	src.issues["MRW-1"] = issue("MRW-1", "MF", "Technical Improvements", "MF-FI")
	src.issues["MRW-2"] = issue("MRW-2", "Other", "Technical Improvements", "MF-FI")
	src.issues["MRW-3"] = issue("MRW-3", "MF", "Defect", "MF-FI")
	src.issues["MRW-4"] = issue("MRW-4", "MF", "Technical Improvements", "Other")
	opts := baseOptions(now)
	opts.Scope = Scope{
		BusinessFeatures:  []string{"MF"},
		RequestCategories: []string{"Technical Improvements"},
		Products:          []string{"MF-FI"},
	}
	report, err := Build(context.Background(), src, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.UATWindow) != 1 || report.UATWindow[0].Key != "MRW-1" {
		t.Fatalf("UATWindow = %+v, want only MRW-1", report.UATWindow)
	}
	if report.Counts.InDevelopment != 1 {
		t.Fatalf("InDevelopment = %d, want 1", report.Counts.InDevelopment)
	}
}

func TestBuildBoardSectionScopeFilteringAndDetailsFailure(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	board := []byte(`{
	  "entityData": {
	    "statuses": {
	      "10202": {"statusName": "In Development"},
	      "10209": {"statusName": "InfoSec"},
	      "10212": {"statusName": "UAT Sign-Off"}
	    }
	  },
	  "issues": [
	    {"key": "MRW-1", "statusId": "10209", "summary": "InfoSec MF New", "typeId": "10001", "assignee": "acct-1"},
	    {"key": "MRW-2", "statusId": "10209", "summary": "InfoSec MF legacy", "typeId": "10001", "assignee": "acct-1"},
	    {"key": "MRW-3", "statusId": "10212", "summary": "Signoff MF New", "typeId": "10001", "assignee": "acct-1"},
	    {"key": "MRW-4", "statusId": "10212", "summary": "Signoff broken", "typeId": "10001", "assignee": "acct-1"}
	  ]
	}`)
	src := newFakeSource(board)
	add := func(key, summary, status, team, actual, signoff string) {
		dates := dateSpan("customfield_10420", actual) + dateSpan("customfield_10421", signoff)
		details := `<span id="type-val">Story</span><div id="customfield_10401-val">` + team + `</div>`
		people := `<div id="assignee-val"><span id="issue_summary_assignee_acct-1">Test User</span></div>`
		src.issues[key] = makeIssueJSONPanels(key, summary, status, dates, details, people)
	}
	add("MRW-1", "InfoSec MF New", "InfoSec", "MF New", "2026-10-24", "2026-10-20")
	add("MRW-2", "InfoSec MF legacy", "InfoSec", "MF", "2026-10-24", "2026-10-20")
	add("MRW-3", "Signoff MF New", "UAT Sign-Off", "MF New", "2026-10-26", "2026-10-21")
	src.issueErrs["MRW-4"] = errors.New("details unavailable")
	opts := baseOptions(now)
	opts.Scope = Scope{DeliveryTeams: []string{"MF New"}}
	report, err := Build(context.Background(), src, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.InfoSec) != 1 || report.InfoSec[0].Key != "MRW-1" {
		t.Fatalf("InfoSec = %+v", report.InfoSec)
	}
	if len(report.UATSignOff) != 1 || report.UATSignOff[0].Key != "MRW-3" {
		t.Fatalf("UATSignOff = %+v", report.UATSignOff)
	}
	if len(report.FetchFailed) != 1 || report.FetchFailed[0].Key != "MRW-4" {
		t.Fatalf("FetchFailed = %+v", report.FetchFailed)
	}
	if report.Counts.InfoSec != 1 || report.Counts.UATSignOff != 1 || report.Counts.FetchFailed != 1 || report.Counts.Total != 2 {
		t.Fatalf("counts = %+v", report.Counts)
	}
	if findIssue(report.AllIssues, "MRW-4") != nil {
		t.Fatalf("unverified failed issue leaked into AllIssues: %+v", report.AllIssues)
	}
	info := report.InfoSec[0]
	if info.ActualUAT != "2026-10-24" || info.InfoSecSignOffDate != "2026-10-20" ||
		info.AssigneeName != "Test User" || info.DeliveryTeam != "MF New" {
		t.Fatalf("InfoSec details = %+v", info)
	}
}

func TestBuildPropagatesActualUAT(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	board := []byte(`{
	  "entityData": {"statuses": {"10202": {"statusName": "In Development"}}},
	  "issues": [{"key": "MRW-1", "statusId": "10202", "summary": "Actual", "typeId": "10001"}]
	}`)
	src := newFakeSource(board)
	dates := dateSpan("customfield_10415", "2026-12-18") + dateSpan("customfield_10420", "2026-12-20")
	src.issues["MRW-1"] = makeIssueJSON("MRW-1", "Actual", "In Development", dates, "")
	report, err := Build(context.Background(), src, baseOptions(now))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.UATWindow) != 1 || report.UATWindow[0].ActualUAT != "2026-12-20" {
		t.Fatalf("UATWindow = %+v", report.UATWindow)
	}
}

func TestScopeLabelAndAliasDeterminism(t *testing.T) {
	if got := scopeLabel(Scope{UserDisplayName: "Alice"}); got != "" {
		t.Fatalf("display-name-only scope label = %q, want empty", got)
	}
	if got := scopeLabel(Scope{ActiveQuickFilter: true}); got != "quick filter" {
		t.Fatalf("quick filter scope label = %q", got)
	}
	if got := scopeLabel(Scope{UserAccountID: "123", UserDisplayName: "Alice", OnlyMyIssues: true}); got != "user=Alice (123); only my issues" {
		t.Fatalf("scope label = %q", got)
	}
	aliases := map[string]string{"MF": "MF Legacy", "mf": "Other"}
	if !matchAliased("MF", []string{"MF Legacy"}, aliases) {
		t.Fatal("matchAliased should match any matching alias label")
	}
	if got := deliveryTeamLabel("MF", aliases); got != "MF Legacy" {
		t.Fatalf("deliveryTeamLabel = %q, want deterministic MF Legacy", got)
	}
}

func TestBuildOnlyMyIssuesSkipsHidden(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	board := []byte(`{
	  "entityData": {"statuses": {"10202": {"statusName": "In Development"}}},
	  "issues": [
	    {"key": "MRW-1", "statusId": "10202", "summary": "Visible", "hidden": false},
	    {"key": "MRW-2", "statusId": "10202", "hidden": true}
	  ]
	}`)
	src := newFakeSource(board)
	src.issues["MRW-1"] = makeIssueJSON("MRW-1", "Visible", "In Development", dateSpan("customfield_10415", "2026-12-18"), "")
	opts := baseOptions(now)
	opts.Scope = Scope{OnlyMyIssues: true, ActiveQuickFilter: true}
	report, err := Build(context.Background(), src, opts)
	if err != nil {
		t.Fatal(err)
	}
	if report.Counts.InDevelopment != 1 || len(report.UATWindow) != 1 || report.UATWindow[0].Key != "MRW-1" {
		t.Fatalf("report = %+v", report)
	}
}
