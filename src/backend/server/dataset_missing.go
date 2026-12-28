package server

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/store"

	"github.com/google/uuid"
)

// A run input is a dataset ID or a file path. Dataset IDs are UUIDs, which no
// importable path is: the importer picks a format by file extension.
func isDatasetID(input string) bool {
	_, err := uuid.Parse(input)
	return err == nil
}

func missingDatasetError(id string) error {
	return fmt.Errorf("%w: %q. It may have been deleted; choose another dataset and start the run again", store.ErrDatasetNotFound, id)
}

// saveStartedRun records an accepted run after checking that the datasets it
// names exist. The shared lock makes the check and the save one step against a
// delete: the start waits for a delete in progress and then sees the dataset
// gone, or the delete runs later and sees the saved run.
func (s *Server) saveStartedRun(run *domain.Run) error {
	s.snapshotWork.RLock()
	defer s.snapshotWork.RUnlock()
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
	return s.store.SaveRun(run)
}
