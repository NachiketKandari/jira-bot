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

func TestParseIssueDetailsExtractsFields(t *testing.T) {
	datesHTML := `<div>
	  <span data-name="Planned UAT Date" id="customfield_90415-val"><span title="28/Sep/26"><time datetime="2026-09-28">28/Sep/26</time></span></span>
	  <span id='customfield_90416-val'><span title="08/Oct/26"><time datetime='2026-10-08'>08/Oct/26</time></span></span>
	</div>`
	detailsHTML := `<div id="customfield_90435-val" class="value type-select">
	  <span>Required-</span><span>Pending</span> &amp;   reviewed
	</div>`
	data := makeIssueJSON("MRW-769", "Some summary", "IN UAT", datesHTML, detailsHTML)
	got, err := ParseIssueDetails(data, "customfield_90415", "customfield_90416", "customfield_90435")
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

func TestParseIssueDetailsMissingPanelsAndFields(t *testing.T) {
	// Missing panels entirely.
	got, err := ParseIssueDetails([]byte(`{"issue":{"key":"MRW-1","summary":"S","status":{"name":"In Development"}}}`), "customfield_90415", "customfield_90416", "customfield_90435")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Key != "MRW-1" || got.PlannedUAT != "" || got.AmendedUAT != "" || got.InfoSecStatus != "" {
		t.Errorf("unexpected details: %#v", got)
	}

	// Empty field ids must not match anything.
	datesHTML := `<span id="customfield_90415-val"><time datetime="2026-09-28">x</time></span>`
	got, err = ParseIssueDetails(makeIssueJSON("MRW-2", "S", "In Development", datesHTML, ""), "", "", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.PlannedUAT != "" || got.AmendedUAT != "" {
		t.Errorf("expected empty dates with empty field ids: %#v", got)
	}

	// Scoping: a date far away from the requested field id is not picked up.
	datesHTML = `<span id="customfield_90415-val"></span><span id="customfield_90416-val"><time datetime="2026-10-08">x</time></span>`
	got, err = ParseIssueDetails(makeIssueJSON("MRW-3", "S", "In Development", datesHTML, ""), "customfield_90415", "customfield_90416", "customfield_90435")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.PlannedUAT != "" || got.AmendedUAT != "2026-10-08" {
		t.Errorf("dates should be scoped: %#v", got)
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
	got, err := ParseIssueDetails(data, "customfield_90415", "customfield_90416", "customfield_90435")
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
