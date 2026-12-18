package uat

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Scope restricts which board issues are included in the report. Empty/false
// values mean no restriction on that dimension.
type Scope struct {
	UserAccountID       string
	UserDisplayName     string
	OnlyMyIssues        bool
	ActiveQuickFilter   bool
	FullBoard           bool
	ProjectKey          string
	IssueTypes          []string
	DeliveryTeams       []string
	DeliveryTeamAliases map[string]string
	BusinessFeatures    []string
	RequestCategories   []string
	Products            []string
}

// Options configures report building.
type Options struct {
	Now                     time.Time
	Location                *time.Location
	BaseURL                 string
	InDevelopmentStatus     string
	InfoSecStatus           string
	UATSignOffStatus        string
	PlannedField            string
	AmendedField            string
	InfoSecField            string
	ActualUATField          string
	InfoSecSignOffDateField string
	DeliveryTeamField       string
	BusinessFeatureField    string
	RequestCategoryField    string
	ProductField            string
	PlannedDevEffortField   string
	PlannedQAEffortField    string
	TotalEffortField        string
	ActualEffortField       string
	SprintField             string
	Scope                   Scope
	WeekendLookahead        bool
	ReportTitle             string
	FetchConcurrency        int
	IssueLimit              int
}

// Source supplies raw Jira payloads.
type Source interface {
	FetchBoard(ctx context.Context) ([]byte, error)
	FetchIssue(ctx context.Context, key string) ([]byte, error)
}

// ReportIssue is a single row in the generated report.
type ReportIssue struct {
	Key                string
	Summary            string
	Status             string
	Stage              string // in_development|infosec|uat_sign_off|other
	Assignee           string
	AssigneeName       string
	IssueType          string
	Priority           string
	StoryPoints        string
	Epic               string
	Sprint             string
	DeliveryTeam       string
	BusinessFeature    string
	RequestCategory    string
	Product            string
	PlannedDevEffort   string
	PlannedQAEffort    string
	PlannedEffort      string
	DoneEffort         string
	EffortDelta        string
	PlannedUAT         string // ISO YYYY-MM-DD or invalid raw value
	AmendedUAT         string // ISO YYYY-MM-DD or invalid raw value
	ActualUAT          string // ISO YYYY-MM-DD or invalid raw value
	InfoSecSignOffDate string // ISO YYYY-MM-DD or invalid raw value
	InfoSecStatus      string
	EffectiveUAT       string // ISO YYYY-MM-DD or ""
	EffectiveSource    string // amended|planned|""
	HasEffective       bool
	DeltaDays          int // effective - today in calendar days
	JiraURL            string
	Notes              []string
}

// FetchFailure records a per-issue fetch or parse failure.
type FetchFailure struct {
	Key             string
	Summary         string
	Status          string
	Stage           string
	Assignee        string
	AssigneeName    string
	IssueType       string
	Priority        string
	StoryPoints     string
	Sprint          string
	DeliveryTeam    string
	BusinessFeature string
	RequestCategory string
	Product         string
	Error           string
}

// StatusCount is one row in the status breakdown.
type StatusCount struct {
	Status string
	Count  int
}

// TeamCount is one row in the delivery-team breakdown.
type TeamCount struct {
	Team          string
	Total         int
	InDevelopment int
	InfoSec       int
	UATSignOff    int
	Other         int
}

// SprintSummary is one sprint in the report's sprint calendar.
type SprintSummary struct {
	ID         int
	Name       string
	State      string // ACTIVE, FUTURE, CLOSED or empty for issue-only sprints
	StartDate  string // YYYY-MM-DD when parseable
	EndDate    string
	IssueCount int
}

// SummaryCounts holds summary card counts.
type SummaryCounts struct {
	Total         int
	InDevelopment int
	UATMiss       int
	DueToday      int
	UATWindow     int
	FutureUAT     int
	NoUATDate     int
	InfoSec       int
	UATSignOff    int
	FetchFailed   int
}

// Report is the fully computed daily UAT report model.
type Report struct {
	Title         string
	GeneratedAt   time.Time
	Today         string // YYYY-MM-DD
	WindowStart   string // YYYY-MM-DD
	WindowEnd     string // YYYY-MM-DD
	WindowLabel   string
	ScopeLabel    string
	BaseURL       string
	AllIssues     []ReportIssue
	UATMiss       []ReportIssue
	DueToday      []ReportIssue
	UATWindow     []ReportIssue
	FutureUAT     []ReportIssue
	NoUATDate     []ReportIssue
	InfoSec       []ReportIssue
	UATSignOff    []ReportIssue
	FetchFailed   []FetchFailure
	StatusCounts  []StatusCount
	TeamCounts    []TeamCount
	Sprints       []SprintSummary
	NoSprintCount int
	Warnings      []string
	Counts        SummaryCounts
}

// Build fetches the board and per-issue details for every scoped issue (across
// all workflow statuses), then categorizes and sorts the results into risk
// sections, a complete manager table, and status/team breakdowns.
func Build(ctx context.Context, src Source, opts Options) (*Report, error) {
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	loc := opts.Location
	if loc == nil {
		loc = time.Local
	}
	concurrency := opts.FetchConcurrency
	if concurrency <= 0 {
		concurrency = 1
	}

	data, err := src.FetchBoard(ctx)
	if err != nil {
		return nil, fmt.Errorf("fetch board: %w", err)
	}
	board, err := ParseBoard(data)
	if err != nil {
		return nil, err
	}

	today := DateOnly(now, loc)
	winStart, winEnd := LookaheadWindow(today, opts.WeekendLookahead)
	baseURL := strings.TrimRight(opts.BaseURL, "/")

	title := strings.TrimSpace(opts.ReportTitle)
	if title == "" {
		title = "Daily UAT Checker"
	}
	report := &Report{
		Title:       title,
		GeneratedAt: now,
		Today:       today.Format(dateLayout),
		WindowStart: winStart.Format(dateLayout),
		WindowEnd:   winEnd.Format(dateLayout),
		WindowLabel: windowLabel(winStart, winEnd),
		ScopeLabel:  scopeLabel(opts.Scope),
		BaseURL:     opts.BaseURL,
		Warnings:    append([]string(nil), board.Warnings...),
	}
	if opts.IssueLimit > 0 && len(board.Issues) >= opts.IssueLimit {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"Board may be truncated: returned %d issues, issue_limit is %d", len(board.Issues), opts.IssueLimit))
	}
	activeSprints, otherSprints := boardSprintLookup(board.Sprints)
	resolveSprint := func(bi BoardIssue, detailSprint string) string {
		if name := activeSprints[bi.ID]; name != "" {
			return name
		}
		if name := strings.TrimSpace(detailSprint); name != "" {
			return name
		}
		return otherSprints[bi.ID]
	}

	type candidate struct {
		issue             BoardIssue
		kind              sectionKind
		needsScopeDetails bool
	}
	candidates := make([]candidate, 0)
	unknownCount := 0
	for _, issue := range board.Issues {
		status := strings.TrimSpace(issue.Status)
		if status == "Unknown" {
			if boardScopeDecision(issue, opts, false) != scopeExclude {
				unknownCount++
			}
			continue
		}
		decision := boardScopeDecision(issue, opts, true)
		if decision == scopeExclude {
			continue
		}
		candidates = append(candidates, candidate{
			issue:             issue,
			kind:              issueKind(status, opts),
			needsScopeDetails: decision == scopeNeedsDetails,
		})
	}
	if unknownCount > 0 {
		report.Warnings = append(report.Warnings, fmt.Sprintf(
			"%d issue(s) had an unknown status and were skipped", unknownCount))
	}

	type outcome struct {
		candidate
		details IssueDetails
		failure *FetchFailure
		skipped bool
	}
	outcomes := make([]outcome, len(candidates))
	if len(candidates) > 0 {
		workers := concurrency
		if workers > len(candidates) {
			workers = len(candidates)
		}
		jobs := make(chan int)
		done := make(chan struct{})
		for w := 0; w < workers; w++ {
			go func() {
				defer func() { done <- struct{}{} }()
				for idx := range jobs {
					c := candidates[idx]
					bi := c.issue
					out := outcome{candidate: c}
					fail := func(cause error) {
						out.failure = &FetchFailure{
							Key:             bi.Key,
							Summary:         bi.Summary,
							Status:          bi.Status,
							Stage:           stageName(c.kind),
							Assignee:        bi.Assignee,
							AssigneeName:    bi.AssigneeName,
							IssueType:       firstNonEmpty(bi.Type, bi.TypeID),
							Priority:        bi.Priority,
							StoryPoints:     bi.StoryPoints,
							Sprint:          resolveSprint(bi, ""),
							DeliveryTeam:    deliveryTeamLabel(extraField(bi, opts.DeliveryTeamField), opts.Scope.DeliveryTeamAliases),
							BusinessFeature: extraField(bi, opts.BusinessFeatureField),
							RequestCategory: extraField(bi, opts.RequestCategoryField),
							Product:         extraField(bi, opts.ProductField),
							Error:           cause.Error(),
						}
					}
					if err := ctx.Err(); err != nil {
						fail(err)
						outcomes[idx] = out
						continue
					}
					raw, err := src.FetchIssue(ctx, bi.Key)
					if err != nil {
						fail(err)
						outcomes[idx] = out
						continue
					}
					details, err := ParseIssueDetailsWithFields(raw, IssueFieldIDs{
						PlannedUAT:         opts.PlannedField,
						AmendedUAT:         opts.AmendedField,
						InfoSecStatus:      opts.InfoSecField,
						ActualUAT:          opts.ActualUATField,
						InfoSecSignOffDate: opts.InfoSecSignOffDateField,
						DeliveryTeam:       opts.DeliveryTeamField,
						BusinessFeature:    opts.BusinessFeatureField,
						RequestCategory:    opts.RequestCategoryField,
						Product:            opts.ProductField,
						PlannedDevEffort:   opts.PlannedDevEffortField,
						PlannedQAEffort:    opts.PlannedQAEffortField,
						TotalEffort:        opts.TotalEffortField,
						ActualEffort:       opts.ActualEffortField,
						Sprint:             opts.SprintField,
					})
					if err != nil {
						fail(err)
						outcomes[idx] = out
						continue
					}
					if !detailsMatchScope(details, bi, opts) {
						out.skipped = true
						outcomes[idx] = out
						continue
					}
					out.details = details
					outcomes[idx] = out
				}
			}()
		}
		for idx := range candidates {
			jobs <- idx
		}
		close(jobs)
		for w := 0; w < workers; w++ {
			<-done
		}
	}

	includedInDev := 0
	for _, o := range outcomes {
		if o.skipped {
			continue
		}
		if o.failure != nil {
			failure := *o.failure
			report.FetchFailed = append(report.FetchFailed, failure)
			if o.needsScopeDetails {
				// The scope filter could only be verified from per-issue
				// details, which failed; do not leak an unverified issue into
				// scoped totals/breakdowns.
				continue
			}
			ri := buildIssueRow(o.issue, IssueDetails{}, today, baseURL, opts)
			ri.Stage = stageName(o.kind)
			ri.Sprint = resolveSprint(o.issue, "")
			ri.Notes = append(ri.Notes, "details fetch failed: "+failure.Error)
			report.AllIssues = append(report.AllIssues, ri)
			if o.kind == sectionInDevelopment {
				includedInDev++
			}
			continue
		}
		ri := buildIssueRow(o.issue, o.details, today, baseURL, opts)
		ri.Stage = stageName(o.kind)
		ri.Sprint = resolveSprint(o.issue, o.details.Sprint)
		report.AllIssues = append(report.AllIssues, ri)
		switch o.kind {
		case sectionInDevelopment:
			includedInDev++
			if !ri.HasEffective {
				report.NoUATDate = append(report.NoUATDate, ri)
				continue
			}
			switch {
			case ri.EffectiveUAT < report.Today:
				report.UATMiss = append(report.UATMiss, ri)
			case ri.EffectiveUAT == report.Today:
				report.DueToday = append(report.DueToday, ri)
			case ri.EffectiveUAT >= report.WindowStart && ri.EffectiveUAT <= report.WindowEnd:
				report.UATWindow = append(report.UATWindow, ri)
			case ri.EffectiveUAT > report.WindowEnd:
				report.FutureUAT = append(report.FutureUAT, ri)
			}
		case sectionInfoSec:
			report.InfoSec = append(report.InfoSec, ri)
		case sectionUATSignOff:
			report.UATSignOff = append(report.UATSignOff, ri)
		}
	}
	report.Counts.InDevelopment = includedInDev

	sort.SliceStable(report.UATMiss, func(i, j int) bool {
		if report.UATMiss[i].EffectiveUAT != report.UATMiss[j].EffectiveUAT {
			return report.UATMiss[i].EffectiveUAT < report.UATMiss[j].EffectiveUAT
		}
		return keyLess(report.UATMiss[i].Key, report.UATMiss[j].Key)
	})
	sort.SliceStable(report.DueToday, func(i, j int) bool {
		return keyLess(report.DueToday[i].Key, report.DueToday[j].Key)
	})
	sort.SliceStable(report.UATWindow, func(i, j int) bool {
		if report.UATWindow[i].EffectiveUAT != report.UATWindow[j].EffectiveUAT {
			return report.UATWindow[i].EffectiveUAT < report.UATWindow[j].EffectiveUAT
		}
		return keyLess(report.UATWindow[i].Key, report.UATWindow[j].Key)
	})
	sort.SliceStable(report.FutureUAT, func(i, j int) bool {
		if report.FutureUAT[i].EffectiveUAT != report.FutureUAT[j].EffectiveUAT {
			return report.FutureUAT[i].EffectiveUAT < report.FutureUAT[j].EffectiveUAT
		}
		return keyLess(report.FutureUAT[i].Key, report.FutureUAT[j].Key)
	})
	sort.SliceStable(report.NoUATDate, func(i, j int) bool {
		return keyLess(report.NoUATDate[i].Key, report.NoUATDate[j].Key)
	})
	sort.SliceStable(report.FetchFailed, func(i, j int) bool {
		return keyLess(report.FetchFailed[i].Key, report.FetchFailed[j].Key)
	})

	report.StatusCounts = buildStatusCounts(report.AllIssues)
	report.TeamCounts = buildTeamCounts(report.AllIssues)
	report.Counts.Total = len(report.AllIssues)
	report.Counts.UATMiss = len(report.UATMiss)
	report.Counts.DueToday = len(report.DueToday)
	report.Counts.UATWindow = len(report.UATWindow)
	report.Counts.FutureUAT = len(report.FutureUAT)
	report.Counts.NoUATDate = len(report.NoUATDate)
	report.Counts.InfoSec = len(report.InfoSec)
	report.Counts.UATSignOff = len(report.UATSignOff)
	report.Counts.FetchFailed = len(report.FetchFailed)
	report.Sprints, report.NoSprintCount = buildSprintSummaries(board.Sprints, report.AllIssues)
	return report, nil
}

func issueKind(status string, opts Options) sectionKind {
	switch {
	case matchesStatus(status, opts.InDevelopmentStatus):
		return sectionInDevelopment
	case matchesStatus(status, opts.InfoSecStatus):
		return sectionInfoSec
	case matchesStatus(status, opts.UATSignOffStatus):
		return sectionUATSignOff
	default:
		return sectionOther
	}
}

func stageName(kind sectionKind) string {
	switch kind {
	case sectionInDevelopment:
		return "in_development"
	case sectionInfoSec:
		return "infosec"
	case sectionUATSignOff:
		return "uat_sign_off"
	default:
		return "other"
	}
}

func boardSprintLookup(sprints []BoardSprint) (active, other map[int64]string) {
	active = map[int64]string{}
	other = map[int64]string{}
	for _, sprint := range sprints {
		name := strings.TrimSpace(sprint.Name)
		if name == "" {
			continue
		}
		target := other
		if strings.EqualFold(sprint.State, "ACTIVE") {
			target = active
		}
		for _, id := range sprint.IssueIDs {
			if id == 0 || target[id] != "" {
				continue
			}
			target[id] = name
		}
	}
	return active, other
}

func buildSprintSummaries(boardSprints []BoardSprint, issues []ReportIssue) ([]SprintSummary, int) {
	out := make([]SprintSummary, 0, len(boardSprints))
	index := map[string]int{}
	for _, sprint := range boardSprints {
		name := strings.TrimSpace(sprint.Name)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, ok := index[key]; ok {
			continue
		}
		index[key] = len(out)
		out = append(out, SprintSummary{
			ID:        sprint.ID,
			Name:      name,
			State:     strings.ToUpper(strings.TrimSpace(sprint.State)),
			StartDate: sprint.StartDate,
			EndDate:   sprint.EndDate,
		})
	}
	noSprint := 0
	for _, issue := range issues {
		name := strings.TrimSpace(issue.Sprint)
		if name == "" {
			noSprint++
			continue
		}
		key := strings.ToLower(name)
		idx, ok := index[key]
		if !ok {
			idx = len(out)
			index[key] = idx
			out = append(out, SprintSummary{Name: name})
		}
		out[idx].IssueCount++
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].StartDate != "" && out[j].StartDate != "" && out[i].StartDate != out[j].StartDate {
			return out[i].StartDate < out[j].StartDate
		}
		if out[i].StartDate != out[j].StartDate {
			return out[i].StartDate != ""
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, noSprint
}

func buildStatusCounts(issues []ReportIssue) []StatusCount {
	counts := map[string]int{}
	for _, issue := range issues {
		status := strings.TrimSpace(issue.Status)
		if status == "" {
			status = "Unknown"
		}
		counts[status]++
	}
	out := make([]StatusCount, 0, len(counts))
	for status, count := range counts {
		out = append(out, StatusCount{Status: status, Count: count})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return strings.ToLower(out[i].Status) < strings.ToLower(out[j].Status)
	})
	return out
}

func buildTeamCounts(issues []ReportIssue) []TeamCount {
	index := map[string]int{}
	var out []TeamCount
	for _, issue := range issues {
		team := strings.TrimSpace(issue.DeliveryTeam)
		if team == "" {
			team = "—"
		}
		idx, ok := index[team]
		if !ok {
			index[team] = len(out)
			out = append(out, TeamCount{Team: team})
			idx = index[team]
		}
		out[idx].Total++
		switch issue.Stage {
		case "in_development":
			out[idx].InDevelopment++
		case "infosec":
			out[idx].InfoSec++
		case "uat_sign_off":
			out[idx].UATSignOff++
		default:
			out[idx].Other++
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Total != out[j].Total {
			return out[i].Total > out[j].Total
		}
		return strings.ToLower(out[i].Team) < strings.ToLower(out[j].Team)
	})
	return out
}

func matchesStatus(status, target string) bool {
	target = strings.TrimSpace(target)
	return target != "" && strings.EqualFold(strings.TrimSpace(status), target)
}

type scopeDecision int

const (
	scopeInclude scopeDecision = iota
	scopeNeedsDetails
	scopeExclude
)

type sectionKind int

const (
	sectionOther sectionKind = iota
	sectionInDevelopment
	sectionInfoSec
	sectionUATSignOff
)

func boardScopeDecision(bi BoardIssue, opts Options, tracked bool) scopeDecision {
	scope := opts.Scope
	if (scope.OnlyMyIssues || scope.ActiveQuickFilter) && bi.Hidden {
		return scopeExclude
	}
	decision := scopeInclude
	deferOrExclude := func() {
		if tracked {
			decision = scopeNeedsDetails
		} else {
			decision = scopeExclude
		}
	}

	if scope.UserAccountID != "" {
		assignee := strings.TrimSpace(bi.Assignee)
		if assignee == "" {
			deferOrExclude()
			if decision == scopeExclude {
				return scopeExclude
			}
		} else if !strings.EqualFold(assignee, strings.TrimSpace(scope.UserAccountID)) {
			return scopeExclude
		}
	}
	if scope.ProjectKey != "" && !projectMatches(bi, scope.ProjectKey) {
		return scopeExclude
	}
	if len(scope.IssueTypes) > 0 && !issueTypeMatches(bi, "", scope.IssueTypes) {
		// If the board only gives a type id (or omits the type), the
		// per-issue details panel can still supply the type name.
		if strings.TrimSpace(bi.Type) == "" && tracked {
			decision = scopeNeedsDetails
		} else {
			return scopeExclude
		}
	}
	check := func(allowed []string, field string, aliased bool) scopeDecision {
		if len(allowed) == 0 {
			return scopeInclude
		}
		value := extraField(bi, field)
		if value == "" {
			if tracked {
				return scopeNeedsDetails
			}
			return scopeExclude
		}
		ok := false
		if aliased {
			ok = matchAliased(value, allowed, scope.DeliveryTeamAliases)
		} else {
			ok = matchPlain(value, allowed)
		}
		if !ok {
			return scopeExclude
		}
		return scopeInclude
	}
	for _, chk := range []struct {
		allowed []string
		field   string
		aliased bool
	}{
		{scope.DeliveryTeams, opts.DeliveryTeamField, true},
		{scope.BusinessFeatures, opts.BusinessFeatureField, false},
		{scope.RequestCategories, opts.RequestCategoryField, false},
		{scope.Products, opts.ProductField, false},
	} {
		next := check(chk.allowed, chk.field, chk.aliased)
		if next == scopeExclude {
			return scopeExclude
		}
		if next == scopeNeedsDetails {
			decision = scopeNeedsDetails
		}
	}
	return decision
}

func detailsMatchScope(details IssueDetails, bi BoardIssue, opts Options) bool {
	scope := opts.Scope
	if scope.UserAccountID != "" {
		want := strings.TrimSpace(scope.UserAccountID)
		matched := false
		for _, value := range []string{bi.Assignee, details.AssigneeID} {
			if strings.EqualFold(strings.TrimSpace(value), want) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if scope.ProjectKey != "" && !projectMatches(bi, scope.ProjectKey) {
		return false
	}
	if len(scope.IssueTypes) > 0 && !issueTypeMatches(bi, details.IssueType, scope.IssueTypes) {
		return false
	}
	if len(scope.DeliveryTeams) > 0 {
		value := firstNonEmpty(details.DeliveryTeam, extraField(bi, opts.DeliveryTeamField))
		if !matchAliased(value, scope.DeliveryTeams, scope.DeliveryTeamAliases) {
			return false
		}
	}
	if len(scope.BusinessFeatures) > 0 {
		value := firstNonEmpty(details.BusinessFeature, extraField(bi, opts.BusinessFeatureField))
		if !matchPlain(value, scope.BusinessFeatures) {
			return false
		}
	}
	if len(scope.RequestCategories) > 0 {
		value := firstNonEmpty(details.RequestCategory, extraField(bi, opts.RequestCategoryField))
		if !matchPlain(value, scope.RequestCategories) {
			return false
		}
	}
	if len(scope.Products) > 0 {
		value := firstNonEmpty(details.Product, extraField(bi, opts.ProductField))
		if !matchPlain(value, scope.Products) {
			return false
		}
	}
	return true
}

func projectMatches(bi BoardIssue, want string) bool {
	pk := strings.TrimSpace(bi.ProjectKey)
	if pk == "" {
		if idx := strings.IndexByte(bi.Key, '-'); idx > 0 {
			pk = bi.Key[:idx]
		}
	}
	if pk == "" {
		return false
	}
	return strings.EqualFold(pk, strings.TrimSpace(want))
}

func issueTypeMatches(bi BoardIssue, detailsType string, allowed []string) bool {
	candidates := []string{detailsType, bi.Type, bi.TypeID}
	for _, c := range candidates {
		if matchPlain(c, allowed) {
			return true
		}
	}
	return false
}

func matchPlain(value string, allowed []string) bool {
	value = normalizeScopeValue(value)
	if value == "" {
		return false
	}
	for _, a := range allowed {
		if strings.EqualFold(value, normalizeScopeValue(a)) {
			return true
		}
	}
	return false
}

func matchAliased(value string, allowed []string, aliases map[string]string) bool {
	if matchPlain(value, allowed) {
		return true
	}
	normalizedValue := normalizeScopeValue(value)
	for raw, label := range aliases {
		if strings.EqualFold(normalizeScopeValue(raw), normalizedValue) && matchPlain(label, allowed) {
			return true
		}
	}
	return false
}

func deliveryTeamLabel(value string, aliases map[string]string) string {
	if len(aliases) == 0 {
		return value
	}
	keys := make([]string, 0, len(aliases))
	for raw := range aliases {
		keys = append(keys, raw)
	}
	sort.Strings(keys)
	normalizedValue := normalizeScopeValue(value)
	for _, raw := range keys {
		if strings.EqualFold(normalizeScopeValue(raw), normalizedValue) {
			return aliases[raw]
		}
	}
	return value
}

func normalizeScopeValue(s string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

func extraField(bi BoardIssue, field string) string {
	field = strings.TrimSpace(field)
	if field == "" || bi.ExtraFields == nil {
		return ""
	}
	return strings.TrimSpace(bi.ExtraFields[field])
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func scopeLabel(s Scope) string {
	var parts []string
	if s.FullBoard {
		parts = append(parts, "manager view (full board)")
	}
	if s.UserAccountID != "" {
		u := s.UserDisplayName
		if u == "" {
			u = s.UserAccountID
		} else {
			u += " (" + s.UserAccountID + ")"
		}
		parts = append(parts, "user="+u)
	}
	if s.OnlyMyIssues {
		parts = append(parts, "only my issues")
	} else if s.ActiveQuickFilter {
		parts = append(parts, "quick filter")
	}
	if s.ProjectKey != "" {
		parts = append(parts, "project="+s.ProjectKey)
	}
	if len(s.IssueTypes) > 0 {
		parts = append(parts, "issue_type="+strings.Join(s.IssueTypes, ","))
	}
	if len(s.DeliveryTeams) > 0 {
		parts = append(parts, "delivery_team="+strings.Join(s.DeliveryTeams, ","))
	}
	if len(s.BusinessFeatures) > 0 {
		parts = append(parts, "business_feature="+strings.Join(s.BusinessFeatures, ","))
	}
	if len(s.RequestCategories) > 0 {
		parts = append(parts, "request_category="+strings.Join(s.RequestCategories, ","))
	}
	if len(s.Products) > 0 {
		parts = append(parts, "product="+strings.Join(s.Products, ","))
	}
	return strings.Join(parts, "; ")
}

func jiraURL(baseURL, key string) string {
	return baseURL + "/browse/" + url.PathEscape(key)
}

func buildIssueBase(bi BoardIssue, details IssueDetails, baseURL string, opts Options) ReportIssue {
	summary := bi.Summary
	if strings.TrimSpace(summary) == "" {
		summary = details.Summary
	}
	status := bi.Status
	if strings.TrimSpace(status) == "" {
		status = details.Status
	}
	ri := ReportIssue{
		Key:                bi.Key,
		Summary:            summary,
		Status:             status,
		Assignee:           firstNonEmpty(details.AssigneeID, bi.Assignee),
		AssigneeName:       firstNonEmpty(details.AssigneeName, bi.AssigneeName),
		IssueType:          firstNonEmpty(details.IssueType, bi.Type, bi.TypeID),
		Priority:           firstNonEmpty(details.Priority, bi.Priority),
		StoryPoints:        bi.StoryPoints,
		Epic:               bi.Epic,
		Sprint:             strings.TrimSpace(details.Sprint),
		PlannedUAT:         details.PlannedUAT,
		AmendedUAT:         details.AmendedUAT,
		ActualUAT:          details.ActualUAT,
		InfoSecSignOffDate: details.InfoSecSignOffDate,
		InfoSecStatus:      details.InfoSecStatus,
		JiraURL:            jiraURL(baseURL, bi.Key),
	}
	if v := firstNonEmpty(details.DeliveryTeam, extraField(bi, opts.DeliveryTeamField)); v != "" {
		ri.DeliveryTeam = deliveryTeamLabel(v, opts.Scope.DeliveryTeamAliases)
	}
	ri.BusinessFeature = firstNonEmpty(details.BusinessFeature, extraField(bi, opts.BusinessFeatureField))
	ri.RequestCategory = firstNonEmpty(details.RequestCategory, extraField(bi, opts.RequestCategoryField))
	ri.Product = firstNonEmpty(details.Product, extraField(bi, opts.ProductField))
	ri.PlannedDevEffort = strings.TrimSpace(details.PlannedDevEffort)
	ri.PlannedQAEffort = strings.TrimSpace(details.PlannedQAEffort)
	ri.DoneEffort = strings.TrimSpace(details.ActualEffort)
	plannedTotal := strings.TrimSpace(details.TotalEffort)
	if plannedTotal == "" && (ri.PlannedDevEffort != "" || ri.PlannedQAEffort != "") {
		dev, devOK := ParseEffortNumber(ri.PlannedDevEffort)
		qa, qaOK := ParseEffortNumber(ri.PlannedQAEffort)
		if devOK || qaOK {
			plannedTotal = formatEffortNumber(dev + qa)
		}
	}
	ri.PlannedEffort = plannedTotal
	if planned, ok := ParseEffortNumber(plannedTotal); ok {
		if done, doneOK := ParseEffortNumber(ri.DoneEffort); doneOK {
			ri.EffortDelta = formatEffortDelta(planned - done)
		}
	}
	return ri
}

// ParseEffortNumber extracts an effort value such as "28", "28h", "45m",
// "7h 30m" or "12.5 hours" as hours. Non-numeric/empty values are ignored.
func ParseEffortNumber(raw string) (float64, bool) {
	s := strings.TrimSpace(strings.ReplaceAll(raw, ",", ""))
	if s == "" {
		return 0, false
	}
	start, end := -1, -1
	for i, r := range s {
		isDigit := r >= '0' && r <= '9'
		if start < 0 {
			if isDigit {
				start = i
				end = i + 1
			} else if r == '-' || r == '+' || r == '.' {
				start = i
			}
			continue
		}
		if isDigit || r == '.' {
			end = i + 1
			continue
		}
		break
	}
	if start < 0 || end <= start {
		return 0, false
	}
	v, err := strconv.ParseFloat(s[start:end], 64)
	if err != nil {
		return 0, false
	}
	rest := strings.ToLower(strings.TrimSpace(s[end:]))
	switch {
	case strings.HasPrefix(rest, "m"):
		return v / 60, true
	case strings.HasPrefix(rest, "d"):
		return v * 8, true
	case strings.HasPrefix(rest, "h"):
		rest = strings.TrimSpace(rest[1:])
		rest = strings.TrimPrefix(rest, "r")
		rest = strings.TrimPrefix(rest, "s")
		rest = strings.TrimSpace(rest)
		if mStart, mEnd := leadingNumberBounds(rest); mStart >= 0 && mEnd > mStart {
			if strings.HasPrefix(strings.TrimSpace(rest[mEnd:]), "m") {
				if minutes, err := strconv.ParseFloat(rest[mStart:mEnd], 64); err == nil {
					v += minutes / 60
				}
			}
		}
	}
	return v, true
}

func leadingNumberBounds(s string) (start, end int) {
	start, end = -1, -1
	for i, r := range s {
		isDigit := r >= '0' && r <= '9'
		if start < 0 {
			if isDigit {
				start = i
				end = i + 1
			} else if r == '-' || r == '+' || r == '.' {
				start = i
			}
			continue
		}
		if isDigit || r == '.' {
			end = i + 1
			continue
		}
		break
	}
	return start, end
}

func formatEffortNumber(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-0" {
		s = "0"
	}
	return s
}

func formatEffortDelta(v float64) string {
	s := formatEffortNumber(v)
	if v > 0 {
		return "+" + s
	}
	return s
}

func buildIssueRow(bi BoardIssue, details IssueDetails, today time.Time, baseURL string, opts Options) ReportIssue {
	ri := buildIssueBase(bi, details, baseURL, opts)

	_, amendedOK := ParseDate(details.AmendedUAT)
	_, plannedOK := ParseDate(details.PlannedUAT)
	_, actualOK := ParseDate(details.ActualUAT)
	if details.AmendedUAT != "" && !amendedOK {
		ri.Notes = append(ri.Notes, fmt.Sprintf("invalid amended UAT date %q", details.AmendedUAT))
	}
	if details.PlannedUAT != "" && !plannedOK {
		ri.Notes = append(ri.Notes, fmt.Sprintf("invalid planned UAT date %q", details.PlannedUAT))
	}
	if details.ActualUAT != "" && !actualOK {
		ri.Notes = append(ri.Notes, fmt.Sprintf("invalid actual UAT date %q", details.ActualUAT))
	}
	if details.AmendedUAT != "" && !amendedOK && plannedOK {
		ri.Notes = append(ri.Notes, "amended date invalid; fell back to planned UAT date")
	}

	eff, source, ok := EffectiveDate(details.PlannedUAT, details.AmendedUAT)
	if !ok {
		return ri
	}
	ri.EffectiveUAT = eff.Format(dateLayout)
	ri.EffectiveSource = source
	ri.HasEffective = true
	ri.DeltaDays = int(eff.Sub(today) / (24 * time.Hour))
	return ri
}

func windowLabel(start, end time.Time) string {
	const layout = "Mon 02 Jan 2006"
	if start.Equal(end) {
		return "Tomorrow: " + start.Format(layout)
	}
	return start.Format(layout) + " – " + end.Format(layout)
}

// keyLess compares Jira keys, ordering numeric suffixes numerically so that
// MRW-99 sorts before MRW-100.
func keyLess(a, b string) bool {
	pa, na, oka := splitKey(a)
	pb, nb, okb := splitKey(b)
	if oka && okb && pa == pb {
		if na != nb {
			return na < nb
		}
	}
	return a < b
}

func splitKey(key string) (prefix string, num int, ok bool) {
	i := strings.LastIndexByte(key, '-')
	if i <= 0 || i == len(key)-1 {
		return "", 0, false
	}
	n, err := strconv.Atoi(key[i+1:])
	if err != nil {
		return "", 0, false
	}
	return key[:i], n, true
}
