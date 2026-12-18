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
				Key:             "MRW-99",
				Summary:         `<script>alert("xss")</script> overdue issue`,
				AssigneeName:    "Alice <dev>",
				Status:          "In Development",
				Stage:           "in_development",
				IssueType:       "Story",
				Priority:        "High",
				StoryPoints:     "8",
				DeliveryTeam:    "MF New",
				Epic:            "EPIC-1",
				BusinessFeature: "MF",
				RequestCategory: "Technical Improvements",
				Product:         "MF-FI",
				PlannedUAT:      "2026-12-10",
				EffectiveUAT:    "2026-12-10",
				EffectiveSource: "planned",
				HasEffective:    true,
				DeltaDays:       -7,
				JiraURL:         "https://jira.example.test/browse/MRW-99",
				Notes:           []string{`invalid <b>raw</b> date`},
			},
			{
				Key:          "MRW-107",
				Summary:      "",
				AssigneeName: "Dev One",
				Status:       "InfoSec",
				Stage:        "infosec",
				IssueType:    "Bug",
				DeliveryTeam: "MF Legacy",
				ActualUAT:    "2026-10-24",
				JiraURL:      "https://jira.example.test/browse/MRW-107",
			},
			{
				Key:          "MRW-109",
				Summary:      "Done issue",
				AssigneeName: "Dev Two",
				Status:       "Done",
				Stage:        "other",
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
		"Cases by Developer",
		"Per team member issue counts by workflow status",
		`<details class="report-section" id="all-issues" open>`,
		`<details class="report-section" id="breakdowns" open>`,
		`<details class="report-section" id="uat-miss" open>`,
		`id="sections-expand-all"`,
		`id="sections-collapse-all"`,
		`id="filter-reset"`,
		`id="filter-result-count"`,
		`data-filter-status="assignee"`,
		`data-dev-total="Alice &lt;dev&gt;"`,
		`data-dev-count="Alice &lt;dev&gt;"`,
		`data-dev-status="In Development"`,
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
	}
	for _, bad := range forbidden {
		if strings.Contains(html, bad) {
			t.Errorf("rendered report contains unescaped/forbidden %q", bad)
		}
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
			{AssigneeName: "Bob", Status: "In Development"},
			{AssigneeName: "Bob", Status: "New"},
			{AssigneeName: "Alice", Status: "In Development"},
			{Status: "Accepted"},
		},
	}
	cols := statusColumns(r)
	if len(cols) != 3 || cols[0] != "In Development" || cols[1] != "Accepted" || cols[2] != "New" {
		t.Fatalf("statusColumns = %v", cols)
	}
	devs := developerCounts(r)
	if len(devs) != 3 {
		t.Fatalf("developerCounts = %+v, want 3 developers", devs)
	}
	if devs[0].Value != "Bob" || devs[0].Label != "Bob" || devs[0].Total != 2 ||
		devs[0].Counts["In Development"] != 1 || devs[0].Counts["New"] != 1 {
		t.Errorf("first developer count = %+v", devs[0])
	}
	if devs[1].Value != "Alice" || devs[1].Total != 1 || devs[1].Counts["In Development"] != 1 {
		t.Errorf("second developer count = %+v", devs[1])
	}
	if devs[2].Value != "—" || devs[2].Label != "Unassigned" || devs[2].Counts["Accepted"] != 1 {
		t.Errorf("unassigned developer count = %+v", devs[2])
	}

	// Fallback status columns when StatusCounts is absent.
	fallback := &uat.Report{AllIssues: []uat.ReportIssue{
		{AssigneeName: "Alice", Status: "New"},
		{AssigneeName: "Alice", Status: "Accepted"},
	}}
	fcols := statusColumns(fallback)
	if len(fcols) != 2 || fcols[0] != "Accepted" || fcols[1] != "New" {
		t.Errorf("fallback statusColumns = %v, want sorted [Accepted New]", fcols)
	}
	if got := statusColumns(nil); got != nil {
		t.Errorf("nil statusColumns = %v", got)
	}
	if got := developerCounts(nil); got != nil {
		t.Errorf("nil developerCounts = %v", got)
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
	for _, colspan := range []string{`colspan="19"`, `colspan="12"`, `colspan="13"`, `colspan="6"`} {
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
