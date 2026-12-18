package uat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// IssueFieldIDs are the Jira custom field ids configured for UAT extraction.
type IssueFieldIDs struct {
	PlannedUAT         string
	AmendedUAT         string
	InfoSecStatus      string
	ActualUAT          string
	InfoSecSignOffDate string
	DeliveryTeam       string
	BusinessFeature    string
	RequestCategory    string
	Product            string
	PlannedDevEffort   string
	PlannedQAEffort    string
	TotalEffort        string
	ActualEffort       string
	Sprint             string
}

// IssueDetails is the data extracted from the per-issue AjaxIssueAction
// response.
type IssueDetails struct {
	Key                string
	Summary            string
	Status             string
	IssueType          string
	Priority           string
	AssigneeID         string
	AssigneeName       string
	PlannedUAT         string // normalized YYYY-MM-DD when valid, else raw value
	AmendedUAT         string // normalized YYYY-MM-DD when valid, else raw value
	ActualUAT          string
	InfoSecSignOffDate string
	InfoSecStatus      string
	DeliveryTeam       string
	BusinessFeature    string
	RequestCategory    string
	Product            string
	PlannedDevEffort   string
	PlannedQAEffort    string
	TotalEffort        string
	ActualEffort       string
	Sprint             string
}

type issueRaw struct {
	Issue struct {
		Key     string `json:"key"`
		Summary string `json:"summary"`
		Status  struct {
			Name string `json:"name"`
		} `json:"status"`
	} `json:"issue"`
	Panels struct {
		LeftPanels  []panelRaw `json:"leftPanels"`
		RightPanels []panelRaw `json:"rightPanels"`
	} `json:"panels"`
}

type panelRaw struct {
	ID   string `json:"id"`
	HTML string `json:"html"`
}

var (
	timeTagRe      = regexp.MustCompile(`(?is)<time\b[^>]*>`)
	datetimeAttrRe = regexp.MustCompile(`(?is)(?:^|\s)datetime\s*=\s*["']([^"']+)["']`)
	titleAttrRe    = regexp.MustCompile(`(?is)(?:^|\s)title\s*=\s*["']([^"']+)["']`)
	slashMonthRe   = regexp.MustCompile(`^(\d{1,2})/([A-Za-z]{3})/(\d{2}|\d{4})(?:\s+\d{1,2}:\d{2}(?:\s*[AaPp][Mm])?)?$`)
	slashDateRe    = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})/(\d{4})(?:\s+\d{1,2}:\d{2}(?:\s*[AaPp][Mm])?)?$`)
	assigneeIDRe   = regexp.MustCompile(`(?i)(?:^|\s)id\s*=\s*["']issue_summary_assignee_([^"']+)["']`)
	tagRe          = regexp.MustCompile(`<[^>]*>`)
)

var monthNames = map[string]time.Month{
	"jan": time.January, "feb": time.February, "mar": time.March,
	"apr": time.April, "may": time.May, "jun": time.June,
	"jul": time.July, "aug": time.August, "sep": time.September,
	"oct": time.October, "nov": time.November, "dec": time.December,
}

// ParseIssueDetails parses the per-issue response using the core date/InfoSec
// fields. Call ParseIssueDetailsWithFields when dimension fields are configured.
func ParseIssueDetails(data []byte, plannedField, amendedField, infoSecField string) (IssueDetails, error) {
	return ParseIssueDetailsWithFields(data, IssueFieldIDs{
		PlannedUAT:    plannedField,
		AmendedUAT:    amendedField,
		InfoSecStatus: infoSecField,
	})
}

// ParseIssueDetailsWithFields parses the per-issue JSON response. Dates are
// read from the datesmodule right panel scoped by field element id, and other
// fields from the details-module/peoplemodule panels.
func ParseIssueDetailsWithFields(data []byte, fields IssueFieldIDs) (IssueDetails, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return IssueDetails{}, errors.New("parse issue: empty response")
	}
	if trimmed[0] != '{' {
		return IssueDetails{}, errors.New("parse issue: expected JSON object")
	}
	var raw issueRaw
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return IssueDetails{}, fmt.Errorf("parse issue: %w", err)
	}

	details := IssueDetails{
		Key:     raw.Issue.Key,
		Summary: raw.Issue.Summary,
		Status:  raw.Issue.Status.Name,
	}

	datesHTML := panelHTMLByID(raw.Panels.RightPanels, "datesmodule")
	if datesHTML == "" {
		datesHTML = panelHTMLByID(raw.Panels.LeftPanels, "datesmodule")
	}
	details.PlannedUAT = extractScopedDate(datesHTML, strings.TrimSpace(fields.PlannedUAT))
	details.AmendedUAT = extractScopedDate(datesHTML, strings.TrimSpace(fields.AmendedUAT))
	details.ActualUAT = extractScopedDate(datesHTML, strings.TrimSpace(fields.ActualUAT))

	detailsHTML := panelHTMLByID(raw.Panels.LeftPanels, "details-module")
	if detailsHTML == "" {
		detailsHTML = panelHTMLByID(raw.Panels.RightPanels, "details-module")
	}
	if field := strings.TrimSpace(fields.InfoSecSignOffDate); field != "" {
		// The sign-off date may live in either the dates panel or the details
		// panel depending on the Jira issue screen configuration. Prefer a
		// valid date from the second panel over an invalid raw value in the first.
		for _, panelHTML := range []string{datesHTML, detailsHTML} {
			value := extractScopedDate(panelHTML, field)
			if value == "" {
				continue
			}
			if _, ok := ParseDate(value); ok {
				details.InfoSecSignOffDate = value
				break
			}
			if details.InfoSecSignOffDate == "" {
				details.InfoSecSignOffDate = value
			}
		}
	}
	if field := strings.TrimSpace(fields.InfoSecStatus); field != "" {
		details.InfoSecStatus = extractElementText(detailsHTML, field+"-val")
	}
	if field := strings.TrimSpace(fields.DeliveryTeam); field != "" {
		details.DeliveryTeam = extractElementText(detailsHTML, field+"-val")
	}
	if field := strings.TrimSpace(fields.BusinessFeature); field != "" {
		details.BusinessFeature = extractElementText(detailsHTML, field+"-val")
	}
	if field := strings.TrimSpace(fields.RequestCategory); field != "" {
		details.RequestCategory = extractElementText(detailsHTML, field+"-val")
	}
	if field := strings.TrimSpace(fields.Product); field != "" {
		details.Product = extractElementText(detailsHTML, field+"-val")
	}
	if field := strings.TrimSpace(fields.PlannedDevEffort); field != "" {
		details.PlannedDevEffort = cleanEffortText(extractElementText(detailsHTML, field+"-val"))
	}
	if field := strings.TrimSpace(fields.PlannedQAEffort); field != "" {
		details.PlannedQAEffort = cleanEffortText(extractElementText(detailsHTML, field+"-val"))
	}
	if field := strings.TrimSpace(fields.TotalEffort); field != "" {
		details.TotalEffort = cleanEffortText(extractElementText(detailsHTML, field+"-val"))
	}
	if field := strings.TrimSpace(fields.ActualEffort); field != "" {
		details.ActualEffort = cleanEffortText(extractElementText(detailsHTML, field+"-val"))
	}
	if field := strings.TrimSpace(fields.Sprint); field != "" {
		details.Sprint = cleanSprintText(extractElementText(detailsHTML, field+"-val"))
	}
	if details.ActualEffort == "" {
		timeHTML := panelHTMLByID(raw.Panels.RightPanels, "timetrackingmodule")
		if timeHTML == "" {
			timeHTML = panelHTMLByID(raw.Panels.LeftPanels, "timetrackingmodule")
		}
		if timeHTML != "" {
			details.ActualEffort = cleanEffortText(extractElementText(timeHTML, "tt_single_values_spent"))
		}
	}
	details.IssueType = extractElementText(detailsHTML, "type-val")
	details.Priority = extractElementText(detailsHTML, "priority-val")

	peopleHTML := panelHTMLByID(raw.Panels.LeftPanels, "peoplemodule")
	if peopleHTML == "" {
		peopleHTML = panelHTMLByID(raw.Panels.RightPanels, "peoplemodule")
	}
	if peopleHTML != "" {
		if m := assigneeIDRe.FindStringSubmatch(peopleHTML); len(m) == 2 {
			details.AssigneeID = strings.TrimSpace(m[1])
		}
		details.AssigneeName = extractElementText(peopleHTML, "assignee-val")
	}
	return details, nil
}

func panelHTMLByID(panels []panelRaw, id string) string {
	for _, p := range panels {
		if p.ID == id {
			return p.HTML
		}
	}
	return ""
}

// extractScopedDate finds id="<field>-val" and extracts a date from that
// element only. It prefers <time datetime="...">, then title="...", then the
// visible text (handling formats like 28/Sep/26 and 22/06/2026). Invalid raw
// values are returned so callers can surface a data-quality note.
func extractScopedDate(htmlText, field string) string {
	if field == "" || htmlText == "" {
		return ""
	}
	target := field + "-val"
	idx := findIDIndex(htmlText, target)
	if idx < 0 {
		return ""
	}
	tag, ok := openTagAt(htmlText, idx)
	if !ok || tag.contentStart < 0 || tag.closeStart < tag.contentStart {
		return ""
	}
	inner := htmlText[tag.contentStart:tag.closeStart]
	var invalid string
	try := func(raw string, unescape bool) (string, bool) {
		if unescape {
			raw = html.UnescapeString(raw)
		}
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return "", false
		}
		if normalized, ok := normalizeSourceDate(raw); ok {
			return normalized, true
		}
		if invalid == "" && looksLikeDate(raw) {
			invalid = raw
		}
		return "", false
	}
	// Prefer <time datetime="..."> on the field element itself or a nested
	// <time> element. Multiple values are tried so a non-date decoy does not
	// hide a later valid date.
	if tag.name == "time" {
		for _, m := range datetimeAttrRe.FindAllStringSubmatch(tag.text, -1) {
			if len(m) == 2 {
				if d, ok := try(m[1], true); ok {
					return d
				}
			}
		}
	}
	for _, timeTag := range timeTagRe.FindAllString(inner, -1) {
		for _, m := range datetimeAttrRe.FindAllStringSubmatch(timeTag, -1) {
			if len(m) == 2 {
				if d, ok := try(m[1], true); ok {
					return d
				}
			}
		}
	}
	// Only inspect attributes inside this field's element; title is how Jira
	// datepicker spans carry the displayed date.
	for _, source := range []string{tag.text, inner} {
		for _, m := range titleAttrRe.FindAllStringSubmatch(source, -1) {
			if len(m) == 2 {
				if d, ok := try(m[1], true); ok {
					return d
				}
			}
		}
	}
	if d, ok := try(cleanHTMLText(inner), false); ok {
		return d
	}
	return invalid
}

func looksLikeDate(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	hasDigit := false
	for _, r := range s {
		if r >= '0' && r <= '9' {
			hasDigit = true
			break
		}
	}
	return hasDigit && (strings.ContainsAny(s, "/-") || strings.Contains(strings.ToLower(s), ":"))
}

// normalizeSourceDate converts supported Jira/display date strings to
// canonical YYYY-MM-DD. Numeric slash dates are interpreted day-first
// (DD/MM/YYYY), matching the en-GB Jira display format.
func normalizeSourceDate(raw string) (string, bool) {
	s := strings.TrimSpace(html.UnescapeString(raw))
	if s == "" {
		return "", false
	}
	// ISO date or ISO date-time: use its own calendar date prefix.
	if len(s) >= 10 {
		prefix := s[:10]
		if d, ok := ParseDate(prefix); ok {
			if len(s) == 10 || s[10] == 'T' || s[10] == 't' || s[10] == ' ' {
				return d.Format(dateLayout), true
			}
		}
	}
	if d, ok := ParseDate(s); ok {
		return d.Format(dateLayout), true
	}
	if m := slashMonthRe.FindStringSubmatch(s); len(m) == 4 {
		day, _ := strconv.Atoi(m[1])
		month, ok := monthNames[strings.ToLower(m[2])]
		if !ok {
			return "", false
		}
		year, _ := strconv.Atoi(m[3])
		if len(m[3]) == 2 {
			if year < 70 {
				year += 2000
			} else {
				year += 1900
			}
		}
		return formatValidDate(year, month, day)
	}
	if m := slashDateRe.FindStringSubmatch(s); len(m) == 4 {
		day, _ := strconv.Atoi(m[1])
		monthNum, _ := strconv.Atoi(m[2])
		year, _ := strconv.Atoi(m[3])
		if monthNum < 1 || monthNum > 12 {
			return "", false
		}
		return formatValidDate(year, time.Month(monthNum), day)
	}
	return "", false
}

func formatValidDate(year int, month time.Month, day int) (string, bool) {
	t := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	if t.Year() != year || t.Month() != month || t.Day() != day {
		return "", false
	}
	return t.Format(dateLayout), true
}

func cleanEffortText(s string) string {
	return cleanOptionalText(s)
}

func cleanSprintText(s string) string {
	return cleanOptionalText(s)
}

func cleanOptionalText(s string) string {
	s = strings.TrimSpace(s)
	switch strings.ToLower(s) {
	case "", "none", "not specified", "—", "-":
		return ""
	}
	return s
}

func cleanHTMLText(s string) string {
	if s == "" {
		return ""
	}
	inner := tagRe.ReplaceAllString(s, " ")
	inner = html.UnescapeString(inner)
	return strings.Join(strings.Fields(inner), " ")
}

// findIDIndex locates an id attribute with either double or single quotes,
// respecting an attribute boundary so data-id="..." or id="...0" cannot match.
func findIDIndex(s, target string) int {
	lower := strings.ToLower(s)
	lowerTarget := strings.ToLower(target)
	for off := 0; off < len(lower); {
		pos := strings.Index(lower[off:], "id")
		if pos < 0 {
			return -1
		}
		idx := off + pos
		if idx > 0 && !isSpaceByte(s[idx-1]) {
			off = idx + 2
			continue
		}
		j := idx + 2
		for j < len(s) && isSpaceByte(s[j]) {
			j++
		}
		if j >= len(s) || s[j] != '=' {
			off = idx + 2
			continue
		}
		j++
		for j < len(s) && isSpaceByte(s[j]) {
			j++
		}
		if j >= len(s) || (s[j] != '"' && s[j] != '\'') {
			off = idx + 2
			continue
		}
		quote := s[j]
		j++
		start := j
		end := strings.IndexByte(s[j:], quote)
		if end < 0 {
			return -1
		}
		if strings.EqualFold(s[start:start+end], lowerTarget) {
			return idx
		}
		off = start + end + 1
	}
	return -1
}

type openTagInfo struct {
	name         string
	text         string
	contentStart int
	closeStart   int
}

// openTagAt identifies the tag surrounding an id attribute match and returns
// its name, full opening tag text, the index just past its opening '>', and its
// matching closing tag start index (or -1 when not found).
func openTagAt(s string, attrIdx int) (openTagInfo, bool) {
	lt := strings.LastIndex(s[:attrIdx], "<")
	if lt < 0 {
		return openTagInfo{}, false
	}
	gt := findTagClose(s, lt)
	if gt < 0 {
		return openTagInfo{}, false
	}
	text := s[lt : gt+1]
	head := strings.TrimSpace(s[lt+1 : gt])
	if strings.HasPrefix(head, "/") {
		return openTagInfo{}, false
	}
	if head == "" {
		return openTagInfo{text: text, contentStart: gt + 1, closeStart: -1}, true
	}
	selfClosing := strings.HasSuffix(head, "/")
	if selfClosing {
		head = strings.TrimSpace(strings.TrimSuffix(head, "/"))
	}
	end := strings.IndexAny(head, " \t\r\n/>")
	if end < 0 {
		end = len(head)
	}
	name := strings.ToLower(head[:end])
	info := openTagInfo{name: name, text: text, contentStart: gt + 1}
	if name == "" || selfClosing {
		if selfClosing {
			info.closeStart = info.contentStart
			return info, true
		}
		info.closeStart = -1
		return info, true
	}
	info.closeStart = findMatchingClose(s, info.contentStart, name)
	return info, true
}

func findTagClose(s string, lt int) int {
	var quote byte
	for i := lt + 1; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '>' {
			return i
		}
	}
	return -1
}

func hasPrefixFold(s string, start int, prefix string) bool {
	if start < 0 || start+len(prefix) > len(s) {
		return false
	}
	return strings.EqualFold(s[start:start+len(prefix)], prefix)
}

// findMatchingClose scans forward counting nested open/close tags of name and
// returns the index of the matching closing tag's '<'. Returns -1 if absent.
func findMatchingClose(s string, start int, name string) int {
	depth := 1
	i := start
	openPrefix := "<" + name
	closePrefix := "</" + name
	for i < len(s) {
		next := strings.IndexByte(s[i:], '<')
		if next < 0 {
			return -1
		}
		i += next
		if hasPrefixFold(s, i, closePrefix) {
			afterIdx := i + len(closePrefix)
			if afterIdx >= len(s) || s[afterIdx] == '>' || isSpaceByte(s[afterIdx]) {
				depth--
				if depth == 0 {
					return i
				}
			}
		} else if hasPrefixFold(s, i, openPrefix) {
			afterIdx := i + len(openPrefix)
			if afterIdx < len(s) && (s[afterIdx] == '>' || isSpaceByte(s[afterIdx]) || s[afterIdx] == '/') {
				gt := findTagClose(s, i)
				if gt < 0 {
					return -1
				}
				head := strings.TrimSpace(s[i+1 : gt])
				if !strings.HasSuffix(head, "/") {
					depth++
				}
				i = gt
			}
		}
		i++
	}
	return -1
}

func isSpaceByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

// extractElementText returns the normalized text inside the element carrying
// id="target". Returns "" when the element or its text is absent.
func extractElementText(htmlText, target string) string {
	if htmlText == "" || target == "" {
		return ""
	}
	idx := findIDIndex(htmlText, target)
	if idx < 0 {
		return ""
	}
	tag, ok := openTagAt(htmlText, idx)
	if !ok || tag.contentStart < 0 || tag.closeStart < tag.contentStart {
		return ""
	}
	return cleanHTMLText(htmlText[tag.contentStart:tag.closeStart])
}
