package worklog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseLedgerAndReadMissing(t *testing.T) {
	done, problems, err := ParseLedger(strings.NewReader("# old\n2026-12-14 MRW-1 1h DEV review\nbad\n2026-12-15 MRW-2 30m TEST\n"))
	if err != nil {
		t.Fatalf("ParseLedger: %v", err)
	}
	if len(done) != 2 || len(problems) != 1 || problems[0].Line != 3 {
		t.Fatalf("done=%+v problems=%+v", done, problems)
	}
	if done[0].Issue != "MRW-1" || done[0].Rest != "DEV review" || done[1].Rest != "TEST" {
		t.Errorf("ledger = %+v", done)
	}
	missing := filepath.Join(t.TempDir(), "logged.txt")
	empty, problems, err := ReadLedgerFile(missing)
	if err != nil || len(empty) != 0 || len(problems) != 0 {
		t.Fatalf("ReadLedgerFile missing = %+v %+v %v", empty, problems, err)
	}
	if _, _, err := ParseLedger(nil); err == nil {
		t.Fatal("expected nil reader error")
	}
}

func TestAppendAndMatchLedger(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logged.txt")
	e, err := ParseLine("2026-12-14 MRW-1 1h DEV review")
	if err != nil {
		t.Fatal(err)
	}
	if err := AppendLedger(path, e); err != nil {
		t.Fatalf("AppendLedger: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("ledger mode = %o, want 600", info.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "2026-12-14 MRW-1 1h DEV review\r\n" {
		t.Errorf("ledger content = %q", data)
	}
	done, problems, err := ReadLedgerFile(path)
	if err != nil || len(problems) != 0 || len(done) != 1 {
		t.Fatalf("ReadLedgerFile = %+v %+v %v", done, problems, err)
	}
	if !IsLogged(e, done) {
		t.Error("IsLogged same entry = false")
	}
	equiv, err := ParseLine("2026-12-14 mrw-1 60m dev review")
	if err != nil {
		t.Fatal(err)
	}
	if !IsLogged(equiv, done) {
		t.Error("IsLogged equivalent duration/issue = false")
	}
	different, err := ParseLine("2026-12-14 MRW-1 1h TEST review")
	if err != nil {
		t.Fatal(err)
	}
	if IsLogged(different, done) {
		t.Error("IsLogged different type = true")
	}
	if used := UsedMinutes("2026-12-14", done); used != 60 {
		t.Errorf("UsedMinutes = %d, want 60", used)
	}
	if used := UsedMinutes("2026-12-15", done); used != 0 {
		t.Errorf("UsedMinutes other date = %d", used)
	}
}

func TestAppendLedgerCreatesNestedDirectory(t *testing.T) {
	e, _ := ParseLine("2026-12-14 MRW-1 1h DEV review")
	path := filepath.Join(t.TempDir(), "state", "logged.txt")
	if err := AppendLedger(path, e); err != nil {
		t.Fatalf("AppendLedger nested: %v", err)
	}
	info, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Errorf("ledger directory mode = %o, want 700", info.Mode().Perm())
	}
}

func TestAppendLedgerErrors(t *testing.T) {
	e, _ := ParseLine("2026-12-14 MRW-1 1h DEV review")
	if err := AppendLedger("", e); err == nil {
		t.Fatal("expected empty path error")
	}
	dir := t.TempDir()
	if err := AppendLedger(dir, e); err == nil {
		t.Fatal("expected write error for directory path")
	}
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := AppendLedger(filepath.Join(blocker, "logged.txt"), e); err == nil {
		t.Fatal("expected ledger directory creation error")
	}
}

func TestIsLoggedEdgeCases(t *testing.T) {
	e, _ := ParseLine("2026-12-14 MRW-1 1h DEV review")
	if IsLogged(e, nil) {
		t.Error("empty ledger matched")
	}
	done := []LoggedLine{
		{Date: "2026-12-14", Issue: "MRW-1", Time: "garbage", Rest: "DEV review"},
	}
	if IsLogged(e, done) {
		t.Error("unparseable ledger duration unexpectedly matched")
	}
	done = []LoggedLine{{Date: "2026-12-14", Issue: "MRW-1", Time: "1h", Rest: "DEV review"}}
	if !IsLogged(e, done) {
		t.Error("exact ledger line did not match")
	}
}
