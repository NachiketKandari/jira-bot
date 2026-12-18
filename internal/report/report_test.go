package report

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"jira-automation/internal/uat"
)

func sampleReport() *uat.Report {
	return &uat.Report{
		Title:       "Daily UAT Checker",
		GeneratedAt: time.Date(2026, 12, 17, 16, 30, 0, 0, time.FixedZone("IST", 19800)),
		Today:       "2026-12-17",
		WindowStart: "2026-12-18",
		WindowEnd:   "2026-12-18",
		WindowLabel: "Tomorrow: Fri 18 Dec 2026",
		ScopeLabel:  "user=Alice <team> & only my issues",
		BaseURL:     "https://jira.example.test",
		UATMiss: []uat.ReportIssue{
			{
				Key:             "MRW-99",
				Summary:         `<script>alert("xss")</script> overdue issue`,
				AssigneeName:    "Alice <dev>",
				Status:          "In Development",
				PlannedUAT:      "2026-12-10",
				EffectiveUAT:    "2026-12-10",
				EffectiveSource: "planned",
				HasEffective:    true,
				DeltaDays:       -7,
				JiraURL:         "https://jira.example.test/browse/MRW-99",
				Notes:           []string{`invalid <b>raw</b> date`},
			},
		},
		DueToday: []uat.ReportIssue{
			{
				Key:             "MRW-101",
				Summary:         "Due today issue",
				Assignee:        "user-123",
				Status:          "In Development",
				PlannedUAT:      "2026-12-17",
				EffectiveUAT:    "2026-12-17",
				EffectiveSource: "planned",
				HasEffective:    true,
				DeltaDays:       0,
				JiraURL:         "https://jira.example.test/browse/MRW-101",
			},
		},
		UATWindow: []uat.ReportIssue{
			{
				Key:             "MRW-106",
				Summary:         "Amended wins & <unsafe>",
				AssigneeName:    "Bob",
				Status:          "In Development",
				PlannedUAT:      "2026-12-17",
				AmendedUAT:      "2026-12-18",
				ActualUAT:       "2026-12-20",
				EffectiveUAT:    "2026-12-18",
				EffectiveSource: "amended",
				HasEffective:    true,
				DeltaDays:       1,
				JiraURL:         "https://jira.example.test/browse/MRW-106",
			},
		},
		NoUATDate: []uat.ReportIssue{
			{
				Key:     "MRW-104",
				Summary: "No dates",
				Status:  "In Development",
				JiraURL: "https://jira.example.test/browse/MRW-104",
			},
		},
		InfoSec: []uat.ReportIssue{
			{
				Key:                "MRW-107",
				Summary:            "",
				AssigneeName:       "Dev One",
				Status:             "InfoSec",
				ActualUAT:          "2026-10-24",
				InfoSecSignOffDate: "2026-10-20",
				JiraURL:            "https://jira.example.test/browse/MRW-107",
			},
		},
		UATSignOff: []uat.ReportIssue{
			{
				Key:                "MRW-108",
				Summary:            "Ready to sign off",
				AssigneeName:       "Dev Two",
				Status:             "UAT Sign-Off",
				ActualUAT:          "2026-10-26",
				InfoSecSignOffDate: "2026-10-21",
				JiraURL:            "https://jira.example.test/browse/MRW-108",
			},
		},
		AllIssues: []uat.ReportIssue{
			{
				Key:              "MRW-99",
				Summary:          `<script>alert("xss")</script> overdue issue`,
				AssigneeName:     "Alice <dev>",
				Status:           "In Development",
				Stage:            "in_development",
				IssueType:        "Story",
				Priority:         "High",
				StoryPoints:      "8",
				Sprint:           "Sprint 73",
				PlannedDevEffort: "16",
				PlannedQAEffort:  "8",
				PlannedEffort:    "24",
				DoneEffort:       "10",
				EffortDelta:      "+14",
				DeliveryTeam:     "MF New",
				Epic:             "EPIC-1",
				BusinessFeature:  "MF",
				RequestCategory:  "Technical Improvements",
				Product:          "MF-FI",
				PlannedUAT:       "2026-12-10",
				EffectiveUAT:     "2026-12-10",
				EffectiveSource:  "planned",
				HasEffective:     true,
				DeltaDays:        -7,
				JiraURL:          "https://jira.example.test/browse/MRW-99",
				Notes:            []string{`invalid <b>raw</b> date`},
			},
			{
				Key:           "MRW-107",
				Summary:       "",
				AssigneeName:  "Dev One",
				Status:        "InfoSec",
				Stage:         "infosec",
				IssueType:     "Bug",
				Sprint:        "Sprint 73",
				PlannedEffort: "8",
				DoneEffort:    "12",
				DeliveryTeam:  "MF Legacy",
				ActualUAT:     "2026-10-24",
				JiraURL:       "https://jira.example.test/browse/MRW-107",
			},
			{
				Key:          "MRW-109",
				Summary:      "Done issue",
				AssigneeName: "Dev Two",
				Status:       "Done",
				Stage:        "other",
				Sprint:       "Sprint 72",
				DeliveryTeam: "Core",
				JiraURL:      "https://jira.example.test/browse/MRW-109",
			},
			{
				Key:          "MRW-101",
				Summary:      "Due today issue",
				Assignee:     "user-123",
				Status:       "In Development",
				Stage:        "in_development",
				PlannedUAT:   "2026-12-17",
				EffectiveUAT: "2026-12-17",
				HasEffective: true,
				DeltaDays:    0,
				JiraURL:      "https://jira.example.test/browse/MRW-101",
			},
			{
				Key:             "MRW-106",
				Summary:         "Amended wins & <unsafe>",
				AssigneeName:    "Bob",
				Status:          "In Development",
				Stage:           "in_development",
				PlannedUAT:      "2026-12-17",
				AmendedUAT:      "2026-12-18",
				ActualUAT:       "2026-12-20",
				EffectiveUAT:    "2026-12-18",
				EffectiveSource: "amended",
				HasEffective:    true,
				DeltaDays:       1,
				JiraURL:         "https://jira.example.test/browse/MRW-106",
			},
			{
				Key:          "MRW-105",
				Summary:      "Broken <issue>",
				AssigneeName: "Fix Dev",
				Status:       "In Development",
				Stage:        "in_development",
				JiraURL:      "https://jira.example.test/browse/MRW-105",
			},
			{
				Key:     "MRW-104",
				Summary: "No dates",
				Status:  "In Development",
				Stage:   "in_development",
				JiraURL: "https://jira.example.test/browse/MRW-104",
			},
		},
		StatusCounts: []uat.StatusCount{
			{Status: "In Development", Count: 3},
			{Status: "InfoSec", Count: 1},
			{Status: "Done", Count: 1},
		},
		TeamCounts: []uat.TeamCount{
			{Team: "MF New", Total: 4, InDevelopment: 3, InfoSec: 1},
			{Team: "MF Legacy", Total: 1, InfoSec: 1},
			{Team: "Core", Total: 1, Other: 1},
		},
		Sprints: []uat.SprintSummary{
			{ID: 1496, Name: "Sprint 72", State: "CLOSED", StartDate: "2026-11-23", EndDate: "2026-12-06", IssueCount: 1},
			{ID: 1497, Name: "Sprint 73", State: "ACTIVE", StartDate: "2026-12-07", EndDate: "2026-12-20", IssueCount: 2},
		},
		NoSprintCount: 4,
		FetchFailed: []uat.FetchFailure{
			{Key: "MRW-105", Summary: "Broken <issue>", AssigneeName: "Fix Dev", Error: "boom & failed"},
		},
		Warnings: []string{"Board may be truncated: returned 100 issues, issue_limit is 100"},
		Counts: uat.SummaryCounts{
			Total:         7,
			InDevelopment: 9,
			UATMiss:       1,
			DueToday:      1,
			UATWindow:     1,
			FutureUAT:     1,
			NoUATDate:     1,
			InfoSec:       1,
			UATSignOff:    1,
			FetchFailed:   1,
		},
	}
}

func TestRenderContainsSectionsAndEscapes(t *testing.T) {
	out, err := Render(sampleReport())
	if err != nil {
		t.Fatalf("Render error: %v", err)
	}
	html := string(out)

	mustContain := []string{
		"Daily UAT Checker",
		"Thu 17 Dec 2026, 16:30 IST",
		"Tomorrow: Fri 18 Dec 2026",
		"All Scoped Issues",
		"UAT Miss",
		"Going to be UAT miss — Due Today",
		"Going to be UAT miss — UAT Window (tomorrow / weekend + Monday)",
		"Future UAT (In Development)",
		"No UAT Date (In Development)",
		"InfoSec — Sign-off Required",
		"UAT Sign-Off",
		"Fetch Failed",
		"Manager Breakdown",
		"Status Breakdown",
		"Delivery Team Breakdown",
		"Case Overview",
		"New (Not Accepted)",
		"Accepted (Not In Development)",
		"Sprint Calendar",
		"All Jira sprints and issue counts",
		`data-sprint-select="Sprint 73"`,
		`data-sprint-select="Sprint 72"`,
		`data-sprint-select="—"`,
		`sprint-card-active`,
		`data-sprint-count="Sprint 73"`,
		`data-sprint-count="—"`,
		"Day 11 of 14",
		"Completed",
		"No sprint",
		`data-sprint-all`,
		`setSprintFilter`,
		"Planned vs Done Work",
		"Planned Dev Hours",
		"Planned Total Hours",
		"Done Hours",
		"Hours Remaining / Overdone",
		"14 hrs remaining",
		"4 hrs overdone",
		"effort-overdone",
		"effort-remaining",
		"Planned vs Done by Developer",
		"Planned Hours",
		`data-effort-sum="dev"`,
		`data-effort-sum="planned"`,
		`data-dev-effort-dev="Alice &lt;dev&gt;"`,
		`data-dev-effort-planned="Alice &lt;dev&gt;"`,
		`data-card-dimension="breakdowns"`,
		`data-summary-section="uat-miss"`,
		"Reset card filter",
		"Showing",
		"Cases by Developer",
		"Per team member issue counts by case bucket",
		"Overdue UAT",
		"Avg Δ UAT (days)",
		`data-count-case="new"`,
		`data-count-case="accepted"`,
		`data-dev-bucket="new"`,
		`data-dev-bucket="accepted"`,
		`data-dev-overdue="Alice &lt;dev&gt;"`,
		`data-dev-avg-delta="Alice &lt;dev&gt;"`,
		"Filter this card:",
		`data-card-dimension="all-issues"`,
		`data-card-reset="uat-miss"`,
		"document.querySelectorAll('.card-filter-dimension')",
		"data-global-show",
		`<details class="report-section" id="all-issues">`,
		`<details class="report-section" id="breakdowns">`,
		`<details class="report-section" id="uat-miss">`,
		`Sections start collapsed for a compact overview.`,
		`id="sections-expand-all"`,
		`id="sections-collapse-all"`,
		`id="filter-reset"`,
		`id="filter-result-count"`,
		`data-filter-status="assignee"`,
		`data-dev-total="Alice &lt;dev&gt;"`,
		`data-dev-count="Alice &lt;dev&gt;"`,
		`data-dev-bucket="in_development"`,
		"beforeprint",
		"InfoSec Status",
		`<th scope="col">Key</th>`,
		`<th scope="col">Summary</th>`,
		`<th scope="col">Developer</th>`,
		`<th scope="col">Issue Type</th>`,
		`<th scope="col">Priority</th>`,
		`<th scope="col">Story Points</th>`,
		`<th scope="col">Delivery Team</th>`,
		`<th scope="col">Epic</th>`,
		`<th scope="col">Planned UAT</th>`,
		`<th scope="col">Actual UAT Date</th>`,
		`<th scope="col">InfoSec Status</th>`,
		`<th scope="col">InfoSec Sign-Off Date</th>`,
		`<th scope="col">Effective UAT</th>`,
		"Scope: <strong>user=Alice &lt;team&gt; &amp; only my issues</strong>",
		`<td class="date">2026-12-20</td>`,
		`<td class="date">2026-10-24</td>`,
		`<td class="date">2026-10-20</td>`,
		`<td class="date">2026-10-21</td>`,
		`<td class="assignee">Alice &lt;dev&gt;</td>`,
		`<td class="assignee">user-123</td>`,
		`<td class="assignee">Fix Dev</td>`,
		`<td>MF New</td>`,
		`<td>MF Legacy</td>`,
		`id="report-filters"`,
		`class="filter-option"`,
		`class="filter-checkbox" data-filter="assignee" value="Alice &lt;dev&gt;" checked`,
		`class="filter-checkbox" data-filter="assignee" value="user-123" checked`,
		`class="filter-checkbox" data-filter="assignee" value="Fix Dev" checked`,
		`class="filter-checkbox" data-filter="assignee" value="—" checked`,
		`class="filter-checkbox" data-filter="team" value="MF New" checked`,
		`class="filter-checkbox" data-filter="status" value="Done" checked`,
		`class="filter-checkbox" data-filter="sprint" value="Sprint 73" checked`,
		`class="filter-checkbox" data-filter="sprint" value="—" checked`,
		`class="filter-checkbox" data-filter="type" value="Story" checked`,
		`class="filter-checkbox" data-filter="priority" value="High" checked`,
		`class="filter-checkbox" data-filter="feature" value="MF" checked`,
		`class="filter-checkbox" data-filter="category" value="Technical Improvements" checked`,
		`class="filter-checkbox" data-filter="product" value="MF-FI" checked`,
		"<span>Unassigned</span>",
		`id="filter-print-summary"`,
		"Object.create(null)",
		`data-assignee="Alice &lt;dev&gt;"`,
		`data-assignee="Fix Dev"`,
		`data-team="MF New"`,
		`data-status="In Development"`,
		`data-sprint="Sprint 73"`,
		`data-sprint="—"`,
		`<th scope="col">Sprint</th>`,
		`<td class="sprint">Sprint 73</td>`,
		`<td class="sprint">No sprint</td>`,
		`data-stage="in_development"`,
		`data-priority="High"`,
		`<td>High</td>`,
		`<td>8</td>`,
		`data-count-section="uat-miss"`,
		`data-count-section="all-issues"`,
		`data-count-stage="in_development"`,
		`data-count-status="In Development"`,
		`data-team-count="MF New"`,
		`data-team-stage="total"`,
		`data-search="MRW-99`,
		`data-search="MRW-105`,
		"row.getAttribute('data-search')",
		"tr[data-assignee]",
		"No issues match selected filters",
		`<th scope="col">Delta</th>`,
		"effortOutcome",
		"effort-card-overdone",
		"hrs overdone",
		"Overdue 7d",
		"Due today",
		"Tomorrow",
		`rel="noopener noreferrer"`,
		"Board may be truncated",
		"— (summary not loaded)",
		"badge-amended",
		"badge-planned",
	}
	for _, want := range mustContain {
		if !strings.Contains(html, want) {
			t.Errorf("rendered report missing %q", want)
		}
	}

	forbidden := []string{
		`<script>alert`,
		`<script src=`,
		`<link rel="stylesheet"`,
		`<b>raw</b>`,
		`<team>`,
		`<dev>`,
		`Open in Jira`,
		`Broken <issue>`,
		`boom & failed`,
		`Hours Δ`,
		`transition: all`,
		`data-filter-group="assignee" open>`,
	}
	sectionIDs := []string{
		"breakdowns", "all-issues", "uat-miss", "due-today", "uat-window",
		"future-uat", "no-uat-date", "infosec", "uat-sign-off", "fetch-failed",
	}
	for _, id := range sectionIDs {
		closed := `<details class="report-section" id="` + id + `">`
		open := `<details class="report-section" id="` + id + `" open>`
		if !strings.Contains(html, closed) {
			t.Errorf("report section %q should start collapsed", id)
		}
		if strings.Contains(html, open) {
			t.Errorf("report section %q should not start expanded", id)
		}
	}
	for _, bad := range forbidden {
		if strings.Contains(html, bad) {
			t.Errorf("rendered report contains unescaped/forbidden %q", bad)
		}
	}
	if got := strings.Count(html, `class="card-filter"`); got != 10 {
		t.Errorf("localized card filter count = %d, want 10", got)
	}
	if !strings.Contains(html, "&lt;script&gt;alert") {
		t.Error("expected escaped script tag from summary")
	}
	if !strings.Contains(html, "boom &amp; failed") {
		t.Error("expected escaped ampersand in error")
	}
}

func TestAssigneeOptions(t *testing.T) {
	r := &uat.Report{
		UATMiss: []uat.ReportIssue{
			{AssigneeName: "Bob"},
			{Assignee: "acct-1"},
			{AssigneeName: " Bob "},
			{},
		},
		DueToday:    []uat.ReportIssue{{AssigneeName: "constructor"}},
		UATWindow:   []uat.ReportIssue{{AssigneeName: "Alice"}},
		InfoSec:     []uat.ReportIssue{{AssigneeName: "Alice"}},
		UATSignOff:  []uat.ReportIssue{{AssigneeName: "Bob"}},
		FetchFailed: []uat.FetchFailure{{AssigneeName: "Bob"}},
	}
	got := assigneeOptions(r)
	want := []assigneeOption{
		{Value: "acct-1", Label: "acct-1", Count: 1},
		{Value: "Alice", Label: "Alice", Count: 2},
		{Value: "Bob", Label: "Bob", Count: 4},
		{Value: "constructor", Label: "constructor", Count: 1},
		{Value: "—", Label: "Unassigned", Count: 1},
	}
	if len(got) != len(want) {
		t.Fatalf("options = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("option %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if got := assigneeOptions(nil); got != nil {
		t.Fatalf("nil report options = %+v, want nil", got)
	}
}

func TestFilterGroupsFromAllIssues(t *testing.T) {
	r := &uat.Report{AllIssues: []uat.ReportIssue{
		{AssigneeName: "Bob", Status: "In Development", IssueType: "Story", Priority: "High", DeliveryTeam: "MF New", BusinessFeature: "MF", RequestCategory: "Tech", Product: "MF-FI"},
		{AssigneeName: "Bob", Status: "IN UAT", IssueType: "Bug", Priority: "Low", DeliveryTeam: "MF Legacy", BusinessFeature: "MF", RequestCategory: "Tech", Product: "MF-FI"},
		{Status: "Done"},
	}}
	groups := filterGroups(r)
	if len(groups) != 8 {
		t.Fatalf("groups = %d, want 8: %+v", len(groups), groups)
	}
	byKey := map[string]filterGroup{}
	for _, g := range groups {
		byKey[g.Key] = g
	}
	check := func(key string, want map[string]int) {
		t.Helper()
		g := byKey[key]
		if len(g.Options) != len(want) {
			t.Fatalf("%s options = %+v, want %v", key, g.Options, want)
		}
		for _, opt := range g.Options {
			if want[opt.Value] != opt.Count {
				t.Errorf("%s option %q count = %d, want %d", key, opt.Value, opt.Count, want[opt.Value])
			}
		}
	}
	check("assignee", map[string]int{"Bob": 2, "—": 1})
	check("team", map[string]int{"MF New": 1, "MF Legacy": 1, "—": 1})
	check("status", map[string]int{"In Development": 1, "IN UAT": 1, "Done": 1})
	check("type", map[string]int{"Story": 1, "Bug": 1, "—": 1})
	check("priority", map[string]int{"High": 1, "Low": 1, "—": 1})
	check("feature", map[string]int{"MF": 2, "—": 1})
	check("category", map[string]int{"Tech": 2, "—": 1})
	check("product", map[string]int{"MF-FI": 2, "—": 1})
	if got := filterGroups(nil); got != nil {
		t.Fatalf("nil report groups = %+v, want nil", got)
	}
}

func TestDeveloperCountsAndStatusColumns(t *testing.T) {
	r := &uat.Report{
		StatusCounts: []uat.StatusCount{
			{Status: "In Development", Count: 2},
			{Status: "Accepted", Count: 1},
			{Status: "New", Count: 1},
		},
		AllIssues: []uat.ReportIssue{
			{AssigneeName: "Bob", Status: "In Development", HasEffective: true, DeltaDays: -2},
			{AssigneeName: "Bob", Status: "New"},
			{AssigneeName: "Alice", Status: "In Development", HasEffective: true, DeltaDays: 0},
			{Status: "Accepted", HasEffective: true, DeltaDays: 3},
		},
	}
	cols := statusColumns(r)
	if len(cols) != len(knownCaseBuckets) {
		t.Fatalf("statusColumns len = %d, want %d", len(cols), len(knownCaseBuckets))
	}
	byKey := map[string]caseBucket{}
	for _, col := range cols {
		byKey[col.Key] = col
	}
	if byKey["new"].Label != "New (Not Accepted)" || byKey["new"].Count != 1 {
		t.Errorf("new bucket = %+v", byKey["new"])
	}
	if byKey["accepted"].Label != "Accepted (Not In Development)" || byKey["accepted"].Count != 1 {
		t.Errorf("accepted bucket = %+v", byKey["accepted"])
	}
	if byKey["in_development"].Count != 2 {
		t.Errorf("in_development bucket = %+v", byKey["in_development"])
	}

	devs := developerCounts(r)
	if len(devs) != 3 {
		t.Fatalf("developerCounts = %+v, want 3 developers", devs)
	}
	if devs[0].Value != "Bob" || devs[0].Label != "Bob" || devs[0].Total != 2 ||
		devs[0].Counts["in_development"] != 1 || devs[0].Counts["new"] != 1 ||
		devs[0].Overdue != 1 || devs[0].DueToday != 0 || devs[0].DeltaCount != 1 || devs[0].DeltaSum != -2 {
		t.Errorf("first developer count = %+v", devs[0])
	}
	if devs[0].Label != "Bob" || averageDelta(devs[0]) != "-2.0 d" {
		t.Errorf("bob averageDelta = %q", averageDelta(devs[0]))
	}
	if devs[1].Value != "Alice" || devs[1].Total != 1 || devs[1].Counts["in_development"] != 1 ||
		devs[1].DueToday != 1 || averageDelta(devs[1]) != "+0.0 d" {
		t.Errorf("second developer count = %+v", devs[1])
	}
	if devs[2].Value != "—" || devs[2].Label != "Unassigned" || devs[2].Counts["accepted"] != 1 ||
		devs[2].DeltaCount != 1 || devs[2].DeltaSum != 3 {
		t.Errorf("unassigned developer count = %+v", devs[2])
	}

	// Unknown statuses append as explicit buckets and case keys are stable.
	fallback := &uat.Report{AllIssues: []uat.ReportIssue{
		{AssigneeName: "Alice", Status: "New"},
		{AssigneeName: "Alice", Status: "Custom Review"},
	}}
	fcols := statusColumns(fallback)
	if len(fcols) != len(knownCaseBuckets)+1 || fcols[len(knownCaseBuckets)].Label != "Custom Review" ||
		fcols[len(knownCaseBuckets)].Key != "other:custom review" {
		t.Errorf("fallback statusColumns = %+v", fcols)
	}
	if got := caseKeyForStatus("  in   development "); got != "in_development" {
		t.Errorf("caseKeyForStatus normalization = %q", got)
	}
	if got := statusColumns(nil); got != nil {
		t.Errorf("nil statusColumns = %v", got)
	}
	if got := developerCounts(nil); got != nil {
		t.Errorf("nil developerCounts = %v", got)
	}
	if got := caseBuckets(nil); got != nil {
		t.Errorf("nil caseBuckets = %v", got)
	}
}

func TestEffortSummaryAndDeveloperEffort(t *testing.T) {
	r := &uat.Report{AllIssues: []uat.ReportIssue{
		{AssigneeName: "Alice", PlannedDevEffort: "16h", PlannedQAEffort: "4", PlannedEffort: "20", DoneEffort: "12.5"},
		{AssigneeName: "Alice", PlannedDevEffort: "4", PlannedQAEffort: "", PlannedEffort: "", DoneEffort: "2"},
		{AssigneeName: "Bob", PlannedDevEffort: "10", PlannedQAEffort: "2", PlannedEffort: "12"},
		{Status: "New"},
	}}
	sum := effortSummary(r)
	if sum.PlannedDev != "30" || sum.PlannedQA != "6" || sum.Planned != "32" || sum.Done != "14.5" ||
		sum.Delta != "17.5 hrs remaining" || sum.DeltaClass != "effort-remaining" {
		t.Fatalf("effortSummary = %+v", sum)
	}
	devs := developerEffortCounts(r)
	if len(devs) != 3 {
		t.Fatalf("developerEffortCounts = %+v", devs)
	}
	if devs[0].Label != "Alice" || devs[0].Issues != 2 || devs[0].PlannedDev != "20" || devs[0].PlannedQA != "4" ||
		devs[0].Planned != "20" || devs[0].Done != "14.5" || devs[0].Delta != "5.5 hrs remaining" ||
		devs[0].DeltaClass != "effort-remaining" {
		t.Errorf("Alice effort = %+v", devs[0])
	}
	if devs[1].Label != "Bob" || devs[1].Issues != 1 || devs[1].PlannedDev != "10" || devs[1].PlannedQA != "2" ||
		devs[1].Planned != "12" || devs[1].Done != "—" || devs[1].Delta != "—" || devs[1].DeltaClass != "" {
		t.Errorf("Bob effort = %+v", devs[1])
	}
	if devs[2].Label != "Unassigned" || devs[2].Planned != "—" {
		t.Errorf("unassigned effort = %+v", devs[2])
	}
	over := &uat.Report{AllIssues: []uat.ReportIssue{
		{AssigneeName: "Cara", PlannedEffort: "8", DoneEffort: "12"},
	}}
	overSum := effortSummary(over)
	if overSum.Delta != "4 hrs overdone" || overSum.DeltaClass != "effort-overdone" {
		t.Errorf("overdone effortSummary = %+v", overSum)
	}
	overDevs := developerEffortCounts(over)
	if len(overDevs) != 1 || overDevs[0].Delta != "4 hrs overdone" || overDevs[0].DeltaClass != "effort-overdone" {
		t.Errorf("overdone developerEffortCounts = %+v", overDevs)
	}
	for _, tc := range []struct {
		delta float64
		text  string
		class string
	}{
		{delta: 2, text: "2 hrs remaining", class: "effort-remaining"},
		{delta: 1, text: "1 hr remaining", class: "effort-remaining"},
		{delta: 0, text: "On plan", class: "effort-on-plan"},
		{delta: -1, text: "1 hr overdone", class: "effort-overdone"},
		{delta: -3.5, text: "3.5 hrs overdone", class: "effort-overdone"},
	} {
		text, class := effortOutcome(tc.delta)
		if text != tc.text || class != tc.class {
			t.Errorf("effortOutcome(%v) = %q, %q; want %q, %q", tc.delta, text, class, tc.text, tc.class)
		}
	}
	if got := effortOutcomeText(uat.ReportIssue{PlannedEffort: "8", DoneEffort: "12"}); got != "4 hrs overdone" {
		t.Errorf("effortOutcomeText overdone = %q", got)
	}
	if got := effortOutcomeClass(uat.ReportIssue{PlannedEffort: "8"}); got != "" {
		t.Errorf("effortOutcomeClass missing done = %q", got)
	}
	if got := effortSummary(nil); got.Planned != "—" || got.Delta != "—" || got.DeltaClass != "" {
		t.Errorf("nil effortSummary = %+v", got)
	}
	if got := developerEffortCounts(nil); got != nil {
		t.Errorf("nil developerEffortCounts = %+v", got)
	}
	if v, ok := parseReportNumber("1,234.50 hrs"); !ok || v != 1234.5 {
		t.Errorf("parseReportNumber = %v, %v", v, ok)
	}
	if _, ok := parseReportNumber("n/a"); ok {
		t.Error("parseReportNumber should reject non-numeric")
	}
	if got := effortNumber("16h"); got != "16" {
		t.Errorf("effortNumber(16h) = %q", got)
	}
	if got := effortNumber("1,234.5"); got != "1234.5" {
		t.Errorf("effortNumber(1,234.5) = %q", got)
	}
	if got := effortNumber("n/a"); got != "" {
		t.Errorf("effortNumber(n/a) = %q", got)
	}
}

func TestFilterGroupsOmitUnsetDimensions(t *testing.T) {
	r := &uat.Report{AllIssues: []uat.ReportIssue{{Status: "In Development"}}}
	groups := filterGroups(r)
	got := map[string]bool{}
	for _, g := range groups {
		got[g.Key] = true
	}
	if len(groups) != 2 || !got["assignee"] || !got["status"] {
		t.Fatalf("groups = %+v, want only assignee and status", groups)
	}
}

func TestSprintOverviewHelpers(t *testing.T) {
	active := uat.SprintSummary{Name: "Sprint 73", State: "ACTIVE", StartDate: "2026-12-07", EndDate: "2026-12-20"}
	if got := sprintStateLabel("ACTIVE"); got != "Active" {
		t.Errorf("sprintStateLabel(ACTIVE) = %q", got)
	}
	if got := sprintStateLabel("CLOSED"); got != "Completed" {
		t.Errorf("sprintStateLabel(CLOSED) = %q", got)
	}
	if got := sprintStateClass("FUTURE"); got != "future" {
		t.Errorf("sprintStateClass(FUTURE) = %q", got)
	}
	if got := sprintDateRange(active); got != "07 Dec – 20 Dec 2026" {
		t.Errorf("sprintDateRange = %q", got)
	}
	if got := sprintDateRange(uat.SprintSummary{StartDate: "2026-12-30", EndDate: "2027-01-12"}); got != "30 Dec 2026 – 12 Jan 2027" {
		t.Errorf("cross-year sprintDateRange = %q", got)
	}
	if got := sprintDateRange(uat.SprintSummary{}); got != "Dates unavailable" {
		t.Errorf("empty sprintDateRange = %q", got)
	}
	if got := sprintProgress(active, "2026-12-17"); got != 78 {
		t.Errorf("sprintProgress = %d, want 78", got)
	}
	if got := sprintProgressLabel(active, "2026-12-17"); got != "Day 11 of 14" {
		t.Errorf("sprintProgressLabel = %q", got)
	}
	if got := sprintProgressLabel(active, "2026-12-05"); got != "Starts in 2 days" {
		t.Errorf("future sprintProgressLabel = %q", got)
	}
	if got := sprintProgressLabel(uat.SprintSummary{State: "CLOSED", StartDate: "2026-11-23", EndDate: "2026-12-06"}, "2026-12-17"); got != "Completed" {
		t.Errorf("closed sprintProgressLabel = %q", got)
	}
	if got := sprintProgress(uat.SprintSummary{State: "CLOSED", StartDate: "2026-11-23", EndDate: "2026-12-06"}, "2026-12-17"); got != 100 {
		t.Errorf("closed sprintProgress = %d", got)
	}
	if got := sprintDisplay(""); got != "No sprint" {
		t.Errorf("sprintDisplay empty = %q", got)
	}
	if got := sprintDisplay("Sprint 73"); got != "Sprint 73" {
		t.Errorf("sprintDisplay = %q", got)
	}
}

func TestFilterGroupsSprintDimension(t *testing.T) {
	r := &uat.Report{AllIssues: []uat.ReportIssue{
		{Status: "In Development", Sprint: "Sprint 73"},
		{Status: "In Development", Sprint: "Sprint 72"},
		{Status: "Done"},
	}}
	groups := filterGroups(r)
	var sprintGroup *filterGroup
	for i := range groups {
		if groups[i].Key == "sprint" {
			sprintGroup = &groups[i]
		}
	}
	if sprintGroup == nil {
		t.Fatalf("sprint filter group missing: %+v", groups)
	}
	if sprintGroup.Label != "Sprint" || len(sprintGroup.Options) != 3 {
		t.Fatalf("sprint group = %+v", sprintGroup)
	}
	labels := map[string]assigneeOption{}
	for _, opt := range sprintGroup.Options {
		labels[opt.Value] = opt
	}
	if labels["Sprint 73"].Count != 1 || labels["Sprint 72"].Count != 1 || labels["—"].Label != "No sprint" || labels["—"].Count != 1 {
		t.Errorf("sprint options = %+v", sprintGroup.Options)
	}
}

func TestRenderEmptyStates(t *testing.T) {
	r := &uat.Report{
		GeneratedAt: time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC),
		Today:       "2026-12-17",
		WindowStart: "2026-12-18",
		WindowEnd:   "2026-12-18",
		WindowLabel: "Tomorrow: Fri 18 Dec 2026",
		BaseURL:     "https://jira.example.test",
	}
	out, err := Render(r)
	if err != nil {
		t.Fatalf("Render error: %v", err)
	}
	html := string(out)
	if got := strings.Count(html, ">None<"); got < 9 {
		t.Errorf("expected at least 9 empty state rows, got %d", got)
	}
	for _, colspan := range []string{`colspan="23"`, `colspan="16"`, `colspan="17"`, `colspan="6"`} {
		if !strings.Contains(html, colspan) {
			t.Errorf("empty report missing %s", colspan)
		}
	}
	if strings.Contains(html, `id="report-filters"`) || strings.Contains(html, `id="view-controls"`) || strings.Contains(html, "<script>") {
		t.Error("empty report should not render filters, controls or inline script")
	}
	if strings.Contains(html, "Manager Breakdown") || strings.Contains(html, "Cases by Developer") {
		t.Error("empty report should not render manager breakdown")
	}
}

func TestRenderNilReport(t *testing.T) {
	if _, err := Render(nil); err == nil {
		t.Fatal("expected error for nil report")
	}
}

func TestWriteCreatesFileAtomically(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "uat.html")
	if err := Write(path, sampleReport()); err != nil {
		t.Fatalf("Write error: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read written report: %v", err)
	}
	want, err := Render(sampleReport())
	if err != nil {
		t.Fatalf("Render error: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Error("written file contents differ from Render output")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat report: %v", err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Errorf("mode = %o, want 644", info.Mode().Perm())
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "uat.html" {
		t.Errorf("unexpected leftover files: %#v", entries)
	}

	// Overwrite with a different report.
	second := sampleReport()
	second.UATMiss = nil
	second.Counts.UATMiss = 0
	if err := Write(path, second); err != nil {
		t.Fatalf("second Write error: %v", err)
	}
	got2, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read overwritten report: %v", err)
	}
	want2, _ := Render(second)
	if !bytes.Equal(got2, want2) {
		t.Error("overwrite did not replace contents")
	}
}
