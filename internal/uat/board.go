// Package uat parses Jira board and issue payloads and builds the daily UAT
// checker report model.
package uat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// BoardIssue is a single issue card from the GreenHopper backlog response.
type BoardIssue struct {
	Key          string
	Summary      string
	StatusID     string
	Status       string
	Epic         string
	AssigneeName string
	Hidden       bool
	Done         bool
}

// Board is the parsed GreenHopper board response.
type Board struct {
	Issues   []BoardIssue
	Statuses map[string]string // statusId -> statusName
	Warnings []string
}

type boardRaw struct {
	Issues     []boardIssueRaw `json:"issues"`
	EntityData struct {
		Statuses map[string]entityStatusRaw `json:"statuses"`
	} `json:"entityData"`
}

type boardIssueRaw struct {
	Key          string          `json:"key"`
	Summary      string          `json:"summary"`
	StatusID     string          `json:"statusId"`
	Hidden       bool            `json:"hidden"`
	Done         bool            `json:"done"`
	Epic         string          `json:"epic"`
	AssigneeName string          `json:"assigneeName"`
	ExtraFields  []extraFieldRaw `json:"extraFields"`
	Status       *struct {
		Name string `json:"name"`
	} `json:"status"`
}

type extraFieldRaw struct {
	ID          string `json:"id"`
	Text        string `json:"text"`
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

		board.Issues = append(board.Issues, BoardIssue{
			Key:          key,
			Summary:      item.Summary,
			StatusID:     item.StatusID,
			Status:       status,
			Epic:         item.Epic,
			AssigneeName: item.AssigneeName,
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
