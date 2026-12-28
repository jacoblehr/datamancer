package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"datamancer/src/backend/domain"
)

func TestRunBaseline(t *testing.T) {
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
	start := time.Date(2026, 1, 2, 3, 4, 5, 10, time.FixedZone("east", 10*60*60))
	stats := &domain.InputStats{Rows: 42}
	succeeded := domain.RunStatusSucceeded
	current := domain.Run{ID: "current", WorkflowID: "wf", StartedAt: start, Status: succeeded, InputStats: stats}
	for _, run := range []domain.Run{
		{ID: "later", WorkflowID: "wf", StartedAt: start.Add(time.Nanosecond), Status: succeeded, InputStats: stats},
		{ID: "older", WorkflowID: "wf", StartedAt: start.Add(-5 * time.Nanosecond), Status: succeeded, InputStats: stats},
		{ID: "baseline", WorkflowID: "wf", StartedAt: start.Add(-4 * time.Nanosecond), Status: succeeded, InputStats: stats},
		{ID: "failed", WorkflowID: "wf", StartedAt: start.Add(-3 * time.Nanosecond), Status: domain.RunStatusFailed, InputStats: stats},
		{ID: "without-stats", WorkflowID: "wf", StartedAt: start.Add(-2 * time.Nanosecond), Status: succeeded},
		{ID: "replay", WorkflowID: "wf", StartedAt: start.Add(-time.Nanosecond), Status: succeeded, InputStats: stats, ReplayedFrom: "baseline"},
		{ID: "other-project", WorkflowID: "other", StartedAt: start, Status: succeeded, InputStats: stats},
		current,
	} {
		if err := s.SaveRun(&run); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name    string
		started time.Time
		wantID  string
	}{
		{"skips ineligible runs and selects newest by start", start, "baseline"},
		{"includes a different run with the same start time", start.Add(-4 * time.Nanosecond), "baseline"},
		{"no eligible run is not an error", start.Add(-6 * time.Nanosecond), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := current
			run.StartedAt = tc.started
			baseline, err := s.RunBaseline(t.Context(), &run)
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantID == "" {
				if baseline != nil {
					t.Fatalf("unexpected baseline %q", baseline.ID)
				}
				return
			}
			if baseline == nil || baseline.ID != tc.wantID || baseline.InputStats == nil || baseline.InputStats.Rows != stats.Rows {
				t.Fatalf("got %+v, want %q with recorded input statistics", baseline, tc.wantID)
			}
		})
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.RunBaseline(ctx, &current); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled lookup: got %v, want context.Canceled", err)
	}
}
