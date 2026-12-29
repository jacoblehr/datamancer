package server

import (
	"net/http"
	"slices"
	"testing"

	"datamancer/src/backend/domain"
)

func newFileColumns(t *testing.T, s *Server, id string) []string {
	t.Helper()
	ds, err := s.dataset(id)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, column := range ds.Columns {
		names = append(names, column.Name)
	}
	return names
}

// A saved workflow runs on new files: a missing column no step reads is left
// out and recorded, a missing column a step reads stops the run, and replaying
// the run that left a column out still works.
func TestRunOnNewFileScopesRequiredColumns(t *testing.T) {
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, dir+"/metadata.db")
	defer closeServer()
	wf := &domain.Workflow{ID: "clean", Name: "Clean", ProjectID: "project-1", Steps: []domain.WorkflowStep{
		{ID: "trim", Name: "Trim whitespace", Type: domain.StepTypeTransform, Enabled: true,
			Config: domain.StepConfig{"column": "customer_id", "op": "trim"}},
		{ID: "off", Position: 1, Name: "Off", Type: domain.StepTypeTransform,
			Config: domain.StepConfig{"column": "notes", "op": "trim"}},
	}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	first := replayImport(t, s, dir, "first.csv", "customer_id,notes\n 00123 ,a\n123,b\n")
	if run := replayRun(t, s, wf.ID, "main", first.ID, nil); run.Status != domain.RunStatusSucceeded {
		t.Fatalf("first run: %+v", run)
	}

	next := replayImport(t, s, dir, "next.csv", "customer_id,score\n 00124 ,7\n")
	proposed := replayBind(t, s, wf.ID, next.ID, nil)
	if proposed.Status != domain.BindingStatusReady || !slices.Equal(proposed.NewColumns, []string{"score"}) {
		t.Fatalf("unused missing column: %+v", proposed)
	}
	run := replayRun(t, s, wf.ID, "main", next.ID, nil)
	if run.Status != domain.RunStatusSucceeded || !slices.Equal(run.DroppedColumns, []string{"notes"}) {
		t.Fatalf("run without notes: %+v", run)
	}
	if got := newFileColumns(t, s, run.OutputDatasetID); !slices.Equal(got, []string{"customer_id", "score"}) {
		t.Fatalf("output columns: %v", got)
	}

	var replayed domain.Run
	lifecycleRequest(t, s, http.MethodPost, "/runs/"+run.ID+"/replay", nil, &replayed)
	s.sched.Wait()
	lifecycleRequest(t, s, http.MethodGet, "/runs/"+replayed.ID, nil, &replayed)
	if replayed.Status != domain.RunStatusSucceeded {
		t.Fatalf("replay: %+v", replayed)
	}

	renamed := replayImport(t, s, dir, "renamed.csv", "account_id,notes\n1,a\n")
	blocked := replayBind(t, s, wf.ID, renamed.ID, nil)
	if blocked.Status != domain.BindingStatusBlocked || blocked.ColumnMappings[0].ActualName != "" ||
		!slices.Equal(blocked.ColumnMappings[0].UsedBy, []string{"Trim whitespace"}) {
		t.Fatalf("renamed used column: %+v", blocked)
	}
	// A client cannot waive a used column by claiming it is unused.
	claimed := blocked.ColumnMappings
	claimed[0].Unused, claimed[0].UsedBy = true, nil
	if got := replayBind(t, s, wf.ID, renamed.ID, claimed); got.Status != domain.BindingStatusBlocked {
		t.Fatalf("forged mapping: %+v", got)
	}
	if run := replayRun(t, s, wf.ID, "main", renamed.ID, nil); run.Status != domain.RunStatusFailed || run.OutputDatasetID != "" {
		t.Fatalf("renamed used column must not run: %+v", run)
	}

	// Unattended runs keep requiring every column.
	stored, err := s.store.GetWorkflow(wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	unattended := &domain.Run{ID: "unattended", WorkflowID: wf.ID, InputFiles: map[string]string{"main": next.ID}}
	if _, _, err := s.prepareRunInputs(t.Context(), unattended, stored, nil, true, false); err == nil {
		t.Fatal("unattended run accepted a missing column")
	}
}

// A reference file can carry a column its contract never saw. Leaving out the
// primary's column would let the reference's take its name in a join, so the
// run stops.
func TestRunOnNewFileChecksTheReferenceFile(t *testing.T) {
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, dir+"/metadata.db")
	defer closeServer()
	wf := &domain.Workflow{ID: "join", Name: "Join", ProjectID: "project-1", Steps: []domain.WorkflowStep{
		{ID: "join", Name: "Add tier", Type: domain.StepTypeTransform, Enabled: true,
			Config: domain.StepConfig{"op": "join", "params": map[string]any{"input": "tiers", "on": []any{"id"}, "how": "left"}}},
	}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	first := replayImport(t, s, dir, "first.csv", "id,notes\n1,a\n")
	tiers := replayImport(t, s, dir, "tiers.csv", "id,tier\n1,gold\n")
	prepare := func(primary, reference string) (*domain.Run, error) {
		stored, err := s.store.GetWorkflow(wf.ID)
		if err != nil {
			t.Fatal(err)
		}
		run := &domain.Run{ID: "run", WorkflowID: wf.ID, InputFiles: map[string]string{"main": primary, "tiers": reference}}
		_, _, err = s.prepareRunInputs(t.Context(), run, stored, nil, true, true)
		return run, err
	}
	if _, err := prepare(first.ID, tiers.ID); err != nil {
		t.Fatal(err)
	}
	next := replayImport(t, s, dir, "next.csv", "id\n1\n")
	if _, err := prepare(next.ID, tiers.ID); err != nil {
		t.Fatal(err)
	}
	wider := replayImport(t, s, dir, "wider.csv", "id,tier,notes\n1,gold,ref\n")
	run, err := prepare(next.ID, wider.ID)
	if err == nil || run.Binding.Status != domain.BindingStatusBlocked {
		t.Fatalf("reference with the omitted name: %v %+v", err, run.Binding)
	}
}

// A dedup whose "columns" is a single name compares whole rows, so leaving a
// column out would drop rows that differ only there.
func TestRunOnNewFileKeepsColumnsWholeRowDedupReads(t *testing.T) {
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, dir+"/metadata.db")
	defer closeServer()
	wf := &domain.Workflow{ID: "dedup", Name: "Dedup", ProjectID: "project-1", Steps: []domain.WorkflowStep{
		{ID: "dedup", Name: "Remove duplicates", Type: domain.StepTypeTransform, Enabled: true,
			Config: domain.StepConfig{"op": "dedup_rows", "params": map[string]any{"columns": "id"}}},
	}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	first := replayImport(t, s, dir, "first.csv", "id,notes\n1,a\n1,b\n")
	run := replayRun(t, s, wf.ID, "main", first.ID, nil)
	if run.Status != domain.RunStatusSucceeded || run.Metrics.RowsOut != 2 {
		t.Fatalf("first run: %+v", run)
	}
	next := replayImport(t, s, dir, "next.csv", "id\n1\n1\n")
	if got := replayBind(t, s, wf.ID, next.ID, nil); got.Status != domain.BindingStatusBlocked {
		t.Fatalf("preflight: %+v", got)
	}
	if run := replayRun(t, s, wf.ID, "main", next.ID, nil); run.Status != domain.RunStatusFailed || run.OutputDatasetID != "" {
		t.Fatalf("run: %+v", run)
	}
}

// The check before a run judges the references selected for it, as bound, and
// agrees with the run whichever way the saved contract differs from them.
func TestRunOnNewFilePreflightReadsSelectedReferences(t *testing.T) {
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, dir+"/metadata.db")
	defer closeServer()
	wf := &domain.Workflow{ID: "join", Name: "Join", ProjectID: "project-1", Steps: []domain.WorkflowStep{
		{ID: "join", Name: "Add tier", Type: domain.StepTypeTransform, Enabled: true,
			Config: domain.StepConfig{"op": "join", "params": map[string]any{"input": "tiers", "on": []any{"id"}, "how": "left"}}},
	}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	first := replayImport(t, s, dir, "first.csv", "id,notes\n1,a\n")
	next := replayImport(t, s, dir, "next.csv", "id\n1\n")
	tiers := replayImport(t, s, dir, "tiers.csv", "id,tier\n1,gold\n")
	wider := replayImport(t, s, dir, "wider.csv", "id,tier,notes\n1,gold,ref\n")
	renamed := replayImport(t, s, dir, "renamed.csv", "id,notes\n1,gold\n")
	preflight := func(primary string, reference map[string]any) domain.InputBinding {
		var b domain.InputBinding
		lifecycleRequest(t, s, http.MethodPost, "/bind", map[string]any{"workflowId": wf.ID, "datasetId": primary,
			"references": map[string]any{"tiers": reference}}, &b)
		return b
	}
	run := func(primary, reference string, mappings []domain.ColumnMapping) error {
		stored, err := s.store.GetWorkflow(wf.ID)
		if err != nil {
			t.Fatal(err)
		}
		r := &domain.Run{ID: "run", WorkflowID: wf.ID, InputFiles: map[string]string{"main": primary, "tiers": reference}}
		var approvals map[string]domain.InputBinding
		if mappings != nil {
			approvals = map[string]domain.InputBinding{"tiers": {DatasetID: reference, ContractID: "tiers", ColumnMappings: mappings}}
		}
		_, _, err = s.prepareRunInputs(t.Context(), r, stored, approvals, true, true)
		return err
	}
	// Capture the contracts from the first pair of files.
	replayBind(t, s, wf.ID, first.ID, nil)
	if err := run(first.ID, tiers.ID, nil); err != nil {
		t.Fatal(err)
	}
	// The reviewed mapping renames the reference's "notes" to "tier".
	mappings := []domain.ColumnMapping{{ExpectedName: "id", ActualName: "id"}, {ExpectedName: "tier", ActualName: "notes"}}
	for name, tc := range map[string]struct {
		reference string
		mappings  []domain.ColumnMapping
		ready     bool
	}{
		"matching reference":                 {tiers.ID, nil, true},
		"reference with the omitted name":    {wider.ID, nil, false},
		"name removed by a reviewed mapping": {renamed.ID, mappings, true},
	} {
		selection := map[string]any{"datasetId": tc.reference}
		if tc.mappings != nil {
			selection["columnMappings"] = tc.mappings
		}
		if got := preflight(next.ID, selection); (got.Status == domain.BindingStatusReady) != tc.ready {
			t.Errorf("%s: preflight %+v", name, got)
		}
		if err := run(next.ID, tc.reference, tc.mappings); (err == nil) != tc.ready {
			t.Errorf("%s: run %v", name, err)
		}
	}
}
