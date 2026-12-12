package server

import (
	"bytes"
	"context"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"refinery/src/backend/domain"

	"github.com/google/uuid"
)

func validateReportTemplate(t domain.SnapshotReportTemplate) bool {
	return strings.TrimSpace(t.Title) != "" && utf8.RuneCountInString(t.Title) <= 120 &&
		t.SampleRows >= 0 && t.SampleRows <= 20 && (t.Counts || t.Missing || t.SampleRows > 0)
}

func (s *Server) handleListReportTemplates(w http.ResponseWriter, _ *http.Request) {
	items, err := s.store.ListReportTemplates()
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleSaveReportTemplate(w http.ResponseWriter, r *http.Request) {
	var t domain.SnapshotReportTemplate
	if err := readBody(w, r, &t); err != nil || !validateReportTemplate(t) {
		writeError(w, http.StatusBadRequest, "provide a title and at least one block, with no more than 20 sample rows")
		return
	}
	t.Title = strings.TrimSpace(t.Title)
	if t.ID == "" {
		t.ID = uuid.NewString()
	} else if _, err := uuid.Parse(t.ID); err != nil {
		writeError(w, http.StatusBadRequest, "invalid template ID")
		return
	}
	if err := s.store.SaveReportTemplate(t); err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

type reportSelection struct {
	DatasetID  string                        `json:"datasetId"`
	RunID      string                        `json:"runId"`
	Template   domain.SnapshotReportTemplate `json:"template"`
	OutputPath string                        `json:"outputPath"`
}

type reportColumn struct {
	Name  string
	Nulls int64
	Max   int64
}

type snapshotReport struct {
	Template                             domain.SnapshotReportTemplate
	Name, DatasetID, RunID, RecipeDigest string
	RowCount                             int64
	ColumnCount                          int
	Columns                              []reportColumn
	Rows                                 [][]string
}

var snapshotPage = template.Must(template.New("snapshot").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>{{.Template.Title}}</title>
<style>body{font:14px/1.5 system-ui,sans-serif;color:#1f2328;padding:1rem;max-width:70rem;margin:auto}h1{font-size:1.5rem}h2{font-size:1rem}code{overflow-wrap:anywhere}table{border-collapse:collapse;width:100%}th,td{text-align:left;padding:.3rem .5rem;border-bottom:1px solid #d0d7de}meter{width:8rem}section{overflow-x:auto}</style></head>
<body><h1>{{.Template.Title}}</h1><p>{{.Name}} · snapshot <code>{{.DatasetID}}</code>{{if .RunID}} · run <code>{{.RunID}}</code>{{end}}</p>
{{if .RecipeDigest}}<p>Recipe SHA-256 <code>{{.RecipeDigest}}</code></p>{{end}}
{{if .Template.Counts}}<h2>Summary</h2><p>{{.RowCount}} rows · {{.ColumnCount}} columns</p>{{end}}
{{if .Template.Missing}}<h2>Missing values · first {{len .Columns}} columns</h2><section><table><tr><th>Column</th><th>Missing</th></tr>
{{range .Columns}}<tr><td>{{.Name}}</td><td><meter min="0" max="{{.Max}}" value="{{.Nulls}}"></meter> {{.Nulls}}</td></tr>{{end}}
</table></section>{{end}}
{{if .Template.SampleRows}}<h2>Sample · {{len .Rows}} rows</h2><section><table><tr>{{range .Columns}}<th>{{.Name}}</th>{{end}}</tr>
{{range .Rows}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{end}}</table></section>{{end}}
</body></html>`))

func (s *Server) renderSnapshotReport(ctx context.Context, req reportSelection) ([]byte, error) {
	s.snapshotWork.RLock()
	defer s.snapshotWork.RUnlock()
	data := snapshotReport{Template: req.Template, DatasetID: req.DatasetID, RunID: req.RunID}
	if req.RunID != "" {
		run, err := s.store.GetRun(req.RunID)
		if err != nil || run.Status != domain.RunStatusSucceeded || len(run.Artifacts) == 0 {
			return nil, fmt.Errorf("completed run output is unavailable")
		}
		data.DatasetID, _ = run.Artifacts[0].Meta["datasetId"].(string)
		if run.Provenance != nil {
			data.RecipeDigest = run.Provenance.RecipeSHA256
		}
	}
	ds, err := s.bindingDataset(ctx, data.DatasetID)
	if err != nil || ds.SnapshotPath == "" || s.duckDB == nil {
		return nil, fmt.Errorf("selected snapshot is unavailable")
	}
	if _, err := os.Stat(ds.SnapshotPath); err != nil {
		return nil, fmt.Errorf("selected snapshot is unavailable")
	}
	data.Name, data.RowCount, data.ColumnCount = ds.Name, ds.RowCount, len(ds.Columns)
	columns := ds.Columns[:min(len(ds.Columns), 24)]
	var nulls map[string]int64
	if req.Template.Missing && len(columns) > 0 {
		_, nulls, err = s.duckDB.NullCounts(ctx, ds.SnapshotPath, columns)
		if err != nil {
			return nil, err
		}
	}
	for _, col := range columns {
		data.Columns = append(data.Columns, reportColumn{col.Name, nulls[col.Name], max(1, ds.RowCount)})
	}
	if req.Template.SampleRows > 0 {
		rows, _, err := s.getDatasetPage(ctx, ds.ID, 0, req.Template.SampleRows)
		if err != nil {
			return nil, fmt.Errorf("cannot read bounded report sample: %w", err)
		}
		for _, row := range rows {
			values := make([]string, len(columns))
			for i, col := range columns {
				if value := row[col.Name]; value != nil {
					text := []rune(fmt.Sprint(value))
					values[i] = string(text[:min(200, len(text))])
				}
			}
			data.Rows = append(data.Rows, values)
		}
	}
	var html bytes.Buffer
	err = snapshotPage.Execute(&html, data)
	return html.Bytes(), err
}

func (s *Server) handleSnapshotReport(w http.ResponseWriter, r *http.Request) {
	var req reportSelection
	if err := readBody(w, r, &req); err != nil || (req.DatasetID == "") == (req.RunID == "") || !validateReportTemplate(req.Template) {
		writeError(w, http.StatusBadRequest, "select exactly one dataset or completed run and a valid template")
		return
	}
	html, err := s.renderSnapshotReport(r.Context(), req)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if req.OutputPath == "" {
		writeJSON(w, http.StatusOK, map[string]string{"html": string(html)})
		return
	}
	if !strings.EqualFold(filepath.Ext(req.OutputPath), ".html") {
		writeError(w, http.StatusBadRequest, "report path must end in .html")
		return
	}
	if err := os.WriteFile(req.OutputPath, html, 0600); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"outputPath": req.OutputPath})
}
