package store

import (
	"database/sql"
	"encoding/json"
	"fmt"

	"refinery/src/backend/domain"
)

// DatasetMetadata avoids transferring legacy/materialized row blobs into Go
// merely to inspect a schema. Size includes the stored JSON and its metadata.
func (s *Store) DatasetMetadata(id string) (*domain.Dataset, int64, error) {
	var data string
	var size int64
	err := s.db.QueryRow(`SELECT json_remove(data, '$.rows'), length(CAST(data AS BLOB)) FROM datasets WHERE id = ?`, id).Scan(&data, &size)
	if err == sql.ErrNoRows {
		return nil, 0, fmt.Errorf("%w: %q", ErrDatasetNotFound, id)
	}
	if err != nil {
		return nil, 0, err
	}
	var ds domain.Dataset
	if err := json.Unmarshal([]byte(data), &ds); err != nil {
		return nil, 0, err
	}
	return &ds, size, nil
}
