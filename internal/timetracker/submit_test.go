package timetracker

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"jira-automation/internal/worklog"
)

func TestPlanItem(t *testing.T) {
	ledger := filepath.Join(t.TempDir(), "logged.txt")
	opts := Options{Location: fixedZone(), LedgerPath: ledger}
	result, err := PlanItem("2026-12-14 MRW-1 5h DEV work", opts)
	if err != nil {
		t.Fatalf("PlanItem: %v", err)
	}
	if result.Entry.Issue != "MRW-1" || len(result.Spans) != 2 || result.Sent != 0 || result.AlreadyLogged {
		t.Fatalf("result = %+v", result)
	}
	if len(result.Payloads) != 2 {
		t.Fatalf("payloads = %d, want 2", len(result.Payloads))
	}
	if result.Payloads[0].WorklogValues.StartTime != "9:00 AM" || result.Payloads[0].WorklogValues.EndTime != "1:30 PM" {
		t.Errorf("first payload times = %+v", result.Payloads[0].WorklogValues)
	}
	if result.Payloads[1].WorklogValues.StartTime != "2:30 PM" || result.Payloads[1].WorklogValues.EndTime != "3:00 PM" {
		t.Errorf("second payload times = %+v", result.Payloads[1].WorklogValues)
	}

	if err := worklog.AppendLedger(ledger, result.Entry); err != nil {
		t.Fatal(err)
	}
	again, err := PlanItem("2026-12-14 MRW-1 5h DEV work", opts)
	if err != nil {
		t.Fatalf("PlanItem already logged: %v", err)
	}
	if !again.AlreadyLogged || len(again.Spans) != 0 {
		t.Errorf("already logged result = %+v", again)
	}

	if _, err := PlanItem("bad", opts); err == nil {
		t.Error("bad line accepted")
	}
	if _, err := PlanItem("2026-12-14 MRW-1 1h DEV x", Options{}); err == nil {
		t.Error("missing location accepted")
	}
	noLedger, err := PlanItem("2026-12-14 MRW-1 1h DEV x", Options{Location: fixedZone()})
	if err != nil || len(noLedger.Payloads) != 1 {
		t.Fatalf("PlanItem without ledger = %+v, %v", noLedger, err)
	}
}

func TestPlanItemRejectsMalformedLedger(t *testing.T) {
	ledger := filepath.Join(t.TempDir(), "logged.txt")
	if err := os.WriteFile(ledger, []byte("not a valid line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := PlanItem("2026-12-14 MRW-1 1h DEV x", Options{Location: fixedZone(), LedgerPath: ledger})
	if err == nil || !strings.Contains(err.Error(), "malformed") {
		t.Fatalf("error = %v, want malformed ledger", err)
	}
	dirLedger := t.TempDir()
	_, err = PlanItem("2026-12-14 MRW-1 1h DEV x", Options{Location: fixedZone(), LedgerPath: dirLedger})
	if err == nil || !strings.Contains(err.Error(), "read ledger") {
		t.Fatalf("error = %v, want read ledger", err)
	}
}

func TestLogItemSavesSpansAndLedger(t *testing.T) {
	ledger := filepath.Join(t.TempDir(), "logged.txt")
	d := &fakeDoer{fn: func(req *http.Request) (*http.Response, error) {
		resp, _ := respond(req, http.StatusOK, "application/json", `{}`)
		return resp, nil
	}}
	client := newTestClient(t, d)
	opts := Options{Location: fixedZone(), LedgerPath: ledger}
	result, err := client.LogItem(context.Background(), "2026-12-14 MRW-1 5h DEV work", opts)
	if err != nil {
		t.Fatalf("LogItem: %v", err)
	}
	if result.Sent != 2 || len(result.Spans) != 2 || len(d.calls) != 2 {
		t.Fatalf("result=%+v calls=%d", result, len(d.calls))
	}
	data, err := os.ReadFile(ledger)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "2026-12-14 MRW-1 5h DEV work\r\n" {
		t.Errorf("ledger = %q", data)
	}
	before := len(d.calls)
	again, err := client.LogItem(context.Background(), "2026-12-14 MRW-1 5h DEV work", opts)
	if err != nil {
		t.Fatalf("LogItem again: %v", err)
	}
	if !again.AlreadyLogged || again.Sent != 0 || len(d.calls) != before {
		t.Errorf("second call = %+v, calls now %d", again, len(d.calls))
	}
}

func TestLogItemRequiresLedgerAndReportsPartialFailure(t *testing.T) {
	t.Run("missing ledger", func(t *testing.T) {
		d := &fakeDoer{}
		client := newTestClient(t, d)
		if _, err := client.LogItem(context.Background(), "2026-12-14 MRW-1 1h DEV work", Options{Location: fixedZone()}); err == nil {
			t.Fatal("missing ledger accepted")
		}
		if len(d.calls) != 0 {
			t.Fatal("request sent without ledger path")
		}
	})

	t.Run("nil client", func(t *testing.T) {
		var c *Client
		if _, err := c.LogItem(context.Background(), "2026-12-14 MRW-1 1h DEV work", Options{Location: fixedZone(), LedgerPath: "x"}); err == nil {
			t.Fatal("nil client succeeded")
		}
	})

	t.Run("second span fails", func(t *testing.T) {
		ledger := filepath.Join(t.TempDir(), "logged.txt")
		calls := 0
		d := &fakeDoer{fn: func(req *http.Request) (*http.Response, error) {
			calls++
			if calls == 2 {
				resp, _ := respond(req, http.StatusInternalServerError, "application/json", `{"error":"boom"}`)
				return resp, nil
			}
			resp, _ := respond(req, http.StatusOK, "application/json", `{}`)
			return resp, nil
		}}
		client := newTestClient(t, d)
		result, err := client.LogItem(context.Background(), "2026-12-14 MRW-1 5h DEV work", Options{Location: fixedZone(), LedgerPath: ledger})
		if err == nil || !strings.Contains(err.Error(), "9:00 AM-1:30 PM") || !strings.Contains(err.Error(), "update the ledger manually") {
			t.Fatalf("error = %v", err)
		}
		if result.Sent != 1 || len(d.calls) != 2 {
			t.Fatalf("result=%+v calls=%d", result, len(d.calls))
		}
		if _, statErr := os.Stat(ledger); !os.IsNotExist(statErr) {
			t.Fatalf("ledger should not exist after partial failure: %v", statErr)
		}
	})

	t.Run("creates nested ledger directory", func(t *testing.T) {
		d := &fakeDoer{fn: func(req *http.Request) (*http.Response, error) {
			resp, _ := respond(req, http.StatusOK, "application/json", `{}`)
			return resp, nil
		}}
		client := newTestClient(t, d)
		ledgerPath := filepath.Join(t.TempDir(), "state", "logged.txt")
		result, err := client.LogItem(context.Background(), "2026-12-14 MRW-1 1h DEV work", Options{Location: fixedZone(), LedgerPath: ledgerPath})
		if err != nil {
			t.Fatalf("LogItem nested ledger: %v", err)
		}
		if result.Sent != 1 {
			t.Errorf("Sent = %d, want 1", result.Sent)
		}
		if _, err := os.Stat(ledgerPath); err != nil {
			t.Fatalf("ledger not created: %v", err)
		}
	})
}
