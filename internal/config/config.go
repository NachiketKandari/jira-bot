// Package config loads the YAML configuration shared by the CCB monitor and
// the daily UAT dashboard.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Duration decodes time.ParseDuration strings from YAML.
type Duration time.Duration

func (d *Duration) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.ScalarNode {
		return fmt.Errorf("duration must be a string such as 30s or 15m")
	}
	v, err := time.ParseDuration(node.Value)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", node.Value, err)
	}
	*d = Duration(v)
	return nil
}

func (d Duration) Duration() time.Duration { return time.Duration(d) }

func (d Duration) String() string { return time.Duration(d).String() }

// Config is the complete application configuration.
type Config struct {
	Timezone string `yaml:"timezone"`
	Jira     Jira   `yaml:"jira"`
	CCB      CCB    `yaml:"ccb"`
	Mail     Mail   `yaml:"mail"`
	UAT      UAT    `yaml:"uat"`
}

type Jira struct {
	BaseURL          string            `yaml:"base_url"`
	UserID           string            `yaml:"user_id"`
	Timeout          Duration          `yaml:"timeout"`
	UserAgent        string            `yaml:"user_agent"`
	MaxResponseBytes int64             `yaml:"max_response_bytes"`
	Headers          map[string]string `yaml:"headers"`
	Auth             Auth              `yaml:"auth"`
}

type Auth struct {
	Cookie string `yaml:"cookie"`
}

type CCB struct {
	DashboardEndpoint string `yaml:"dashboard_endpoint"`
	FilterID          string `yaml:"filter_id"`
	XStatType         string `yaml:"x_stat_type"`
	YStatType         string `yaml:"y_stat_type"`
	SortDirection     string `yaml:"sort_direction"`
	SortBy            string `yaml:"sort_by"`
	NumberToShow      int    `yaml:"number_to_show"`
	CacheBuster       bool   `yaml:"cache_buster"`
	// Mode selects how products ahead of the target are evaluated:
	// ordered_list (default) sums the metric across all products ahead of the
	// target; predecessor watches only the product immediately ahead (or the
	// explicitly configured predecessor_product).
	Mode               string            `yaml:"mode"`
	PredecessorProduct string            `yaml:"predecessor_product"`
	OrderedProducts    []string          `yaml:"ordered_products"`
	TargetProduct      string            `yaml:"target_product"`
	ProductAliases     map[string]string `yaml:"product_aliases"`
	Metric             string            `yaml:"metric"`
	SubjectPrefix      string            `yaml:"subject_prefix"`
	NotifyThresholds   []int             `yaml:"notify_thresholds"`
	Poll               CCBPoll           `yaml:"poll"`
	ErrorBackoffInit   Duration          `yaml:"error_backoff_initial"`
	ErrorBackoffMax    Duration          `yaml:"error_backoff_max"`
	RenotifyAfter      Duration          `yaml:"renotify_after"`
	StateFile          string            `yaml:"state_file"`
}

type CCBPoll struct {
	MinInterval Duration   `yaml:"min_interval"`
	Schedule    []PollRule `yaml:"schedule"`
}

type PollRule struct {
	MaxRemaining int      `yaml:"max_remaining"`
	Interval     Duration `yaml:"interval"`
}

type Mail struct {
	Endpoint string      `yaml:"endpoint"`
	APIKey   string      `yaml:"api_key"`
	Timeout  Duration    `yaml:"timeout"`
	Retries  int         `yaml:"retries"`
	Payload  MailPayload `yaml:"payload"`
}

// MailPayload is the exact request body shape captured from the mail gateway.
type MailPayload struct {
	DocType     string          `yaml:"docType"`
	JSONPayload MailJSONPayload `yaml:"jsonPayload"`
}

// MailJSONPayload holds the eight string fields from the captured request.
type MailJSONPayload struct {
	SequenceNumber  string `yaml:"sequenceNumber"`
	MatchAccount    string `yaml:"matchAccount"`
	ToEmailAddress  string `yaml:"toEmailAddress"`
	StatementDate   string `yaml:"statementDate"`
	FileName        string `yaml:"fileName"`
	CustomerName    string `yaml:"customerName"`
	SchemeName      string `yaml:"schemeName"`
	OneTimePassword string `yaml:"oneTimePassword"`
}

type UAT struct {
	BoardEndpoint      string      `yaml:"board_endpoint"`
	RapidViewID        int         `yaml:"rapid_view_id"`
	SelectedProjectKey string      `yaml:"selected_project_key"`
	ActiveQuickFilters string      `yaml:"active_quick_filters"`
	IssueLimit         int         `yaml:"issue_limit"`
	CacheBuster        bool        `yaml:"cache_buster"`
	IssueEndpoint      string      `yaml:"issue_endpoint"`
	Statuses           UATStatuses `yaml:"statuses"`
	Fields             UATFields   `yaml:"fields"`
	Scope              UATScope    `yaml:"scope"`
	WeekendLookahead   bool        `yaml:"weekend_lookahead"`
	ReportTitle        string      `yaml:"report_title"`
	OutputPath         string      `yaml:"output_path"`
	FetchConcurrency   int         `yaml:"fetch_concurrency"`
}

type UATStatuses struct {
	InDevelopment string `yaml:"in_development"`
	InfoSec       string `yaml:"infosec"`
	UATSignOff    string `yaml:"uat_sign_off"`
}

type UATFields struct {
	PlannedUAT         string `yaml:"planned_uat"`
	AmendedUAT         string `yaml:"amended_uat"`
	InfoSecStatus      string `yaml:"infosec_status"`
	ActualUAT          string `yaml:"actual_uat"`
	InfoSecSignOffDate string `yaml:"infosec_signoff_date"`
	DeliveryTeam       string `yaml:"delivery_team"`
	BusinessFeature    string `yaml:"business_feature"`
	RequestCategory    string `yaml:"request_category"`
	Product            string `yaml:"product"`
	PlannedDevEffort   string `yaml:"planned_dev_effort"`
	PlannedQAEffort    string `yaml:"planned_qa_effort"`
	TotalEffort        string `yaml:"total_effort"`
	ActualEffort       string `yaml:"actual_effort"`
	Sprint             string `yaml:"sprint"`
}

// CCB evaluation modes.
const (
	CCBModeOrderedList = "ordered_list"
	CCBModePredecessor = "predecessor"
)

// UAT scope mode values.
const (
	UATScopeModeMyIssues = "my_issues"
	UATScopeModeMFNew    = "mf_new"
	UATScopeModeMFLegacy = "mf_legacy"
	UATScopeModeManager  = "manager"
)

type UATScope struct {
	Mode                string            `yaml:"mode"`
	User                UATUserScope      `yaml:"user"`
	QuickFilters        UATQuickFilters   `yaml:"quick_filters"`
	ProjectKey          string            `yaml:"project_key"`
	IssueTypes          []string          `yaml:"issue_types"`
	DeliveryTeams       []string          `yaml:"delivery_team"`
	DeliveryTeamAliases map[string]string `yaml:"delivery_team_aliases"`
	BusinessFeatures    []string          `yaml:"business_feature"`
	RequestCategories   []string          `yaml:"request_category"`
	Products            []string          `yaml:"product"`
}

type UATUserScope struct {
	AccountID    string `yaml:"account_id"`
	DisplayName  string `yaml:"display_name"`
	OnlyMyIssues bool   `yaml:"only_my_issues"`
}

type UATQuickFilters struct {
	OnlyMyIssues string `yaml:"only_my_issues"`
}

// Default returns the configuration used for omitted YAML keys.
func Default() *Config {
	return &Config{
		Timezone: "Asia/Kolkata",
		Jira: Jira{
			BaseURL:          "https://tracker.example.invalid",
			Timeout:          Duration(20 * time.Second),
			UserAgent:        "automation/1.0",
			MaxResponseBytes: 10 << 20,
			Headers: map[string]string{
				"X-Requested-With": "XMLHttpRequest",
			},
		},
		CCB: CCB{
			DashboardEndpoint: "/rest/gadget/1.0/twodimensionalfilterstats/generate",
			FilterID:          "filter-15046",
			XStatType:         "statuses",
			YStatType:         "customfield_11423",
			SortDirection:     "desc",
			SortBy:            "total",
			NumberToShow:      50,
			CacheBuster:       true,
			OrderedProducts: []string{
				"Product A", "Product B", "Target Product",
			},
			TargetProduct:    "Target Product",
			ProductAliases:   map[string]string{},
			Metric:           "submitted",
			SubjectPrefix:    "[Alert]",
			NotifyThresholds: []int{3},
			Poll: CCBPoll{
				MinInterval: Duration(time.Minute),
				Schedule: []PollRule{
					{MaxRemaining: 0, Interval: Duration(time.Minute)},
					{MaxRemaining: 3, Interval: Duration(2 * time.Minute)},
					{MaxRemaining: 6, Interval: Duration(15 * time.Minute)},
					{MaxRemaining: 12, Interval: Duration(30 * time.Minute)},
					{MaxRemaining: 1_000_000, Interval: Duration(time.Hour)},
				},
			},
			ErrorBackoffInit: Duration(time.Minute),
			ErrorBackoffMax:  Duration(15 * time.Minute),
			RenotifyAfter:    Duration(4 * time.Hour),
			StateFile:        "state/ccb-monitor.json",
		},
		Mail: Mail{
			Timeout: Duration(15 * time.Second),
			Retries: 2,
		},
		UAT: UAT{
			BoardEndpoint:      "/rest/greenhopper/1.0/xboard/plan/backlog/data.json",
			RapidViewID:        88,
			SelectedProjectKey: "MRW",
			IssueLimit:         1000,
			CacheBuster:        true,
			IssueEndpoint:      "/secure/AjaxIssueAction!default.jspa",
			Statuses: UATStatuses{
				InDevelopment: "In Development",
				InfoSec:       "InfoSec",
				UATSignOff:    "UAT Sign-Off",
			},
			Fields: UATFields{
				PlannedUAT:       "customfield_10415",
				AmendedUAT:       "customfield_10416",
				InfoSecStatus:    "customfield_10435",
				ActualUAT:        "customfield_10420",
				DeliveryTeam:     "customfield_10401",
				BusinessFeature:  "customfield_10338",
				RequestCategory:  "customfield_10409",
				PlannedDevEffort: "customfield_10411",
				PlannedQAEffort:  "customfield_10412",
				TotalEffort:      "customfield_10500",
				Sprint:           "customfield_10109",
			},
			Scope: UATScope{
				Mode:         UATScopeModeManager,
				QuickFilters: UATQuickFilters{OnlyMyIssues: "95"},
			},
			WeekendLookahead: true,
			ReportTitle:      "Daily UAT Checker",
			OutputPath:       "out/uat-dashboard.html",
			FetchConcurrency: 4,
		},
	}
}

// Load reads path, overlays it on defaults, validates it and resolves relative
// paths against the directory containing the config file.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	cfg := Default()
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	cfg.normalize()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	base, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("resolve config dir: %w", err)
	}
	cfg.CCB.StateFile = resolve(base, cfg.CCB.StateFile)
	cfg.UAT.OutputPath = resolve(base, cfg.UAT.OutputPath)
	return cfg, nil
}

func resolve(base, p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(base, p)
}

// normalize trims operator-supplied strings and list/map entries so validation
// and runtime matching do not depend on accidental surrounding whitespace.
// Credentials and captured-payload values are intentionally left untouched.
func (c *Config) normalize() {
	trim := func(s *string) { *s = strings.TrimSpace(*s) }
	trim(&c.Timezone)
	trim(&c.Jira.BaseURL)
	trim(&c.Jira.UserID)
	trim(&c.Jira.UserAgent)
	if len(c.Jira.Headers) > 0 {
		headers := make(map[string]string, len(c.Jira.Headers))
		for k, v := range c.Jira.Headers {
			if nk := strings.TrimSpace(k); nk != "" {
				headers[nk] = strings.TrimSpace(v)
			}
		}
		c.Jira.Headers = headers
	}
	trim(&c.CCB.DashboardEndpoint)
	trim(&c.CCB.FilterID)
	trim(&c.CCB.XStatType)
	trim(&c.CCB.YStatType)
	trim(&c.CCB.SortDirection)
	trim(&c.CCB.SortBy)
	trim(&c.CCB.TargetProduct)
	trim(&c.CCB.PredecessorProduct)
	trim(&c.CCB.Metric)
	trim(&c.CCB.SubjectPrefix)
	c.CCB.Mode = c.effectiveCCBMode()
	trim(&c.CCB.StateFile)
	normalizeStrings(c.CCB.OrderedProducts)
	c.CCB.ProductAliases = normalizeAliases(c.CCB.ProductAliases)
	trim(&c.Mail.Endpoint)
	trim(&c.UAT.BoardEndpoint)
	trim(&c.UAT.SelectedProjectKey)
	trim(&c.UAT.ActiveQuickFilters)
	trim(&c.UAT.IssueEndpoint)
	trim(&c.UAT.Statuses.InDevelopment)
	trim(&c.UAT.Statuses.InfoSec)
	trim(&c.UAT.Statuses.UATSignOff)
	trim(&c.UAT.Fields.PlannedUAT)
	trim(&c.UAT.Fields.AmendedUAT)
	trim(&c.UAT.Fields.InfoSecStatus)
	trim(&c.UAT.Fields.ActualUAT)
	trim(&c.UAT.Fields.InfoSecSignOffDate)
	trim(&c.UAT.Fields.DeliveryTeam)
	trim(&c.UAT.Fields.BusinessFeature)
	trim(&c.UAT.Fields.RequestCategory)
	trim(&c.UAT.Fields.Product)
	trim(&c.UAT.Fields.PlannedDevEffort)
	trim(&c.UAT.Fields.PlannedQAEffort)
	trim(&c.UAT.Fields.TotalEffort)
	trim(&c.UAT.Fields.ActualEffort)
	trim(&c.UAT.Fields.Sprint)
	trim(&c.UAT.Scope.User.AccountID)
	trim(&c.UAT.Scope.User.DisplayName)
	trim(&c.UAT.Scope.QuickFilters.OnlyMyIssues)
	trim(&c.UAT.Scope.ProjectKey)
	normalizeStrings(c.UAT.Scope.IssueTypes)
	normalizeStrings(c.UAT.Scope.DeliveryTeams)
	c.UAT.Scope.DeliveryTeamAliases = normalizeAliases(c.UAT.Scope.DeliveryTeamAliases)
	normalizeStrings(c.UAT.Scope.BusinessFeatures)
	normalizeStrings(c.UAT.Scope.RequestCategories)
	normalizeStrings(c.UAT.Scope.Products)
	trim(&c.UAT.ReportTitle)
	trim(&c.UAT.OutputPath)
	c.UAT.Scope.Mode = NormalizeUATScopeMode(c.UAT.Scope.Mode)
}

// effectiveCCBMode normalizes the configured mode. Setting
// predecessor_product while omitting mode implies predecessor mode; an
// explicit ordered_list plus predecessor_product is rejected by Validate.
func (c *Config) effectiveCCBMode() string {
	raw := strings.TrimSpace(c.CCB.Mode)
	mode := NormalizeCCBMode(raw)
	if raw == "" && strings.TrimSpace(c.CCB.PredecessorProduct) != "" {
		return CCBModePredecessor
	}
	return mode
}

// NormalizeCCBMode accepts common spellings such as "ordered-list",
// "list", "predecessor" or "previous" and returns the canonical mode.
func NormalizeCCBMode(s string) string {
	normalized := strings.ToLower(strings.TrimSpace(s))
	normalized = strings.NewReplacer("_", " ", "-", " ").Replace(normalized)
	normalized = strings.Join(strings.Fields(normalized), " ")
	switch normalized {
	case "", "ordered list", "list", "watch list", "all ahead":
		return CCBModeOrderedList
	case "predecessor", "previous", "single", "single product", "queue":
		return CCBModePredecessor
	default:
		return strings.ReplaceAll(normalized, " ", "_")
	}
}

// NormalizeUATScopeMode accepts common spellings such as "My Issues",
// "mf-new", "MF Legacy", "manager" or "full-board" and returns the canonical
// snake_case mode.
func NormalizeUATScopeMode(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer("_", " ", "-", " ").Replace(s)
	normalized := strings.Join(strings.Fields(s), "_")
	switch normalized {
	case "all", "full", "full_board", "team", "manager_view":
		return UATScopeModeManager
	default:
		return normalized
	}
}

func normalizeStrings(values []string) {
	for i := range values {
		values[i] = strings.TrimSpace(values[i])
	}
}

func normalizeAliases(values map[string]string) map[string]string {
	if len(values) == 0 {
		return values
	}
	out := make(map[string]string, len(values))
	for raw, label := range values {
		out[strings.TrimSpace(raw)] = strings.TrimSpace(label)
	}
	return out
}

// Validate checks the configuration invariants without performing any I/O.
func (c *Config) Validate() error {
	if _, err := time.LoadLocation(c.Timezone); err != nil {
		return fmt.Errorf("config: invalid timezone %q: %w", c.Timezone, err)
	}
	if !strings.HasPrefix(c.Jira.BaseURL, "http://") && !strings.HasPrefix(c.Jira.BaseURL, "https://") {
		return errors.New("config: jira.base_url must be an absolute http(s) URL")
	}
	if c.Jira.Timeout.Duration() <= 0 {
		return errors.New("config: jira.timeout must be positive")
	}
	if c.CCB.DashboardEndpoint == "" || c.CCB.FilterID == "" {
		return errors.New("config: ccb.dashboard_endpoint and ccb.filter_id are required")
	}
	if !validFilterID(c.CCB.FilterID) {
		return fmt.Errorf("config: ccb.filter_id %q must be filter-<positive integer> from the dashboard URL", c.CCB.FilterID)
	}
	if c.CCB.XStatType == "" {
		return errors.New("config: ccb.x_stat_type is required")
	}
	if !validCustomFieldID(c.CCB.YStatType) {
		return fmt.Errorf("config: ccb.y_stat_type %q must be the real Y-axis custom field id (for example customfield_11423 from the dashboard URL)", c.CCB.YStatType)
	}
	if len(c.CCB.OrderedProducts) == 0 {
		return errors.New("config: ccb.ordered_products must not be empty")
	}
	seen := map[string]bool{}
	for _, p := range c.CCB.OrderedProducts {
		k := NormalizeProduct(p)
		if k == "" {
			return errors.New("config: ccb.ordered_products contains an empty name")
		}
		if seen[k] {
			return fmt.Errorf("config: duplicate ccb product %q", p)
		}
		seen[k] = true
	}
	targetIndex := -1
	for i, p := range c.CCB.OrderedProducts {
		if NormalizeProduct(p) == NormalizeProduct(c.CCB.TargetProduct) {
			targetIndex = i
			break
		}
	}
	if targetIndex < 0 {
		return fmt.Errorf("config: ccb.target_product %q is not in ccb.ordered_products", c.CCB.TargetProduct)
	}
	ccbMode := c.effectiveCCBMode()
	switch ccbMode {
	case CCBModeOrderedList:
		if c.CCB.PredecessorProduct != "" {
			return errors.New("config: ccb.predecessor_product requires ccb.mode: predecessor (or omit ccb.mode)")
		}
	case CCBModePredecessor:
		if c.CCB.PredecessorProduct != "" {
			predIndex := -1
			for i, p := range c.CCB.OrderedProducts {
				if NormalizeProduct(p) == NormalizeProduct(c.CCB.PredecessorProduct) {
					predIndex = i
					break
				}
			}
			if predIndex < 0 {
				return fmt.Errorf("config: ccb.predecessor_product %q is not in ccb.ordered_products", c.CCB.PredecessorProduct)
			}
			if predIndex >= targetIndex {
				return fmt.Errorf("config: ccb.predecessor_product %q must appear before ccb.target_product %q in ccb.ordered_products", c.CCB.PredecessorProduct, c.CCB.TargetProduct)
			}
		} else if targetIndex == 0 {
			return fmt.Errorf("config: ccb.mode predecessor requires a product before ccb.target_product %q in ccb.ordered_products or an explicit ccb.predecessor_product", c.CCB.TargetProduct)
		}
	default:
		return fmt.Errorf("config: ccb.mode must be ordered_list or predecessor, got %q", c.CCB.Mode)
	}
	if c.CCB.Metric != "submitted" && c.CCB.Metric != "total" && c.CCB.Metric != "approved_plus_submitted" {
		return fmt.Errorf("config: ccb.metric must be submitted, total or approved_plus_submitted, got %q", c.CCB.Metric)
	}
	if len(c.CCB.NotifyThresholds) == 0 {
		return errors.New("config: ccb.notify_thresholds must not be empty")
	}
	for _, t := range c.CCB.NotifyThresholds {
		if t < 0 {
			return fmt.Errorf("config: ccb.notify_thresholds contains negative value %d", t)
		}
	}
	if c.CCB.Poll.MinInterval.Duration() < time.Second {
		return errors.New("config: ccb.poll.min_interval must be at least 1s")
	}
	if len(c.CCB.Poll.Schedule) == 0 {
		return errors.New("config: ccb.poll.schedule must not be empty")
	}
	for _, r := range c.CCB.Poll.Schedule {
		if r.MaxRemaining < 0 {
			return fmt.Errorf("config: ccb.poll.schedule max_remaining must be >= 0, got %d", r.MaxRemaining)
		}
		if r.Interval.Duration() < c.CCB.Poll.MinInterval.Duration() {
			return fmt.Errorf("config: ccb.poll.schedule interval %s is below min_interval %s", r.Interval, c.CCB.Poll.MinInterval)
		}
	}
	if c.CCB.ErrorBackoffInit.Duration() <= 0 || c.CCB.ErrorBackoffMax.Duration() <= 0 {
		return errors.New("config: ccb error backoff durations must be positive")
	}
	if c.UAT.BoardEndpoint == "" || c.UAT.IssueEndpoint == "" || c.UAT.SelectedProjectKey == "" {
		return errors.New("config: uat.board_endpoint, uat.issue_endpoint and uat.selected_project_key are required")
	}
	if c.UAT.RapidViewID <= 0 || c.UAT.IssueLimit <= 0 {
		return errors.New("config: uat.rapid_view_id and uat.issue_limit must be positive")
	}
	if c.UAT.FetchConcurrency < 1 || c.UAT.FetchConcurrency > 32 {
		return errors.New("config: uat.fetch_concurrency must be between 1 and 32")
	}
	if c.UAT.Statuses.InDevelopment == "" || c.UAT.Statuses.InfoSec == "" || c.UAT.Statuses.UATSignOff == "" {
		return errors.New("config: all uat.statuses values are required")
	}
	for _, f := range []struct {
		key      string
		value    string
		required bool
	}{
		{"planned_uat", c.UAT.Fields.PlannedUAT, true},
		{"amended_uat", c.UAT.Fields.AmendedUAT, true},
		{"infosec_status", c.UAT.Fields.InfoSecStatus, true},
		{"actual_uat", c.UAT.Fields.ActualUAT, false},
		{"infosec_signoff_date", c.UAT.Fields.InfoSecSignOffDate, false},
		{"delivery_team", c.UAT.Fields.DeliveryTeam, false},
		{"business_feature", c.UAT.Fields.BusinessFeature, false},
		{"request_category", c.UAT.Fields.RequestCategory, false},
		{"product", c.UAT.Fields.Product, false},
		{"planned_dev_effort", c.UAT.Fields.PlannedDevEffort, false},
		{"planned_qa_effort", c.UAT.Fields.PlannedQAEffort, false},
		{"total_effort", c.UAT.Fields.TotalEffort, false},
		{"actual_effort", c.UAT.Fields.ActualEffort, false},
		{"sprint", c.UAT.Fields.Sprint, false},
	} {
		if f.value == "" {
			if f.required {
				return fmt.Errorf("config: uat.fields.%s is required", f.key)
			}
			continue
		}
		if !validCustomFieldID(f.value) {
			return fmt.Errorf("config: uat.fields.%s %q must be customfield_<positive integer>", f.key, f.value)
		}
	}
	mode := NormalizeUATScopeMode(c.UAT.Scope.Mode)
	switch mode {
	case UATScopeModeMyIssues:
		if c.UAT.Scope.User.DisplayName != "" && c.UAT.Scope.User.AccountID == "" {
			return errors.New("config: uat.scope.user.display_name requires uat.scope.user.account_id")
		}
		if c.UAT.Scope.QuickFilters.OnlyMyIssues == "" && c.UAT.Scope.User.AccountID == "" && c.UAT.ActiveQuickFilters == "" {
			return errors.New("config: uat.scope.mode my_issues requires uat.scope.quick_filters.only_my_issues, uat.scope.user.account_id or uat.active_quick_filters")
		}
	case UATScopeModeManager:
		// Manager mode reads the full board without a quick filter. Explicit
		// scope filters (delivery_team, business_feature, ...) may still narrow it.
	case UATScopeModeMFNew, UATScopeModeMFLegacy:
		if c.UAT.Fields.DeliveryTeam == "" {
			return errors.New("config: uat.scope.mode mf_new/mf_legacy requires uat.fields.delivery_team")
		}
		requiredTeam := "MF New"
		if mode == UATScopeModeMFLegacy {
			requiredTeam = "MF Legacy"
		}
		if len(c.UAT.Scope.DeliveryTeams) > 0 &&
			!(len(c.UAT.Scope.DeliveryTeams) == 1 && strings.EqualFold(normalizeKeyword(c.UAT.Scope.DeliveryTeams[0]), normalizeKeyword(requiredTeam))) {
			return fmt.Errorf("config: uat.scope.mode %s conflicts with uat.scope.delivery_team; leave delivery_team empty or set [%q]", mode, requiredTeam)
		}
		if mode == UATScopeModeMFLegacy {
			for raw, label := range c.UAT.Scope.DeliveryTeamAliases {
				if normalizeKeyword(raw) == "mf" && !strings.EqualFold(normalizeKeyword(label), normalizeKeyword("MF Legacy")) {
					return fmt.Errorf("config: uat.scope.delivery_team_aliases key %q maps to %q, but mf_legacy requires MF Legacy", raw, label)
				}
			}
		}
	default:
		return fmt.Errorf("config: uat.scope.mode must be my_issues, mf_new, mf_legacy or manager, got %q", c.UAT.Scope.Mode)
	}
	for _, list := range []struct {
		key    string
		values []string
	}{
		{"issue_types", c.UAT.Scope.IssueTypes},
		{"delivery_team", c.UAT.Scope.DeliveryTeams},
		{"business_feature", c.UAT.Scope.BusinessFeatures},
		{"request_category", c.UAT.Scope.RequestCategories},
		{"product", c.UAT.Scope.Products},
	} {
		for _, value := range list.values {
			if value == "" {
				return fmt.Errorf("config: uat.scope.%s contains an empty value", list.key)
			}
		}
	}
	seenAliases := map[string]bool{}
	for raw, label := range c.UAT.Scope.DeliveryTeamAliases {
		if raw == "" || label == "" {
			return errors.New("config: uat.scope.delivery_team_aliases keys and values must be non-empty")
		}
		key := normalizeKeyword(raw)
		if seenAliases[key] {
			return fmt.Errorf("config: duplicate uat.scope.delivery_team_aliases key %q", raw)
		}
		seenAliases[key] = true
	}
	if len(c.UAT.Scope.DeliveryTeams) > 0 && c.UAT.Fields.DeliveryTeam == "" {
		return errors.New("config: uat.scope.delivery_team requires uat.fields.delivery_team")
	}
	if len(c.UAT.Scope.BusinessFeatures) > 0 && c.UAT.Fields.BusinessFeature == "" {
		return errors.New("config: uat.scope.business_feature requires uat.fields.business_feature")
	}
	if len(c.UAT.Scope.RequestCategories) > 0 && c.UAT.Fields.RequestCategory == "" {
		return errors.New("config: uat.scope.request_category requires uat.fields.request_category")
	}
	if len(c.UAT.Scope.Products) > 0 && c.UAT.Fields.Product == "" {
		return errors.New("config: uat.scope.product requires uat.fields.product")
	}
	if c.UAT.OutputPath == "" {
		return errors.New("config: uat.output_path is required")
	}
	if c.Mail.Timeout.Duration() <= 0 {
		return errors.New("config: mail.timeout must be positive")
	}
	if c.Mail.Retries < 0 {
		return errors.New("config: mail.retries must be >= 0")
	}
	return nil
}

func validFilterID(s string) bool {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "filter-") {
		return false
	}
	rest := strings.TrimPrefix(s, "filter-")
	if rest == "" || rest[0] < '1' || rest[0] > '9' {
		return false
	}
	n, err := strconv.Atoi(rest)
	return err == nil && n > 0
}

func normalizeKeyword(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(s)), " "))
}

func validCustomFieldID(s string) bool {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "customfield_") {
		return false
	}
	rest := strings.TrimPrefix(s, "customfield_")
	if rest == "" || rest[0] < '1' || rest[0] > '9' {
		return false
	}
	n, err := strconv.Atoi(rest)
	return err == nil && n > 0
}

// NormalizeProduct folds case, whitespace and hyphen/underscore differences
// so board labels can be matched to config names reliably.
func NormalizeProduct(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, "-", " ")
	s = strings.ReplaceAll(s, "_", " ")
	return strings.Join(strings.Fields(s), " ")
}

// SortedPollRules returns the poll schedule ordered from smallest to largest
// max_remaining so the first matching rule wins.
func (c *Config) SortedPollRules() []PollRule {
	rules := append([]PollRule(nil), c.CCB.Poll.Schedule...)
	sort.SliceStable(rules, func(i, j int) bool {
		return rules[i].MaxRemaining < rules[j].MaxRemaining
	})
	return rules
}
