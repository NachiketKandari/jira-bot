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
		FetchFailed: []uat.FetchFailure{
			{Key: "MRW-105", Summary: "Broken <issue>", AssigneeName: "Fix Dev", Error: "boom & failed"},
		},
		Warnings: []string{"Board may be truncated: returned 100 issues, issue_limit is 100"},
		Counts: uat.SummaryCounts{
			InDevelopment: 9,
			UATMiss:       1,
			DueToday:      1,
			UATWindow:     1,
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
		"UAT Miss",
		"Going to be UAT miss — Due Today",
		"Going to be UAT miss — UAT Window (tomorrow / weekend + Monday)",
		"No UAT Date (In Development)",
		"InfoSec — Sign-off Required",
		"UAT Sign-Off",
		"Fetch Failed",
		"Per-issue details fetched for Actual UAT Date, InfoSec Sign-Off Date and Developer.",
		`<th scope="col">Key</th>`,
		`<th scope="col">Summary</th>`,
		`<th scope="col">Developer</th>`,
		`<th scope="col">Planned UAT</th>`,
		`<th scope="col">Actual UAT Date</th>`,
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
		"Developer filter:",
		`class="assignee-option"`,
		`class="assignee-checkbox" value="Alice &lt;dev&gt;" checked`,
		`class="assignee-checkbox" value="user-123" checked`,
		`class="assignee-checkbox" value="Fix Dev" checked`,
		`class="assignee-checkbox" value="—" checked`,
		"<span>Unassigned</span>",
		`id="assignee-filter"`,
		`id="assignee-print-label"`,
		"Object.create(null)",
		`data-assignee="Alice &lt;dev&gt;"`,
		`data-assignee="Fix Dev"`,
		`data-count-section="uat-miss"`,
		"tr[data-assignee]",
		"No issues match selected developers",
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
	if got := strings.Count(html, ">None<"); got < 7 {
		t.Errorf("expected at least 7 empty state rows, got %d", got)
	}
	for _, colspan := range []string{`colspan="9"`, `colspan="6"`, `colspan="4"`} {
		if !strings.Contains(html, colspan) {
			t.Errorf("empty report missing %s", colspan)
		}
	}
	if strings.Contains(html, `id="assignee-filter"`) || strings.Contains(html, "<script>") {
		t.Error("empty report should not render the assignee filter or inline script")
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
