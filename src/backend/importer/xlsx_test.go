package importer

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// XLSX imports read stored values, not their formatted display: number
// formats do not cut precision or add symbols, dates and times become ISO
// text, booleans true/false, and values right of the header are kept.
func TestXLSXReadsStoredValues(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	money, _ := f.NewStyle(&excelize.Style{NumFmt: 8})  // $#,##0.00
	short, _ := f.NewStyle(&excelize.Style{NumFmt: 2})  // 0.00
	pct, _ := f.NewStyle(&excelize.Style{NumFmt: 10})   // 0.00%
	day, _ := f.NewStyle(&excelize.Style{NumFmt: 14})   // short date
	stamp, _ := f.NewStyle(&excelize.Style{NumFmt: 22}) // m/d/yy h:mm
	custom := "dd mmm yyyy"
	named, _ := f.NewStyle(&excelize.Style{CustomNumFmt: &custom})
	clock, _ := f.NewStyle(&excelize.Style{NumFmt: 21}) // h:mm:ss
	set := func(cell string, value any, style int) {
		t.Helper()
		if err := f.SetCellValue("Sheet1", cell, value); err != nil {
			t.Fatal(err)
		}
		if style != 0 {
			if err := f.SetCellStyle("Sheet1", cell, cell, style); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i, h := range []string{"amount", "rate", "share", "day", "at", "named", "clock", "flag", "float"} {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		set(cell, h, 0)
	}
	set("A2", 1234.567, money)
	set("B2", 1.23456, short)
	set("C2", 0.125, pct)
	set("D2", time.Date(2024, 1, 31, 0, 0, 0, 0, time.UTC), day)
	set("E2", time.Date(2024, 1, 31, 14, 30, 0, 0, time.UTC), stamp)
	set("F2", time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC), named)
	set("G2", 0.75, clock)
	set("H2", true, 0)
	set("I2", 0.1+0.2, 0)
	set("K2", "beyond header", 0)
	set("J2", "00042", 0)
	path := filepath.Join(t.TempDir(), "typed.xlsx")
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	columns, rows, err := readStream(t, path)
	if err != nil {
		t.Fatal(err)
	}
	wantColumns := []string{"amount", "rate", "share", "day", "at", "named", "clock", "flag", "float", "column_10", "column_11"}
	if !reflect.DeepEqual(columns, wantColumns) {
		t.Fatalf("columns = %v", columns)
	}
	want := []any{"1234.567", "1.23456", "0.125", "2024-01-31", "2024-01-31 14:30:00", "2024-02-29", "18:00:00", "true", "0.3", "00042", "beyond header"}
	if len(rows) != 1 || !reflect.DeepEqual(rows[0], want) {
		t.Fatalf("row = %#v\nwant  %#v", rows, want)
	}
}
