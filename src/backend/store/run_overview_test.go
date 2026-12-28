package store

import (
	"path/filepath"
	"testing"
	"time"

	"datamancer/src/backend/domain"
)

func TestRunOverviewCountsWithoutDecodingOlderRuns(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	for _, id := range []string{"wf", "other"} {
		if err := s.SaveWorkflow(&domain.Workflow{ID: id, Name: id}); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, run := range []domain.Run{
		{ID: "older", WorkflowID: "wf", Status: domain.RunStatusSucceeded, StartedAt: start},
		{ID: "latest", WorkflowID: "wf", Status: domain.RunStatusFailed, StartedAt: start.Add(time.Second)},
		{ID: "other-run", WorkflowID: "other", Status: domain.RunStatusSucceeded, StartedAt: start.Add(2 * time.Second)},
	} {
		if err := s.SaveRun(&run); err != nil {
			t.Fatal(err)
		}
	}
	// Old metadata is counted but its payload is not needed by the overview.
	if _, err := s.DB().Exec(`UPDATE runs SET data = ? WHERE id = ?`, `{"metrics":"not a run metrics object"}`, "older"); err != nil {
		t.Fatal(err)
	}

	count, latest, err := s.RunOverview(t.Context(), "wf")
	if err != nil || count != 2 || latest == nil || latest.ID != "latest" || latest.Status != domain.RunStatusFailed {
		t.Fatalf("got count %d, latest %+v, error %v; want count 2 and latest failed run", count, latest, err)
	}
	count, latest, err = s.RunOverview(t.Context(), "empty")
	if err != nil || count != 0 || latest != nil {
		t.Fatalf("empty overview: got count %d, latest %+v, error %v", count, latest, err)
	}
}
