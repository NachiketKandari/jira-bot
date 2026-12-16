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
	if cfg.Jira.Auth.TokenTTLDays != 30 {
		t.Fatalf("ttl = %d", cfg.Jira.Auth.TokenTTLDays)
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
			name: "bad ttl",
			body: "jira:\n  auth:\n    token_ttl_days: 31\n",
			want: "token_ttl_days",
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

func TestDurationAndTTL(t *testing.T) {
	p := writeTempConfig(t, "jira:\n  timeout: 45s\n  auth:\n    token_ttl_days: 90\n")
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Jira.Timeout.Duration() != 45*time.Second {
		t.Fatalf("timeout = %s", cfg.Jira.Timeout)
	}
	if cfg.Jira.Auth.TokenTTLDays != 90 {
		t.Fatalf("ttl = %d", cfg.Jira.Auth.TokenTTLDays)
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
