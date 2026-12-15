package duckdb

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

type sliceSource struct {
	columns []string
	rows    [][]any
}

func (s *sliceSource) Columns() []string { return s.columns }
func (s *sliceSource) Next() ([]any, error) {
	if len(s.rows) == 0 {
		return nil, io.EOF
	}
	row := s.rows[0]
	s.rows = s.rows[1:]
	return row, nil
}

type failingSource struct {
	sliceSource
	err error
}

func (s *failingSource) Next() ([]any, error) {
	row, err := s.sliceSource.Next()
	if errors.Is(err, io.EOF) {
		return nil, s.err
	}
	return row, err
}

func TestStageRowsReleasesConnectionAfterSourceError(t *testing.T) {
	s := openTestStore(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	source := &failingSource{
		sliceSource: sliceSource{columns: []string{"name"}, rows: [][]any{{"Alice"}}},
		err:         errors.New("read failed"),
	}
	if err := s.StageRows(ctx, "staged", source); !errors.Is(err, source.err) {
		t.Fatalf("stage error = %v, want %v", err, source.err)
	}
	// The caller can still roll back its staging table on the single-connection store.
	if err := s.DropTable(ctx, "staged"); err != nil {
		t.Fatalf("drop failed staging table: %v", err)
	}
}

func TestStageRowsInfersTypesFromAllValues(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	source := &sliceSource{
		columns: []string{"int", "num", "flag", "day", "zip", "mixed", "empty", "nested"},
		rows: [][]any{
			{"1", "1.5", "true", "2024-01-02", "00123", "1", nil, `{"a":1}`},
			{int64(-20), 2.0, "FALSE", "2024-02-29", "12345", "x", nil, `[1,2]`},
			{nil, "1e+21", nil, nil, "00042", "2", nil, nil},
			{"9223372036854775807", ".5", true, "2023-12-31", nil, "3", nil, "text"},
		},
	}
	if err := s.StageRows(ctx, "staged", source); err != nil {
		t.Fatal(err)
	}
	projection, err := s.TypedProjection(ctx, "staged")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateViewAs(ctx, "typed", projection); err != nil {
		t.Fatal(err)
	}
	var types string
	if err := s.DB().QueryRowContext(ctx, `SELECT string_agg(column_type, ',') FROM (DESCRIBE typed)`).Scan(&types); err != nil {
		t.Fatal(err)
	}
	if types != "BIGINT,DOUBLE,BOOLEAN,DATE,VARCHAR,VARCHAR,VARCHAR,VARCHAR" {
		t.Fatalf("types = %s", types)
	}
	var big int64
	var zip string
	var day time.Time
	if err := s.DB().QueryRowContext(ctx, `SELECT max("int"), min(zip), max("day") FROM typed`).Scan(&big, &zip, &day); err != nil {
		t.Fatal(err)
	}
	if big != 9223372036854775807 || zip != "00042" || day.Format("2006-01-02") != "2024-02-29" {
		t.Fatalf("values: %d %q %s", big, zip, day)
	}
}

func TestStageRowsKeepsDecimalsWideIntegersAndTimestampsExact(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	source := &sliceSource{
		columns: []string{"money", "id", "wide_mix", "naive", "zoned", "mixed_zone", "big_decimal", "plain_int"},
		rows: [][]any{
			{"10.10", "12345678901234567890", "1.5", "2024-01-02 10:00:00", "2024-01-02T10:00:00+02:00", "2024-01-02 10:00:00", "1." + strings.Repeat("1", 40), "7"},
			{"-0.20", "22345678901234567890", "99999999999999999999", "2024-01-03T11:30", "2024-01-03 11:30:00Z", "2024-01-03 11:30:00Z", "2.5", "8"},
			{"3", nil, nil, "2024-01-04 00:00:00.123456", nil, nil, nil, nil},
		},
	}
	if err := s.StageRows(ctx, "staged", source); err != nil {
		t.Fatal(err)
	}
	projection, err := s.TypedProjection(ctx, "staged")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateViewAs(ctx, "typed", projection); err != nil {
		t.Fatal(err)
	}
	var types string
	if err := s.DB().QueryRowContext(ctx, `SELECT string_agg(column_type, ',') FROM (DESCRIBE typed)`).Scan(&types); err != nil {
		t.Fatal(err)
	}
	// Money is exact; 20-digit identifiers stay text; a decimal column with a
	// 20-digit integer part fits DECIMAL(21,1); offset times become UTC; a
	// column mixing offset and plain times, and decimals over 38 digits, stay text.
	if types != "DECIMAL(4,2),VARCHAR,DECIMAL(21,1),TIMESTAMP,TIMESTAMP,VARCHAR,VARCHAR,BIGINT" {
		t.Fatalf("types = %s", types)
	}
	var total, id, zoned string
	if err := s.DB().QueryRowContext(ctx, `SELECT CAST(sum(money) + 0.2 AS VARCHAR), max(id), CAST(min(zoned) AS VARCHAR) FROM typed`).Scan(&total, &id, &zoned); err != nil {
		t.Fatal(err)
	}
	if total != "13.10" || id != "22345678901234567890" || zoned != "2024-01-02 08:00:00" {
		t.Fatalf("values: total %s id %s zoned %s", total, id, zoned)
	}
}
