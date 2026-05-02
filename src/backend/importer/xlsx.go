package importer

import (
	"fmt"
	"path/filepath"

	"refinery/src/backend/domain"

	"github.com/xuri/excelize/v2"
)

func importXLSX(filePath string) (*domain.Dataset, error) {
	f, err := excelize.OpenFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("importer/xlsx: open %q: %w", filePath, err)
	}
	defer f.Close()

	// Use the first sheet by default.
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("importer/xlsx: %q has no sheets", filePath)
	}
	sheetName := sheets[0]

	rawRows, err := f.GetRows(sheetName)
	if err != nil {
		return nil, fmt.Errorf("importer/xlsx: read sheet %q: %w", sheetName, err)
	}
	if len(rawRows) == 0 {
		name := filepath.Base(filePath)
		return buildDataset(name, nil), nil
	}

	headers := rawRows[0]
	rows := make([]domain.Row, 0, len(rawRows)-1)
	for _, record := range rawRows[1:] {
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
