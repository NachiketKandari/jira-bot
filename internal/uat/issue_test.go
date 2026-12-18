package uat

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func readFixture(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join("..", "testdata", name))
}

func makeIssueJSON(key, summary, status, datesHTML, detailsHTML string) []byte {
	return []byte(fmt.Sprintf(
		`{"issue":{"key":%q,"summary":%q,"status":{"name":%q}},"panels":{"leftPanels":[{"id":"details-module","html":%q}],"rightPanels":[{"id":"datesmodule","html":%q}]},"fields":[]}`,
		key, summary, status, detailsHTML, datesHTML))
}

func makeIssueJSONPanels(key, summary, status, datesHTML, detailsHTML, peopleHTML string) []byte {
	return []byte(fmt.Sprintf(
		`{"issue":{"key":%q,"summary":%q,"status":{"name":%q}},"panels":{"leftPanels":[{"id":"details-module","html":%q}],"rightPanels":[{"id":"datesmodule","html":%q},{"id":"peoplemodule","html":%q}]},"fields":[]}`,
		key, summary, status, detailsHTML, datesHTML, peopleHTML))
}

func TestParseIssueDetailsExtractsFields(t *testing.T) {
	datesHTML := `<div>
	  <span data-name="Planned UAT Date" id="customfield_10415-val"><span title="28/Sep/26"><time datetime="2026-09-28">28/Sep/26</time></span></span>
	  <span id='customfield_10416-val'><span title="08/Oct/26"><time datetime='2026-10-08'>08/Oct/26</time></span></span>
	</div>`
	detailsHTML := `<div id="customfield_10435-val" class="value type-select">
	  <span>Required-</span><span>Pending</span> &amp;   reviewed
	</div>`
	data := makeIssueJSON("MRW-769", "Some summary", "IN UAT", datesHTML, detailsHTML)
	got, err := ParseIssueDetails(data, "customfield_10415", "customfield_10416", "customfield_10435")
	if err != nil {
		t.Fatalf("ParseIssueDetails error: %v", err)
	}
	if got.Key != "MRW-769" || got.Summary != "Some summary" || got.Status != "IN UAT" {
		t.Errorf("unexpected issue metadata: %#v", got)
	}
	if got.PlannedUAT != "2026-09-28" {
		t.Errorf("planned = %q", got.PlannedUAT)
	}
	if got.AmendedUAT != "2026-10-08" {
		t.Errorf("amended = %q", got.AmendedUAT)
	}
	if got.InfoSecStatus != "Required- Pending & reviewed" {
		t.Errorf("infosec = %q", got.InfoSecStatus)
	}
}

func TestParseIssueDetailsDateFormatsAndFallbacks(t *testing.T) {
	cases := []struct {
		name string
		html string
		want string
	}{
		{name: "captured datetime", html: `<span id="cf-val"><span title="28/Sep/26"><time datetime="2026-09-28">28/Sep/26</time></span></span>`, want: "2026-09-28"},
		{name: "datetime with time and offset", html: `<span id="cf-val"><time datetime="2026-09-21T13:23:15+0530">x</time></span>`, want: "2026-09-21"},
		{name: "title fallback numeric day first", html: `<span id="cf-val"><span title="22/06/2026">x</span></span>`, want: "2026-06-22"},
		{name: "text fallback DD/MM/YYYY day first", html: `<span id="cf-val">22/06/2026</span>`, want: "2026-06-22"},
		{name: "text fallback ambiguous day first", html: `<span id="cf-val">02/06/2026</span>`, want: "2026-06-02"},
		{name: "title fallback DD/Mon/YY", html: `<span id="cf-val"><span title="28/Sep/26">28/Sep/26</span></span>`, want: "2026-09-28"},
		{name: "title on field element", html: `<span id="cf-val" title="28/Sep/26"></span>`, want: "2026-09-28"},
		{name: "time element carries id and datetime", html: `<time id="cf-val" datetime="2026-09-29">x</time>`, want: "2026-09-29"},
		{name: "text fallback time suffix", html: `<span id="cf-val">21/Sep/26 1:23 PM</span>`, want: "2026-09-21"},
		{name: "title fallback after non-date title", html: `<span id="cf-val"><span title="not a date"></span><span title="28/Sep/26">x</span></span>`, want: "2026-09-28"},
		{name: "quoted greater-than in attribute", html: `<span id="cf-val" data-note="a > b" title="28/Sep/26"></span>`, want: "2026-09-28"},
		{name: "data-title and data-datetime ignored", html: `<span id="cf-val" data-title="2026-09-28"></span><span data-id="cf-val"><time data-datetime="2026-09-29">x</time></span>`, want: ""},
		{name: "invalid calendar date preserved", html: `<span id="cf-val">2026-02-30</span>`, want: "2026-02-30"},
		{name: "empty", html: `<span id="cf-val"></span>`, want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := makeIssueJSON("MRW-1", "S", "In Development", tc.html, "")
			got, err := ParseIssueDetailsWithFields(data, IssueFieldIDs{PlannedUAT: "cf"})
			if err != nil {
				t.Fatalf("ParseIssueDetailsWithFields: %v", err)
			}
			if got.PlannedUAT != tc.want {
				t.Errorf("planned = %q, want %q", got.PlannedUAT, tc.want)
			}
		})
	}
}

func TestParseIssueDetailsScopingBoundaries(t *testing.T) {
	// Empty planned field must not pick up the sibling amended date.
	dates := `<span id="customfield_10415-val"></span><span id="customfield_10416-val"><time datetime="2026-10-08">08/Oct/26</time></span>`
	data := makeIssueJSON("MRW-1", "S", "In Development", dates, "")
	got, err := ParseIssueDetailsWithFields(data, IssueFieldIDs{PlannedUAT: "customfield_10415", AmendedUAT: "customfield_10416"})
	if err != nil {
		t.Fatal(err)
	}
	if got.PlannedUAT != "" || got.AmendedUAT != "2026-10-08" {
		t.Fatalf("dates = planned %q amended %q", got.PlannedUAT, got.AmendedUAT)
	}

	// Unclosed field must not bleed into the next sibling.
	dates = `<span id="customfield_10415-val"><span id="customfield_10416-val"><time datetime="2026-10-08">08/Oct/26</time></span>`
	data = makeIssueJSON("MRW-2", "S", "In Development", dates, "")
	got, err = ParseIssueDetailsWithFields(data, IssueFieldIDs{PlannedUAT: "customfield_10415", AmendedUAT: "customfield_10416"})
	if err != nil {
		t.Fatal(err)
	}
	if got.PlannedUAT != "" {
		t.Fatalf("unclosed planned field bled into sibling: %q", got.PlannedUAT)
	}

	// data-id and a longer field id must not match.
	dates = `<span data-id="customfield_10415-val"><time datetime="2026-09-01">x</time></span><span id="customfield_104150-val"><time datetime="2026-09-02">x</time></span>`
	data = makeIssueJSON("MRW-3", "S", "In Development", dates, "")
	got, err = ParseIssueDetailsWithFields(data, IssueFieldIDs{PlannedUAT: "customfield_10415"})
	if err != nil {
		t.Fatal(err)
	}
	if got.PlannedUAT != "" {
		t.Fatalf("decoy field matched: %q", got.PlannedUAT)
	}
}

func TestParseIssueDetailsWithDimensionFields(t *testing.T) {
	detailsHTML := `<div>
	  <span id="type-val" class="value"> Story </span>
	  <span id="priority-val" class="value"> High </span>
	  <div id="customfield_10401-val"> MF New </div>
	  <div id="customfield_10338-val"> MF </div>
	  <div id="customfield_10409-val"> Technical Improvements </div>
	  <div id="customfield_10435-val"> Required-Pending </div>
	  <div id="customfield_10411-val"> 28 </div>
	  <div id="customfield_10412-val"> 4 </div>
	  <div id="customfield_10500-val"> 32 </div>
	  <div id="customfield_10450-val"> 12.5 </div>
	  <div id="customfield_10109-val"> Sprint 73 </div>
	</div>`
	peopleHTML := `<div id="assignee-val"><span id="issue_summary_assignee_12345" rel="12345">Test User</span></div>
	<span data-id="issue_summary_assignee_decoy">Decoy</span>`
	datesHTML := `<span id="customfield_10415-val">22/06/2026</span>` +
		`<span id="customfield_10420-val"><span title="24/Oct/26"><time datetime="2026-10-24">24/Oct/26</time></span></span>` +
		`<span id="customfield_10421-val"><time datetime="2026-10-20">20/Oct/26</time></span>`
	data := makeIssueJSONPanels("MRW-9", "S", "In Development", datesHTML, detailsHTML, peopleHTML)
	got, err := ParseIssueDetailsWithFields(data, IssueFieldIDs{
		PlannedUAT:         "customfield_10415",
		ActualUAT:          "customfield_10420",
		InfoSecSignOffDate: "customfield_10421",
		InfoSecStatus:      "customfield_10435",
		DeliveryTeam:       "customfield_10401",
		BusinessFeature:    "customfield_10338",
		RequestCategory:    "customfield_10409",
		PlannedDevEffort:   "customfield_10411",
		PlannedQAEffort:    "customfield_10412",
		TotalEffort:        "customfield_10500",
		ActualEffort:       "customfield_10450",
		Sprint:             "customfield_10109",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.IssueType != "Story" || got.Priority != "High" || got.DeliveryTeam != "MF New" || got.BusinessFeature != "MF" ||
		got.RequestCategory != "Technical Improvements" || got.InfoSecStatus != "Required-Pending" ||
		got.AssigneeID != "12345" || got.AssigneeName != "Test User" || got.Sprint != "Sprint 73" ||
		got.PlannedDevEffort != "28" || got.PlannedQAEffort != "4" || got.TotalEffort != "32" || got.ActualEffort != "12.5" {
		t.Fatalf("unexpected details: %+v", got)
	}
	emptySprintData := makeIssueJSON("MRW-1", "S", "In Development", "", `<div id="customfield_10109-val">None</div>`)
	if got, err := ParseIssueDetailsWithFields(emptySprintData, IssueFieldIDs{Sprint: "customfield_10109"}); err != nil || got.Sprint != "" {
		t.Fatalf("empty sprint field = %+v, %v", got, err)
	}
	if got.PlannedUAT != "2026-06-22" || got.ActualUAT != "2026-10-24" || got.InfoSecSignOffDate != "2026-10-20" {
		t.Fatalf("dates = planned %q actual %q signoff %q", got.PlannedUAT, got.ActualUAT, got.InfoSecSignOffDate)
	}
}

func TestParseIssueDetailsActualEffortFallsBackToTimeSpent(t *testing.T) {
	detailsHTML := `<div id="customfield_10411-val">28</div><div id="customfield_10412-val">0</div><div id="customfield_10500-val">28</div>`
	timeHTML := `<div id="tt_single_table_info"><dd id="tt_single_values_spent" class="tt_values" title="Time Spent - 34h">34h</dd></div>`
	data := []byte(fmt.Sprintf(
		`{"issue":{"key":"MRW-1","summary":"S","status":{"name":"In Development"}},"panels":{"leftPanels":[{"id":"details-module","html":%q}],"rightPanels":[{"id":"timetrackingmodule","html":%q}]},"fields":[]}`,
		detailsHTML, timeHTML))
	got, err := ParseIssueDetailsWithFields(data, IssueFieldIDs{
		PlannedDevEffort: "customfield_10411",
		PlannedQAEffort:  "customfield_10412",
		TotalEffort:      "customfield_10500",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.PlannedDevEffort != "28" || got.PlannedQAEffort != "0" || got.TotalEffort != "28" ||
		got.ActualEffort != "34h" {
		t.Fatalf("effort details = %+v", got)
	}
	// A configured actual effort field wins over timetracking time spent.
	detailsWithActual := detailsHTML + `<div id="customfield_10499-val">12</div>`
	data = []byte(fmt.Sprintf(
		`{"issue":{"key":"MRW-1","summary":"S","status":{"name":"In Development"}},"panels":{"leftPanels":[{"id":"details-module","html":%q}],"rightPanels":[{"id":"timetrackingmodule","html":%q}]},"fields":[]}`,
		detailsWithActual, timeHTML))
	got, err = ParseIssueDetailsWithFields(data, IssueFieldIDs{ActualEffort: "customfield_10499"})
	if err != nil {
		t.Fatal(err)
	}
	if got.ActualEffort != "12" {
		t.Fatalf("configured actual effort = %q, want 12", got.ActualEffort)
	}
	// Jira renders empty numeric fields as "None"; treat these as empty.
	emptyEffortHTML := `<div id="customfield_10411-val">None</div><div id="customfield_10412-val">—</div><div id="customfield_10500-val">Not Specified</div>`
	emptyData := []byte(fmt.Sprintf(
		`{"issue":{"key":"MRW-2","summary":"S","status":{"name":"In Development"}},"panels":{"leftPanels":[{"id":"details-module","html":%q}],"rightPanels":[{"id":"timetrackingmodule","html":%q}]},"fields":[]}`,
		emptyEffortHTML, `<dd id="tt_single_values_spent">Not Specified</dd>`))
	got, err = ParseIssueDetailsWithFields(emptyData, IssueFieldIDs{
		PlannedDevEffort: "customfield_10411",
		PlannedQAEffort:  "customfield_10412",
		TotalEffort:      "customfield_10500",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.PlannedDevEffort != "" || got.PlannedQAEffort != "" || got.TotalEffort != "" || got.ActualEffort != "" {
		t.Fatalf("empty effort sentinels should normalize to empty: %+v", got)
	}
}

func TestParseIssueDetailsInfoSecSignOffDatePrefersValidPanel(t *testing.T) {
	datesHTML := `<span id="customfield_10421-val">2026-02-30</span>`
	detailsHTML := `<div id="customfield_10421-val"><time datetime="2026-10-20">20/Oct/26</time></div>`
	data := makeIssueJSON("MRW-1", "S", "InfoSec", datesHTML, detailsHTML)
	got, err := ParseIssueDetailsWithFields(data, IssueFieldIDs{InfoSecSignOffDate: "customfield_10421"})
	if err != nil {
		t.Fatal(err)
	}
	if got.InfoSecSignOffDate != "2026-10-20" {
		t.Fatalf("signoff = %q, want valid details-panel date", got.InfoSecSignOffDate)
	}
}

func TestParseIssueDetailsInfoSecSignOffDateInDetailsPanel(t *testing.T) {
	detailsHTML := `<div id="customfield_10421-val"><span title="20/Oct/26"><time datetime="2026-10-20">20/Oct/26</time></span></div>`
	data := makeIssueJSON("MRW-1", "S", "InfoSec", "", detailsHTML)
	got, err := ParseIssueDetailsWithFields(data, IssueFieldIDs{InfoSecSignOffDate: "customfield_10421"})
	if err != nil {
		t.Fatal(err)
	}
	if got.InfoSecSignOffDate != "2026-10-20" {
		t.Fatalf("signoff = %q", got.InfoSecSignOffDate)
	}
	// Empty configured field id must not extract anything.
	got, err = ParseIssueDetailsWithFields(data, IssueFieldIDs{})
	if err != nil {
		t.Fatal(err)
	}
	if got.InfoSecSignOffDate != "" {
		t.Fatalf("expected empty signoff with empty field id, got %q", got.InfoSecSignOffDate)
	}
}

func TestParseIssueDetailsMissingPanelsAndFields(t *testing.T) {
	// Missing panels entirely.
	got, err := ParseIssueDetails([]byte(`{"issue":{"key":"MRW-1","summary":"S","status":{"name":"In Development"}}}`), "customfield_10415", "customfield_10416", "customfield_10435")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Key != "MRW-1" || got.PlannedUAT != "" || got.AmendedUAT != "" || got.InfoSecStatus != "" {
		t.Errorf("unexpected details: %#v", got)
	}

	// Empty field ids must not match anything.
	datesHTML := `<span id="customfield_10415-val"><time datetime="2026-09-28">x</time></span>`
	got, err = ParseIssueDetails(makeIssueJSON("MRW-2", "S", "In Development", datesHTML, ""), "", "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.PlannedUAT != "" || got.AmendedUAT != "" {
		t.Errorf("expected empty dates with empty field ids: %#v", got)
	}
}

func TestParseIssueDetailsMalformed(t *testing.T) {
	for _, data := range []string{"", "  ", "{", "[]", "not json"} {
		if _, err := ParseIssueDetails([]byte(data), "a", "b", "c"); err == nil {
			t.Errorf("expected error for %q", data)
		}
	}
}

func TestParseIssueDetailsRealFixture(t *testing.T) {
	data, err := readFixture("issue_MRW-769.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	got, err := ParseIssueDetails(data, "customfield_10415", "customfield_10416", "customfield_10435")
	if err != nil {
		t.Fatalf("ParseIssueDetails error: %v", err)
	}
	if got.Key != "MRW-769" {
		t.Errorf("key = %q", got.Key)
	}
	if got.PlannedUAT != "2026-09-28" || got.AmendedUAT != "2026-10-08" {
		t.Errorf("dates = planned %q amended %q", got.PlannedUAT, got.AmendedUAT)
	}
	if got.InfoSecStatus != "Required-Pending" {
		t.Errorf("infosec = %q", got.InfoSecStatus)
	}
}
