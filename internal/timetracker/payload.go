// Package timetracker builds and submits worklogs to the Jira Timetracker
// plugin REST endpoint.
package timetracker

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"

	"jira-automation/internal/worklog"
)

// SavePath is the Timetracker plugin endpoint used to create a worklog.
const SavePath = "/rest/jttp-rest/latest/timetracker-resource/save"

// WorklogValues is the plugin-specific worklog payload.
type WorklogValues struct {
	Category              []string `json:"category"`
	Comment               string   `json:"comment"`
	DurationTime          string   `json:"durationTime"`
	EndTime               string   `json:"endTime"`
	IsDuration            bool     `json:"isDuration"`
	IssueKey              []string `json:"issueKey"`
	OnBehalfOfUser        string   `json:"onBehalfOfUser"`
	Period                bool     `json:"period"`
	RemainingEstimateType string   `json:"remainingEstimateType"`
	StartTime             string   `json:"startTime"`
}

// Payload is the request body for one Timetracker worklog span.
type Payload struct {
	Date          int64         `json:"date"`
	WorklogValues WorklogValues `json:"worklogValues"`
}

// BuildPayload builds a request payload for e during span. The date is noon
// of the entry day in loc, and times are formatted in the same location.
func BuildPayload(e worklog.Entry, span worklog.Span, loc *time.Location) (Payload, error) {
	if loc == nil {
		return Payload{}, fmt.Errorf("timetracker: location is nil")
	}
	day, err := time.ParseInLocation("2006-01-02", e.Date, loc)
	if err != nil {
		return Payload{}, fmt.Errorf("timetracker: invalid date %q: %w", e.Date, err)
	}
	if e.Issue == "" {
		return Payload{}, fmt.Errorf("timetracker: issue key is empty")
	}
	if e.Type == "" {
		return Payload{}, fmt.Errorf("timetracker: work type is empty")
	}
	if span.Start < 0 || span.Minutes <= 0 {
		return Payload{}, fmt.Errorf("timetracker: span must have a non-negative start and positive duration")
	}
	if span.Minutes >= worklog.MaxDurationMinutes {
		return Payload{}, fmt.Errorf("timetracker: duration must be less than 24 hours")
	}
	if span.End() > worklog.MinutesPerDay {
		return Payload{}, fmt.Errorf("timetracker: span ends past midnight")
	}
	date := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, loc)
	return Payload{
		Date: date.UnixMilli(),
		WorklogValues: WorklogValues{
			Category:              []string{e.Type},
			Comment:               e.Comment,
			DurationTime:          fmt.Sprintf("%02d:%02d", span.Minutes/60, span.Minutes%60),
			EndTime:               worklog.ClockLabel(span.End()),
			IsDuration:            true,
			IssueKey:              []string{e.Issue},
			OnBehalfOfUser:        "",
			Period:                false,
			RemainingEstimateType: "AUTO",
			StartTime:             worklog.ClockLabel(span.Start),
		},
	}, nil
}

// EncodePayload serializes p as compact JSON without HTML escaping.
func EncodePayload(p Payload) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(p); err != nil {
		return nil, fmt.Errorf("timetracker: encode payload: %w", err)
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// BuildJSON builds and encodes one worklog payload.
func BuildJSON(e worklog.Entry, span worklog.Span, loc *time.Location) ([]byte, error) {
	p, err := BuildPayload(e, span, loc)
	if err != nil {
		return nil, err
	}
	return EncodePayload(p)
}
