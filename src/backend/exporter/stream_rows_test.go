package exporter

import (
	"bytes"
	"context"
	"database/sql"
	"strings"
	"testing"

	_ "github.com/marcboeker/go-duckdb"
	"github.com/xuri/excelize/v2"
)

func TestStreamRowsFormatsDecimals(t *testing.T) {
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.QueryContext(context.Background(), "SELECT 12.34::DECIMAL(10,2) AS amount, 'x' AS label")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out bytes.Buffer
	if err := StreamRows(context.Background(), rows, ".csv", &out); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != "amount,label\n12.34,x" {
		t.Fatalf("csv = %q", got)
	}
}

func streamQuery(t *testing.T, query, format string) (string, error) {
	t.Helper()
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.QueryContext(context.Background(), query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out bytes.Buffer
	err = StreamRows(context.Background(), rows, format, &out)
	return out.String(), err
}

func TestStreamRowsCSVNullsJSONAndQuoting(t *testing.T) {
	got, err := streamQuery(t, `SELECT NULL AS a, 'he said "hi", ok' AS b, '{"k":1}'::JSON AS j, 7 AS n`, ".csv")
	if err != nil {
		t.Fatal(err)
	}
	if want := "a,b,j,n\n,\"he said \"\"hi\"\", ok\",\"{\"\"k\"\":1}\",7\n"; got != want {
		t.Fatalf("csv = %q, want %q", got, want)
	}
}

func TestStreamRowsKeepsJSONObjectsAndArraysAsText(t *testing.T) {
	query := `SELECT '{"k": [1, 2]}'::JSON AS obj, '[1, "a"]'::JSON AS arr, '5'::JSON AS num`
	got, err := streamQuery(t, query, ".csv")
	if err != nil {
		t.Fatal(err)
	}
	if want := "obj,arr,num\n\"{\"\"k\"\":[1,2]}\",\"[1,\"\"a\"\"]\",5\n"; got != want {
		t.Fatalf("csv = %q, want %q", got, want)
	}
	book, err := streamQuery(t, query, ".xlsx")
	if err != nil {
		t.Fatal(err)
	}
	file, err := excelize.OpenReader(strings.NewReader(book))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	rows, err := file.GetRows("Sheet1")
	if err != nil || len(rows) != 2 || rows[1][0] != `{"k":[1,2]}` || rows[1][1] != `[1,"a"]` || rows[1][2] != "5" {
		t.Fatalf("worksheet = %v (%v)", rows, err)
	}
}

func TestStreamRowsXLSXRoundTrips(t *testing.T) {
	got, err := streamQuery(t, `SELECT * FROM (VALUES ('a', 1.5::DECIMAL(10,2)), ('b', NULL)) v(label, amount)`, ".xlsx")
	if err != nil {
		t.Fatal(err)
	}
	file, err := excelize.OpenReader(strings.NewReader(got))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	rows, err := file.GetRows("Sheet1")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0][0] != "label" || rows[1][0] != "a" || rows[1][1] != "1.5" || rows[2][0] != "b" {
		t.Fatalf("worksheet = %v", rows)
	}
}

func TestStreamRowsRejectsUnknownFormatAndCancellation(t *testing.T) {
	if _, err := streamQuery(t, "SELECT 1", ".parquet"); err == nil {
		t.Fatal("unsupported format accepted")
	}
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.QueryContext(context.Background(), "SELECT * FROM range(10)")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := StreamRows(ctx, rows, ".csv", &bytes.Buffer{}); err == nil {
		t.Fatal("cancelled stream succeeded")
	}
}

// CSV writes dates and times as ISO text, not Go's time.Time format.
func TestStreamRowsFormatsDatesAsISO(t *testing.T) {
	got, err := streamQuery(t, `SELECT DATE '2024-01-31' AS d, TIMESTAMP '2024-01-31 14:30:00' AS ts,
		TIMESTAMP '2024-01-31 14:30:00.25' AS frac, TIME '08:15:00' AS clock, CAST(NULL AS DATE) AS empty`, ".csv")
	if err != nil {
		t.Fatal(err)
	}
	if want := "d,ts,frac,clock,empty\n2024-01-31,2024-01-31 14:30:00,2024-01-31 14:30:00.25,08:15:00,"; strings.TrimSpace(got) != want {
		t.Fatalf("csv = %q, want %q", got, want)
	}
}
