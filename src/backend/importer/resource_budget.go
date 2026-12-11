package importer

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

var ErrResourceLimit = errors.New("in-memory import limit exceeded")

const (
	ColumnLimit    = 1024
	RowLimit       = 50_000
	CellLimit      = 1_000_000
	ValueByteLimit = 16 << 20
)

type rowBudget struct{ rows, cells, bytes int }

func (b *rowBudget) add(row map[string]any) error {
	b.rows++
	b.cells += len(row)
	if b.rows > RowLimit || b.cells > CellLimit || len(row) > ColumnLimit {
		return fmt.Errorf("%w: use CSV/Parquet disk-backed import or a smaller query/file", ErrResourceLimit)
	}
	encoded, err := json.Marshal(row)
	if err != nil {
		return err
	}
	b.bytes += len(encoded)
	if b.bytes > ValueByteLimit {
		return fmt.Errorf("%w: more than 16 MiB of row values", ErrResourceLimit)
	}
	return nil
}

func checkFileBudget(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Size() > ValueByteLimit {
		return fmt.Errorf("%w: file exceeds 16 MiB; use the disk-backed CSV/Parquet path", ErrResourceLimit)
	}
	return nil
}
