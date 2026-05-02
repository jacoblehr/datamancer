package importer_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"refinery/src/backend/domain"
	"refinery/src/backend/exporter"
	"refinery/src/backend/importer"
)

func TestImportCSVPreservesColumnOrderAndInfersTypes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "people.csv")
	if err := os.WriteFile(path, []byte("id,name,active\n1,Ada,true\n2,Grace,false\n"), 0600); err != nil {
		t.Fatal(err)
	}

	ds, err := importer.Import(path)
	if err != nil {
		t.Fatal(err)
	}

	wantNames := []string{"id", "name", "active"}
	wantTypes := []domain.ColumnType{
		domain.ColumnTypeInteger,
		domain.ColumnTypeString,
		domain.ColumnTypeBoolean,
	}
	for i, want := range wantNames {
		if got := ds.Columns[i].Name; got != want {
			t.Fatalf("column %d name = %q, want %q", i, got, want)
		}
		if got := ds.Columns[i].Type; got != wantTypes[i] {
			t.Fatalf("column %q type = %q, want %q", want, got, wantTypes[i])
		}
	}
}

func TestSQLiteSourceRoundTrip(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "out.sqlite")
	ds := testDataset()

	target := domain.DatasetSource{
		Type:     domain.DatasetSourceSQLite,
		FilePath: dbPath,
		Table:    "people",
	}
	if err := exporter.ExportSource(ctx, ds, target); err != nil {
		t.Fatal(err)
	}

	got, err := importer.ImportSource(ctx, target)
	if err != nil {
		t.Fatal(err)
	}
	if got.RowCount != ds.RowCount {
		t.Fatalf("row count = %d, want %d", got.RowCount, ds.RowCount)
	}
	if got.Columns[0].Name != "id" || got.Columns[1].Name != "name" {
		t.Fatalf("columns = %#v", got.Columns)
	}
	if got.Meta["sourceType"] != "sqlite" || got.Meta["table"] != "people" {
		t.Fatalf("meta = %#v", got.Meta)
	}
}

func TestParquetSourceRoundTrip(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "people.parquet")
	ds := testDataset()

	if err := exporter.ExportSource(ctx, ds, domain.DatasetSource{
		Type:     domain.DatasetSourceParquet,
		FilePath: path,
	}); err != nil {
		t.Fatal(err)
	}

	got, err := importer.ImportSource(ctx, domain.DatasetSource{
		Type:     domain.DatasetSourceParquet,
		FilePath: path,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.RowCount != ds.RowCount {
		t.Fatalf("row count = %d, want %d", got.RowCount, ds.RowCount)
	}
	if got.Columns[0].Name != "id" || got.Columns[1].Name != "name" {
		t.Fatalf("columns = %#v", got.Columns)
	}
}

func testDataset() *domain.Dataset {
	return &domain.Dataset{
		ID:   "test-dataset",
		Name: "people",
		Columns: []domain.Column{
			{Name: "id", Type: domain.ColumnTypeInteger},
			{Name: "name", Type: domain.ColumnTypeString},
			{Name: "active", Type: domain.ColumnTypeBoolean},
		},
		Rows: []domain.Row{
			{"id": int64(1), "name": "Ada", "active": true},
			{"id": int64(2), "name": "Grace", "active": false},
		},
		RowCount: 2,
	}
}
