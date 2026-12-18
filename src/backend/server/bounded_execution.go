package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/store"

	"github.com/google/uuid"
)

// Budgets for work held in Go memory (the bounded Go transform path).
const (
	maxGoRows        = 50_000
	maxGoCells       = 1_000_000
	maxGoValueBytes  = 16 << 20
	maxColumns       = 1024
	operationTimeout = 2 * time.Minute
)

var errMaterializationLimit = errors.New("Go materialization limit exceeded")
var errDatasetExecution = errors.New("dataset execution failed")

func materializationShape(ds *domain.Dataset, limit int) error {
	if len(ds.Columns) > maxColumns {
		return fmt.Errorf("%w: more than 1024 columns", errMaterializationLimit)
	}
	rows := ds.RowCount
	if limit > 0 && rows > int64(limit) {
		rows = int64(limit)
	}
	if rows > maxGoRows || (len(ds.Columns) > 0 && rows > maxGoCells/int64(len(ds.Columns))) {
		return fmt.Errorf("%w: %d rows / %d columns; use disk-backed transforms or a smaller input", errMaterializationLimit, rows, len(ds.Columns))
	}
	return nil
}

func materializedBytes(rows []domain.Row) error {
	var size int
	for _, row := range rows {
		encoded, err := json.Marshal(row)
		if err != nil {
			return err
		}
		size += len(encoded)
		if size > maxGoValueBytes {
			return fmt.Errorf("%w: more than 16 MiB of row values", errMaterializationLimit)
		}
	}
	return nil
}

// sqlDataset publishes a fresh immutable snapshot, never a dependency on an
// evictable view. DuckDB owns all intermediate execution and spill memory.
func (s *Server) sqlDataset(ctx context.Context, input *domain.Dataset, query, cacheID string, meta map[string]string) (_ *domain.Dataset, err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("%w: %w", errDatasetExecution, err)
		}
	}()
	id := uuid.New().String()
	view := "result_" + strings.ReplaceAll(id, "-", "_")
	if err := s.duckDB.CreateViewAs(ctx, view, query); err != nil {
		return nil, err
	}
	defer s.duckDB.DropView(context.Background(), view)
	if cacheID != "" {
		if meta == nil {
			meta = map[string]string{}
		}
		meta[stepCacheMeta] = cacheID
	}
	combinedMeta := make(map[string]string, len(input.Meta)+len(meta))
	maps.Copy(combinedMeta, input.Meta)
	maps.Copy(combinedMeta, meta)
	if combinedMeta["lineageBrokenBy"] != "" {
		delete(combinedMeta, "sourceOrdinal")
	}
	if len(combinedMeta) == 0 {
		combinedMeta = nil
	}
	out := &domain.Dataset{ID: id, Name: input.Name, SourceID: input.ID, ProjectID: input.ProjectID, CreatedAt: time.Now(), Meta: combinedMeta}
	if err := s.publishDatasetSnapshot(ctx, out, view); err != nil {
		return nil, err
	}
	return out, nil
}

// applyDatasetTransform runs a transform in DuckDB and publishes the result
// as a new snapshot. Every dataset is snapshot-backed and every operation has
// a SQL (or Go UDF) form, so no rows are loaded into Go.
func (s *Server) applyDatasetTransform(ctx context.Context, input *domain.Dataset, spec domain.TransformSpec, projectID, producedBy string) (*domain.Dataset, error) {
	if input.SnapshotPath == "" {
		return nil, fmt.Errorf("dataset %q has no snapshot", input.ID)
	}
	key := stepCacheKey(input, spec)
	if cached := s.cachedStep(ctx, key); cached != nil {
		cached.ProjectID = projectID // scope this result for the caller, without rewriting the cached snapshot
		return cached, nil
	}
	// The cache key uses the input project; a new result belongs to the
	// workflow's project, which can differ for an unbound preview input.
	source := *input
	source.ProjectID = projectID
	var meta map[string]string
	if producedBy != "" {
		meta = map[string]string{producedByMeta: producedBy}
	}
	if input.Meta != nil && input.Meta["sourceOrdinal"] == "true" && breaksSourceLineage(spec.Op) {
		if meta == nil {
			meta = map[string]string{}
		}
		meta["lineageBrokenBy"] = string(spec.Op)
	}
	if spec.Op == domain.OpReplaceFromInput {
		return s.applyReplacement(ctx, &source, spec, key, meta)
	}
	if spec.Op == domain.OpCompare {
		return s.applyCompare(ctx, &source, spec, projectID, producedBy, key, meta)
	}
	query, cleanup, err := s.duckDB.TransformRelation(ctx, input, spec, s.datasetResolver(ctx))
	if err != nil {
		return nil, err
	}
	defer cleanup()
	return s.sqlDataset(ctx, &source, query, key, meta)
}

func breaksSourceLineage(op domain.TransformOp) bool {
	switch op {
	case domain.OpSQL, domain.OpJoin, domain.OpUnion, domain.OpAggregate:
		return true
	default:
		return false
	}
}

// datasetResolver looks up datasets referenced by join/union steps.
func (s *Server) datasetResolver(ctx context.Context) duckdb.DatasetResolver {
	return func(id string) (*domain.Dataset, error) { return s.dataset(id) }
}

func (s *Server) applyCompare(ctx context.Context, expected *domain.Dataset, spec domain.TransformSpec, projectID, producedBy, key string, meta map[string]string) (*domain.Dataset, error) {
	refID, _ := spec.Params["dataset"].(string)
	if refID == "" {
		return nil, fmt.Errorf("compare: params.dataset is required")
	}
	actual, err := s.dataset(refID)
	if err != nil {
		return nil, fmt.Errorf("compare: %w", err)
	}
	current := actual
	rawSteps, _ := spec.Params["reference_steps"].([]any)
	if len(rawSteps) > 32 {
		return nil, fmt.Errorf("compare: reference_steps is limited to 32 steps")
	}
	for i, raw := range rawSteps {
		data, err := json.Marshal(raw)
		if err != nil {
			return nil, fmt.Errorf("compare: reference_steps[%d]: %w", i, err)
		}
		var child domain.TransformSpec
		if err := json.Unmarshal(data, &child); err != nil {
			return nil, fmt.Errorf("compare: reference_steps[%d]: %w", i, err)
		}
		if child.Op == domain.OpCompare || child.Op == domain.OpJoin || child.Op == domain.OpUnion || child.Op == domain.OpReplaceFromInput {
			return nil, fmt.Errorf("compare: reference_steps[%d] operation %q is not single-input", i, child.Op)
		}
		if child.Op == domain.OpSQL {
			query, _ := child.Params["query"].(string)
			lower := strings.ToLower(query)
			for _, banned := range []string{"random(", "now(", "current_timestamp", "current_date"} {
				if strings.Contains(lower, banned) {
					return nil, fmt.Errorf("compare: reference_steps[%d] nondeterministic SQL function %q is not allowed", i, banned)
				}
			}
		}
		if child.Params != nil {
			if _, ok := child.Params["input"]; ok {
				return nil, fmt.Errorf("compare: reference_steps[%d] cannot bind input", i)
			}
			if _, ok := child.Params["dataset"]; ok {
				return nil, fmt.Errorf("compare: reference_steps[%d] cannot use dataset", i)
			}
		}
		current, err = s.applyDatasetTransform(ctx, current, child, projectID, producedBy)
		if err != nil {
			return nil, fmt.Errorf("compare: reference_steps[%d]: %w", i, err)
		}
	}
	query, err := s.duckDB.CompareRelation(expected, current, spec)
	if err != nil {
		return nil, err
	}
	summary, err := s.duckDB.CompareSummary(ctx, expected, current, spec, "", "")
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(summary)
	if err != nil {
		return nil, err
	}
	if meta == nil {
		meta = map[string]string{}
	}
	meta[compareSummaryMeta] = string(encoded)
	return s.sqlDataset(ctx, expected, query, key, meta)
}

// compareSummaryMeta carries a compare step's summary on its findings
// dataset, so a cached step result keeps it.
const compareSummaryMeta = "compareSummary"

// compareSummary decodes the summary applyCompare stored on a compare step's
// findings dataset, labelled with the step; nil if the dataset carries none.
func compareSummary(stepID string, findings *domain.Dataset) (*domain.CompareSummary, error) {
	raw := findings.Meta[compareSummaryMeta]
	if raw == "" {
		return nil, nil
	}
	var summary domain.CompareSummary
	if err := json.Unmarshal([]byte(raw), &summary); err != nil {
		return nil, err
	}
	summary.StepID, summary.FindingsDataset = stepID, findings.ID
	return &summary, nil
}

// Step results are cached by input and step: snapshots are immutable, so the
// same spec over the same input dataset yields the same result. Bump
// stepCacheVersion whenever transform semantics change.
const (
	stepCacheVersion = "1"
	stepCacheMeta    = "stepCacheKey"
)

// stepCacheKey identifies a transform step's result; "" means the step is
// not cached (SQL steps may be non-deterministic, e.g. random() or now()).
func stepCacheKey(input *domain.Dataset, spec domain.TransformSpec) string {
	if spec.Op == domain.OpSQL {
		return ""
	}
	if spec.Op == domain.OpReplaceFromInput {
		return cacheKey("transform", input, struct {
			Spec      domain.TransformSpec
			Reference string
		}{spec, spec.BoundReferenceID})
	}
	return cacheKey("transform", input, spec)
}

// cacheKey hashes a step kind, the input dataset and the step's definition.
func cacheKey(kind string, input *domain.Dataset, definition any) string {
	encoded, err := json.Marshal(definition) // map keys are marshalled sorted
	if err != nil {
		return ""
	}
	sum := sha256.Sum256([]byte(stepCacheVersion + "\x00" + kind + "\x00" + input.ID + "\x00" + input.ProjectID + "\x00" + string(encoded)))
	return hex.EncodeToString(sum[:])
}

// cachedStep returns a previous result for key whose snapshot is still
// readable, or nil.
func (s *Server) cachedStep(ctx context.Context, key string) *domain.Dataset {
	if key == "" {
		return nil
	}
	id, err := s.store.FindDatasetByMeta(stepCacheMeta, key)
	if err != nil {
		return nil
	}
	cached, err := s.dataset(id)
	if err != nil {
		return nil
	}
	return cached
}

// runInputMetadata is called with snapshotWork held for the run.
func (s *Server) runInputMetadata(ctx context.Context, input string) (*domain.Dataset, error) {
	ds, err := s.dataset(input)
	if !errors.Is(err, store.ErrDatasetNotFound) {
		return ds, err
	}
	return s.importDatasetLocked(ctx, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: input}, "")
}
