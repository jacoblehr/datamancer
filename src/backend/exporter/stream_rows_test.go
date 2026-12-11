package exporter

import (
	"bytes"
	"context"
	"database/sql"
	"strings"
	"testing"

	_ "github.com/marcboeker/go-duckdb"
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
