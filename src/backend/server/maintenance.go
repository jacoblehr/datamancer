package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"datamancer/src/backend/backup"
	"datamancer/src/backend/domain"
	"datamancer/src/backend/sysinfo"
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

type cleanupItem struct {
	ID      string `json:"datasetId,omitempty"`
	Name    string `json:"name"`
	Bytes   int64  `json:"bytes"`
	dataset *domain.Dataset
	path    string
}

type cleanupPlan struct {
	Token string        `json:"token"`
	Items []cleanupItem `json:"items"`
	Bytes int64         `json:"bytes"`
}

var errCleanupChanged = errors.New("cleanup candidates changed; preview them again before deleting")

// collectGarbage deletes run-produced datasets no longer needed, and files in
// the snapshot directory no dataset references.
//
// Kept: every imported dataset and interactive commit; every run's input and
// output (run history); intermediates of each workflow's latest
// keepRunsPerWorkflow runs (the step cache). Deleted: other run-produced
// datasets, step-preview datasets older than previewKeepAge, and orphaned snapshot files (e.g. left by a crash).
func (s *Server) collectGarbage(ctx context.Context) (GCResult, error) {
	_, result, err := s.cleanup(ctx, keepRunsPerWorkflow, false, "")
	return result, err
}

// retainedDatasets returns the IDs of datasets cleanup must keep: every
// workflow's selected inputs; each run's inputs, references, provenance
// snapshots, check-failure snapshot and output; and the step intermediates of
// each workflow's newest keepRecent runs (all of them when keepRecent < 0).
// runs must be ordered newest first.
func retainedDatasets(workflows []*domain.Workflow, runs []*domain.Run, keepRecent int) map[string]bool {
	keep := map[string]bool{}
	for _, wf := range workflows {
		for _, id := range wf.SelectedInputs {
			keep[id] = true
		}
	}
	perWorkflow := map[string]int{}
	for _, run := range runs {
		keep[run.InputDatasetID] = true
		if run.CheckFailure != nil {
			keep[run.CheckFailure.SnapshotID] = true
		}
		if run.Provenance != nil {
			for _, id := range run.Provenance.Snapshots {
				keep[id] = true
			}
		}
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
		// Compare findings are authoritative evidence, not merely the latest
		// pipeline output. Keep them for successful and failed historical runs.
		for _, summary := range run.CompareSummaries {
			keep[summary.FindingsDataset] = true
		}
		if keepRecent < 0 || perWorkflow[run.WorkflowID] < keepRecent {
			for _, id := range run.StepDatasetIDs {
				keep[id] = true
			}
		}
		perWorkflow[run.WorkflowID]++
	}
	delete(keep, "")
	return keep
}

func (s *Server) buildCleanupPlan(ctx context.Context, keepRecent int) (cleanupPlan, error) {
	plan := cleanupPlan{Items: []cleanupItem{}}
	if err := ctx.Err(); err != nil {
		return plan, err
	}
	runs, err := s.store.ListAllRuns() // newest first
	if err != nil {
		return plan, err
	}
	workflows, err := s.store.ListWorkflows()
	if err != nil {
		return plan, err
	}
	keep := retainedDatasets(workflows, runs, keepRecent)
	datasets, err := s.store.ListAllDatasets()
	if err != nil {
		return plan, err
	}
	referenced := map[string]bool{}
	for _, ds := range datasets {
		if ctx.Err() != nil {
			return plan, ctx.Err()
		}
		stalePreview := ds.Meta[producedByMeta] == producedByPreview && time.Since(ds.CreatedAt) > previewKeepAge
		if (ds.Meta[producedByMeta] == producedByRun || stalePreview) && !keep[ds.ID] && ds.Meta["pinned"] != "true" {
			item := cleanupItem{ID: ds.ID, Name: ds.Name, dataset: ds}
			if info, err := os.Stat(ds.SnapshotPath); err == nil {
				item.Bytes = info.Size()
			}
			plan.Items = append(plan.Items, item)
			plan.Bytes += item.Bytes
		}
		if ds.SnapshotPath != "" {
			referenced[filepath.Clean(ds.SnapshotPath)] = true
		}
	}
	files, err := os.ReadDir(filepath.Join(s.store.Dir(), "datasets"))
	if err != nil && !os.IsNotExist(err) {
		return plan, err
	}
	for _, entry := range files {
		if err := ctx.Err(); err != nil {
			return plan, err
		}
		path := filepath.Join(s.store.Dir(), "datasets", entry.Name())
		info, err := entry.Info()
		if err != nil || entry.IsDir() || referenced[filepath.Clean(path)] {
			continue
		}
		if strings.HasPrefix(entry.Name(), ".snapshot-") && time.Since(info.ModTime()) < orphanTempAge {
			continue // possibly still being written
		}
		plan.Items = append(plan.Items, cleanupItem{Name: entry.Name(), Bytes: info.Size(), path: path})
		plan.Bytes += info.Size()
	}
	data, err := json.Marshal(plan.Items)
	if err != nil {
		return plan, err
	}
	plan.Token = fmt.Sprintf("%x", sha256.Sum256(data))
	return plan, nil
}

func (s *Server) cleanup(ctx context.Context, keepRecent int, preview bool, token string) (cleanupPlan, GCResult, error) {
	var result GCResult
	if !s.snapshotWork.TryLock() {
		return cleanupPlan{}, result, errSnapshotBusy
	}
	defer s.snapshotWork.Unlock()
	plan, err := s.buildCleanupPlan(ctx, keepRecent)
	if err != nil || preview {
		return plan, result, err
	}
	if token != "" && token != plan.Token {
		return plan, result, errCleanupChanged
	}
	for _, item := range plan.Items {
		if err := ctx.Err(); err != nil {
			return plan, result, err
		}
		if item.dataset != nil {
			freed, err := s.deleteDataset(item.dataset)
			if err != nil {
				return plan, result, err
			}
			result.DeletedDatasets++
			result.FreedBytes += freed
		} else if err := os.Remove(item.path); err == nil {
			result.DeletedFiles++
			result.FreedBytes += item.Bytes
		}
	}
	return plan, result, nil
}

// deleteDataset removes a dataset's metadata, cache entry and snapshot file,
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
	free, err := sysinfo.FreeDiskBytes(dir)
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

func (s *Server) handleRetention(w http.ResponseWriter, r *http.Request) {
	var req struct {
		KeepRecent int    `json:"keepRecent"`
		Token      string `json:"token"`
	}
	if err := readBody(w, r, &req); err != nil || req.KeepRecent < 0 || req.KeepRecent > 100 {
		writeError(w, http.StatusBadRequest, "keepRecent must be between 0 and 100")
		return
	}
	plan, result, err := s.cleanup(r.Context(), req.KeepRecent, req.Token == "", req.Token)
	if errors.Is(err, errCleanupChanged) {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		s.datasetError(w, err)
		return
	}
	if req.Token == "" {
		writeJSON(w, http.StatusOK, plan)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// CollectGarbage handles startup housekeeping without expiring saved run
// intermediates. The user chooses which runs to retain in the cleanup preview.
func (s *Server) CollectGarbage(ctx context.Context) (GCResult, error) {
	_, result, err := s.cleanup(ctx, -1, false, "")
	return result, err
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
