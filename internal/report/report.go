// Package report renders the daily UAT checker as a self-contained HTML file.
package report

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"math"
	"net/url"
	"sort"
	"strconv"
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
	"orDash":                orDash,
	"sourceLabel":           sourceLabel,
	"deltaText":             deltaText,
	"formatTime":            formatTime,
	"summaryLabel":          summaryLabel,
	"developerName":         developerName,
	"dimensionValue":        dimensionValue,
	"assigneeOptions":       assigneeOptions,
	"filterGroups":          filterGroups,
	"statusColumns":         statusColumns,
	"caseBuckets":           caseBuckets,
	"caseKey":               caseKeyForStatus,
	"developerCounts":       developerCounts,
	"averageDelta":          averageDelta,
	"effortSummary":         effortSummary,
	"developerEffortCounts": developerEffortCounts,
	"effortNumber":          effortNumber,
	"effortOutcomeText":     effortOutcomeText,
	"effortOutcomeClass":    effortOutcomeClass,
	"sprintDisplay":         sprintDisplay,
	"sprintStateLabel":      sprintStateLabel,
	"sprintStateClass":      sprintStateClass,
	"sprintDateRange":       sprintDateRange,
	"sprintProgress":        sprintProgress,
	"sprintProgressLabel":   sprintProgressLabel,
	"searchText":            searchText,
	"failureSearchText":     failureSearchText,
	"jiraLink":              jiraLink,
	"failureData":           failureData,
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

type caseBucket struct {
	Key   string
	Label string
	Count int
}

var knownCaseBuckets = []caseBucket{
	{Key: "new", Label: "New (Not Accepted)"},
	{Key: "accepted", Label: "Accepted (Not In Development)"},
	{Key: "in_development", Label: "In Development"},
	{Key: "in_testing", Label: "In Testing"},
	{Key: "infosec", Label: "InfoSec"},
	{Key: "in_uat", Label: "In UAT"},
	{Key: "uat_wait", Label: "UAT Wait"},
	{Key: "uat_sign_off", Label: "UAT Sign-Off"},
	{Key: "dev_hold", Label: "Dev Hold"},
	{Key: "done", Label: "Done"},
	{Key: "rejected", Label: "Rejected"},
	{Key: "confirmed_reject", Label: "Confirmed Reject"},
}

func normalizeStatusName(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(s)), " "))
}

var knownStatusKeys = map[string]string{
	"new":              "new",
	"accepted":         "accepted",
	"in development":   "in_development",
	"in testing":       "in_testing",
	"infosec":          "infosec",
	"in uat":           "in_uat",
	"uat wait":         "uat_wait",
	"uat sign off":     "uat_sign_off",
	"dev hold":         "dev_hold",
	"done":             "done",
	"rejected":         "rejected",
	"confirmed reject": "confirmed_reject",
}

// caseKeyForStatus maps a Jira status onto a stable case bucket key, including
// explicit buckets for New (not accepted) and Accepted (not in development).
func caseKeyForStatus(status string) string {
	normalized := normalizeStatusName(status)
	if normalized == "" {
		return "other:unknown"
	}
	if key, ok := knownStatusKeys[normalized]; ok {
		return key
	}
	return "other:" + normalized
}

// caseBuckets returns the case overview counts in a stable workflow order.
// Known buckets (including New/Accepted) are always present when there are
// issues; unknown statuses found in the report are appended.
func caseBuckets(r *uat.Report) []caseBucket {
	if r == nil {
		return nil
	}
	issues := universe(r)
	if len(issues) == 0 {
		return nil
	}
	counts := map[string]int{}
	unknownLabels := map[string]string{}
	for _, issue := range issues {
		key := caseKeyForStatus(issue.Status)
		counts[key]++
		if strings.HasPrefix(key, "other:") {
			label := strings.TrimSpace(issue.Status)
			if label == "" {
				label = "Unknown"
			}
			unknownLabels[key] = label
		}
	}
	out := make([]caseBucket, 0, len(knownCaseBuckets)+len(unknownLabels))
	for _, known := range knownCaseBuckets {
		b := known
		b.Count = counts[b.Key]
		out = append(out, b)
	}
	otherKeys := make([]string, 0, len(unknownLabels))
	for key := range unknownLabels {
		otherKeys = append(otherKeys, key)
	}
	sort.SliceStable(otherKeys, func(i, j int) bool {
		if counts[otherKeys[i]] != counts[otherKeys[j]] {
			return counts[otherKeys[i]] > counts[otherKeys[j]]
		}
		return unknownLabels[otherKeys[i]] < unknownLabels[otherKeys[j]]
	})
	for _, key := range otherKeys {
		out = append(out, caseBucket{Key: key, Label: unknownLabels[key], Count: counts[key]})
	}
	return out
}

// statusColumns returns the ordered workflow case columns for the Cases by
// Developer table and case overview.
func statusColumns(r *uat.Report) []caseBucket {
	return caseBuckets(r)
}

type developerCount struct {
	Value      string
	Label      string
	Total      int
	Counts     map[string]int
	Overdue    int
	DueToday   int
	DeltaSum   int
	DeltaCount int
}

func averageDelta(dc developerCount) string {
	if dc.DeltaCount == 0 {
		return "—"
	}
	return fmt.Sprintf("%+.1f d", float64(dc.DeltaSum)/float64(dc.DeltaCount))
}

// developerCounts builds per-team-member workflow case counts and UAT delta
// stats from the scoped issue universe for the Cases by Developer breakdown.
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
		out[idx].Counts[caseKeyForStatus(issue.Status)]++
		if issue.HasEffective {
			out[idx].DeltaSum += issue.DeltaDays
			out[idx].DeltaCount++
			switch {
			case issue.DeltaDays < 0:
				out[idx].Overdue++
			case issue.DeltaDays == 0:
				out[idx].DueToday++
			}
		}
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

func sprintDisplay(s string) string {
	if trimmed := strings.TrimSpace(s); trimmed != "" {
		return trimmed
	}
	return "No sprint"
}

func sprintStateLabel(state string) string {
	switch strings.ToUpper(strings.TrimSpace(state)) {
	case "ACTIVE":
		return "Active"
	case "FUTURE":
		return "Future"
	case "CLOSED":
		return "Completed"
	default:
		return "Sprint"
	}
}

func sprintStateClass(state string) string {
	switch strings.ToUpper(strings.TrimSpace(state)) {
	case "ACTIVE":
		return "active"
	case "FUTURE":
		return "future"
	case "CLOSED":
		return "closed"
	default:
		return "other"
	}
}

func parseSprintDate(raw string) (time.Time, bool) {
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}

func sprintDateRange(s uat.SprintSummary) string {
	start, startOK := parseSprintDate(s.StartDate)
	end, endOK := parseSprintDate(s.EndDate)
	switch {
	case startOK && endOK:
		if start.Equal(end) {
			return start.Format("02 Jan 2006")
		}
		if start.Year() == end.Year() {
			return start.Format("02 Jan") + " – " + end.Format("02 Jan 2006")
		}
		return start.Format("02 Jan 2006") + " – " + end.Format("02 Jan 2006")
	case startOK:
		return "From " + start.Format("02 Jan 2006")
	case endOK:
		return "Until " + end.Format("02 Jan 2006")
	default:
		return "Dates unavailable"
	}
}

func sprintProgress(s uat.SprintSummary, todayRaw string) int {
	if strings.EqualFold(strings.TrimSpace(s.State), "CLOSED") {
		return 100
	}
	start, startOK := parseSprintDate(s.StartDate)
	end, endOK := parseSprintDate(s.EndDate)
	today, todayOK := parseSprintDate(todayRaw)
	if !startOK || !endOK || !todayOK || end.Before(start) {
		return 0
	}
	if today.After(end) {
		return 100
	}
	if today.Before(start) {
		return 0
	}
	total := int(end.Sub(start).Hours()/24) + 1
	if total <= 0 {
		return 0
	}
	elapsed := int(today.Sub(start).Hours()/24) + 1
	pct := elapsed * 100 / total
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func sprintProgressLabel(s uat.SprintSummary, todayRaw string) string {
	if strings.EqualFold(strings.TrimSpace(s.State), "CLOSED") {
		return "Completed"
	}
	start, startOK := parseSprintDate(s.StartDate)
	end, endOK := parseSprintDate(s.EndDate)
	today, todayOK := parseSprintDate(todayRaw)
	if !startOK || !endOK || !todayOK || end.Before(start) {
		return "Dates unavailable"
	}
	if today.Before(start) {
		days := int(start.Sub(today).Hours() / 24)
		if days <= 1 {
			return "Starts tomorrow"
		}
		return fmt.Sprintf("Starts in %d days", days)
	}
	if today.After(end) {
		return "Ended"
	}
	total := int(end.Sub(start).Hours()/24) + 1
	elapsed := int(today.Sub(start).Hours()/24) + 1
	if total < 1 {
		total = 1
	}
	if elapsed > total {
		elapsed = total
	}
	return fmt.Sprintf("Day %d of %d", elapsed, total)
}

// parseReportNumber extracts an effort value as hours using the UAT effort parser.
func parseReportNumber(raw string) (float64, bool) {
	return uat.ParseEffortNumber(raw)
}

func formatReportNumber(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-0" {
		s = "0"
	}
	return s
}

// effortNumber returns the normalized numeric value for HTML data attributes
// so client-side summing does not have to parse units/commas.
func effortNumber(raw string) string {
	v, ok := parseReportNumber(raw)
	if !ok {
		return ""
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// effortOutcome converts planned minus done hours into plain-language wording.
// Positive values are remaining hours; negative values are overdone hours and
// receive the orange overdone style.
func effortOutcome(delta float64) (string, string) {
	delta = math.Round(delta*100) / 100
	switch {
	case delta < 0:
		v := -delta
		return fmt.Sprintf("%s %s overdone", formatReportNumber(v), hoursUnit(v)), "effort-overdone"
	case delta > 0:
		return fmt.Sprintf("%s %s remaining", formatReportNumber(delta), hoursUnit(delta)), "effort-remaining"
	default:
		return "On plan", "effort-on-plan"
	}
}

func hoursUnit(v float64) string {
	if math.Abs(v) == 1 {
		return "hr"
	}
	return "hrs"
}

func effortOutcomeText(ri uat.ReportIssue) string {
	planned, plannedOK := parseReportNumber(ri.PlannedEffort)
	done, doneOK := parseReportNumber(ri.DoneEffort)
	if !plannedOK || !doneOK {
		return "—"
	}
	text, _ := effortOutcome(planned - done)
	return text
}

func effortOutcomeClass(ri uat.ReportIssue) string {
	planned, plannedOK := parseReportNumber(ri.PlannedEffort)
	done, doneOK := parseReportNumber(ri.DoneEffort)
	if !plannedOK || !doneOK {
		return ""
	}
	_, class := effortOutcome(planned - done)
	return class
}

type effortSummaryView struct {
	PlannedDev string
	PlannedQA  string
	Planned    string
	Done       string
	Delta      string
	DeltaClass string
}

func effortSummary(r *uat.Report) effortSummaryView {
	out := effortSummaryView{PlannedDev: "—", PlannedQA: "—", Planned: "—", Done: "—", Delta: "—"}
	if r == nil {
		return out
	}
	var devSum, qaSum, plannedSum, doneSum float64
	var devCount, qaCount, plannedCount, doneCount int
	for _, issue := range universe(r) {
		if v, ok := parseReportNumber(issue.PlannedDevEffort); ok {
			devSum += v
			devCount++
		}
		if v, ok := parseReportNumber(issue.PlannedQAEffort); ok {
			qaSum += v
			qaCount++
		}
		if v, ok := parseReportNumber(issue.PlannedEffort); ok {
			plannedSum += v
			plannedCount++
		}
		if v, ok := parseReportNumber(issue.DoneEffort); ok {
			doneSum += v
			doneCount++
		}
	}
	if devCount > 0 {
		out.PlannedDev = formatReportNumber(devSum)
	}
	if qaCount > 0 {
		out.PlannedQA = formatReportNumber(qaSum)
	}
	if plannedCount > 0 {
		out.Planned = formatReportNumber(plannedSum)
	}
	if doneCount > 0 {
		out.Done = formatReportNumber(doneSum)
	}
	if plannedCount > 0 && doneCount > 0 {
		out.Delta, out.DeltaClass = effortOutcome(plannedSum - doneSum)
	}
	return out
}

type developerEffort struct {
	Value      string
	Label      string
	Issues     int
	PlannedDev string
	PlannedQA  string
	Planned    string
	Done       string
	Delta      string
	DeltaClass string
}

func developerEffortCounts(r *uat.Report) []developerEffort {
	if r == nil {
		return nil
	}
	issues := universe(r)
	if len(issues) == 0 {
		return nil
	}
	type sums struct {
		issues                                     int
		dev, qa, planned, done                     float64
		devCount, qaCount, plannedCount, doneCount int
	}
	var order []string
	values := map[string]*sums{}
	labels := map[string]string{}
	for _, issue := range issues {
		value := developerName(issue.AssigneeName, issue.Assignee)
		if _, ok := values[value]; !ok {
			order = append(order, value)
			values[value] = &sums{}
			labels[value] = value
			if value == "—" {
				labels[value] = "Unassigned"
			}
		}
		s := values[value]
		s.issues++
		if v, ok := parseReportNumber(issue.PlannedDevEffort); ok {
			s.dev += v
			s.devCount++
		}
		if v, ok := parseReportNumber(issue.PlannedQAEffort); ok {
			s.qa += v
			s.qaCount++
		}
		if v, ok := parseReportNumber(issue.PlannedEffort); ok {
			s.planned += v
			s.plannedCount++
		}
		if v, ok := parseReportNumber(issue.DoneEffort); ok {
			s.done += v
			s.doneCount++
		}
	}
	out := make([]developerEffort, 0, len(order))
	for _, value := range order {
		s := values[value]
		row := developerEffort{
			Value: value, Label: labels[value], Issues: s.issues,
			PlannedDev: "—", PlannedQA: "—", Planned: "—", Done: "—", Delta: "—",
		}
		if s.devCount > 0 {
			row.PlannedDev = formatReportNumber(s.dev)
		}
		if s.qaCount > 0 {
			row.PlannedQA = formatReportNumber(s.qa)
		}
		if s.plannedCount > 0 {
			row.Planned = formatReportNumber(s.planned)
		}
		if s.doneCount > 0 {
			row.Done = formatReportNumber(s.done)
		}
		if s.plannedCount > 0 && s.doneCount > 0 {
			row.Delta, row.DeltaClass = effortOutcome(s.planned - s.done)
		}
		out = append(out, row)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Issues != out[j].Issues {
			return out[i].Issues > out[j].Issues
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

// searchText returns every searchable field of an issue row. Row templates
// include the same text in data-search so search matches identically in the
// complete table and duplicated risk/InfoSec tables.
func searchText(ri uat.ReportIssue) string {
	parts := []string{
		ri.Key, ri.Summary, ri.Status, developerName(ri.AssigneeName, ri.Assignee),
		ri.IssueType, ri.Priority, ri.StoryPoints, ri.Sprint, sprintDisplay(ri.Sprint),
		ri.PlannedDevEffort, ri.PlannedQAEffort,
		ri.PlannedEffort, ri.DoneEffort, ri.EffortDelta, effortOutcomeText(ri), ri.DeliveryTeam, ri.Epic,
		ri.PlannedUAT, ri.AmendedUAT, ri.ActualUAT, ri.EffectiveUAT, ri.EffectiveSource,
		ri.InfoSecStatus, ri.InfoSecSignOffDate, ri.RequestCategory, ri.BusinessFeature,
		ri.Product, strings.Join(ri.Notes, " "),
	}
	return strings.Join(parts, " ")
}

func failureSearchText(f uat.FetchFailure) string {
	parts := []string{
		f.Key, f.Summary, f.Status, developerName(f.AssigneeName, f.Assignee),
		f.IssueType, f.Priority, f.StoryPoints, f.Sprint, sprintDisplay(f.Sprint),
		f.DeliveryTeam, f.BusinessFeature,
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
			Sprint:          failure.Sprint,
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
		{"sprint", "Sprint", func(i uat.ReportIssue) string { return dimensionValue(i.Sprint) }, "No sprint"},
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
