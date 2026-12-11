package store

import (
	"errors"
	"path/filepath"
	"testing"

	"refinery/src/backend/domain"
)

func TestDatasetRowsRoundTripWithoutIntegerRounding(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ds := &domain.Dataset{
		ID: "result-1", ProjectID: "project-1", RowCount: 1,
		Rows: []domain.Row{{"id": int64(9007199254740993), "unsigned": uint64(18446744073709551615),
			"amount": 12.5, "missing": nil, "code": "00123", "active": true,
			"nested": []any{map[string]any{"id": int64(9007199254740993)}},
		}},
	}
	if err := s.SaveDataset(ds); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetDataset(ds.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"id", "unsigned", "amount", "missing", "code", "active"} {
		if got.Rows[0][name] != ds.Rows[0][name] {
			t.Errorf("%s = %#v, want %#v", name, got.Rows[0][name], ds.Rows[0][name])
		}
	}
	nested := got.Rows[0]["nested"].([]any)[0].(map[string]any)
	if nested["id"] != int64(9007199254740993) {
		t.Errorf("nested id = %#v", nested["id"])
	}
	listed, err := s.ListDatasetsByProject(ds.ProjectID)
	if err != nil || len(listed) != 1 {
		t.Fatalf("list: %+v, %v", listed, err)
	}
	if len(listed[0].Rows) != 0 || listed[0].RowCount != 1 {
		t.Fatalf("list must return metadata only: %+v", listed[0])
	}
	if _, err := s.GetDataset("missing"); !errors.Is(err, ErrDatasetNotFound) {
		t.Fatalf("missing dataset error: %v", err)
	}
}

func TestDatasetSnapshotPathsCannotEscapeDirectory(t *testing.T) {
	dir := t.TempDir()
	s := &Store{dbPath: filepath.Join(dir, "metadata.db")}
	for _, id := range []string{"../outside", "/tmp/arbitrary", "dataset-1"} {
		path := s.DatasetSnapshotPath(id)
		if filepath.Dir(path) != filepath.Join(dir, "datasets") || filepath.Ext(path) != ".parquet" {
			t.Fatalf("unsafe snapshot path for %q: %s", id, path)
		}
	}
}
