package importer

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"refinery/src/backend/domain"
)

func importCSV(filePath string) (*domain.Dataset, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("importer/csv: open %q: %w", filePath, err)
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.LazyQuotes = true
	r.TrimLeadingSpace = true

	headers, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("importer/csv: read headers: %w", err)
	}

	if len(headers) > ColumnLimit {
		return nil, fmt.Errorf("%w: more than 1024 columns", ErrResourceLimit)
	}
	var rows []domain.Row
	budget := rowBudget{}
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("importer/csv: read record: %w", err)
		}
		row := make(domain.Row, len(headers))
		for i, h := range headers {
			if i < len(record) {
				v := record[i]
				if v == "" {
					row[h] = nil
				} else {
					row[h] = v
				}
			} else {
				row[h] = nil
			}
		}
		if err := budget.add(row); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}

	name := filepath.Base(filePath)
	return buildDatasetWithColumns(name, headers, rows), nil
}
