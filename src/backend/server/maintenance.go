package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"refinery/src/backend/backup"
	"refinery/src/backend/domain"
)

// Dataset provenance used by garbage collection.
const (
	producedByMeta = "producedBy"
	producedByRun  = "run"
	// keepRunsPerWorkflow is how many latest runs per workflow keep their
	// intermediate results (the step cache).
	keepRunsPerWorkflow = 2
	// orphanTempAge protects snapshots still being written.
	orphanTempAge = time.Hour
)

var errSnapshotBusy = errors.New("snapshot storage is busy; retry when imports, runs or maintenance finish")

// GCResult reports what garbage collection removed.
type GCResult struct {
	DeletedDatasets int   `json:"deletedDatasets"`
	DeletedFiles    int   `json:"deletedFiles"`
	FreedBytes      int64 `json:"freedBytes"`
}

// collectGarbage deletes run-produced datasets no longer needed, and files in
// the snapshot directory no dataset references.
//
// Kept: every imported dataset and interactive commit; every run's input and
// output (run history); intermediates of each workflow's latest
// keepRunsPerWorkflow runs (the step cache). Deleted: other run-produced
// datasets, step-preview datasets older than previewKeepAge, and orphaned snapshot files (e.g. left by a crash).
func (s *Server) collectGarbage(ctx context.Context) (GCResult, error) {
	var result GCResult
	if s.store == nil {
		return result, nil
	}
	if !s.snapshotWork.TryLock() {
		return result, errSnapshotBusy
	}
	defer s.snapshotWork.Unlock()
	if err := ctx.Err(); err != nil {
		return result, err
	}
	runs, err := s.store.ListAllRuns() // newest first
	if err != nil {
		return result, err
	}
	keep := map[string]bool{}
	perWorkflow := map[string]int{}
	for _, run := range runs {
		keep[run.InputDatasetID] = true
		for _, ref := range run.ReferenceInputs {
			if ref != nil {
				keep[ref.DatasetID] = true
				keep[ref.Binding.DatasetID] = true
			}
		}
		for _, artifact := range run.Artifacts {
			if id, ok := artifact.Meta["datasetId"].(string); ok {
				keep[id] = true
			}
		}
		if perWorkflow[run.WorkflowID] < keepRunsPerWorkflow {
			for _, id := range run.StepDatasetIDs {
				keep[id] = true
			}
		}
		perWorkflow[run.WorkflowID]++
	}
	datasets, err := s.store.ListAllDatasets()
	if err != nil {
		return result, err
	}
	referenced := map[string]bool{}
	for _, ds := range datasets {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		stalePreview := ds.Meta[producedByMeta] == producedByPreview && time.Since(ds.CreatedAt) > previewKeepAge
		if (ds.Meta[producedByMeta] == producedByRun || stalePreview) && !keep[ds.ID] {
			freed, err := s.deleteDataset(ds)
			if err != nil {
				return result, err
			}
			result.DeletedDatasets++
			result.FreedBytes += freed
			continue
		}
		if ds.SnapshotPath != "" {
			referenced[filepath.Clean(ds.SnapshotPath)] = true
		}
	}
	files, err := os.ReadDir(filepath.Join(s.store.Dir(), "datasets"))
	if err != nil && !os.IsNotExist(err) {
		return result, err
	}
	for _, entry := range files {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		path := filepath.Join(s.store.Dir(), "datasets", entry.Name())
		info, err := entry.Info()
		if err != nil || entry.IsDir() || referenced[filepath.Clean(path)] {
			continue
		}
		if strings.HasPrefix(entry.Name(), ".snapshot-") && time.Since(info.ModTime()) < orphanTempAge {
			continue // possibly still being written
		}
		if err := os.Remove(path); err == nil {
			result.DeletedFiles++
			result.FreedBytes += info.Size()
		}
	}
	return result, nil
}

// deleteDataset removes a dataset's metadata, cached view and snapshot file,
// returning the bytes freed. The caller holds the exclusive snapshotWork lock.
func (s *Server) deleteDataset(ds *domain.Dataset) (int64, error) {
	s.removeDataset(ds.ID)
	if err := s.store.DeleteDataset(ds.ID); err != nil {
		return 0, err
	}
	if ds.SnapshotPath == "" {
		return 0, nil
	}
	info, err := os.Stat(ds.SnapshotPath)
	if err != nil {
		return 0, nil
	}
	if err := os.Remove(ds.SnapshotPath); err != nil {
		return 0, fmt.Errorf("delete snapshot of %q: %w", ds.ID, err)
	}
	return info.Size(), nil
}

// DiskUsage reports the data directory's size and the free space around it.
type DiskUsage struct {
	DataDir       string `json:"dataDir"`
	SnapshotBytes int64  `json:"snapshotBytes"`
	DatabaseBytes int64  `json:"databaseBytes"`
	FreeBytes     int64  `json:"freeBytes"`
	// LowSpace is set when free space drops below LowSpaceBytes.
	LowSpace bool `json:"lowSpace"`
}

// LowSpaceBytes is the free-space warning threshold.
const LowSpaceBytes = 2 << 30

func (s *Server) diskUsage() (DiskUsage, error) {
	dir := s.store.Dir()
	usage := DiskUsage{DataDir: dir}
	entries, _ := os.ReadDir(filepath.Join(dir, "datasets"))
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !e.IsDir() {
			usage.SnapshotBytes += info.Size()
		}
	}
	db := s.store.DBPath()
	for _, path := range []string{db, db + "-wal", db + "-shm"} {
		if info, err := os.Stat(path); err == nil {
			usage.DatabaseBytes += info.Size()
		}
	}
	free, err := freeBytes(dir)
	if err != nil {
		return usage, err
	}
	usage.FreeBytes = free
	usage.LowSpace = free < LowSpaceBytes
	return usage, nil
}

func (s *Server) handleDiskUsage(w http.ResponseWriter, _ *http.Request) {
	usage, err := s.diskUsage()
	if err != nil {
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, usage)
}

func (s *Server) handleGarbageCollect(w http.ResponseWriter, r *http.Request) {
	result, err := s.collectGarbage(r.Context())
	if err != nil {
		s.datasetError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// CollectGarbage runs garbage collection, e.g. at startup.
func (s *Server) CollectGarbage(ctx context.Context) (GCResult, error) {
	return s.collectGarbage(ctx)
}

// handleBackup writes a consistent archive of the data directory (database
// and snapshots) to the requested path, outside the data directory.
func (s *Server) handleBackup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := readBody(w, r, &req); err != nil || req.Path == "" {
		writeError(w, http.StatusBadRequest, "path is required")
		return
	}
	dest, err := filepath.Abs(req.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if rel, err := filepath.Rel(s.store.Dir(), dest); err == nil && !strings.HasPrefix(rel, "..") {
		writeError(w, http.StatusBadRequest, "the backup must be written outside the data directory")
		return
	}
	if !s.snapshotWork.TryLock() {
		s.datasetError(w, errSnapshotBusy)
		return
	}
	defer s.snapshotWork.Unlock()
	if err := backup.Create(r.Context(), s.store.DB(), s.store.Dir(), dest); err != nil {
		s.datasetError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": dest})
}
