package uat

import (
	"strings"
	"testing"
)

func TestParseBoardResolvesStatusesAndDedupes(t *testing.T) {
	data := []byte(`{
	  "entityData": {
	    "statuses": {
	      "10202": {"statusName": "In Development", "status": {"name": "In Development"}},
	      "10209": {"status": {"name": "InfoSec"}},
	      "10212": {"statusName": "UAT Sign-Off"}
	    }
	  },
	  "issues": [
	    {"key": "MRW-1", "summary": "Visible", "statusId": "10202", "epic": "EPIC-1", "assigneeName": "Alice", "hidden": false, "done": false,
	     "extraFields": [{"id": "status", "text": "Wrong", "statusEntry": {"name": "Also Wrong"}}]},
	    {"key": "MRW-2", "summary": "Hidden", "statusId": "10209", "hidden": true, "done": false},
	    {"key": "MRW-3", "statusId": "99999", "hidden": true, "done": false,
	     "extraFields": [{"id": "status", "text": "Extra Text", "statusEntry": {"name": "Extra Status"}}]},
	    {"key": "MRW-4", "statusId": "99998", "hidden": false, "done": false,
	     "extraFields": [{"id": "status", "text": "Text Fallback"}]},
	    {"key": "MRW-5", "statusId": "77777", "hidden": true, "done": true},
	    {"key": "MRW-1", "summary": "Duplicate", "statusId": "10106"}
	  ]
	}`)
	board, err := ParseBoard(data)
	if err != nil {
		t.Fatalf("ParseBoard error: %v", err)
	}
	if len(board.Issues) != 5 {
		t.Fatalf("expected 5 deduped issues, got %d", len(board.Issues))
	}
	if board.Statuses["10202"] != "In Development" || board.Statuses["10209"] != "InfoSec" || board.Statuses["10212"] != "UAT Sign-Off" {
		t.Fatalf("unexpected statuses map: %#v", board.Statuses)
	}
	if board.Issues[0].Status != "In Development" {
		t.Errorf("entityData status should win, got %q", board.Issues[0].Status)
	}
	if board.Issues[0].Epic != "EPIC-1" || board.Issues[0].AssigneeName != "Alice" {
		t.Errorf("unexpected metadata: %#v", board.Issues[0])
	}
	if board.Issues[1].Status != "InfoSec" || !board.Issues[1].Hidden {
		t.Errorf("unexpected hidden issue: %#v", board.Issues[1])
	}
	if board.Issues[2].Status != "Extra Status" {
		t.Errorf("expected extraFields statusEntry fallback, got %q", board.Issues[2].Status)
	}
	if board.Issues[3].Status != "Text Fallback" {
		t.Errorf("expected extraFields text fallback, got %q", board.Issues[3].Status)
	}
	if board.Issues[4].Status != "Unknown" || !board.Issues[4].Done {
		t.Errorf("expected Unknown status and done=true, got %#v", board.Issues[4])
	}
	if len(board.Warnings) != 1 || !strings.Contains(board.Warnings[0], "MRW-5") {
		t.Fatalf("expected warning for MRW-5, got %#v", board.Warnings)
	}
}

func TestParseBoardMetadataAndExtraFields(t *testing.T) {
	data := []byte(`{
	  "entityData": {
	    "statuses": {"10202": {"statusName": "In Development"}},
	    "types": {"10001": {"typeName": "Story"}},
	    "priorities": {"2": {"priorityName": "High"}, "3": {"priority": {"name": "Medium"}}}
	  },
	  "projects": [{"id": 10407, "key": "MRW", "name": "Example"}],
	  "issues": [
	    {"key": "MRW-1", "statusId": "10202", "summary": "Metadata", "assignee": "acct-1", "assigneeName": "Test User",
	     "typeId": "10001", "priorityId": "2", "projectId": 10407,
	     "estimateStatistic": {"statFieldValue": {"value": 5.0, "text": "5"}},
	     "extraFields": [
	       {"id": "customfield_10401", "label": "Delivery Team", "html": "<p>MF&nbsp;New</p>"},
	       {"label": "Request Category", "text": "Technical Improvements"},
	       {"id": "status", "text": "Ignored"}
	     ]},
	    {"key": "MRW-2", "statusId": "10202", "summary": "Fallback project", "typeId": "10001", "priorityId": "3"}
	  ]
	}`)
	board, err := ParseBoard(data)
	if err != nil {
		t.Fatalf("ParseBoard: %v", err)
	}
	if len(board.Issues) != 2 {
		t.Fatalf("issues = %d", len(board.Issues))
	}
	first := board.Issues[0]
	if first.Assignee != "acct-1" || first.AssigneeName != "Test User" || first.Type != "Story" || first.ProjectKey != "MRW" ||
		first.Priority != "High" || first.StoryPoints != "5" {
		t.Fatalf("metadata = %+v", first)
	}
	if board.Issues[1].Priority != "Medium" {
		t.Errorf("priority nested name fallback = %q, want Medium", board.Issues[1].Priority)
	}
	if first.ExtraFields["customfield_10401"] != "MF New" {
		t.Errorf("delivery team = %q", first.ExtraFields["customfield_10401"])
	}
	if first.ExtraFields["Request Category"] != "Technical Improvements" {
		t.Errorf("label fallback extra field = %q", first.ExtraFields["Request Category"])
	}
	if _, ok := first.ExtraFields["status"]; ok {
		t.Error("status extra field should be ignored")
	}
	if board.Issues[1].ProjectKey != "MRW" {
		t.Errorf("project key fallback = %q", board.Issues[1].ProjectKey)
	}
}

func TestParseBoardSprints(t *testing.T) {
	data := []byte(`{
	  "entityData": {"statuses": {"10202": {"statusName": "In Development"}}},
	  "sprints": [
	    {"id": 1496, "sequence": 1496, "name": "Sprint 72", "state": "closed",
	     "startDate": "23/Nov/26 12:30 AM", "endDate": "06/Dec/26 11:30 PM", "issuesIds": [101, 102]},
	    {"id": 1497, "sequence": 1497, "name": "Sprint 73", "state": "ACTIVE",
	     "startDate": "07/Dec/26 12:30 AM", "endDate": "20/Dec/26 11:30 PM", "issuesIds": [103, 0, 103]},
	    {"id": 1498, "sequence": 1498, "name": "Sprint 74", "state": "FUTURE",
	     "startDate": "2026-12-21T00:30:00Z", "issuesIds": []},
	    {"id": 1499, "name": "  ", "state": "ACTIVE"}
	  ],
	  "issues": [
	    {"id": 103, "key": "MRW-103", "statusId": "10202", "summary": "Active issue"}
	  ]
	}`)
	board, err := ParseBoard(data)
	if err != nil {
		t.Fatalf("ParseBoard: %v", err)
	}
	if len(board.Sprints) != 3 {
		t.Fatalf("sprints = %+v, want 3 non-empty named sprints", board.Sprints)
	}
	closed, active, future := board.Sprints[0], board.Sprints[1], board.Sprints[2]
	if closed.Name != "Sprint 72" || closed.State != "CLOSED" || closed.StartDate != "2026-11-23" ||
		closed.EndDate != "2026-12-06" || len(closed.IssueIDs) != 2 {
		t.Errorf("closed sprint = %+v", closed)
	}
	if active.Name != "Sprint 73" || active.State != "ACTIVE" || active.StartDate != "2026-12-07" ||
		active.EndDate != "2026-12-20" || len(active.IssueIDs) != 1 || active.IssueIDs[0] != 103 {
		t.Errorf("active sprint = %+v", active)
	}
	if future.Name != "Sprint 74" || future.State != "FUTURE" || future.StartDate != "2026-12-21" ||
		future.EndDate != "" {
		t.Errorf("future sprint = %+v", future)
	}
	if len(board.Issues) != 1 || board.Issues[0].ID != 103 {
		t.Errorf("board issue ID = %+v", board.Issues)
	}
}

func TestParseBoardErrorsAndEmpty(t *testing.T) {
	for _, tc := range []struct {
		name string
		data string
	}{
		{"empty", ""},
		{"whitespace", "  \n\t"},
		{"malformed", `{"issues": [`},
		{"not object", `[]`},
		{"null", `null`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseBoard([]byte(tc.data)); err == nil {
				t.Fatalf("expected error for %q", tc.data)
			}
		})
	}

	board, err := ParseBoard([]byte(`{"issues": [], "entityData": {"statuses": {}}}`))
	if err != nil {
		t.Fatalf("valid empty board error: %v", err)
	}
	if len(board.Issues) != 0 {
		t.Fatalf("expected no issues, got %d", len(board.Issues))
	}
}

func TestParseBoardRealFixture(t *testing.T) {
	data, err := readFixture("board.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	board, err := ParseBoard(data)
	if err != nil {
		t.Fatalf("ParseBoard fixture error: %v", err)
	}
	if len(board.Issues) == 0 {
		t.Fatal("expected issues from fixture")
	}
	seen := map[string]bool{}
	for _, issue := range board.Issues {
		if issue.Status == "" || issue.Status == "Unknown" {
			t.Errorf("issue %s has unresolved status %q", issue.Key, issue.Status)
		}
		if seen[issue.Key] {
			t.Errorf("duplicate key %s", issue.Key)
		}
		seen[issue.Key] = true
	}
	if len(board.Statuses) == 0 {
		t.Error("expected statuses map to be populated")
	}
	if len(board.Sprints) != 1 || board.Sprints[0].Name != "Sprint 1" || board.Sprints[0].State != "ACTIVE" {
		t.Fatalf("fixture sprints = %+v", board.Sprints)
	}
	if board.Sprints[0].StartDate != "2026-12-07" || board.Sprints[0].EndDate != "2026-12-20" ||
		len(board.Sprints[0].IssueIDs) != 122 {
		t.Errorf("fixture sprint metadata = %+v", board.Sprints[0])
	}
	if board.Issues[0].ID == 0 {
		t.Error("expected fixture issue IDs to be parsed")
	}
}
