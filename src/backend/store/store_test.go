package store

import (
	"errors"
	"path/filepath"
	"testing"

	"refinery/src/backend/domain"
)

func TestDatasetsStoreMetadataOnly(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ds := &domain.Dataset{ID: "d1", ProjectID: "p1", Name: "data", RowCount: 1, SnapshotPath: "/x.parquet",
		Columns: []domain.Column{{Name: "id", Type: domain.ColumnTypeInteger}},
		Rows:    []domain.Row{{"id": int64(1)}}}
	if err := s.SaveDataset(ds); err != nil {
		t.Fatal(err)
	}
	if len(ds.Rows) != 1 {
		t.Fatal("SaveDataset must not modify its argument")
	}
	got, err := s.GetDataset("d1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Rows != nil || got.RowCount != 1 || got.SnapshotPath != "/x.parquet" || len(got.Columns) != 1 {
		t.Fatalf("metadata: %+v", got)
	}
	if _, err := s.GetDataset("missing"); !errors.Is(err, ErrDatasetNotFound) {
		t.Fatalf("missing: %v", err)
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
