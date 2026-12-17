package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadShippedConfig(t *testing.T) {
	cfg, err := Load("../../config.yaml")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.CCB.TargetProduct == "" {
		t.Fatal("target product is empty")
	}
	foundTarget := false
	for _, product := range cfg.CCB.OrderedProducts {
		if NormalizeProduct(product) == NormalizeProduct(cfg.CCB.TargetProduct) {
			foundTarget = true
			break
		}
	}
	if !foundTarget {
		t.Fatalf("target %q is not in ordered_products %v", cfg.CCB.TargetProduct, cfg.CCB.OrderedProducts)
	}
	if cfg.UAT.ReportTitle == "" {
		t.Fatal("report title is empty")
	}
	if cfg.CCB.SubjectPrefix == "" {
		t.Fatal("ccb.subject_prefix is empty")
	}
	if cfg.Mail.Payload != (MailPayload{}) {
		t.Fatalf("shipped config should not contain captured mail payload values: %+v", cfg.Mail.Payload)
	}
	if cfg.CCB.FilterID != "filter-15046" || cfg.CCB.YStatType != "customfield_11423" {
		t.Fatalf("ccb filter config = %q / %q", cfg.CCB.FilterID, cfg.CCB.YStatType)
	}
	if cfg.UAT.Fields.PlannedUAT != "customfield_10415" || cfg.UAT.Fields.AmendedUAT != "customfield_10416" ||
		cfg.UAT.Fields.InfoSecStatus != "customfield_10435" {
		t.Fatalf("uat field ids = %+v", cfg.UAT.Fields)
	}
	if !filepath.IsAbs(cfg.UAT.OutputPath) {
		t.Fatalf("output path not resolved: %q", cfg.UAT.OutputPath)
	}
	if got := cfg.SortedPollRules()[0].MaxRemaining; got != 0 {
		t.Fatalf("first sorted rule max_remaining = %d", got)
	}
}

func writeTempConfig(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadValidation(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "removed auth token fields rejected",
			body: "jira:\n  auth:\n    token: abc\n",
			want: "token",
		},
		{
			name: "placeholder filter id",
			body: "ccb:\n  filter_id: filter-0\n",
			want: "filter_id",
		},
		{
			name: "placeholder y stat",
			body: "ccb:\n  y_stat_type: customfield_0\n",
			want: "y_stat_type",
		},
		{
			name: "malformed y stat",
			body: "ccb:\n  y_stat_type: customfield_abc\n",
			want: "y_stat_type",
		},
		{
			name: "malformed uat field id",
			body: "uat:\n  fields:\n    planned_uat: customfield_planned\n",
			want: "planned_uat",
		},
		{
			name: "quick filter without only my issues",
			body: "uat:\n  scope:\n    quick_filters:\n      only_my_issues: \"95\"\n",
			want: "only_my_issues",
		},
		{
			name: "display name without account id",
			body: "uat:\n  scope:\n    user:\n      display_name: Test User\n",
			want: "display_name",
		},
		{
			name: "empty scope list entry",
			body: "uat:\n  scope:\n    delivery_team: [\" \"]\n",
			want: "delivery_team",
		},
		{
			name: "duplicate normalized alias",
			body: "uat:\n  scope:\n    delivery_team_aliases:\n      MF: MF Legacy\n      mf: Other Team\n",
			want: "duplicate",
		},
		{
			name: "only my issues without identifier",
			body: "uat:\n  scope:\n    user:\n      only_my_issues: true\n",
			want: "only_my_issues",
		},
		{
			name: "delivery team filter without field",
			body: "uat:\n  fields:\n    delivery_team: \"\"\n  scope:\n    delivery_team: [\"MF New\"]\n",
			want: "delivery_team",
		},
		{
			name: "target missing",
			body: "ccb:\n  ordered_products: [Alpha, Gamma]\n  target_product: MF-FI\n",
			want: "target_product",
		},
		{
			name: "duplicate product",
			body: "ccb:\n  ordered_products: [Alpha, alpha, MF-FI]\n  target_product: MF-FI\n",
			want: "duplicate",
		},
		{
			name: "unknown key",
			body: "jira:\n  typo_key: true\n",
			want: "typo_key",
		},
		{
			name: "bad duration",
			body: "jira:\n  timeout: soon\n",
			want: "invalid duration",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(writeTempConfig(t, tc.body))
			if err == nil {
				t.Fatal("expected error")
			}
			if !contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err, tc.want)
			}
		})
	}
}

func TestDurationAndCookie(t *testing.T) {
	p := writeTempConfig(t, "jira:\n  timeout: 45s\n  auth:\n    cookie: \"JSESSIONID=abc\"\n")
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Jira.Timeout.Duration() != 45*time.Second {
		t.Fatalf("timeout = %s", cfg.Jira.Timeout)
	}
	if cfg.Jira.Auth.Cookie != "JSESSIONID=abc" {
		t.Fatalf("cookie = %q", cfg.Jira.Auth.Cookie)
	}
}

func TestLoadNormalizesWhitespace(t *testing.T) {
	body := `uat:
  selected_project_key: " MRW "
  fields:
    planned_uat: " customfield_10415 "
  scope:
    project_key: " MRW "
    issue_types: [" Story "]
`
	cfg, err := Load(writeTempConfig(t, body))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.UAT.SelectedProjectKey != "MRW" || cfg.UAT.Fields.PlannedUAT != "customfield_10415" ||
		cfg.UAT.Scope.ProjectKey != "MRW" || len(cfg.UAT.Scope.IssueTypes) != 1 || cfg.UAT.Scope.IssueTypes[0] != "Story" {
		t.Fatalf("not normalized: %+v", cfg.UAT)
	}
}

func TestLoadUATScope(t *testing.T) {
	body := `uat:
  scope:
    user:
      account_id: "12345"
      display_name: "Test User"
      only_my_issues: true
    quick_filters:
      only_my_issues: "95"
    project_key: "MRW"
    issue_types: ["Story"]
    delivery_team: ["MF New", "MF Legacy"]
    delivery_team_aliases:
      "MF": "MF Legacy"
    business_feature: ["MF"]
    request_category: ["Technical Improvements"]
`
	p := writeTempConfig(t, body)
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	s := cfg.UAT.Scope
	if s.User.AccountID != "12345" || s.User.DisplayName != "Test User" || !s.User.OnlyMyIssues ||
		s.QuickFilters.OnlyMyIssues != "95" || s.ProjectKey != "MRW" ||
		len(s.IssueTypes) != 1 || s.IssueTypes[0] != "Story" ||
		len(s.DeliveryTeams) != 2 || s.DeliveryTeamAliases["MF"] != "MF Legacy" ||
		len(s.BusinessFeatures) != 1 || len(s.RequestCategories) != 1 {
		t.Fatalf("scope = %+v", s)
	}
}

func TestLoadMailPayload(t *testing.T) {
	body := `mail:
  payload:
    docType: "TESTDOC"
    jsonPayload:
      sequenceNumber: "seq-test"
      matchAccount: "acct-test"
      toEmailAddress: "ops@example.test"
      statementDate: "2026-01-02"
      fileName: "file-test"
      customerName: "Test Customer"
      schemeName: "TEST"
      oneTimePassword: "otp-test"
`
	cfg, err := Load(writeTempConfig(t, body))
	if err != nil {
		t.Fatal(err)
	}
	got := cfg.Mail.Payload
	if got.DocType != "TESTDOC" || got.JSONPayload.SequenceNumber != "seq-test" ||
		got.JSONPayload.MatchAccount != "acct-test" || got.JSONPayload.ToEmailAddress != "ops@example.test" ||
		got.JSONPayload.StatementDate != "2026-01-02" || got.JSONPayload.FileName != "file-test" ||
		got.JSONPayload.CustomerName != "Test Customer" || got.JSONPayload.SchemeName != "TEST" ||
		got.JSONPayload.OneTimePassword != "otp-test" {
		t.Fatalf("payload = %+v", got)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
