package server

import (
	"testing"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/events"
	"datamancer/src/backend/scheduler"
)

func TestStartupFailsOrphanedRuns(t *testing.T) {
	st := openTestStore(t)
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

	newTestServer(t, st, events.New(), scheduler.New())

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
