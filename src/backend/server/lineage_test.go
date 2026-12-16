package server

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A headless run's OpenLineage event names the recipe job, the input file
// with its imported schema, and the output with its schema and row count.
func TestLineageEventDescribesRun(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0700); err != nil {
		t.Fatal(err)
	}
	s, _ := lifecycleServer(t, filepath.Join(dir, "data", "datamancer.db"))
	input := filepath.Join(dir, "m1.csv")
	if err := os.WriteFile(input, []byte("name,email,amount\n Ada ,a@x.io,1.50\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "clean.csv")
	result, err := s.RunHeadless(t.Context(), headlessRecipe, input, out)
	if err != nil {
		t.Fatal(err)
	}
	type field struct{ Name, Type string }
	type dataset struct {
		Namespace, Name string
		Facets          struct {
			Schema struct{ Fields []field }
		}
		OutputFacets struct {
			OutputStatistics struct{ RowCount int64 }
		}
	}
	var event struct {
		EventType string
		Run       struct{ RunID string }
		Job       struct{ Namespace, Name string }
		Inputs    []dataset
		Outputs   []dataset
	}
	raw, err := s.LineageEvent(t.Context(), result, map[string]string{"": input}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &event); err != nil {
		t.Fatal(err)
	}
	if event.EventType != "COMPLETE" || event.Run.RunID != result.Run.ID || event.Job.Name != "Monthly customers" ||
		len(event.Inputs) != 1 || event.Inputs[0].Name != input || len(event.Inputs[0].Facets.Schema.Fields) != 3 ||
		event.Inputs[0].Facets.Schema.Fields[2] != (field{"amount", "DECIMAL(3,2)"}) ||
		len(event.Outputs) != 1 || event.Outputs[0].Name != out || event.Outputs[0].OutputFacets.OutputStatistics.RowCount != 1 {
		t.Fatalf("event: %s", raw)
	}
	failed, err := s.LineageEvent(t.Context(), result, map[string]string{"": input}, nil, errors.New("boom"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(failed, &event); err != nil || event.EventType != "FAIL" || len(event.Outputs) != 0 {
		t.Fatalf("failed event: %s", failed)
	}
}
