package importer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"refinery/src/backend/domain"
)

func importJSON(filePath string) (*domain.Dataset, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("importer/json: read %q: %w", filePath, err)
	}

	// Try to decode as array of objects.
	var records []map[string]interface{}
	if err := json.Unmarshal(data, &records); err != nil {
		// Try wrapped object with a data key.
		var wrapped map[string]interface{}
		if err2 := json.Unmarshal(data, &wrapped); err2 != nil {
			return nil, fmt.Errorf("importer/json: cannot parse as array or object: %w", err)
		}
		for _, v := range wrapped {
			if arr, ok := v.([]interface{}); ok {
				for _, item := range arr {
					if obj, ok2 := item.(map[string]interface{}); ok2 {
						records = append(records, obj)
					}
				}
				break
			}
		}
		if records == nil {
			return nil, fmt.Errorf("importer/json: no array of objects found in %q", filePath)
		}
	}

	if len(records) > RowLimit {
		return nil, fmt.Errorf("%w: more than 50000 records", ErrResourceLimit)
	}
	rows := make([]domain.Row, 0, len(records))
	budget := rowBudget{}
	for _, rec := range records {
		row := make(domain.Row, len(rec))
		for k, v := range rec {
			row[k] = jsonValueToString(v)
		}
		if err := budget.add(row); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}

	name := filepath.Base(filePath)
	return buildDataset(name, rows), nil
}
