// Package report renders a run as a self-contained HTML page (inline CSS, no
// scripts or external resources) to hand to whoever receives the data: what
// went in, how columns were matched, what changed since the previous run,
// what each step did, and what came out.
package report

import (
	"fmt"
	"html/template"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"datamancer/src/backend/domain"
)

// Input describes one run input for the report.
type Input struct {
	Name    string // "primary" or the reference input ID
	Source  string // file name or dataset name
	Rows    int64
	Mapping []domain.ColumnMapping
}

// Data is everything the report shows.
type Data struct {
	Workflow string
	Run      *domain.Run
	Inputs   []Input
	Output   string // output file, if exported
	Columns  []domain.Column
	Compare  []*CompareData
}

// CompareData is the bounded, deterministic compare section of a report.
type CompareData struct {
	StepID            string
	Summary           domain.CompareSummary
	InputFingerprint  string
	RecipeFingerprint string
	Categories        []CompareCategory
}

type CompareCategory struct {
	Name    string
	Total   int64
	Shown   int
	Omitted int64
	// Tolerated is how many of Total are within tolerance.
	Tolerated int64
	Samples   []CompareSample
}

type CompareSample struct {
	Key, ExpectedRawKey, ActualRawKey, Field, Result, Expected, Actual, Delta, Tolerance, Reason string
}

type emptied struct {
	Column string
	Count  int64
}

type stepRow struct {
	ReferenceEmptied []emptied
	Index            int
	Name             string
	Op               string
	RowsIn           int64
	RowsOut          int64
	Emptied          []emptied
}

var page = template.Must(template.New("report").Funcs(template.FuncMap{
	"num":  func(n int64) string { return groupThousands(n) },
	"time": func(t time.Time) string { return t.Format("2006-01-02 15:04:05 MST") },
	"dur":  func(d time.Duration) string { return d.Round(time.Millisecond).String() },
	"renamed": func(m domain.ColumnMapping) bool {
		return !m.Missing && m.ActualName != "" && m.ActualName != m.ExpectedName
	},
	"delta": func(a, b int64) string {
		if a == b {
			return ""
		}
		return fmt.Sprintf("%+d", b-a)
	},
}).Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>{{.Workflow}} · run report</title>
<style>
body{font:14px/1.5 system-ui,sans-serif;color:#1f2328;max-width:900px;margin:2rem auto;padding:0 1rem}
h1{font-size:1.4rem;margin:0}h2{font-size:1rem;margin:2rem 0 .5rem;border-bottom:1px solid #d0d7de;padding-bottom:.25rem}
.meta{color:#59636e}.ok{color:#1a7f37}.warn{color:#9a6700}.bad{color:#cf222e}
table{border-collapse:collapse;width:100%}th,td{text-align:left;padding:.3rem .5rem;border-bottom:1px solid #eaeef2;vertical-align:top}
th{color:#59636e;font-weight:600}td.n{text-align:right;font-variant-numeric:tabular-nums}code{font-size:.9em}
.pill{display:inline-block;padding:0 .5rem;border-radius:1rem;font-weight:600}.pill.ok{background:#dafbe1}.pill.bad{background:#ffebe9}
</style></head><body>
<h1>{{.Workflow}}</h1>
<p class="meta">Run <code>{{.Run.ID}}</code> · started {{time .Run.StartedAt}}{{if .Run.FinishedAt}} · took {{dur .Run.Metrics.Duration}}{{end}}</p>
<p>{{if eq (print .Run.Status) "succeeded"}}<span class="pill ok">Succeeded</span> {{num .Run.Metrics.RowsIn}} rows in → <strong>{{num .Run.Metrics.RowsOut}} {{.Run.OutputLabel}}</strong>{{if .Output}} → <code>{{.Output}}</code>{{end}}
{{else}}<span class="pill bad">{{.Run.Status}}</span> {{.Run.Error}}{{end}}</p>

<h2>Run provenance</h2>
{{with .Run.Provenance}}
<p>Recipe SHA-256 <code>{{.RecipeSHA256}}</code><br>Engine <code>{{.Engine}}</code></p>
{{if .Snapshots}}<ul>{{range $name, $id := .Snapshots}}<li>{{$name}} snapshot: <code>{{$id}}</code></li>{{end}}</ul>{{else}}<p class="meta">No input snapshots were recorded.</p>{{end}}
{{else}}<p class="meta">Provenance unavailable for this run.</p>{{end}}
{{if .Run.ReplayedFrom}}<p>Replay of <code>{{.Run.ReplayedFrom}}</code></p>{{end}}

<h2>Inputs</h2>
<table><tr><th>Input</th><th>Source</th><th class="n">Rows</th><th>Columns</th></tr>
{{range .Inputs}}<tr><td>{{.Name}}</td><td><code>{{.Source}}</code></td><td class="n">{{num .Rows}}</td>
<td>{{range .Mapping}}{{if renamed .}}<div><code>{{.ActualName}}</code> → <code>{{.ExpectedName}}</code></div>{{end}}{{if .Missing}}<div class="bad">missing <code>{{.ExpectedName}}</code></div>{{end}}{{end}}
{{if .Mapping}}<span class="meta">{{len .Mapping}} columns matched to the contract</span>{{end}}</td></tr>{{end}}
</table>

<h2>Changes since the previous run</h2>
{{if not .Run.PreviousRunID}}<p class="meta">{{if .Run.ReplayedFrom}}Replays are not compared with earlier runs or saved as a baseline.{{else if eq .Run.Status "succeeded"}}No earlier successful run; this input is now the baseline.{{else if .Run.InputStats}}No earlier successful run; this input was not saved as a baseline.{{else}}Not compared with an earlier run; this input was not saved as a baseline.{{end}}</p>
{{else if not .Run.Drift}}<p class="ok">No input drift detected.</p>
{{else}}<table><tr><th>Where</th><th>Change</th></tr>
{{range .Run.Drift}}<tr><td><code>{{if .InputID}}{{.InputID}}.{{end}}{{or .Column "dataset"}}</code></td><td class="warn">{{.Message}}</td></tr>{{end}}
</table>{{end}}

{{with .Steps}}<h2>Steps</h2>
<table><tr><th>#</th><th>Step</th><th class="n">Rows in</th><th class="n">Rows out</th><th>Values emptied</th></tr>
{{range .}}<tr><td>{{.Index}}</td><td>{{.Name}} <span class="meta">({{.Op}})</span></td><td class="n">{{num .RowsIn}}</td><td class="n">{{num .RowsOut}} <span class="meta">{{delta .RowsIn .RowsOut}}</span></td>
<td>{{range .Emptied}}<div class="warn">{{num .Count}} in <code>{{.Column}}</code></div>{{end}}{{range .ReferenceEmptied}}<div class="warn">{{num .Count}} in reference <code>{{.Column}}</code></div>{{end}}</td></tr>{{end}}
</table>{{end}}

{{range .Compare}}<h2>Comparison: <code>{{.StepID}}</code></h2>
<p>Blocking policy (<code>fail_on</code>): {{range $i, $c := .Summary.FailOn}}{{if $i}}, {{end}}<code>{{$c}}</code>{{else}}none, findings do not reject the run{{end}}<br>
Input fingerprint <code>{{.InputFingerprint}}</code><br>Recipe fingerprint <code>{{.RecipeFingerprint}}</code></p>
<table><tr><th>Summary</th><th class="n">Count</th></tr>
<tr><td>Expected rows</td><td class="n">{{num .Summary.ExpectedRows}}</td></tr><tr><td>Actual rows</td><td class="n">{{num .Summary.ActualRows}}</td></tr>
<tr><td>Expected unique keys</td><td class="n">{{num .Summary.ExpectedUnique}}</td></tr><tr><td>Actual unique keys</td><td class="n">{{num .Summary.ActualUnique}}</td></tr>
<tr><td>Expected duplicate keys</td><td class="n">{{num .Summary.ExpectedDupes}}</td></tr><tr><td>Actual duplicate keys</td><td class="n">{{num .Summary.ActualDupes}}</td></tr>
<tr><td>Expected null keys</td><td class="n">{{num .Summary.ExpectedNulls}}</td></tr><tr><td>Actual null keys</td><td class="n">{{num .Summary.ActualNulls}}</td></tr>
<tr><td>Paired by key</td><td class="n">{{num .Summary.Matched}}</td></tr><tr><td>Field differences</td><td class="n">{{num .Summary.Discrepant}}{{if .Summary.Tolerated}} <span class="meta">including {{num .Summary.Tolerated}} within tolerance</span>{{end}}</td></tr>
<tr><td>Missing</td><td class="n">{{num .Summary.Missing}}</td></tr><tr><td>Unexpected</td><td class="n">{{num .Summary.Unexpected}}</td></tr>
<tr><td>Within tolerance (tolerated)</td><td class="n">{{num .Summary.Tolerated}}</td></tr><tr><td>Fields compared</td><td class="n">{{num .Summary.FieldsCompared}}</td></tr></table>
{{if .Summary.OneSidedColumns}}<p class="meta">One-sided columns: {{range $i, $c := .Summary.OneSidedColumns}}{{if $i}}, {{end}}{{$c.Name}} ({{$c.Side}}){{end}}</p>{{end}}
{{range .Categories}}<h3>{{.Name}} <span class="meta">({{num .Total}} total; shown {{.Shown}}, omitted {{num .Omitted}}{{if .Tolerated}}; total includes {{num .Tolerated}} within tolerance{{end}})</span></h3>
{{if .Samples}}<table><tr><th>Key</th><th>Field</th><th>Result</th><th>Expected</th><th>Actual</th><th>Delta</th></tr>{{range .Samples}}<tr><td><code>{{.Key}}</code><br><span class="meta">{{.ExpectedRawKey}} → {{.ActualRawKey}}</span></td><td>{{.Field}}</td><td>{{.Result}}</td><td>{{.Expected}}</td><td>{{.Actual}}</td><td>{{.Delta}} <span class="meta">tol {{.Tolerance}}</span></td></tr>{{end}}</table>{{end}}
{{end}}{{end}}

{{with .Columns}}<h2>Output columns</h2>
<table><tr><th>Column</th><th>Type</th></tr>{{range .}}<tr><td><code>{{.Name}}</code></td><td>{{.Type}}</td></tr>{{end}}</table>{{end}}

<p class="meta" style="margin-top:2rem">Generated by Datamancer.</p>
</body></html>
`))

// Write renders the report.
func Write(w io.Writer, d Data) error {
	var steps []stepRow
	for i, m := range d.Run.StepMetrics {
		row := stepRow{Index: i + 1, Name: m.Name, Op: m.Op, RowsIn: m.RowsIn, RowsOut: m.RowsOut}
		for _, column := range slices.Sorted(maps.Keys(m.NewNulls)) {
			row.Emptied = append(row.Emptied, emptied{column, m.NewNulls[column]})
		}
		for _, column := range slices.Sorted(maps.Keys(m.ReferenceNewNulls)) {
			row.ReferenceEmptied = append(row.ReferenceEmptied, emptied{column, m.ReferenceNewNulls[column]})
		}
		steps = append(steps, row)
	}
	return page.Execute(w, struct {
		Data
		Steps []stepRow
	}{d, steps})
}

type readinessSection struct {
	Verdict       string
	BlockerFields int64
	domain.CompareSummary
}

var readinessPage = template.Must(template.New("readiness").Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><title>Migration readiness</title>
<style>body{font:1rem/1.5 system-ui,sans-serif;max-width:54rem;margin:2rem auto;padding:0 1rem}dt{font-weight:bold}dd{margin:0 0 .5rem}code{overflow-wrap:anywhere}</style>
<h1>Migration readiness</h1><p>Run <code>{{.Run.ID}}</code> · {{.State}}</p>
<p>Only the declared checks are covered. Source rows, finding values, file paths and run logs are omitted.</p>
{{if .Run.Provenance}}<p>Recipe fingerprint: <code>{{.Run.Provenance.RecipeSHA256}}</code></p>{{end}}
{{if .InputFingerprint}}<p>Input fingerprint: <code>{{.InputFingerprint}}</code></p>{{end}}
{{range .Sections}}<section><h2>{{.StepID}}: {{.Verdict}}{{if .ReferenceEmptied}} (reference values were emptied, see below){{end}}</h2><dl>
<dt>Coverage</dt><dd>{{.ExpectedRows}} legacy rows; {{.ActualRows}} replacement rows; {{.FieldsCompared}} mapped fields</dd>
{{if .ComparedFields}}<dt>Mapped legacy fields</dt><dd>{{range .ComparedFields}}<code>{{.}}</code> {{end}}</dd>{{end}}
{{if .ExcludedColumns}}<dt>Excluded columns</dt><dd>{{range .ExcludedColumns}}<code>{{.Name}}</code> ({{.Side}}); {{end}}</dd>{{end}}
<dt>Finding counts</dt><dd>{{.Missing}} missing records; {{.Unexpected}} unexpected records; {{.BlockerFields}} out-of-tolerance field findings; {{.Tolerated}} tolerated fields</dd>
<dt>Key problems</dt><dd>Duplicate-key rows: {{.ExpectedDupes}} legacy, {{.ActualDupes}} replacement. Null-key rows: {{.ExpectedNulls}} legacy, {{.ActualNulls}} replacement.</dd>
<dt>Tolerance</dt><dd>{{if not .TolerancesRecorded}}Not recorded for this run{{else}}{{range .Tolerances}}<code>{{.Field}}</code>:{{if .Absolute}} absolute {{.Absolute}}{{end}}{{if .Relative}} relative {{.Relative}}{{end}}; {{else}}None (exact comparison){{end}}{{end}}</dd>
<dt>Values emptied by reference parsing</dt><dd>{{if not .TolerancesRecorded}}Not recorded for this run{{else if .ReferenceEmptied}}{{range $column, $count := .ReferenceEmptied}}<code>{{$column}}</code>: {{$count}}; {{end}}Two empty values compare as equal, so check these columns before relying on the result.{{else}}None counted{{end}}</dd>
<dt>Blocking policy</dt><dd>{{range .FailOn}}{{.}}; {{else}}No blocking categories configured{{end}}</dd>
</dl></section>{{else}}<p>Could not verify: no comparison evidence was recorded.</p>{{end}}
</html>`))

// readinessState says how far the run got, without the raw status: a tripped
// gate stops the output, but the comparison itself finished.
func readinessState(run *domain.Run, compared bool) string {
	switch run.Status {
	case domain.RunStatusSucceeded:
		return "run finished"
	case domain.RunStatusCancelled:
		return "run cancelled"
	case domain.RunStatusFailed:
		if run.CheckFailure != nil && compared {
			return "comparison finished, output held back by checks"
		}
		return "run could not finish"
	}
	return "run in progress"
}

// WriteReadiness renders a shareable report without querying or exposing finding rows.
func WriteReadiness(w io.Writer, run *domain.Run, inputFingerprint string) error {
	sections := make([]readinessSection, 0, len(run.CompareSummaries))
	for _, id := range slices.Sorted(maps.Keys(run.CompareSummaries)) {
		summary := run.CompareSummaries[id]
		verdict := "Could not verify (partial evidence)"
		switch {
		case run.Status == domain.RunStatusFailed && summary.GateFailed && run.CheckFailure != nil && run.CheckFailure.StepID == id:
			verdict = "Verified with blockers"
		case run.Status == domain.RunStatusSucceeded && !summary.GateFailed:
			verdict = "Passed declared checks"
		}
		sections = append(sections, readinessSection{verdict, max(0, summary.Discrepant-summary.Tolerated), summary})
	}
	return readinessPage.Execute(w, struct {
		Run              *domain.Run
		State            string
		Sections         []readinessSection
		InputFingerprint string
	}{run, readinessState(run, len(sections) > 0), sections, inputFingerprint})
}

func groupThousands(n int64) string {
	s := fmt.Sprint(n)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}
