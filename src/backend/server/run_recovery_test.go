package server

import (
	"errors"
	"testing"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/events"
	"datamancer/src/backend/store"
)

func TestStartupFailsOrphanedRuns(t *testing.T) {
	st := openTestStore(t)
	saveWorkflowFixtures(t, st, "wf")
	finished := time.Now()
	runs := []*domain.Run{
		{ID: "orphan-running", WorkflowID: "wf", Status: domain.RunStatusRunning, StartedAt: time.Now()},
		{ID: "orphan-pending", WorkflowID: "wf", Status: domain.RunStatusPending, StartedAt: time.Now()},
		{ID: "done", WorkflowID: "wf", Status: domain.RunStatusSucceeded, StartedAt: time.Now(), FinishedAt: &finished},
	}
	for _, run := range runs {
		if err := st.SaveRun(run); err != nil {
			t.Fatal(err)
		}
	}

	newTestServer(t, st, events.New())

	for _, id := range []string{"orphan-running", "orphan-pending"} {
		run, err := st.GetRun(id)
		if err != nil {
			t.Fatal(err)
		}
		if run.Status != domain.RunStatusFailed || run.Error != interruptedRunMessage || run.FinishedAt == nil {
			t.Errorf("%s: status %q error %q finished %v", id, run.Status, run.Error, run.FinishedAt)
		}
	}
	if run, _ := st.GetRun("done"); run.Status != domain.RunStatusSucceeded {
		t.Errorf("finished run changed to %q", run.Status)
	}
	if left, err := st.ListUnfinishedRuns(); err != nil || len(left) != 0 {
		t.Errorf("unfinished runs after recovery: %v %v", left, err)
	}
}

// A run left behind by an earlier delete must still be closed at startup, while
// no new run can be recorded for the missing workflow.
func TestStartupFailsRunOfDeletedWorkflow(t *testing.T) {
	st := openTestStore(t)
	saveWorkflowFixtures(t, st, "wf")
	run := &domain.Run{ID: "orphan", WorkflowID: "wf", Status: domain.RunStatusRunning, StartedAt: time.Now()}
	if err := st.SaveRun(run); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`DELETE FROM workflows WHERE id = 'wf'`); err != nil {
		t.Fatal(err)
	}

	newTestServer(t, st, events.New())

	got, err := st.GetRun("orphan")
	if err != nil || got.Status != domain.RunStatusFailed || got.Error != interruptedRunMessage {
		t.Fatalf("orphan run: %+v, %v", got, err)
	}
	run.ID = "late"
	if err := st.SaveRun(run); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("new run for a deleted workflow: %v", err)
	}
	// A settings save that loses the race with deletion reports not found.
	if err := st.SaveAutomation(&domain.Automation{WorkflowID: "wf"}); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("automation for a deleted workflow: %v", err)
	}
}
