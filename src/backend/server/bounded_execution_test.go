package server

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
	"refinery/src/backend/domain"
	"refinery/src/backend/store"
)

func TestSnapshotPublicationRollsBackRejectedMetadata(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	ctx := t.Context()
	columns := make([]string, maxColumns+1)
	for i := range columns {
		columns[i] = fmt.Sprintf("1 AS col_%d", i)
	}
	const view = "too_wide"
	if err := s.duckDB.CreateViewAs(ctx, view, "SELECT "+strings.Join(columns, ", ")); err != nil {
		t.Fatal(err)
	}
	ds := &domain.Dataset{ID: "too-wide"}
	if err := s.publishDatasetSnapshot(ctx, ds, view); !errors.Is(err, errMaterializationLimit) {
		t.Fatalf("publish error = %v, want materialization limit", err)
	}
	if _, err := os.Stat(s.store.DatasetSnapshotPath(ds.ID)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("snapshot should not remain after rejected metadata: %v", err)
	}
	if _, err := s.store.GetDataset(ds.ID); !errors.Is(err, store.ErrDatasetNotFound) {
		t.Fatalf("metadata should not be published: %v", err)
	}
}

func largeCSV(t *testing.T, s *Server, dir string) domain.Dataset {
	t.Helper()
	path := filepath.Join(dir, "large.csv")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := csv.NewWriter(file)
	if err := writer.Write([]string{"name", "email", "group"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= maxGoRows; i++ {
		if err := writer.Write([]string{" Alice ", "ALICE@example.com", strconv.Itoa(i % 100)}); err != nil {
			t.Fatal(err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	var ds domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/import", map[string]any{"filePath": path}, &ds)
	return ds
}

func TestLargeCleanupAndExportsNeverRequireGoMaterialization(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	ds := largeCSV(t, s, dir)
	if _, err := s.loadDataset(t.Context(), ds.ID, 0); err == nil {
		t.Fatal("unbounded Go loads must be refused")
	}
	var committed domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/transform/commit", map[string]any{
		"datasetId": ds.ID, "stepId": "trim", "spec": domain.TransformSpec{Column: "name", Op: domain.OpTrim},
	}, &committed)
	if committed.RowCount != maxGoRows+1 || committed.SnapshotPath == "" {
		t.Fatalf("disk commit: %+v", committed)
	}
	if got := lifecycleRows(t, s, committed.ID); len(got.Rows) != 100 || got.Rows[0]["name"] != "Alice" {
		t.Fatalf("paged commit: %+v", got)
	}

	var profile domain.Profile
	lifecycleRequest(t, s, http.MethodPost, "/profile/"+committed.ID, map[string]any{}, &profile)
	// Exact over every row, computed in DuckDB (the dataset exceeds the Go cap).
	if profile.TotalRows != maxGoRows+1 || len(profile.ColumnProfiles) != 3 {
		t.Fatalf("profile must cover all rows: %+v", profile)
	}
	name, group := profile.ColumnProfiles[0], profile.ColumnProfiles[2]
	if len(name.TopValues) != 1 || name.TopValues[0].Count != maxGoRows+1 {
		t.Fatalf("name top values: %+v", name.TopValues)
	}
	// group cycles 0..99, so "0" appears ceil(50001/100) = 501 times.
	if group.InferredType != domain.ColumnTypeInteger || group.TopValues[0].Value != "0" || group.TopValues[0].Count != 501 {
		t.Fatalf("group profile: %+v", group)
	}
	if profile.DuplicateRows != maxGoRows+1-100 {
		t.Fatalf("duplicates = %d, want %d", profile.DuplicateRows, maxGoRows+1-100)
	}

	for _, format := range []string{"csv", "parquet", "xlsx"} {
		path := filepath.Join(dir, "export."+format)
		lifecycleRequest(t, s, http.MethodPost, "/export", map[string]any{"datasetId": committed.ID, "outputPath": path}, nil)
		switch format {
		case "csv":
			file, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			reader := csv.NewReader(file)
			count := 0
			for {
				record, err := reader.Read()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				if count > 0 && record[0] != "Alice" {
					t.Fatalf("bad exported name %q", record[0])
				}
				count++
			}
			file.Close()
			if count != maxGoRows+2 {
				t.Fatalf("exported %d CSV records", count)
			}
		case "parquet":
			var imported domain.Dataset
			lifecycleRequest(t, s, http.MethodPost, "/import", map[string]any{"filePath": path}, &imported)
			if imported.RowCount != maxGoRows+1 || imported.SnapshotPath == "" {
				t.Fatalf("Parquet round trip: %+v", imported)
			}
		case "xlsx":
			file, err := excelize.OpenFile(path)
			if err != nil {
				t.Fatal(err)
			}
			rows, err := file.Rows("Sheet1")
			if err != nil {
				t.Fatal(err)
			}
			for range 2 { // header, then the first data row
				if !rows.Next() {
					t.Fatal("missing XLSX rows")
				}
			}
			values, err := rows.Columns()
			if err != nil || values[0] != "Alice" {
				t.Fatalf("XLSX data: %v, %v", values, err)
			}
			rows.Close()
			file.Close()
		}
	}
	wf := &domain.Workflow{ID: "large-run", Name: "Large cleanup", Steps: []domain.WorkflowStep{
		{ID: "trim", Position: 0, Type: domain.StepTypeTransform, Enabled: true, Config: domain.StepConfig{"column": "name", "op": "trim"}},
		{ID: "lower", Position: 1, Type: domain.StepTypeTransform, Enabled: true, Config: domain.StepConfig{"column": "email", "op": "lowercase"}},
		{ID: "dedup", Position: 2, Type: domain.StepTypeTransform, Enabled: true, Config: domain.StepConfig{"op": "dedup_rows", "params": map[string]any{"columns": []string{"group"}}}},
	}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	run := replayRun(t, s, wf.ID, "main", ds.ID, nil)
	if run.Status != domain.RunStatusSucceeded || run.Metrics.RowsIn != maxGoRows+1 || run.Metrics.RowsOut != 100 {
		t.Fatalf("large run: %+v", run)
	}
	for id, cached := range s.datasets {
		if len(cached.Rows) != 0 {
			t.Fatalf("dataset %s cached %d materialized rows", id, len(cached.Rows))
		}
	}
}

func TestLargeTransformsWithoutNativeSQLStayDiskBacked(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	ds := largeCSV(t, s, dir)
	// parse_date runs through the cell UDF: disk-backed, no Go row limit.
	var parsed domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/transform/commit", map[string]any{
		"datasetId": ds.ID, "stepId": "parse", "spec": domain.TransformSpec{Column: "name", Op: domain.OpParseDate},
	}, &parsed)
	if parsed.RowCount != maxGoRows+1 || parsed.SnapshotPath == "" {
		t.Fatalf("parse_date should stay disk-backed: %+v", parsed)
	}
	// A SQL expression runs in DuckDB, disk-backed and without the Go row
	// limit, in commits and workflow runs.
	var split domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/transform/commit", map[string]any{
		"datasetId": ds.ID, "stepId": "split",
		"spec": domain.TransformSpec{Op: domain.OpDerived, OutputColumn: "first", Params: map[string]any{"lang": "sql", "expression": `split_part(name, ' ', 1)`}},
	}, &split)
	if split.RowCount != maxGoRows+1 || split.SnapshotPath == "" {
		t.Fatalf("split should stay disk-backed: %+v", split)
	}
	wf := &domain.Workflow{ID: "split-large", Steps: []domain.WorkflowStep{{ID: "split", Type: domain.StepTypeTransform, Enabled: true, Config: domain.StepConfig{"op": "derived", "outputColumn": "first", "params": map[string]any{"lang": "sql", "expression": `split_part(name, ' ', 1)`}}}}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	run := replayRun(t, s, wf.ID, "main", ds.ID, nil)
	if run.Status != domain.RunStatusSucceeded || run.Metrics.RowsOut != maxGoRows+1 {
		t.Fatalf("large split run: %+v", run)
	}
}

func TestCancelledExportPreservesExistingFileAndCleansTemps(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	ds := importLifecycleCSV(t, s, dir)
	path := filepath.Join(dir, "output.csv")
	if err := os.WriteFile(path, []byte("keep previous output"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := s.exportDataset(ctx, ds.ID, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: path})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled export: %v", err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "keep previous output" {
		t.Fatal("cancelled export replaced existing output")
	}
	files, _ := filepath.Glob(filepath.Join(dir, ".refinery-export-*"))
	if len(files) != 0 {
		t.Fatalf("export temps left behind: %v", files)
	}
	if err := s.exportDataset(t.Context(), ds.ID, domain.DatasetSource{Type: domain.DatasetSourceParquet, FilePath: ds.SnapshotPath}); err == nil {
		t.Fatal("export overwrote a managed snapshot")
	}
}

func TestMetadataUndoSurvivesViewEviction(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	ds := importLifecycleCSV(t, s, dir)
	var committed domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/transform/commit", map[string]any{"datasetId": ds.ID, "stepId": "trim", "spec": domain.TransformSpec{Column: "name", Op: domain.OpTrim}}, &committed)
	for i := 0; i <= maxDatasetCacheSize; i++ {
		s.cacheDataset(&domain.Dataset{ID: fmt.Sprintf("evict-%d", i)})
	}
	lifecycleRequest(t, s, http.MethodPost, "/transform/revert", map[string]any{"datasetId": ds.ID, "stepId": "trim"}, nil)
	if got := lifecycleRows(t, s, ds.ID); len(got.Rows) != 3 || got.Rows[0]["name"] != " Alice " {
		t.Fatalf("metadata undo lost original data: %+v", got)
	}
}

func TestHTTPBudgetAndMetadataCache(t *testing.T) {
	handler := withOperationBudget(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		deadline, bounded := r.Context().Deadline()
		if !bounded || time.Until(deadline) > operationTimeout {
			t.Fatal("request is missing execution budget")
		}
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/health", nil))
	s := &Server{datasets: map[string]*domain.Dataset{}}
	for i := 0; i < maxDatasetCacheSize+5; i++ {
		s.cacheDataset(&domain.Dataset{ID: fmt.Sprint(i), Rows: []domain.Row{{"value": "x"}}, RowCount: 1})
	}
	if len(s.datasets) != maxDatasetCacheSize {
		t.Fatalf("cache holds %d entries, want %d", len(s.datasets), maxDatasetCacheSize)
	}
	for id, ds := range s.datasets {
		if ds.Rows != nil {
			t.Fatalf("cache kept rows for %s", id)
		}
	}
}
