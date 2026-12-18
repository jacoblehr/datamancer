package duckdb

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/reference"
)

func TestSnapshotTransformsAgreeWithGo(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	if err := s.ExecSQL(ctx, `CREATE TABLE input (name VARCHAR, email VARCHAR, flag VARCHAR, grp VARCHAR)`); err != nil {
		t.Fatal(err)
	}
	values := [][]any{
		{"\u00a0 Alice \t", "ALICE@example.com", " yes ", "a|b"},
		{nil, "invalid", "no", "a|b"},
		{"Bob", nil, "unknown", "a"},
		{"Carol", "carol@example.com", "true", "a"},
		{"straße ẞ İstanbul ΟΔΟΣ ǅemal áB\u0300 ß", "Ärger@Bücher.de", "On", "ß"},
	}
	for _, row := range values {
		if _, err := s.DB().ExecContext(ctx, "INSERT INTO input VALUES (?, ?, ?, ?)", row...); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "source's snapshot.parquet")
	if err := s.SnapshotParquet(ctx, "input", path); err != nil {
		t.Fatal(err)
	}
	ds, err := s.LoadRows(ctx, "input", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range []domain.TransformSpec{
		{Column: "name", Op: domain.OpTrim},
		{Column: "email", Op: domain.OpLowerCase},
		{Column: "email", Op: domain.OpUpperCase, OutputColumn: "upper_email"},
		{Column: "name", Op: domain.OpLowerCase},
		{Columns: []string{"name", "grp"}, Op: domain.OpUpperCase},
		{Column: "name", Op: domain.OpReplace, Params: map[string]any{"from": "o", "to": "' quote"}},
		{Column: "name", Op: domain.OpFill, Params: map[string]any{"value": "missing"}},
		{Column: "grp", Op: domain.OpMapEnum, Params: map[string]any{"mapping": map[string]any{"a": "renamed", "a|b": nil}}},
		{Column: "email", Op: domain.OpValidateEmail},
		{Column: "email", Op: domain.OpExtractDomain},
		{Column: "flag", Op: domain.OpParseBoolean},
		{Op: domain.OpSliceRows, Params: map[string]any{"start": float64(1), "count": float64(2)}},
		{Op: domain.OpSliceRows, Params: map[string]any{"start": float64(500), "end": float64(0)}},
		{Op: domain.OpDedupRows, Params: map[string]any{"columns": []any{"grp"}}},
		{Op: domain.OpDedupRows, Params: map[string]any{"columns": []any{"grp"}, "keep": "last"}},
	} {
		t.Run(string(spec.Op)+"/"+spec.OutputColumn+"/"+jsonText(spec.Params), func(t *testing.T) {
			query, err := TransformSQL(path, ds.Columns, spec, ds.RowCount)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.CreateViewAs(ctx, "result", query); err != nil {
				t.Fatal(err)
			}
			got, err := s.LoadRows(ctx, "result", 0)
			if err != nil {
				t.Fatal(err)
			}
			want, err := reference.Apply(ds, spec)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Rows) != len(want.Rows) || (len(got.Rows) > 0 && jsonText(got.Rows) != jsonText(want.Rows)) {
				t.Fatalf("SQL rows %s != Go rows %s", jsonText(got.Rows), jsonText(want.Rows))
			}
		})
	}
}

func TestExactReplaceMultipleColumns(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	if err := s.ExecSQL(ctx, `CREATE TABLE input AS SELECT * FROM (VALUES
		(1, 'ha', 'haha', 'ha'), (2, 'Ha', 'ha', 'ha'), (3, NULL, ' ha ', 'ha')
	) AS rows(id, label, alternate_label, untouched)`); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "input.parquet")
	if err := s.SnapshotParquet(ctx, "input", path); err != nil {
		t.Fatal(err)
	}
	columns, err := s.DescribeTable(ctx, "input")
	if err != nil {
		t.Fatal(err)
	}
	spec := domain.TransformSpec{Op: domain.OpReplace, Columns: []string{"label", "alternate_label"},
		Params: map[string]any{"from": "ha", "to": "HA", "mode": "exact"}}
	query, err := TransformSQL(path, columns, spec, 3)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateViewAs(ctx, "result", query); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadRows(ctx, "result", 0)
	if err != nil {
		t.Fatal(err)
	}
	const want = `[{"alternate_label":"haha","id":1,"label":"HA","untouched":"ha"},{"alternate_label":"HA","id":2,"label":"Ha","untouched":"ha"},{"alternate_label":" ha ","id":3,"label":null,"untouched":"ha"}]`
	if jsonText(got.Rows) != want {
		t.Fatalf("got %s, want %s", jsonText(got.Rows), want)
	}
}

// TestCaseMappingMatchesGo pins the premise behind goUpper: for every Unicode
// code point, DuckDB lower() equals strings.ToLower and DuckDB upper() equals
// strings.ToUpper except for U+00DF. A DuckDB upgrade that changes case
// tables fails here instead of silently changing recipe output.
func TestCaseMappingMatchesGo(t *testing.T) {
	s := openTestStore(t)
	rows, err := s.DB().QueryContext(t.Context(), `SELECT i, lower(chr(i::INTEGER)), upper(chr(i::INTEGER))
FROM range(1, 1114112) r(i) WHERE i < 55296 OR i > 57343`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	checked := 0
	for rows.Next() {
		var code int64
		var lower, upper string
		if err := rows.Scan(&code, &lower, &upper); err != nil {
			t.Fatal(err)
		}
		r := string(rune(code))
		if lower != strings.ToLower(r) {
			t.Errorf("lower(U+%04X) = %q, Go %q", code, lower, strings.ToLower(r))
		}
		if code != 0xDF && upper != strings.ToUpper(r) {
			t.Errorf("upper(U+%04X) = %q, Go %q", code, upper, strings.ToUpper(r))
		}
		checked++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if checked < 1_000_000 {
		t.Fatalf("checked only %d code points", checked)
	}
}

func jsonText(value any) string { data, _ := json.Marshal(value); return string(data) }

func TestEngineLimitsCancellationAndSpillCleanup(t *testing.T) {
	s, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	dir := s.tempDir
	var threads int
	if err := s.DB().QueryRow("SELECT current_setting('threads')").Scan(&threads); err != nil || threads != s.Budget().Threads {
		t.Fatalf("threads %d, budget %s: %v", threads, s.Budget(), err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.ExecSQL(ctx, "SELECT 1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled query: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("spill directory not removed: %v", err)
	}
}

// BindingSQL renames columns simultaneously (a swap works), keeps unmapped
// columns and adds missing optional contract columns as typed nulls.
func TestSingleInputTransformPreservesSourceOrdinal(t *testing.T) {
	query, cleanup, err := openTestStore(t).TransformRelation(t.Context(), &domain.Dataset{SnapshotPath: "input.parquet", Meta: map[string]string{"sourceOrdinal": "true"}, Columns: []domain.Column{{Name: "id"}}}, domain.TransformSpec{Op: domain.OpSelectColumns, Params: map[string]any{"columns": []any{"id"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cleanup()
	if !strings.Contains(query, SourceOrdinalColumn) {
		t.Fatalf("single-input projection dropped source ordinal: %s", query)
	}
}

func TestDedupWholeRowsIgnoresOrdinalAndCompareKeepsSurvivorID(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	if err := s.ExecSQL(ctx, `CREATE TABLE imported AS SELECT * FROM (VALUES
		(1, 'same', 0::BIGINT), (1, 'same', 1::BIGINT), (2, 'other', 2::BIGINT)
	) v(id, value, "__datamancer_source_ordinal")`); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "imported.parquet")
	if err := s.SnapshotParquet(ctx, "imported", path); err != nil {
		t.Fatal(err)
	}
	input := &domain.Dataset{
		ID: "imported", SnapshotPath: path,
		Columns: []domain.Column{{Name: "id", Type: domain.ColumnTypeInteger}, {Name: "value", Type: domain.ColumnTypeString}},
		Meta:    map[string]string{"sourceOrdinal": "true"}, RowCount: 3,
	}
	query, cleanup, err := s.TransformRelation(ctx, input, domain.TransformSpec{Op: domain.OpDedupRows}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if err := s.CreateViewAs(ctx, "dedup_imported", query); err != nil {
		t.Fatal(err)
	}
	defer s.DropView(ctx, "dedup_imported")
	var rows int
	if err := s.DB().QueryRowContext(ctx, `SELECT count(*) FROM dedup_imported`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 2 {
		t.Fatalf("whole-row dedup kept %d rows, want 2", rows)
	}
	outputPath := filepath.Join(t.TempDir(), "dedup.parquet")
	if err := s.SnapshotParquet(ctx, "dedup_imported", outputPath); err != nil {
		t.Fatal(err)
	}
	output := &domain.Dataset{SnapshotPath: outputPath, Columns: input.Columns, Meta: input.Meta}
	compare, err := s.compareRelationOf(t, output, output, domain.TransformSpec{Params: map[string]any{
		"keys":            []any{map[string]any{"expected": "id", "actual": "id"}},
		"fields":          []any{map[string]any{"expected": "value", "actual": "value"}},
		"include_matches": true,
	}})
	if err != nil {
		t.Fatal(err)
	}
	rowsResult, err := s.DB().QueryContext(ctx, `SELECT category, expected_row_ids[1] FROM (`+compare+`) ORDER BY category, id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rowsResult.Close()
	var ids []string
	for rowsResult.Next() {
		var category, id string
		if err := rowsResult.Scan(&category, &id); err != nil {
			t.Fatal(err)
		}
		if category == "match" {
			ids = append(ids, id)
		}
	}
	if err := rowsResult.Err(); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(ids, ","), "expected:0,expected:2"; got != want {
		t.Fatalf("compare IDs = %q, want %q", got, want)
	}
}

func TestBindingSQLRenamesSimultaneously(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	if err := s.ExecSQL(ctx, `CREATE TABLE input AS SELECT 'first' AS a, 'second' AS b, 'keep' AS extra`); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bind.parquet")
	if err := s.SnapshotParquet(ctx, "input", path); err != nil {
		t.Fatal(err)
	}
	columns := []domain.Column{{Name: "a"}, {Name: "b"}, {Name: "extra"}}
	contract := domain.InputContract{ID: "main", Schema: []domain.ColumnContract{
		{Name: "a", Required: true}, {Name: "b", Required: true}, {Name: "count", Type: domain.ColumnTypeInteger}}}
	resolved := domain.InputBinding{ColumnMappings: []domain.ColumnMapping{
		{ExpectedName: "a", ActualName: "b"}, {ExpectedName: "b", ActualName: "a"}, {ExpectedName: "count", Missing: true}}}
	if err := s.CreateViewAs(ctx, "bound", BindingSQL(path, columns, contract, resolved)); err != nil {
		t.Fatal(err)
	}
	var a, b, extra, typ string
	var count any
	if err := s.DB().QueryRowContext(ctx, `SELECT a, b, extra, count, typeof(count) FROM bound`).Scan(&a, &b, &extra, &count, &typ); err != nil {
		t.Fatal(err)
	}
	if a != "second" || b != "first" || extra != "keep" || count != nil || typ != "BIGINT" {
		t.Fatalf("bound row: %s %s %s %v %s", a, b, extra, count, typ)
	}
}

// A contract column declared as string overrides an inferred type: the bound
// column is the value's text, so an account number typed BIGINT by the import
// binds to a string contract instead of blocking the run.
func TestBindingSQLCastsToDeclaredString(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	if err := s.ExecSQL(ctx, `CREATE TABLE input AS SELECT 12345 AS account, CAST('10.50' AS DECIMAL(4,2)) AS amount, DATE '2024-01-31' AS day`); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bind.parquet")
	if err := s.SnapshotParquet(ctx, "input", path); err != nil {
		t.Fatal(err)
	}
	columns := []domain.Column{{Name: "account", Type: domain.ColumnTypeInteger}, {Name: "amount", Type: domain.ColumnTypeFloat}, {Name: "day", Type: domain.ColumnTypeDate}}
	contract := domain.InputContract{ID: "main", Schema: []domain.ColumnContract{
		{Name: "account_no", Type: domain.ColumnTypeString}, {Name: "amount", Type: domain.ColumnTypeString}, {Name: "day"}}}
	resolved := domain.InputBinding{ColumnMappings: []domain.ColumnMapping{
		{ExpectedName: "account_no", ActualName: "account"}, {ExpectedName: "amount", ActualName: "amount"}, {ExpectedName: "day", ActualName: "day"}}}
	if err := s.CreateViewAs(ctx, "bound_text", BindingSQL(path, columns, contract, resolved)); err != nil {
		t.Fatal(err)
	}
	var account, amount, types string
	if err := s.DB().QueryRowContext(ctx, `SELECT account_no, amount, typeof(account_no) || ',' || typeof(amount) || ',' || typeof(day) FROM bound_text`).Scan(&account, &amount, &types); err != nil {
		t.Fatal(err)
	}
	if account != "12345" || amount != "10.50" || types != "VARCHAR,VARCHAR,DATE" {
		t.Fatalf("bound: %s %s %s", account, amount, types)
	}
}

func TestReplaceSQLRejectsUnknownMode(t *testing.T) {
	spec := domain.TransformSpec{Op: domain.OpReplace, Column: "label", Params: map[string]any{"from": "ha", "to": "HA", "mode": "whole"}}
	if _, err := cellSQL(`"label"`, spec); err == nil || !strings.Contains(err.Error(), "substring or exact") {
		t.Fatalf("unknown mode: err = %v", err)
	}
}
