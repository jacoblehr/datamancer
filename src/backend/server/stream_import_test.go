package server

import (
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
	_ "modernc.org/sqlite"

	"datamancer/src/backend/domain"
)

// XLSX, JSON and SQL imports stream into DuckDB snapshots, so files above the
// old 50,000-row Go import limit import completely and stay disk-backed.
func TestStreamedImportsBecomeSnapshots(t *testing.T) {
	dir := t.TempDir()
	s, _ := lifecycleServer(t, filepath.Join(dir, "metadata.db"))
	const n = maxGoRows + 1

	xlsxPath := filepath.Join(dir, "large.xlsx")
	book := excelize.NewFile()
	sw, err := book.NewStreamWriter("Sheet1")
	if err != nil {
		t.Fatal(err)
	}
	if err := sw.SetRow("A1", []any{"id", "zip", "", "id"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		if err := sw.SetRow(cell, []any{fmt.Sprint(i), fmt.Sprintf("%05d", i%1000), "x", "dup"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := sw.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := book.SaveAs(xlsxPath); err != nil {
		t.Fatal(err)
	}

	jsonPath := filepath.Join(dir, "large.json")
	var b strings.Builder
	b.WriteString(`{"meta": {"skip": [1, 2]}, "records": [`)
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"id": %d, "amount": %d.5, "tags": ["a", "b"], "active": %t}`, i, i, i%2 == 0)
	}
	b.WriteString(`, 42]}`)
	if err := os.WriteFile(jsonPath, []byte(b.String()), 0600); err != nil {
		t.Fatal(err)
	}

	sqlitePath := filepath.Join(dir, "source.sqlite")
	db, err := sql.Open("sqlite", sqlitePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE people (id INTEGER, name TEXT, note TEXT)`); err != nil {
		t.Fatal(err)
	}
	tx, _ := db.Begin()
	insert, err := tx.Prepare(`INSERT INTO people VALUES (?, ?, ?)`)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < n; i++ {
		var note any
		if i%2 == 0 {
			note = ""
		}
		if _, err := insert.Exec(i, "p"+strconv.Itoa(i), note); err != nil {
			t.Fatal(err)
		}
	}
	insert.Close()
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	db.Close()

	for _, tc := range []struct {
		name   string
		source domain.DatasetSource
		types  map[string]domain.ColumnType
	}{
		{"xlsx", domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: xlsxPath},
			map[string]domain.ColumnType{"id": domain.ColumnTypeInteger, "zip": domain.ColumnTypeString, "column_3": domain.ColumnTypeString, "id_2": domain.ColumnTypeString}},
		{"json", domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: jsonPath},
			map[string]domain.ColumnType{"id": domain.ColumnTypeInteger, "amount": domain.ColumnTypeFloat, "tags": domain.ColumnTypeString, "active": domain.ColumnTypeBoolean}},
		{"sqlite", domain.DatasetSource{Type: domain.DatasetSourceSQLite, FilePath: sqlitePath, Table: "people"},
			map[string]domain.ColumnType{"id": domain.ColumnTypeInteger, "name": domain.ColumnTypeString, "note": domain.ColumnTypeString}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ds domain.Dataset
			lifecycleRequest(t, s, http.MethodPost, "/import", map[string]any{"source": tc.source, "projectId": "p"}, &ds)
			if ds.SnapshotPath == "" || ds.RowCount != n {
				t.Fatalf("import: snapshot=%q rows=%d", ds.SnapshotPath, ds.RowCount)
			}
			got := map[string]domain.ColumnType{}
			for _, c := range ds.Columns {
				got[c.Name] = c.Type
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.types) {
				t.Fatalf("columns = %v, want %v", got, tc.types)
			}
			if cached := s.datasets[ds.ID]; cached != nil && len(cached.Rows) != 0 {
				t.Fatalf("import cached %d Go rows", len(cached.Rows))
			}
		})
	}
	// SQL NULL and empty text stay distinct.
	var counts [2]int64
	if err := s.duckDB.DB().QueryRow(`SELECT count(*) FILTER (WHERE note IS NULL), count(*) FILTER (WHERE note = '') FROM read_parquet(?)`,
		s.datasets[lastImported(s, "people")].SnapshotPath).Scan(&counts[0], &counts[1]); err != nil {
		t.Fatal(err)
	}
	if counts[0] != n/2 || counts[1] != n-n/2 {
		t.Fatalf("null/empty counts = %v", counts)
	}
}

func lastImported(s *Server, name string) string {
	for id, ds := range s.datasets {
		if ds.Name == name {
			return id
		}
	}
	return ""
}
