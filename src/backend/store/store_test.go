package store

import (
	"errors"
	"path/filepath"
	"testing"

	"datamancer/src/backend/domain"
)

func TestDatasetsStoreMetadataOnly(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// Absolute on every platform, and outside the store so it is kept as is.
	snapshot := filepath.Join(t.TempDir(), "x.parquet")
	ds := &domain.Dataset{ID: "d1", ProjectID: "p1", Name: "data", RowCount: 1, SnapshotPath: snapshot,
		Columns: []domain.Column{{Name: "id", Type: domain.ColumnTypeInteger}}}
	if err := s.SaveDataset(ds); err != nil {
		t.Fatal(err)
	}
	if ds.SnapshotPath != snapshot {
		t.Fatal("SaveDataset must not modify its argument")
	}
	got, err := s.GetDataset("d1")
	if err != nil {
		t.Fatal(err)
	}
	if got.RowCount != 1 || got.SnapshotPath != snapshot || len(got.Columns) != 1 {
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

// App-created projects have no directory; any number of them must coexist.
func TestProjectsWithoutDirectoryCoexist(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "datamancer.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	for i := range 3 {
		if err := st.SaveProject(&domain.Project{Name: "Untitled"}); err != nil {
			t.Fatalf("project %d: %v", i, err)
		}
	}
	projects, err := st.ListProjects()
	if err != nil || len(projects) != 3 {
		t.Fatalf("projects: %d %v", len(projects), err)
	}
	if projects[0].Directory != "" {
		t.Fatalf("placeholder leaked into the project: %q", projects[0].Directory)
	}
}
