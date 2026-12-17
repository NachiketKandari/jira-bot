// Package report renders the daily UAT checker as a self-contained HTML file.
package report

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"sort"
	"strings"
	"time"

	"jira-automation/internal/uat"
)

// Render renders r as a self-contained HTML document (inline CSS and inline
// JavaScript, no external assets). All dynamic text is escaped by html/template.
func Render(r *uat.Report) ([]byte, error) {
	if r == nil {
		return nil, errors.New("report: nil report")
	}
	var buf bytes.Buffer
	if err := pageTemplate.Execute(&buf, r); err != nil {
		return nil, fmt.Errorf("render report: %w", err)
	}
	return buf.Bytes(), nil
}

var pageTemplate = template.Must(template.New("report").Funcs(template.FuncMap{
	"orDash":          orDash,
	"sourceLabel":     sourceLabel,
	"deltaText":       deltaText,
	"formatTime":      formatTime,
	"summaryLabel":    summaryLabel,
	"developerName":   developerName,
	"assigneeOptions": assigneeOptions,
	"jiraLink":        jiraLink,
	"failureData":     failureData,
}).Parse(pageHTML))

type failureView struct {
	BaseURL  string
	Failures []uat.FetchFailure
}

func failureData(baseURL string, failures []uat.FetchFailure) failureView {
	return failureView{BaseURL: baseURL, Failures: failures}
}

func jiraLink(baseURL, key string) string {
	return strings.TrimRight(baseURL, "/") + "/browse/" + url.PathEscape(key)
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func sourceLabel(s string) string {
	switch s {
	case "amended":
		return "Amended"
	case "planned":
		return "Planned"
	default:
		return ""
	}
}

func deltaText(ri uat.ReportIssue) string {
	if !ri.HasEffective {
		return "—"
	}
	switch {
	case ri.DeltaDays < 0:
		return fmt.Sprintf("Overdue %dd", -ri.DeltaDays)
	case ri.DeltaDays == 0:
		return "Due today"
	case ri.DeltaDays == 1:
		return "Tomorrow"
	default:
		return fmt.Sprintf("In %dd", ri.DeltaDays)
	}
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("Mon 02 Jan 2006, 15:04 MST")
}

func summaryLabel(s string) string {
	if s == "" {
		return "— (summary not loaded)"
	}
	return s
}

func developerName(name, id string) string {
	if trimmed := strings.TrimSpace(name); trimmed != "" {
		return trimmed
	}
	if trimmed := strings.TrimSpace(id); trimmed != "" {
		return trimmed
	}
	return "—"
}

type assigneeOption struct {
	Value string
	Label string
	Count int
}

// assigneeOptions returns the distinct developers present in the report for
// the interactive HTML assignee filter, preserving counts across all sections.
func assigneeOptions(r *uat.Report) []assigneeOption {
	if r == nil {
		return nil
	}
	index := map[string]int{}
	var options []assigneeOption
	add := func(name, id string) {
		value := developerName(name, id)
		idx, ok := index[value]
		if !ok {
			label := value
			if value == "—" {
				label = "Unassigned"
			}
			index[value] = len(options)
			options = append(options, assigneeOption{Value: value, Label: label})
			idx = index[value]
		}
		options[idx].Count++
	}
	lists := [][]uat.ReportIssue{
		r.UATMiss, r.DueToday, r.UATWindow, r.NoUATDate, r.InfoSec, r.UATSignOff,
	}
	for _, list := range lists {
		for _, issue := range list {
			add(issue.AssigneeName, issue.Assignee)
		}
	}
	for _, failure := range r.FetchFailed {
		add(failure.AssigneeName, failure.Assignee)
	}
	sort.SliceStable(options, func(i, j int) bool {
		li := strings.ToLower(options[i].Label)
		lj := strings.ToLower(options[j].Label)
		if li != lj {
			return li < lj
		}
		return options[i].Value < options[j].Value
	})
	return options
}
