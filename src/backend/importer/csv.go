package importer

import (
	"encoding/csv"
	"fmt"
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

	records, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("importer/csv: read records: %w", err)
	}

	rows := make([]domain.Row, 0, len(records))
	for _, record := range records {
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
		rows = append(rows, row)
	}

	name := filepath.Base(filePath)
	return buildDatasetWithColumns(name, headers, rows), nil
}
