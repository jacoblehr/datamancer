package server

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/backup"
	"datamancer/src/backend/domain"
)

func TestReplayUsesOriginalRecipeAndSnapshotsAfterRestore(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.Mkdir(dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	s, _ := lifecycleServer(t, filepath.Join(dataDir, backup.DatabaseName))
	input, out := filepath.Join(dir, "input.csv"), filepath.Join(dir, "output.csv")
	if err := os.WriteFile(input, []byte("name\nAda\n"), 0600); err != nil {
		t.Fatal(err)
	}
	const original = `version: workflow.v1
name: Replay fixture
steps:
  - {id: convert, type: transform, column: name, op: uppercase}
`
	first, err := s.RunHeadless(t.Context(), original, input, out)
	if err != nil {
		t.Fatal(err)
	}
	if first.Run.Provenance == nil || first.Run.Provenance.Engine == "" || len(first.Run.Provenance.Snapshots) != 1 {
		t.Fatalf("provenance: %+v", first.Run.Provenance)
	}
	wf, err := s.store.GetWorkflow(first.Run.WorkflowID)
	if err != nil {
		t.Fatal(err)
	}
	wf.Steps[0].Config["op"] = "lowercase"
	wf.Name = "Edited"
	if err := s.store.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(input); err != nil {
		t.Fatal(err)
	}
	archive, restoredDir := filepath.Join(dir, "first.tar.gz"), filepath.Join(dir, "restored")
	if err := backup.Create(t.Context(), s.store.DB(), dataDir, archive); err != nil {
		t.Fatal(err)
	}
	if err := backup.Restore(archive, restoredDir); err != nil {
		t.Fatal(err)
	}
	restored, _ := lifecycleServer(t, filepath.Join(restoredDir, backup.DatabaseName))
	saved, err := restored.store.GetRun(first.Run.ID)
	if err != nil {
		t.Fatal(err)
	}
	html, err := restored.RunReport(saved, "")
	if err != nil || !bytes.Contains(html, []byte(first.Run.Provenance.RecipeSHA256)) || !bytes.Contains(html, []byte("Replay fixture")) {
		t.Fatalf("report lost original provenance: %v", err)
	}
	var queued domain.Run
	lifecycleRequest(t, restored, http.MethodPost, "/runs/"+saved.ID+"/replay", nil, &queued)
	for deadline := time.Now().Add(3 * time.Second); ; {
		replayed, err := restored.store.GetRun(queued.ID)
		if err != nil {
			t.Fatal(err)
		}
		if replayed.Status == domain.RunStatusSucceeded {
			id := replayed.OutputDatasetID
			path := filepath.Join(dir, "replay.csv")
			if err := restored.exportDataset(t.Context(), id, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: path}); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != "name\nADA\n" || replayed.ReplayedFrom != saved.ID {
				t.Fatalf("replay: %q, %v, %+v", data, err, replayed)
			}
			break
		}
		if replayed.Status != domain.RunStatusRunning || time.Now().After(deadline) {
			t.Fatalf("replay did not finish: %+v", replayed)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRetentionRequiresUnchangedPreview(t *testing.T) {
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	// Orphans are only reclaimed from an existing database with datasets.
	if err := s.store.SaveDataset(&domain.Dataset{ID: "kept", Name: "kept"}); err != nil {
		t.Fatal(err)
	}
	closeServer()
	s, _ = lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	makeOrphan := func(name string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(dir, "datasets"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "datasets", name), []byte("orphan"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	makeOrphan(strings.Repeat("a", 64) + ".parquet")
	plan, _, err := s.cleanup(t.Context(), 0, true, "")
	if err != nil || len(plan.Items) != 1 {
		t.Fatalf("preview: %+v %v", plan, err)
	}
	makeOrphan(strings.Repeat("b", 64) + ".parquet")
	if _, _, err := s.cleanup(t.Context(), 0, false, plan.Token); err != errCleanupChanged {
		t.Fatalf("stale preview accepted: %v", err)
	}
	plan, _, err = s.cleanup(t.Context(), 0, true, "")
	if err != nil {
		t.Fatal(err)
	}
	_, result, err := s.cleanup(t.Context(), 0, false, plan.Token)
	if err != nil || result.DeletedFiles != len(plan.Items) || result.FreedBytes != plan.Bytes {
		t.Fatalf("preview did not match deletion: %+v %+v %v", plan, result, err)
	}
}
