// Goal: every import type and built-in transform records whether each timestamp
// column is zone-less, zoned or unknown. Method: import small files through the
// server and read the recorded kind after each step.
package server

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/events"
)

const (
	naive   = domain.TimestampNaive
	zoned   = domain.TimestampZoned
	unknown = ""
)

func temporalServer(t *testing.T) *Server {
	t.Helper()
	return newTestServer(t, openTestStore(t), events.New())
}

func temporalFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func temporalImport(t *testing.T, s *Server, source domain.DatasetSource) *domain.Dataset {
	t.Helper()
	ds, err := s.importDataset(t.Context(), source, "")
	if err != nil {
		t.Fatal(err)
	}
	return ds
}

func expectKinds(t *testing.T, name string, ds *domain.Dataset, want map[string]string) {
	t.Helper()
	if ds.Meta[domain.MetaTemporalVersion] != domain.TemporalVersion {
		t.Errorf("%s: temporal version %q", name, ds.Meta[domain.MetaTemporalVersion])
	}
	for column, kind := range want {
		if got := ds.TimestampKind(column); got != kind {
			t.Errorf("%s: column %q kind %q, want %q (columns %v)", name, column, got, kind, ds.Columns)
		}
	}
	for key := range ds.Meta {
		if column, ok := strings.CutPrefix(key, domain.MetaTemporal); ok {
			found := false
			for _, c := range ds.Columns {
				found = found || c.Name == column && domain.IsTimestamp(c.DBType)
			}
			if !found {
				t.Errorf("%s: stale label for %q", name, column)
			}
		}
	}
}

const temporalCSV = "id,at,z,mixed,bad\n" +
	"1,2025-01-01 10:00,2025-01-01T10:00:00+02:00,2025-01-01 10:00,2025-01-01 10:00+25:00\n" +
	"2,2025-01-02 10:00:05,2025-01-02 10:00:00Z,2025-01-02 10:00:00+02:00,2025-01-02 10:00+25:00\n"

func TestImportRecordsTimestampKinds(t *testing.T) {
	s := temporalServer(t)
	want := map[string]string{"at": naive, "z": zoned, "mixed": unknown, "bad": unknown}
	file := func(path string) domain.DatasetSource {
		return domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: path}
	}

	csv := temporalImport(t, s, file(temporalFile(t, "a.csv", temporalCSV)))
	expectKinds(t, "csv", csv, want)
	// An offset without seconds stays text, so a compare that names no zone
	// keeps passing as it did.
	short := "id,at\n1,2025-01-01 10:00+02:00\n"
	left := temporalImport(t, s, file(temporalFile(t, "l.csv", short)))
	right := temporalImport(t, s, file(temporalFile(t, "r.csv", short)))
	findings, err := s.applyDatasetTransform(t.Context(), left, domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
		"dataset": right.ID, "keys": []any{map[string]any{"expected": "id", "actual": "id"}},
	}}, "", "")
	if err != nil || findings.RowCount != 0 || left.Columns[1].DBType != "VARCHAR" {
		t.Errorf("offset without seconds: %v, columns %v", err, left.Columns)
	}

	json := `[{"at":"2025-01-01 10:00","z":"2025-01-01T10:00:00+02:00","mixed":"2025-01-01 10:00"},{"at":"2025-01-02 10:00","z":"2025-01-02T10:00:00Z","mixed":"2025-01-01 10:00:00Z"}]`
	expectKinds(t, "json", temporalImport(t, s, file(temporalFile(t, "a.json", json))), map[string]string{"at": naive, "z": zoned, "mixed": unknown})

	book := excelize.NewFile()
	stamp, err := book.NewStyle(&excelize.Style{NumFmt: 22})
	if err != nil {
		t.Fatal(err)
	}
	for cell, value := range map[string]any{"A1": "at", "B1": "z", "A2": 45658.5, "B2": "2025-01-01T10:00:00+02:00"} {
		if err := book.SetCellValue("Sheet1", cell, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.SetCellStyle("Sheet1", "A2", "A2", stamp); err != nil {
		t.Fatal(err)
	}
	xlsx := filepath.Join(t.TempDir(), "a.xlsx")
	if err := book.SaveAs(xlsx); err != nil {
		t.Fatal(err)
	}
	expectKinds(t, "excel", temporalImport(t, s, file(xlsx)), map[string]string{"at": naive, "z": zoned})

	parquet := filepath.Join(t.TempDir(), "a.parquet")
	if err := s.duckDB.ExecSQL(t.Context(), "COPY (SELECT TIMESTAMP '2025-01-01 10:00' AS at, CAST('2025-01-01 10:00:00+02' AS TIMESTAMPTZ) AS z) TO '"+parquet+"' (FORMAT PARQUET)"); err != nil {
		t.Fatal(err)
	}
	expectKinds(t, "parquet", temporalImport(t, s, file(parquet)), map[string]string{"at": naive, "z": zoned})

	database := filepath.Join(t.TempDir(), "a.sqlite")
	db, err := sql.Open("sqlite", database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE e (at TIMESTAMP, z DATETIME, mixed TIMESTAMP, gostring DATETIME, day DATE);
		INSERT INTO e VALUES ('2025-01-01 10:00:00', '2025-01-01 10:00:00+02:00', '2025-01-01 10:00:00', '2025-01-01 10:00:00 +0000 UTC', '2025-01-01'),
		('2025-01-02 10:00:00', '2025-01-02 10:00:00Z', '2025-01-02 10:00:00Z', '2025-01-02 10:00:00 +0000 UTC', '2025-01-02')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE "odd ""name""" AS SELECT * FROM e WHERE 0;
		CREATE TABLE typed (at TIMESTAMP, z DATETIME, mixed TIMESTAMP, gostring DATETIME, day DATE);
		DROP TABLE "odd ""name"""; ALTER TABLE typed RENAME TO "odd ""name""";
		INSERT INTO "odd ""name""" SELECT * FROM e`); err != nil {
		t.Fatal(err)
	}
	for name, source := range map[string]domain.DatasetSource{
		"sqlite table":  {Type: domain.DatasetSourceSQLite, FilePath: database, Table: "e"},
		"sqlite query":  {Type: domain.DatasetSourceSQLite, FilePath: database, Query: "SELECT * FROM e ORDER BY at; -- done"},
		"sqlite quoted": {Type: domain.DatasetSourceSQLite, FilePath: database, Table: `main.ODD "name"`},
	} {
		ds := temporalImport(t, s, source)
		want := map[string]string{"at": naive, "z": zoned, "mixed": unknown, "gostring": zoned, "day": naive}
		if source.Query != "" {
			// A custom query is not rerun, so what it stored is not known.
			want = map[string]string{"at": unknown, "z": unknown, "mixed": unknown, "gostring": unknown, "day": unknown}
		}
		expectKinds(t, name, ds, want)
		// The values are what 0.1.1 imported: every column a UTC timestamp.
		var row string
		if err := s.duckDB.DB().QueryRow("SELECT concat_ws('|', at, z, mixed, gostring, day) FROM " + duckdb.SnapshotSource(ds.SnapshotPath) + " ORDER BY at LIMIT 1").Scan(&row); err != nil {
			t.Fatal(err)
		}
		if want := "2025-01-01 10:00:00|2025-01-01 08:00:00|2025-01-01 10:00:00|2025-01-01 10:00:00|2025-01-01 00:00:00"; row != want {
			t.Errorf("%s: row %s, want %s", name, row, want)
		}
		for _, c := range ds.Columns {
			if c.DBType != "TIMESTAMP" {
				t.Errorf("%s: %s is %s", name, c.Name, c.DBType)
			}
		}
	}
}

func TestTransformsKeepTimestampKinds(t *testing.T) {
	s := temporalServer(t)
	source := func(content string) *domain.Dataset {
		return temporalImport(t, s, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: temporalFile(t, "t.csv", content)})
	}
	input := source(temporalCSV)
	other := source("id,later,at\n1,2025-02-01 00:00:00+01:00,2025-02-01 00:00\n2,2025-02-02 00:00:00+01:00,2025-02-02 00:00\n")
	sameShape := source(temporalCSV)
	otherShape := source("id,at,z\n3,2025-01-01 10:00:00+01:00,2025-01-01 10:00:00+01:00\n")
	step := func(t *testing.T, in *domain.Dataset, spec domain.TransformSpec) *domain.Dataset {
		t.Helper()
		out, err := s.applyDatasetTransform(t.Context(), in, spec, "", "")
		if err != nil {
			t.Fatalf("%s: %v", spec.Op, err)
		}
		return out
	}
	both := map[string]string{"at": naive, "z": zoned}
	params := func(op domain.TransformOp, values map[string]any) domain.TransformSpec {
		return domain.TransformSpec{Op: op, Params: values}
	}
	for name, c := range map[string]struct {
		spec domain.TransformSpec
		want map[string]string
	}{
		"select": {params(domain.OpSelectColumns, map[string]any{"columns": []any{"id", "z"}}), map[string]string{"z": zoned}},
		"rename": {params(domain.OpRenameColumns, map[string]any{"mapping": map[string]any{"at": "when", "z": "at"}}), map[string]string{"when": naive, "at": zoned}},
		"filter": {params(domain.OpFilterRows, map[string]any{"expression": "id = 1"}), both},
		"sort":   {domain.TransformSpec{Op: domain.OpSortRows, Column: "at"}, both},
		"slice":  {params(domain.OpSliceRows, map[string]any{"limit": 1}), both},
		"dedup":  {domain.TransformSpec{Op: domain.OpDedupRows, Column: "id"}, both},
		"assert": {params(domain.OpAssert, map[string]any{"check": "not_null", "column": "id"}), both},
		"trim":   {domain.TransformSpec{Op: domain.OpTrim, Column: "mixed"}, both},
		"rewrite": {domain.TransformSpec{Op: domain.OpFill, Column: "at", Params: map[string]any{"value": "2025-01-01"}},
			map[string]string{"at": unknown, "z": zoned}},
		"derived column": {domain.TransformSpec{Op: domain.OpDerived, OutputColumn: "copy", Params: map[string]any{"expression": "at"}},
			map[string]string{"copy": naive, "at": naive}},
		"derived expression": {domain.TransformSpec{Op: domain.OpDerived, OutputColumn: "next", Params: map[string]any{"expression": "at + INTERVAL 1 DAY"}},
			map[string]string{"next": unknown, "at": naive}},
		"derived stated zone": {domain.TransformSpec{Op: domain.OpDerived, OutputColumn: "stated", Params: map[string]any{"expression": "strptime(strftime(at, '%Y-%m-%d %H:%M') || '+0000', '%Y-%m-%d %H:%M%z')"}},
			map[string]string{"stated": zoned}},
		"aggregate": {params(domain.OpAggregate, map[string]any{"groupBy": []any{"at"}, "aggregations": []any{
			map[string]any{"column": "z", "fn": "min", "as": "first"}, map[string]any{"column": "z", "fn": "max", "as": "last"},
		}}), map[string]string{"at": naive, "first": zoned, "last": zoned}},
		"join": {params(domain.OpJoin, map[string]any{"dataset": other.ID, "on": []any{"id"}}),
			map[string]string{"at": naive, "z": zoned, "later": zoned, "at_right": naive}},
		"union":       {params(domain.OpUnion, map[string]any{"dataset": sameShape.ID}), both},
		"mixed union": {params(domain.OpUnion, map[string]any{"dataset": otherShape.ID}), map[string]string{"at": unknown, "z": zoned}},
		"custom sql": {params(domain.OpSQL, map[string]any{"query": "SELECT at, z, CAST('2025-01-01 00:00:00+02' AS TIMESTAMPTZ) AS stated FROM input"}),
			map[string]string{"at": unknown, "z": unknown, "stated": zoned}},
	} {
		t.Run(name, func(t *testing.T) { expectKinds(t, name, step(t, input, c.spec), c.want) })
	}

	// A dataset imported before kinds were recorded stays unknown; nothing
	// rewrites it.
	old := *input
	old.Meta = map[string]string{domain.MetaSourceOrdinal: "true", domain.MetaTemporal + "at": "naive"}
	expectKinds(t, "old import", step(t, &old, params(domain.OpFilterRows, map[string]any{"expression": "id = 2"})), map[string]string{"at": unknown, "z": unknown})
}

// Goal: replacing text and binding inputs to a contract keep recorded kinds.
func TestReplacementAndBindingKeepTimestampKinds(t *testing.T) {
	s := temporalServer(t)
	source := func(content string) *domain.Dataset {
		return temporalImport(t, s, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: temporalFile(t, "t.csv", content)})
	}
	input := source("id,name,at,z\nk1,old,2025-01-01 10:00,2025-01-01 10:00:00Z\n")
	fix := source("id,value\nk1,new\n")

	replaced, err := s.applyDatasetTransform(t.Context(), input, domain.TransformSpec{
		Op: domain.OpReplaceFromInput, Column: "name", BoundReferenceID: fix.ID,
		Params: map[string]any{"input": "fix", "key": "id", "value": "value"},
	}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	expectKinds(t, "replace", replaced, map[string]string{"at": naive, "z": zoned})

	bound, err := s.boundSnapshot(t.Context(), input, "",
		domain.InputContract{Schema: []domain.ColumnContract{{Name: "id"}, {Name: "when"}, {Name: "z"}}},
		domain.InputBinding{ColumnMappings: []domain.ColumnMapping{{ExpectedName: "id", ActualName: "id"}, {ExpectedName: "when", ActualName: "at"}, {ExpectedName: "z", ActualName: "z"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	expectKinds(t, "binding", bound, map[string]string{"when": naive, "z": zoned})
}
