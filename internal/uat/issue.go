package uat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strings"
)

// IssueDetails is the data extracted from the per-issue AjaxIssueAction
// response.
type IssueDetails struct {
	Key           string
	Summary       string
	Status        string
	PlannedUAT    string // raw YYYY-MM-DD if present, else ""
	AmendedUAT    string
	InfoSecStatus string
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
	dateTimeAttrRe = regexp.MustCompile(`datetime\s*=\s*["'](\d{4}-\d{2}-\d{2})["']`)
	tagRe          = regexp.MustCompile(`<[^>]*>`)
)

// ParseIssueDetails parses the per-issue JSON response. Dates are read from
// the datesmodule right panel scoped by field element id, and InfoSec status
// from the configured field element in the details-module left panel.
func ParseIssueDetails(data []byte, plannedField, amendedField, infoSecField string) (IssueDetails, error) {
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
	details.PlannedUAT = extractScopedDate(datesHTML, plannedField)
	details.AmendedUAT = extractScopedDate(datesHTML, amendedField)

	detailsHTML := panelHTMLByID(raw.Panels.LeftPanels, "details-module")
	if infoSecField != "" {
		details.InfoSecStatus = extractElementText(detailsHTML, infoSecField+"-val")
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

// extractScopedDate finds id="<field>-val" (or single quotes) and scans the
// next ~1500 bytes for a datetime="YYYY-MM-DD" attribute.
func extractScopedDate(htmlText, field string) string {
	if field == "" || htmlText == "" {
		return ""
	}
	target := field + "-val"
	idx := findIDIndex(htmlText, target)
	if idx < 0 {
		return ""
	}
	start := idx
	limit := idx + 1500
	if limit > len(htmlText) {
		limit = len(htmlText)
	}
	// Prefer the element's own extent so a sibling field's <time> is not
	// mistaken for this field's value.
	if _, contentStart, closeStart := openTagAt(htmlText, idx); contentStart >= 0 {
		start = contentStart
		if start+1500 < limit {
			limit = start + 1500
		}
		if closeStart >= start && closeStart < limit {
			limit = closeStart
		}
	}
	if start >= limit {
		return ""
	}
	m := dateTimeAttrRe.FindStringSubmatch(htmlText[start:limit])
	if len(m) != 2 {
		return ""
	}
	return m[1]
}

// findIDIndex locates an id attribute with either double or single quotes.
func findIDIndex(s, target string) int {
	re := regexp.MustCompile(`id\s*=\s*["']` + regexp.QuoteMeta(target) + `["']`)
	loc := re.FindStringIndex(s)
	if loc == nil {
		return -1
	}
	return loc[0]
}

// openTagAt identifies the tag surrounding an id attribute match and returns
// its name, the index just past its opening '>', and its matching closing tag
// start index (or -1 when not found).
func openTagAt(s string, attrIdx int) (name string, contentStart, closeStart int) {
	lt := strings.LastIndex(s[:attrIdx], "<")
	if lt < 0 {
		return "", -1, -1
	}
	gt := strings.Index(s[lt:], ">")
	if gt < 0 {
		return "", -1, -1
	}
	contentStart = lt + gt + 1
	head := s[lt+1 : lt+gt]
	head = strings.TrimSpace(head)
	if strings.HasPrefix(head, "/") {
		return "", -1, -1
	}
	if head == "" {
		return "", contentStart, -1
	}
	end := strings.IndexAny(head, " \t\r\n/>")
	if end < 0 {
		end = len(head)
	}
	name = strings.ToLower(head[:end])
	if name == "" {
		return "", contentStart, -1
	}
	return name, contentStart, findMatchingClose(s, contentStart, name)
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
		rest := s[i:]
		lower := strings.ToLower(rest)
		if strings.HasPrefix(lower, closePrefix) {
			after := rest[len(closePrefix):]
			if after == "" || strings.HasPrefix(after, ">") || isSpaceByte(after[0]) {
				depth--
				if depth == 0 {
					return i
				}
			}
		} else if strings.HasPrefix(lower, openPrefix) {
			after := rest[len(openPrefix):]
			if after != "" && (after[0] == '>' || isSpaceByte(after[0]) || after[0] == '/') {
				// Ignore self-closing tags.
				gt := strings.IndexByte(after, '>')
				if gt < 0 || !strings.HasSuffix(strings.TrimSpace(after[:gt]), "/") {
					depth++
				}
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
	_, contentStart, closeStart := openTagAt(htmlText, idx)
	if contentStart < 0 {
		return ""
	}
	inner := ""
	if closeStart >= 0 && closeStart >= contentStart {
		inner = htmlText[contentStart:closeStart]
	} else {
		// Fall back to a bounded window if the closing tag is malformed.
		end := contentStart + 2000
		if end > len(htmlText) {
			end = len(htmlText)
		}
		inner = htmlText[contentStart:end]
	}
	inner = tagRe.ReplaceAllString(inner, " ")
	inner = html.UnescapeString(inner)
	return strings.Join(strings.Fields(inner), " ")
}
