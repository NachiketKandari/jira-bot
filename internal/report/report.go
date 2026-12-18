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
	"orDash":            orDash,
	"sourceLabel":       sourceLabel,
	"deltaText":         deltaText,
	"formatTime":        formatTime,
	"summaryLabel":      summaryLabel,
	"developerName":     developerName,
	"dimensionValue":    dimensionValue,
	"assigneeOptions":   assigneeOptions,
	"filterGroups":      filterGroups,
	"statusColumns":     statusColumns,
	"developerCounts":   developerCounts,
	"searchText":        searchText,
	"failureSearchText": failureSearchText,
	"jiraLink":          jiraLink,
	"failureData":       failureData,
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

type filterGroup struct {
	Key     string
	Label   string
	Options []assigneeOption
}

type developerCount struct {
	Value  string
	Label  string
	Total  int
	Counts map[string]int
}

// statusColumns returns the ordered workflow status columns for the developer
// case breakdown, matching the status breakdown table.
func statusColumns(r *uat.Report) []string {
	if r == nil {
		return nil
	}
	if len(r.StatusCounts) > 0 {
		out := make([]string, 0, len(r.StatusCounts))
		for _, sc := range r.StatusCounts {
			out = append(out, sc.Status)
		}
		return out
	}
	counts := map[string]int{}
	for _, issue := range universe(r) {
		counts[dimensionValue(issue.Status)]++
	}
	type pair struct {
		status string
		count  int
	}
	pairs := make([]pair, 0, len(counts))
	for status, count := range counts {
		pairs = append(pairs, pair{status: status, count: count})
	}
	sort.SliceStable(pairs, func(i, j int) bool {
		if pairs[i].count != pairs[j].count {
			return pairs[i].count > pairs[j].count
		}
		return strings.ToLower(pairs[i].status) < strings.ToLower(pairs[j].status)
	})
	out := make([]string, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, p.status)
	}
	return out
}

// developerCounts builds per-team-member workflow case counts from the scoped
// issue universe for the "Cases by Developer" breakdown.
func developerCounts(r *uat.Report) []developerCount {
	if r == nil {
		return nil
	}
	issues := universe(r)
	if len(issues) == 0 {
		return nil
	}
	index := map[string]int{}
	var out []developerCount
	for _, issue := range issues {
		value := developerName(issue.AssigneeName, issue.Assignee)
		idx, ok := index[value]
		if !ok {
			label := value
			if label == "—" {
				label = "Unassigned"
			}
			index[value] = len(out)
			out = append(out, developerCount{
				Value:  value,
				Label:  label,
				Counts: map[string]int{},
			})
			idx = index[value]
		}
		out[idx].Total++
		out[idx].Counts[dimensionValue(issue.Status)]++
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Total != out[j].Total {
			return out[i].Total > out[j].Total
		}
		li := strings.ToLower(out[i].Label)
		lj := strings.ToLower(out[j].Label)
		if li != lj {
			return li < lj
		}
		return out[i].Value < out[j].Value
	})
	return out
}

func dimensionValue(s string) string {
	if trimmed := strings.TrimSpace(s); trimmed != "" {
		return trimmed
	}
	return "—"
}

// searchText returns every searchable field of an issue row. Row templates
// include the same text in data-search so search matches identically in the
// complete table and duplicated risk/InfoSec tables.
func searchText(ri uat.ReportIssue) string {
	parts := []string{
		ri.Key, ri.Summary, ri.Status, developerName(ri.AssigneeName, ri.Assignee),
		ri.IssueType, ri.Priority, ri.StoryPoints, ri.DeliveryTeam, ri.Epic,
		ri.PlannedUAT, ri.AmendedUAT, ri.ActualUAT, ri.EffectiveUAT, ri.EffectiveSource,
		ri.InfoSecStatus, ri.InfoSecSignOffDate, ri.RequestCategory, ri.BusinessFeature,
		ri.Product, strings.Join(ri.Notes, " "),
	}
	return strings.Join(parts, " ")
}

func failureSearchText(f uat.FetchFailure) string {
	parts := []string{
		f.Key, f.Summary, f.Status, developerName(f.AssigneeName, f.Assignee),
		f.IssueType, f.Priority, f.StoryPoints, f.DeliveryTeam, f.BusinessFeature,
		f.RequestCategory, f.Product, f.Error,
	}
	return strings.Join(parts, " ")
}

// universe returns the distinct issue rows used to build filter choices. The
// complete manager list is used when present; otherwise sections/failures are
// combined so partial report models still render useful filters.
func universe(r *uat.Report) []uat.ReportIssue {
	if r == nil {
		return nil
	}
	if len(r.AllIssues) > 0 {
		return r.AllIssues
	}
	var out []uat.ReportIssue
	for _, list := range [][]uat.ReportIssue{
		r.UATMiss, r.DueToday, r.UATWindow, r.FutureUAT, r.NoUATDate, r.InfoSec, r.UATSignOff,
	} {
		out = append(out, list...)
	}
	for _, failure := range r.FetchFailed {
		out = append(out, uat.ReportIssue{
			Key:             failure.Key,
			Summary:         failure.Summary,
			Status:          failure.Status,
			Stage:           failure.Stage,
			Assignee:        failure.Assignee,
			AssigneeName:    failure.AssigneeName,
			IssueType:       failure.IssueType,
			Priority:        failure.Priority,
			StoryPoints:     failure.StoryPoints,
			DeliveryTeam:    failure.DeliveryTeam,
			BusinessFeature: failure.BusinessFeature,
			RequestCategory: failure.RequestCategory,
			Product:         failure.Product,
		})
	}
	return out
}

func buildOptions(issues []uat.ReportIssue, valueFn func(uat.ReportIssue) string, emptyLabel string) []assigneeOption {
	index := map[string]int{}
	var options []assigneeOption
	for _, issue := range issues {
		value := valueFn(issue)
		idx, ok := index[value]
		if !ok {
			label := value
			if value == "—" && emptyLabel != "" {
				label = emptyLabel
			}
			index[value] = len(options)
			options = append(options, assigneeOption{Value: value, Label: label})
			idx = index[value]
		}
		options[idx].Count++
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

// assigneeOptions returns the distinct developers present in the report for
// the interactive HTML developer filter.
func assigneeOptions(r *uat.Report) []assigneeOption {
	if r == nil {
		return nil
	}
	// Preserve per-section occurrence counts when the complete list is absent
	// (legacy minimal report models), matching the visible tables.
	if len(r.AllIssues) == 0 {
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
		for _, list := range [][]uat.ReportIssue{
			r.UATMiss, r.DueToday, r.UATWindow, r.FutureUAT, r.NoUATDate, r.InfoSec, r.UATSignOff,
		} {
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
	return buildOptions(universe(r), func(issue uat.ReportIssue) string {
		return developerName(issue.AssigneeName, issue.Assignee)
	}, "Unassigned")
}

// filterGroups returns the interactive dashboard filter dimensions and their
// distinct values with counts.
func filterGroups(r *uat.Report) []filterGroup {
	if r == nil {
		return nil
	}
	issues := universe(r)
	if len(issues) == 0 {
		return nil
	}
	defs := []struct {
		key        string
		label      string
		value      func(uat.ReportIssue) string
		emptyLabel string
	}{
		{"assignee", "Developer", func(i uat.ReportIssue) string { return developerName(i.AssigneeName, i.Assignee) }, "Unassigned"},
		{"team", "Delivery Team", func(i uat.ReportIssue) string { return dimensionValue(i.DeliveryTeam) }, "Not set"},
		{"status", "Status", func(i uat.ReportIssue) string { return dimensionValue(i.Status) }, "Unknown"},
		{"type", "Issue Type", func(i uat.ReportIssue) string { return dimensionValue(i.IssueType) }, "Not set"},
		{"priority", "Priority", func(i uat.ReportIssue) string { return dimensionValue(i.Priority) }, "Not set"},
		{"feature", "Business Feature", func(i uat.ReportIssue) string { return dimensionValue(i.BusinessFeature) }, "Not set"},
		{"category", "Request Category", func(i uat.ReportIssue) string { return dimensionValue(i.RequestCategory) }, "Not set"},
		{"product", "Product", func(i uat.ReportIssue) string { return dimensionValue(i.Product) }, "Not set"},
	}
	out := make([]filterGroup, 0, len(defs))
	for _, def := range defs {
		options := buildOptions(issues, def.value, def.emptyLabel)
		if len(options) == 0 {
			continue
		}
		// Omit dimension groups that are unset on every issue (for example a
		// Product field that is not configured on this Jira screen).
		if len(options) == 1 && options[0].Value == "—" && def.key != "assignee" && def.key != "status" {
			continue
		}
		out = append(out, filterGroup{Key: def.key, Label: def.label, Options: options})
	}
	return out
}
