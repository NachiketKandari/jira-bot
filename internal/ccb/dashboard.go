package ccb

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"jira-automation/internal/config"
)

// ProductStats is the parsed count triple for one product row.
type ProductStats struct {
	Name      string
	Approved  int
	Submitted int
	Total     int
	Present   bool
	Warnings  []string
}

// Dashboard is the normalized CCB dashboard response.
type Dashboard struct {
	Title     string
	TotalRows int
	Products  map[string]ProductStats
	RawOrder  []string
	Warnings  []string
}

type rawCell struct {
	Markup  string   `json:"markup"`
	Classes []string `json:"classes"`
}

type rawRow struct {
	Cells []rawCell `json:"cells"`
}

type rawDashboard struct {
	Filter struct {
		FilterTitle string `json:"filterTitle"`
	} `json:"filter"`
	XHeading  string   `json:"xHeading"`
	YHeading  string   `json:"yHeading"`
	TotalRows int      `json:"totalRows"`
	FirstRow  rawRow   `json:"firstRow"`
	Rows      []rawRow `json:"rows"`
}

var (
	tagRe    = regexp.MustCompile(`(?is)<[^>]*>`)
	anchorRe = regexp.MustCompile(`(?is)<a\b([^>]*)>(.*?)</a>`)
	hrefRe   = regexp.MustCompile(`(?is)\bhref\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	statusRe = regexp.MustCompile(`(?i)\bstatus\s*=\s*(?:"([^"]+)"|([^\s)]+))`)
)

// ParseDashboard parses a Jira two-dimensional filter stats response.
func ParseDashboard(data []byte) (*Dashboard, error) {
	var raw rawDashboard
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse dashboard JSON: %w", err)
	}
	d := &Dashboard{
		Title:     strings.TrimSpace(raw.Filter.FilterTitle),
		TotalRows: raw.TotalRows,
		Products:  make(map[string]ProductStats),
		Warnings:  []string{},
	}
	if len(raw.Rows) == 0 && raw.TotalRows > 0 {
		return nil, fmt.Errorf("dashboard %q reports totalRows=%d but has no rows", d.Title, raw.TotalRows)
	}

	headerRoles := buildHeaderRoles(raw.FirstRow.Cells, raw.Rows)

	var totalRow *ProductStats
	productRows := 0
	for rowIdx, row := range raw.Rows {
		if len(row.Cells) == 0 {
			d.Warnings = append(d.Warnings, fmt.Sprintf("row %d has no cells; skipped", rowIdx))
			continue
		}
		nameCell := row.Cells[0]
		name := collapseSpaces(visibleText(nameCell.Markup))
		isTotal := hasClass(nameCell.Classes, "totals") || isTotalRowName(name)
		if isTotal {
			approved, submitted, total, warns, invalid := parseCounts(row.Cells, headerRoles, "Total Unique Issues:")
			if invalid {
				d.Warnings = append(d.Warnings, fmt.Sprintf("total row malformed: %s", strings.Join(warns, "; ")))
				continue
			}
			for _, w := range warns {
				d.Warnings = append(d.Warnings, "total row: "+w)
			}
			if totalRow == nil {
				totalRow = &ProductStats{
					Name:      name,
					Approved:  approved,
					Submitted: submitted,
					Total:     total,
					Present:   true,
				}
			} else {
				d.Warnings = append(d.Warnings, fmt.Sprintf("row %d: duplicate total row ignored", rowIdx))
			}
			continue
		}
		if len(row.Cells) < 2 {
			d.Warnings = append(d.Warnings, fmt.Sprintf("row %d: too few cells (%d); skipped", rowIdx, len(row.Cells)))
			continue
		}
		if name == "" {
			d.Warnings = append(d.Warnings, fmt.Sprintf("row %d: empty product name; skipped", rowIdx))
			continue
		}
		approved, submitted, total, warns, invalid := parseCounts(row.Cells, headerRoles, name)
		if invalid {
			d.Warnings = append(d.Warnings, fmt.Sprintf("row %d (%s): %s; skipped", rowIdx, name, strings.Join(warns, "; ")))
			continue
		}
		key := config.NormalizeProduct(name)
		if key == "" {
			d.Warnings = append(d.Warnings, fmt.Sprintf("row %d: unnormalizable product name %q; skipped", rowIdx, name))
			continue
		}
		if _, dup := d.Products[key]; dup {
			d.Warnings = append(d.Warnings, fmt.Sprintf("row %d: duplicate product %q ignored", rowIdx, name))
			continue
		}
		st := ProductStats{
			Name:      name,
			Approved:  approved,
			Submitted: submitted,
			Total:     total,
			Present:   true,
			Warnings:  warns,
		}
		d.Products[key] = st
		d.RawOrder = append(d.RawOrder, name)
		productRows++
		for _, w := range warns {
			d.Warnings = append(d.Warnings, fmt.Sprintf("%s: %s", name, w))
		}
	}

	if totalRow != nil {
		var sumApproved, sumSubmitted, sumTotal int
		for _, st := range d.Products {
			sumApproved += st.Approved
			sumSubmitted += st.Submitted
			sumTotal += st.Total
		}
		if sumApproved != totalRow.Approved || sumSubmitted != totalRow.Submitted || sumTotal != totalRow.Total {
			d.Warnings = append(d.Warnings, fmt.Sprintf(
				"total row mismatch: row has approved=%d submitted=%d total=%d, products sum to approved=%d submitted=%d total=%d",
				totalRow.Approved, totalRow.Submitted, totalRow.Total,
				sumApproved, sumSubmitted, sumTotal))
		}
	}
	if raw.TotalRows > 0 && productRows != raw.TotalRows {
		d.Warnings = append(d.Warnings, fmt.Sprintf(
			"totalRows=%d but parsed %d product rows", raw.TotalRows, productRows))
	}
	return d, nil
}

func buildHeaderRoles(headers []rawCell, rows []rawRow) map[int]string {
	roles := map[int]string{}
	if len(headers) == 0 {
		return roles
	}
	offset := 1
	if len(rows) > 0 {
		switch n := len(rows[0].Cells); {
		case n == len(headers):
			offset = 0
		case n == len(headers)+1:
			offset = 1
		}
	}
	for i, h := range headers {
		role := normalizeHeader(visibleText(h.Markup))
		if role == "" {
			continue
		}
		idx := i + offset
		if idx > 0 {
			roles[idx] = role
		}
	}
	return roles
}

func visibleText(markup string) string {
	s := tagRe.ReplaceAllString(markup, " ")
	s = html.UnescapeString(s)
	return s
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func normalizeHeader(s string) string {
	s = strings.ToLower(collapseSpaces(visibleText(s)))
	s = strings.TrimSpace(strings.Trim(s, ":"))
	switch s {
	case "approved":
		return "approved"
	case "submitted":
		return "submitted"
	case "t", "total", "total:", "total issues":
		return "total"
	}
	return ""
}

func isTotalRowName(s string) bool {
	s = strings.ToLower(collapseSpaces(s))
	s = strings.TrimSpace(strings.TrimRight(s, ":"))
	return s == "total unique issues"
}

func hasClass(classes []string, want string) bool {
	for _, c := range classes {
		if strings.EqualFold(strings.TrimSpace(c), want) {
			return true
		}
	}
	return false
}

func extractAnchor(markup string) (href, text string, ok bool) {
	m := anchorRe.FindStringSubmatch(markup)
	if m == nil {
		return "", "", false
	}
	attrs, inner := m[1], m[2]
	if hm := hrefRe.FindStringSubmatch(attrs); hm != nil {
		href = hm[1]
		if href == "" {
			href = hm[2]
		}
		if href == "" {
			href = hm[3]
		}
		href = html.UnescapeString(href)
	}
	return href, visibleText(inner), true
}

func statusFromJQL(href string) string {
	if href == "" {
		return ""
	}
	decoded := href
	if u, err := url.QueryUnescape(href); err == nil {
		decoded = u
	}
	m := statusRe.FindStringSubmatch(decoded)
	if m == nil {
		return ""
	}
	v := m[1]
	if v == "" {
		v = m[2]
	}
	return strings.Trim(strings.TrimSpace(v), `"'`)
}

func classifyCells(cells []rawCell, headerRoles map[int]string) (map[string]int, []string) {
	roles := map[string]int{}
	var warnings []string
	var fallbackIdx []int
	// In the total row every cell carries the totals class, so the class only
	// denotes the total column on product rows.
	totalRowLike := len(cells) > 0 && hasClass(cells[0].Classes, "totals")
	for i := 1; i < len(cells); i++ {
		cell := cells[i]
		role := ""
		if !totalRowLike && hasClass(cell.Classes, "totals") {
			role = "total"
		}
		href, _, _ := extractAnchor(cell.Markup)
		if role == "" {
			if status := statusFromJQL(href); status != "" {
				if r := normalizeHeader(status); r != "" {
					role = r
				}
			}
		}
		if role == "" {
			if r := normalizeHeader(headerRoles[i]); r != "" {
				role = r
			}
		}
		if role == "" {
			fallbackIdx = append(fallbackIdx, i)
			continue
		}
		if _, dup := roles[role]; dup {
			warnings = append(warnings, fmt.Sprintf("duplicate %s column at cell %d ignored", role, i))
			continue
		}
		roles[role] = i
	}
	order := []string{"approved", "submitted", "total"}
	for _, idx := range fallbackIdx {
		for _, r := range order {
			if _, ok := roles[r]; !ok {
				roles[r] = idx
				warnings = append(warnings, fmt.Sprintf("column %d classified as %s by position fallback", idx, r))
				break
			}
		}
	}
	return roles, warnings
}

func parseCounts(cells []rawCell, headerRoles map[int]string, label string) (approved, submitted, total int, warnings []string, invalid bool) {
	roles, warn := classifyCells(cells, headerRoles)
	warnings = append(warnings, warn...)
	values := map[string]int{}
	for _, role := range []string{"approved", "submitted", "total"} {
		idx, ok := roles[role]
		if !ok {
			warnings = append(warnings, fmt.Sprintf("missing %s column", role))
			continue
		}
		if idx >= len(cells) {
			warnings = append(warnings, fmt.Sprintf("%s column index %d out of range", role, idx))
			continue
		}
		n, err := parseCountMarkup(cells[idx].Markup)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("%s: %v", role, err))
			invalid = true
			continue
		}
		values[role] = n
	}
	if invalid {
		return 0, 0, 0, warnings, true
	}
	approved = values["approved"]
	submitted = values["submitted"]
	total = values["total"]
	if approved+submitted != total {
		warnings = append(warnings, fmt.Sprintf("approved+submitted=%d does not match total=%d", approved+submitted, total))
	}
	return approved, submitted, total, warnings, false
}

func parseCountMarkup(markup string) (int, error) {
	_, text, ok := extractAnchor(markup)
	if !ok {
		return 0, fmt.Errorf("count cell has no anchor")
	}
	text = collapseSpaces(text)
	switch text {
	case "", "-", "–", "—":
		return 0, nil
	}
	n, err := strconv.Atoi(strings.ReplaceAll(text, ",", ""))
	if err != nil {
		return 0, fmt.Errorf("invalid count %q", text)
	}
	if n < 0 {
		return 0, fmt.Errorf("negative count %d", n)
	}
	return n, nil
}
