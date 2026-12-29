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
	"regexp"
	"slices"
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

// retainedDatasets returns the IDs of datasets cleanup must keep: every
// workflow's selected inputs; the inputs a queued or running run has yet to
// resolve; each run's inputs, references, provenance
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
		keepSteps := keepRecent < 0 || perWorkflow[run.WorkflowID] < keepRecent
		for _, id := range runEvidenceIDs(run, keepSteps) {
			keep[id] = true
		}
		perWorkflow[run.WorkflowID]++
		if run.Status == domain.RunStatusPending || run.Status == domain.RunStatusRunning {
			for _, id := range run.InputFiles {
				keep[id] = true
			}
		}
	}
	delete(keep, "")
	return keep
}

// runEvidenceIDs returns the dataset IDs one run keeps: its inputs, reference
// inputs, provenance snapshots, check-failure snapshot, compare findings and
// output. Compare findings are authoritative evidence, not merely the latest
// pipeline output, so they are kept for successful and failed historical runs.
// Step intermediates (the step cache) are included only when includeSteps.
func runEvidenceIDs(run *domain.Run, includeSteps bool) []string {
	ids := []string{run.InputDatasetID, run.OutputDatasetID}
	if run.CheckFailure != nil {
		ids = append(ids, run.CheckFailure.SnapshotID)
	}
	if run.Provenance != nil {
		for _, id := range run.Provenance.Snapshots {
			ids = append(ids, id)
		}
	}
	for _, ref := range run.ReferenceInputs {
		if ref != nil {
			ids = append(ids, ref.DatasetID, ref.Binding.DatasetID)
		}
	}
	for _, summary := range run.CompareSummaries {
		ids = append(ids, summary.FindingsDataset)
	}
	if includeSteps {
		ids = append(ids, run.StepDatasetIDs...)
	}
	return ids
}

// runReferencesDataset reports whether a saved run depends on the dataset: any
// retained evidence (including step intermediates), or a raw input ID that a
// queued run has not resolved yet.
func runReferencesDataset(run *domain.Run, id string) bool {
	if slices.Contains(runEvidenceIDs(run, true), id) {
		return true
	}
	if run.Binding != nil && run.Binding.DatasetID == id {
		return true
	}
	for _, value := range run.InputFiles {
		if value == id {
			return true
		}
	}
	return false
}

// ownedSnapshotName matches only the file names Datamancer writes in datasets/:
// published snapshots, their temporaries, and the tmp_ file DuckDB's COPY uses
// while overwriting a temporary. Cleanup never deletes any other name.
var ownedSnapshotName = regexp.MustCompile(`^([0-9a-f]{64}|(tmp_)?\.snapshot-\d+)\.parquet$`)

// checkOwnedDirs refuses a datasets/ or tmp/ that is a symlink (or anything
// else but a real directory), so cleanup cannot delete through it.
func checkOwnedDirs(dataDir string) error {
	for _, name := range []string{"datasets", "tmp"} {
		path := filepath.Join(dataDir, name)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("%s must be a real directory, not a symlink or file", path)
		}
	}
	return nil
}

func (s *Server) buildCleanupPlan(ctx context.Context, keepRecent int) (cleanupPlan, error) {
	plan := cleanupPlan{Items: []cleanupItem{}}
	if err := ctx.Err(); err != nil {
		return plan, err
	}
	if err := checkOwnedDirs(s.store.Dir()); err != nil {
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
			if info, ok := s.ownedSnapshot(ds.SnapshotPath); ok {
				item.Bytes = info.Size()
			}
			plan.Items = append(plan.Items, item)
			plan.Bytes += item.Bytes
		}
		if ds.SnapshotPath != "" {
			referenced[filepath.Clean(ds.SnapshotPath)] = true
		}
	}
	// A new or empty database is no evidence that a snapshot is unwanted: the
	// real one may have been moved, lost or not yet restored.
	var files []os.DirEntry
	if !s.store.Created() && len(datasets) > 0 {
		files, err = os.ReadDir(filepath.Join(s.store.Dir(), "datasets"))
		if err != nil && !os.IsNotExist(err) {
			return plan, err
		}
	}
	for _, entry := range files {
		if err := ctx.Err(); err != nil {
			return plan, err
		}
		path := filepath.Join(s.store.Dir(), "datasets", entry.Name())
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || !ownedSnapshotName.MatchString(entry.Name()) || referenced[filepath.Clean(path)] {
			continue
		}
		if strings.Contains(entry.Name(), ".snapshot-") && time.Since(info.ModTime()) < orphanTempAge {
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

// cleanup deletes run-produced datasets no longer needed, and files in the
// snapshot directory no dataset references. With preview it only plans the
// deletion; otherwise token must match the plan being applied.
//
// Kept: every imported dataset and interactive commit; every run's input and
// output (run history); intermediates of each workflow's latest keepRecent
// runs (the step cache). Deleted: other run-produced datasets, step-preview
// datasets older than previewKeepAge, and orphaned snapshot files (e.g. left
// by a crash). Orphans are left alone when the database was just created or
// holds no datasets.
func (s *Server) cleanup(ctx context.Context, keepRecent int, preview bool, token string) (cleanupPlan, GCResult, error) {
	var result GCResult
	if !s.snapshotWork.TryLock() {
		return cleanupPlan{}, result, errSnapshotBusy
	}
	defer s.snapshotWork.Unlock()
	// Before the plan reads the runs, so every start is in one or the other.
	defer s.collectStartClaims()()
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
			freed, deleted, err := s.deleteUnclaimed(item.dataset)
			if err != nil {
				return plan, result, err
			}
			if deleted {
				result.DeletedDatasets++
				result.FreedBytes += freed
			}
		} else if err := os.Remove(item.path); err == nil {
			result.DeletedFiles++
			result.FreedBytes += item.Bytes
		}
	}
	return plan, result, nil
}

// ownedSnapshot reports whether a recorded path is a file Datamancer may
// delete: a regular file with a snapshot name, directly inside this data
// directory's real datasets/ folder. A database can record any path.
func (s *Server) ownedSnapshot(path string) (os.FileInfo, bool) {
	if filepath.Dir(path) != filepath.Join(s.store.Dir(), "datasets") ||
		!ownedSnapshotName.MatchString(filepath.Base(path)) || checkOwnedDirs(s.store.Dir()) != nil {
		return nil, false
	}
	info, err := os.Lstat(filepath.Clean(path))
	if err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	return info, true
}

// deleteDataset removes a dataset's metadata and snapshot file,
// returning the bytes freed. A file ownedSnapshot rejects is left in place. The
// caller holds the exclusive snapshotWork lock and datasetRefs.
func (s *Server) deleteDataset(ds *domain.Dataset) (int64, error) {
	if err := s.store.DeleteDataset(ds.ID); err != nil {
		return 0, err
	}
	info, ok := s.ownedSnapshot(ds.SnapshotPath)
	if !ok {
		return 0, nil
	}
	if err := os.Remove(filepath.Clean(ds.SnapshotPath)); err != nil {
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
		s.writeErr(w, err)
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
	if hasDotDot(req.Path) {
		writeError(w, http.StatusBadRequest, dotDotRefused)
		return
	}
	dest, err := filepath.Abs(req.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Judge dest, the path written.
	if err := s.checkDestination(dest); err != nil {
		writeError(w, http.StatusBadRequest, "the backup must be written outside the private data folder")
		return
	}
	if !s.snapshotWork.TryLock() {
		s.writeErr(w, errSnapshotBusy)
		return
	}
	defer s.snapshotWork.Unlock()
	if err := backup.Create(r.Context(), s.store.DB(), s.store.Dir(), dest); err != nil {
		s.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": dest})
}
