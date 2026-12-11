package importer

import (
	"fmt"
	"path/filepath"

	"github.com/xuri/excelize/v2"
	"refinery/src/backend/domain"
)

func importXLSX(filePath string) (*domain.Dataset, error) {
	// Bound ZIP expansion and iterate worksheet rows rather than GetRows,
	// which retains an entire expanded worksheet in memory before validation.
	file, err := excelize.OpenFile(filePath, excelize.Options{UnzipSizeLimit: 64 << 20, UnzipXMLSizeLimit: 8 << 20})
	if err != nil {
		return nil, fmt.Errorf("importer/xlsx: open: %w", err)
	}
	defer file.Close()
	sheets := file.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("importer/xlsx: no sheets")
	}
	iterator, err := file.Rows(sheets[0])
	if err != nil {
		return nil, err
	}
	defer iterator.Close()
	if !iterator.Next() {
		if err := iterator.Error(); err != nil {
			return nil, err
		}
		return buildDataset(filepath.Base(filePath), nil), nil
	}
	headers, err := iterator.Columns()
	if err != nil {
		return nil, err
	}
	if len(headers) > ColumnLimit {
		return nil, fmt.Errorf("%w: more than 1024 columns", ErrResourceLimit)
	}
	var rows []domain.Row
	budget := rowBudget{}
	for iterator.Next() {
		record, err := iterator.Columns()
		if err != nil {
			return nil, err
		}
		row := make(domain.Row, len(headers))
		for i, header := range headers {
			row[header] = nil
			if i < len(record) && record[i] != "" {
				row[header] = record[i]
			}
		}
		if err := budget.add(row); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	if err := iterator.Error(); err != nil {
		return nil, err
	}
	return buildDatasetWithColumns(filepath.Base(filePath), headers, rows), nil
}
