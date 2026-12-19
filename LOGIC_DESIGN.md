# Business Logic Design — CCB Notifier + Daily UAT Checker

**Status:** current implementation behavior (offline; no live API calls are made by tests or by this document).

Shared conventions:

- All date math uses the configured timezone (`timezone`, default `Asia/Kolkata`) and an injectable clock for tests.
- Environment-specific values come from `config.yaml`; the tracked file ships safe empty placeholders for credentials, personal identifiers and mail payload values.
- Jira HTML/JSON is untrusted input: values rendered in the dashboard are escaped by `html/template`.
- Failures are surfaced in logs, state or the dashboard report; they never silently produce a misleading "no issues" result.
- CCB and UAT Jira requests are GET-only; the extracted worklog logger posts to the Timetracker save endpoint, and the configured mail gateway notification is also POST.

---

# A. CCB Approval Notification

## A1. Input: CCB dashboard response

```text
GET /rest/gadget/1.0/twodimensionalfilterstats/generate
    ?filterId=filter-15046
    &xstattype=statuses
    &ystattype=customfield_11423
    &sortDirection=desc
    &sortBy=total
    &numberToShow=50
    &_=<epochMillis>
```

All values come from `ccb.*` config. Response fields used:

- `filter.filterTitle` — dashboard title.
- `totalRows` — expected product row count (does not include the trailing total row).
- `firstRow.cells[]` — status column headers (`Approved`, `Submitted`, `T:`/total).
- `rows[].cells[]` — product rows and trailing `Total Unique Issues:` row.

## A2. Parsing rules

1. Strip tags, decode HTML entities, trim and collapse whitespace in product names and headers.
2. Build status header roles from `firstRow.cells` using header names (`approved`, `submitted`, `total`/`t:`), accounting for cell offset.
3. Total row detection uses `cells[0].classes` containing `totals` or trimmed name `Total Unique Issues:`.
4. Product name is `cells[0]`; product keys use `NormalizeProduct` (uppercase, hyphen/underscore normalized to spaces, collapsed whitespace).
5. Count cells: parse anchor/visible integer text; empty values count as 0; malformed/negative cells record a warning and skip row; status role comes from header or JQL link `status = ...`.
6. If a totals cell is absent, total is derived from status counts with a warning. Duplicate product rows keep the first and warn; empty rows/short rows are skipped with warnings.
7. If `totalRows > 0` but no rows exist, parsing fails. Mismatches between `totalRows` and parsed product rows, or between a total row and summed product counts, become dashboard warnings.

Normalized model: `Dashboard{Title, TotalRows, Products map[normalizedKey]ProductStats, RawOrder, Warnings}` where each product has `Approved`, `Submitted`, `Total`, `Present`, `Warnings`.

## A3. Evaluation (remaining ahead of target)

`ccb.ordered_products` is the approval order, earliest first. `ccb.target_product` must appear in it. `ccb.mode` selects one of two evaluation modes:

- **`ordered_list` (default):** each ordered product before the target contributes its configured metric:
  - `submitted` (default) -> `Submitted`
  - `total` -> `Total`
  - `approved_plus_submitted` -> `Approved + Submitted`
  `remaining` = sum of that metric for all products strictly before `target_product` in `ordered_products`.
- **`predecessor`:** only the watched product contributes. The watched product is `ccb.predecessor_product` when set (must appear before `target_product`), otherwise the product immediately before `target_product` in `ordered_products`. `remaining` = that product's configured metric (default `Submitted`). This is the queue-watch mode: keep polling the team ahead of you (for example OAO) until its submitted count reaches zero/near-zero, then notify. Omitting `ccb.mode` while setting `ccb.predecessor_product` implies `predecessor`; explicit `ordered_list` + `predecessor_product` is rejected.
- Products after the target do not contribute. The target product itself does not contribute to `remaining` in either mode.
- `at_target = (remaining == 0)`. A predecessor-mode mail names the watched product and mode.
- A configured product missing from the dashboard is marked `Present=false`, contributes 0, and adds a warning; its hash entry still participates in snapshot ordering. (A missing predecessor row can mean the product drained to zero in the gadget, or a naming/filter mismatch; the warning is included in the notification.)
- `ccb.product_aliases` maps a raw dashboard product label to a configured product name (both normalized).
- `SnapshotHash` is a stable SHA-256 over ordered product keys and their counts (map-order independent).

## A4. Notification, edge triggering and state

`ccb.notify_thresholds` is a list of non-negative integers (default `[3]`), sorted and deduplicated at evaluation time. Set e.g. `[0, 2, 3]` to notify at each of those submitted levels in predecessor mode; a jump straight past several thresholds coalesces them into one mail.

For each threshold `t`:

- If `remaining > t`: delete any notified timestamp for `t` (re-arms the threshold if remaining later rises and falls again).
- If `remaining <= t` and no timestamp exists for `t` (or `renotify_after > 0` and elapsed since last notification >= `renotify_after`), threshold `t` qualifies.
- If one or more thresholds qualify, send one mail listing remaining, metric, thresholds reached, timestamp, and all ordered products with Approved/Submitted/Total/Distance (distance = target index - product index; negative = behind target). In predecessor mode the body also shows the watched product/mode and the subject names the watched product.
- Only after the mail client succeeds are qualifying thresholds recorded with `now`.
- On a new local calendar day (`cycle_date` changes), the notified threshold map is reset. Switching mode or watched product (`notification_key` changes) also clears the notified map so the new watch triggers normally.
- If notification fails, the error is logged/returned; threshold state remains unnotified so the next tick retries.

Persisted state (`ccb.state_file` JSON):

```json
{
  "cycle_date": "YYYY-MM-DD",
  "notification_key": "predecessor|OAO",
  "last_fetched_at": "...",
  "last_remaining": 0,
  "notified": {"3": "2026-12-17T10:00:00+05:30"},
  "consecutive_failures": 0
}
```

## A5. Polling schedule and backoff

- After a successful evaluation, choose the next delay from `ccb.poll.schedule`: the first rule (ordered by `max_remaining` ascending) with `max_remaining >= remaining`. If no rule matches, use `min_interval`. Clamp to at least `min_interval`.
- On fetch/parse/notify failure, increment `consecutive_failures` and sleep `error_backoff_initial * 2^(failures-1)`, capped at `error_backoff_max`, and floored at `min_interval`.
- Success resets `consecutive_failures` to 0.
- `ccb-monitor -once` performs a single fetch/evaluate/notify cycle and exits.
- Without `-once`, the monitor loops until SIGINT/SIGTERM; sleep/request contexts cancel promptly.

## A6. Mail gateway request

The request body is exactly the configured `mail.payload` shape:

```json
{
  "docType": "<configured>",
  "jsonPayload": {
    "sequenceNumber": "<configured>",
    "matchAccount": "<configured>",
    "toEmailAddress": "<configured>",
    "statementDate": "<configured>",
    "fileName": "<configured>",
    "customerName": "<configured>",
    "schemeName": "<configured>",
    "oneTimePassword": "<configured>"
  }
}
```

- Headers: only `x-api-key` and `Content-Type: application/json`.
- Values are sent verbatim from config; no extra keys or transformations.
- 2xx succeeds; network errors, 429 and 5xx retry up to `mail.retries`; other 4xx fail without retry.
- Jira cookies/headers are never sent to the mail gateway; API key is never included in errors.

---

# B. Daily UAT Checker

## B1. Board fetch and parsing

```text
GET /rest/greenhopper/1.0/xboard/plan/backlog/data.json
    ?rapidViewId=88
    &activeQuickFilters=<optional>
    &selectedProjectKey=MRW
    &issueLimit=1000
    &_=<epochMillis>
```

- `selected_project_key`, `rapid_view_id`, `issue_limit`, raw `active_quick_filters` and endpoint come from `uat.*`.
- `uat.scope.mode` selects the scope:
  - `manager` (default): no quick filter is sent; the full board is included across every delivery team, workflow status, hidden issue and the user's own issues.
  - `my_issues`: request sends `activeQuickFilters` from `uat.scope.quick_filters.only_my_issues` (default `95`), with raw `uat.active_quick_filters` as fallback; hidden board issues are skipped.
  - `mf_new`: no quick filter is sent; Delivery Team must be `MF New`.
  - `mf_legacy`: no quick filter is sent; Delivery Team must be `MF Legacy`, with raw Jira value `MF` mapped by `delivery_team_aliases` (`MF -> MF Legacy`).
- Residual quick-filter/only-my-issues/user-account settings are ignored in `manager`, `mf_new` and `mf_legacy` modes, so switching only `mode` is safe.
- Board parsing reads `issues[]`, `entityData.statuses` (with `status.name` fallback), `entityData.priorities` (with `priority.name` fallback), `entityData.types` (with `type.name` fallback), `projects[]`, issue `assignee`/`assigneeName`, `priorityId`, `estimateStatistic` (Story Points), `typeId`, `projectId`, `hidden`/`done`, and `extraFields`.
- Extra fields use `id` (or `label` fallback), clean HTML tags/entities from `html`, fall back to `text`, and ignore the `status` entry.
- Status resolution order: `entityData.statuses[statusId]` -> `extraFields` status entry name/text -> embedded `status.name` -> `Unknown` (warning). Duplicate issue keys are skipped.
- Board response returned count >= `issue_limit` adds a truncation warning.

## B2. Classification and scope

All scoped issues across every workflow status are detail-fetched and included in the complete manager table and breakdown counts. For the focused risk tables, statuses are matched case-insensitively against configured names (`uat.statuses.*`):

- `In Development` -> UAT date buckets computed.
- `InfoSec` -> shown in InfoSec section with developer, team, priority, UAT dates, InfoSec status and InfoSec Sign-Off Date.
- `UAT Sign-Off` -> shown in UAT Sign-Off section with the same enriched columns.
- Other statuses (In Testing, IN UAT, UAT Wait, Dev Hold, New, Accepted, Rejected, Confirmed Reject, Done, etc.) appear in All Scoped Issues, Status Breakdown and Team Breakdown.

Optional `uat.scope` filters issues. Empty/false/[] dimensions do not restrict:

- **Mode:** `manager` uses the full board with all teams/statuses/my issues; `my_issues` uses the quick filter and skips hidden issues; `mf_new` filters Delivery Team `MF New`; `mf_legacy` filters Delivery Team `MF Legacy` via alias `MF`.
- **User:** in `my_issues`, board `assignee` (or details `issue_summary_assignee_<id>` when board value is absent) must equal `scope.user.account_id` case-insensitively.
- **Project:** issue project key (from `projects` or key prefix) must equal `scope.project_key` case-insensitively.
- **Issue types:** matches issue type name/id. Board values are checked first; for scoped issues with no board type name match (including typeId-only), per-issue details `type-val` can resolve the match.
- **Delivery team, business feature, request category, product:** board `extraFields` are checked first. If missing, the per-issue details HTML is checked (all scoped issues are detail-fetched). Delivery-team raw values may be mapped through `delivery_team_aliases` before matching/report display. Multiple `delivery_team` values combine with OR, so a manager can select e.g. `[MF New, MF Legacy]`.
- Invalid/empty scope list entries, unknown mode, mode/field conflicts, alias duplicates, missing required field ids, or misconfigured `display_name` in `my_issues` mode fail config validation. Manager/MF modes ignore residual user scope settings at both validation and runtime.

The dashboard header displays active scope components (`Scope: ...`).

## B3. Per-issue details extraction

All scoped issues make `GET /secure/AjaxIssueAction!default.jspa?issueKey=<key>&decorator=none&prefetch=false&shouldUpdateCurrentProject=true&loadFields=false&_=<millis>`.

- **Dates panel** (`datesmodule` in right or left panels): for each configured field id, locate element `id="<field>-val"` and extract only within that element (must stop at its matching close tag).
  1. Prefer `<time datetime="...">` on the field element (if itself `<time>`) or nested `<time>` tags.
  2. Fall back to boundary-safe `title="..."` attributes on the field/nested elements.
  3. Fall back to normalized visible text (tags stripped, entities decoded).
  - Ignore `data-title`, `data-datetime`, `data-id`, longer field ids, and siblings.
  - Accept ISO dates/date-time prefixes (`2026-09-28`, `2026-09-21T13:23:15+0530`), `DD/Mon/YY` (`28/Sep/26`), day-first `DD/MM/YYYY` (`22/06/2026` -> 2026-06-22), with optional time suffix (`21/Sep/26 1:23 PM`). Invalid dates remain raw and produce report notes.
- **InfoSec Sign-Off Date** (optional `uat.fields.infosec_signoff_date`): checked in both dates and details panels; empty config/field yields empty value displayed as `—`.
- **Details panel** (`details-module`): extract inner text for InfoSec status, Delivery Team, Business Feature, Request Category, optional Product, Sprint (`sprint`, default `customfield_10109`), issue type (`type-val`), priority (`priority-val`), planned dev/QA/total effort fields (`planned_dev_effort`, `planned_qa_effort`, `total_effort`) and optional actual/done effort (`actual_effort`).
- **Board sprint metadata**: parse top-level `sprints[]` (`id`, `sequence`, `name`, `state`, `startDate`, `endDate`, `activatedDate`, `completeDate`, `issuesIds`) with Jira's `DD/Mon/YY h:mm AM/PM` dates normalized to ISO. Each issue's sprint is the active board sprint containing its issue `id`, else its detail Sprint field, else a non-active board sprint mapping. Sprint summaries combine board metadata (including zero-issue/future sprints) with issue-only Sprint values and sort dated sprints chronologically.
- **Time Tracking panel** (`timetrackingmodule`): when actual/done effort is not configured or empty, `tt_single_values_spent` (Time Spent, e.g. `34h`) is used as Done Hours.
- **People panel** (`peoplemodule`): assignee id from boundary-safe `id="issue_summary_assignee_<id>"` and assignee display text from `assignee-val`.
- Priority falls back from details `priority-val` to board `priorityId`; Story Points come from board `estimateStatistic`. Planned total effort falls back to dev+QA when the total field is empty; when both planned total and done effort are numeric, the dashboard shows remaining/overdone hours (planned minus done) as plain language: positive values display as `X hrs remaining`, negative values as `X hrs overdone` with orange styling, and zero as `On plan`. Effort parsing accepts numbers with optional hour/minute/day units (e.g. `28h`, `45m`, `7h 30m`, `1d` = 8h).

## B4. Date semantics and sections

- `effective` = valid amended UAT date if present, else valid planned UAT date, else none.
- `actual_uat` is extracted and displayed in the table, but does not replace the effective date.
- `today` = current date in configured timezone.
- Lookahead window starts tomorrow. With `weekend_lookahead: true`:
  - Friday -> Saturday through Monday;
  - Saturday -> Sunday through Monday;
  - Sunday -> Monday;
  - other days -> tomorrow only.
- In-Development buckets:
  - `UAT Miss`: effective date < today;
  - `Due Today`: effective date == today;
  - `UAT Window`: effective date within lookahead window;
  - `Future UAT`: effective date beyond the lookahead window;
  - `No UAT Date`: no valid planned/amended date;
  - fetch/parse failures -> `Fetch Failed`;
  - invalid raw planned/amended dates add notes (e.g. invalid amended date fell back to planned).
- Sorting: date sections by effective date then numeric-aware key (`MRW-99` before `MRW-100`); no-date and failed sections by key.
- `InfoSec` and `UAT Sign-Off` rows preserve board order, show full dates/InfoSec fields, and never enter In-Development date buckets.
- Failed per-issue fetches from any scoped status go to `Fetch Failed` (and are excluded from their risk section's rows); board-verified failures still appear in `All Scoped Issues` with board data and failure notes, while failures whose scope could only be checked via details are excluded from scoped totals/breakdowns.
- Status and delivery-team breakdown counts are derived from all scoped issues.

## B5. Dashboard output

Self-contained HTML file (inline CSS and inline JS, no external assets) written atomically to `uat.output_path` (or `-output`). The header includes an interactive global filter panel (Developer, Delivery Team, Status, Sprint, Issue Type, Priority, Business Feature, Request Category, Product + search, with per-group checkboxes, counts, live selected/total status, Select all/Clear all, Reset filters, and a live "Showing X of Y issues" count) that filters all table rows live using each row's full `data-search` fields, updates breakdown/summary-card/developer-count/effort cells, preserves filter state in print view, and shows a "No issues match selected filters" row for emptied tables. Dimensions unset on every issue are omitted. Each issue card also has a localized card filter (Overall/dimension/value selector + reset) that affects only that card's rows, header badge and empty state; Manager Breakdown's local filter recalculates its breakdown subsets. Top summary cards ignore per-card local filters and reflect global filters only. Every report section is a native collapsible `<details>` card that starts collapsed for a compact default overview, with a count badge; Expand all sections / Collapse all sections buttons and print expand/restore handlers are provided. Inline CSS provides polished cards, tables, orange overdone-effort callouts, responsive breakpoints, focus-visible states, reduced-motion handling and print styling. Sections:

1. Header: title, generated timestamp, today, lookahead window, scope label, filters, expand/collapse controls, warnings.
2. Sprint Calendar: clickable sprint cards for all board/issue sprints plus No sprint, with state, date range, progress/day label, issue count, and Show all sprints reset.
3. Summary cards: All Scoped Issues, In Development, UAT Miss, Due Today, UAT Window, Future UAT, No UAT Date, InfoSec, UAT Sign-Off, Fetch Failed.
4. Manager Breakdown: Case Overview (explicit New (Not Accepted), Accepted (Not In Development), In Development, testing, InfoSec, UAT statuses, hold, closed and other buckets), Planned vs Done Work summary (planned dev/QA/total hours, done hours, Hours Remaining / Overdone with orange overdone styling), Status Breakdown, Delivery Team Breakdown, Planned vs Done by Developer, and Cases by Developer (per-team-member counts by case bucket plus Overdue UAT, Due Today and Avg Δ UAT days).
5. All Scoped Issues table covering every status/team: Key (linked to Jira), Summary, Status, Developer, Sprint, Issue Type, Priority, Story Points, Planned Hours, Done Hours, Hours Remaining / Overdone, Delivery Team, Epic, Planned UAT, Amended UAT, Actual UAT, Effective UAT with source badge/notes, Delta, InfoSec Status, InfoSec Sign-Off Date, Request Category, Business Feature, Product. There is no separate "Open in Jira" column.
6. UAT Miss, Due Today, UAT Window, Future UAT and No UAT Date issue tables (Key linked to Jira, Summary, Developer, Sprint, Issue Type, Priority, Planned Hours, Done Hours, Hours Remaining / Overdone, Delivery Team, Status, Planned UAT, Amended UAT, Actual UAT, Effective UAT with source badge/notes, Delta).
7. InfoSec and UAT Sign-Off tables with the same enriched columns plus InfoSec Status and InfoSec Sign-Off Date.
8. Fetch Failed table (Key linked to Jira, Summary, Developer, Delivery Team, Status, Error).

All Jira-derived strings are escaped via `html/template`. The CLI prints the output path and summary counts; exit code 0 on success (even with zero issues), 1 on config/fetch/parse/write error.

---

# C. Worklog logging (extracted from jiralogger-go)

## C1. Input and validation

`jiralog` accepts one pasted item as an argument or on stdin:

```text
DATE ISSUE TIME TYPE COMMENT
2026-12-14 ABC-123 1h30m DEV Code review
```

- Dates must be real `YYYY-MM-DD` days; issue keys are canonicalized to upper case and matched against `ABC-123`; types are `DEV` (Development), `TEST` (Testing), `REL` (Release Management), `PS` (Production Support), `NPS` (Non-Production Support), case-insensitively.
- Durations accept `3h`, `2.5h`, `45m`, `1h30m` (also `10.5h`); they must be positive and less than 24 hours, and `1h60m` is rejected. Parsing is overflow-safe.
- Blank lines and `#` comments are ignored; malformed lines are reported with line numbers instead of being silently dropped.

## C2. Scheduling and ledger

- Working day: start 09:00, lunch 13:30–14:30, day end 24:00. Used minutes on the same date come from the ledger (invalid ledger durations ignored).
- Work crossing lunch splits into two spans; work that would end past 24:00 returns an error instead of wrapping times modulo midnight.
- Ledger lines are `DATE ISSUE TIME REST` where REST is `ABBR [comment]`. Matching compares date, issue (case-insensitive), duration in minutes (so `1h` == `60m`) and `REST`. `logged.txt` is appended with mode 0600 and synced.
- A worklog is appended only after all spans succeed; partial lunch-split failures leave the ledger untouched and return recovery guidance.

## C3. Timetracker payload and endpoint

- Endpoint: `POST /rest/jttp-rest/latest/timetracker-resource/save`.
- Headers: cookie auth via `jira.Client`, `Accept: application/json`, `Content-Type: application/json`, `X-Atlassian-Token: no-check`.
- Payload: `{date, worklogValues:{category, comment, durationTime, endTime, isDuration, issueKey, onBehalfOfUser, period, remainingEstimateType, startTime}}`; `date` is noon of the entry date in the configured timezone as Unix milliseconds, `durationTime` is `HH:MM`, times are 12-hour strings, `category` is the work type full name, `remainingEstimateType` is `AUTO`, and JSON HTML escaping is disabled.
- Cookie-based auth through `jira.Client` is preferred. When `jira.auth.cookie` is empty, `jiralog` falls back to a token saved by `jiralog savetoken` (Windows DPAPI or 0600 user-config file) sent as `Authorization: Bearer`, or `Basic email:token` with `-email`; `forget`/`check` manage the local token without network calls. The token is never printed, stored in config.yaml, or refreshed.
- Safety: redirects are not followed, 2xx HTML login pages return `jira.ErrLoginPage`, and the response body is bounded.
