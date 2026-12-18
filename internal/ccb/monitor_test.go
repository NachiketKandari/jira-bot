package ccb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

type fakeSleeper struct {
	delays    []time.Duration
	stopAfter int
	cancel    context.CancelFunc
}

func (s *fakeSleeper) Sleep(ctx context.Context, d time.Duration) error {
	s.delays = append(s.delays, d)
	if s.stopAfter > 0 && len(s.delays) >= s.stopAfter {
		if s.cancel != nil {
			s.cancel()
		}
		return context.Canceled
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return nil
}

type fakeSource struct {
	calls int
	fn    func(call int, ctx context.Context) ([]byte, error)
}

func (s *fakeSource) Fetch(ctx context.Context) ([]byte, error) {
	call := s.calls
	s.calls++
	return s.fn(call, ctx)
}

type notifMsg struct {
	subject string
	body    string
}

type fakeNotifier struct {
	calls int
	errs  []error
	msgs  []notifMsg
}

func (n *fakeNotifier) Notify(ctx context.Context, subject, body string) error {
	call := n.calls
	n.calls++
	if call < len(n.errs) && n.errs[call] != nil {
		return n.errs[call]
	}
	n.msgs = append(n.msgs, notifMsg{subject: subject, body: body})
	return nil
}

type testProduct struct {
	Name      string
	Approved  int
	Submitted int
	Total     int
}

func dashboardBytes(products ...testProduct) []byte {
	raw := rawDashboard{TotalRows: len(products)}
	raw.Filter.FilterTitle = "Example_Dashboard"
	raw.FirstRow = rawRow{Cells: []rawCell{
		{Markup: `<span>Approved</span>`},
		{Markup: `<span>Submitted</span>`},
		{Markup: `T:`},
	}}
	var sumA, sumS, sumT int
	for _, p := range products {
		sumA += p.Approved
		sumS += p.Submitted
		sumT += p.Total
		raw.Rows = append(raw.Rows, rawRow{Cells: []rawCell{
			{Markup: p.Name},
			{Markup: fmt.Sprintf(`<a href='https://jira.example/?jql=status+%%3D+Approved'>%d</a>`, p.Approved)},
			{Markup: fmt.Sprintf(`<a href='https://jira.example/?jql=status+%%3D+Submitted'>%d</a>`, p.Submitted)},
			{Markup: fmt.Sprintf(`<a href='https://jira.example/?jql=project+1'>%d</a>`, p.Total), Classes: []string{"totals"}},
		}})
	}
	total := rawRow{Cells: []rawCell{
		{Markup: "Total Unique Issues:", Classes: []string{"totals"}},
		{Markup: fmt.Sprintf(`<a href='x'>%d</a>`, sumA), Classes: []string{"totals"}},
		{Markup: fmt.Sprintf(`<a href='x'>%d</a>`, sumS), Classes: []string{"totals"}},
		{Markup: fmt.Sprintf(`<a href='x'>%d</a>`, sumT), Classes: []string{"totals"}},
	}}
	raw.Rows = append(raw.Rows, total)
	b, _ := json.Marshal(raw)
	return b
}

func monitorPolicy() Policy {
	return Policy{
		OrderedProducts:  []string{"Alpha", "Gamma", "MF-FI"},
		TargetProduct:    "MF-FI",
		ProductAliases:   map[string]string{"MRW": "MF-FI"},
		Metric:           "submitted",
		NotifyThresholds: []int{3, 3},
		Schedule: []PollRule{
			{MaxRemaining: 0, Interval: time.Minute},
			{MaxRemaining: 3, Interval: 2 * time.Minute},
			{MaxRemaining: 100, Interval: 10 * time.Minute},
		},
		MinInterval:         time.Minute,
		ErrorBackoffInitial: time.Minute,
		ErrorBackoffMax:     15 * time.Minute,
		RenotifyAfter:       4 * time.Hour,
		Location:            time.FixedZone("IST", 5*3600+1800),
	}
}

func threeAway() []byte {
	return dashboardBytes(
		testProduct{Name: "Alpha", Approved: 0, Submitted: 2, Total: 2},
		testProduct{Name: "Gamma", Approved: 0, Submitted: 1, Total: 1},
		testProduct{Name: "MF-FI", Approved: 0, Submitted: 0, Total: 0},
	)
}

func TestMonitorOnceNotifyDedupeRearmRenotify(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state", "ccb-monitor.json")
	base := time.Date(2026, 12, 16, 11, 40, 0, 0, time.FixedZone("IST", 5*3600+1800))
	clk := &fakeClock{now: base}
	notifier := &fakeNotifier{}
	policy := monitorPolicy()
	current := threeAway()
	src := &fakeSource{fn: func(call int, ctx context.Context) ([]byte, error) {
		return current, nil
	}}
	m := &Monitor{
		Policy: policy, Source: src, Notifier: notifier, Clock: clk,
		StatePath: statePath, Once: true,
	}

	if err := m.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(notifier.msgs) != 1 {
		t.Fatalf("notifications = %d, want 1", len(notifier.msgs))
	}
	msg := notifier.msgs[0]
	if msg.subject != "[Alert] 3 submitted away from MF-FI" {
		t.Errorf("subject = %q", msg.subject)
	}
	for _, want := range []string{
		"Target: MF-FI", "Remaining: 3", "Threshold(s) reached: 3",
		"2026-12-16T11:40:00+05:30", "Alpha", "Gamma", "MF-FI", "Product", "Approved", "Submitted", "Total", "Distance",
	} {
		if !strings.Contains(msg.body, want) {
			t.Errorf("body missing %q:\n%s", want, msg.body)
		}
	}

	st, err := loadState(statePath)
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	if st.CycleDate != "2026-12-16" {
		t.Errorf("CycleDate = %q", st.CycleDate)
	}
	if !st.LastFetchedAt.Equal(base) {
		t.Errorf("LastFetchedAt = %v, want %v", st.LastFetchedAt, base)
	}
	if st.LastRemaining == nil || *st.LastRemaining != 3 {
		t.Errorf("LastRemaining = %v, want 3", st.LastRemaining)
	}
	if !st.Notified[3].Equal(base) {
		t.Errorf("Notified[3] = %v, want %v", st.Notified[3], base)
	}
	if st.ConsecutiveFailures != 0 {
		t.Errorf("ConsecutiveFailures = %d", st.ConsecutiveFailures)
	}
	rawState, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	if !strings.Contains(string(rawState), "\n  \"cycle_date\"") {
		t.Errorf("state should be indented JSON:\n%s", rawState)
	}

	// Same dashboard within cooldown: no duplicate mail.
	clk.now = base.Add(time.Hour)
	if err := m.Run(context.Background()); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if len(notifier.msgs) != 1 {
		t.Fatalf("notifications after dedupe = %d, want 1", len(notifier.msgs))
	}
	st, _ = loadState(statePath)
	if !st.Notified[3].Equal(base) {
		t.Errorf("Notified[3] changed on dedupe tick: %v", st.Notified[3])
	}

	// After RenotifyAfter: notify again.
	clk.now = base.Add(4 * time.Hour)
	if err := m.Run(context.Background()); err != nil {
		t.Fatalf("renotify Run: %v", err)
	}
	if len(notifier.msgs) != 2 {
		t.Fatalf("notifications after renotify = %d, want 2", len(notifier.msgs))
	}
	st, _ = loadState(statePath)
	if !st.Notified[3].Equal(clk.now) {
		t.Errorf("Notified[3] = %v, want %v", st.Notified[3], clk.now)
	}

	// Drop above threshold: re-arm.
	clk.now = base.Add(5 * time.Hour)
	current = dashboardBytes(
		testProduct{Name: "Alpha", Approved: 0, Submitted: 3, Total: 3},
		testProduct{Name: "Gamma", Approved: 0, Submitted: 1, Total: 1},
		testProduct{Name: "MF-FI", Approved: 0, Submitted: 0, Total: 0},
	)
	if err := m.Run(context.Background()); err != nil {
		t.Fatalf("rearm Run: %v", err)
	}
	if len(notifier.msgs) != 2 {
		t.Fatalf("notifications after rearm tick = %d, want 2", len(notifier.msgs))
	}
	st, _ = loadState(statePath)
	if _, ok := st.Notified[3]; ok {
		t.Errorf("Notified[3] should be removed when remaining > threshold: %v", st.Notified)
	}

	// Cross threshold again: notify.
	clk.now = base.Add(6 * time.Hour)
	current = threeAway()
	if err := m.Run(context.Background()); err != nil {
		t.Fatalf("re-cross Run: %v", err)
	}
	if len(notifier.msgs) != 3 {
		t.Fatalf("notifications after re-cross = %d, want 3", len(notifier.msgs))
	}
}

func TestMonitorPredecessorThresholdsZeroTwoThree(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	base := time.Date(2026, 12, 16, 11, 40, 0, 0, time.FixedZone("IST", 5*3600+1800))
	clk := &fakeClock{now: base}
	policy := monitorPolicy()
	policy.Mode = "predecessor"
	policy.OrderedProducts = []string{"Alpha", "Gamma", "MF-FI"}
	policy.TargetProduct = "MF-FI"
	policy.PredecessorProduct = "Alpha"
	policy.NotifyThresholds = []int{0, 2, 3}
	submitted := 3
	src := &fakeSource{fn: func(call int, ctx context.Context) ([]byte, error) {
		return dashboardBytes(
			testProduct{Name: "Alpha", Approved: 10 - submitted, Submitted: submitted, Total: 10},
			testProduct{Name: "Gamma", Approved: 0, Submitted: 5, Total: 5},
			testProduct{Name: "MF-FI", Approved: 0, Submitted: 0, Total: 0},
		), nil
	}}
	notifier := &fakeNotifier{}
	m := &Monitor{
		Policy: policy, Source: src, Notifier: notifier, Clock: clk,
		StatePath: statePath, Once: true,
	}
	runTick := func(sub int, advance time.Duration) {
		t.Helper()
		submitted = sub
		clk.now = clk.now.Add(advance)
		if err := m.Run(context.Background()); err != nil {
			t.Fatalf("Run submitted=%d: %v", sub, err)
		}
	}
	runTick(3, 0)
	if len(notifier.msgs) != 1 || !strings.Contains(notifier.msgs[0].subject, "Alpha: 3 submitted") {
		t.Fatalf("at 3 messages = %+v", notifier.msgs)
	}
	runTick(2, time.Minute)
	if len(notifier.msgs) != 2 || !strings.Contains(notifier.msgs[1].subject, "Alpha: 2 submitted") {
		t.Fatalf("at 2 messages = %+v", notifier.msgs)
	}
	runTick(0, time.Minute)
	if len(notifier.msgs) != 3 || !strings.Contains(notifier.msgs[2].subject, "Alpha: 0 submitted") {
		t.Fatalf("at 0 messages = %+v", notifier.msgs)
	}
	if !strings.Contains(notifier.msgs[2].body, "Threshold(s) reached: 0") {
		t.Errorf("threshold 0 notification body = %q", notifier.msgs[2].body)
	}
	runTick(0, time.Minute)
	if len(notifier.msgs) != 3 {
		t.Fatalf("unchanged zero should not resend: %+v", notifier.msgs)
	}
	runTick(4, time.Minute) // re-arm all thresholds
	runTick(2, time.Minute)
	if len(notifier.msgs) != 4 || !strings.Contains(notifier.msgs[3].body, "Threshold(s) reached: 2, 3") {
		t.Fatalf("re-cross at 2 messages = %+v", notifier.msgs)
	}
}

func TestMonitorModeChangeResetsNotificationDedupe(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	base := time.Date(2026, 12, 16, 11, 40, 0, 0, time.FixedZone("IST", 5*3600+1800))
	if err := saveState(statePath, State{
		CycleDate:       "2026-12-16",
		NotificationKey: "ordered_list|",
		Notified:        map[int]time.Time{3: base.Add(-time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}
	policy := monitorPolicy()
	policy.Mode = "predecessor"
	policy.OrderedProducts = []string{"Alpha", "MF-FI"}
	policy.TargetProduct = "MF-FI"
	policy.PredecessorProduct = "Alpha"
	notifier := &fakeNotifier{}
	m := &Monitor{
		Policy:   policy,
		Source:   &fakeSource{fn: func(call int, ctx context.Context) ([]byte, error) { return threeAway(), nil }},
		Notifier: notifier, Clock: &fakeClock{now: base}, StatePath: statePath, Once: true,
	}
	if err := m.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(notifier.msgs) != 1 {
		t.Fatalf("mode change should re-arm dedupe and notify; messages=%d", len(notifier.msgs))
	}
	st, err := loadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if st.NotificationKey != "predecessor|Alpha" {
		t.Errorf("NotificationKey = %q", st.NotificationKey)
	}
}

func TestMonitorWatchProductChangeResetsNotificationDedupe(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	base := time.Date(2026, 12, 16, 11, 40, 0, 0, time.FixedZone("IST", 5*3600+1800))
	if err := saveState(statePath, State{
		CycleDate:       "2026-12-16",
		NotificationKey: "predecessor|Alpha",
		Notified:        map[int]time.Time{3: base.Add(-time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}
	policy := monitorPolicy()
	policy.Mode = "predecessor"
	policy.OrderedProducts = []string{"Alpha", "Gamma", "MF-FI"}
	policy.TargetProduct = "MF-FI"
	policy.PredecessorProduct = "Gamma"
	notifier := &fakeNotifier{}
	m := &Monitor{
		Policy: policy,
		Source: &fakeSource{fn: func(call int, ctx context.Context) ([]byte, error) {
			return dashboardBytes(
				testProduct{Name: "Alpha", Submitted: 9, Total: 9},
				testProduct{Name: "Gamma", Submitted: 3, Total: 3},
				testProduct{Name: "MF-FI", Submitted: 0, Total: 0},
			), nil
		}},
		Notifier: notifier, Clock: &fakeClock{now: base}, StatePath: statePath, Once: true,
	}
	if err := m.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(notifier.msgs) != 1 {
		t.Fatalf("watch product change should re-arm dedupe and notify; messages=%d", len(notifier.msgs))
	}
	st, err := loadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if st.NotificationKey != "predecessor|Gamma" {
		t.Errorf("NotificationKey = %q, want predecessor|Gamma", st.NotificationKey)
	}
}

func TestMonitorLegacyStateModeMigration(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	base := time.Date(2026, 12, 16, 11, 40, 0, 0, time.FixedZone("IST", 5*3600+1800))
	// Old state without notification_key is treated as ordered_list: same key preserves dedupe.
	if err := saveState(statePath, State{
		CycleDate: "2026-12-16",
		Notified:  map[int]time.Time{3: base.Add(-time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}
	notifier := &fakeNotifier{}
	m := &Monitor{
		Policy:   monitorPolicy(),
		Source:   &fakeSource{fn: func(call int, ctx context.Context) ([]byte, error) { return threeAway(), nil }},
		Notifier: notifier, Clock: &fakeClock{now: base}, StatePath: statePath, Once: true,
	}
	if err := m.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(notifier.msgs) != 0 {
		t.Fatalf("legacy ordered_list state should preserve dedupe; messages=%+v", notifier.msgs)
	}
	// Switching that legacy state to predecessor resets dedupe and notifies.
	if err := saveState(statePath, State{
		CycleDate: "2026-12-16",
		Notified:  map[int]time.Time{3: base.Add(-time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}
	policy := monitorPolicy()
	policy.Mode = "predecessor"
	policy.OrderedProducts = []string{"Alpha", "Gamma", "MF-FI"}
	policy.TargetProduct = "MF-FI"
	policy.PredecessorProduct = "Gamma"
	m.Policy = policy
	if err := m.Run(context.Background()); err != nil {
		t.Fatalf("Run predecessor: %v", err)
	}
	if len(notifier.msgs) != 1 {
		t.Fatalf("legacy state migrating to predecessor should notify; messages=%d", len(notifier.msgs))
	}
}

func TestMonitorPredecessorModeNotification(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 12, 16, 11, 40, 0, 0, time.FixedZone("IST", 5*3600+1800))
	policy := monitorPolicy()
	policy.Mode = "predecessor"
	policy.OrderedProducts = []string{"Alpha", "MF-FI"}
	policy.TargetProduct = "MF-FI"
	policy.PredecessorProduct = "Alpha"
	notifier := &fakeNotifier{}
	m := &Monitor{
		Policy:   policy,
		Source:   &fakeSource{fn: func(call int, ctx context.Context) ([]byte, error) { return threeAway(), nil }},
		Notifier: notifier, Clock: &fakeClock{now: base}, StatePath: filepath.Join(dir, "state.json"), Once: true,
	}
	if err := m.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(notifier.msgs) != 1 {
		t.Fatalf("notifications = %d, want 1", len(notifier.msgs))
	}
	msg := notifier.msgs[0]
	if msg.subject != "[Alert] Alpha: 2 submitted away from MF-FI" {
		t.Errorf("subject = %q", msg.subject)
	}
	for _, want := range []string{"Watched product: Alpha", "Mode: predecessor", "Remaining: 2"} {
		if !strings.Contains(msg.body, want) {
			t.Errorf("body missing %q:\n%s", want, msg.body)
		}
	}
}

func TestMonitorCycleDateResetAndCorruptState(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	base := time.Date(2026, 12, 16, 9, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))
	oldTime := time.Date(2026, 12, 15, 9, 0, 0, 0, base.Location())
	prevRem := 3
	if err := saveState(statePath, State{
		CycleDate:     "2026-12-15",
		LastFetchedAt: oldTime,
		LastRemaining: &prevRem,
		Notified:      map[int]time.Time{3: oldTime},
	}); err != nil {
		t.Fatalf("saveState: %v", err)
	}
	notifier := &fakeNotifier{}
	m := &Monitor{
		Policy:   monitorPolicy(),
		Source:   &fakeSource{fn: func(call int, ctx context.Context) ([]byte, error) { return threeAway(), nil }},
		Notifier: notifier, Clock: &fakeClock{now: base}, StatePath: statePath, Once: true,
	}
	if err := m.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(notifier.msgs) != 1 {
		t.Fatalf("new cycle should re-arm notification; got %d", len(notifier.msgs))
	}
	st, err := loadState(statePath)
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	if st.CycleDate != "2026-12-16" || !st.Notified[3].Equal(base) {
		t.Errorf("state after cycle reset = %+v", st)
	}

	corrupt := filepath.Join(dir, "corrupt.json")
	if err := os.WriteFile(corrupt, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	m.StatePath = corrupt
	err = m.Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "parse state") {
		t.Errorf("corrupt state error = %v, want parse state error", err)
	}
	if notifier.calls != 1 {
		t.Errorf("notifier should not be called with corrupt state, calls=%d", notifier.calls)
	}
}

func TestMonitorBackoffRecoveryAndNoNotifiedMutationOnFailure(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	base := time.Date(2026, 12, 16, 12, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))
	earlier := base.Add(-time.Hour)
	prevRem := 2
	if err := saveState(statePath, State{
		CycleDate:     "2026-12-16",
		LastFetchedAt: earlier,
		LastRemaining: &prevRem,
		Notified:      map[int]time.Time{3: earlier},
	}); err != nil {
		t.Fatalf("saveState: %v", err)
	}

	// Single failure (Once) must preserve notified state and last fetch info.
	clk := &fakeClock{now: base}
	notifier := &fakeNotifier{}
	failing := &Monitor{
		Policy: monitorPolicy(),
		Source: &fakeSource{fn: func(call int, ctx context.Context) ([]byte, error) {
			return nil, errors.New("upstream 503")
		}},
		Notifier: notifier, Clock: clk, StatePath: statePath, Once: true,
	}
	if err := failing.Run(context.Background()); err == nil {
		t.Fatal("expected error for Once fetch failure")
	}
	if notifier.calls != 0 {
		t.Errorf("notifier calls on fetch failure = %d", notifier.calls)
	}
	st, err := loadState(statePath)
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	if !st.Notified[3].Equal(earlier) || !st.LastFetchedAt.Equal(earlier) || st.LastRemaining == nil || *st.LastRemaining != 2 {
		t.Errorf("fetch failure mutated state: %+v", st)
	}
	if st.ConsecutiveFailures != 1 {
		t.Errorf("ConsecutiveFailures = %d, want 1", st.ConsecutiveFailures)
	}

	// Loop: reset state, two failures then success; verify delays and recovery.
	if err := saveState(statePath, State{CycleDate: "2026-12-16", Notified: map[int]time.Time{}}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clk.now = base
	sleeper := &fakeSleeper{stopAfter: 3, cancel: cancel}
	dash := dashboardBytes(
		testProduct{Name: "Alpha", Approved: 1, Submitted: 3, Total: 4},
		testProduct{Name: "Gamma", Approved: 1, Submitted: 1, Total: 2},
		testProduct{Name: "MF-FI", Approved: 0, Submitted: 0, Total: 0},
	)
	src := &fakeSource{fn: func(call int, ctx context.Context) ([]byte, error) {
		switch call {
		case 0:
			return nil, errors.New("timeout")
		case 1:
			return []byte("html login page"), nil
		default:
			return dash, nil
		}
	}}
	loopNotifier := &fakeNotifier{}
	loopPolicy := monitorPolicy()
	loopPolicy.NotifyThresholds = []int{10}
	m := &Monitor{
		Policy: loopPolicy, Source: src, Notifier: loopNotifier, Clock: clk,
		Sleeper: sleeper, StatePath: statePath,
	}
	if err := m.Run(ctx); err != nil {
		t.Fatalf("loop Run: %v", err)
	}
	wantDelays := []time.Duration{time.Minute, 2 * time.Minute, 10 * time.Minute}
	if len(sleeper.delays) != len(wantDelays) {
		t.Fatalf("delays = %v, want %v", sleeper.delays, wantDelays)
	}
	for i := range wantDelays {
		if sleeper.delays[i] != wantDelays[i] {
			t.Errorf("delay[%d] = %s, want %s", i, sleeper.delays[i], wantDelays[i])
		}
	}
	if src.calls != 3 {
		t.Errorf("fetch calls = %d, want 3", src.calls)
	}
	if len(loopNotifier.msgs) != 1 || !strings.Contains(loopNotifier.msgs[0].subject, "4 submitted away") {
		t.Errorf("notifications = %+v", loopNotifier.msgs)
	}
	st, _ = loadState(statePath)
	if st.ConsecutiveFailures != 0 || st.LastRemaining == nil || *st.LastRemaining != 4 {
		t.Errorf("state after recovery = %+v", st)
	}
	if !st.Notified[10].Equal(base) {
		t.Errorf("Notified[10] after recovery = %v, want %v", st.Notified[10], base)
	}
}

func TestMonitorNotifierFailure(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	base := time.Date(2026, 12, 16, 12, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))

	// Once: notifier failure returns error and does not mark threshold notified.
	notifier := &fakeNotifier{errs: []error{errors.New("gateway down")}}
	m := &Monitor{
		Policy:   monitorPolicy(),
		Source:   &fakeSource{fn: func(call int, ctx context.Context) ([]byte, error) { return threeAway(), nil }},
		Notifier: notifier, Clock: &fakeClock{now: base}, StatePath: statePath, Once: true,
	}
	if err := m.Run(context.Background()); err == nil || !strings.Contains(err.Error(), "gateway down") {
		t.Fatalf("Run error = %v, want gateway down", err)
	}
	st, err := loadState(statePath)
	if err != nil {
		t.Fatalf("loadState: %v", err)
	}
	if _, ok := st.Notified[3]; ok {
		t.Errorf("threshold must not be marked notified after notifier failure: %v", st.Notified)
	}
	if st.ConsecutiveFailures != 1 {
		t.Errorf("ConsecutiveFailures = %d, want 1", st.ConsecutiveFailures)
	}

	// Loop: first notify fails, backoff; second succeeds, then normal interval sleep stops loop.
	if err := saveState(statePath, State{CycleDate: "2026-12-16", Notified: map[int]time.Time{}}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sleeper := &fakeSleeper{stopAfter: 2, cancel: cancel}
	loopNotifier := &fakeNotifier{errs: []error{errors.New("temporary mail error")}}
	clk := &fakeClock{now: base}
	src := &fakeSource{fn: func(call int, ctx context.Context) ([]byte, error) {
		return dashboardBytes(
			testProduct{Name: "Alpha", Approved: 0, Submitted: 2, Total: 2},
			testProduct{Name: "Gamma", Approved: 0, Submitted: 1, Total: 1},
			testProduct{Name: "MF-FI", Approved: 0, Submitted: 0, Total: 2},
		), nil
	}}
	m = &Monitor{
		Policy: monitorPolicy(), Source: src, Notifier: loopNotifier, Clock: clk,
		Sleeper: sleeper, StatePath: statePath,
	}
	if err := m.Run(ctx); err != nil {
		t.Fatalf("loop Run: %v", err)
	}
	if src.calls != 2 || loopNotifier.calls != 2 || len(loopNotifier.msgs) != 1 {
		t.Errorf("calls src=%d notifier=%d msgs=%d", src.calls, loopNotifier.calls, len(loopNotifier.msgs))
	}
	wantDelays := []time.Duration{time.Minute, 2 * time.Minute}
	if len(sleeper.delays) != 2 || sleeper.delays[0] != wantDelays[0] || sleeper.delays[1] != wantDelays[1] {
		t.Errorf("delays = %v, want %v", sleeper.delays, wantDelays)
	}
	st, _ = loadState(statePath)
	if !st.Notified[3].Equal(base) || st.ConsecutiveFailures != 0 {
		t.Errorf("state after notifier recovery = %+v", st)
	}
}

func TestBackoffDelayAndMonitorValidation(t *testing.T) {
	p := Policy{MinInterval: time.Minute, ErrorBackoffInitial: time.Minute, ErrorBackoffMax: 15 * time.Minute}
	want := []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 15 * time.Minute, 15 * time.Minute}
	for i, w := range want {
		if got := backoffDelay(i+1, p); got != w {
			t.Errorf("backoffDelay(%d) = %s, want %s", i+1, got, w)
		}
	}
	p2 := Policy{MinInterval: time.Minute, ErrorBackoffInitial: 10 * time.Second, ErrorBackoffMax: 20 * time.Second}
	if got := backoffDelay(1, p2); got != time.Minute {
		t.Errorf("backoff below min interval = %s, want 1m", got)
	}
	if got := backoffDelay(5, p2); got != time.Minute {
		t.Errorf("capped backoff below min interval = %s, want 1m", got)
	}

	m := &Monitor{
		Policy: Policy{MinInterval: 0},
		Source: &fakeSource{fn: func(call int, ctx context.Context) ([]byte, error) { return nil, nil }},
		Clock:  &fakeClock{now: time.Now()},
	}
	if err := m.Run(context.Background()); err == nil {
		t.Error("expected validation error for non-positive min interval")
	}
	m = &Monitor{Policy: monitorPolicy()}
	if err := m.Run(context.Background()); err == nil {
		t.Error("expected validation error for nil source")
	}
}
