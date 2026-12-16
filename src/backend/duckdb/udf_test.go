package duckdb

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

// Cell UDFs give typed columns and parse_date/parse_json exactly the Go
// results, because they call transform.Cell on the scanned Go values.
func TestCellUDFsAgreeWithGo(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	if err := s.ExecSQL(ctx, `CREATE TABLE input AS SELECT * FROM (VALUES
		(1.5::DOUBLE, 0.1::FLOAT, 12.30::DECIMAL(10,2), DATE '2024-02-29', TIMESTAMP '2024-01-02 03:04:05.5', '{"b":1,"a":[1.50,2e3],"c":"x<y"}'::JSON,
		 '2024-01-02', '{"name":"Ada","n":2e3}'),
		('nan'::DOUBLE, 'inf'::FLOAT, -0.50, DATE '1999-12-31', TIMESTAMP '1970-01-01 00:00:00', '[1, 2]'::JSON,
		 '01/02/2006', '{"a":1,}'),
		(1e21, -1.25, 0, NULL, NULL, NULL, 'Jan 2, 2006', '"str"'),
		(NULL, NULL, NULL, DATE '0001-01-01', TIMESTAMP '2038-01-19 03:14:08', 'null'::JSON, '1700000000', 'not json'),
		(-0.0, 3.4e38, 99999999.99, DATE '2024-12-31', TIMESTAMP '2024-06-30 23:59:59.999999', '"s"'::JSON, '  2024-1-2 ', ''),
		(123456789.125, 1e-7, 1.00, DATE '2000-01-01', TIMESTAMP '2000-01-01 12:00:00', '1.0'::JSON, '31/12/2023', '{"name":null}')
	) v(f, f32, d, dt, ts, j, datestr, jsonstr)`); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "udf.parquet")
	if err := s.SnapshotParquet(ctx, "input", path); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenParquetView(ctx, path, "snapshot"); err != nil {
		t.Fatal(err)
	}
	ds, err := s.LoadRows(ctx, "snapshot", 0)
	if err != nil {
		t.Fatal(err)
	}
	if ds.Columns, err = s.DescribeTable(ctx, "snapshot"); err != nil {
		t.Fatal(err)
	}
	var specs []domain.TransformSpec
	for _, column := range []string{"f", "f32", "d", "dt", "ts", "j"} {
		for _, op := range []domain.TransformOp{
			domain.OpTrim, domain.OpUpperCase, domain.OpTitleCase, domain.OpFill, domain.OpSplit,
			domain.OpParseNumber, domain.OpParseBoolean, domain.OpParseDate, domain.OpParseJSON,
		} {
			specs = append(specs, domain.TransformSpec{Column: column, Op: op, Params: map[string]any{"sep": "."}})
		}
		specs = append(specs,
			domain.TransformSpec{Column: column, Op: domain.OpReplace, Params: map[string]any{"from": "0", "to": "o"}},
			domain.TransformSpec{Column: column, Op: domain.OpExtractRegex, Params: map[string]any{"pattern": `\d+`}},
			domain.TransformSpec{Column: column, Op: domain.OpMapEnum, Params: map[string]any{"mapping": map[string]any{"1.5": "one and a half"}}},
		)
	}
	for _, params := range []map[string]any{nil, {"format": "%d/%m/%Y"}, {"outputFormat": "%b %d, %Y"}, {"outputType": "timestamp"}} {
		specs = append(specs, domain.TransformSpec{Column: "datestr", Op: domain.OpParseDate, Params: params})
	}
	for _, params := range []map[string]any{nil, {"key": "name"}, {"key": "n"}} {
		specs = append(specs, domain.TransformSpec{Column: "jsonstr", Op: domain.OpParseJSON, Params: params, OutputColumn: "parsed"})
	}
	for _, spec := range specs {
		t.Run(fmt.Sprintf("%s/%s/%v", spec.Column, spec.Op, spec.Params), func(t *testing.T) {
			query, err := TransformSQL(path, ds.Columns, spec, ds.RowCount)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			if (spec.Op == domain.OpParseDate || spec.Op == domain.OpParseJSON || spec.Column != "datestr" && spec.Column != "jsonstr") &&
				!strings.Contains(query, "datamancer_cell_") {
				t.Fatalf("expected a cell UDF call: %s", query)
			}
			assertSQLMatchesGo(t, s, path, ds, spec)
		})
	}
}
