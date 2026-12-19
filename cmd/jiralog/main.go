// Command jiralog logs one pasted worklog item to Jira Timetracker.
//
// Paste a single item as an argument or on standard input:
//
//	jiralog "2026-12-14 MRW-123 1h30m DEV Code review"
//	echo "2026-12-14 MRW-123 1h30m DEV Code review" | jiralog
//
// Pass -dry-run to print the payloads without calling Jira.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"jira-automation/internal/auth"
	"jira-automation/internal/config"
	"jira-automation/internal/jira"
	"jira-automation/internal/timetracker"
	"jira-automation/internal/tokenstore"
	"jira-automation/internal/worklog"
)

const maxStdinBytes = 64 << 10

func main() {
	if len(os.Args) > 1 {
		switch strings.ToLower(strings.TrimSpace(os.Args[1])) {
		case "savetoken":
			store, err := tokenstore.Default()
			if err == nil {
				err = saveToken(store, os.Stdin, os.Stdout)
			}
			exitOnError(err)
			return
		case "forget":
			store, err := tokenstore.Default()
			if err == nil {
				err = forgetToken(store, os.Stdout)
			}
			exitOnError(err)
			return
		case "check":
			store, err := tokenstore.Default()
			if err == nil {
				err = checkToken(store, os.Stdout)
			}
			exitOnError(err)
			return
		}
	}

	cfgPath := flag.String("config", "config.yaml", "path to config.yaml")
	ledger := flag.String("ledger", "state/worklog-logged.txt", "path to the logged worklog ledger")
	email := flag.String("email", "", "email for Basic token auth fallback (empty sends Bearer)")
	dryRun := flag.Bool("dry-run", false, "print payloads without calling Jira or updating the ledger")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "Usage: jiralog [flags] \"DATE ISSUE TIME TYPE COMMENT\"")
		fmt.Fprintln(flag.CommandLine.Output(), "   or: paste one worklog item on standard input")
		fmt.Fprintln(flag.CommandLine.Output(), "Token helpers: jiralog savetoken | forget | check")
		flag.PrintDefaults()
	}
	flag.Parse()

	item, err := readItem(flag.Args(), os.Stdin)
	exitOnError(err)
	exitOnError(run(context.Background(), *cfgPath, *ledger, *email, *dryRun, item, os.Stdout))
}

func exitOnError(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func readItem(args []string, r io.Reader) (string, error) {
	if len(args) > 0 {
		return strings.Join(args, " "), nil
	}
	if r == nil {
		return "", errors.New("paste a worklog item or pass it as an argument")
	}
	br := bufio.NewReader(io.LimitReader(r, maxStdinBytes+1))
	for {
		line, err := br.ReadString('\n')
		if len(line) > maxStdinBytes {
			return "", fmt.Errorf("worklog item exceeds %d bytes", maxStdinBytes)
		}
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimRight(line, "\r\n"), "\xef\xbb\xbf"))
		if line != "" && !strings.HasPrefix(line, "#") {
			return line, nil
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return "", errors.New("paste a worklog item")
			}
			return "", fmt.Errorf("read worklog item: %w", err)
		}
	}
}

func run(ctx context.Context, cfgPath, ledgerOverride, email string, dryRun bool, item string, out io.Writer) error {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return err
	}
	ledgerPath := resolvePath(cfgPath, ledgerOverride)
	opts := timetracker.Options{
		Location:   loc,
		LedgerPath: ledgerPath,
	}

	if dryRun {
		result, err := timetracker.PlanItem(item, opts)
		if err != nil {
			return err
		}
		if result.AlreadyLogged {
			fmt.Fprintf(out, "Already logged: %s %s %s %s\n", result.Entry.Date, result.Entry.Issue, result.Entry.Time, result.Entry.Abbr)
			return nil
		}
		fmt.Fprintf(out, "Would log %s %s %s %s", result.Entry.Date, result.Entry.Issue, result.Entry.Time, result.Entry.Abbr)
		if result.Entry.Comment != "" {
			fmt.Fprintf(out, " %s", result.Entry.Comment)
		}
		fmt.Fprintf(out, " (%s)\n", joinTimes(result))
		for _, payload := range result.Payloads {
			data, err := timetracker.EncodePayload(payload)
			if err != nil {
				return err
			}
			fmt.Fprintln(out, string(data))
		}
		return nil
	}

	store, storeErr := tokenstore.Default()
	if storeErr != nil {
		if strings.TrimSpace(cfg.Jira.Auth.Cookie) == "" {
			return storeErr
		}
		store = nil
	}
	provider, err := resolveAuth(cfg.Jira.Auth, email, store)
	if err != nil {
		return err
	}
	client := jira.New(jira.Options{
		BaseURL:          cfg.Jira.BaseURL,
		UserID:           cfg.Jira.UserID,
		Timeout:          cfg.Jira.Timeout.Duration(),
		UserAgent:        cfg.Jira.UserAgent,
		MaxResponseBytes: cfg.Jira.MaxResponseBytes,
		Headers:          cfg.Jira.Headers,
		Auth:             provider,
		Now:              time.Now,
	})
	result, err := timetracker.New(client).LogItem(ctx, item, opts)
	if err != nil {
		return err
	}
	if result.AlreadyLogged {
		fmt.Fprintf(out, "Already logged: %s %s %s %s\n", result.Entry.Date, result.Entry.Issue, result.Entry.Time, result.Entry.Abbr)
		return nil
	}
	fmt.Fprintf(out, "Logged %s %s %s %s", result.Entry.Date, result.Entry.Issue, result.Entry.Time, result.Entry.Abbr)
	if result.Entry.Comment != "" {
		fmt.Fprintf(out, " %s", result.Entry.Comment)
	}
	fmt.Fprintf(out, " (%s)\n", joinTimes(result))
	return nil
}

// resolveAuth prefers the configured cookie, then a saved token as an
// Authorization fallback. With neither available, the empty cookie provider
// returns ErrNotConfigured before any request is sent.
func resolveAuth(cfg config.Auth, email string, store *tokenstore.Store) (auth.Applier, error) {
	if strings.TrimSpace(cfg.Cookie) != "" {
		return auth.New(cfg)
	}
	if store != nil {
		token, err := store.Load()
		if err == nil {
			return auth.NewToken(email, token)
		}
		if !errors.Is(err, tokenstore.ErrNotFound) {
			return nil, fmt.Errorf("read saved token: %w", err)
		}
	}
	return auth.New(cfg)
}

func readTokenLine(r io.Reader) (string, error) {
	if r == nil {
		return "", errors.New("paste a token on standard input")
	}
	br := bufio.NewReader(io.LimitReader(r, maxStdinBytes+1))
	line, err := br.ReadString('\n')
	if len(line) > maxStdinBytes {
		return "", fmt.Errorf("token exceeds %d bytes", maxStdinBytes)
	}
	token := strings.TrimSpace(strings.TrimPrefix(strings.TrimRight(line, "\r\n"), "\xef\xbb\xbf"))
	if token == "" {
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("read token: %w", err)
		}
		return "", errors.New("paste a token on standard input")
	}
	return token, nil
}

func saveToken(store *tokenstore.Store, r io.Reader, out io.Writer) error {
	token, err := readTokenLine(r)
	if err != nil {
		return err
	}
	if err := store.Save(token); err != nil {
		return err
	}
	fmt.Fprintln(out, "Token saved for this user account.")
	return nil
}

func forgetToken(store *tokenstore.Store, out io.Writer) error {
	if err := store.Delete(); err != nil {
		return err
	}
	fmt.Fprintln(out, "Saved token deleted.")
	return nil
}

func checkToken(store *tokenstore.Store, out io.Writer) error {
	if _, err := store.Load(); errors.Is(err, tokenstore.ErrNotFound) {
		fmt.Fprintln(out, "No token is saved.")
		return nil
	} else if err != nil {
		return err
	}
	fmt.Fprintln(out, "A token is saved and can be read.")
	return nil
}

func resolvePath(cfgPath, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	base, err := filepath.Abs(filepath.Dir(cfgPath))
	if err != nil {
		return path
	}
	return filepath.Join(base, path)
}

func joinTimes(result timetracker.Result) string {
	return worklog.FormatTimes(result.Spans)
}
