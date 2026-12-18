// Package uat parses Jira board and issue payloads and builds the daily UAT
// checker report model.
package uat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// BoardIssue is a single issue card from the GreenHopper backlog response.
type BoardIssue struct {
	ID           int64
	Key          string
	Summary      string
	StatusID     string
	Status       string
	Epic         string
	Assignee     string
	AssigneeName string
	Priority     string
	StoryPoints  string
	TypeID       string
	Type         string
	ProjectID    int
	ProjectKey   string
	ExtraFields  map[string]string
	Hidden       bool
	Done         bool
}

// BoardSprint is sprint metadata returned with the GreenHopper board response.
type BoardSprint struct {
	ID            int
	Sequence      int
	Name          string
	State         string // ACTIVE, FUTURE, CLOSED
	StartDate     string // normalized ISO date when parseable, else raw
	EndDate       string
	ActivatedDate string
	CompleteDate  string
	IssueIDs      []int64
}

// Board is the parsed GreenHopper board response.
type Board struct {
	Issues   []BoardIssue
	Sprints  []BoardSprint
	Statuses map[string]string // statusId -> statusName
	Warnings []string
}

type boardRaw struct {
	Issues     []boardIssueRaw  `json:"issues"`
	Sprints    []boardSprintRaw `json:"sprints"`
	EntityData struct {
		Statuses   map[string]entityStatusRaw   `json:"statuses"`
		Priorities map[string]entityPriorityRaw `json:"priorities"`
		Types      map[string]entityTypeRaw     `json:"types"`
	} `json:"entityData"`
	Projects []projectRaw `json:"projects"`
}

type boardSprintRaw struct {
	ID            int     `json:"id"`
	Sequence      int     `json:"sequence"`
	Name          string  `json:"name"`
	State         string  `json:"state"`
	StartDate     string  `json:"startDate"`
	EndDate       string  `json:"endDate"`
	ActivatedDate string  `json:"activatedDate"`
	CompleteDate  string  `json:"completeDate"`
	IssueIDs      []int64 `json:"issuesIds"`
}

type boardIssueRaw struct {
	ID           int64           `json:"id"`
	Key          string          `json:"key"`
	Summary      string          `json:"summary"`
	StatusID     string          `json:"statusId"`
	Hidden       bool            `json:"hidden"`
	Done         bool            `json:"done"`
	Epic         string          `json:"epic"`
	Assignee     string          `json:"assignee"`
	AssigneeName string          `json:"assigneeName"`
	PriorityID   string          `json:"priorityId"`
	TypeID       string          `json:"typeId"`
	ProjectID    int             `json:"projectId"`
	ExtraFields  []extraFieldRaw `json:"extraFields"`
	Status       *struct {
		Name string `json:"name"`
	} `json:"status"`
	EstimateStatistic *struct {
		StatFieldValue struct {
			Value *float64 `json:"value"`
			Text  string   `json:"text"`
		} `json:"statFieldValue"`
	} `json:"estimateStatistic"`
}

type extraFieldRaw struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Text        string `json:"text"`
	HTML        string `json:"html"`
	StatusEntry *struct {
		Name string `json:"name"`
	} `json:"statusEntry"`
}

type entityStatusRaw struct {
	StatusName string `json:"statusName"`
	Status     struct {
		Name string `json:"name"`
	} `json:"status"`
}

type entityTypeRaw struct {
	TypeName string `json:"typeName"`
	Type     struct {
		Name string `json:"name"`
	} `json:"type"`
}

type entityPriorityRaw struct {
	PriorityName string `json:"priorityName"`
	Priority     struct {
		Name string `json:"name"`
	} `json:"priority"`
}

type projectRaw struct {
	ID   int    `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"`
}

// ParseBoard parses a GreenHopper backlog JSON response. It resolves status
// names from entityData.statuses first, then from the extraFields "status"
// entry, otherwise marks the issue status "Unknown" and records a warning.
func ParseBoard(data []byte) (*Board, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, errors.New("parse board: empty response")
	}
	if trimmed[0] != '{' {
		return nil, errors.New("parse board: expected JSON object")
	}
	var raw boardRaw
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return nil, fmt.Errorf("parse board: %w", err)
	}

	board := &Board{
		Issues:   make([]BoardIssue, 0, len(raw.Issues)),
		Sprints:  parseBoardSprints(raw.Sprints),
		Statuses: make(map[string]string, len(raw.EntityData.Statuses)),
	}
	for id, st := range raw.EntityData.Statuses {
		name := st.StatusName
		if name == "" {
			name = st.Status.Name
		}
		if name != "" {
			board.Statuses[id] = name
		}
	}
	types := make(map[string]string, len(raw.EntityData.Types))
	for id, typ := range raw.EntityData.Types {
		name := typ.TypeName
		if name == "" {
			name = typ.Type.Name
		}
		if name != "" {
			types[id] = name
		}
	}
	priorities := make(map[string]string, len(raw.EntityData.Priorities))
	for id, pri := range raw.EntityData.Priorities {
		name := pri.PriorityName
		if name == "" {
			name = pri.Priority.Name
		}
		if name != "" {
			priorities[id] = name
		}
	}
	projects := make(map[int]string, len(raw.Projects))
	for _, p := range raw.Projects {
		if p.ID != 0 && p.Key != "" {
			projects[p.ID] = p.Key
		}
	}

	seen := make(map[string]struct{}, len(raw.Issues))
	for _, item := range raw.Issues {
		key := item.Key
		if key != "" {
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
		}

		status := board.Statuses[item.StatusID]
		if status == "" {
			if field, ok := findStatusExtraField(item.ExtraFields); ok {
				if field.StatusEntry != nil && field.StatusEntry.Name != "" {
					status = field.StatusEntry.Name
				} else if field.Text != "" {
					status = field.Text
				}
			}
		}
		if status == "" && item.Status != nil && item.Status.Name != "" {
			status = item.Status.Name
		}
		if status == "" {
			status = "Unknown"
			board.Warnings = append(board.Warnings, fmt.Sprintf("unknown status for issue %s (statusId %q)", key, item.StatusID))
		}

		extra := make(map[string]string, len(item.ExtraFields))
		for _, f := range item.ExtraFields {
			id := strings.TrimSpace(f.ID)
			if id == "" {
				id = strings.TrimSpace(f.Label)
			}
			if id == "" || id == "status" {
				continue
			}
			val := cleanHTMLText(f.HTML)
			if val == "" {
				val = strings.TrimSpace(f.Text)
			}
			if val != "" {
				extra[id] = val
			}
		}
		projectKey := projects[item.ProjectID]
		if projectKey == "" {
			if idx := strings.IndexByte(key, '-'); idx > 0 {
				projectKey = key[:idx]
			}
		}
		storyPoints := ""
		if item.EstimateStatistic != nil {
			storyPoints = strings.TrimSpace(item.EstimateStatistic.StatFieldValue.Text)
			if storyPoints == "" && item.EstimateStatistic.StatFieldValue.Value != nil {
				storyPoints = strconv.FormatFloat(*item.EstimateStatistic.StatFieldValue.Value, 'f', -1, 64)
			}
		}
		board.Issues = append(board.Issues, BoardIssue{
			ID:           item.ID,
			Key:          key,
			Summary:      item.Summary,
			StatusID:     item.StatusID,
			Status:       status,
			Epic:         item.Epic,
			Assignee:     item.Assignee,
			AssigneeName: item.AssigneeName,
			Priority:     priorities[item.PriorityID],
			StoryPoints:  storyPoints,
			TypeID:       item.TypeID,
			Type:         types[item.TypeID],
			ProjectID:    item.ProjectID,
			ProjectKey:   projectKey,
			ExtraFields:  extra,
			Hidden:       item.Hidden,
			Done:         item.Done,
		})
	}
	return board, nil
}

func findStatusExtraField(fields []extraFieldRaw) (extraFieldRaw, bool) {
	for _, f := range fields {
		if f.ID == "status" {
			return f, true
		}
	}
	return extraFieldRaw{}, false
}

func parseBoardSprints(raw []boardSprintRaw) []BoardSprint {
	out := make([]BoardSprint, 0, len(raw))
	for _, item := range raw {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		issueIDs := make([]int64, 0, len(item.IssueIDs))
		seenIDs := map[int64]struct{}{}
		for _, id := range item.IssueIDs {
			if id == 0 {
				continue
			}
			if _, dup := seenIDs[id]; dup {
				continue
			}
			seenIDs[id] = struct{}{}
			issueIDs = append(issueIDs, id)
		}
		out = append(out, BoardSprint{
			ID:            item.ID,
			Sequence:      item.Sequence,
			Name:          name,
			State:         strings.ToUpper(strings.TrimSpace(item.State)),
			StartDate:     normalizeSprintDate(item.StartDate),
			EndDate:       normalizeSprintDate(item.EndDate),
			ActivatedDate: normalizeSprintDate(item.ActivatedDate),
			CompleteDate:  normalizeSprintDate(item.CompleteDate),
			IssueIDs:      issueIDs,
		})
	}
	return out
}

func normalizeSprintDate(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	for _, layout := range []string{
		"02/Jan/06 3:04 PM",
		"2/Jan/06 3:04 PM",
		"02/Jan/2006 3:04 PM",
		"2/Jan/2006 3:04 PM",
		"02/Jan/06",
		"2/Jan/06",
		"02/Jan/2006",
		"2/Jan/2006",
	} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed.Format("2006-01-02")
		}
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05.000Z", "2006-01-02"} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed.Format("2006-01-02")
		}
	}
	return raw
}
