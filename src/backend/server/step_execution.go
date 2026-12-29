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

// sqlDataset publishes a fresh immutable snapshot, never a dependency on an
// evictable view. DuckDB owns all intermediate execution and spill memory.
func (s *Server) sqlDataset(ctx context.Context, input *domain.Dataset, query, cacheID string, meta map[string]string) (*domain.Dataset, error) {
	return s.sqlDatasetWithTimestamps(ctx, input, query, cacheID, meta, nil, nil)
}

func (s *Server) sqlDatasetWithTimestamps(ctx context.Context, input *domain.Dataset, query, cacheID string, meta, kinds map[string]string, explicitZoned func(string) bool) (_ *domain.Dataset, err error) {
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
	combinedMeta := maps.Clone(input.Meta)
	if combinedMeta == nil {
		combinedMeta = make(map[string]string)
	}
	maps.Copy(combinedMeta, meta)
	maps.DeleteFunc(combinedMeta, func(key, _ string) bool { return strings.HasPrefix(key, domain.MetaTemporal) })
	combinedMeta[domain.MetaTemporalVersion] = domain.TemporalVersion
	for name, kind := range kinds {
		combinedMeta[domain.MetaTemporal+name] = kind
	}
	if explicitZoned != nil {
		columns, err := s.duckDB.DescribeTable(ctx, view)
		if err != nil {
			return nil, err
		}
		for _, column := range columns {
			if explicitZoned(column.Name) && domain.IsZonedTimestamp(column.DBType) {
				combinedMeta[domain.MetaTemporal+column.Name] = domain.TimestampZoned
			}
		}
	}
	// The cache key identifies this result alone; inheriting the input's would
	// make the input's step resolve to this dataset.
	delete(combinedMeta, stepCacheMeta)
	if cacheID != "" {
		combinedMeta[stepCacheMeta] = cacheID
	}
	if combinedMeta[domain.MetaLineageBrokenBy] != "" {
		delete(combinedMeta, domain.MetaSourceOrdinal)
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
	if spec.Op == domain.OpCompare && producedBy == producedByRun {
		// A run's findings are its own evidence, never another run's cached
		// snapshot: a replay publishes a distinct findings dataset.
		key = ""
	}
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
	if input.HasSourceOrdinal() && breaksSourceLineage(spec.Op) {
		if meta == nil {
			meta = map[string]string{}
		}
		meta[domain.MetaLineageBrokenBy] = string(spec.Op)
	}
	if spec.Op == domain.OpReplaceFromInput {
		return s.applyReplacement(ctx, &source, spec, key, meta)
	}
	if spec.Op == domain.OpCompare {
		return s.applyCompare(ctx, &source, spec, projectID, producedBy, key, meta)
	}
	var right *domain.Dataset
	query, cleanup, err := s.duckDB.TransformRelation(ctx, input, spec, func(id string) (*domain.Dataset, error) {
		dataset, err := s.dataset(id)
		right = dataset
		return dataset, err
	})
	if err != nil {
		return nil, err
	}
	defer cleanup()
	kinds := duckdb.TransformTimestampKinds(input, right, spec)
	var explicitZoned func(string) bool
	switch spec.Op {
	case domain.OpSQL:
		explicitZoned = func(string) bool { return true }
	case domain.OpDerived:
		explicitZoned = func(name string) bool { return name == spec.OutputColumn }
	}
	return s.sqlDatasetWithTimestamps(ctx, &source, query, key, meta, kinds, explicitZoned)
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
	compare, err := domain.ParseCompareSpec(spec.Params)
	if err != nil {
		return nil, err
	}
	current, referenceEmptied, err := s.applyReferenceSteps(ctx, actual, compare.ReferenceSteps, projectID, producedBy)
	if err != nil {
		return nil, err
	}
	query, err := s.duckDB.CompareRelation(expected, current, compare)
	if err != nil {
		return nil, err
	}
	summary, err := s.duckDB.CompareSummary(ctx, expected, current, compare)
	if err != nil {
		return nil, err
	}
	summary.FailOn = compare.FailOn
	summary.ReferenceEmptied = referenceEmptied
	summary.TolerancesRecorded = true
	for _, field := range compare.Fields {
		if field.Absolute > 0 || field.Relative > 0 {
			summary.Tolerances = append(summary.Tolerances, domain.CompareTolerance{Field: field.Expected, Absolute: field.Absolute, Relative: field.Relative})
		}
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

// applyReferenceSteps prepares a compare's reference and counts the values each
// step turned empty: two empty values compare as equal, so the loss must show.
// Only steps that keep every row in place are counted, row by row, so a blank
// that was never a value (a new column, an empty cell) is not reported.
func (s *Server) applyReferenceSteps(ctx context.Context, reference *domain.Dataset, steps []domain.TransformSpec, projectID, producedBy string) (*domain.Dataset, map[string]int64, error) {
	current := reference
	var emptied map[string]int64
	for i, step := range steps {
		next, err := s.applyDatasetTransform(ctx, current, step, projectID, producedBy)
		if err != nil {
			return nil, nil, fmt.Errorf("compare: reference_steps[%d]: %w", i, err)
		}
		if pairs := rowAlignedColumns(step, current.Columns); len(pairs) > 0 && current.RowCount == next.RowCount {
			counts, err := s.duckDB.ContentEmptiedByRow(ctx, current.SnapshotPath, next.SnapshotPath, pairs)
			if err != nil {
				return nil, nil, fmt.Errorf("compare: reference_steps[%d]: %w", i, err)
			}
			for column, n := range counts {
				if n == 0 {
					continue
				}
				if emptied == nil {
					emptied = map[string]int64{}
				}
				emptied[column] += n
			}
		}
		current = next
	}
	return current, emptied, nil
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
	stepCacheVersion = "6"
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
	if isDatasetID(input) {
		return nil, missingDatasetError(input)
	}
	return s.importDatasetLocked(ctx, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: input}, "")
}
