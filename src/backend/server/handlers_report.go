package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"datamancer/src/backend/duckdb"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/report"
)

// RunReport renders a run as a self-contained HTML report. output names the
// exported file, if any.
func (s *Server) RunReport(run *domain.Run, output string) ([]byte, error) {
	name := run.WorkflowID
	if run.Provenance != nil {
		name = run.Provenance.WorkflowName
	} else if wf, err := s.store.GetWorkflow(run.WorkflowID); err == nil {
		name = wf.Name
	}
	source := func(ref string) string {
		if ds, err := s.store.GetDataset(ref); err == nil {
			if ds.Source.FilePath != "" {
				return filepath.Base(ds.Source.FilePath)
			}
			return ds.Name
		}
		return filepath.Base(ref)
	}
	data := report.Data{Workflow: name, Run: run, Output: output}
	data.Compare = s.compareReportData(run)
	references := map[string]bool{}
	for key := range run.ReferenceInputs {
		references[key] = true
	}
	for _, key := range slices.Sorted(func(yield func(string) bool) {
		for k := range run.InputFiles {
			if !yield(k) {
				return
			}
		}
	}) {
		input := report.Input{Name: key, Source: source(run.InputFiles[key])}
		if ref := run.ReferenceInputs[key]; references[key] && ref != nil {
			input.Mapping = ref.Binding.ColumnMappings
			if ref.Stats != nil {
				input.Rows = ref.Stats.Rows
			}
		} else {
			input.Name = "primary (" + key + ")"
			if run.Binding != nil {
				input.Mapping = run.Binding.ColumnMappings
			}
			if run.InputStats != nil {
				input.Rows = run.InputStats.Rows
			}
		}
		data.Inputs = append(data.Inputs, input)
	}
	if run.OutputDatasetID != "" {
		if ds, err := s.store.GetDataset(run.OutputDatasetID); err == nil {
			data.Columns = ds.Columns
		}
	}
	var buf bytes.Buffer
	if err := report.Write(&buf, data); err != nil {
		return nil, fmt.Errorf("render report: %w", err)
	}
	return buf.Bytes(), nil
}

func reportFingerprint(value any) string {
	b, _ := json.Marshal(value)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func reportText(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	b, err := json.Marshal(v)
	if err == nil {
		return string(b)
	}
	return fmt.Sprint(v)
}

func reportKey(row domain.Row) string {
	fixed := map[string]bool{"category": true, "field_result": true, "expected_raw_key": true, "actual_raw_key": true, "field": true, "expected": true, "actual": true, "expected_type": true, "actual_type": true, "delta": true, "tolerance": true, "reason": true, "row_count": true, "expected_row_ids": true, "actual_row_ids": true}
	keys := make([]string, 0)
	for k := range row {
		if !fixed[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	values := make([]any, 0, len(keys))
	for _, k := range keys {
		values = append(values, row[k])
	}
	b, _ := json.Marshal(values)
	return string(b)
}

func (s *Server) compareReportData(run *domain.Run) []*report.CompareData {
	if len(run.CompareSummaries) == 0 {
		return nil
	}
	stepIDs := make([]string, 0, len(run.CompareSummaries))
	for id := range run.CompareSummaries {
		stepIDs = append(stepIDs, id)
	}
	sort.Strings(stepIDs)
	inputFP := reportInputFingerprint(run)
	recipeFP := ""
	if run.Provenance != nil {
		recipeFP = run.Provenance.RecipeSHA256
	}
	data := make([]*report.CompareData, 0, len(stepIDs))
	for _, stepID := range stepIDs {
		summary := run.CompareSummaries[stepID]
		section := &report.CompareData{StepID: stepID, Summary: summary, InputFingerprint: inputFP, RecipeFingerprint: recipeFP}
		counts := []struct {
			name  string
			total int64
		}{{"duplicate_key", 0}, {"match", 0}, {"value_discrepancy", 0}, {"missing", 0}, {"unexpected", 0}}
		meta, metaErr := s.dataset(summary.FindingsDataset)
		for i := range counts {
			if metaErr != nil || summary.FindingsDataset == "" {
				continue
			}
			page, err := s.duckDB.QueryFindingsPage(context.Background(), meta.SnapshotPath, duckdb.FindingsQuery{Category: counts[i].name, Limit: 1}, maxPageBytes)
			if err == nil {
				counts[i].total = page.Total
			}
		}
		sort.Slice(counts, func(i, j int) bool { return counts[i].name < counts[j].name })
		const budget = 24
		nonempty := 0
		for _, c := range counts {
			if c.total > 0 {
				nonempty++
			}
		}
		remaining := budget
		for _, c := range counts {
			if c.total <= 0 {
				continue
			}
			allocation := remaining / nonempty
			if remaining%nonempty > 0 {
				allocation++
			}
			if allocation > int(c.total) {
				allocation = int(c.total)
			}
			remaining -= allocation
			nonempty--
			cat := report.CompareCategory{Name: c.name, Total: c.total}
			if c.name == domain.CompareValueDiscrepancy {
				cat.Tolerated = summary.Tolerated
			}
			if metaErr == nil && summary.FindingsDataset != "" {
				page, err := s.duckDB.QueryFindingsPage(context.Background(), meta.SnapshotPath, duckdb.FindingsQuery{Category: c.name, Limit: allocation}, maxPageBytes)
				if err == nil {
					for _, row := range page.Rows {
						cat.Samples = append(cat.Samples, report.CompareSample{Key: reportKey(row), ExpectedRawKey: reportText(row["expected_raw_key"]), ActualRawKey: reportText(row["actual_raw_key"]), Field: reportText(row["field"]), Result: reportText(row["field_result"]), Expected: reportText(row["expected"]), Actual: reportText(row["actual"]), Delta: reportText(row["delta"]), Tolerance: reportText(row["tolerance"]), Reason: reportText(row["reason"])})
					}
				}
			}
			cat.Shown = len(cat.Samples)
			cat.Omitted = c.total - int64(cat.Shown)
			section.Categories = append(section.Categories, cat)
		}
		data = append(data, section)
	}
	return data
}

func reportInputFingerprint(run *domain.Run) string {
	if run.Provenance == nil || len(run.Provenance.Snapshots) == 0 {
		return ""
	}
	parts := make([]string, 0, len(run.Provenance.Snapshots))
	for key, hash := range run.Provenance.Snapshots {
		parts = append(parts, key+"="+hash)
	}
	sort.Strings(parts)
	return reportFingerprint(parts)
}

// readinessReport renders the shareable report, which holds no cell values,
// keys or file paths.
func readinessReport(run *domain.Run) ([]byte, error) {
	var buf bytes.Buffer
	if err := report.WriteReadiness(&buf, run, reportInputFingerprint(run)); err != nil {
		return nil, fmt.Errorf("render readiness report: %w", err)
	}
	return buf.Bytes(), nil
}

// WriteReadinessReport writes a run's readiness report to path, privately and
// atomically, with the same path rules as the desktop export.
func (s *Server) WriteReadinessReport(run *domain.Run, path string) error {
	if err := CheckReportPath(path); err != nil {
		return err
	}
	if err := s.checkOutsideSnapshots("", path); err != nil {
		return err
	}
	html, err := readinessReport(run)
	if err != nil {
		return err
	}
	return publishReport(path, html)
}

// CheckReportPath refuses a report destination that is not an HTML file, so a
// mistyped path cannot replace a data file.
func CheckReportPath(path string) error {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm":
		return nil
	}
	return errors.New("report output must end in .html or .htm")
}

// handleRunReport writes a run's HTML report to outputPath.
func (s *Server) handleRunReport(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRun(r.PathValue("id"))
	if err != nil {
		s.writeErr(w, err)
		return
	}
	var req struct {
		OutputPath string `json:"outputPath"`
		Readiness  bool   `json:"readiness"`
	}
	if err := readBody(w, r, &req); err != nil || req.OutputPath == "" {
		writeError(w, http.StatusBadRequest, "outputPath is required")
		return
	}
	if err := CheckReportPath(req.OutputPath); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.checkOutsideSnapshots("", req.OutputPath); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var html []byte
	if req.Readiness {
		html, err = readinessReport(run)
	} else {
		html, err = s.RunReport(run, "")
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	if err := publishReport(req.OutputPath, html); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"outputPath": req.OutputPath})
}

// Atomically replace the chosen directory entry instead of writing through a
// link to an existing file. Keep reports private by default.
func publishReport(path string, contents []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".datamancer-report-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(contents); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return publishExport(file.Name(), path, false)
}
