package timetracker

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"jira-automation/internal/worklog"
)

func fixedZone() *time.Location {
	return time.FixedZone("IST", 5*3600+30*60)
}

func TestBuildPayload(t *testing.T) {
	loc := fixedZone()
	entry, err := worklog.ParseLine("2026-12-14 MRW-123 2h DEV <b>review & test</b>")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := BuildPayload(entry, worklog.Span{Start: 14*60 + 30, Minutes: 90}, loc)
	if err != nil {
		t.Fatalf("BuildPayload: %v", err)
	}
	wantNoon := time.Date(2026, 12, 14, 12, 0, 0, 0, loc).UnixMilli()
	if payload.Date != wantNoon {
		t.Errorf("Date = %d, want %d", payload.Date, wantNoon)
	}
	wv := payload.WorklogValues
	if len(wv.Category) != 1 || wv.Category[0] != "Development" {
		t.Errorf("Category = %v", wv.Category)
	}
	if len(wv.IssueKey) != 1 || wv.IssueKey[0] != "MRW-123" {
		t.Errorf("IssueKey = %v", wv.IssueKey)
	}
	if wv.Comment != "<b>review & test</b>" {
		t.Errorf("Comment = %q", wv.Comment)
	}
	if wv.DurationTime != "01:30" || wv.StartTime != "2:30 PM" || wv.EndTime != "4:00 PM" {
		t.Errorf("time values = %+v", wv)
	}
	if !wv.IsDuration || wv.OnBehalfOfUser != "" || wv.Period || wv.RemainingEstimateType != "AUTO" {
		t.Errorf("flags = %+v", wv)
	}

	data, err := EncodePayload(payload)
	if err != nil {
		t.Fatalf("EncodePayload: %v", err)
	}
	if strings.Contains(string(data), `\u003c`) || !strings.Contains(string(data), `<b>review & test</b>`) {
		t.Errorf("payload should not HTML-escape comment: %s", data)
	}
	var decoded Payload
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if !reflect.DeepEqual(decoded, payload) {
		t.Errorf("round trip = %+v, want %+v", decoded, payload)
	}
}

func TestBuildPayloadValidation(t *testing.T) {
	entry, _ := worklog.ParseLine("2026-12-14 MRW-1 1h DEV x")
	loc := fixedZone()
	if _, err := BuildPayload(entry, worklog.Span{Start: 0, Minutes: 60}, nil); err == nil {
		t.Error("nil location accepted")
	}
	badDate := entry
	badDate.Date = "not-a-date"
	if _, err := BuildPayload(badDate, worklog.Span{Start: 0, Minutes: 60}, loc); err == nil {
		t.Error("bad date accepted")
	}
	noIssue := entry
	noIssue.Issue = ""
	if _, err := BuildPayload(noIssue, worklog.Span{Start: 0, Minutes: 60}, loc); err == nil {
		t.Error("empty issue accepted")
	}
	noType := entry
	noType.Type = ""
	if _, err := BuildPayload(noType, worklog.Span{Start: 0, Minutes: 60}, loc); err == nil {
		t.Error("empty type accepted")
	}
	for _, span := range []worklog.Span{
		{Start: -1, Minutes: 60},
		{Start: 0, Minutes: 0},
		{Start: 0, Minutes: worklog.MaxDurationMinutes},
		{Start: 23*60 + 30, Minutes: 60},
	} {
		if _, err := BuildPayload(entry, span, loc); err == nil {
			t.Errorf("span %+v accepted", span)
		}
	}
}

func TestBuildJSONAndMidnightEnd(t *testing.T) {
	entry, _ := worklog.ParseLine("2026-12-14 MRW-1 1h DEV x")
	data, err := BuildJSON(entry, worklog.Span{Start: 23 * 60, Minutes: 60}, fixedZone())
	if err != nil {
		t.Fatalf("BuildJSON: %v", err)
	}
	if !strings.Contains(string(data), `"endTime":"12:00 AM"`) {
		t.Errorf("midnight end payload = %s", data)
	}
}
