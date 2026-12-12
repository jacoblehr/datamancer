package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"refinery/src/backend/domain"
)

// A DuckDB JSON column (here from a SQL step). Exports must carry its JSON text,
// not Go's formatting of the decoded value ("map[k:1]").
func TestExportWritesJSONColumnsAsJSONText(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	input := filepath.Join(dir, "events.csv")
	if err := os.WriteFile(input, []byte("id,payload\n1,\"{\"\"k\"\": [1, 2]}\"\n2,\"[1, \"\"a\"\"]\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var project domain.Project
	lifecycleRequest(t, s, http.MethodPost, "/projects", map[string]string{"name": "Events"}, &project)
	var ds domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/import", map[string]string{"filePath": input, "projectId": project.ID}, &ds)
	var parsed domain.Dataset
	lifecycleRequest(t, s, http.MethodPost, "/transform/commit", map[string]any{
		"datasetId": ds.ID, "stepId": "parse",
		// A SQL step can produce a real DuckDB JSON column.
		"spec": domain.TransformSpec{Op: domain.OpSQL, Params: map[string]any{"query": "SELECT id, payload::JSON AS parsed FROM input"}},
	}, &parsed)
	for _, ext := range []string{".csv"} {
		out := filepath.Join(dir, "out"+ext)
		lifecycleRequest(t, s, http.MethodPost, "/export", map[string]any{"datasetId": parsed.ID, "outputPath": out}, nil)
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "map[") {
			t.Fatalf("%s export contains Go map formatting:\n%s", ext, data)
		}
		if !strings.Contains(string(data), `{""k"":[1,2]}`) || !strings.Contains(string(data), `[1,""a""]`) {
			t.Fatalf("%s export lacks the JSON text:\n%s", ext, data)
		}
	}
}
