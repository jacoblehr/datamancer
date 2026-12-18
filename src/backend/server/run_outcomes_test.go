package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"datamancer/src/backend/domain"
)

// A run's recorded outcome (status, message, metrics, output) is the contract
// the desktop, the CLI and automations all read back from the store.
func TestRunOutcomesAreRecorded(t *testing.T) {
	cases := []struct {
		name       string
		steps      string
		wantStatus domain.RunStatus
		wantError  string
		checkFail  bool
	}{
		{
			name:       "success",
			steps:      `  - {id: trim, name: Trim names, type: transform, column: name, op: trim}`,
			wantStatus: domain.RunStatusSucceeded,
		},
		{
			name:       "named check failure",
			steps:      `  - {id: by-count, name: Enough rows, type: transform, op: assert, params: {check: row_count, min: 10}}`,
			wantStatus: domain.RunStatusFailed,
			wantError:  `step "Enough rows": check failed: 3 rows, expected at least 10`,
			checkFail:  true,
		},
		{
			name:       "unnamed step is labelled by its ID",
			steps:      `  - {id: by-count, type: transform, op: assert, params: {check: row_count, min: 10}}`,
			wantStatus: domain.RunStatusFailed,
			wantError:  `step "by-count": check failed: 3 rows, expected at least 10`,
			checkFail:  true,
		},
		{
			name:       "check wording in an invalid column name is not a check failure",
			steps:      `  - {id: by-id, type: transform, op: assert, params: {check: unique, columns: ["check failed: missing"]}}`,
			wantStatus: domain.RunStatusFailed,
			wantError:  `step "by-id": check unique: column "check failed: missing" not found`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			s, _ := lifecycleServer(t, filepath.Join(dir, "datamancer.db"))
			input := filepath.Join(dir, "in.csv")
			if err := os.WriteFile(input, []byte("name\n Alice \n Bob \n Carol \n"), 0o600); err != nil {
				t.Fatal(err)
			}
			result, err := s.RunHeadless(t.Context(), "version: workflow.v1\nname: Outcome\nsteps:\n"+tc.steps+"\n", input, filepath.Join(dir, "out.csv"))
			if result == nil || result.Run == nil {
				t.Fatalf("no run recorded: %v", err)
			}
			if (err == nil) != (tc.wantStatus == domain.RunStatusSucceeded) || IsCheckFailed(err) != tc.checkFail {
				t.Fatalf("error = %v", err)
			}
			stored, getErr := s.store.GetRun(result.Run.ID)
			if getErr != nil {
				t.Fatal(getErr)
			}
			if stored.Status != tc.wantStatus || stored.FinishedAt == nil {
				t.Fatalf("stored run: status %q, finished %v", stored.Status, stored.FinishedAt)
			}
			if stored.Error != tc.wantError {
				t.Fatalf("stored error = %q, want %q", stored.Error, tc.wantError)
			}
			if (stored.CheckFailure != nil) != tc.checkFail {
				t.Fatalf("check failure = %+v", stored.CheckFailure)
			}
			if tc.wantStatus == domain.RunStatusSucceeded {
				if stored.Metrics.RowsIn != 3 || stored.Metrics.RowsOut != 3 || stored.OutputDatasetID == "" || len(stored.StepDatasetIDs) != 1 {
					t.Fatalf("succeeded run: %+v", stored)
				}
			} else if stored.OutputDatasetID != "" {
				t.Fatalf("failed run published output %q", stored.OutputDatasetID)
			}
		})
	}
}

func TestCancelledRunIsRecordedAsCancelled(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "datamancer.db"))
	ds := importLifecycleCSV(t, s, dir)
	wf := &domain.Workflow{ID: "wf-cancel", Name: "Cancel", Steps: []domain.WorkflowStep{{
		ID: "trim", Enabled: true, Type: domain.StepTypeTransform, Config: map[string]any{"column": "name", "op": "trim"},
	}}}
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	run := &domain.Run{ID: "run-cancel", WorkflowID: wf.ID, Status: domain.RunStatusRunning, StartedAt: time.Now(), InputFiles: map[string]string{"input": ds.ID}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.executeRun(ctx, run, wf); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	stored, err := s.store.GetRun(run.ID)
	if err != nil || stored.Status != domain.RunStatusCancelled || stored.Error == "" || stored.FinishedAt == nil {
		t.Fatalf("stored run: %+v, %v", stored, err)
	}
}
