package ccb

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const smallDashboardJSON = `{
  "filter": {"filterTitle": "Example_Dashboard", "filterUrl": "https://jira.example/issues/?filter=1", "empty": false},
  "xHeading": "Status",
  "yHeading": "Product",
  "totalRows": 3,
  "firstRow": {"cells": [
    {"markup": "<span class=\"lozenge\">Approved</span>"},
    {"markup": "<span class=\"lozenge\">Submitted</span>"},
    {"markup": "T:"}
  ]},
  "rows": [
    {"cells": [
      {"markup": "    Alpha\n"},
      {"markup": "<a href='https://jira.example/issues/?jql=project+%3D+%221%22+AND+filter+%3D+1+AND+status+%3D+Approved'>2</a>"},
      {"markup": "<a href='https://jira.example/issues/?jql=project+%3D+%221%22+AND+status+%3D+Submitted'>4</a>"},
      {"markup": "<a href='https://jira.example/issues/?jql=project+%3D+%221%22'>6</a>", "classes": ["totals"]}
    ]},
    {"cells": [
      {"markup": "  Gamma \n"},
      {"markup": "<a href='https://jira.example/?jql=status+%3D+Approved'>0</a>"},
      {"markup": "<a href='https://jira.example/?jql=status+%3D+Submitted'>3</a>"},
      {"markup": "<a href='https://jira.example/?jql=project+1'>3</a>", "classes": ["totals"]}
    ]},
    {"cells": [
      {"markup": "MF-FI"},
      {"markup": "<a href='https://jira.example/?jql=status+%3D+Approved'>0</a>"},
      {"markup": "<a href='https://jira.example/?jql=status+%3D+Submitted'>2</a>"},
      {"markup": "<a href='https://jira.example/?jql=status+%3D+Submitted'>2</a>", "classes": ["totals"]}
    ]},
    {"cells": [
      {"markup": "Total Unique Issues:", "classes": ["totals"]},
      {"markup": "<a href='x'>2</a>", "classes": ["totals"]},
      {"markup": "<a href='x'>9</a>", "classes": ["totals"]},
      {"markup": "<a href='x'>11</a>", "classes": ["totals"]}
    ]}
  ]
}`

func TestParseDashboardSmallFixture(t *testing.T) {
	dash, err := ParseDashboard([]byte(smallDashboardJSON))
	if err != nil {
		t.Fatalf("ParseDashboard: %v", err)
	}
	if dash.Title != "Example_Dashboard" {
		t.Errorf("Title = %q", dash.Title)
	}
	if dash.TotalRows != 3 {
		t.Errorf("TotalRows = %d, want 3", dash.TotalRows)
	}
	if len(dash.Products) != 3 {
		t.Fatalf("len(Products) = %d, want 3 (%v)", len(dash.Products), dash.Products)
	}
	if _, ok := dash.Products["TOTAL UNIQUE ISSUES"]; ok {
		t.Error("total row must not be included in Products")
	}
	if got, want := dash.RawOrder, []string{"Alpha", "Gamma", "MF-FI"}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("RawOrder = %v, want %v", got, want)
	}
	oao, ok := dash.Products["ALPHA"]
	if !ok {
		t.Fatalf("missing Alpha: %v", dash.Products)
	}
	if oao.Name != "Alpha" || oao.Approved != 2 || oao.Submitted != 4 || oao.Total != 6 || !oao.Present {
		t.Errorf("Alpha = %+v", oao)
	}
	crm, ok := dash.Products["GAMMA"]
	if !ok || crm.Approved != 0 || crm.Submitted != 3 || crm.Total != 3 {
		t.Errorf("Gamma = %+v (ok=%v)", crm, ok)
	}
	mffi, ok := dash.Products["MF FI"]
	if !ok {
		t.Fatalf("missing normalized MF-FI key; got keys %v", dash.Products)
	}
	if mffi.Name != "MF-FI" || mffi.Approved != 0 || mffi.Submitted != 2 || mffi.Total != 2 {
		t.Errorf("MF-FI = %+v", mffi)
	}
	if len(dash.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", dash.Warnings)
	}
}

func TestParseDashboardCapturedFixture(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "testdata", "ccb_dashboard.json"))
	if err != nil {
		t.Skipf("captured fixture unavailable: %v", err)
	}
	dash, err := ParseDashboard(data)
	if err != nil {
		t.Fatalf("ParseDashboard: %v", err)
	}
	if dash.Title != "Example_Dashboard" || dash.TotalRows != 13 {
		t.Errorf("Title=%q TotalRows=%d", dash.Title, dash.TotalRows)
	}
	if len(dash.Products) != 13 {
		t.Fatalf("len(Products) = %d, want 13", len(dash.Products))
	}
	if len(dash.RawOrder) != 13 {
		t.Fatalf("len(RawOrder) = %d, want 13", len(dash.RawOrder))
	}
	want := map[string][3]int{
		"Alpha":     {2, 4, 6},
		"Product B": {0, 4, 4},
		"Beta":      {0, 3, 3},
		"Gamma":     {0, 3, 3},
		"Delta":     {1, 2, 3},
		"Product F": {0, 3, 3},
		"Product G": {2, 0, 2},
		"Product H": {0, 2, 2},
		"MF-FI":     {0, 2, 2},
		"Product J": {0, 2, 2},
		"Product K": {0, 1, 1},
		"Product L": {0, 1, 1},
		"Product M": {1, 0, 1},
	}
	for name, counts := range want {
		key := normalizeKeyForTest(name)
		st, ok := dash.Products[key]
		if !ok {
			t.Errorf("missing product %q (key %q)", name, key)
			continue
		}
		if st.Name != name || st.Approved != counts[0] || st.Submitted != counts[1] || st.Total != counts[2] || !st.Present {
			t.Errorf("%s = %+v, want %v", name, st, counts)
		}
	}
	if len(dash.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", dash.Warnings)
	}
}

func normalizeKeyForTest(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "-", " ")
	s = strings.ReplaceAll(s, "_", " ")
	return strings.Join(strings.Fields(s), " ")
}

func TestParseDashboardReorderedColumns(t *testing.T) {
	data := `{
	  "filter": {"filterTitle": "T"},
	  "totalRows": 1,
	  "firstRow": {"cells": [{"markup": "<span>Submitted</span>"}, {"markup": "Approved:"}, {"markup": "Total"}]},
	  "rows": [
	    {"cells": [
	      {"markup": "Alpha"},
	      {"markup": "<a href='https://jira.example/?jql=status+%3D+Submitted'>4</a>"},
	      {"markup": "<a href='https://jira.example/?jql=status+%3D+Approved'>2</a>"},
	      {"markup": "<a href='https://jira.example/?jql=project+1'>6</a>", "classes": ["totals"]}
	    ]},
	    {"cells": [
	      {"markup": "Total Unique Issues:", "classes": ["totals"]},
	      {"markup": "4"}, {"markup": "2"}, {"markup": "6"}
	    ]}
	  ]
	}`
	dash, err := ParseDashboard([]byte(data))
	if err != nil {
		t.Fatalf("ParseDashboard: %v", err)
	}
	st := dash.Products["ALPHA"]
	if st.Approved != 2 || st.Submitted != 4 || st.Total != 6 {
		t.Errorf("reordered columns parsed as %+v", st)
	}
}

func TestParseDashboardColumnMappingByHeaderOnlyAndJQLOnly(t *testing.T) {
	headerOnly := `{
	  "filter": {"filterTitle": "T"},
	  "totalRows": 1,
	  "firstRow": {"cells": [{"markup": "Submitted"}, {"markup": "Approved"}, {"markup": "T:"}]},
	  "rows": [{"cells": [
	    {"markup": "Alpha"},
	    {"markup": "<a href='https://jira.example/?jql=project+1'>4</a>"},
	    {"markup": "<a href='https://jira.example/?jql=project+1'>2</a>"},
	    {"markup": "<a href='https://jira.example/?jql=project+1'>6</a>", "classes": ["totals"]}
	  ]}]
	}`
	dash, err := ParseDashboard([]byte(headerOnly))
	if err != nil {
		t.Fatalf("ParseDashboard headerOnly: %v", err)
	}
	st := dash.Products["ALPHA"]
	if st.Approved != 2 || st.Submitted != 4 || st.Total != 6 {
		t.Errorf("header-only mapping parsed as %+v", st)
	}

	jqlOnly := `{
	  "filter": {"filterTitle": "T"},
	  "totalRows": 1,
	  "firstRow": {"cells": []},
	  "rows": [{"cells": [
	    {"markup": "Alpha"},
	    {"markup": "<a href='https://jira.example/?jql=status+%3D+Submitted'>4</a>"},
	    {"markup": "<a href='https://jira.example/?jql=status+%3D+Approved'>2</a>"},
	    {"markup": "<a href='https://jira.example/?jql=project+1'>6</a>", "classes": ["totals"]}
	  ]}]
	}`
	dash, err = ParseDashboard([]byte(jqlOnly))
	if err != nil {
		t.Fatalf("ParseDashboard jqlOnly: %v", err)
	}
	st = dash.Products["ALPHA"]
	if st.Approved != 2 || st.Submitted != 4 || st.Total != 6 {
		t.Errorf("jql-only mapping parsed as %+v", st)
	}
}

func TestParseDashboardErrorsAndWarnings(t *testing.T) {
	if _, err := ParseDashboard([]byte("not json")); err == nil {
		t.Error("expected error for invalid JSON")
	}
	if _, err := ParseDashboard([]byte(`{"filter":{"filterTitle":"T"},"totalRows":5,"rows":[]}`)); err == nil {
		t.Error("expected error for empty rows with totalRows>0")
	}

	data := `{
	  "filter": {"filterTitle": "T"},
	  "totalRows": 2,
	  "firstRow": {"cells": [{"markup":"Approved"},{"markup":"Submitted"},{"markup":"T:"}]},
	  "rows": [
	    {"cells": [
	      {"markup": "Beta&nbsp;Support   App"},
	      {"markup": "<a href='x'>1</a>"},
	      {"markup": "<a href='x'>2</a>"},
	      {"markup": "<a href='x'>2</a>", "classes": ["totals"]}
	    ]},
	    {"cells": [
	      {"markup": "Broken"},
	      {"markup": "<a href='x'>nope</a>"},
	      {"markup": "<a href='x'>1</a>"},
	      {"markup": "<a href='x'>1</a>", "classes": ["totals"]}
	    ]},
	    {"cells": [
	      {"markup": "Total Unique Issues:", "classes": ["totals"]},
	      {"markup": "<a href='x'>1</a>"},
	      {"markup": "<a href='x'>2</a>"},
	      {"markup": "<a href='x'>99</a>"}
	    ]}
	  ]
	}`
	dash, err := ParseDashboard([]byte(data))
	if err != nil {
		t.Fatalf("ParseDashboard: %v", err)
	}
	st, ok := dash.Products["BETA SUPPORT APP"]
	if !ok {
		t.Fatalf("expected entity/whitespace product key, got %v", dash.Products)
	}
	if st.Name != "Beta Support App" || st.Approved != 1 || st.Submitted != 2 || st.Total != 2 {
		t.Errorf("stats = %+v", st)
	}
	if _, ok := dash.Products["BROKEN"]; ok {
		t.Error("malformed row should be skipped")
	}
	if len(dash.Warnings) == 0 {
		t.Error("expected warnings for malformed row and total mismatch")
	}
	joined := strings.Join(dash.Warnings, "\n")
	if !strings.Contains(joined, "Broken") || !strings.Contains(joined, "total row mismatch") {
		t.Errorf("warnings missing expected details: %v", dash.Warnings)
	}
}
