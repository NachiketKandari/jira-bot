# Jira API Contract (from captured browser traffic)

Source: `sanitized capture sample` (captured 2026-12-16). This document is derived purely from the text dump; no live Jira requests were made. Secret values from the capture are intentionally not copied; placeholders are used.

## 1. Base URL, auth, headers, cookies

- **Base URL:** `https://tracker.example.test`
- **Server type:** Jira Server/Data Center style (Seraph session auth, REST paths below, `/secure/...!default.jspa` endpoints).
- **Observed authentication mechanism:** cookie/session based. No `Authorization` or bearer token header was present in any capture. Sensitive cookies/tokens are required for real calls; keep them in config/env, never in source. Cookie auth remains the default in code; `jiralog` can optionally fall back to a locally saved token sent as `Authorization` if the cookie is empty (`internal/tokenstore`).

### Headers observed in requests

| Header | Where observed | Notes |
|---|---|---|
| `Cookie` | all requests | Session + XSRF + analytics cookies (see names below) |
| `x-requested-with: XMLHttpRequest` | all captured XHRs | AJAX marker |
| `Accept` / `accept-encoding` / `accept-language` | all | `application/json, text/javascript, */*; q=0.01` for JSON XHRs; `*/*` for per-issue/issueTable |
| `Referer` | all | Dashboard / board / browse / issue-search page that issued the XHR |
| `Origin: https://tracker.example.test` | POST/DELETE requests | CSRF/origin check |
| `Content-Type` | POST requests | `application/json` (greenhopper, timetracker save); `application/x-www-form-urlencoded; charset=UTF-8` (issueTable) |
| `x-atlassian-token: no-check` | issueTable, per-issue, timetracker | Jira XSRF header convention |
| `x-atlassian-greenhopper-gadget: false` | greenhopper backlog | GreenHopper AJAX header |
| `x-ausername: <user-id>` | greenhopper request (also response header on many responses) | Account/user identifier, not a secret by itself |
| `x-sitemesh-off: true` | per-issue AjaxIssueAction | Disables SiteMesh wrapping |
| `__amdmodulename` (response header) | issueTable response | `jira/issue/utils/xsrf-token-header` |

### Cookie names observed (values omitted)

- Session/auth: `JSESSIONID`, `seraph.rememberme.cookie`, `Altejira`
- CSRF: `atlassian.xsrf.token` (also appears as `atl_token` inside some JSON/HTML responses; do not copy)
- Analytics/third-party (not needed for API logic): `AMCV_D5E34727629861B60A495EC6%40AdobeOrg`, `_ga`, `_clck`, `_uetvid`, `_hjSessionUser_1649694`, `_gcl_au`, `_ga_2KB04WCCC2`
- Request header `Cookie: JSESSIONID=<session-id>; seraph.rememberme.cookie=<remember-me>; atlassian.xsrf.token=<xsrf-token>; Altejira=<session-token>` (placeholder form; add analytics cookies only if mimicking a browser).

### Response headers of note

`x-anodeid`, `x-arequestid`, `x-asessionid`, `x-ausername`, `x-seraph-loginreason: OK`, `content-type: application/json;charset=UTF-8`, `cache-control: no-cache, no-store, no-transform` (per-issue: `no-cache, no-store, must-revalidate` + `expires: Thu, 01 Jan 1970 00:00:00 GMT`), `server-timing`, HSTS/security headers. Present on all: `vary`, `transfer-encoding: chunked`, gzip encoding.

---

## 2. CCB dashboard endpoint

### Request

- **Method:** `GET`
- **Path:** `/rest/gadget/1.0/twodimensionalfilterstats/generate`
- **Query parameters (exact observed names/values):**
  - `filterId=filter-15046`
  - `xstattype=statuses`
  - `ystattype=customfield_11423` (Product)
  - `sortDirection=desc`
  - `sortBy=total`
  - `numberToShow=50`
  - `_=<epochMillis>` (cache-buster, e.g. captured `1797431779162`; see section 8)
- **Referer observed:** `https://tracker.example.test/secure/Dashboard.jspa?selectPageId=13304`
- **Accept observed:** `application/json, text/javascript, */*; q=0.01`
- **Response content type:** `application/json;charset=UTF-8`

### Response JSON shape

```json
{
  "filter": {
    "filterTitle": "Example_Dashboard",
    "filterUrl": "https://tracker.example.test/issues/?filter=15046",
    "empty": false
  },
  "xHeading": "Status",
  "yHeading": "Product",
  "totalRows": 13,
  "firstRow": { "cells": [ { "markup": "..." }, { "markup": "..." }, { "markup": "T:" } ] },
  "rows": [
    { "cells": [ { "markup": "Product name" }, { "markup": "Approved HTML" }, { "markup": "Submitted HTML" }, { "markup": "Total HTML", "classes": ["totals"] } ] }
  ]
}
```

### Column mapping

- `firstRow.cells` has 3 cells and labels the three value columns (the y-axis product column has no firstRow cell):
  - `firstRow.cells[0].markup` -> `Approved` (status lozenge HTML; visible text `Approved`)
  - `firstRow.cells[1].markup` -> `Submitted` (status lozenge HTML; visible text `Submitted`)
  - `firstRow.cells[2].markup` -> `T:` (total column)
- Each `rows[].cells` entry has 4 cells aligned as:
  1. `cells[0]` = **Product name** (plain text; includes leading/trailing whitespace/newlines, e.g. `"    Alpha\n"` -> trim)
  2. `cells[1]` = **Approved** count cell (HTML anchor)
  3. `cells[2]` = **Submitted** count cell (HTML anchor)
  4. `cells[3]` = **Total** count cell (HTML anchor; has `classes: ["totals"]`)

### Product rows vs total row

- In the capture `rows` has 14 entries: **13 product rows** followed by **1 trailing total row**. `totalRows` is `13`, i.e. it matches the product-row count, not `len(rows)`.
- **Total row identification (robust):**
  - `cells[0].markup` is `"Total Unique Issues:"` (trimmed), and `cells[0].classes` contains `"totals"`.
  - In the total row all four cells also carry `classes: ["totals"]`.
- Do **not** identify the total row solely by `cells[3].classes` containing `"totals"`: every product row's Total cell has `classes: ["totals"]` too. Use `cells[0]`.
- All other rows are product rows. Their product cell has no `classes`; product name is `cells[0].markup` trimmed.

### Extracting counts from HTML markup

Observed cell markup format (product and total rows alike):

```html
<a href='https://tracker.example.test/issues/?jql=...AND+Product+%3D+Alpha+AND+status+%3D+Approved'>2</a>
```

- The number is the **visible anchor text**, e.g. `2`. Extract with an HTML parser (preferred) or a narrow regex such as `>([0-9]+)</a>` / locating the text inside the `<a ...>` element.
- Do **not** scan all digits in the `markup` string: the `href` JQL contains other numbers (e.g. project id, filter id, dates like `2026-12-17 12:05`, product text, etc.) that are not the count.
- Handle zero as `0`; observed sample includes `0`.

### Sample observed values (capture date 2026-12-16)

| Product (trimmed) | Approved | Submitted | Total |
|---|---:|---:|---:|
| Alpha | 2 | 4 | 6 |
| Product B | 0 | 4 | 4 |
| Beta | 0 | 3 | 3 |
| Gamma | 0 | 3 | 3 |
| Delta | 1 | 2 | 3 |
| Product F | 0 | 3 | 3 |
| Product G | 2 | 0 | 2 |
| Product H | 0 | 2 | 2 |
| MF-FI | 0 | 2 | 2 |
| Product J | 0 | 2 | 2 |
| Product K | 0 | 1 | 1 |
| Product L | 0 | 1 | 1 |
| Product M | 1 | 0 | 1 |
| **Total Unique Issues:** (total row) | **6** | **27** | **33** |

---

## 3. GreenHopper board/backlog endpoint ("My Issues check" and "Team A check")

### Request

- **Method:** `GET`
- **Path (both):** `/rest/greenhopper/1.0/xboard/plan/backlog/data.json`
- **My Issues check URL query:**
  - `rapidViewId=88`
  - `activeQuickFilters=95`
  - `selectedProjectKey=MRW`
  - `issueLimit=100`
  - `_=<epochMillis>` (captured `1797431877866`)
- **Team A check URL query:**
  - `rapidViewId=88`
  - `selectedProjectKey=MRW`
  - `issueLimit=100`
  - `_=<epochMillis>` (captured `1797432947442`)
- **Difference:** the "My Issues check" request includes `activeQuickFilters=95`; the "Team A check" URL omits it. Everything else (path, rapidViewId, selectedProjectKey, issueLimit) is identical.
- **Headers:** same cookie/XHR headers as section 1, plus `x-atlassian-greenhopper-gadget: false`, `x-ausername: <user-id>`, `content-type: application/json`. Referer observed: `https://tracker.example.test/secure/RapidBoard.jspa?rapidView=88&projectKey=MRW&view=planning.nodetail&quickFilter=95&issueLimit=100`.
- **Capture note:** the full response body shown is for **My Issues check** (with `activeQuickFilters=95`). The text dump only provides the Team A check URL and states its response has a similar structure. Do not assume the same issue count/contents for Team A without a real response.

### Response shape (My Issues check capture)

Top-level fields observed:

- `issues`: array of issue objects (**168 issues** in this capture)
- `entityData`: object with:
  - `statuses`: map of string statusId -> status metadata
  - `priorities`: map priorityId -> `{priorityName, priorityUrl}`
  - `types`: map typeId -> `{typeUrl, typeName}` (captured `10001 -> Story`)
  - `epics`: map epicId -> `{epicField: {id:"customfield_10104", label:"Epic", editable:false, renderer:"epiclink", epicKey, epicColor, text}}`
- `rankCustomFieldId`: `10107`
- `sprints`: array; captured one active sprint example: `{id:1497, sequence:1497, rapidViewId:88, name:"Sprint 1", state:"ACTIVE", startDate, endDate, issuesIds:[...]}`
- `supportsPages`: `false`
- `projects`: `[{id:10407, key:"MRW", name:"Example Project"}]`
- `canManageSprints`, `canCreateIssue`, `versionData`, `hasBulkChangePermission`, `issueArchivingEnabled`, `emptyFilterBoard`, `cardColorStrategy`
- Note: `issueLimit=100` was sent, but the response contained **168** issues. Do not silently truncate to 100 based on the query parameter.

### `issues[]` fields

Always present on every one of the 168 captured issues:

- `id` (number, Jira issue id)
- `key` (e.g. `MRW-769`)
- `hidden` (boolean)
- `done` (boolean; all 168 captured were `false`)
- `hasCustomUserAvatar` (boolean)
- `estimateStatisticRequired` (boolean; all captured `false`)
- `statusId` (string; **present on all 168**, including hidden issues)

Conditionally present:

- `typeId` (e.g. `"10001"`)
- `summary` (string; e.g. `"Example Project - OTP implementation logging "`)
- `priorityId` (e.g. `"2"`, `"3"`, `"10000"`)
- `assignee` (user id string, e.g. `"user-1"`)
- `assigneeName` (display name string)
- `avatarUrl`
- `epicId` (string id) and `epic` (epic key, e.g. `"EPIC-1"`)
- `estimateStatistic`: `{ "statFieldId": "customfield_10110", "statFieldValue": { "value": <number>, "text": "<number>" } }`, or `statFieldValue: {}` when unset; occasionally whole `estimateStatistic` absent
- `fixVersions`: array (empty `[]` in capture)
- `projectId`: number (captured `10407`)
- `extraFields`: array of field objects (observed **only on visible/`hidden:false` issues**; absent on hidden issues)

Hidden vs visible issues (capture counts):

- `hidden: true`: 147 issues. These lack `summary`, `typeId`, `priorityId`, `assignee`, `assigneeName`, `avatarUrl`, and `extraFields`. They still have `id`, `key`, `hidden`, `done`, `statusId`, etc.
- `hidden: false`: 21 issues. These include `summary` + `extraFields` (all 21 in capture).
- Implication: **do not derive status or Delivery Team from `extraFields` for the full issue list**; hidden issues do not carry `extraFields`.

### `extraFields` entries (when present)

Each entry is an object with `id`, `label`, `editable`, `renderer`, and value fields. Observed:

- `customfield_10401`, label `"Delivery Team"`, renderer `"html"`, values include `MF New` and `MF` (operator-facing alias can map `MF` to `MF Legacy`).
- `customfield_10409`, label `"Request Category"`, renderer `"html"`, values include `"Technical Improvements"` or `""` (empty).
- `status`, label `"Status"`, renderer `"status"`, `text` e.g. `"IN UAT"`, `statusEntry`: `{id, name, description, iconUrl, statusCategory:{id,key,colorName}}`.

Caveat for filtered board views: `Delivery Team` is only exposed in `extraFields` on `hidden:false` issues in this capture. If you need Delivery Team for hidden issues, the backlog response alone is insufficient; the per-issue endpoint (section 4) exposes `customfield_10401` in its Details HTML. Also, the mapping `activeQuickFilters=95 -> "My Issues"` is inferred from capture context; the response payload does not label quick filters. Hidden issues are skipped when an only-my-issues/quick-filter view is active.

### Determining an issue's status reliably

1. Read `issue.statusId` (string) — available on every issue, hidden or visible.
2. Look it up in `entityData.statuses[issue.statusId]`.
3. Use `entityData.statuses[statusId].statusName` (also `.status.name`). This is authoritative and matches `extraFields[status].statusEntry.name` on visible issues.
4. If an entry is missing (not observed in capture), fall back to `extraFields` status text if present, otherwise treat as unknown; do not infer from `done`.

### Status IDs/names observed in `entityData.statuses`

All 12 entries present in the capture; all 168 issues' `statusId` values resolve to one of these:

| statusId | statusName | statusCategory (id/key/colorName) |
|---|---|---|
| `10106` | Done | 3 / done / success |
| `10200` | Accepted | 2 / new / default |
| `10201` | Confirmed Reject | 3 / done / success |
| `10202` | In Development | 4 / indeterminate / inprogress |
| `10203` | In Testing | 4 / indeterminate / inprogress |
| `10204` | New | 2 / new / default |
| `10205` | Rejected | 4 / indeterminate / inprogress |
| `10206` | Dev Hold | 2 / new / default |
| `10208` | IN UAT | 4 / indeterminate / inprogress |
| `10209` | InfoSec | 4 / indeterminate / inprogress |
| `10212` | UAT Sign-Off | 4 / indeterminate / inprogress |
| `10213` | UAT Wait | 4 / indeterminate / inprogress |

Captured ID gaps (not present): `10207`, `10210`, `10211`. Status names are case-sensitive as shown (e.g. `IN UAT`, `In Development`).

---

## 4. Per-Jira endpoint (issue detail / custom fields)

### Request

- **Method:** `GET`
- **Path:** `/secure/AjaxIssueAction!default.jspa`
- **Query parameters:**
  - `issueKey=<ISSUE-KEY>` (captured `issueKey=MRW-769`)
  - `decorator=none`
  - `prefetch=false`
  - `shouldUpdateCurrentProject=true`
  - `loadFields=false`
  - `_=<epochMillis>` (captured `1797432159391`)
- **Headers observed:** `accept: */*`, `x-atlassian-token: no-check`, `x-requested-with: XMLHttpRequest`, `x-sitemesh-off: true`, `referer: https://tracker.example.test/browse/MRW-769`, cookie session/XSRF headers.

### Response JSON shape

```json
{
  "issue": {
    "id": 133175,
    "key": "MRW-769",
    "metadata": { "...": "..." },
    "operations": { "...": "..." },
    "project": { "id": 10407, "key": "MRW", "name": "Example Project", "...": "..." },
    "status": { "iconUrl": "/images/icons/status_generic.gif", "name": "IN UAT", "id": "10208" },
    "summary": "Example Project - OTP implementation logging ",
    "summaryContentId": "...",
    "isEditable": true,
    "archived": false
  },
  "panels": {
    "leftPanels": [ { "completeKey": "...", "id": "details-module", "label": "Details", "html": "<...>" } ],
    "rightPanels": [ { "completeKey": "...", "id": "datesmodule", "label": "Dates", "html": "<...>" } ],
    "infoPanels": []
  },
  "removedContentIds": {},
  "readTime": 1797432315334,
  "fields": [],
  "atl_token": "<xsrf-token-placeholder>",
  "errorCollection": { "errorMessages": [], "errors": {} }
}
```

Key points:

- `issue.key` = `"MRW-769"`; `issue.status.name` = `"IN UAT"`; `issue.status.id` = `"10208"`; `issue.summary` = `"Example Project - OTP implementation logging "` (note trailing space).
- `issue.fields` is an **empty array** in this response (`loadFields=false`). Custom fields do **not** live under `issue.fields`; they are rendered HTML fragments inside `panels.leftPanels[].html` and `panels.rightPanels[].html`.
- Panel lookup: find panel by `id` (or `completeKey`) and parse its `html` string.

### Extraction rule: Planned UAT Date (customfield_10415) — MRW-769

- Panel: `panels.rightPanels` where `id == "datesmodule"` (completeKey `com.atlassian.jira.jira-view-issue-plugin:datesmodule`).
- In that panel's `html`, find span with `id="customfield_10415-val"` (label `Planned UAT Date:`), then read the `<time>` inside it:
  - Observed markup: `<span ... id="customfield_10415-val" ...><span title="28/Sep/26"><time datetime="2026-09-28">28/Sep/26</time></span></span>`
  - **Value rule:** extract `datetime` attribute matching `YYYY-MM-DD`, i.e. `2026-09-28` for MRW-769.
  - Robust approach: locate `id="customfield_10415-val"` in `datesmodule` HTML, then within that element prefer `<time[^>]*datetime="..."` (supporting date-only and ISO date-time values by taking the `YYYY-MM-DD` calendar prefix), then fall back to the `title` attribute or normalized visible text. Supported display formats include `DD/Mon/YY` (`28/Sep/26`) and day-first numeric `DD/MM/YYYY` (`22/06/2026`, `02/06/2026` -> 2 June). An empty field has no value; treat as empty/null (not observed empty in capture).
  - Do not scan past the closing tag of the field element; a missing/empty field must not pick up a sibling date.

### Extraction rule: Amended UAT Date (customfield_10416) — MRW-769

- Same `datesmodule` panel/HTML.
- Find span with `id="customfield_10416-val"` (label `Amended UAT Date:`), extract the `<time datetime="YYYY-MM-DD">` inside:
  - Observed markup: `<span ... id="customfield_10416-val" ...><span title="08/Oct/26"><time datetime="2026-10-08">08/Oct/26</time></span></span>`
  - **Value rule:** `2026-10-08` for MRW-769.
  - Same regex approach as 10415, scoped to `id="customfield_10416-val"` within `datesmodule` HTML.

### Extraction rule: InfoSec Status (customfield_10435) — MRW-769

- Panel: `panels.leftPanels` where `id == "details-module"` (completeKey `com.atlassian.jira.jira-view-issue-plugin:details-module`).
- In that panel's `html`, find element with `id="customfield_10435-val"` (inside the `InfoSec` customfield tab, `customfield-panel-4`; label `InfoSec Status:`).
  - Observed markup includes: `<div id="customfield_10435-val" class="value type-select" ...> Required-Pending </div>`
  - **Value rule:** inner text, trimmed/whitespace-normalized -> `"Required-Pending"` for MRW-769.
  - Robust regex: `<div[^>]*id="customfield_10435-val"[^>]*>([\s\S]*?)</div>`, then strip tags/HTML entities and trim whitespace. Do not assume only `Required-Pending` is possible; treat as an open select value.

### Other useful fields in the same response

- Top-level issue fields: `issue.key`, `issue.id` (133175), `issue.status.name` / `issue.status.id`, `issue.summary`, `issue.project.key` / `issue.project.name`.
- **Details panel (`leftPanels[id=details-module]`)** — custom fields via `id="customfield_<id>-val"`:
  - `customfield_10401` Delivery Team = `MF New`
  - `customfield_10409` Request Category = `Technical Improvements`
  - `customfield_10435` InfoSec Status = `Required-Pending`
  - `customfield_10402` UAT Days = `3`
  - `customfield_10109` Sprint = `Sprint 1`
  - `customfield_10108` Epic Link = `EPIC-1` (link text `Example Project - OTP Generation and validation`)
  - `customfield_10110` Story Points = `8`
  - `customfield_10411` Planned Dev Efforts = `28`; `customfield_10412` Planned QA Efforts = `0`; `customfield_10500` Total Efforts = `28`
  - `customfield_12700` Actual Business UAT Days = `36`; `customfield_12701` Actual Tech UAT Days = `0`
  - `customfield_10426` Dev Hold Reason = `Business De-Priortization`
  - `customfield_10338` Business Feature = `MF`; `customfield_10339` Business Unit = `Tech`; `customfield_11733` Key Project = `Key Project`
  - `customfield_13000` Vendor Impact = `None`; `customfield_13001` Initial Guestimate Efforts = `None`
  - `customfield_10403` Regulatory Compliance = `No`; `customfield_10406` Story Qualification = `Yes`; `customfield_12100` Accessibility Compliance = `Not Required`; `customfield_10909` CTO Approval = `Approved`; `customfield_12600` Production Release Required? = `Yes`
  - `labels-133175-value` = `None`; type = Story; priority = Medium
- **Dates panel (`rightPanels[id=datesmodule]`)** — other date fields present for MRW-769:
  - `customfield_10413` Planned Dev Start = `2026-09-22`; `customfield_10414` Planned Dev End = `2026-09-25`
  - `customfield_10415` Planned UAT = `2026-09-28`; `customfield_10416` Amended UAT = `2026-10-08`
  - `customfield_10417` Planned Prod Ready = `2026-10-01`; `customfield_11100` Amended Prod Ready = `2026-10-13`
  - `customfield_10418` Actual Dev Start = `2026-09-22`; `customfield_10419` Actual Dev End = `2026-10-24`
  - `customfield_10420` Actual UAT = `2026-10-24`; `customfield_10427` Dev Hold Date = `2026-09-28`; `customfield_10428` Dev Off-Hold Date = `2026-09-30`
  - Created `datetime="2026-09-21T13:23:15+0530"`; Updated `datetime="2026-12-16T04:04:42+0530"`
- **Other panels:** `descriptionmodule` contains description HTML; `peoplemodule` contains Assignee/Reporter/Original Requester; `attachmentmodule`, `linkingmodule`, `jttp-issue-section` (timetracker), `activitymodule`, `addcommentmodule`, `timetrackingmodule`, `greenhopper-agile-issue-web-panel` (active sprint), `bamboo-deployment-projects-right` (unrelated). The response also embeds `atl_token` (handle as secret/session token).

### Observed MRW-769 summary

| Field | Observed value |
|---|---|
| issue.key | MRW-769 |
| issue.id | 133175 |
| issue.status.name | IN UAT |
| issue.status.id | 10208 |
| issue.summary | Example Project - OTP implementation logging  (trailing space in capture) |
| Planned UAT Date (customfield_10415) | 2026-09-28 |
| Amended UAT Date (customfield_10416) | 2026-10-08 |
| InfoSec Status (customfield_10435) | Required-Pending |
| Delivery Team (customfield_10401) | MF New |
| Request Category (customfield_10409) | Technical Improvements |
| Sprint (customfield_10109) | Sprint 1 |
| Epic Link (customfield_10108) | EPIC-1 |

---

## 5. Issue table endpoint

### Request

- **Method:** `POST`
- **Path:** `/rest/issueNav/1/issueTable`
- **Content-Type:** `application/x-www-form-urlencoded; charset=UTF-8`
- **Headers observed:** `accept: */*`, `origin: https://tracker.example.test`, `referer: https://tracker.example.test/issues/?jql=...` (a filtered search URL), `x-atlassian-token: no-check`, `x-requested-with: XMLHttpRequest`, cookie (session + `atlassian.xsrf.token`). `content-length: 326` observed.
- **Request form body:** not shown in `captured sample` (no Payload block for this request). The capture confirms form-encoded POST with a 326-byte body, but the actual form field names/values are not captured; do not invent them. (The referer shows the UI search JQL: `project = CCB AND issuetype = "Change Request" AND status in (Submitted) AND "Accessibility Approval" is EMPTY AND Sprint in openSprints() AND "Submitted Date" < "2026-12-17 12:05" AND "Change Elements" = API AND Product = "Beta"`.)
- **Response header of note:** `__amdmodulename: jira/issue/utils/xsrf-token-header`.

### Response JSON shape

```json
{
  "issueTable": {
    "columnSortJql": {
      "customfield_10423": "... ORDER BY cf[10423] ASC",
      "issuekey": "... ORDER BY key ASC",
      "created": "... ORDER BY created DESC",
      "description": "... ORDER BY description ASC",
      "updated": "... ORDER BY updated DESC",
      "status": "... ORDER BY status DESC"
    },
    "description": "",
    "displayed": 1,
    "end": 1,
    "issueIds": [145433],
    "issueKeys": ["CCB-5761"],
    "jiraHasIssues": true,
    "page": 0,
    "pageSize": 50,
    "startIndex": 0,
    "table": "<issuetable-web-component>... HTML table ...</issuetable-web-component>",
    "title": "",
    "total": 1,
    "url": "",
    "columns": ["issuekey", "status", "created", "updated", "customfield_10423", "description"],
    "columnConfig": "USER"
  },
  "warnings": []
}
```

- `table` is rendered HTML with rows (e.g. `<tr id="issuerow145433" data-issuekey="CCB-5761">`) and status lozenges; it is not a clean structured issue list.
- Columns in capture are the user's saved column config (`columnConfig: "USER"`): Key, Status, Created, Updated, Actual Release Date (customfield_10423), Description — not Delivery Team, statusId, Planned/Amended UAT Date, or InfoSec Status.

### Usefulness for our two features

**Not useful for listing all "In Development" issues (or for the CCB/GreenHopper checks)**, because:

1. It is a search-results table endpoint tied to an arbitrary JQL/UI filter (here one CCB JQL with hard-coded filters), not a board/backlog listing endpoint.
2. The request form body/JQL format was not captured; implementing it would require discovering JQL/pagination/form field details and XSRF handling, unlike the one-call GreenHopper endpoint.
3. It returns a single page (`pageSize: 50`, `page: 0`) and status/issue data mostly inside HTML, with columns determined by user config; it lacks structured `statusId`, Delivery Team, and date custom fields.
4. For MRW issues, the GreenHopper backlog endpoint already returns all 168 issues with `statusId`, `summary`, `epic`, etc.; for CCB dashboard counts, the gadget endpoint returns the product/status matrix directly. Use issueTable only if a specific JQL table view is explicitly required.

---

## 6. Email sending curl (end of capture)

- **Method:** `POST`
- **Endpoint:** `<EMAIL_ENDPOINT_FROM_CONFIG>` (actual URL comes from config).
- **Headers:**
  - `x-api-key: <API_KEY_FROM_CONFIG>`
  - `Content-Type: application/json`
- **JSON payload structure** (all values are configured by the operator under `mail.payload`):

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

- Observed shape details: `docType` is a configured string; `jsonPayload` contains exactly those 8 string fields and no extra fields. `statementDate` is ISO date `YYYY-MM-DD`; `oneTimePassword` is a colon/semicolon-delimited string. Values are supplied only via `config.yaml` (`mail.payload`). Headers are only `x-api-key` and `Content-Type: application/json`.

---

## 7. Calendar / worklogs / timetracker endpoints

These were captured from the same Jira session. The save endpoint is now used by the extracted `internal/timetracker` package and `cmd/jiralog`; calendar/delete remain unused by the CCB/UAT commands:

- `GET /rest/jttp-rest/latest/calendar/worklogs?date=<epochMillis>&currentView=week&_=<epochMillis>` — returns worklog JSON array for the calendar view (`date` here is the selected calendar date in epoch millis). Not used.
- `DELETE /rest/jttp-rest/latest/timetracker-resource/delete/<worklogId>?type=AUTO` — deletes a worklog; payload `type=AUTO`; returns `{loggedDays, previousWorklogDateInEpochMillis}`. Not used.
- `POST /rest/jttp-rest/latest/timetracker-resource/save` — adds a worklog with JSON `{date, worklogValues:{category, comment, durationTime, endTime, isDuration, issueKey, onBehalfOfUser, period, remainingEstimateType, startTime}}`. Implemented in `internal/timetracker` (`SavePath`, `BuildPayload`, `Client.Save`).
- Also present in per-issue HTML: `jttp-issue-section` Timetracker panel and `timetrackingmodule` time-tracking panel.

---

## 8. Timestamp/epoch query params (`_=...`) and requiredness

- Every captured browser XHR includes a trailing `_` query parameter whose value is a **current epoch timestamp in milliseconds** (jQuery AJAX cache-buster):
  - CCB gadget: `_=1797431779162`
  - GreenHopper My Issues: `_=1797431877866`
  - GreenHopper Team A: `_=1797432947442`
  - Per-issue AjaxIssueAction: `_=1797432159391`
  - Calendar worklogs: `_=1797432493427`
- These values correspond to capture date/time 2026-12-16 and **do not represent a server-side filter or cursor**. The captures show no evidence they are required for logic; they are almost certainly optional cache-busting parameters. To mimic a browser, generate current epoch millis; omitting `_` should still work (not verified live — no requests were sent).
- Do **not** confuse `_` with real parameters:
  - Calendar `date=<epochMillis>` is an actual selected-date parameter.
  - CCB date cutoff (e.g. `"Submitted Date" <= "2026-12-17 12:05"`) is embedded in dashboard JQL/config, not the `_` param.
  - GreenHopper `issueLimit=100`, `rapidViewId=88`, `selectedProjectKey=MRW`, and `activeQuickFilters=95` are actual request parameters; `_` is just appended last.
  - Per-issue `readTime` in the response is a server epoch-millis value (not a request parameter).
- **Recommendation:** build URLs with required params first and append `_=<currentEpochMillis>`; make `_` optional/configurable in Go clients.
