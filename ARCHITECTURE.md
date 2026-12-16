# Jira Automation — Architecture & Design

**Status:** Draft for implementation
**Scope:** New Go application under `testing-jira/` with two CLI entrypoints:

1. `ccb-monitor` — long-running CCB approval notification monitor.
2. `uat-dashboard` — one-shot daily UAT dashboard generator.

**Source material:** `sanitized capture sample` (recorded Jira/gateway traffic, 16 Dec 2026). URLs, filter IDs and custom-field IDs below come from that capture; none were validated with live requests.

---

## 1. Goals, constraints and non-goals

### Goals

- Go implementation using the standard library plus `gopkg.in/yaml.v3` for configuration. No web framework, no HTML parser dependency, no Jira SDK.
- All configuration comes from a single `config.yaml` (secrets included, placeholders in the committed example).
- Small, focused packages under `internal/...`; thin `main` wrappers under `cmd/...`.
- Offline-testable: every network, clock and filesystem side effect that matters to logic sits behind an interface that tests replace with a fake.
- CCB monitor: poll the CCB gadget endpoint, evaluate products against an ordered product list and a target, notify by mail when close to target, adapt the polling interval and back off on errors.
- UAT dashboard: query the MRW board once, resolve statuses from the board response, fetch UAT date fields in batched requests (never per-issue), list `InfoSec` and `UAT Sign-Off` issues from the same board response, and write one self-contained HTML file.

### Hard constraints

- **No live network calls during development or testing.** Concrete HTTP clients exist, but commands only construct them when running live, and every test uses injected fakes. Fixtures are sanitized copies of JSON bodies, never captured cookies, API keys or tokens.
- **No secrets in the repository.** `testing-jira/` is already gitignored; never copy `config.yaml` or its secrets into fixtures, logs or test output.
- **Auth is configurable:** Jira cookie, bearer token, refresh token, and token TTL of 30 or 90 days (`token_ttl_days`).
- **Idiomatic Go:** small packages, explicit dependencies, `context.Context` on all I/O, immutable data passed between packages, errors wrapped with context, `log/slog` for logs.
- **No destructive Jira actions.** Both tools are read-only against Jira (plus the configured mail gateway POST).

### Non-goals (v1)

- No browser login automation, captcha solving or scraping of dashboard HTML pages.
- No per-issue Jira calls for the dashboard.
- No persistence database; only small JSON state files and the HTML output.
- No automatic mutation of Jira issues, comments or worklogs.

---

## 2. Package layout and responsibilities

Module path: `jira-automation` (`testing-jira/go.mod`, Go 1.26.4 per the module file, sole dependency `gopkg.in/yaml.v3`).

```text
testing-jira/
  go.mod
  go.sum
  ARCHITECTURE.md
  config.yaml.example        # documented placeholder config (safe to commit)
  config.yaml                # real local config with secrets (never committed)
  cmd/
    ccb-monitor/main.go      # flag parsing, wiring, signal handling
    uat-dashboard/main.go    # flag parsing, wiring, one-shot run
  internal/
    config/                  # YAML schema, defaults, validation, Duration type
    clock/                   # Clock + Sleeper interfaces and real implementations
    auth/                    # auth state, TTL check, refresh, file token store
    jira/                    # HTTP client, request builders, header injection
    ccb/                     # gadget JSON parser, domain model, evaluator, monitor loop, state store
    uat/                     # board + fields parsing, status/date logic, issue classification
    report/                  # HTML template and atomic file writer
    mail/                    # payload template, gateway HTTP client, retry policy
    atomicfile/              # temp-file + fsync + rename helper (shared by state/report)
    testutil/                # fakes: clock, sleeper, doer, sources, mailer, state store
  internal/testdata/         # sanitized fixtures derived from captured sample (no secrets)
  state/                     # runtime: ccb-monitor.json, auth-token.json (created 0700)
  out/                       # runtime: uat-dashboard.html
```

### Package responsibilities and dependency direction

| Package | Responsibility | Depends on |
|---|---|---|
| `internal/config` | Decode strict YAML, apply defaults, validate all settings, resolve relative paths against the config file directory. Holds no HTTP or file I/O beyond reading the YAML file. | `gopkg.in/yaml.v3`, stdlib |
| `internal/clock` | `Clock` (`Now`) and `Sleeper` (`Sleep(ctx, d)`) abstractions; real implementation uses `time.Now` and `time.Timer`. | stdlib |
| `internal/auth` | `State` record (token, refresh token, issued/expiry timestamps, TTL), `Provider.Apply(ctx, req)` header/cookie injection, `Store` file persistence, `Refresher`, expiry/skew checks, redaction helpers. | `clock`, `atomicfile`, stdlib |
| `internal/jira` | Base URL joining, query building, JSON/form request construction, `Client` implementing CCB and UAT fetch methods over an injected `Doer`. Adds standard Jira headers and delegates auth header injection to `auth.Provider`. Response size cap. | `auth`, `config`, stdlib |
| `internal/ccb` | Pure parsing of the gadget JSON into `Dashboard`/rows, ordered-product evaluation (`Evaluate`), notification fingerprinting, monitor loop state machine, polling interval selection, backoff, JSON state store. Defines consumer-side `DashboardSource`, `Notifier`, `StateStore`, `Sleeper` interfaces. | `clock`, `atomicfile`, stdlib (not `jira` or `mail`) |
| `internal/uat` | Pure parsing of greenhopper `data.json`, status resolution via `entityData.statuses`, classification (`In Development`, `InfoSec`, `UAT Sign-Off`), batched field map parsing, effective UAT date precedence, weekend roll-forward, lookahead window, `ReportData` construction. Defines `BoardSource`, `FieldSource`. | `clock`, stdlib |
| `internal/report` | `html/template` rendering of `uat.ReportData` into one self-contained HTML document (inline CSS, no external assets) and atomic write. | `uat` (or its own view struct), `atomicfile`, stdlib |
| `internal/mail` | `Message` model, Go-template rendering of the configured payload, JSON validity preflight, gateway POST with `x-api-key`, bounded retries on retryable failures. Defines `Doer` and `Sender`. | `clock`, `config`, stdlib |
| `internal/atomicfile` | Write bytes to a temp file in the destination directory, sync, chmod, rename. Used for state and HTML so readers never see half-written files. | stdlib |
| `internal/testutil` | Test doubles and fixture loaders. Never imported by production packages. | interfaces from consumer packages |
| `cmd/ccb-monitor` | Loads config, builds concrete clients (unless `--input`), runs `ccb.Monitor.Run`, handles SIGINT/SIGTERM, maps errors to exit codes. | `config`, `auth`, `jira`, `ccb`, `mail`, `clock` |
| `cmd/uat-dashboard` | Loads config, builds concrete clients (unless `--input-board`), runs `uat.Build`, renders via `report`, prints summary. | `config`, `auth`, `jira`, `uat`, `report`, `clock` |

**Dependency rule:** service packages (`ccb`, `uat`, `report`, `mail`) never import each other's concrete implementations except `report` rendering a view type. Interfaces are declared by the consuming package and are one or two methods wide, so tests need only tiny fakes.

### Domain data flow

```text
ccb-monitor:
  config.Load -> auth.Provider + jira.Client -> ccb.Monitor
      each tick: DashboardSource.FetchDashboard -> ccb.ParseDashboard
                 -> ccb.Evaluate(dashboard, policy)
                 -> if notify: Notifier.Notify -> mail.Client.Send
                 -> StateStore.Save (atomic)
                 -> Sleeper.Sleep(interval selected for next tick)

uat-dashboard:
  config.Load -> jira.Client
      -> BoardSource.FetchBoard (1 GET)
      -> uat.ParseBoard -> classify issues from entityData.statuses
      -> FieldSource.FetchFields (0 or ceil(keys/page_size) batched POSTs, never per issue)
      -> uat.BuildReport(data, now, config)
      -> report.Render (html/template) -> atomicfile.Write(output_html)
```

---

## 3. Configuration (`config.yaml`)

### 3.1 Loading rules

- `config.Load(path)` reads one YAML file using `yaml.Decoder.KnownFields(true)` so typos fail fast.
- Defaults are applied to an initialized struct before decoding; omitted keys keep their defaults. Explicit zero values are validated (for example `threshold: 0` is valid, `threshold: -1` is not).
- Durations are strings parsed by a custom `config.Duration` type with `time.ParseDuration` (for example `"5m"`, `"30s"`). Plain integers are rejected for duration fields.
- Relative paths (`state/...`, `out/...`) are resolved relative to the directory containing `config.yaml`; absolute paths are kept. This makes cron/launchd runs independent of the working directory.
- Secrets stay in `config.yaml` only (cookie, token, refresh token, mail API key). The example file uses obvious placeholders and `https://*.invalid` for endpoints.
- Unknown Jira/API status names in later stages are errors with actionable messages, not silent skips.
- `config.Validate` checks: non-empty `jira.base_url` is a valid absolute http(s) URL with no trailing slash requirement; `token_ttl_days` is exactly 30 or 90; at least one of cookie/token/refresh-token configured for live mode; `ccb.ordered_products` non-empty without duplicates and contains `ccb.target_product`; `ccb.threshold >= 0`; all durations positive (except `renotify_after` may be `0s`); poll interval >= 1s to avoid hammering; `uat` rapidViewId > 0, issueLimit > 0, page_size between 1 and 100, output path has a parent or is creatable; mail endpoint is valid when live sending is enabled.

### 3.2 Schema, defaults and meaning

#### Top-level

| Key | Type | Default | Meaning |
|---|---|---|---|
| `timezone` | string (IANA) | `"Asia/Kolkata"` | Timezone used for "today", lookahead windows, day boundaries and log timestamps. |
| `jira.base_url` | string | `"https://tracker.example.test"` | Jira origin; all paths below are resolved against it. |
| `jira.timeout` | duration | `"20s"` | Per-request timeout for Jira calls. |
| `jira.user_agent` | string | `"jira-automation/1.0"` | User-Agent header. |
| `jira.max_response_bytes` | int | `10485760` (10 MiB) | Hard cap on response body size; prevents unbounded reads. |
| `jira.headers` | map[string]string | `{}` | Optional extra headers (for example `X-Atlassian-Token`). Never put secrets here; use `jira.auth`. |

#### `jira.auth`

| Key | Type | Default | Meaning |
|---|---|---|---|
| `cookie` | string | `""` | Full browser Cookie header value (`JSESSIONID=...; Altejira=...; atlassian.xsrf.token=...`). Sent verbatim as `Cookie`. |
| `token` | string | `""` | Optional bearer token seeded from config. Sent as `Authorization: Bearer <token>` when present and valid. |
| `refresh_token` | string | `""` | Optional refresh token used by the configured refresh endpoint. |
| `token_ttl_days` | int | `30` | Lifetime of token/session material. Allowed values: `30` or `90`. |
| `token_store_path` | string | `"state/auth-token.json"` | Where the auth state (token metadata, expiry, refresh token) is persisted, mode 0600. |
| `refresh_url` | string | `""` | Absolute or Jira-relative endpoint for refreshing a token; empty means no automatic refresh. |
| `expiry_skew` | duration | `"10m"` | Refresh/warn when fewer than this many minutes remain before expiry. |
| `cookie_mode` | string | `"auto"` | `auto`, `cookie`, or `token`. `auto` uses cookie if configured, else token. |

#### `ccb`

| Key | Type | Default | Meaning |
|---|---|---|---|
| `ccb.dashboard_endpoint` | string path | `"/rest/gadget/1.0/twodimensionalfilterstats/generate"` | CCB gadget stats endpoint. |
| `ccb.filter_id` | string | `"filter-1"` | Jira filter id (`Example_Dashboard` in the capture). |
| `ccb.x_stat_type` | string | `"statuses"` | Gadget `xstattype`. |
| `ccb.y_stat_type` | string | `"customfield_90000"` | Gadget `ystattype` (Product). |
| `ccb.sort_direction` | string | `"desc"` | Gadget `sortDirection`. |
| `ccb.sort_by` | string | `"total"` | Gadget `sortBy`. |
| `ccb.number_to_show` | int | `50` | Gadget `numberToShow` (max product rows). |
| `ccb.cache_buster` | bool | `true` | Append `_=<unix millis>` like the browser capture; disable for deterministic URL tests. |
| `ccb.ordered_products` | []string | Observed capture order: `Alpha`, `Product B`, `Beta`, `Gamma`, `Delta`, `Product F`, `Product G`, `Product H`, `MF-FI`, `Product J`, `Product K`, `Product L`, `Product M` | Ordered product list, index 0 highest. Only products listed here participate in distance evaluation. |
| `ccb.target_product` | string | `"Alpha"` | Product in the ordered list used as the target anchor. |
| `ccb.threshold` | int | `1` | Maximum allowed positional distance (in list indices) from an active product to `target_product` to trigger a notification. `0` means only the target product itself triggers. |
| `ccb.counted_statuses` | []string | `[]` | Status names whose counts count as "pending". Empty means use the row's totals cell (all status columns) for pending count. |
| `ccb.poll_interval` | duration | `"5m"` | Normal polling interval when not alerting. |
| `ccb.near_poll_interval` | duration | `"30s"` | Faster interval while alerting (active product within threshold). Must be <= `poll_interval`. |
| `ccb.error_backoff_initial` | duration | `"30s"` | First wait after a fetch/parse/mail error. |
| `ccb.error_backoff_max` | duration | `"10m"` | Cap for exponential error backoff (doubles per consecutive error, optional ±20% jitter). |
| `ccb.renotify_after` | duration | `"4h"` | Re-send the same alert after this long; `0s` means only send when the alert fingerprint changes (or transitions from no-alert to alert). |
| `ccb.state_file` | string path | `"state/ccb-monitor.json"` | Last poll, last notification, fingerprint and error counter persistence. |
| `ccb.request_page_limit` | int | `50` | Accepted value mirroring `number_to_show`; used to validate payload truncation warning if rows > limit. |

#### `mail`

| Key | Type | Default | Meaning |
|---|---|---|---|
| `mail.endpoint` | string URL | `""` (placeholder `"https://mail-gateway.example.invalid/send"` in example) | Gateway POST endpoint. Required only when a command actually sends mail; `--dry-run` works without it. |
| `mail.api_key` | string | `""` (placeholder in example) | Value sent in the `x-api-key` header. Never logged. |
| `mail.timeout` | duration | `"15s"` | Mail POST timeout. |
| `mail.max_retries` | int | `2` | Retries after the first attempt for network errors, 429 and 5xx. 4xx (except 429) is never retried. |
| `mail.retry_backoff` | duration | `"2s"` | Base exponential backoff between mail retries. |
| `mail.doc_type` | string | `"NOTIFY"` | Default `docType` exposed to the payload template as `.DocType`. |
| `mail.to` | []string | `[]` | Recipient address(es); joined with `,` into `.To`. |
| `mail.from` | string | `""` | Sender identity exposed as `.From` and in `customerName`. |
| `mail.customer_name` | string | `"Jira Automation"` | Value used for gateway fields such as `customerName`. |
| `mail.scheme_name` | string | `"CCB"` | Value used for gateway fields such as `schemeName`. |
| `mail.match_account` | string | `""` | Gateway `matchAccount` placeholder value. |
| `mail.subject_prefix` | string | `"[Jira Automation]"` | Prepended to notification subjects. |
| `mail.payload_template` | YAML object/string template | See example below | Go `text/template` rendered values producing the JSON body. Structure mirrors the captured gateway call (`docType` + `jsonPayload`), with placeholders for recipients, subject, body and date. |

Default payload template shape (values are template strings; output must be valid JSON and is preflighted before POST):

```yaml
payload_template:
  docType: "{{ .DocType }}"
  jsonPayload:
    sequenceNumber: "{{ .SequenceNumber }}"
    matchAccount: "{{ .MatchAccount }}"
    toEmailAddress: "{{ .To }}"
    statementDate: "{{ .Date }}"
    fileName: "{{ .FileName }}"
    customerName: "{{ .CustomerName }}"
    schemeName: "{{ .SchemeName }}"
    subject: "{{ .Subject }}"
    body: "{{ .Body }}"
```

#### `uat`

| Key | Type | Default | Meaning |
|---|---|---|---|
| `uat.board_endpoint` | string path | `"/rest/greenhopper/1.0/xboard/plan/backlog/data.json"` | Greenhopper board data endpoint. |
| `uat.rapid_view_id` | int | `88` | Board `rapidViewId`. |
| `uat.active_quick_filters` | string | `"95"` | `activeQuickFilters` query value; empty omits the parameter. |
| `uat.selected_project_key` | string | `"MRW"` | `selectedProjectKey`. |
| `uat.issue_limit` | int | `100` | `issueLimit` query value. |
| `uat.statuses.in_development` | string | `"In Development"` | Status name for the In Development set (id 10202 in capture). |
| `uat.statuses.infosec` | string | `"InfoSec"` | Status name for the InfoSec list (id 10209). |
| `uat.statuses.uat_signoff` | string | `"UAT Sign-Off"` | Status name for the UAT Sign-Off list (id 10212). |
| `uat.fields.planned_uat` | string | `"customfield_90415"` | Planned UAT Date custom field. |
| `uat.fields.amended_uat` | string | `"customfield_90416"` | Amended UAT Date custom field. |
| `uat.fields.actual_uat` | string | `"customfield_90420"` | Actual UAT Date custom field. |
| `uat.fields.infosec_status` | string | `"customfield_90435"` | InfoSec Status custom field (optional display column). |
| `uat.fields.endpoint` | string path | `"/rest/api/2/search"` | Batched issue-field endpoint (`jql` + `fields` query, never per-issue). |
| `uat.fields.page_size` | int | `100` | Max keys per batched field request (also `maxResults`); chunk keys into batches of this size. |
| `uat.fields.use_board_extra_fields` | bool | `true` | If board issues already carry `extraFields` with the configured field ids, use them and skip the batched call for those issues. |
| `uat.output_html` | string path | `"out/uat-dashboard.html"` | Dashboard output path; temp file is written in the same directory then renamed. |
| `uat.lookahead_days` | int | `3` | Calendar days ahead included in the "Upcoming UAT" section (0..N). |
| `uat.weekend_lookahead_days` | int | `2` | Weekend lookahead (0 disables): Sat/Sun UAT dates roll forward up to this many days (to Monday); also extends the upcoming window across an upcoming weekend so Monday items appear on Friday. |
| `uat.include_all_mrw_dates` | bool | `true` | Fetch UAT dates for every classified issue (In Development, InfoSec, UAT Sign-Off). If false, fetch only In Development. |
| `uat.jira_browse_path` | string | `"/browse/"` | Prefix combined with `jira.base_url` for issue links in HTML. |

### 3.3 Full documented example (`config.yaml.example`)

```yaml
# Jira Automation configuration. Copy to config.yaml (gitignored) and replace
# every REPLACE_ME / example.invalid placeholder. All paths are relative to
# this file's directory unless absolute.

timezone: "Asia/Kolkata"

jira:
  base_url: "https://tracker.example.test"
  timeout: "20s"
  user_agent: "jira-automation/1.0"
  max_response_bytes: 10485760
  headers: {}
  auth:
    cookie: "JSESSIONID=REPLACE_ME; Altejira=REPLACE_ME; atlassian.xsrf.token=REPLACE_ME"
    token: ""
    refresh_token: ""
    token_ttl_days: 30            # allowed: 30 or 90
    token_store_path: "state/auth-token.json"
    refresh_url: ""
    expiry_skew: "10m"
    cookie_mode: "auto"           # auto | cookie | token

ccb:
  dashboard_endpoint: "/rest/gadget/1.0/twodimensionalfilterstats/generate"
  filter_id: "filter-1"
  x_stat_type: "statuses"
  y_stat_type: "customfield_90000"
  sort_direction: "desc"
  sort_by: "total"
  number_to_show: 50
  cache_buster: true
  ordered_products:
    - "Alpha"
    - "Product B"
    - "Beta"
    - "Gamma"
    - "Delta"
    - "Product F"
    - "Product G"
    - "Product H"
    - "MF-FI"
    - "Product J"
    - "Product K"
    - "Product L"
    - "Product M"
  target_product: "Alpha"
  threshold: 1
  counted_statuses: []            # empty = use totals cell
  poll_interval: "5m"
  near_poll_interval: "30s"
  error_backoff_initial: "30s"
  error_backoff_max: "10m"
  renotify_after: "4h"
  state_file: "state/ccb-monitor.json"
  request_page_limit: 50

mail:
  endpoint: "https://mail-gateway.example.invalid/send"
  api_key: "REPLACE_ME"
  timeout: "15s"
  max_retries: 2
  retry_backoff: "2s"
  doc_type: "NOTIFY"
  to:
    - "ops-team@example.invalid"
  from: "jira-automation@example.invalid"
  customer_name: "Jira Automation"
  scheme_name: "CCB"
  match_account: ""
  subject_prefix: "[Jira Automation]"
  payload_template:
    docType: "{{ .DocType }}"
    jsonPayload:
      sequenceNumber: "{{ .SequenceNumber }}"
      matchAccount: "{{ .MatchAccount }}"
      toEmailAddress: "{{ .To }}"
      statementDate: "{{ .Date }}"
      fileName: "{{ .FileName }}"
      customerName: "{{ .CustomerName }}"
      schemeName: "{{ .SchemeName }}"
      subject: "{{ .Subject }}"
      body: "{{ .Body }}"

uat:
  board_endpoint: "/rest/greenhopper/1.0/xboard/plan/backlog/data.json"
  rapid_view_id: 88
  active_quick_filters: "95"
  selected_project_key: "MRW"
  issue_limit: 100
  statuses:
    in_development: "In Development"
    infosec: "InfoSec"
    uat_signoff: "UAT Sign-Off"
  fields:
    planned_uat: "customfield_90415"
    amended_uat: "customfield_90416"
    actual_uat: "customfield_90420"
    infosec_status: "customfield_90435"
    endpoint: "/rest/api/2/search"
    page_size: 100
    use_board_extra_fields: true
  output_html: "out/uat-dashboard.html"
  lookahead_days: 3
  weekend_lookahead_days: 2
  include_all_mrw_dates: true
  jira_browse_path: "/browse/"
```

---

## 4. Interfaces (no real network required in tests)

All interfaces live in the package that consumes them, except shared primitives.

### 4.1 Time and sleep

```go
// internal/clock
type Clock interface {
    Now() time.Time
}

type Sleeper interface {
    // Sleep blocks until d elapses or ctx is cancelled. Returns ctx.Err() on cancel.
    Sleep(ctx context.Context, d time.Duration) error
}
```

Production: `clock.Real{}` using `time.Now` and a `time.Timer`; tests: `testutil.FakeClock` (settable `Now`, `Advance`) and `testutil.FakeSleeper` (records every requested duration, advances the fake clock, optionally stops after N calls or on ctx cancel). This makes interval/backoff tests instant and deterministic.

### 4.2 HTTP transport boundary

```go
// internal/jira and internal/mail each declare the same structural interface
type Doer interface {
    Do(req *http.Request) (*http.Response, error)
}
```

Production passes `http.Client{Timeout: cfg.Timeout}` (which implements `Do`); tests pass `testutil.RecordingDoer`, which maps `(method, path)` to canned responses, records every request (URL, query, headers, body) and fails the test if an unexpected request is attempted. No test constructs a real TCP connection. A guard fake can be set as `http.DefaultTransport` in `TestMain` to fail on any accidental network use.

### 4.3 Auth

```go
// internal/auth
type Provider interface {
    // Apply injects Cookie/Authorization headers and returns an error if the
    // configured auth material is expired and cannot be refreshed.
    Apply(ctx context.Context, req *http.Request) error
    // Status reports expiry metadata for logging (never secret values).
    Status(ctx context.Context) (Status, error)
}

type Store interface {
    Load(ctx context.Context) (State, error)   // returns ErrNotFound when absent
    Save(ctx context.Context, s State) error   // atomic, 0600
}

type Refresher interface {
    // Refresh exchanges a refresh token for new auth material.
    Refresh(ctx context.Context, refreshToken string) (State, error)
}
```

### 4.4 CCB

```go
// internal/ccb
type DashboardSource interface {
    FetchDashboard(ctx context.Context) ([]byte, error)
}

type StateStore interface {
    Load(ctx context.Context) (State, error) // zero State when missing
    Save(ctx context.Context, s State) error
}

type Notifier interface {
    Notify(ctx context.Context, n Notification) error
}

type Monitor struct {
    Source   DashboardSource
    Evaluator *Policy          // ordered products, target, threshold, counted statuses
    Notifier Notifier
    State    StateStore
    Clock    clock.Clock
    Sleeper  clock.Sleeper
    Policy   PollPolicy        // intervals, backoff, renotify
    Logger   *slog.Logger
}
func (m *Monitor) Run(ctx context.Context) error
func (m *Monitor) Tick(ctx context.Context) error // one fetch/evaluate/notify/state cycle
```

`cmd/ccb-monitor` adapts `mail.Client` to `ccb.Notifier` (or a small adapter type in `cmd`): it formats the `Notification` into a `mail.Message`. Tests use `testutil.FakeNotifier` to assert whether/why mail would be sent, and `testutil.FakeDashboardSource` with fixture bytes or errors.

### 4.5 UAT

```go
// internal/uat
type BoardSource interface {
    FetchBoard(ctx context.Context) ([]byte, error)
}

type FieldSource interface {
    // FetchFields returns field values keyed by issue key for the requested
    // keys in one request (implementations may chunk by configured page size).
    FetchFields(ctx context.Context, keys []string, fields []string) (map[string]map[string]any, error)
}

func ParseBoard(data []byte) (Board, error)
func Classify(board Board) (Classification, error)
func BuildReport(in Input, now time.Time, cfg Config) (ReportData, error)
```

Tests use `testutil.FakeBoardSource` (returns a redacted board fixture) and `testutil.FakeFieldSource` (returns a canned field map and records requested key batches), plus `testutil.FakeClock` for date/logic tests.

### 4.6 Report and mail

```go
// internal/report
type Renderer interface {
    Render(w io.Writer, data uat.ReportData) error
}
type Writer interface {
    WriteAtomic(path string, data []byte) error
}

// internal/mail
type Sender interface {
    Send(ctx context.Context, msg Message) error
}
type Renderer interface {
    RenderPayload(msg Message) ([]byte, error)
}
```

`report.HTMLRenderer` uses `html/template` with a compile-once template. `mail.Client` takes a `Doer`, `Renderer`, `clock.Sleeper` (for retry backoff) and config (endpoint, API key, retries). Tests inject `RecordingDoer` and assert headers, JSON validity, retry counts and error mapping.

---

## 5. Auth: header/cookie injection and TTL

### 5.1 Request decoration

`jira.Client.newRequest(ctx, method, path, query, body)` always creates the request from `jira.base_url` using `url.JoinPath`/`url.Values` (no string concatenation) and then calls, in order:

1. **Standard headers** — `Accept: application/json`, `User-Agent: <jira.user_agent>`, `X-Requested-With: XMLHttpRequest` (matches captured browser calls), `Origin: <base_url>`, `Referer: <base_url>/`.
2. **CSRF/Ui headers** — `X-Atlassian-Token: no-check` on non-GET requests and any `jira.headers` from config. The CCB gadget and board calls are GET; `issueNav`/search field calls are POST and include this header.
3. **Auth injection (`auth.Provider.Apply`)**:
   - In cookie mode: set `Cookie` to the configured cookie string verbatim (`req.Header.Set("Cookie", cookie)`). Cookies are treated as opaque; the monitor never parses or reorders them, so `atlassian.xsrf.token`, `JSESSIONID` and `Altejira` are preserved exactly.
   - In token mode: set `Authorization: Bearer <access_token>`. If both cookie and token are configured, both headers are attached; cookie mode is the documented default for this Jira 7-style instance.
   - If the effective credential is expired (see 5.2), `Apply` refreshes first; if refresh is unavailable or fails, it returns `auth.ErrExpired` with a non-secret remediation message (for example "update jira.auth.cookie in config.yaml"), and the command exits non-zero rather than retrying forever.
4. `Content-Type: application/json` (or `application/x-www-form-urlencoded` for the issueTable fallback) when a body is present.

Mail requests use a separate client: headers `x-api-key: <mail.api_key>` and `Content-Type: application/json`. The Jira Cookie/Authorization headers are never sent to the mail gateway, and `mail.api_key` is never sent to Jira. A `redactHeader` helper masks `Cookie`, `Authorization` and `x-api-key` values in any error/log output.

### 5.2 Auth state and TTL storage

`State` is persisted as JSON at `jira.auth.token_store_path` (default `state/auth-token.json`, directory 0700, file 0600, written with `atomicfile`):

```json
{
  "version": 1,
  "access_token": "opaque-token-or-empty",
  "refresh_token": "opaque-refresh-token-or-empty",
  "issued_at": "2026-12-16T10:00:00+05:30",
  "expires_at": "2027-01-15T10:00:00+05:30",
  "ttl_days": 30,
  "last_refresh_at": "",
  "credential_fingerprint": "sha256:...",
  "last_warning_at": ""
}
```

- `expires_at = issued_at + token_ttl_days * 24h` (30 or 90 days, validated from config). `ttl_days` is stored with the state so a config change is detectable.
- **Cookie-only mode:** the cookie itself is not copied into the state file (avoid duplicating secrets). The store keeps `credential_fingerprint = sha256(cookie)` and `issued_at` when that cookie value was first seen. If the fingerprint changes (operator pasted a fresh cookie), `issued_at` resets to now. This provides TTL warnings even though browser cookies cannot be programmatically refreshed.
- **Token mode:** `Apply` loads state; if no state exists it bootstraps from config token/refresh token with `issued_at = now`. Before each request it checks `now.Add(expiry_skew) >= expires_at`:
  - not expired: inject current token;
  - expired and refresh token + `refresh_url` present: call `Refresher.Refresh` at most once per request, save rotated state atomically, inject the new token;
  - expired and no refresher: return `ErrExpired`.
  - If state `ttl_days` differs from configured `token_ttl_days`, recompute/rebase `expires_at` from `issued_at` and save.
- **Warnings:** when remaining lifetime is below 20% of TTL or `expiry_skew` threshold, `Status()` reports it once per day (`last_warning_at`) and commands log a warning telling the operator to refresh the cookie/token. No secret is ever logged.
- **Concurrency:** the token store serializes Save with a package-level mutex per path; state files are replaced atomically so a crash never leaves truncated JSON.
- `refresh_url` is resolved against `jira.base_url` if relative. The default refresher posts `{"refresh_token": "..."}` and accepts either `{"token":"...","refresh_token":"...","expires_in":...}` or a flat cookie/expiry response; response parsing is isolated in `auth.HTTPRefresher` and tested with fake Doers. If the site's refresh semantics differ, only this type changes.

### 5.3 Auth errors and observability

- 401/403 from Jira is mapped to `jira.ErrUnauthorized`; the monitor stops with a clear message and exit code 1 (operator action required). Non-auth transient errors (timeouts, 5xx) follow normal error backoff.
- Logs include method, path, status, duration and remaining token TTL days — never header values or response bodies containing sensitive data.

---

## 6. CCB monitor design

### 6.1 Fetching

`jira.Client.FetchDashboard` issues a GET to `ccb.dashboard_endpoint` with query parameters built from config: `filterId`, `xstattype`, `ystattype`, `sortDirection`, `sortBy`, `numberToShow`, and (if `cache_buster`) `_=<clock.Now().UnixMilli()>`. Capture reference:

```text
GET /rest/gadget/1.0/twodimensionalfilterstats/generate
  ?filterId=filter-1&xstattype=statuses&ystattype=customfield_90000
  &sortDirection=desc&sortBy=total&numberToShow=50&_=1797431779162
```

Response body is limited to `jira.max_response_bytes`, status must be 2xx, and `Content-Type` may include `;charset=UTF-8`. The client returns raw bytes; parsing lives in `ccb.ParseDashboard` so fixtures can be round-tripped without HTTP.

### 6.2 Parsing (pure, tolerant, strict where it matters)

Captured response shape (abridged):

```json
{
  "filter": {"filterTitle": "Example_Dashboard"},
  "xHeading": "Status", "yHeading": "Product",
  "firstRow": {"cells": [{"markup": "..."}, ...]},
  "rows": [
    {"cells": [
      {"markup": "    Alpha\n"},
      {"markup": "<a href='...status+%3D+Approved'>2</a>"},
      {"markup": "<a href='...status+%3D+Submitted'>4</a>"},
      {"markup": "<a href='...'>6</a>", "classes": ["totals"]}
    ]}
  ]
}
```

Parsing rules:

- Decode only `rows[].cells[].markup/classes`; ignore `firstRow` (a legend/header artifact in the capture).
- Cell 0 is the product name: HTML-unescape, strip tags, decode `&nbsp;`, trim and collapse internal whitespace (`"    Alpha\n"` → `"Alpha"`, `"Product B"` stays intact).
- Every row's cells after the first are status count cells unless `classes` contains `"totals"`; exactly one totals cell is expected per row (last cell). If missing, total is computed as the sum of status counts and a warning is recorded.
- Count text: strip tags and unescape (`<a ...>2</a>` → `2`), trim, `strconv.Atoi`; non-numeric/empty → 0 with warning. Negative counts are parse errors.
- Status name for a count cell: decode the anchor `href`, parse the embedded `jql` query parameter, and extract the token after the last `status = ` (URL-encoded `status+%3D+Approved` → `Approved`). If absent, label `status_<columnIndex>` but keep the count.
- Product rows not present in `ordered_products` are preserved in the dashboard with `Listed=false`, logged once as warnings, and ignored by distance evaluation. Duplicate product rows: last occurrence wins with a warning (deterministic).
- Empty `rows`, malformed JSON, or missing headings produce either an empty `Dashboard` (for empty rows) or a wrapped parse error (`fmt.Errorf("ccb: decode gadget: %w", err)`); the monitor treats parse errors as transient and backs off.
- If `len(rows) >= number_to_show`, attach a truncation warning in logs/state (gadget may have more products than shown).

### 6.3 Domain model

```go
type Row struct {
    Product string
    Counts  map[string]int // e.g. {"Approved": 2, "Submitted": 4}
    Total   int
    Listed  bool
    ListPos int // index in ordered_products, -1 if unlisted
}

type Dashboard struct {
    FilterTitle string
    GeneratedAt time.Time
    Rows        []Row // in payload order
    Warnings    []string
}
```

`ccb.Policy` holds validated ordered list, target index, threshold and optional counted statuses:
- `pending(row)` = sum of `row.Counts[s]` for configured `counted_statuses` when non-empty, else `row.Total` (fallback sum of counts). `pending > 0` marks a product active.
- `distance(row) = abs(row.ListPos - targetIndex)`.
- `Evaluate(d, policy)` builds `Evaluation`:
  - `Active []Row` sorted by `ListPos`;
  - `Candidates` = active rows with `distance <= threshold`;
  - `Alerting = len(Candidates) > 0`;
  - `Trigger` = candidate with smallest distance, ties broken by smaller `ListPos` (higher in the ordered list); nil when not alerting;
  - `Fingerprint` = stable string over trigger product and all active product products/counts/totals (for example `Alpha:Approved=2,Submitted=4,total=6;Gamma:...`), independent of map iteration order.
- Semantics note: "close to target product in an ordered product list" is implemented as positional distance in the configured list. With `target_product: Alpha` at index 0 and `threshold: 1`, any pending item in Alpha or Product B triggers. The constant and config default make the rule easy to change; see Open Questions.

### 6.4 Notification and dedupe

- `State` (JSON at `ccb.state_file`): `last_poll_at`, `last_error`, `consecutive_errors`, `last_alert {product, distance, pending, counts, fingerprint}`, `last_notified_at`, `last_notified_fingerprint`, `truncated`.
- Send mail when `Alerting` is true **and** one of: no prior notified fingerprint; fingerprint changed; `renotify_after > 0` and `now - last_notified_at >= renotify_after`. On success of `Notifier.Notify`, set `last_notified_at=now`, `last_notified_fingerprint=fingerprint` and save state. If notification fails, do not update those fields so the next tick retries; state still records `last_poll_at` and error backoff.
- When `Alerting` becomes false, clear `last_alert` but keep `last_notified_fingerprint/at` so a flapping count within the same fingerprint does not instantly spam; a new alert after resolution sends normally (transition alert).
- Notification content:
  - Subject: `<mail.subject_prefix> <trigger.Product> is <distance> step(s) from <target>` (distance 0 reads "at target"); or `[no alert]` is never mailed.
  - Body: plain-text + simple HTML table of trigger row counts, all active rows with list positions and totals, target/threshold, generated timestamp from injected clock, and filter title. No secrets or config values beyond product/status names.
  - `SequenceNumber` = `fmt.Sprintf("%d", now.UnixMilli())`, `Date` = `now.In(loc).Format("2006-01-02")`, `FileName` = sanitized `ccb-monitor-<yyyy-mm-dd>-<seq>`; server-side template values only, no user input, and no shell use.
- `--dry-run` runs fetch/parse/evaluate and logs the notification/decision, but never calls Notifier and never mutates state.

### 6.5 Polling loop, dynamic intervals, backoff

```text
loop:
  if ctx.Err() != nil: return nil
  eval, err := tick(ctx)          // fetch + parse + evaluate + maybe notify + save state
  if err != nil:
      if isFatal(err) (auth/config): return err
      consecutiveErrors++
      wait = min(max, initial * 2^(consecutiveErrors-1)) with ±20% jitter
  else:
      consecutiveErrors = 0
      if eval.Alerting: wait = near_poll_interval
      else: wait = poll_interval
  if Sleeper.Sleep(ctx, wait) != nil: return nil (clean shutdown)
```

- Interval selection is based on the latest successful evaluation. After a failed tick, backoff overrides; after recovery the normal/near interval resumes.
- `--once` calls `Tick` exactly once and returns its error (no sleep).
- Shutdown: `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)` in `main`; `Sleeper.Sleep` and HTTP requests use ctx so shutdown is prompt; state is saved after each tick.
- Logging via `slog` text handler to stderr: tick start/end, active count, trigger product/distance, chosen next interval, state write failures, mail result. Never log raw cookie/API key.

---

## 7. UAT dashboard design

### 7.1 Board request and parsing

`jira.Client.FetchBoard` issues one GET:

```text
GET /rest/greenhopper/1.0/xboard/plan/backlog/data.json
  ?rapidViewId=88&activeQuickFilters=95&selectedProjectKey=MRW&issueLimit=100&_=1797431877866
```

Body decoding uses a minimal struct:

```go
type Board struct {
    Issues []BoardIssue `json:"issues"`
    EntityData struct {
        Statuses map[string]struct {
            StatusName string `json:"statusName"`
            Status struct{ ID, Name string } `json:"status"`
        } `json:"statuses"`
    } `json:"entityData"`
}
type BoardIssue struct {
    ID, Key, Summary string
    StatusID string `json:"statusId"`
    Epic     string `json:"epic"`
    AssigneeName string `json:"assigneeName"`
    ExtraFields []ExtraField `json:"extraFields"`
}
type ExtraField struct {
    ID string `json:"id"`; Label string `json:"label"`; HTML string `json:"html"`; Text string `json:"text"`
}
```

`ParseBoard` validates `issues` is present (missing → error; empty array is valid and yields an empty dashboard). `Classify(board, cfg)` resolves each issue's status name from `entityData.statuses[statusId]` (`statusName`, falling back to `status.name`; unknown id → `"Unknown (<id>)"` with warning) and partitions:

- `InDevelopment`: status name equals `uat.statuses.in_development` ("In Development", id 10202).
- `InfoSec`: status name equals `uat.statuses.infosec` ("InfoSec", id 10209).
- `UATSignOff`: status name equals `uat.statuses.uat_signoff` ("UAT Sign-Off", id 10212).

Matching by configured name (not hardcoded id) keeps it resilient to id changes; ids are documented from the capture. Each issue appears in at most one main list; all three lists are built from the **single board response**, so InfoSec and UAT Sign-Off listing requires zero additional requests. Ordering: soonest effective UAT date first, then issue key; issues without a date sort last. Only issues with project prefix matching `selected_project_key` are considered if the board ever returns others (warning logged).

### 7.2 Batched UAT date fields — no per-issue calls

The board response's `extraFields` only contains a few configured fields (delivery team, request category, status in the capture) and not UAT date fields. To get per-issue UAT dates without per-issue calls:

1. Determine `keys` = classified issues (all three sets when `include_all_mrw_dates` is true; otherwise `InDevelopment` only), deduplicated preserving order.
2. If `use_board_extra_fields` and an issue's `extraFields` already contains a configured field id with a non-empty value, use that value and exclude the issue from the batch lookup when all needed fields are present.
3. For remaining keys, call `FieldSource.FetchFields(ctx, keys, fields)` once per chunk of `page_size` (default 100, ≤ Jira's typical maxResults). Concrete implementation: `POST /rest/api/2/search?jql=project = "MRW" ORDER BY key ASC` with body `{"jql":"project = \"MRW\" AND key in (\"MRW-1\",...)","fields":["customfield_90415",...],"maxResults":100}` (or GET `?jql=...&fields=...&maxResults=...`); response `issues[].key` + `issues[].fields`. This is **O(ceil(N/page_size)) requests (usually 1)**, never one call per key.
4. If the batched endpoint fails, do not fall back to per-issue requests. Record a warning (`UAT date fields unavailable: ...`), render the dashboard with `—` in date columns, and output the warning banner. This is preferable to N calls and keeps the failure visible.
5. A test asserts the total number of field calls equals chunks and that keys surpass page size produce exactly `ceil(N/page_size)` calls.

Field value parsing (`parseJiraDate`): accept `"2026-09-28"`, `"2026-09-28T00:00:00.000+0530"`, or objects `{"value": "..."}`; trim; parse with `time.ParseInLocation("2006-01-02", ..., loc)` after taking the first 10 chars when it matches `YYYY-MM-DD`. Null/empty/whitespace → zero date, no error. Unparseable non-empty string → zero date plus warning naming the issue key and field id (never panic).

### 7.3 Date semantics, lookahead and weekend handling

- `loc` = `time.LoadLocation(cfg.Timezone)`; `today` = `clock.Now().In(loc)` truncated to date.
- Effective planned date:
  - `planned = planned_uat` (customfield_90415)
  - `amended = amended_uat` (customfield_90416)
  - `actual = actual_uat` (customfield_90420)
  - `base = amended if non-zero else planned`; if both zero → no date.
- Weekend roll-forward (when `weekend_lookahead_days > 0`): if `base` is Saturday or Sunday, add days until a weekday, but at most `weekend_lookahead_days` (default 2, so Sat→Mon and Sun→Mon). Record `original` date and `adjusted=true`; if the cap is exceeded keep original and add warning. When 0, dates are never adjusted.
- Status classification for rows: `Completed` if `actual` is set; `Overdue` if not completed and effective date < today; `DueToday` if equal; `Upcoming` if within `lookahead_days`; otherwise `Scheduled` / `NoDate`.
- Lookahead window: `daysLeft = dateDiff(effective, today)` in calendar days. `Upcoming` includes issues with `0 <= daysLeft <= lookahead_days`. When `weekend_lookahead_days > 0` and the window `[today, today+lookahead_days]` contains or ends before a weekend, extend the upper bound by up to `weekend_lookahead_days` so Monday tasks surface on Friday; the report labels the extended window.
- `InfoSec Status` display comes from `infosec_status` field when fetched; otherwise blank/`—`.
- All calculations take `now` as a parameter (`BuildReport(..., now, cfg)`) so time-dependent behavior is testable with a fake clock; no `time.Now()` inside pure logic.

### 7.4 Report model and HTML output

`uat.ReportData` (view struct consumed by `report.HTMLRenderer`):

```go
type ReportData struct {
    GeneratedAt time.Time
    Timezone    string
    BaseURL     string
    Summary     Summary // counts: InDevelopment, InfoSec, UATSignOff, DueThisWeek, Overdue, NoDate
    InDevelopment []IssueRow
    InfoSec       []IssueRow
    UATSignOff    []IssueRow
    Upcoming      []IssueRow
    Warnings      []string
    Window        WindowInfo // today, lookahead end, weekend lookahead applied
}
type IssueRow struct {
    Key, Summary, Status, Epic, Assignee, URL string
    PlannedUAT, AmendedUAT, ActualUAT string // rendered "—" when absent
    EffectiveUAT string // adjusted date when weekend roll-forward applied
    WeekendAdjusted bool
    DaysLeft *int // nil when no date/actual
    Bucket string // Completed | Overdue | DueToday | Upcoming | Scheduled | NoDate
    InfoSecStatus string
}
```

HTML template requirements:
- Single self-contained file: inline `<style>`, system font stack, no external CSS/JS/images, prints cleanly.
- Sections: title + generated timestamp + timezone + board/filter metadata; summary cards; "Upcoming UAT (next N days)"; "In Development — UAT Dates"; "InfoSec"; "UAT Sign-Off"; warnings banner when present; footer with link to Jira board URL.
- Each issue key links to `BaseURL + jira_browse_path + Key` (built with `net/url`, HTML-attribute escaped); summaries and all Jira-derived strings are inserted via `html/template` contextual escaping (never `template.HTML`). Test with a summary containing `<script>alert(1)</script>` to prove escaping.
- Tables include: Key, Summary, Status, Planned UAT, Amended UAT, Actual UAT, Effective UAT (with `wknd → Mon` marker and original date tooltip), Days left, InfoSec status. Empty lists render explicit "No issues" rows. Overdue rows highlighted via CSS class, accessible text labels too (color is not the only signal).
- Output write is atomic: `report.WriteAtomic` creates parent dirs 0755, writes temp file in the same directory, `Sync`, `Close`, `Chmod(0644)`, `Rename`; on any error temp is removed and the previous dashboard stays intact.

---

## 8. Mail gateway design

The captured gateway call is:

```text
POST <mail.endpoint>
x-api-key: <mail.api_key>
Content-Type: application/json

{"docType":"<configured>","jsonPayload":{"sequenceNumber":"<configured>","matchAccount":"<configured>","toEmailAddress":"<configured>","statementDate":"<configured>","fileName":"<configured>","customerName":"<configured>","schemeName":"<configured>","oneTimePassword":"<configured>"}}
```

`mail.Client.Send(ctx, Message)`:

1. Converts the `Message` (`Subject`, `Body`, `BodyHTML`, `Date`, `Sequence`, `Kind`, `Fingerprint`) into template data: `.DocType` (from `mail.doc_type`), `.To` (joined `mail.to`), `.From`, `.Date` (YYYY-MM-DD in configured timezone), `.Subject` (prefixed with `subject_prefix`), `.Body`, `.BodyHTML`, `.SequenceNumber`, `.FileName`, `.CustomerName` (`mail.customer_name`), `.SchemeName` (`mail.scheme_name`), `.MatchAccount` (`mail.match_account`).
2. Renders the YAML-configured `payload_template` recursively (strings rendered with `text/template`; numbers/bools passed through; maps/slices preserved), marshals to JSON, and unmarshals into `any` to verify valid JSON before any network call. Missing keys render as `<no value>` only if templates are malformed; validation rejects templates referencing unknown fields? (Not strictly; use `Option("missingkey=error")` and test.)
3. Sends `POST` with `x-api-key`, `Content-Type: application/json`, `Accept: application/json`, body limited read (e.g. 64 KiB) for error text.
4. Treats 2xx as success. Retries (`mail.max_retries`, exponential backoff from `mail.retry_backoff` via injected `Sleeper`, respecting ctx) on transport errors, 429 and 5xx. Does not retry other 4xx. Returns typed `*mail.Error{Status, Attempts, Retryable}` with response body truncated and secrets never included.
5. No automatic CC/BCC beyond template; recipients come only from config, never from Jira content (prevents header injection). Subject/body newlines are allowed only in body; subject strips CR/LF.

`Notification` → `mail.Message` adapter (in `cmd/ccb-monitor`) sets `Kind: "ccb-monitor"`, subject/body per §6.4. Tests cover template rendering with missing keys, invalid JSON, header injection, retry/ non-retry statuses, timeout/context cancellation and API-key redaction.

---

## 9. Command-line UX

Both binaries share the same config-loading and logging conventions: `--config` defaults to `config.yaml` in the current directory; logs go to stderr via `slog`; normal summary output goes to stdout; exit code `0` on success/clean shutdown, `1` on config/runtime error, `2` on usage error.

### 9.1 `ccb-monitor`

```text
Usage: ccb-monitor [flags]

Flags:
  --config string    Path to config.yaml (default "config.yaml")
  --once             Run one fetch/evaluate/notify cycle and exit
  --dry-run          Evaluate and print what would be notified; never send mail; do not mutate state
  --input string     Read a saved CCB gadget JSON file instead of HTTP (offline; implies --once)
  --verbose          Enable debug logging
  --version          Print version and exit

Environment/signals:
  SIGINT, SIGTERM   Cancel current sleep/request and exit 0 after saving state
```

Behaviour:
- Live mode (default): builds `jira.Client` + `mail.Client`, loads/checks auth state, then runs until signal. On each tick logs: active products, trigger/distance if any, next interval chosen, whether mail was sent or suppressed (fingerprint/renotify).
- `--dry-run`: prints a concise decision block (`alerting=true trigger=Gamma distance=1 pending=3`, subject/body preview) to stdout; no mail request, no state file write. Auth/HTTP still required unless `--input` is given.
- `--input file.json`: parses fixture/offline JSON; if combined with `--dry-run` prints decision and exits 0; without `--dry-run` skips HTTP fetch but would still evaluate and, if not dry-run, send mail (documented; practically used with `--dry-run`).
- Files produced in live mode: `state/ccb-monitor.json` (created/updated after each tick), and `state/auth-token.json` when token auth state exists. `out/` is not touched by the monitor.

### 9.2 `uat-dashboard`

```text
Usage: uat-dashboard [flags]

Flags:
  --config string        Path to config.yaml (default "config.yaml")
  --out string           Override uat.output_html output path
  --input-board string   Read a saved board data.json instead of HTTP (offline)
  --input-fields string  Read a saved batched fields JSON (used with --input-board)
  --verbose              Enable debug logging
  --version              Print version and exit
```

Behaviour (one-shot, no loop):
- Live mode: one board GET, 0 or ceil(N/page_size) batched field requests, builds report, atomically writes `uat.output_html` (or `--out`), prints one summary line per section and the output path to stdout. Exit 0 even when there are zero issues (the dashboard shows empty states); exit 1 on config/HTTP/parse/write errors with a message and no partial output file.
- Offline mode: `--input-board` uses fixture bytes; `--input-fields` uses fixture field values; never constructs an HTTP client. Without `--input-fields`, date fields render as unavailable with a warning (unless board `extraFields` contain them).
- Files produced: `uat.output_html` (default `out/uat-dashboard.html`), and `state/auth-token.json` only if token auth state exists. It does not write monitor state, and it does not send mail.
- Optional `--open` is intentionally omitted in v1 (avoid launching external programs); users can open the HTML file directly.

### 9.3 Expected runtime files

```text
testing-jira/
  config.yaml                 # operator config with real secrets (gitignored)
  state/
    ccb-monitor.json          # monitor dedupe/backoff state (0600 dir)
    auth-token.json           # token metadata/TTL (0600 file)
  out/
    uat-dashboard.html        # latest generated dashboard
```

Both commands create only directories/files they need, with `state/` 0700 and files atomic; missing parent dirs for `--out` are created 0755.

---

## 10. Unit test plan (fakes only, zero live network)

**Test hygiene:** every test is hermetic (`go test ./...` passes offline). Tests never instantiate `http.Client` against a real host or `httptest` external listener; `testutil.RecordingDoer` serves canned responses and fails on unexpected calls. Fixtures under `internal/testdata/` are sanitized copies of response bodies from `captured sample` with all cookies/tokens/API keys removed and placeholder personal data. Target ≥80% statement coverage per package (`go test -race -cover ./...`). Time-dependent code receives `clock.Clock`/`now` parameters; sleep-dependent code uses `FakeSleeper` so no test actually sleeps.

| Package | Test focus | Representative cases |
|---|---|---|
| `internal/config` | Loading, defaults, strictness, validation | minimal YAML receives all defaults; unknown key rejected (`KnownFields`); malformed duration rejected; `token_ttl_days` accepts 30 and 90, rejects 29/31/0; target not in ordered products rejected; duplicate ordered products rejected; `near_poll_interval > poll_interval` rejected; relative paths resolved against config dir; missing file error; real sample `config.yaml.example` parses (with placeholders) — fixture check only. |
| `internal/clock` | Real clock/sleeper basics | `Real.Now` near system time; `FakeSleeper.Sleep` returns `ctx.Err()` immediately on cancelled context and records durations; `FakeClock.Advance`. |
| `internal/auth` | Header/cookie injection, TTL, refresh, store | cookie sent verbatim including `JSESSIONID`/`atlassian.xsrf.token`; bearer token header; both absent → clear error; token within expiry injected; token inside `expiry_skew` triggers exactly one refresh and saves rotated state; expired without refresher → `ErrExpired`; refresh failure propagates; cookie fingerprint change resets TTL clock; warnings at <20% TTL once per day; state file mode 0600 and atomic replace; redaction helper masks Cookie/Authorization/x-api-key; malformed state file re-bootstraps or errors cleanly. |
| `internal/jira` | Request building, header injection, errors, body cap | CCB dashboard URL/query params exact match from config (cache buster disabled for determinism); board URL exact query; batched field POST body includes only provided keys and fields; `X-Atlassian-Token: no-check` on POST; Accept/User-Agent/Origin/Referer headers; auth provider called; 401→`ErrUnauthorized` (fatal), 500→transient error; response over `max_response_bytes` rejected; non-2xx wrapped with method+path; context cancellation propagates; no secret in error string. |
| `internal/ccb` (parse) | Gadget JSON parsing | Sanitized Alpha fixture: product name `Alpha`, counts Approved=2, Submitted=4, total=6; whitespace trimming and HTML entity/`&nbsp;`; tag stripping from anchors; totals cell detected by `classes:["totals"]`; missing totals sums statuses + warning; non-numeric cell → 0 + warning; empty rows → empty dashboard; malformed JSON → wrapped error; duplicate product last-wins warning; unlisted product kept with `Listed=false`; status name parsed from URL-encoded JQL; row count at `number_to_show` sets truncation warning. |
| `internal/ccb` (logic) | Ordered-product evaluation, dedupe, intervals, backoff | target active with distance 0 triggers; product at distance exactly threshold triggers; threshold+1 does not; zero-pending rows ignored; `counted_statuses` restricts pending counts; tie-break picks lowest list index; fingerprint stable regardless of map order; transition no-alert→alert sends; same fingerprint suppressed; different fingerprint sends; `renotify_after` boundary with fake clock (just before vs equal); `0s` disables periodic resend; alert resolution allows next alert to send; `PollPolicy.Next` picks `near_poll_interval` when alerting and `poll_interval` otherwise; error backoff doubles and caps; success resets error counter; `Tick` with `FakeNotifier` and `FakeDashboardSource` (including send failure keeps last_notified unchanged); `--once` error propagation; state JSON round-trip; `--dry-run` sends nothing and does not call `Save`. |
| `internal/ccb` (loop) | Run loop shutdown/cadence with fakes | `FakeSleeper` + scripted source sequence (error, far, near alert, cancel) produces expected wait durations and ordered calls; context cancellation returns nil promptly; fatal auth error stops loop; no goroutine leak (run under `-race`, check `goleak`-free by design). |
| `internal/uat` | Board parse, classification, field batch, dates | Board fixture statuses map resolves 10202/10209/10212 by name; In Development list only those; InfoSec and UAT Sign-Off lists populated from same board response; empty/missing issues handling; unknown status id labeled with warning; batched fields parsed for keys; `FetchFields` chunking: 0 keys → 0 calls, 100 keys → 1 call, 101 keys → 2 calls, never per-issue; board `extraFields` reuse skips keys; field fetch error yields warning + no per-issue fallback; date parsing formats, null/empty, malformed warning; precedence amended > planned, actual marks Completed; weekend roll-forward Sat→Mon, Sun→Mon, disabled when 0, cap exceeded keeps original + warning; lookahead window boundary (`daysLeft == 0`, `== lookahead_days`, one beyond) and Friday→Monday extension; overdue/due-today classification; ordering by effective date then key; no-date last. |
| `internal/report` | HTML rendering and atomic write | Golden-file comparison with fixed timestamp; all sections present; empty state rows; summary counts; Jira links use base URL + key; HTML escaping of `<script>` in summary/key; warning banner; weekend marker text and accessible overdue label; output contains no external URLs except Jira links (no CDN); atomic write replaces existing file, creates parent dirs, leaves original intact on simulated write error; temp files cleaned up. |
| `internal/mail` | Payload template, headers, retries | Default template renders valid JSON with all placeholders; missing template key with `missingkey=error`; gateway receives `POST`, `x-api-key`, `Content-Type: application/json`; Jira Cookie/Authorization never present; 200 success; 429/500 retried `max_retries` then typed error; 400 not retried; network error retried then fails; context cancelled during retry backoff; response body truncated in error; API key absent from returned error/log output; subject newline stripped. |
| `internal/atomicfile` | File semantics | Write new file, overwrite existing, preserve permissions (0600/0644), error when destination is a directory, cleanup on failure. |
| `cmd/*` (`run()` functions) | Flag parsing and wiring without network | `run(args, stdout, stderr)` tested with `--config` missing → exit 1 + message; `--input` offline fixture with `--dry-run` → exit 0 and printed decision; `uat-dashboard --input-board --input-fields --out tempdir/...` → writes expected HTML, summary on stdout, exit 0; `--version`; invalid flag → exit 2; live mode mentioned only via constructor injection seams (no test invokes real endpoints). |
| Offline guard | No accidental network in tests | `testutil.GuardTransport` installed as `http.DefaultTransport` in test `TestMain` (or a build-time check over test files) that fails any request whose host is not empty/loopback; all tests use injected `Doer`. CI runs with network unavailable. |

### Fixture inventory (`internal/testdata/`)

- `ccb_dashboard.json` — the gadget response JSON only (headers/cookies stripped), includes multiple products, totals cells, `firstRow`, and one row with HTML entities.
- `ccb_dashboard_malformed.json` — truncated JSON / missing totals variants.
- `board_mrw.json` — trimmed greenhopper response with `issues`, `statusId` variety, `entityData.statuses` and `extraFields`.
- `fields_mrw.json` — batched issue-field response with planned/amended/actual dates, missing fields, and malformed date samples.
- `mail_response_ok.json`, `mail_response_500.txt` — gateway responses.
- Fixture generation note: manually redact cookies, `Altejira`, `JSESSIONID`, `atlassian.xsrf.token`, API keys, emails and real account numbers before saving; never point tests at the live server.

---

## 11. Risks, assumptions and open questions

| Risk / ambiguity | Mitigation / decision |
|---|---|
| "Close to target product" could mean positional distance or count similarity. | Implemented as positional distance in `ordered_products` (§6.3), with `target_product` and `threshold` configurable. Confirm with user before changing; isolated in `ccb.Policy`/`Evaluate` and covered by boundary tests. |
| Gadget markup/HTML may change (column count, classes, whitespace). | Parser is tolerant of tag/whitespace/entity changes, uses totals class plus fallback sum, exposes warnings in state/logs; fixtures cover captured shape and malformed variants. |
| Jira greenhopper `data.json` may not include UAT custom fields. | Use batched `/rest/api/2/search` for keys (1 request per 100 keys), with `extraFields` reuse; never fall back to per-issue calls. If that endpoint is unavailable in the target Jira, swap `jira.Client.FetchFields` implementation (interface unchanged). |
| Cookie session expiry/refresh is not programmatic for this Jira login. | TTL stored/checked with 30/90-day setting, warnings before expiry, token/refresh path implemented behind `Refresher`; cookie mode requires operator update of `config.yaml` and surfaces actionable `ErrUnauthorized`/`ErrExpired`. |
| Mail gateway payload differs by installation (`oneTimePassword` in capture is odd). | Payload is fully templated from `config.yaml`; JSON preflight before POST; integration only needs template edits, no code change. |
| Polling too aggressively or duplicate mail storms. | Defaults: 5m far / 30s near / 30s–10m backoff / 4h renotify; fingerprint dedupe persisted across restarts; error backoff caps retries. |
| Secrets leakage in logs/errors/HTML. | Config-level redaction, header redaction helpers, no Jira-sourced strings unescaped in HTML, fixtures sanitized, testing-jira gitignored. |
| Board status names vs ids drift. | Match configured names (`In Development`, `InfoSec`, `UAT Sign-Off`), document ids from capture, log unknown statuses with ids; mapping is config-only. |
| Weekend lookahead interpretation. | Documented as roll-forward of weekend due dates plus upcoming-window extension across weekends (`weekend_lookahead_days: 2` default, 0 disables); logic isolated in date helpers with tests. Confirm with user if they mean a different policy. |
| Relative paths under cron/launchd. | Resolve relative paths against the config file's directory; CLI logs the resolved paths once at startup. |

---

## 12. Implementation order and acceptance criteria

### Phase 1 — Foundations
1. `go.mod` (`module jira-automation`, `go 1.26.4`) + `gopkg.in/yaml.v3`; package skeletons and `atomicfile`.
2. `internal/config` with Duration type, defaults, strict validation + tests.
3. `internal/clock` + `internal/testutil` fakes (Clock, Sleeper, RecordingDoer, MemoryStateStore).
4. Documented `config.yaml.example` matching §3.3 (no real secrets).

### Phase 2 — Auth and Jira client
5. `internal/auth`: State, Provider, Store, Refresher, TTL checks, redaction + tests.
6. `internal/jira`: request builder, header injection, FetchDashboard/FetchBoard/FetchFields (batched), error mapping, body cap + RecordingDoer tests.

### Phase 3 — CCB monitor
7. `internal/ccb`: parser + fixtures, policy/evaluator, fingerprint, state store + tests.
8. `internal/mail`: template rendering, preflight, retry client + tests.
9. `internal/ccb`: Monitor loop/backoff using fake clock/sleeper/notifier + tests.
10. `cmd/ccb-monitor`: flags, wiring, signals, exit codes + offline CLI tests.

### Phase 4 — UAT dashboard
11. `internal/uat`: board parser/classifier, batched date fields, date/weekend/lookahead logic + tests.
12. `internal/report`: HTML template, escaping, atomic output + golden tests.
13. `cmd/uat-dashboard`: flags, offline inputs, summary output + CLI tests.

### Phase 5 — Verification
14. `go vet ./...`, `go test -race -cover ./...` offline (≥80% per package), verify no test references live hosts; manually run both commands in `--input` offline mode against sanitized fixtures and inspect output; confirm no secrets in fixture/git status (`testing-jira/` ignored).

### Success criteria

- [ ] `testing-jira/go.mod` declares module `jira-automation`; `gopkg.in/yaml.v3` only non-stdlib direct dependency.
- [ ] Packages exist under `testing-jira/internal/...` with the responsibilities in §2; binaries under `testing-jira/cmd/...`.
- [ ] `config.yaml` schema covers every listed setting with documented defaults; config is read only from YAML; validation rejects `token_ttl_days` outside {30, 90}.
- [ ] HTTP/Jira fetch/mail/clock/state interfaces exist and tests use fakes; no live API calls occur during development or `go test ./...`.
- [ ] CCB monitor parses the captured gadget shape, evaluates ordered products against target/threshold, sends deduped mail via configured gateway payload, and dynamically selects near/normal/backoff intervals using the clock abstraction.
- [ ] UAT dashboard fetches the MRW board, lists In Development issues with per-issue UAT dates via batched field calls (no per-issue calls), lists InfoSec and UAT Sign-Off from the same board response, applies weekend/lookahead rules, and writes one self-contained HTML file atomically.
- [ ] Both CLI entrypoints implement the flags and runtime files in §9, with clean shutdown on signal and documented exit codes.
- [ ] Unit tests cover parsing, evaluation, auth TTL, retry, date/weekend logic, HTML escaping and CLI offline runs with ≥80% coverage.
