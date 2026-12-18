package ccb

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"jira-automation/internal/config"
)

// PollRule maps a maximum remaining count to a polling interval.
type PollRule struct {
	MaxRemaining int
	Interval     time.Duration
}

// Policy configures evaluation, notification and polling behavior.
type Policy struct {
	// Mode is ordered_list (default) or predecessor. In predecessor mode only
	// PredecessorProduct (or the product immediately before TargetProduct in
	// OrderedProducts when empty) contributes to Remaining.
	Mode               string
	PredecessorProduct string
	OrderedProducts    []string
	TargetProduct      string
	ProductAliases     map[string]string
	Metric             string
	SubjectPrefix      string
	NotifyThresholds   []int
	Schedule           []PollRule
	MinInterval        time.Duration

	ErrorBackoffInitial time.Duration
	ErrorBackoffMax     time.Duration
	RenotifyAfter       time.Duration
	Location            *time.Location
}

// AheadProduct describes one product ahead of the target in approval order.
type AheadProduct struct {
	Name        string
	Submitted   int
	MetricValue int
	Distance    int
}

// Evaluation is the result of applying a Policy to a Dashboard.
type Evaluation struct {
	Mode         string
	WatchProduct string
	Target       string
	Remaining    int
	AtTarget     bool
	Ahead        []AheadProduct
	Products     []ProductStats
	SnapshotHash string
	Warnings     []string
}

// Evaluate computes the remaining metric ahead of the target product. In
// ordered_list mode this sums every product ahead of the target; in
// predecessor mode it tracks only the configured/immediate predecessor.
func Evaluate(dash *Dashboard, p Policy) (Evaluation, error) {
	if dash == nil {
		return Evaluation{}, fmt.Errorf("evaluate: dashboard is nil")
	}
	metric, err := normalizeMetric(p.Metric)
	if err != nil {
		return Evaluation{}, err
	}
	mode := config.NormalizeCCBMode(p.Mode)
	if mode != config.CCBModeOrderedList && mode != config.CCBModePredecessor {
		return Evaluation{}, fmt.Errorf("evaluate: unknown mode %q", p.Mode)
	}
	targetKey := config.NormalizeProduct(p.TargetProduct)
	if targetKey == "" {
		return Evaluation{}, fmt.Errorf("evaluate: target product is empty")
	}

	seen := make(map[string]bool, len(p.OrderedProducts))
	targetIndex := -1
	targetDisplay := ""
	type orderedProduct struct {
		display string
		key     string
	}
	ordered := make([]orderedProduct, 0, len(p.OrderedProducts))
	for _, name := range p.OrderedProducts {
		key := config.NormalizeProduct(name)
		if key == "" {
			return Evaluation{}, fmt.Errorf("evaluate: ordered products contains an empty name")
		}
		if seen[key] {
			return Evaluation{}, fmt.Errorf("evaluate: duplicate ordered product %q", name)
		}
		seen[key] = true
		display := collapseSpaces(name)
		ordered = append(ordered, orderedProduct{display: display, key: key})
		if key == targetKey {
			targetIndex = len(ordered) - 1
			targetDisplay = display
		}
	}
	if targetIndex < 0 {
		return Evaluation{}, fmt.Errorf("evaluate: target product %q is not in ordered products", p.TargetProduct)
	}

	watchIndex := -1
	if mode == config.CCBModePredecessor {
		if strings.TrimSpace(p.PredecessorProduct) != "" {
			predKey := config.NormalizeProduct(p.PredecessorProduct)
			for i, op := range ordered {
				if op.key == predKey {
					watchIndex = i
					break
				}
			}
			if watchIndex < 0 {
				return Evaluation{}, fmt.Errorf("evaluate: predecessor product %q is not in ordered products", p.PredecessorProduct)
			}
			if watchIndex >= targetIndex {
				return Evaluation{}, fmt.Errorf("evaluate: predecessor product %q must appear before target product %q", p.PredecessorProduct, p.TargetProduct)
			}
		} else {
			if targetIndex == 0 {
				return Evaluation{}, fmt.Errorf("evaluate: predecessor mode requires a product ahead of target %q", p.TargetProduct)
			}
			watchIndex = targetIndex - 1
		}
	}

	aliasMap := make(map[string]string, len(p.ProductAliases))
	for raw, canonical := range p.ProductAliases {
		rk := config.NormalizeProduct(raw)
		ck := config.NormalizeProduct(canonical)
		if rk == "" || ck == "" || rk == ck {
			continue
		}
		aliasMap[rk] = ck
	}
	reverseAlias := make(map[string][]string)
	for rawKey, canonicalKey := range aliasMap {
		reverseAlias[canonicalKey] = append(reverseAlias[canonicalKey], rawKey)
	}
	for k := range reverseAlias {
		sort.Strings(reverseAlias[k])
	}

	ev := Evaluation{
		Mode:     mode,
		Target:   targetDisplay,
		Products: make([]ProductStats, 0, len(ordered)),
		Warnings: append([]string(nil), dash.Warnings...),
	}
	if watchIndex >= 0 {
		ev.WatchProduct = ordered[watchIndex].display
	}

	var hashBuf strings.Builder
	for idx, op := range ordered {
		stats, foundKey := resolveProduct(dash, op.key, reverseAlias, aliasMap)
		if !foundKey {
			ev.Products = append(ev.Products, ProductStats{Name: op.display, Present: false})
			ev.Warnings = append(ev.Warnings, fmt.Sprintf("product %q is missing from dashboard", op.display))
			fmt.Fprintf(&hashBuf, "%s|0|0|0\n", op.key)
			continue
		}
		stats.Name = op.display
		stats.Present = true
		ev.Products = append(ev.Products, stats)
		fmt.Fprintf(&hashBuf, "%s|%d|%d|%d\n", op.key, stats.Approved, stats.Submitted, stats.Total)
		if idx < targetIndex {
			mv, err := metricValue(metric, stats)
			if err != nil {
				return Evaluation{}, err
			}
			if mode == config.CCBModeOrderedList {
				ev.Remaining += mv
				ev.Ahead = append(ev.Ahead, AheadProduct{
					Name:        op.display,
					Submitted:   stats.Submitted,
					MetricValue: mv,
					Distance:    targetIndex - idx,
				})
			} else if idx == watchIndex {
				ev.Remaining = mv
				ev.Ahead = append(ev.Ahead, AheadProduct{
					Name:        op.display,
					Submitted:   stats.Submitted,
					MetricValue: mv,
					Distance:    targetIndex - idx,
				})
			}
		}
	}
	ev.AtTarget = ev.Remaining == 0
	sum := sha256.Sum256([]byte(hashBuf.String()))
	ev.SnapshotHash = hex.EncodeToString(sum[:])
	return ev, nil
}

func resolveProduct(dash *Dashboard, canonicalKey string, reverseAlias map[string][]string, aliasMap map[string]string) (ProductStats, bool) {
	if st, ok := dash.Products[canonicalKey]; ok {
		return copyStats(st), true
	}
	for _, rawKey := range reverseAlias[canonicalKey] {
		if st, ok := dash.Products[rawKey]; ok {
			return copyStats(st), true
		}
	}
	// A board key may itself be mapped through an alias to the canonical key.
	for rawKey, st := range dash.Products {
		if mapped, ok := aliasMap[rawKey]; ok && mapped == canonicalKey {
			return copyStats(st), true
		}
	}
	return ProductStats{}, false
}

func copyStats(st ProductStats) ProductStats {
	out := st
	if st.Warnings != nil {
		out.Warnings = append([]string(nil), st.Warnings...)
	}
	return out
}

func normalizeMetric(metric string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(metric))
	switch m {
	case "submitted", "total", "approved_plus_submitted":
		return m, nil
	default:
		return "", fmt.Errorf("evaluate: unknown metric %q", metric)
	}
}

func metricValue(metric string, st ProductStats) (int, error) {
	switch metric {
	case "submitted":
		return st.Submitted, nil
	case "total":
		return st.Total, nil
	case "approved_plus_submitted":
		return st.Approved + st.Submitted, nil
	default:
		return 0, fmt.Errorf("evaluate: unknown metric %q", metric)
	}
}

// NextInterval picks the interval for the first matching poll rule, clamped to
// min. It never returns a non-positive duration.
func NextInterval(remaining int, rules []PollRule, min time.Duration) time.Duration {
	sorted := append([]PollRule(nil), rules...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].MaxRemaining < sorted[j].MaxRemaining
	})
	var chosen time.Duration
	matched := false
	for _, r := range sorted {
		if r.MaxRemaining >= remaining {
			chosen = r.Interval
			matched = true
			break
		}
	}
	if !matched {
		chosen = min
	}
	if chosen < min {
		chosen = min
	}
	if chosen <= 0 {
		chosen = time.Second
	}
	return chosen
}
