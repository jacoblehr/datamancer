package server

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/store"

	"github.com/google/uuid"
)

// A run input is a dataset ID or a file path. Dataset IDs are UUIDs, and a
// 64-character hex name is a step cache key or snapshot name. Neither is an
// importable path: the importer picks a format by file extension.
func isDatasetID(input string) bool {
	if _, err := uuid.Parse(input); err == nil {
		return true
	}
	decoded, err := hex.DecodeString(input)
	return err == nil && len(decoded) == sha256.Size
}

func missingDatasetError(id string) error {
	return fmt.Errorf("%w: %q. It may have been deleted; choose another dataset and start the run again", store.ErrDatasetNotFound, id)
}

// saveStartedRun records an accepted run after checking that the datasets it
// names exist. A start waits for a dataset being deleted and then reports it
// missing; a later delete sees the saved run, and a running cleanup sees the
// claim.
func (s *Server) saveStartedRun(run *domain.Run) error {
	s.datasetRefs.Lock()
	defer s.datasetRefs.Unlock()
	for _, key := range slices.Sorted(maps.Keys(run.InputFiles)) {
		id := run.InputFiles[key]
		if !isDatasetID(id) {
			continue
		}
		_, err := s.store.GetDataset(id)
		if errors.Is(err, store.ErrDatasetNotFound) {
			return fmt.Errorf("input %q: %w", key, missingDatasetError(id))
		}
		if err != nil {
			return err
		}
	}
	if err := s.store.SaveRun(run); err != nil {
		return err
	}
	if s.startClaims != nil {
		for _, id := range run.InputFiles {
			s.startClaims[id] = true
		}
	}
	return nil
}

// collectStartClaims records run inputs until the returned function is called.
func (s *Server) collectStartClaims() (stop func()) {
	s.datasetRefs.Lock()
	defer s.datasetRefs.Unlock()
	s.startClaims = map[string]bool{}
	return func() {
		s.datasetRefs.Lock()
		defer s.datasetRefs.Unlock()
		s.startClaims = nil
	}
}

// deleteUnclaimed deletes a cleanup candidate unless a run has started on it
// since the cleanup began.
func (s *Server) deleteUnclaimed(ds *domain.Dataset) (freed int64, deleted bool, err error) {
	s.datasetRefs.Lock()
	defer s.datasetRefs.Unlock()
	if s.startClaims[ds.ID] {
		return 0, false, nil
	}
	freed, err = s.deleteDataset(ds)
	return freed, err == nil, err
}
