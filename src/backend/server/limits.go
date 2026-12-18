package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"datamancer/src/backend/domain"
)

// Bounds on what one response may carry. Datasets of any size stay on disk;
// these limit the rows and bytes a page, preview or findings read returns.
const (
	maxPageRows      = 50_000
	maxPageCells     = 1_000_000
	maxPageBytes     = 16 << 20
	maxColumns       = 1024
	operationTimeout = 2 * time.Minute
)

var errResultTooLarge = errors.New("result exceeds the response limit")
var errDatasetExecution = errors.New("dataset execution failed")

// checkPageShape refuses a read of ds whose rows (capped at limit when set)
// or cells would exceed the page bounds.
func checkPageShape(ds *domain.Dataset, limit int) error {
	if len(ds.Columns) > maxColumns {
		return fmt.Errorf("%w: more than %d columns", errResultTooLarge, maxColumns)
	}
	rows := ds.RowCount
	if limit > 0 && rows > int64(limit) {
		rows = int64(limit)
	}
	if rows > maxPageRows || (len(ds.Columns) > 0 && rows > maxPageCells/int64(len(ds.Columns))) {
		return fmt.Errorf("%w: %d rows / %d columns; request fewer rows", errResultTooLarge, rows, len(ds.Columns))
	}
	return nil
}

// checkPageBytes refuses rows whose encoded values exceed maxPageBytes.
func checkPageBytes(rows []domain.Row) error {
	var size int
	for _, row := range rows {
		encoded, err := json.Marshal(row)
		if err != nil {
			return err
		}
		size += len(encoded)
		if size > maxPageBytes {
			return fmt.Errorf("%w: more than %d MiB of row values", errResultTooLarge, maxPageBytes>>20)
		}
	}
	return nil
}
