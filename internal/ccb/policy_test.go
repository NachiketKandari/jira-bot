package ccb

import (
	"strings"
	"testing"
	"time"
)

func testPolicy() Policy {
	return Policy{
		OrderedProducts:  []string{"Alpha", "Beta", "Gamma", "Delta", "MF-FI"},
		TargetProduct:    "MF-FI",
		ProductAliases:   map[string]string{"MRW": "MF-FI"},
		Metric:           "submitted",
		NotifyThresholds: []int{3},
		Schedule: []PollRule{
			{MaxRemaining: 0, Interval: time.Minute},
			{MaxRemaining: 3, Interval: 2 * time.Minute},
			{MaxRemaining: 6, Interval: 15 * time.Minute},
			{MaxRemaining: 12, Interval: 30 * time.Minute},
			{MaxRemaining: 1_000_000, Interval: time.Hour},
		},
		MinInterval:         time.Minute,
		ErrorBackoffInitial: time.Minute,
		ErrorBackoffMax:     15 * time.Minute,
		RenotifyAfter:       4 * time.Hour,
	}
}

func TestEvaluateCapturedDashboard(t *testing.T) {
	dash, err := ParseDashboard([]byte(smallDashboardJSON))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	p := testPolicy()
	ev, err := Evaluate(dash, p)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if ev.Target != "MF-FI" {
		t.Errorf("Target = %q", ev.Target)
	}
	// only Alpha (4) and Gamma (3) are present and ahead of MF-FI; BSA and Delta missing.
	if ev.Remaining != 7 {
		t.Errorf("Remaining = %d, want 7", ev.Remaining)
	}
	if ev.AtTarget {
		t.Error("AtTarget should be false")
	}
	if len(ev.Ahead) != 2 || ev.Ahead[0].Name != "Alpha" || ev.Ahead[0].Distance != 4 || ev.Ahead[0].Submitted != 4 {
		t.Errorf("Ahead = %+v", ev.Ahead)
	}
	if len(ev.Products) != 5 {
		t.Fatalf("Products len = %d, want 5", len(ev.Products))
	}
	if ev.Products[1].Name != "Beta" || ev.Products[1].Present {
		t.Errorf("missing product not marked unknown: %+v", ev.Products[1])
	}
	joinedWarnings := strings.Join(ev.Warnings, "\n")
	if !strings.Contains(joinedWarnings, "Beta") || !strings.Contains(joinedWarnings, "Delta") {
		t.Errorf("expected missing product warnings, got %v", ev.Warnings)
	}
	if len(ev.SnapshotHash) != 64 {
		t.Errorf("SnapshotHash = %q, want 64 hex chars", ev.SnapshotHash)
	}
	ev2, err := Evaluate(dash, p)
	if err != nil {
		t.Fatalf("second Evaluate: %v", err)
	}
	if ev2.SnapshotHash != ev.SnapshotHash {
		t.Error("SnapshotHash should be stable")
	}

	// Change a count and ensure the snapshot hash changes.
	dash.Products["GAMMA"] = ProductStats{Name: "Gamma", Approved: 0, Submitted: 4, Total: 4, Present: true}
	ev3, err := Evaluate(dash, p)
	if err != nil {
		t.Fatalf("third Evaluate: %v", err)
	}
	if ev3.SnapshotHash == ev.SnapshotHash {
		t.Error("SnapshotHash should change when counts change")
	}
}

func TestEvaluateMetrics(t *testing.T) {
	dash, err := ParseDashboard([]byte(smallDashboardJSON))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	p := testPolicy()
	p.Metric = "total"
	ev, err := Evaluate(dash, p)
	if err != nil {
		t.Fatalf("Evaluate total: %v", err)
	}
	if ev.Remaining != 9 { // Alpha 6 + Gamma 3
		t.Errorf("total Remaining = %d, want 9", ev.Remaining)
	}
	p.Metric = "approved_plus_submitted"
	ev, err = Evaluate(dash, p)
	if err != nil {
		t.Fatalf("Evaluate approved_plus_submitted: %v", err)
	}
	if ev.Remaining != 9 { // (2+4) + (0+3)
		t.Errorf("approved_plus_submitted Remaining = %d, want 9", ev.Remaining)
	}
	p.Metric = "bogus"
	if _, err := Evaluate(dash, p); err == nil {
		t.Error("expected error for unknown metric")
	}
}

func TestEvaluateAliases(t *testing.T) {
	dash := &Dashboard{
		Products: map[string]ProductStats{
			"MRW":   {Name: "MRW", Approved: 1, Submitted: 2, Total: 3, Present: true},
			"ALPHA": {Name: "Alpha", Approved: 0, Submitted: 1, Total: 1, Present: true},
		},
	}
	p := Policy{
		OrderedProducts: []string{"Alpha", "MF-FI"},
		TargetProduct:   "MF-FI",
		ProductAliases:  map[string]string{"MRW": "MF-FI"},
		Metric:          "submitted",
	}
	ev, err := Evaluate(dash, p)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if ev.Remaining != 1 {
		t.Errorf("Remaining = %d, want 1", ev.Remaining)
	}
	target := ev.Products[1]
	if target.Name != "MF-FI" || !target.Present || target.Submitted != 2 {
		t.Errorf("alias target = %+v", target)
	}
	if len(ev.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", ev.Warnings)
	}
}

func TestEvaluateAtTargetAndValidation(t *testing.T) {
	dash, err := ParseDashboard([]byte(smallDashboardJSON))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	p := testPolicy()
	p.OrderedProducts = []string{"Gamma", "MF-FI"} // Gamma submitted=3 so not at target
	ev, err := Evaluate(dash, p)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if ev.Remaining != 3 || ev.AtTarget {
		t.Errorf("Remaining=%d AtTarget=%v", ev.Remaining, ev.AtTarget)
	}
	p.OrderedProducts = []string{"MF-FI"}
	dash.Products["MF FI"] = ProductStats{Name: "MF-FI", Submitted: 0, Total: 0, Present: true}
	ev, err = Evaluate(dash, p)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if ev.Remaining != 0 || !ev.AtTarget {
		t.Errorf("Remaining=%d AtTarget=%v, want 0,true", ev.Remaining, ev.AtTarget)
	}

	bad := testPolicy()
	bad.OrderedProducts = []string{"Alpha", "MF-FI", "alpha"}
	if _, err := Evaluate(dash, bad); err == nil {
		t.Error("expected duplicate ordered product error")
	}
	bad = testPolicy()
	bad.TargetProduct = "Missing"
	if _, err := Evaluate(dash, bad); err == nil {
		t.Error("expected missing target error")
	}
	bad = testPolicy()
	bad.TargetProduct = "   "
	if _, err := Evaluate(dash, bad); err == nil {
		t.Error("expected empty target error")
	}
	if _, err := Evaluate(nil, testPolicy()); err == nil {
		t.Error("expected nil dashboard error")
	}
}

func TestEvaluatePredecessorMode(t *testing.T) {
	dash, err := ParseDashboard([]byte(smallDashboardJSON))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	p := testPolicy()
	p.Mode = "predecessor"
	p.OrderedProducts = []string{"Alpha", "Gamma", "MF-FI"}
	p.TargetProduct = "MF-FI"

	// Predecessor defaults to Gamma (immediately before MF-FI), not Alpha+Gamma.
	ev, err := Evaluate(dash, p)
	if err != nil {
		t.Fatalf("Evaluate predecessor: %v", err)
	}
	if ev.Mode != "predecessor" || ev.WatchProduct != "Gamma" {
		t.Errorf("mode=%q watch=%q", ev.Mode, ev.WatchProduct)
	}
	if ev.Remaining != 3 {
		t.Errorf("Remaining = %d, want 3", ev.Remaining)
	}
	if len(ev.Ahead) != 1 || ev.Ahead[0].Name != "Gamma" || ev.Ahead[0].Submitted != 3 {
		t.Errorf("Ahead = %+v, want only Gamma", ev.Ahead)
	}
	if len(ev.Products) != 3 {
		t.Errorf("Products len = %d, want full ordered table", len(ev.Products))
	}

	// Explicit predecessor watches only Alpha.
	p.PredecessorProduct = "Alpha"
	ev, err = Evaluate(dash, p)
	if err != nil {
		t.Fatalf("Evaluate explicit predecessor: %v", err)
	}
	if ev.WatchProduct != "Alpha" || ev.Remaining != 4 || len(ev.Ahead) != 1 || ev.Ahead[0].Name != "Alpha" {
		t.Errorf("explicit predecessor eval = %+v", ev)
	}

	// Metric total applies to watched product only.
	p.Metric = "total"
	p.PredecessorProduct = "Gamma"
	ev, err = Evaluate(dash, p)
	if err != nil {
		t.Fatalf("Evaluate total predecessor: %v", err)
	}
	if ev.Remaining != 3 {
		t.Errorf("total Remaining = %d, want 3", ev.Remaining)
	}

	// Validation errors.
	bad := testPolicy()
	bad.Mode = "bogus"
	if _, err := Evaluate(dash, bad); err == nil {
		t.Error("expected unknown mode error")
	}
	bad = testPolicy()
	bad.Mode = "predecessor"
	bad.OrderedProducts = []string{"MF-FI"}
	if _, err := Evaluate(dash, bad); err == nil {
		t.Error("expected error when target has no predecessor")
	}
	bad = testPolicy()
	bad.Mode = "predecessor"
	bad.PredecessorProduct = "Missing"
	if _, err := Evaluate(dash, bad); err == nil {
		t.Error("expected missing predecessor error")
	}
	bad = testPolicy()
	bad.Mode = "predecessor"
	bad.PredecessorProduct = "MF-FI"
	if _, err := Evaluate(dash, bad); err == nil {
		t.Error("expected predecessor-not-before-target error")
	}
}

func TestNextInterval(t *testing.T) {
	p := testPolicy()
	rules := p.Schedule
	cases := []struct {
		remaining int
		want      time.Duration
	}{
		{0, time.Minute},
		{1, 2 * time.Minute},
		{3, 2 * time.Minute},
		{4, 15 * time.Minute},
		{6, 15 * time.Minute},
		{7, 30 * time.Minute},
		{12, 30 * time.Minute},
		{13, time.Hour},
		{1_000_000, time.Hour},
		{10_000_000, time.Minute},
	}
	for _, tc := range cases {
		if got := NextInterval(tc.remaining, rules, p.MinInterval); got != tc.want {
			t.Errorf("NextInterval(%d) = %s, want %s", tc.remaining, got, tc.want)
		}
	}
	// Rules are sorted on a copy.
	unsorted := []PollRule{{MaxRemaining: 10, Interval: time.Hour}, {MaxRemaining: 2, Interval: 5 * time.Minute}}
	if got := NextInterval(1, unsorted, time.Minute); got != 5*time.Minute {
		t.Errorf("unsorted NextInterval = %s", got)
	}
	if unsorted[0].MaxRemaining != 10 {
		t.Error("schedule slice must not be mutated")
	}
	if got := NextInterval(100, rules, time.Hour); got != time.Hour {
		t.Errorf("clamp to min = %s, want 1h", got)
	}
	if got := NextInterval(100, unsorted, 3*time.Minute); got != 3*time.Minute {
		t.Errorf("no matching rule should return min, got %s", got)
	}
	if got := NextInterval(100, nil, 0); got != time.Second {
		t.Errorf("zero min should never return zero, got %s", got)
	}
	if got := NextInterval(0, []PollRule{{MaxRemaining: 0, Interval: 0}}, 0); got != time.Second {
		t.Errorf("zero interval should never return zero, got %s", got)
	}
}
