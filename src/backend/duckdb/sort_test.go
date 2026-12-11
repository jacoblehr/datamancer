package duckdb

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"refinery/src/backend/domain"
	"refinery/src/backend/transform"
)

// TestSortAgreesWithGo checks SQL sort against transform.Apply over mixed,
// numeric-looking, out-of-range, Unicode, tied and null values, both ways.
func TestSortAgreesWithGo(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	texts := []any{
		"10", "9", "9a", "abc", "Abc", "ä", "", nil, "1", "1.0", "01", "+1", "1.", ".5", "-0",
		"1e3", "1E+3", "1e400", "-1e400", "1e-400", " 5", "5 ", "NaN", "inf", "0x10", "1_000",
		"true", "-", ".", "e5", "1e", "١٢", nil, "10", "z", "0.1", "1e-1",
	}
	if err := s.ExecSQL(ctx, `CREATE TABLE input (pos INTEGER, txt VARCHAR, n BIGINT, f DOUBLE, b BOOLEAN, d DECIMAL(10,2))`); err != nil {
		t.Fatal(err)
	}
	floats := []string{"0.5", "'nan'", "'inf'", "'-inf'", "-2", "NULL", "1e300", "0.5", "-0.0"}
	ints := []string{"9007199254740993", "9007199254740992", "-5", "NULL", "0", "42"}
	bools := []string{"true", "false", "NULL"}
	decimals := []string{"12.30", "-0.50", "NULL", "12.3", "99999999.99", "0"}
	for i, value := range texts {
		txt := "NULL"
		if value != nil {
			txt = "'" + value.(string) + "'"
		}
		q := fmt.Sprintf("INSERT INTO input VALUES (%d, %s, %s, %s, %s, %s)", i, txt,
			ints[i%len(ints)], floats[i%len(floats)], bools[i%len(bools)], decimals[i%len(decimals)])
		if err := s.ExecSQL(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "sort.parquet")
	if err := s.SnapshotParquet(ctx, "input", path); err != nil {
		t.Fatal(err)
	}
	ds, err := s.LoadRows(ctx, "input", 0)
	if err != nil {
		t.Fatal(err)
	}
	// LoadRows reports every column as string; the server records snapshot
	// column types from DescribeTable, so the SQL path must be tested with those.
	if ds.Columns, err = s.DescribeTable(ctx, "input"); err != nil {
		t.Fatal(err)
	}
	for _, column := range []string{"txt", "n", "f", "b", "d"} {
		for _, direction := range []string{"asc", "desc"} {
			t.Run(column+"/"+direction, func(t *testing.T) {
				spec := domain.TransformSpec{Op: domain.OpSortRows, Params: map[string]any{"column": column, "direction": direction}}
				query, err := TransformSQL(path, ds.Columns, spec, ds.RowCount)
				if err != nil {
					t.Fatal(err)
				}
				if err := s.CreateViewAs(ctx, "sorted", query); err != nil {
					t.Fatal(err)
				}
				got, err := s.LoadRows(ctx, "sorted", 0)
				if err != nil {
					t.Fatal(err)
				}
				want, err := transform.Apply(ds, spec)
				if err != nil {
					t.Fatal(err)
				}
				order := func(rows []domain.Row) []any {
					out := []any{}
					for _, row := range rows {
						out = append(out, row["pos"])
					}
					return out
				}
				if fmt.Sprint(order(got.Rows)) != fmt.Sprint(order(want.Rows)) {
					t.Fatalf("SQL order %v\n Go order %v", order(got.Rows), order(want.Rows))
				}
			})
		}
	}
	missing := domain.TransformSpec{Op: domain.OpSortRows, Params: map[string]any{"column": "nope"}}
	if _, err := TransformSQL(path, ds.Columns, missing, ds.RowCount); err == nil {
		t.Fatal("missing sort column accepted by SQL")
	}
	if _, err := transform.Apply(ds, missing); err == nil {
		t.Fatal("missing sort column accepted by Go")
	}
	dates := []domain.Column{{Name: "d", Type: domain.ColumnTypeDate}}
	if _, err := TransformSQL(path, dates, domain.TransformSpec{Op: domain.OpSortRows, Params: map[string]any{"column": "d"}}, 0); !errors.Is(err, ErrUnsupportedTransform) {
		t.Fatalf("date sort should use the Go path: %v", err)
	}
}
