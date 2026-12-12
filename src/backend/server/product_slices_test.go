package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"refinery/src/backend/domain"
	"refinery/src/backend/importer"

	"github.com/xuri/excelize/v2"
)

func TestConfiguredImportPreviewAndSnapshot(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	file := filepath.Join(dir, "input.csv")
	if err := os.WriteFile(file, []byte("header note\nname;score\nAndr\xe9;2\n"), 0600); err != nil {
		t.Fatal(err)
	}
	header := 2
	source := domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: file,
		Import: &domain.FileImportOptions{Delimiter: ";", HeaderRow: &header, Encoding: "windows-1252"}}
	var preview importer.ImportPreview
	lifecycleRequest(t, s, http.MethodPost, "/import/preview", source, &preview)
	if len(preview.Rows) != 1 || preview.Rows[0][0] != "André" || preview.Columns[1] != "score" {
		t.Fatalf("preview: %+v", preview)
	}
	if all, err := s.store.ListAllDatasets(); err != nil || len(all) != 0 {
		t.Fatalf("preview published a dataset: %+v %v", all, err)
	}
	var ds domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/import", map[string]any{"source": source}, &ds)
	reloaded, err := s.store.GetDataset(ds.ID)
	if err != nil || reloaded.Source.Import == nil || reloaded.Source.Import.Delimiter != ";" || ds.RowCount != 1 {
		t.Fatalf("snapshot: %+v %v", reloaded, err)
	}
	xlsx := excelize.NewFile()
	defer xlsx.Close()
	if _, err := xlsx.NewSheet("Second"); err != nil {
		t.Fatal(err)
	}
	if err := xlsx.SetSheetRow("Second", "A1", &[]string{"second_sheet"}); err != nil {
		t.Fatal(err)
	}
	if err := xlsx.SetSheetRow("Second", "A2", &[]string{"selected"}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "book.xlsx")
	if err := xlsx.SaveAs(p); err != nil {
		t.Fatal(err)
	}
	source = domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: p, Import: &domain.FileImportOptions{Sheet: "Second"}}
	lifecycleRequest(t, s, http.MethodPost, "/import/preview", source, &preview)
	if len(preview.Sheets) != 2 || preview.Rows[0][0] != "selected" {
		t.Fatalf("worksheet preview: %+v", preview)
	}
	lifecycleRequest(t, s, http.MethodPost, "/import", map[string]any{"source": source}, &ds)
	if ds.Columns[0].Name != "second_sheet" {
		t.Fatalf("wrong worksheet: %+v", ds.Columns)
	}
}

func TestSnapshotTemplateRendersAndExportsSameReport(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	p := filepath.Join(dir, "data.csv")
	if err := os.WriteFile(p, []byte("name,optional\n<script>,\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ds, err := s.importDataset(t.Context(), domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: p}, "")
	if err != nil {
		t.Fatal(err)
	}
	var tpl domain.SnapshotReportTemplate
	lifecycleRequest(t, s, http.MethodPut, "/report-templates", domain.SnapshotReportTemplate{Title: "<title>", Counts: true, Missing: true, SampleRows: 1}, &tpl)
	var templates []domain.SnapshotReportTemplate
	lifecycleRequest(t, s, http.MethodGet, "/report-templates", nil, &templates)
	if len(templates) != 1 || templates[0] != tpl || tpl.ID == "" {
		t.Fatalf("templates: %+v", templates)
	}
	req := reportSelection{DatasetID: ds.ID, Template: tpl}
	var rendered map[string]string
	lifecycleRequest(t, s, http.MethodPost, "/reports/snapshot", req, &rendered)
	html := rendered["html"]
	if !strings.Contains(html, ds.ID) || !strings.Contains(html, "&lt;script&gt;") || strings.Contains(html, "<script>") {
		t.Fatalf("report failed to identify or escape its input")
	}
	req.OutputPath = filepath.Join(dir, "report.html")
	lifecycleRequest(t, s, http.MethodPost, "/reports/snapshot", req, nil)
	file, err := os.ReadFile(req.OutputPath)
	if err != nil || string(file) != html {
		t.Fatalf("export differed from inline HTML: %v", err)
	}
}

func TestInboxApprovalCanUseAndSaveActualSourceColumn(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	wf := &domain.Workflow{Name: "Review"}
	wf.InputContracts = []domain.InputContract{{ID: "main", Schema: []domain.ColumnContract{{Name: "name", Type: domain.ColumnTypeString, Required: true}}}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	inbox := filepath.Join(dir, "inbox")
	if err := os.Mkdir(inbox, 0700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(inbox, "renamed.csv")
	if err := os.WriteFile(p, []byte("person\nAda\n"), 0600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	base := "/workflows/" + wf.ID + "/automation"
	lifecycleRequest(t, s, http.MethodPut, base, map[string]any{"enabled": true, "trigger": "watch", "folder": inbox, "runExisting": true}, nil)
	s.CheckAutomations(t.Context(), time.Now())
	var status AutomationStatus
	lifecycleRequest(t, s, http.MethodGet, base, nil, &status)
	if len(status.Jobs) != 1 || status.Jobs[0].State != domain.AutomationNeedsReview {
		t.Fatalf("job: %+v", status.Jobs)
	}
	job := status.Jobs[0]
	var reviewed domain.AutomationJob
	lifecycleRequest(t, s, http.MethodPost, base+"/jobs/"+job.ID+"/retry", inboxApproval{RunID: job.Event.RunID, SaveAliases: true,
		Mappings: map[string][]domain.ColumnMapping{"main": {{ExpectedName: "name", ActualName: "person"}}}}, &reviewed)
	if reviewed.State != domain.AutomationSucceeded {
		t.Fatalf("approved retry failed: %+v", reviewed)
	}
	fresh, err := s.store.GetWorkflow(wf.ID)
	if err != nil || len(fresh.InputContracts[0].Schema[0].Aliases) != 1 || fresh.InputContracts[0].Schema[0].Aliases[0] != "person" {
		t.Fatalf("alias not saved: %+v %v", fresh, err)
	}
}

func TestFailedCheckGivesBoundedRowPositions(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	p := filepath.Join(dir, "duplicate.csv")
	if err := os.WriteFile(p, []byte("id,note\n1,secret\n1,private\n2,normal\n"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := s.RunHeadless(t.Context(), `version: workflow.v1
name: Test uniqueness
steps:
  - {id: by-id, name: Unique IDs, type: transform, op: assert, params: {check: unique, columns: [id]}}
`, p, filepath.Join(dir, "out.csv"))
	if !IsCheckFailed(err) || result.Run.CheckFailure == nil || result.Run.CheckFailure.StepName != "Unique IDs" {
		t.Fatalf("missing check detail: %+v %v", result, err)
	}
	var sample struct{ Positions []int64 }
	lifecycleRequest(t, s, http.MethodGet, "/runs/"+result.Run.ID+"/check-sample", nil, &sample)
	if len(sample.Positions) != 1 || sample.Positions[0] != 2 {
		t.Fatalf("unexpected sample: %+v", sample)
	}
}
