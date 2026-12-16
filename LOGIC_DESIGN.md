# Business Logic Design — CCB Notifier + Daily UAT Checker

Status: Draft for review
Scope: two independent features in the Go app under `testing-jira/`
Inputs: `sanitized capture sample` (Jira CCB dashboard response, MRW board response, issue fragment, email API sample)
No network calls are made by this document; all endpoints and JSON paths below are derived from the captured samples.

Shared conventions:

- **Time zone**: all date math uses `Asia/Kolkata` (+05:30, no DST). The clock and "now" are injectable (`Clock` interface) so tests are deterministic.
- **Config over hardcoding**: product order, thresholds, poll intervals, weekend/holiday rules, status names, Jira base URL, email recipient and output paths are config values (YAML/JSON + env for secrets).
- **Fail safe, not silent**: a failed fetch never mutates notification state or produces a "no issues" dashboard; it is surfaced in logs/output and retried according to the rules below.
- **Jira HTML is untrusted**: every product name, summary, or status string parsed out of Jira markup or JSON is escaped before being rendered in email HTML or the dashboard.

---

# A. CCB Approval Notification (batch poller)

## A1. Input: CCB dashboard response

Endpoint (from sample):

```
GET /rest/gadget/1.0/twodimensionalfilterstats/generate
    ?filterId=filter-1
    &xstattype=statuses
    &ystattype=customfield_90000
    &sortDirection=desc
    &sortBy=total
    &numberToShow=50
```

Response shape (relevant parts):

- `filter.filterTitle` — e.g. `Example_Dashboard`
- `xHeading` = `Status`, `yHeading` = `Product`
- `totalRows` — expected number of product rows
- `firstRow.cells[]` — **column headers**, one per status, e.g. `Approved`, `Submitted`, and a trailing `T:` (total). Their order is the X axis.
- `rows[].cells[]` — per product:
  - `cells[0]` = product name (markup contains surrounding whitespace/newlines, e.g. `"    Alpha\n"`)
  - each subsequent cell = an `<a href='...jql=...status+%3D+Approved...'>2</a>` (approved count), `...status+%3D+Submitted...'>4</a>` (submitted count), or the total cell which also carries `"classes": ["totals"]`
- `rows[].cells` positions must **not** be assumed: the board is generated from `xstattype=statuses`, so column order follows workflow status order. Build a `statusName -> columnIndex` map from `firstRow.cells`, matching status name extracted from plain text (trim, strip `T:`/colon) and/or from the JQL `status = X` query parameter in the cell link.

Parsing rules:

1. **Plain text extraction**: strip HTML tags, decode HTML entities (`&nbsp;`, `&amp;`, etc.), trim whitespace, collapse internal whitespace in product names. `MF-FI` vs `MF-FI` differences are handled by a normalized lookup key (`upper`, collapse spaces, unify `-`/`_` to space) plus an explicit `productAliases` config map.
2. **Cell classification** (in order):
   a. `classes` contains `totals` → `total`.
   b. Link `href` decodes to a JQL filter containing `status = <Name>` → that status name.
   c. Plain text header match against `firstRow` status names (case-insensitive).
   d. Fallback: positional (first non-total cell = Approved, second = Submitted) with a warning log.
3. **Count parsing**: integer from anchor text; empty/`-`/whitespace → `0`. Non-integer → row marked invalid, excluded from evaluation, warning emitted. If `cells` is shorter than expected or product name empty, skip row + warn.
4. **Invariant check**: `total` column should equal the sum of status columns (or at least `approved + submitted <= total`). If not, record a `dataQualityWarning` on the product but do not discard the row (workflow may contain statuses not displayed).
5. **Missing products**: a product present in the ordered config but absent from the response is treated as **unknown**, not as zero; it never satisfies a "submitted >= threshold" condition and never re-arms an existing notification.
6. **Response validation**: if `rows` is empty while `totalRows > 0`, or `filter.filterTitle` does not match the configured expected title, treat as a fetch failure (do not evaluate). If `totalRows > len(rows)`, log truncation warning (raise `numberToShow` or handle in config).

Normalized snapshot model:

```go
type ProductStats struct {
    Name      string // display name from config when matched, else raw
    Approved  int
    Submitted int
    Total     int
    Present   bool
    Warnings  []string
}

type Snapshot struct {
    FetchedAt time.Time
    Title     string
    Products  map[string]ProductStats // key = normalized product key
    RawOrder  []string                // board order (for debugging)
}
```

## A2. Interpreting the requirement: "email when just 3 submitted, 3 away from MRW, in the order that I will give you"

The sentence admits several readings. The two dimensions are clearly:

- **Distance**: position relative to MF-FI in the user-supplied ordered product list.
- **Count**: number of `Submitted` change requests for a product.

Options considered:

| # | Option | Rule | Pros | Cons |
|---|--------|------|------|------|
| O1 | **Distance-anchored count threshold** (recommended) | Notify when the product exactly `D` positions ahead of target (default `D=3`) has `submitted >= T` (default `T=3`). | Matches the literal words "3 submitted, 3 away". Simple, predictable email. | Silent on other distances; if product order shifts, alert meaning changes. |
| O2 | **Window scan** | For every product with `1 <= distance <= maxDistance` (default 3), notify when `submitted >= minSubmitted` (default 3). Email lists all qualifying with distance. | Catches "3 away" as a region; survives list reordering slightly better. | Can notify about distance 1 and 2 as well; more mail unless deduped per product. |
| O3 | **Aggregate ahead of target** | Sum `submitted` over all products with `distance >= 1` (or `1..maxDistance`) and notify when sum >= T. | Answers "is the queue about to flow to us". | Loses per-product identity; one noisy product triggers it. |
| O4 | **Target product milestone** | Notify when target product itself (`distance = 0`) reaches `submitted >= T`. | Simple "our stuff is queued" nudge. | Not "3 away"; answers a different question. |
| O5 | **Just-reached edge** | O1/O2 trigger only on crossing `submitted < T -> >= T` (not on every poll). | Avoids repeat noise. | Needs persisted state; still ambiguous about distance. |

**Recommended default**: O1 + O5 semantics, implemented as a configurable predicate so the user can switch to O2/O3/O4 without code changes:

```yaml
ccb:
  products:                 # ordered, earliest-approval -> latest; from user
    - Alpha
    - Beta
    - Gamma
    - Delta
    # ... user fills remaining products in approval order ...
    - MF-FI
  targetProduct: MF-FI     # matched via normalized name / alias; must exist exactly once
  productAliases: {}       # optional map raw-board-name -> config-name if labels differ
  rule:
    mode: distance_exact   # distance_exact | distance_window | aggregate_ahead | target_only
    distance: 3            # used by distance_exact (and maxDistance in distance_window)
    metric: submitted      # submitted | total | approved_plus_submitted
    comparator: gte        # gte | eq
    threshold: 3
    edgeTriggered: true    # notify only when predicate turns true (see A4)
    rearmBelow: 3          # must drop below this to re-arm; default threshold
    cooldown: 30m          # minimum time between notifications for same product+rule
    maxDistance: 3         # distance_window only
    minDistance: 1         # distance_window only; distance 0 handled by target_only
```

Distance definition:

```
index(product)  = position in config.products (0-based)
targetIndex     = index(targetProduct)
distance(p)     = targetIndex - index(p)   // positive: ahead of target in approval order
                                           // 0: target itself
                                           // negative: behind target (ignored)
```

Edge cases:

- `targetProduct` missing from `products` → fail fast at startup (config error), no polling.
- Duplicate entries in `products` → fail fast at startup.
- Product in `products` not returned by the board: present=false, does not qualify.
- Product returned by the board but not in `products`: ignored for rules, logged at debug; no distance.
- Aliases resolved before matching; if two config entries normalize to the same key → fail fast.
- `distance(p) < 0` is never evaluated for O1/O2 (those products follow target).
- `distance(p) == 0` is only used by `target_only`.

Qualifying predicate (default O1):

```
qualifies(p) := p.Present
             && distance(p) == rule.distance
             && compare(p.metric, rule.threshold)
```

Example with illustrative ordering `Alpha -> Beta -> Gamma -> Delta -> ... -> MF-FI` (distance of the product 3 before MF-FI is 3; the fixture snapshot has counts: Alpha 0/2, Beta 0/3, Gamma 0/3, Delta 1/2, MF-FI 0/2):

- If `rule.distance=3` and the distance-3 product is Beta: `submitted=3 >= 3` → qualifies; email says "Beta is 3 away from MF-FI with 3 submitted".
- Alpha (submitted 2) does not qualify because below threshold, regardless of distance.
- If the user later means "any product within 3 has 3 submitted", switch `mode: distance_window` — no code change.

Email content (never ambiguous):

- Subject: `[CCB] {Product} {distance} away from {Target}: {submitted} submitted` (for window mode: `[CCB] 2 products qualify near {Target}`).
- Body line per qualifying product: product name, config distance ("N positions before MF-FI in approval order"), approved / submitted / total counts, snapshot `FetchedAt` in IST, and link to the product's board filter if the href captured during parsing is available (otherwise the configured CCB dashboard URL).
- If multiple products qualify in the same transition, send one digest email, sorted by `distance ASC, submitted DESC, name ASC`.
- No email is sent for snapshots with zero newly qualifying products.

Metrics/metric naming are config-driven (`submitted`, `total`, `approved_plus_submitted`) so "3 submitted" can be redefined without touching the evaluator.

## A3. Polling schedule (dynamic intervals)

Two possible "target" definitions are supported; default is **time-to-deadline** with a **distance override**:

- **Deadline `T_cut`** (config): the CCB submission cut-off for the day/cycle (the dashboard JQL in the sample uses `"Submitted Date" <= "2026-12-17 12:05"`, so default cut-off is 12:05 IST, configurable, optionally multiple cut-offs per day).
- **Distance override**: if any product is already at/near the target (e.g., `distance <= nearDistance` or the notification predicate is true), use the `TARGET` interval even if far from `T_cut`.

Interval phases (config table; defaults shown):

| Phase | Condition (time remaining until next `T_cut`) | Interval |
|-------|-----------------------------------------------|----------|
| `EARLY` | `> 3h` | 60 min |
| `MID` | `1h < t <= 3h` | 30 min |
| `NEAR` | `15m < t <= 1h` | 15 min |
| `TARGET` | `t <= 15m` OR qualifying condition true | 2 min (config `1m` allowed) |
| `AFTER` | `0 <= t_after <= 30m` (grace after cut-off, catches final numbers) | 5 min |
| `IDLE` | outside active window / after cycle done | sleep until next cycle start |

Exact config:

```yaml
schedule:
  timezone: Asia/Kolkata
  activeWindow: ["09:00", "23:59"]  # no polls outside; avoids overnight tight loops
  cutoffs: ["12:05"]                # one or more per day; next cutoff drives phases
  phases:
    - {name: EARLY,  untilMinutesBefore: 180, interval: 60m}
    - {name: MID,    untilMinutesBefore: 60,  interval: 30m}
    - {name: NEAR,   untilMinutesBefore: 15,  interval: 15m}
    - {name: TARGET, untilMinutesBefore: 0,   interval: 2m}
    - {name: AFTER,  untilMinutesAfter: 30,   interval: 5m}
  distanceOverrides:
    nearDistance: 3        # any product at distance <= 3 forces NEAR at minimum
    qualifyingForcesTarget: true
  minInterval: 60s         # hard floor never violated
  jitter: 15s              # random 0..jitter added to each sleep
  maxConsecutiveFailures: 5
```

State machine:

```
States: IDLE -> EARLY -> MID -> NEAR -> TARGET -> AFTER -> IDLE (next cycle)
Backoff overlay: any active phase -> BACKOFF -> (re-enter computed phase on success)

Transitions:
IDLE --(now within activeWindow AND cycle not finished)--> computedPhase(now)
IDLE --(outside active window)--> sleep until next activeWindow start (for next cutoff day)
EARLY/MID/NEAR/TARGET/AFTER --(poll completes ok)--> computedPhase(now)   // recompute from clock + overrides
<any active phase> --(poll fails)--> BACKOFF(failures+1)
BACKOFF --(timer elapses)--> retry poll in BACKOFF; on success -> computedPhase(now)
BACKOFF --(failures >= maxConsecutiveFailures)--> DEGRADED (log + optional alert email once per cycle; keep retrying at backoff cap)
AFTER --(now > cutoff + grace)--> IDLE (cycle finished)
New day / new cutoff: clear per-cycle "notified" state when cycleStart changes; reset failures; go IDLE -> phase
```

Phase computation pseudocode:

```go
func nextDelay(now time.Time, cfg Config, eval EvalResult) time.Duration {
    if !inActiveWindow(now) { return untilNextWindow(now) }
    d := untilNextCutoff(now) // time to the next cutoff from config
    if d < 0 {
        if -d <= cfg.AfterGrace { return cfg.AfterInterval }
        return untilNextActiveWindowOrCutoff(now)
    }
    phase := phaseFor(d, cfg.Phases)
    if eval.Qualifying && cfg.QualifyingForcesTarget { phase = TARGET }
    if eval.AnyDistance <= cfg.NearDistance && phase == EARLY || phase == MID {
        phase = min(phase, NEAR) // never slower than NEAR once close
    }
    return clamp(phase.Interval + randJitter(), cfg.MinInterval)
}
```

No-tight-loop guarantees:

1. **Hard floor** `minInterval` (60s) enforced after jitter and after error handling; no path sleeps 0.
2. **Single-flight**: a poll tick is skipped if the previous HTTP request is still in flight (context timeout e.g. 20s, matching `timeout=20` in the sample response).
3. **Monotonic scheduling**: compute sleep from monotonic clock; ignore sub-second drift; if clock jumps backward, recompute from wall clock and wait at least `minInterval`.
4. **No retry storm**: errors always go through backoff; never immediate retry.
5. **Single cycle boundary**: after `cutoff + grace`, sleep to the next day's `activeWindow` start — no polling at night.
6. **Context cancellation**: `SIGINT`/`SIGTERM` cancels the sleep timer and exits cleanly, flushing state.

## A4. Dedup / notification-once behavior

Goal: notify on *change*, not on every poll, while still being able to alert again if the situation genuinely recurs.

Per-product notification condition signature:

```
sig(p) = hash(rule.mode, rule.distance, rule.metric, rule.threshold, productKey)
```

State persisted between polls (file, atomic write temp+rename; e.g. `state/ccb_state.json`):

```json
{
  "cycleDate": "2026-12-16",
  "lastSnapshotAt": "2026-12-16T11:40:00+05:30",
  "lastSnapshotHash": "...",
  "products": {
    "business support app": {
      "lastNotifiedAt": "2026-12-16T10:10:00+05:30",
      "lastSig": "d3-m3-s3",
      "wasQualifying": true,
      "lastSubmitted": 3
    }
  },
  "lastStatus": "EARLY",
  "consecutiveFailures": 0
}
```

Rules:

1. **Edge-triggered (default `edgeTriggered: true`)**:
   - Transition `wasQualifying=false -> qualifies=true` AND `now - lastNotifiedAt >= cooldown` → send notification; set `wasQualifying=true`, `lastNotifiedAt=now`.
   - Still qualified on subsequent polls → no email (unless `repeatWhileQualified` config is true, with `repeatEvery` e.g. 60m).
   - Re-arm: when `qualifies=false` (e.g., submitted dropped to 0 after approval, or product moved) set `wasQualifying=false`. Optional hysteresis: re-arm only when `metric < rearmBelow` to avoid flapping around the threshold. Default `rearmBelow = threshold` (i.e. any drop below threshold re-arms), configurable to `threshold - 1` or `0` for stricter arming.
2. **Once per cycle**: optionally `oncePerCycle: true` (default false) — after notifying a product in a cycle, never notify it again that day even if it re-arms. Cycle boundary = `cycleDate` changes (IST midnight) or the configured cutoff rolls over.
3. **State-change guard**: if the snapshot is byte-for-byte equivalent to the previous normalized snapshot (ignoring `FetchedAt`), evaluation is a no-op for notifications (no risk of flapping on identical data).
4. **Fetch failure**: do not update state, do not notify, do not re-arm. Keep last known state.
5. **Crash safety**: write state atomically after sending email; if email send fails, do not mark notified, retry email (or mark pending) on next cycle. Use an idempotency token in state to avoid double-send if crash happens between send and state write (best-effort: log `emailSentAt` before state write; on restart within cooldown, suppress).
6. **Config change invalidation**: when `sig(p)` changes (e.g., user changes threshold 3 -> 4), treat as new condition (reset `wasQualifying`), but respect cooldown.

Email send contract (from `captured sample` sample): POST JSON with header `x-api-key` and `Content-Type: application/json`; `docType`, `jsonPayload.sequenceNumber`, `matchAccount`, `toEmailAddress`, `statementDate`, `fileName`, `customerName`, `schemeName`, `oneTimePassword` are placeholders in the sample. For this feature, map: `toEmailAddress` = config recipient, `statementDate` = run date, `fileName` = stable ID like `ccb_<date>_<sig>_<seq>`, and put the actual alert subject/body in configured template fields. Secrets and recipient come from config/env only — never logged.

Error/backoff policy:

- HTTP non-2xx, timeout, TLS/DNS errors, invalid JSON, HTML error page (login redirect), unexpected schema → all count as fetch failures.
- Do **not** retry non-idempotent email POST blindly; retry only idempotent GET for dashboard. For email, follow the notification API's own semantics; on ambiguous outcome log and suppress duplicate within cooldown.
- Backoff schedule: `min(base * 2^(failures-1), maxBackoff)` with `base=1m`, `maxBackoff=15m`, jitter ±10%. On success: reset failures, re-enter computed phase (not necessarily the backoff-delayed phase).
- On `maxConsecutiveFailures`: emit one DEGRADED log/alert per cycle (optional email to ops recipient); keep retrying at cap until success or cycle end.
- Auth failures (401/403) should be distinguishable: log clear "credentials expired" and continue backoff, not spin.

## A5. Batch mode & packaging

- `ccb-notifier` runs as a long-lived process (one goroutine for scheduler; one worker for HTTP; state file lock to prevent two instances). Optionally expose `--once` for cron-style use: does one fetch/evaluate and exits (the polling state machine is then externalized to cron).
- In batch/cron mode, `--once` still honors persisted dedup state and writes the same state file.
- Observability: structured logs with fields `phase`, `delay`, `fetchedAt`, `productsEvaluated`, `qualifying`, `notified`, `failures`; counters for poll duration and HTTP status.

---

# B. Daily UAT Checker (one-shot CLI)

Invocation: `uat-check` (flags: `--now`, `--config`, `--output`, `--dry-run`). Runs once daily ~16:00–17:00 IST; no daemon, no state required (idempotent per day). Exit codes: `0` success (even if issues found), `2` config/usage error, `3` board fetch/parse failure, `4` partial success (board ok, some per-issue fetches failed; dashboard still written).

## B1. Date-window function

Definitions (all dates in `Asia/Kolkata`, normalized to date-only `YYYY-MM-DD`):

- `today` = calendar date of `now` in IST.
- `tomorrow` = `today + 1 day`.
- Weekend = Saturday, Sunday; optional configured `holidays` list of dates (YYYY-MM-DD).

Rule:

```
func LookaheadWindow(today time.Time, holidays []Date) (start, end Date) {
    start = today + 1 day
    switch weekday(today) {
    case Friday:
        end = today + 3 days          // Sat, Sun, Mon
    case Saturday:
        end = today + 2 days          // Sun, Mon (defensive; CLI normally not run)
    case Sunday:
        end = today + 1 day           // Mon
    default:                          // Mon, Tue, Wed, Thu
        end = today + 1 day           // tomorrow (Thursday -> Friday included)
    }
    // Optional holiday extension (configurable, default off):
    // while end is a holiday/weekend, extend end to next working day
    for holidayExtension && isHolidayOrWeekend(end) {
        end = end + 1 day
    }
    return start, end
}
```

Membership: `inWindow(d) := start <= d && d <= end` (inclusive on both ends).

Examples:

| Run today | Window (inclusive) | Dashboard labels |
|-----------|--------------------|------------------|
| Mon | Tue | "Tomorrow (Tue)" |
| Tue | Wed | "Tomorrow (Wed)" |
| Wed | Thu | "Tomorrow (Thu)" |
| **Thu** | **Fri** | "Tomorrow (Fri)" — Thursday's tomorrow is Friday |
| **Fri** | **Sat..Mon** | "Tomorrow (Sat)", "Sun", "Mon" — weekend + Monday included |
| Sat (defensive) | Sun..Mon | "Tomorrow (Sun)", "Mon" |
| Sun (defensive) | Mon | "Tomorrow (Mon)" |

Note: the "tomorrow = Friday when today is Thursday" case is simply `today+1` under the default branch; it is listed explicitly in tests to lock the behavior. Date comparisons are date-only — time of day on the effective UAT date is ignored (an effective date of today at 10:00 is "today", not "passed"). Year/month boundaries use Go `AddDate(0,0,n)` semantics (calendar-day addition, not 24h durations).

## B2. Board fetch and issue extraction

Source (from sample):

```
GET /rest/greenhopper/1.0/xboard/plan/backlog/data.json
    ?rapidViewId=88&selectedProjectKey=MRW&issueLimit=100&_=<ts>
```

(No `activeQuickFilters=95`; use the full board so all MRW issues are included.)

Parsed model per board issue:

- `key` (string) — identity; dedupe map by key.
- `summary` (string) — may be absent on some board cards; if missing, retrieve from per-issue response **only for In Development issues** (we fetch those anyway); for InfoSec / UAT Sign-Off rows without summary, display `— (summary not loaded)` and still link to Jira.
- **Status resolution** (in priority order):
  1. `extraFields[]` entry with `id == "status"`: `statusEntry.name` if present, else `text`.
  2. `entityData.statuses[statusId].statusName` (or `.status.name`) — the sample board has a top-level `entityData.statuses` map keyed by status id (`10208` IN UAT, `10209` InfoSec, `10202` In Development, `10213` UAT Wait, etc.).
  3. `issue.status.name` if the shape ever changes.
  4. If none resolve: status = `Unknown`, row logged as a warning and listed in an "Unclassified" section (not silently dropped).
- **Exact status matching**: compare trimmed status name to configured constants: `In Development`, `InfoSec`, `UAT Sign-Off`. Default is exact, case-sensitive after trim (Jira names are stable); a config flag `caseInsensitiveStatus: false` is available if needed. Do not use substring matching (e.g., "IN UAT" or "UAT Wait" must **not** match "UAT Sign-Off").
- **Completeness**: if `len(issues) >= issueLimit`, log a truncation warning and surface it as a dashboard banner ("board may be truncated at issueLimit"); optionally raise `issueLimit` via config. Do not attempt pagination unless the endpoint supports it (sample says `supportsPages: false`), so config should set a limit above expected project size.

Issue categories are derived from board data only, except In Development which additionally gets per-issue data:

| Board status | Per-issue fetch? | Categories built |
|--------------|------------------|------------------|
| `In Development` | **Yes, one call per issue** | UAT Miss, At Risk (today), UAT Window, No UAT Date |
| `InfoSec` | **No** | InfoSec table (board fields only) |
| `UAT Sign-Off` | **No** | UAT Sign-Off table (board fields only) |
| anything else | **No** | ignored |

Hard rule: **only status exactly `In Development` triggers a per-Jira call.** This bounds API usage to the number of active dev issues and avoids fetching dates for InfoSec/UAT Sign-Off rows. Per-issue concurrency is capped (default 4) with a timeout per request (20s) and no retry storm (max 1 retry with 1s backoff for 5xx/network; 4xx is not retried).

Per-issue response (as specified; fields found under `fields` map in Jira issue JSON, or equivalent):

- `customfield_90415` — **Planned UAT Date**
- `customfield_90416` — **Amended UAT Date**

(Fetch full field values: `GET /rest/api/2/issue/{key}?fields=summary,status,customfield_90415,customfield_90416` — endpoint is configurable; the exact REST wrapper is out of scope here and no network call is made in this design.)

## B3. Effective UAT date

```
effectiveDate(issue) = amendedDate, if amendedDate is valid
                     = plannedDate, if plannedDate is valid
                     = none (No UAT Date category), otherwise
```

Validation/parsing rules:

1. Accepted value shapes:
   - `null` / missing / empty string → invalid.
   - Jira date string `YYYY-MM-DD` → date.
   - Jira date-time string `YYYY-MM-DDTHH:MM:SS.sss+0530` or `YYYY-MM-DD HH:MM` → take calendar date in IST.
   - Jira display format seen in the sample table (`16/Dec/26`, with optional time) → parse with layout `02/Jan/06`.
   - Epoch milliseconds (number or numeric string, typical for Jira date pickers) → convert to IST date.
   - Object with `.value` / `.date` → unwrap then parse.
2. If **amended is present but invalid**: fall back to planned (if valid) and attach a data-quality flag `invalidAmended=true`, shown as a warning badge next to the effective date.
3. If **planned is present but invalid**: treat planned as missing; flag `invalidPlanned=true`.
4. If both missing/invalid: category `No UAT Date` (In Development but no usable date); it is **not** counted as a miss (we cannot prove a miss) and gets its own section with a warning label.
5. Precedence is unconditional on which date is later: amended always wins when valid (even if earlier than planned; that is generally exactly why it was amended and makes the miss more urgent).
6. Timezone: interpret date-only values as calendar dates with no timezone shift; date-times converted to IST then truncated to date. Never use `time.Now().Add(24h)` for day math.

Derived fields:

- `deltaDays = effectiveDate - today` (integer, calendar days): negative = overdue by N days, 0 = today, positive = in N days.
- `label`: human-friendly date + relative marker (`"Thu 17 Dec 2026 (tomorrow)"`, `"Fri 18 Dec 2026"`).
- `source`: `Amended` / `Planned` / `None`, plus flags for invalid, so the dashboard can show which field drove the decision.

## B4. Categories, labels, sorting

Computed in this priority order over In Development issues (each issue lands in exactly one category):

1. **UAT Miss** — `In Development` AND effectiveDate valid AND `effectiveDate < today` (`deltaDays <= -1`).
   - Dashboard label: `UAT Miss` (red) with sub-label `Overdue by N day(s)`.
   - Meaning: effective UAT date already passed while the issue is still In Development.
2. **At Risk — UAT Today** (a.k.a. "going to be UAT miss") — `In Development` AND effectiveDate == today (`deltaDays == 0`).
   - Dashboard label: `At Risk — UAT Due Today` (orange). This is the "about to become a miss" bucket; configurable to merge into UAT Window (`includeTodayInWindow`) but default is its own section so it is not buried.
3. **UAT Window** (UAT tomorrow / weekend+Mon) — `In Development` AND effectiveDate in `[windowStart, windowEnd]` (`deltaDays >= 1`).
   - Dashboard label: `UAT Window` with per-row day badge: `Tomorrow (Fri)`, `Sat`, `Sun`, `Mon` derived from the date; on Friday runs the section covers Sat/Sun/Mon and each row shows which day.
   - Thursday runs naturally show `Tomorrow (Fri)`.
4. **No UAT Date** — `In Development` AND effectiveDate invalid/missing.
   - Dashboard label: `No UAT Date` (grey/warning), with reason (`planned missing`, `amended invalid, planned used?` — note: if planned is valid, the issue is categorized by planned date and only flagged; this bucket is only when neither is valid).
5. **InfoSec** — board status exactly `InfoSec`. Board data only; **no per-issue call**, so date columns show `Not checked` and filtering/sorting uses board fields only.
6. **UAT Sign-Off** — board status exactly `UAT Sign-Off`. Board data only; **no per-issue call**; same "Not checked" date treatment.
7. **Unclassified** (defensive, configurable off if noise) — board rows whose status did not resolve or per-issue fetch failed so classification is unknown. For a failed per-issue fetch on an In Development issue, list under `In Development — Fetch Failed` (warning), never drop.

Sorting within each section:

- **UAT Miss**: `effectiveDate ASC` (oldest / most overdue first) → `deltaDays ASC` → `key ASC` (numeric key suffix aware, e.g., MRW-99 before MRW-100).
- **At Risk (today)**: `key ASC`, then `summary ASC`.
- **UAT Window**: `effectiveDate ASC` (tomorrow first, then subsequent days) → `key ASC`.
- **No UAT Date**: `key ASC`.
- **InfoSec** and **UAT Sign-Off**: board rank order (as returned by the board, which is the user's priority order) with config `sortBy: boardRank` default; fallback `key ASC`. Document that rank is not shown as a column but determines row order.
- **Effective source tie-break**: amended-before-planned not needed for order; shown as a column badge.

Counts shown in summary cards: total In Development fetched, UAT Miss count, At Risk count, UAT Window count, No UAT Date count, InfoSec count, UAT Sign-Off count, per-issue fetch failures count, board truncation warning.

## B5. HTML dashboard layout

Output: single self-contained HTML file (inline CSS, no external JS/CDN), path config `reports/uat-<YYYY-MM-DD>.html` (and optional `latest.html` copy). UTC/IST timestamp in header. All text escaped; links open Jira in new tab with `rel="noopener noreferrer"`.

Header:

- Title: `MRW Daily UAT Checker`
- Run timestamp: `Wed 16 Dec 2026, 16:30 IST`
- Lookahead window: `Tomorrow: Thu 17 Dec 2026` or for Friday: `Window: Sat 17 Dec 2026 – Mon 19 Dec 2026`
- Truncation/fetch warnings banner if any.

Summary cards (top): Miss (red), At Risk Today (orange), UAT Window (blue), No UAT Date (grey), InfoSec (slate), UAT Sign-Off (green).

Section tables:

### 1) UAT Miss / At Risk / UAT Window — In Development (per-issue data available)

| Column | Content | Notes |
|--------|---------|-------|
| Key | `MRW-931` linked to `https://tracker.example.test/browse/MRW-931` | link target = configured Jira base URL |
| Summary | board summary (or fetched summary if board lacked it); truncate visually with title attr | escaped |
| Status | `In Development` lozenge | from board |
| Planned UAT | `customfield_90415` normalized date or `—` | raw invalid value flagged |
| Amended UAT | `customfield_90416` normalized date or `—` | invalid flagged with ⚠ |
| Effective UAT | normalized date + `(Amended)`/`(Planned)` badge | bold when amended |
| Delta | `Overdue 4d` / `Due today` / `Tomorrow` / `In 3d` / `—` | computed from effective date |
| Jira | explicit `Open in Jira` link | always present; key is also a link |

### 2) No UAT Date (In Development, no valid date)

Columns: Key (link) | Summary | Status | Planned UAT (raw/invalid) | Amended UAT (raw/invalid) | Effective UAT (`—`) | Jira link.

### 3) InfoSec (board data only — no per-issue fetch)

Columns: Key (link) | Summary (or `—`) | Status (`InfoSec`) | Jira link.
Footer note in section: `Status-only view: per-issue UAT dates were not fetched because these issues are not In Development.` Do **not** display fake/empty Planned/Amended columns that imply dates were checked; if columns are kept for visual alignment they must read `Not checked`.

### 4) UAT Sign-Off (board data only — no per-issue fetch)

Same columns and note as InfoSec, status `UAT Sign-Off`.

Empty states: each section renders a short `None` row when empty (e.g., "No UAT misses 🎉").

Accessibility/UX: semantic `<table>` with `<th scope="col">`, status conveyed by text as well as color (color-blind safe), sticky header optional, responsive horizontal scroll, print-friendly CSS (the report may be printed/emailed).

## B6. Per-issue failure handling

- Fetch failures for In Development issues are collected as `{key, errorKind, message}`. Those issues appear in an `In Development — Fetch Failed` warning section with Key/Summary/Status/Jira link and error, and the CLI exits with code `4` if any occurred (dashboard still generated).
- Board-level fetch/parse failure → no dashboard (or an error HTML page with timestamp and reason) and exit code `3`; never overwrite the last good report silently — write to `reports/uat-<date>.error.html` or fail before writing.
- No retries for 4xx; one retry for timeout/5xx; total run should have an overall deadline (e.g., 5 minutes) so the daily job cannot hang.

## B7. Test fixtures and verification (no network)

- Use the captured JSON fragments in `sanitized capture sample` as golden fixtures: CCB dashboard rows (Alpha 0/2, Beta 0/3, Gamma 0/3, Delta 1/2, MF-FI 0/2), board issues including `statusId` -> `entityData.statuses` resolution and missing summaries, and the issue fragment shape.
- Table-driven unit tests for: window function (all 7 weekdays + year boundary + holiday option), date parser (all accepted formats, invalid amended fallback), threshold predicate for each rule mode, state machine transitions (phase boundaries at 180/60/15/0/30 min, distance overrides, backoff, cycle reset), dedup transitions (false→true→stay→false→true), and HTML escaping.
- The real per-issue custom-field response shape should be captured once and saved as a fixture before implementing parsing; until then, the parser is written against a synthetic fixture matching `captured sample` conventions and the documented `customfield_90415` / `customfield_90416` fields.
