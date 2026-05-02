package importer
// Package importer reads raw files into domain.Datasets.
package importer

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"refinery/src/backend/domain"

	"github.com/google/uuid"
)

// Import reads the file at filePath and returns a Dataset.
// The format is inferred from the file extension.
func Import(filePath string) (*domain.Dataset, error) {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".csv":
		return importCSV(filePath)
	case ".xlsx", ".xls":
		return importXLSX(filePath)
	case ".json":
		return importJSON(filePath)
	default:
		return nil, fmt.Errorf("importer: unsupported file format %q", ext)
	}
}

// buildDataset constructs a Dataset from a slice of rows, inferring column metadata.
func buildDataset(name string, rows []domain.Row) *domain.Dataset {
	if len(rows) == 0 {
		return &domain.Dataset{
			ID:        uuid.New().String(),
			Name:      name,
			CreatedAt: time.Now(),
		}
	}

	// Collect column names from first row (preserve order via header)
	colNames := make([]string, 0, len(rows[0]))
	seen := make(map[string]bool)
	for k := range rows[0] {
		if !seen[k] {
			colNames = append(colNames, k)
			seen[k] = true
		}
	}

	columns := make([]domain.Column, len(colNames))
	for i, name := range colNames {
		col := domain.Column{Name: name}
		uniqueVals := make(map[string]struct{})
		for _, row := range rows {
			v := row[name]
			if v == nil || v == "" {
				col.NullCount++
			} else {
				s := fmt.Sprint(v)
				uniqueVals[s] = struct{}{}
				if i < 5 && len(col.SampleValues) < 5 {
					col.SampleValues = appendIfMissing(col.SampleValues, s)
				}
			}
		}
		col.UniqueCount = int64(len(uniqueVals))
		col.Type = domain.ColumnTypeUnknown
		columns[i] = col
	}

	return &domain.Dataset{
		ID:        uuid.New().String(),
		Name:      name,
		Columns:   columns,
		Rows:      rows,
		RowCount:  int64(len(rows)),
		CreatedAt: time.Now(),
	}
}

func appendIfMissing(slice []string, s string) []string {
	for _, v := range slice {
		if v == s {
			return slice
		}
	}
	return append(slice, s)
}

// rowFromStringMap converts a map[string]string (from CSV) to domain.Row.
func rowFromStringMap(m map[string]string) domain.Row {
	row := make(domain.Row, len(m))
	for k, v := range m {
		if v == "" {
			row[k] = nil
		} else {
			row[k] = v
		}
	}
	return row
}

// jsonValueToString flattens a JSON-decoded value for use in a Row.
func jsonValueToString(v interface{}) interface{} {
	switch val := v.(type) {
	case map[string]interface{}:
		b, _ := json.Marshal(val)
		return string(b)
	case []interface{}:
		b, _ := json.Marshal(val)
		return string(b)
	case float64:
		return val
	case bool:
		return val
	case nil:
		return nil
	default:
		return fmt.Sprint(v)
	}
}
