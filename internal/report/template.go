package report

const pageHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} — {{.Today}}</title>
<style>
:root {
  --bg: #f3f5f8;
  --card: #ffffff;
  --surface-subtle: #f8fafc;
  --text: #182230;
  --muted: #5d6b7e;
  --border: #dce2ea;
  --border-strong: #c8d1dd;
  --red: #b42318;
  --red-bg: #fef3f2;
  --red-border: #fecdca;
  --orange: #b54708;
  --orange-bg: #fff6e5;
  --orange-border: #fdb022;
  --blue: #175cd3;
  --blue-bg: #eff8ff;
  --blue-border: #b2ddff;
  --grey: #475467;
  --grey-bg: #f2f4f7;
  --slate: #344054;
  --slate-bg: #f2f4f7;
  --green: #067647;
  --green-bg: #ecfdf3;
  --green-border: #abefc6;
  --purple: #5925dc;
  --purple-bg: #f4f3ff;
  --shadow-xs: 0 1px 2px rgba(16, 24, 40, 0.05);
  --shadow-sm: 0 1px 3px rgba(16, 24, 40, 0.08), 0 1px 2px rgba(16, 24, 40, 0.04);
  --shadow-md: 0 4px 12px rgba(16, 24, 40, 0.08), 0 2px 4px rgba(16, 24, 40, 0.04);
  --radius-sm: 6px;
  --radius-md: 10px;
  --radius-lg: 14px;
}
* { box-sizing: border-box; }
html { -webkit-font-smoothing: antialiased; -moz-osx-font-smoothing: grayscale; }
body {
  margin: 0;
  padding: 22px 24px 40px;
  background: var(--bg);
  color: var(--text);
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
  font-size: 14px;
  line-height: 1.45;
}
button, input, select { font: inherit; }
:focus-visible { outline: 2px solid var(--blue); outline-offset: 2px; }
main { max-width: 1600px; margin: 0 auto; }
header.page-header {
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: var(--radius-lg);
  padding: 22px 24px;
  margin-bottom: 16px;
  box-shadow: var(--shadow-sm);
}
h1 {
  margin: 0 0 10px;
  font-size: clamp(22px, 2.2vw, 28px);
  font-weight: 700;
  letter-spacing: -0.02em;
  line-height: 1.2;
  text-wrap: balance;
}
.meta { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 8px; color: var(--muted); font-size: 12.5px; }
.meta span { padding: 3px 9px; border: 1px solid var(--border); border-radius: 999px; background: var(--surface-subtle); }
.meta strong { color: var(--text); font-weight: 600; }
.view-controls { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-top: 12px; }
.view-controls button, .filter-search-row button, .filter-actions button, .card-filter select, .card-filter button {
  border: 1px solid var(--border);
  background: var(--card);
  color: var(--text);
  border-radius: var(--radius-sm);
  padding: 5px 10px;
  min-height: 30px;
  cursor: pointer;
  font-size: 12px;
  box-shadow: var(--shadow-xs);
  transition-property: background-color, border-color, box-shadow, transform;
  transition-duration: 140ms;
  transition-timing-function: ease-out;
}
.view-controls button:hover, .filter-search-row button:hover, .filter-actions button:hover, .card-filter button:hover {
  background: var(--grey-bg);
  border-color: var(--border-strong);
}
.view-controls button:active, .filter-search-row button:active, .filter-actions button:active, .card-filter button:active {
  transform: scale(0.97);
}
.view-hint { color: var(--muted); font-size: 12px; }
.filter-panel { margin-top: 16px; border: 1px solid var(--border); border-radius: var(--radius-md); padding: 12px; background: var(--surface-subtle); }
.filter-search-row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 10px; }
.filter-search-row label { font-weight: 600; color: var(--text); }
.filter-search-row input {
  border: 1px solid var(--border);
  border-radius: var(--radius-sm);
  padding: 6px 10px;
  min-width: 280px;
  min-height: 32px;
  font-size: 13px;
  background: var(--card);
  box-shadow: var(--shadow-xs);
  transition-property: border-color, box-shadow;
  transition-duration: 140ms;
  transition-timing-function: ease-out;
}
.filter-search-row input:focus { outline: none; border-color: var(--blue); box-shadow: 0 0 0 3px rgba(23, 92, 211, 0.14); }
.filter-result { color: var(--muted); font-size: 12px; font-variant-numeric: tabular-nums; }
.filter-groups { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 8px 12px; margin-top: 10px; }
.filter-group { border: 1px solid var(--border); border-radius: 8px; padding: 7px 10px; background: var(--card); box-shadow: var(--shadow-xs); }
.filter-group[open] { border-color: var(--border-strong); }
.filter-group summary { cursor: pointer; font-weight: 600; color: var(--text); }
.filter-group-name { color: var(--muted); font-weight: 400; font-size: 12px; font-variant-numeric: tabular-nums; }
.filter-options { display: flex; flex-direction: column; gap: 5px; margin-top: 8px; max-height: 220px; overflow: auto; padding-right: 3px; }
.filter-option { display: flex; align-items: center; gap: 7px; font-weight: 400; cursor: pointer; color: var(--text); padding: 1px 0; }
.filter-option:hover { color: var(--blue); }
.filter-option input { accent-color: var(--blue); }
.filter-count { color: var(--muted); font-size: 12px; font-variant-numeric: tabular-nums; }
.filter-actions { margin-top: 8px; display: flex; gap: 6px; }
.filter-actions button { min-height: 26px; padding: 3px 8px; box-shadow: none; }
.card-filter {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin: 0 0 12px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface-subtle);
  font-size: 12px;
  color: var(--muted);
}
.card-filter label { display: inline-flex; align-items: center; gap: 6px; font-weight: 600; color: var(--text); }
.card-filter select:disabled { color: var(--muted); background: var(--grey-bg); cursor: not-allowed; }
tr[hidden] { display: none !important; }
.sr-only { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip: rect(0, 0, 0, 0); white-space: nowrap; border: 0; }
.print-only { display: none; }
.warnings {
  margin-top: 16px;
  padding: 12px 16px;
  border: 1px solid var(--orange-border);
  border-left: 4px solid #dc6803;
  background: var(--orange-bg);
  border-radius: 8px;
  color: var(--orange);
}
.warnings strong { display: block; margin-bottom: 4px; }
.warnings ul { margin: 0; padding-left: 20px; }
.sprint-overview {
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: 12px;
  padding: 14px 18px 16px;
  margin-bottom: 14px;
  box-shadow: var(--shadow-xs);
}
.sprint-overview-head { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: 10px 16px; margin-bottom: 10px; }
.sprint-overview-head h2 { margin: 0 0 4px; font-size: 16px; font-weight: 650; letter-spacing: -0.01em; line-height: 1.3; text-wrap: balance; }
.sprint-overview-head .section-note { margin: 0; }
.sprint-reset {
  border: 1px solid var(--border);
  background: var(--card);
  color: var(--text);
  border-radius: var(--radius-sm);
  padding: 5px 10px;
  min-height: 30px;
  cursor: pointer;
  font-size: 12px;
  box-shadow: var(--shadow-xs);
  transition-property: background-color, border-color, transform;
  transition-duration: 140ms;
  transition-timing-function: ease-out;
}
.sprint-reset:hover { background: var(--grey-bg); border-color: var(--border-strong); }
.sprint-reset:active { transform: scale(0.97); }
.sprint-timeline { display: flex; gap: 10px; overflow-x: auto; padding: 2px 2px 6px; scroll-snap-type: x proximity; }
.sprint-card {
  appearance: none;
  -webkit-appearance: none;
  flex: 0 0 220px;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--surface-subtle);
  color: var(--text);
  text-align: left;
  cursor: pointer;
  box-shadow: var(--shadow-xs);
  scroll-snap-align: start;
  transition-property: transform, border-color, background-color, box-shadow;
  transition-duration: 150ms;
  transition-timing-function: ease-out;
}
.sprint-card:hover { transform: translateY(-1px); border-color: var(--border-strong); background: var(--card); box-shadow: var(--shadow-sm); }
.sprint-card:active { transform: scale(0.99); }
.sprint-card[aria-pressed="true"] { border-color: var(--blue); background: var(--blue-bg); box-shadow: 0 0 0 2px rgba(23, 92, 211, 0.12); }
.sprint-card-top { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.sprint-name { font-size: 14px; font-weight: 700; letter-spacing: -0.01em; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.sprint-state { flex: 0 0 auto; padding: 2px 7px; border-radius: 999px; border: 1px solid transparent; font-size: 9.5px; font-weight: 700; text-transform: uppercase; letter-spacing: 0.04em; line-height: 1.35; }
.sprint-state-active { background: var(--green-bg); color: var(--green); border-color: var(--green-border); }
.sprint-state-closed { background: var(--grey-bg); color: var(--grey); border-color: var(--border); }
.sprint-state-future { background: var(--purple-bg); color: var(--purple); border-color: #d9d6fe; }
.sprint-state-other { background: var(--blue-bg); color: var(--blue); border-color: var(--blue-border); }
.sprint-count { color: var(--muted); font-size: 12px; font-variant-numeric: tabular-nums; }
.sprint-count strong { margin-right: 4px; color: var(--text); font-size: 22px; font-weight: 700; line-height: 1.1; }
.sprint-dates { color: var(--muted); font-size: 12px; font-variant-numeric: tabular-nums; }
.sprint-progress-row { display: flex; align-items: center; gap: 8px; margin-top: 1px; }
.sprint-progress { flex: 1; height: 5px; border-radius: 999px; background: #e4e9f0; overflow: hidden; }
.sprint-progress span { display: block; height: 100%; border-radius: 999px; background: var(--blue); }
.sprint-card-active .sprint-progress span { background: var(--green); }
.sprint-progress-label { color: var(--muted); font-size: 11px; white-space: nowrap; font-variant-numeric: tabular-nums; }
.sprint-card-nosprint .sprint-name { color: var(--muted); }
.cards {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(158px, 1fr));
  gap: 10px;
  margin-bottom: 18px;
}
.card {
  background: var(--card);
  border: 1px solid var(--border);
  border-top: 3px solid var(--border);
  border-radius: 12px;
  padding: 11px 14px;
  box-shadow: var(--shadow-xs);
  transition-property: transform, box-shadow;
  transition-duration: 150ms;
  transition-timing-function: ease-out;
}
.card:hover { transform: translateY(-1px); box-shadow: var(--shadow-sm); }
.card .label { font-size: 10.5px; font-weight: 700; text-transform: uppercase; letter-spacing: 0.045em; color: var(--muted); line-height: 1.3; }
.card .count { font-size: 27px; font-weight: 700; margin-top: 4px; line-height: 1.1; font-variant-numeric: tabular-nums; }
.card.total { border-top-color: var(--slate); background: var(--slate-bg); }
.card.total .count, .card.total .label { color: var(--slate); }
.card.miss { border-top-color: var(--red); background: var(--red-bg); }
.card.miss .count, .card.miss .label { color: var(--red); }
.card.today { border-top-color: var(--orange); background: var(--orange-bg); }
.card.today .count, .card.today .label { color: var(--orange); }
.card.window { border-top-color: var(--blue); background: var(--blue-bg); }
.card.window .count, .card.window .label { color: var(--blue); }
.card.future { border-top-color: var(--purple); background: var(--purple-bg); }
.card.future .count, .card.future .label { color: var(--purple); }
.card.nodate { border-top-color: var(--grey); background: var(--grey-bg); }
.card.nodate .count, .card.nodate .label { color: var(--grey); }
.card.infosec { border-top-color: var(--slate); background: var(--slate-bg); }
.card.infosec .count, .card.infosec .label { color: var(--slate); }
.card.signoff { border-top-color: var(--green); background: var(--green-bg); }
.card.signoff .count, .card.signoff .label { color: var(--green); }
.card.failed { border-top-color: var(--red); background: var(--red-bg); }
.card.failed .count, .card.failed .label { color: var(--red); }
details.report-section {
  background: var(--card);
  border: 1px solid var(--border);
  border-radius: 12px;
  padding: 0 20px;
  margin-bottom: 10px;
  box-shadow: var(--shadow-xs);
  transition-property: border-color, box-shadow;
  transition-duration: 160ms;
  transition-timing-function: ease-out;
}
details.report-section[open] {
  padding-bottom: 18px;
  border-color: var(--border-strong);
  box-shadow: var(--shadow-sm);
}
details.report-section > summary {
  cursor: pointer;
  list-style: none;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 48px;
  padding: 11px 0;
}
details.report-section > summary::-webkit-details-marker { display: none; }
details.report-section > summary::after {
  content: "▸";
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  padding-left: 1px;
  border-radius: 999px;
  background: var(--grey-bg);
  color: var(--muted);
  font-size: 13px;
  line-height: 1;
  flex: 0 0 auto;
  transition-property: transform, background-color, color;
  transition-duration: 160ms;
  transition-timing-function: ease-out;
}
details.report-section > summary:hover::after { background: var(--blue-bg); color: var(--blue); }
details.report-section[open] > summary::after { transform: rotate(90deg); background: var(--blue-bg); color: var(--blue); }
.section-heading { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 10px; min-width: 0; }
.section-title { font-size: 16px; font-weight: 650; letter-spacing: -0.01em; line-height: 1.3; text-wrap: balance; }
.section-count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 24px;
  padding: 2px 9px;
  border-radius: 999px;
  background: var(--slate-bg);
  color: var(--slate);
  font-size: 11.5px;
  font-weight: 600;
  line-height: 1.4;
  text-align: center;
  font-variant-numeric: tabular-nums;
}
.section-body { padding-top: 14px; border-top: 1px solid var(--border); }
.section-note { margin: 0 0 12px; color: var(--muted); font-size: 12.5px; text-wrap: pretty; }
.case-overview, .effort-summary { margin-bottom: 18px; }
.case-overview h3, .effort-summary h3, .breakdown-grid h3, .developer-breakdown h3 { margin: 0 0 5px; font-size: 14px; font-weight: 650; letter-spacing: -0.005em; text-wrap: balance; }
.case-cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 8px; margin-top: 8px; }
.case-card { border: 1px solid var(--border); border-radius: 9px; padding: 9px 11px; background: var(--surface-subtle); box-shadow: var(--shadow-xs); }
.case-label { color: var(--muted); font-size: 10.5px; font-weight: 650; letter-spacing: 0.01em; line-height: 1.35; }
.case-count { font-size: 20px; font-weight: 700; margin-top: 3px; line-height: 1.2; font-variant-numeric: tabular-nums; }
.breakdown-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(320px, 1fr)); gap: 18px; }
.developer-breakdown { margin-top: 20px; }
.table-wrap { overflow-x: auto; border: 1px solid var(--border); border-radius: 9px; background: var(--card); }
table { width: 100%; border-collapse: collapse; font-size: 12.5px; }
th, td { padding: 8px 10px; border-bottom: 1px solid var(--border); text-align: left; vertical-align: top; }
thead th { background: #f6f8fb; font-size: 10.5px; font-weight: 700; text-transform: uppercase; letter-spacing: 0.04em; color: var(--muted); white-space: nowrap; border-bottom-color: var(--border-strong); }
tbody tr:last-child td { border-bottom: none; }
tbody tr:hover { background: #f4f8fd; }
td.key { white-space: nowrap; font-weight: 650; font-variant-numeric: tabular-nums; }
td.sprint { white-space: nowrap; }
td.summary { min-width: 220px; text-wrap: pretty; }
td.date { white-space: nowrap; font-variant-numeric: tabular-nums; }
td.delta { white-space: nowrap; }
td.empty { color: var(--muted); font-style: italic; padding: 16px 10px; text-align: center; }
.summary-table td:not(:first-child), .summary-table th:not(:first-child) { text-align: right; font-variant-numeric: tabular-nums; }
a { color: var(--blue); text-decoration: none; }
a:hover { text-decoration: underline; }
.badge {
  display: inline-block;
  padding: 2px 7px;
  border-radius: 999px;
  font-size: 10.5px;
  font-weight: 650;
  vertical-align: middle;
  border: 1px solid transparent;
  line-height: 1.35;
}
.badge-amended { background: var(--orange-bg); color: #93370d; border-color: var(--orange-border); }
.badge-planned { background: var(--blue-bg); color: #075985; border-color: var(--blue-border); }
.notes { margin-top: 4px; color: var(--muted); font-size: 11.5px; font-weight: 400; white-space: normal; }
.note-item { display: block; }
.ok { color: var(--green); }
.overdue { color: var(--red); font-weight: 650; }
.due-today { color: var(--orange); font-weight: 650; }
.effort-outcome { font-weight: 700; white-space: nowrap; }
.case-count.effort-outcome { white-space: normal; line-height: 1.25; }
.effort-overdone { color: var(--orange); }
.effort-remaining { color: var(--blue); }
.effort-on-plan { color: var(--green); }
.effort-badge { display: inline-block; padding: 2px 8px; border-radius: 999px; border: 1px solid transparent; font-size: 11.5px; line-height: 1.35; }
.effort-badge.effort-overdone { background: var(--orange-bg); border-color: var(--orange-border); }
.effort-badge.effort-remaining { background: var(--blue-bg); border-color: var(--blue-border); }
.effort-card-overdone { border-color: var(--orange-border) !important; background: var(--orange-bg) !important; }
.effort-card-overdone .case-label { color: var(--orange); }
footer { margin-top: 22px; color: var(--muted); font-size: 12px; text-align: center; text-wrap: pretty; }
@media (max-width: 720px) {
  body { padding: 12px 12px 28px; }
  header.page-header { padding: 16px; }
  .cards { grid-template-columns: repeat(auto-fit, minmax(140px, 1fr)); gap: 8px; }
  .sprint-overview { padding: 12px; }
  .sprint-card { flex-basis: 200px; }
  .card { padding: 10px 12px; }
  .card .count { font-size: 24px; }
  .filter-search-row input { min-width: 0; width: 100%; }
  .filter-search-row { align-items: stretch; }
  details.report-section { padding: 0 14px; }
  details.report-section > summary { min-height: 46px; padding: 10px 0; }
  .section-title { font-size: 15px; }
  .breakdown-grid { grid-template-columns: 1fr; }
}
@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after { transition-duration: 0.01ms !important; animation-duration: 0.01ms !important; scroll-behavior: auto !important; }
}
@media print {
  body { background: #fff; padding: 0; font-size: 10.5px; color: #000; }
  .filter-panel, .view-controls, .card-filter, .view-hint, .sprint-reset { display: none; }
  .print-only { display: inline; }
  main { max-width: none; }
  header.page-header, details.report-section, .card, .case-card { box-shadow: none; border-color: #999; break-inside: avoid; }
  details.report-section { break-inside: auto; }
  details.report-section > summary { min-height: 0; padding: 8px 0; }
  details.report-section > summary::after { display: none; }
  details.report-section > .section-body { display: block !important; }
  .table-wrap { overflow: visible; border-color: #999; }
  .sprint-timeline { overflow: visible; flex-wrap: wrap; }
  .sprint-card { box-shadow: none; break-inside: avoid; }
  tr { break-inside: avoid; }
  tbody tr:hover { background: transparent; }
  .effort-badge { border-color: #999; background: transparent !important; }
  a { color: #000; }
}
</style>
</head>
<body>
<main>
{{$filters := filterGroups .}}
{{$statusCols := statusColumns .}}
{{$cases := caseBuckets .}}
{{$devCounts := developerCounts .}}
{{$effort := effortSummary .}}
{{$effortDevs := developerEffortCounts .}}
{{$today := .Today}}
{{$hasContent := or $filters .AllIssues .UATMiss .DueToday .UATWindow .FutureUAT .NoUATDate .InfoSec .UATSignOff .FetchFailed}}
<header class="page-header">
  <h1>{{.Title}}</h1>
  <div class="meta">
    <span>Generated: <strong>{{formatTime .GeneratedAt}}</strong></span>
    <span>Today: <strong>{{.Today}}</strong></span>
    <span>Lookahead window: <strong>{{.WindowLabel}}</strong></span>
    {{if .ScopeLabel}}<span>Scope: <strong>{{.ScopeLabel}}</strong></span>{{end}}
    {{if $filters}}<span class="print-only">Filters: <strong id="filter-print-summary">All</strong></span>{{end}}
  </div>
  {{if $filters}}
  <div class="filter-panel" id="report-filters" role="group" aria-label="Filter issues" hidden>
    <div class="filter-search-row">
      <label for="filter-search">Search</label>
      <input type="search" id="filter-search" placeholder="Key, summary, developer, team, status...">
      <span class="filter-result" id="filter-result-count" aria-live="polite"></span>
      <button type="button" id="filter-reset">Reset filters</button>
    </div>
    <div class="filter-groups">
      {{range $filters}}
      {{$group := .}}
      <details class="filter-group" data-filter-group="{{.Key}}">
        <summary>{{.Label}} <span class="filter-group-name" data-filter-status="{{.Key}}">All ({{len .Options}})</span></summary>
        <div class="filter-options">
          {{range .Options}}
          <label class="filter-option"><input type="checkbox" class="filter-checkbox" data-filter="{{$group.Key}}" value="{{.Value}}" checked> <span>{{.Label}}</span> <span class="filter-count">({{.Count}})</span></label>
          {{end}}
        </div>
        <div class="filter-actions">
          <button type="button" class="filter-action" data-filter-action="all" data-filter="{{.Key}}">Select all</button>
          <button type="button" class="filter-action" data-filter-action="none" data-filter="{{.Key}}">Clear all</button>
        </div>
      </details>
      {{end}}
    </div>
  </div>
  {{end}}
  {{if .Warnings}}
  <div class="warnings" role="alert">
    <strong>Warnings</strong>
    <ul>
      {{range .Warnings}}<li>{{.}}</li>{{end}}
    </ul>
  </div>
  {{end}}
  {{if $hasContent}}
  <div class="view-controls" id="view-controls" hidden>
    <button type="button" id="sections-expand-all">Expand all sections</button>
    <button type="button" id="sections-collapse-all">Collapse all sections</button>
    <span class="view-hint">Sections start collapsed for a compact overview.</span>
  </div>
  {{end}}
</header>

{{if .Sprints}}
<section class="sprint-overview" id="sprint-overview" aria-label="Sprint calendar">
  <div class="sprint-overview-head">
    <div>
      <h2>Sprint Calendar</h2>
      <p class="section-note">All Jira sprints and issue counts. Click a sprint card to filter the dashboard by sprint.</p>
    </div>
    <button type="button" class="sprint-reset" data-sprint-all>Show all sprints</button>
  </div>
  <div class="sprint-timeline" role="list">
    {{range .Sprints}}
    <button type="button" class="sprint-card{{if eq .State "ACTIVE"}} sprint-card-active{{end}}" role="listitem" data-sprint-select="{{.Name}}" aria-pressed="false">
      <span class="sprint-card-top">
        <span class="sprint-name">{{.Name}}</span>
        <span class="sprint-state sprint-state-{{sprintStateClass .State}}">{{sprintStateLabel .State}}</span>
      </span>
      <span class="sprint-count"><strong data-sprint-count="{{.Name}}">{{.IssueCount}}</strong> issues</span>
      <span class="sprint-dates">{{sprintDateRange .}}</span>
      {{if and .StartDate .EndDate}}
      <span class="sprint-progress-row">
        <span class="sprint-progress" role="progressbar" aria-label="{{.Name}} timeline" aria-valuemin="0" aria-valuemax="100" aria-valuenow="{{sprintProgress . $today}}"><span style="width: {{sprintProgress . $today}}%"></span></span>
        <span class="sprint-progress-label">{{sprintProgressLabel . $today}}</span>
      </span>
      {{end}}
    </button>
    {{end}}
    {{if .NoSprintCount}}
    <button type="button" class="sprint-card sprint-card-nosprint" role="listitem" data-sprint-select="—" aria-pressed="false">
      <span class="sprint-card-top">
        <span class="sprint-name">No sprint</span>
        <span class="sprint-state sprint-state-other">Unassigned</span>
      </span>
      <span class="sprint-count"><strong data-sprint-count="—">{{.NoSprintCount}}</strong> issues</span>
      <span class="sprint-dates">Not assigned to a sprint</span>
    </button>
    {{end}}
  </div>
</section>
{{end}}

<div class="cards" aria-label="Summary counts">
  <div class="card total"><div class="label">All Scoped Issues</div><div class="count" data-summary-section="all-issues">{{.Counts.Total}}</div></div>
  <div class="card total"><div class="label">In Development</div><div class="count" data-count-stage="in_development">{{.Counts.InDevelopment}}</div></div>
  <div class="card miss"><div class="label">UAT Miss</div><div class="count" data-summary-section="uat-miss">{{.Counts.UATMiss}}</div></div>
  <div class="card today"><div class="label">Due Today</div><div class="count" data-summary-section="due-today">{{.Counts.DueToday}}</div></div>
  <div class="card window"><div class="label">UAT Window</div><div class="count" data-summary-section="uat-window">{{.Counts.UATWindow}}</div></div>
  <div class="card future"><div class="label">Future UAT</div><div class="count" data-summary-section="future-uat">{{.Counts.FutureUAT}}</div></div>
  <div class="card nodate"><div class="label">No UAT Date</div><div class="count" data-summary-section="no-uat-date">{{.Counts.NoUATDate}}</div></div>
  <div class="card infosec"><div class="label">InfoSec</div><div class="count" data-summary-section="infosec">{{.Counts.InfoSec}}</div></div>
  <div class="card signoff"><div class="label">UAT Sign-Off</div><div class="count" data-summary-section="uat-sign-off">{{.Counts.UATSignOff}}</div></div>
  <div class="card failed"><div class="label">Fetch Failed</div><div class="count" data-summary-section="fetch-failed">{{.Counts.FetchFailed}}</div></div>
</div>

{{if or .StatusCounts .TeamCounts $devCounts $cases}}
<details class="report-section" id="breakdowns">
  <summary><span class="section-heading"><span class="section-title">Manager Breakdown</span><span class="section-count">{{len $cases}} cases · {{len .TeamCounts}} teams · {{len $devCounts}} developers</span></span></summary>
  <div class="section-body">
  <p class="section-note">All scoped issues grouped by workflow status, case bucket, delivery team and developer. Counts follow the active filters.</p>
  {{template "cardFilter" "breakdowns"}}
  {{if $cases}}
  <div class="case-overview">
    <h3>Case Overview</h3>
    <p class="section-note">Explicit case buckets including New (Not Accepted) and Accepted (Not In Development).</p>
    <div class="case-cards" aria-label="Case overview">
      {{range $cases}}
      <div class="case-card"><div class="case-label">{{.Label}}</div><div class="case-count" data-count-case="{{.Key}}">{{.Count}}</div></div>
      {{end}}
    </div>
  </div>
  <div class="effort-summary">
    <h3>Planned vs Done Work</h3>
    <p class="section-note">Planned dev/QA/total effort compared with actual/done effort when configured on Jira.</p>
    <div class="case-cards" aria-label="Planned versus done effort">
      <div class="case-card"><div class="case-label">Planned Dev Hours</div><div class="case-count" data-effort-sum="dev">{{$effort.PlannedDev}}</div></div>
      <div class="case-card"><div class="case-label">Planned QA Hours</div><div class="case-count" data-effort-sum="qa">{{$effort.PlannedQA}}</div></div>
      <div class="case-card"><div class="case-label">Planned Total Hours</div><div class="case-count" data-effort-sum="planned">{{$effort.Planned}}</div></div>
      <div class="case-card"><div class="case-label">Done Hours</div><div class="case-count" data-effort-sum="done">{{$effort.Done}}</div></div>
      <div class="case-card effort-card{{if eq $effort.DeltaClass "effort-overdone"}} effort-card-overdone{{end}}"><div class="case-label">Hours Remaining / Overdone</div><div class="case-count effort-outcome {{$effort.DeltaClass}}" data-effort-sum="delta">{{$effort.Delta}}</div></div>
    </div>
  </div>
  {{end}}
  <div class="breakdown-grid">
    {{if .StatusCounts}}
    <div>
      <h3>Status Breakdown</h3>
      <div class="table-wrap">
      <table class="summary-table">
        <thead><tr><th scope="col">Status</th><th scope="col">Count</th></tr></thead>
        <tbody>
          {{range .StatusCounts}}
          <tr><td>{{.Status}}</td><td data-count-status="{{.Status}}">{{.Count}}</td></tr>
          {{end}}
        </tbody>
      </table>
      </div>
    </div>
    {{end}}
    {{if .TeamCounts}}
    <div>
      <h3>Delivery Team Breakdown</h3>
      <div class="table-wrap">
      <table class="summary-table">
        <thead><tr><th scope="col">Delivery Team</th><th scope="col">Total</th><th scope="col">In Development</th><th scope="col">InfoSec</th><th scope="col">UAT Sign-Off</th><th scope="col">Other</th></tr></thead>
        <tbody>
          {{range .TeamCounts}}
          <tr>
            <td>{{.Team}}</td>
            <td data-team-count="{{.Team}}" data-team-stage="total">{{.Total}}</td>
            <td data-team-count="{{.Team}}" data-team-stage="in_development">{{.InDevelopment}}</td>
            <td data-team-count="{{.Team}}" data-team-stage="infosec">{{.InfoSec}}</td>
            <td data-team-count="{{.Team}}" data-team-stage="uat_sign_off">{{.UATSignOff}}</td>
            <td data-team-count="{{.Team}}" data-team-stage="other">{{.Other}}</td>
          </tr>
          {{end}}
        </tbody>
      </table>
      </div>
    </div>
    {{end}}
  </div>
  {{if $effortDevs}}
  <div class="developer-breakdown">
    <h3>Planned vs Done by Developer</h3>
    <p class="section-note">Per team member effort totals. Dashes mean the effort fields are empty or not configured on Jira.</p>
    <div class="table-wrap">
    <table class="summary-table">
      <thead><tr><th scope="col">Developer</th><th scope="col">Issues</th><th scope="col">Planned Dev Hours</th><th scope="col">Planned QA Hours</th><th scope="col">Planned Total Hours</th><th scope="col">Done Hours</th><th scope="col">Hours Remaining / Overdone</th></tr></thead>
      <tbody>
        {{range $effortDevs}}
        <tr>
          <td>{{.Label}}</td>
          <td data-dev-effort-issues="{{.Value}}">{{.Issues}}</td>
          <td data-dev-effort-dev="{{.Value}}">{{.PlannedDev}}</td>
          <td data-dev-effort-qa="{{.Value}}">{{.PlannedQA}}</td>
          <td data-dev-effort-planned="{{.Value}}">{{.Planned}}</td>
          <td data-dev-effort-done="{{.Value}}">{{.Done}}</td>
          <td><span class="effort-badge effort-outcome {{.DeltaClass}}" data-dev-effort-delta="{{.Value}}">{{.Delta}}</span></td>
        </tr>
        {{end}}
      </tbody>
    </table>
    </div>
  </div>
  {{end}}
  {{if and $devCounts $statusCols}}
  <div class="developer-breakdown">
    <h3>Cases by Developer</h3>
    <p class="section-note">Per team member issue counts by case bucket, including New (not yet accepted), Accepted (not yet in development), In Development, testing, UAT, hold and closed cases, plus UAT delta summaries.</p>
    <div class="table-wrap">
    <table class="summary-table">
      <thead><tr><th scope="col">Developer</th><th scope="col">Total</th>{{range $statusCols}}<th scope="col">{{.Label}}</th>{{end}}<th scope="col">Overdue UAT</th><th scope="col">Due Today</th><th scope="col">Avg Δ UAT (days)</th></tr></thead>
      <tbody>
        {{range $devCounts}}
        {{$dev := .}}
        <tr>
          <td>{{.Label}}</td>
          <td data-dev-total="{{.Value}}">{{.Total}}</td>
          {{range $statusCols}}<td data-dev-count="{{$dev.Value}}" data-dev-bucket="{{.Key}}">{{index $dev.Counts .Key}}</td>{{end}}
          <td data-dev-overdue="{{.Value}}">{{.Overdue}}</td>
          <td data-dev-due="{{.Value}}">{{.DueToday}}</td>
          <td data-dev-avg-delta="{{.Value}}">{{averageDelta .}}</td>
        </tr>
        {{end}}
      </tbody>
    </table>
    </div>
  </div>
  {{end}}
  </div>
</details>
{{end}}

<details class="report-section" id="all-issues">
  <summary><span class="section-heading"><span class="section-title">All Scoped Issues</span><span class="section-count" data-count-section="all-issues">{{.Counts.Total}}</span></span></summary>
  <div class="section-body">
  <p class="section-note">Complete manager view: every scoped issue across statuses, teams, UAT dates and workflows.</p>
  {{template "cardFilter" "all-issues"}}
  {{template "allIssuesTable" .AllIssues}}
  </div>
</details>

<details class="report-section" id="uat-miss">
  <summary><span class="section-heading"><span class="section-title">UAT Miss</span><span class="section-count" data-count-section="uat-miss">{{.Counts.UATMiss}}</span></span></summary>
  <div class="section-body">
  <p class="section-note">Effective UAT date already passed while In Development. In Development issues checked: {{.Counts.InDevelopment}}.</p>
  {{template "cardFilter" "uat-miss"}}
  {{template "issueTable" .UATMiss}}
  </div>
</details>

<details class="report-section" id="due-today">
  <summary><span class="section-heading"><span class="section-title">Going to be UAT miss — Due Today</span><span class="section-count" data-count-section="due-today">{{.Counts.DueToday}}</span></span></summary>
  <div class="section-body">
  <p class="section-note">Effective UAT date is today while the issue is still In Development.</p>
  {{template "cardFilter" "due-today"}}
  {{template "issueTable" .DueToday}}
  </div>
</details>

<details class="report-section" id="uat-window">
  <summary><span class="section-heading"><span class="section-title">Going to be UAT miss — UAT Window (tomorrow / weekend + Monday)</span><span class="section-count" data-count-section="uat-window">{{.Counts.UATWindow}}</span></span></summary>
  <div class="section-body">
  <p class="section-note">Effective UAT date falls inside the lookahead window: {{.WindowLabel}}.</p>
  {{template "cardFilter" "uat-window"}}
  {{template "issueTable" .UATWindow}}
  </div>
</details>

<details class="report-section" id="future-uat">
  <summary><span class="section-heading"><span class="section-title">Future UAT (In Development)</span><span class="section-count" data-count-section="future-uat">{{.Counts.FutureUAT}}</span></span></summary>
  <div class="section-body">
  <p class="section-note">In Development issues whose effective UAT date is beyond the lookahead window.</p>
  {{template "cardFilter" "future-uat"}}
  {{template "issueTable" .FutureUAT}}
  </div>
</details>

<details class="report-section" id="no-uat-date">
  <summary><span class="section-heading"><span class="section-title">No UAT Date (In Development)</span><span class="section-count" data-count-section="no-uat-date">{{.Counts.NoUATDate}}</span></span></summary>
  <div class="section-body">
  <p class="section-note">In Development issues with no valid planned or amended UAT date.</p>
  {{template "cardFilter" "no-uat-date"}}
  {{template "issueTable" .NoUATDate}}
  </div>
</details>

<details class="report-section" id="infosec">
  <summary><span class="section-heading"><span class="section-title">InfoSec — Sign-off Required</span><span class="section-count" data-count-section="infosec">{{.Counts.InfoSec}}</span></span></summary>
  <div class="section-body">
  <p class="section-note">All InfoSec issues enriched with developer, delivery team, UAT dates, InfoSec status and sign-off date.</p>
  {{template "cardFilter" "infosec"}}
  {{template "boardTable" .InfoSec}}
  </div>
</details>

<details class="report-section" id="uat-sign-off">
  <summary><span class="section-heading"><span class="section-title">UAT Sign-Off</span><span class="section-count" data-count-section="uat-sign-off">{{.Counts.UATSignOff}}</span></span></summary>
  <div class="section-body">
  <p class="section-note">All UAT Sign-Off issues enriched with developer, delivery team, UAT dates, InfoSec status and sign-off date.</p>
  {{template "cardFilter" "uat-sign-off"}}
  {{template "boardTable" .UATSignOff}}
  </div>
</details>

<details class="report-section" id="fetch-failed">
  <summary><span class="section-heading"><span class="section-title">Fetch Failed</span><span class="section-count" data-count-section="fetch-failed">{{.Counts.FetchFailed}}</span></span></summary>
  <div class="section-body">
  {{if .FetchFailed}}
  <p class="section-note">Per-issue details could not be fetched or parsed for these issues.</p>
  {{else}}
  <p class="section-note">Per-issue details were fetched and parsed for all tracked issues.</p>
  {{end}}
  {{template "cardFilter" "fetch-failed"}}
  {{template "failureTable" (failureData $.BaseURL .FetchFailed)}}
  </div>
</details>

<footer>{{.Title}} — generated automatically from Jira board data.</footer>
</main>
{{if $hasContent}}
<script>
(function () {
  var sections = Array.prototype.slice.call(document.querySelectorAll('details.report-section'));
  var viewControls = document.getElementById('view-controls');
  if (viewControls && sections.length) {
    viewControls.hidden = false;
    var expandAll = document.getElementById('sections-expand-all');
    var collapseAll = document.getElementById('sections-collapse-all');
    if (expandAll) {
      expandAll.addEventListener('click', function () {
        sections.forEach(function (section) { section.open = true; });
      });
    }
    if (collapseAll) {
      collapseAll.addEventListener('click', function () {
        sections.forEach(function (section) { section.open = false; });
      });
    }
    var printState = null;
    window.addEventListener('beforeprint', function () {
      printState = sections.map(function (section) { return section.open; });
      sections.forEach(function (section) { section.open = true; });
    });
    window.addEventListener('afterprint', function () {
      if (!printState) return;
      sections.forEach(function (section, idx) { section.open = printState[idx]; });
      printState = null;
    });
  }

  var rows = Array.prototype.slice.call(document.querySelectorAll('tr[data-assignee]'));
  var allRows = Array.prototype.slice.call(document.querySelectorAll('#all-issues tbody tr[data-assignee]'));
  var cardFilterState = {};

  sections.forEach(function (section) {
    if (!section.id) return;
    Array.prototype.slice.call(section.querySelectorAll('tbody tr[data-assignee]')).forEach(function (row) {
      row.setAttribute('data-card-section', section.id);
    });
  });

  function cardRows(sectionId) {
    if (sectionId === 'breakdowns') return allRows;
    return rows.filter(function (row) {
      return row.getAttribute('data-card-section') === sectionId;
    });
  }

  function refreshCardValues(dimSelect, valueSelect, sectionId) {
    if (!valueSelect) return;
    valueSelect.innerHTML = '';
    var allOption = document.createElement('option');
    allOption.value = '';
    allOption.textContent = 'All';
    valueSelect.appendChild(allOption);
    if (!dimSelect || !dimSelect.value) {
      valueSelect.disabled = true;
      cardFilterState[sectionId] = null;
      return;
    }
    valueSelect.disabled = false;
    var seen = Object.create(null);
    var values = [];
    cardRows(sectionId).forEach(function (row) {
      var value = row.getAttribute('data-' + dimSelect.value) || '';
      if (!seen[value]) {
        seen[value] = true;
        values.push(value);
      }
    });
    values.sort(function (a, b) { return a.toLowerCase().localeCompare(b.toLowerCase()); });
    values.forEach(function (value) {
      var option = document.createElement('option');
      option.value = value;
      option.textContent = value === '—'
        ? (dimSelect.value === 'assignee' ? 'Unassigned' : (dimSelect.value === 'sprint' ? 'No sprint' : 'Not set'))
        : value;
      valueSelect.appendChild(option);
    });
    cardFilterState[sectionId] = { dimension: dimSelect.value, value: '' };
  }

  function globallyVisible(row) {
    return row.getAttribute('data-global-show') === '1';
  }

  function breakdownVisible(row) {
    if (!globallyVisible(row)) return false;
    var state = cardFilterState['breakdowns'];
    if (state && state.dimension && state.value) {
      return (row.getAttribute('data-' + state.dimension) || '') === state.value;
    }
    return true;
  }

  var panel = document.getElementById('report-filters');
  var checkboxes = Array.prototype.slice.call(document.querySelectorAll('.filter-checkbox'));
  if (panel && checkboxes.length) panel.hidden = false;
  var search = document.getElementById('filter-search');
  var printSummary = document.getElementById('filter-print-summary');
  var resultCount = document.getElementById('filter-result-count');
  var resetButton = document.getElementById('filter-reset');
  var keys = ['assignee', 'team', 'status', 'sprint', 'type', 'priority', 'feature', 'category', 'product'];
  var groupLabels = {
    assignee: 'Developer',
    team: 'Delivery Team',
    status: 'Status',
    sprint: 'Sprint',
    type: 'Issue Type',
    priority: 'Priority',
    feature: 'Business Feature',
    category: 'Request Category',
    product: 'Product'
  };
  var groups = {};
  keys.forEach(function (key) { groups[key] = []; });
  checkboxes.forEach(function (box) {
    var key = box.getAttribute('data-filter');
    if (!groups[key]) groups[key] = [];
    groups[key].push(box);
  });

  function applyFilters() {
    var active = {};
    var summaryParts = [];
    var filtered = false;
    keys.forEach(function (key) {
      var boxes = groups[key];
      if (!boxes || !boxes.length) return;
      var selected = Object.create(null);
      var selectedCount = 0;
      boxes.forEach(function (box) {
        if (box.checked) {
          selected[box.value] = true;
          selectedCount++;
        }
      });
      active[key] = selected;
      var groupStatus = selectedCount === boxes.length
        ? 'All (' + boxes.length + ')'
        : selectedCount + '/' + boxes.length;
      document.querySelectorAll('[data-filter-status="' + key + '"]').forEach(function (el) {
        el.textContent = groupStatus;
      });
      if (selectedCount !== boxes.length) {
        filtered = true;
        var text = selectedCount === 0 ? 'None' : selectedCount + '/' + boxes.length;
        summaryParts.push(groupLabels[key] + ': ' + text);
      }
    });
    var query = search ? search.value.trim() : '';
    var lowerQuery = query.toLowerCase();
    if (lowerQuery) filtered = true;

    rows.forEach(function (row) {
      var globalShow = true;
      var sprintCardShow = true;
      for (var i = 0; i < keys.length; i++) {
        var key = keys[i];
        if (!active[key]) continue;
        var value = row.getAttribute('data-' + key) || '';
        if (!active[key][value]) {
          globalShow = false;
          if (key !== 'sprint') sprintCardShow = false;
        }
      }
      if (lowerQuery) {
        var haystack = (row.getAttribute('data-search') || row.textContent || '').toLowerCase();
        if (haystack.indexOf(lowerQuery) === -1) {
          globalShow = false;
          sprintCardShow = false;
        }
      }
      row.setAttribute('data-global-show', globalShow ? '1' : '0');
      row.setAttribute('data-sprint-card-show', sprintCardShow ? '1' : '0');
      var show = globalShow;
      var cardState = cardFilterState[row.getAttribute('data-card-section')];
      if (show && cardState && cardState.dimension && cardState.value) {
        if ((row.getAttribute('data-' + cardState.dimension) || '') !== cardState.value) show = false;
      }
      row.hidden = !show;
    });

    if (printSummary) {
      var summary = 'All';
      if (filtered) {
        var parts = summaryParts.slice();
        if (query) parts.push('Search: ' + query);
        summary = parts.join('; ');
      }
      printSummary.textContent = summary;
    }
    if (resultCount) {
      var visibleScopeRows = 0;
      allRows.forEach(function (row) { if (!row.hidden) visibleScopeRows++; });
      resultCount.textContent = 'Showing ' + visibleScopeRows + ' of ' + allRows.length + ' issues';
    }
    var sprintCheckboxes = groups['sprint'] || [];
    var selectedSprints = [];
    var allSprintsSelected = sprintCheckboxes.length > 0;
    sprintCheckboxes.forEach(function (box) {
      if (box.checked) selectedSprints.push(box.value);
      else allSprintsSelected = false;
    });
    document.querySelectorAll('[data-sprint-select]').forEach(function (card) {
      var value = card.getAttribute('data-sprint-select');
      var selected = sprintCheckboxes.length > 0 && !allSprintsSelected &&
        selectedSprints.length === 1 && selectedSprints[0] === value;
      card.setAttribute('aria-pressed', selected ? 'true' : 'false');
    });
    document.querySelectorAll('[data-sprint-count]').forEach(function (el) {
      var sprint = el.getAttribute('data-sprint-count');
      var count = 0;
      allRows.forEach(function (row) {
        if (row.getAttribute('data-sprint-card-show') === '1' && (row.getAttribute('data-sprint') || '—') === sprint) count++;
      });
      el.textContent = String(count);
    });

    document.querySelectorAll('[data-count-section]').forEach(function (el) {
      var section = document.getElementById(el.getAttribute('data-count-section'));
      var count = section ? section.querySelectorAll('tbody tr[data-assignee]:not([hidden])').length : 0;
      el.textContent = String(count);
    });
    document.querySelectorAll('[data-summary-section]').forEach(function (el) {
      var section = document.getElementById(el.getAttribute('data-summary-section'));
      var count = 0;
      if (section) {
        Array.prototype.slice.call(section.querySelectorAll('tbody tr[data-assignee]')).forEach(function (row) {
          if (globallyVisible(row)) count++;
        });
      }
      el.textContent = String(count);
    });
    document.querySelectorAll('[data-count-status]').forEach(function (el) {
      var status = el.getAttribute('data-count-status');
      var count = 0;
      allRows.forEach(function (row) {
        if (breakdownVisible(row) && row.getAttribute('data-status') === status) count++;
      });
      el.textContent = String(count);
    });
    document.querySelectorAll('[data-count-case]').forEach(function (el) {
      var bucket = el.getAttribute('data-count-case');
      var count = 0;
      allRows.forEach(function (row) {
        if (breakdownVisible(row) && row.getAttribute('data-case') === bucket) count++;
      });
      el.textContent = String(count);
    });
    document.querySelectorAll('[data-count-stage]').forEach(function (el) {
      var stage = el.getAttribute('data-count-stage');
      var count = 0;
      allRows.forEach(function (row) {
        if (globallyVisible(row) && row.getAttribute('data-stage') === stage) count++;
      });
      el.textContent = String(count);
    });
    document.querySelectorAll('[data-team-count]').forEach(function (el) {
      var team = el.getAttribute('data-team-count');
      var stage = el.getAttribute('data-team-stage');
      var count = 0;
      allRows.forEach(function (row) {
        if (!breakdownVisible(row) || row.getAttribute('data-team') !== team) return;
        if (stage === 'total' || row.getAttribute('data-stage') === stage) count++;
      });
      el.textContent = String(count);
    });
    document.querySelectorAll('[data-dev-count]').forEach(function (el) {
      var dev = el.getAttribute('data-dev-count');
      var bucket = el.getAttribute('data-dev-bucket');
      var count = 0;
      allRows.forEach(function (row) {
        if (breakdownVisible(row) && row.getAttribute('data-assignee') === dev && row.getAttribute('data-case') === bucket) count++;
      });
      el.textContent = String(count);
    });
    document.querySelectorAll('[data-dev-total]').forEach(function (el) {
      var dev = el.getAttribute('data-dev-total');
      var count = 0;
      allRows.forEach(function (row) {
        if (breakdownVisible(row) && row.getAttribute('data-assignee') === dev) count++;
      });
      el.textContent = String(count);
    });
    document.querySelectorAll('[data-dev-overdue]').forEach(function (el) {
      var dev = el.getAttribute('data-dev-overdue');
      var count = 0;
      allRows.forEach(function (row) {
        if (!breakdownVisible(row) || row.getAttribute('data-assignee') !== dev) return;
        var delta = row.getAttribute('data-delta-days');
        if (delta !== '' && delta !== null && parseInt(delta, 10) < 0) count++;
      });
      el.textContent = String(count);
    });
    document.querySelectorAll('[data-dev-due]').forEach(function (el) {
      var dev = el.getAttribute('data-dev-due');
      var count = 0;
      allRows.forEach(function (row) {
        if (!breakdownVisible(row) || row.getAttribute('data-assignee') !== dev) return;
        var delta = row.getAttribute('data-delta-days');
        if (delta !== '' && delta !== null && parseInt(delta, 10) === 0) count++;
      });
      el.textContent = String(count);
    });
    document.querySelectorAll('[data-dev-avg-delta]').forEach(function (el) {
      var dev = el.getAttribute('data-dev-avg-delta');
      var sum = 0;
      var count = 0;
      allRows.forEach(function (row) {
        if (!breakdownVisible(row) || row.getAttribute('data-assignee') !== dev) return;
        var delta = row.getAttribute('data-delta-days');
        if (delta === '' || delta === null) return;
        var n = parseInt(delta, 10);
        if (isNaN(n)) return;
        sum += n;
        count++;
      });
      if (!count) {
        el.textContent = '—';
      } else {
        var avg = sum / count;
        el.textContent = (avg >= 0 ? '+' : '') + avg.toFixed(1) + ' d';
      }
    });
    function sumRowAttribute(filterFn, attr) {
      var sum = 0;
      var count = 0;
      allRows.forEach(function (row) {
        if (!filterFn(row)) return;
        var raw = row.getAttribute(attr);
        if (raw === null || raw === '') return;
        var n = parseFloat(raw);
        if (isNaN(n)) return;
        sum += n;
        count++;
      });
      return { sum: sum, count: count };
    }
    function formatEffortValue(v) {
      var rounded = Math.round(v * 100) / 100;
      if (rounded === 0) return '0';
      return String(rounded);
    }
    function effortOutcome(v) {
      var rounded = Math.round(v * 100) / 100;
      if (rounded < 0) {
        var over = Math.abs(rounded);
        return {
          text: String(over) + (over === 1 ? ' hr overdone' : ' hrs overdone'),
          className: 'effort-overdone'
        };
      }
      if (rounded > 0) {
        return {
          text: String(rounded) + (rounded === 1 ? ' hr remaining' : ' hrs remaining'),
          className: 'effort-remaining'
        };
      }
      return { text: 'On plan', className: 'effort-on-plan' };
    }
    function updateEffortCard(el, overdone) {
      var card = el.closest ? el.closest('.effort-card') : null;
      if (!card) return;
      card.classList.remove('effort-card-overdone');
      if (overdone) card.classList.add('effort-card-overdone');
    }
    function setEffortOutcome(el, v) {
      var outcome = effortOutcome(v);
      el.textContent = outcome.text;
      el.classList.remove('effort-overdone', 'effort-remaining', 'effort-on-plan');
      el.classList.add(outcome.className);
      updateEffortCard(el, outcome.className === 'effort-overdone');
    }
    function clearEffortOutcome(el) {
      el.textContent = '—';
      el.classList.remove('effort-overdone', 'effort-remaining', 'effort-on-plan');
      updateEffortCard(el, false);
    }
    var effortSums = {
      dev: sumRowAttribute(breakdownVisible, 'data-planned-dev'),
      qa: sumRowAttribute(breakdownVisible, 'data-planned-qa'),
      planned: sumRowAttribute(breakdownVisible, 'data-planned-effort'),
      done: sumRowAttribute(breakdownVisible, 'data-done-effort')
    };
    document.querySelectorAll('[data-effort-sum]').forEach(function (el) {
      var key = el.getAttribute('data-effort-sum');
      if (key === 'delta') {
        if (effortSums.planned.count > 0 && effortSums.done.count > 0) {
          setEffortOutcome(el, effortSums.planned.sum - effortSums.done.sum);
        } else {
          clearEffortOutcome(el);
        }
        return;
      }
      var result = effortSums[key];
      el.textContent = result && result.count > 0 ? formatEffortValue(result.sum) : '—';
    });
    function updateDevEffortCells(cellAttr, rowAttr) {
      document.querySelectorAll('[' + cellAttr + ']').forEach(function (el) {
        var dev = el.getAttribute(cellAttr);
        var result = sumRowAttribute(function (row) {
          return breakdownVisible(row) && row.getAttribute('data-assignee') === dev;
        }, rowAttr);
        el.textContent = result.count > 0 ? formatEffortValue(result.sum) : '—';
      });
    }
    updateDevEffortCells('data-dev-effort-dev', 'data-planned-dev');
    updateDevEffortCells('data-dev-effort-qa', 'data-planned-qa');
    updateDevEffortCells('data-dev-effort-planned', 'data-planned-effort');
    updateDevEffortCells('data-dev-effort-done', 'data-done-effort');
    document.querySelectorAll('[data-dev-effort-issues]').forEach(function (el) {
      var dev = el.getAttribute('data-dev-effort-issues');
      var count = 0;
      allRows.forEach(function (row) {
        if (breakdownVisible(row) && row.getAttribute('data-assignee') === dev) count++;
      });
      el.textContent = String(count);
    });
    document.querySelectorAll('[data-dev-effort-delta]').forEach(function (el) {
      var dev = el.getAttribute('data-dev-effort-delta');
      var match = function (row) {
        return breakdownVisible(row) && row.getAttribute('data-assignee') === dev;
      };
      var planned = sumRowAttribute(match, 'data-planned-effort');
      var done = sumRowAttribute(match, 'data-done-effort');
      if (planned.count > 0 && done.count > 0) {
        setEffortOutcome(el, planned.sum - done.sum);
      } else {
        clearEffortOutcome(el);
      }
    });
    document.querySelectorAll('table').forEach(function (table) {
      var tbody = table.querySelector('tbody');
      if (!tbody) return;
      var dataRows = tbody.querySelectorAll('tr[data-assignee]');
      if (!dataRows.length) return;
      var visible = tbody.querySelectorAll('tr[data-assignee]:not([hidden])').length;
      var empty = tbody.querySelector('tr.filter-empty');
      if (visible === 0) {
        if (!empty) {
          empty = document.createElement('tr');
          empty.className = 'filter-empty';
          var td = document.createElement('td');
          td.className = 'empty';
          td.colSpan = table.querySelectorAll('thead th').length;
          td.textContent = 'No issues match selected filters';
          empty.appendChild(td);
          tbody.appendChild(empty);
        }
      } else if (empty) {
        empty.remove();
      }
    });
  }

  document.querySelectorAll('.card-filter-dimension').forEach(function (dimSelect) {
    var sectionId = dimSelect.getAttribute('data-card-dimension');
    var valueSelect = document.querySelector('.card-filter-value[data-card-value="' + sectionId + '"]');
    var resetBtn = document.querySelector('.card-filter-reset[data-card-reset="' + sectionId + '"]');
    dimSelect.addEventListener('change', function () {
      refreshCardValues(dimSelect, valueSelect, sectionId);
      applyFilters();
    });
    if (valueSelect) {
      valueSelect.addEventListener('change', function () {
        cardFilterState[sectionId] = dimSelect.value
          ? { dimension: dimSelect.value, value: valueSelect.value }
          : null;
        applyFilters();
      });
    }
    if (resetBtn) {
      resetBtn.addEventListener('click', function () {
        dimSelect.value = '';
        refreshCardValues(dimSelect, valueSelect, sectionId);
        applyFilters();
      });
    }
    refreshCardValues(dimSelect, valueSelect, sectionId);
  });

  checkboxes.forEach(function (box) { box.addEventListener('change', applyFilters); });
  document.querySelectorAll('[data-filter-action]').forEach(function (button) {
    button.addEventListener('click', function () {
      var key = button.getAttribute('data-filter');
      var action = button.getAttribute('data-filter-action');
      (groups[key] || []).forEach(function (box) { box.checked = action === 'all'; });
      applyFilters();
    });
  });
  if (search) {
    search.addEventListener('input', applyFilters);
    search.addEventListener('change', applyFilters);
  }
  if (resetButton) {
    resetButton.addEventListener('click', function () {
      checkboxes.forEach(function (box) { box.checked = true; });
      if (search) search.value = '';
      applyFilters();
    });
  }
  function setSprintFilter(value) {
    var boxes = groups['sprint'] || [];
    boxes.forEach(function (box) {
      box.checked = !value || box.value === value;
    });
    applyFilters();
  }
  document.querySelectorAll('[data-sprint-select]').forEach(function (card) {
    card.addEventListener('click', function () {
      var value = card.getAttribute('data-sprint-select');
      var boxes = groups['sprint'] || [];
      var alreadyOnly = boxes.length > 0 && boxes.every(function (box) {
        return box.checked === (box.value === value);
      });
      setSprintFilter(alreadyOnly ? '' : value);
    });
  });
  document.querySelectorAll('[data-sprint-all]').forEach(function (button) {
    button.addEventListener('click', function () { setSprintFilter(''); });
  });
  applyFilters();
})();
</script>
{{end}}
</body>
</html>
{{define "cardFilter"}}
<div class="card-filter" data-card-filter="{{.}}">
  <label class="card-filter-label">Filter this card:
    <select class="card-filter-dimension" data-card-dimension="{{.}}" aria-label="Filter {{.}} by dimension">
      <option value="">Overall</option>
      <option value="assignee">Developer</option>
      <option value="team">Delivery Team</option>
      <option value="status">Status</option>
      <option value="sprint">Sprint</option>
      <option value="type">Issue Type</option>
      <option value="priority">Priority</option>
    </select>
  </label>
  <select class="card-filter-value" data-card-value="{{.}}" aria-label="Filter {{.}} value" disabled>
    <option value="">All</option>
  </select>
  <button type="button" class="card-filter-reset" data-card-reset="{{.}}">Reset card filter</button>
</div>
{{end}}
{{define "rowAttrs"}}data-assignee="{{developerName .AssigneeName .Assignee}}" data-team="{{dimensionValue .DeliveryTeam}}" data-status="{{dimensionValue .Status}}" data-sprint="{{dimensionValue .Sprint}}" data-case="{{caseKey .Status}}" data-stage="{{.Stage}}" data-type="{{dimensionValue .IssueType}}" data-priority="{{dimensionValue .Priority}}" data-feature="{{dimensionValue .BusinessFeature}}" data-category="{{dimensionValue .RequestCategory}}" data-product="{{dimensionValue .Product}}" data-planned-dev="{{effortNumber .PlannedDevEffort}}" data-planned-qa="{{effortNumber .PlannedQAEffort}}" data-planned-effort="{{effortNumber .PlannedEffort}}" data-done-effort="{{effortNumber .DoneEffort}}" data-delta-days="{{if .HasEffective}}{{.DeltaDays}}{{end}}" data-search="{{searchText .}}"{{end}}
{{define "failureAttrs"}}data-assignee="{{developerName .AssigneeName .Assignee}}" data-team="{{dimensionValue .DeliveryTeam}}" data-status="{{dimensionValue .Status}}" data-sprint="{{dimensionValue .Sprint}}" data-case="{{caseKey .Status}}" data-stage="{{.Stage}}" data-type="{{dimensionValue .IssueType}}" data-priority="{{dimensionValue .Priority}}" data-feature="{{dimensionValue .BusinessFeature}}" data-category="{{dimensionValue .RequestCategory}}" data-product="{{dimensionValue .Product}}" data-planned-dev="" data-planned-qa="" data-planned-effort="" data-done-effort="" data-delta-days="" data-search="{{failureSearchText .}}"{{end}}
{{define "effectiveCell"}}
        {{if .HasEffective}}{{.EffectiveUAT}}{{if .EffectiveSource}} <span class="badge badge-{{.EffectiveSource}}">{{sourceLabel .EffectiveSource}}</span>{{end}}{{else}}—{{end}}
        {{if .Notes}}<div class="notes">{{range .Notes}}<span class="note-item">{{.}}</span>{{end}}</div>{{end}}
{{end}}
{{define "deltaCell"}}<td class="delta{{if lt .DeltaDays 0}} overdue{{else if eq .DeltaDays 0}} due-today{{end}}">{{if .HasEffective}}{{deltaText .}}{{else}}—{{end}}</td>{{end}}
{{define "effortOutcomeCell"}}<td class="date">{{if effortOutcomeClass .}}<span class="effort-badge effort-outcome {{effortOutcomeClass .}}">{{effortOutcomeText .}}</span>{{else}}—{{end}}</td>{{end}}
{{define "allIssuesTable"}}
<div class="table-wrap">
<table>
  <thead>
    <tr>
      <th scope="col">Key</th>
      <th scope="col">Summary</th>
      <th scope="col">Status</th>
      <th scope="col">Developer</th>
      <th scope="col">Sprint</th>
      <th scope="col">Issue Type</th>
      <th scope="col">Priority</th>
      <th scope="col">Story Points</th>
      <th scope="col">Planned Hours</th>
      <th scope="col">Done Hours</th>
      <th scope="col">Hours Remaining / Overdone</th>
      <th scope="col">Delivery Team</th>
      <th scope="col">Epic</th>
      <th scope="col">Planned UAT</th>
      <th scope="col">Amended UAT</th>
      <th scope="col">Actual UAT Date</th>
      <th scope="col">Effective UAT</th>
      <th scope="col">Delta</th>
      <th scope="col">InfoSec Status</th>
      <th scope="col">InfoSec Sign-Off Date</th>
      <th scope="col">Request Category</th>
      <th scope="col">Business Feature</th>
      <th scope="col">Product</th>
    </tr>
  </thead>
  <tbody>
    {{if .}}
    {{range .}}
    <tr {{template "rowAttrs" .}}>
      <td class="key"><a href="{{.JiraURL}}" target="_blank" rel="noopener noreferrer">{{.Key}}</a></td>
      <td class="summary">{{if .Summary}}{{.Summary}}{{else}}—{{end}}</td>
      <td>{{orDash .Status}}</td>
      <td class="assignee">{{developerName .AssigneeName .Assignee}}</td>
      <td class="sprint">{{sprintDisplay .Sprint}}</td>
      <td>{{orDash .IssueType}}</td>
      <td>{{orDash .Priority}}</td>
      <td>{{orDash .StoryPoints}}</td>
      <td class="date">{{orDash .PlannedEffort}}</td>
      <td class="date">{{orDash .DoneEffort}}</td>
      {{template "effortOutcomeCell" .}}
      <td>{{orDash .DeliveryTeam}}</td>
      <td>{{orDash .Epic}}</td>
      <td class="date">{{orDash .PlannedUAT}}</td>
      <td class="date">{{orDash .AmendedUAT}}</td>
      <td class="date">{{orDash .ActualUAT}}</td>
      <td class="date">{{template "effectiveCell" .}}</td>
      {{template "deltaCell" .}}
      <td>{{orDash .InfoSecStatus}}</td>
      <td class="date">{{orDash .InfoSecSignOffDate}}</td>
      <td>{{orDash .RequestCategory}}</td>
      <td>{{orDash .BusinessFeature}}</td>
      <td>{{orDash .Product}}</td>
    </tr>
    {{end}}
    {{else}}
    <tr><td class="empty" colspan="23">None</td></tr>
    {{end}}
  </tbody>
</table>
</div>
{{end}}
{{define "issueTable"}}
<div class="table-wrap">
<table>
  <thead>
    <tr>
      <th scope="col">Key</th>
      <th scope="col">Summary</th>
      <th scope="col">Developer</th>
      <th scope="col">Sprint</th>
      <th scope="col">Issue Type</th>
      <th scope="col">Priority</th>
      <th scope="col">Planned Hours</th>
      <th scope="col">Done Hours</th>
      <th scope="col">Hours Remaining / Overdone</th>
      <th scope="col">Delivery Team</th>
      <th scope="col">Status</th>
      <th scope="col">Planned UAT</th>
      <th scope="col">Amended UAT</th>
      <th scope="col">Actual UAT Date</th>
      <th scope="col">Effective UAT</th>
      <th scope="col">Delta</th>
    </tr>
  </thead>
  <tbody>
    {{if .}}
    {{range .}}
    <tr {{template "rowAttrs" .}}>
      <td class="key"><a href="{{.JiraURL}}" target="_blank" rel="noopener noreferrer">{{.Key}}</a></td>
      <td class="summary">{{if .Summary}}{{.Summary}}{{else}}—{{end}}</td>
      <td class="assignee">{{developerName .AssigneeName .Assignee}}</td>
      <td class="sprint">{{sprintDisplay .Sprint}}</td>
      <td>{{orDash .IssueType}}</td>
      <td>{{orDash .Priority}}</td>
      <td class="date">{{orDash .PlannedEffort}}</td>
      <td class="date">{{orDash .DoneEffort}}</td>
      {{template "effortOutcomeCell" .}}
      <td>{{orDash .DeliveryTeam}}</td>
      <td>{{.Status}}</td>
      <td class="date">{{orDash .PlannedUAT}}</td>
      <td class="date">{{orDash .AmendedUAT}}</td>
      <td class="date">{{orDash .ActualUAT}}</td>
      <td class="date">{{template "effectiveCell" .}}</td>
      {{template "deltaCell" .}}
    </tr>
    {{end}}
    {{else}}
    <tr><td class="empty" colspan="16">None</td></tr>
    {{end}}
  </tbody>
</table>
</div>
{{end}}
{{define "boardTable"}}
<div class="table-wrap">
<table>
  <thead>
    <tr>
      <th scope="col">Key</th>
      <th scope="col">Summary</th>
      <th scope="col">Developer</th>
      <th scope="col">Sprint</th>
      <th scope="col">Issue Type</th>
      <th scope="col">Priority</th>
      <th scope="col">Planned Hours</th>
      <th scope="col">Done Hours</th>
      <th scope="col">Hours Remaining / Overdone</th>
      <th scope="col">Delivery Team</th>
      <th scope="col">Status</th>
      <th scope="col">Planned UAT</th>
      <th scope="col">Amended UAT</th>
      <th scope="col">Actual UAT Date</th>
      <th scope="col">Effective UAT</th>
      <th scope="col">InfoSec Status</th>
      <th scope="col">InfoSec Sign-Off Date</th>
    </tr>
  </thead>
  <tbody>
    {{if .}}
    {{range .}}
    <tr {{template "rowAttrs" .}}>
      <td class="key"><a href="{{.JiraURL}}" target="_blank" rel="noopener noreferrer">{{.Key}}</a></td>
      <td class="summary">{{summaryLabel .Summary}}</td>
      <td class="assignee">{{developerName .AssigneeName .Assignee}}</td>
      <td class="sprint">{{sprintDisplay .Sprint}}</td>
      <td>{{orDash .IssueType}}</td>
      <td>{{orDash .Priority}}</td>
      <td class="date">{{orDash .PlannedEffort}}</td>
      <td class="date">{{orDash .DoneEffort}}</td>
      {{template "effortOutcomeCell" .}}
      <td>{{orDash .DeliveryTeam}}</td>
      <td>{{.Status}}</td>
      <td class="date">{{orDash .PlannedUAT}}</td>
      <td class="date">{{orDash .AmendedUAT}}</td>
      <td class="date">{{orDash .ActualUAT}}</td>
      <td class="date">{{template "effectiveCell" .}}</td>
      <td>{{orDash .InfoSecStatus}}</td>
      <td class="date">{{orDash .InfoSecSignOffDate}}</td>
    </tr>
    {{end}}
    {{else}}
    <tr><td class="empty" colspan="17">None</td></tr>
    {{end}}
  </tbody>
</table>
</div>
{{end}}
{{define "failureTable"}}
<div class="table-wrap">
<table>
  <thead>
    <tr>
      <th scope="col">Key</th>
      <th scope="col">Summary</th>
      <th scope="col">Developer</th>
      <th scope="col">Delivery Team</th>
      <th scope="col">Status</th>
      <th scope="col">Error</th>
    </tr>
  </thead>
  <tbody>
    {{if .Failures}}
    {{range .Failures}}
    <tr {{template "failureAttrs" .}}>
      <td class="key"><a href="{{jiraLink $.BaseURL .Key}}" target="_blank" rel="noopener noreferrer">{{.Key}}</a></td>
      <td class="summary">{{if .Summary}}{{.Summary}}{{else}}—{{end}}</td>
      <td class="assignee">{{developerName .AssigneeName .Assignee}}</td>
      <td>{{orDash .DeliveryTeam}}</td>
      <td>{{orDash .Status}}</td>
      <td>{{.Error}}</td>
    </tr>
    {{end}}
    {{else}}
    <tr><td class="empty" colspan="6">None</td></tr>
    {{end}}
  </tbody>
</table>
</div>
{{end}}
`
