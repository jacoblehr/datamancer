package exporter
// Package exporter writes Datasets to disk in CSV or XLSX format.
package exporter

import (
	"encoding/csv"
	"fmt"
	"os"

	"refinery/src/backend/domain"

	"github.com/xuri/excelize/v2"
)

// Export writes ds to outputPath. Format is inferred from the file extension.
func Export(ds *domain.Dataset, outputPath string) error {
	ext := ""
	for i := len(outputPath) - 1; i >= 0; i-- {
		if outputPath[i] == '.' {
			ext = outputPath[i:]
			break
		}
	}
	switch ext {
	case ".csv":
		return exportCSV(ds, outputPath)
	case ".xlsx":
		return exportXLSX(ds, outputPath)
	default:
		return fmt.Errorf("exporter: unsupported format %q", ext)
	}
}

func exportCSV(ds *domain.Dataset, outputPath string) error {
	f, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("exporter/csv: create %q: %w", outputPath, err)
	}
	defer f.Close()

	w := csv.NewWriter(f)
	defer w.Flush()

	// Write header
	headers := make([]string, len(ds.Columns))
	for i, c := range ds.Columns {
		headers[i] = c.Name
	}
	if err := w.Write(headers); err != nil {
		return err
	}

	// Write rows
	for _, row := range ds.Rows {
		record := make([]string, len(headers))
		for i, h := range headers {
			if v := row[h]; v != nil {
				record[i] = fmt.Sprint(v)
			}
		}
		if err := w.Write(record); err != nil {
			return err
		}
	}
	return w.Error()
}

func exportXLSX(ds *domain.Dataset, outputPath string) error {
	f := excelize.NewFile()
	defer f.Close()

	sheet := "Sheet1"
	if ds.Name != "" {
		sheet = ds.Name
	}
	f.SetSheetName("Sheet1", sheet)

	headers := make([]string, len(ds.Columns))
	for i, c := range ds.Columns {
		headers[i] = c.Name
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		f.SetCellStr(sheet, cell, c.Name)
	}

	for rowIdx, row := range ds.Rows {
		for colIdx, h := range headers {
			cell, _ := excelize.CoordinatesToCellName(colIdx+1, rowIdx+2)
			if v := row[h]; v != nil {
				f.SetCellValue(sheet, cell, v)
			}
		}
	}

	return f.SaveAs(outputPath)
}
