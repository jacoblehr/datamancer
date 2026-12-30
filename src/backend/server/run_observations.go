package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/profiler"
	"datamancer/src/backend/recipe"
	"datamancer/src/backend/store"
	"datamancer/src/backend/workflow"
)

// runObservationsMax bounds the observations one run's check counts.
const runObservationsMax = 500

// How an observation that is still in the output differs from the previous run's.
const (
	observationNew   = "new"
	observationMore  = "more"
	observationSame  = "same"
	observationFewer = "fewer"
)

// runObservation is one observation of a run. Rows counts the output rows it
// flags, which are the rows the affected-rows view lists.
type runObservation struct {
	Type   string `json:"type"`
	Column string `json:"column,omitempty"` // empty = whole rows
	Rows   int64  `json:"rows"`
	Change string `json:"change,omitempty"` // empty without an earlier run
}

type runObservations struct {
	// Applicable is false when the output is a comparison's findings, not data.
	Applicable      bool             `json:"applicable"`
	OutputDatasetID string           `json:"outputDatasetId,omitempty"`
	Columns         []domain.Column  `json:"columns"`
	Still           []runObservation `json:"still"`
	// Fixed were observed in the run's input and flag no output row.
	Fixed []runObservation `json:"fixed"`
	// ComparisonFailed reports an earlier run whose output could not be read.
	ComparisonFailed bool `json:"comparisonFailed,omitempty"`
}

type observationKey struct {
	column string
	kind   domain.IssueType
}

// handleRunObservations says what is still wrong in a successful run's output.
// It changes no data or recipe; the only write is the cached profile.
func (s *Server) handleRunObservations(w http.ResponseWriter, r *http.Request) {
	run, err := s.store.GetRunContext(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeErr(w, err)
		return
	}
	if run.Status != domain.RunStatusSucceeded || run.OutputDatasetID == "" {
		writeError(w, http.StatusConflict, "only a successful run has an output to check")
		return
	}
	result, err := s.runObservations(r.Context(), run)
	if err != nil {
		s.writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) runObservations(ctx context.Context, run *domain.Run) (*runObservations, error) {
	result := &runObservations{Columns: []domain.Column{}, Still: []runObservation{}, Fixed: []runObservation{}}
	if run.OutputLabel() == "findings written" {
		return result, nil
	}
	output, after, err := s.observed(ctx, run.OutputDatasetID)
	if err != nil {
		return nil, fmt.Errorf("check output of run %q: %w", run.ID, err)
	}
	input, before, err := s.observed(ctx, run.InputDatasetID)
	if err != nil {
		return nil, fmt.Errorf("check input of run %q: %w", run.ID, err)
	}
	result.Applicable, result.OutputDatasetID, result.Columns = true, output.ID, output.Columns
	previous, err := s.previousRun(ctx, run)
	if err != nil {
		return nil, err
	}
	result.ComparisonFailed = run.PreviousRunID != "" && previous == nil

	keys, inInput, err := observationKeys(after, before, previous)
	if err != nil {
		return nil, err
	}
	same := sameColumns(run, input)
	if err := s.observeRepeatedIDs(ctx, input, output, same, len(keys), result); err != nil {
		return nil, err
	}
	for _, key := range keys {
		// A column the steps renamed or removed is not listed under its old name.
		if !hasColumn(output.Columns, key.column) {
			continue
		}
		rows, err := s.duckDB.CountAffectedRows(ctx, output.SnapshotPath, output.Columns, string(key.kind), key.column)
		if err != nil {
			return nil, err
		}
		observation := runObservation{Type: string(key.kind), Column: key.column, Rows: rows}
		switch {
		case rows > 0:
			result.Still = append(result.Still, observation)
		// The name alone is not enough: a swap or a reused name puts another
		// column's clean values under it while the problem lives on.
		case inInput[key] && (key.column == "" || same[key.column]):
			result.Fixed = append(result.Fixed, observation)
		}
	}
	if previous == nil {
		return result, nil
	}
	return result, s.compareObservations(ctx, run, previous, result)
}

// observeRepeatedIDs keeps identifier observations first and follows file
// column order. A threshold change alone cannot count as a fix.
func (s *Server) observeRepeatedIDs(ctx context.Context, input, output *domain.Dataset, same map[string]bool, profileCount int, result *runObservations) error {
	for _, column := range output.Columns {
		if !profiler.IsIdentifierName(column.Name) {
			continue
		}
		counts, err := s.duckDB.CountRepeatedIDs(ctx, output.SnapshotPath, output.Columns, column.Name)
		if err != nil {
			return err
		}
		observation := runObservation{Type: duckdb.AffectedKindRepeatedID, Column: column.Name, Rows: counts.ObservationRows()}
		switch {
		case observation.Rows > 0:
			result.Still = append(result.Still, observation)
		case counts.Repeated == 0 && same[column.Name]:
			rows, err := s.duckDB.CountAffectedRows(ctx, input.SnapshotPath, input.Columns, observation.Type, column.Name)
			if err != nil {
				return err
			}
			if rows > 0 {
				result.Fixed = append(result.Fixed, observation)
			}
		}
		if count := profileCount + len(result.Still) + len(result.Fixed); count > runObservationsMax {
			return fmt.Errorf("%w: %d observations exceed the limit of %d", errResultTooLarge, count, runObservationsMax)
		}
	}
	return nil
}

// sameColumns reads the run's own recipe. A run without a readable one gets no
// column-level "fixed" claim.
func sameColumns(run *domain.Run, input *domain.Dataset) map[string]bool {
	if run.Provenance == nil {
		return nil
	}
	wf, err := recipe.Unmarshal(run.Provenance.Recipe)
	if err != nil {
		log.Printf("run %s: read recipe to attribute fixes: %v", run.ID, err)
		return nil
	}
	return workflow.SameColumns(wf, input.Columns)
}

// observationKeys lists the observations of the output, then of the input and of
// the previous output: one that has since dropped below the profile's reporting
// threshold is still wrong while any output row has it. inInput marks those of
// the run's input, which the steps can be said to have fixed.
func observationKeys(output, input *domain.Profile, previous *previousOutput) (keys []observationKey, inInput map[observationKey]bool, err error) {
	inInput = map[observationKey]bool{}
	seen := map[observationKey]bool{}
	add := func(profile *domain.Profile) {
		for _, issue := range profile.Issues {
			key := observationKey{issue.Column, issue.Type}
			if !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
		}
	}
	add(output)
	add(input)
	for _, issue := range input.Issues {
		inInput[observationKey{issue.Column, issue.Type}] = true
	}
	if previous != nil {
		add(previous.profile)
	}
	if len(keys) > runObservationsMax {
		return nil, nil, fmt.Errorf("%w: %d observations exceed the limit of %d", errResultTooLarge, len(keys), runObservationsMax)
	}
	return keys, inInput, nil
}

type previousOutput struct {
	dataset *domain.Dataset
	profile *domain.Profile
}

// previousRun loads the output of the previous successful run. It returns nil
// when there is none, and also, after logging why, when it cannot be read: the
// list is then unlabelled and says so, rather than hiding what is wrong now.
func (s *Server) previousRun(ctx context.Context, run *domain.Run) (*previousOutput, error) {
	if run.PreviousRunID == "" {
		return nil, nil
	}
	previous, err := s.loadPreviousOutput(ctx, run.PreviousRunID)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		log.Printf("run %s: compare observations with run %s: %v", run.ID, run.PreviousRunID, err)
		return nil, nil
	}
	return previous, nil
}

func (s *Server) loadPreviousOutput(ctx context.Context, runID string) (*previousOutput, error) {
	run, err := s.store.GetRunContext(ctx, runID)
	if err != nil {
		return nil, err
	}
	// A comparison's findings share no columns with data.
	if run.OutputDatasetID == "" || run.OutputLabel() == "findings written" {
		return nil, fmt.Errorf("run %q has no data output to compare with", runID)
	}
	dataset, profile, err := s.observed(ctx, run.OutputDatasetID)
	if err != nil {
		return nil, err
	}
	return &previousOutput{dataset, profile}, nil
}

// compareObservations labels what is still wrong against the previous output.
func (s *Server) compareObservations(ctx context.Context, run *domain.Run, previous *previousOutput, result *runObservations) error {
	labels := make([]string, len(result.Still))
	for i := range result.Still {
		before, err := s.previousRows(ctx, previous, &result.Still[i])
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			log.Printf("run %s: compare observations with run %s: %v", run.ID, run.PreviousRunID, err)
			result.ComparisonFailed = true
			return nil
		}
		switch {
		case before == 0:
			labels[i] = observationNew
		case result.Still[i].Rows > before:
			labels[i] = observationMore
		case result.Still[i].Rows < before:
			labels[i] = observationFewer
		default:
			labels[i] = observationSame
		}
	}
	for i, label := range labels {
		result.Still[i].Change = label
	}
	return nil
}

func (s *Server) previousRows(ctx context.Context, previous *previousOutput, observation *runObservation) (int64, error) {
	if !hasColumn(previous.dataset.Columns, observation.Column) {
		return 0, nil
	}
	// "Outside the usual format or type" only means something where the profile
	// found the mix; a uniformly different earlier file had no such rows.
	if observation.Type == string(domain.IssueTypeMixedTypes) || observation.Type == string(domain.IssueTypeMixedDateFormats) {
		if !slices.ContainsFunc(previous.profile.Issues, func(issue domain.Issue) bool {
			return issue.Column == observation.Column && string(issue.Type) == observation.Type
		}) {
			return 0, nil
		}
	}
	return s.duckDB.CountAffectedRows(ctx, previous.dataset.SnapshotPath, previous.dataset.Columns, observation.Type, observation.Column)
}

// observed loads a run's dataset and its profile, computing the profile once.
func (s *Server) observed(ctx context.Context, datasetID string) (*domain.Dataset, *domain.Profile, error) {
	dataset, err := s.dataset(datasetID)
	if err != nil {
		return nil, nil, err
	}
	profile, err := s.store.GetProfile(datasetID)
	// A profile saved by an earlier version lacks today's observations.
	if errors.Is(err, store.ErrNotFound) || (err == nil && profile.Version < domain.ProfileVersion) {
		if profile, err = s.profileDataset(ctx, datasetID); err == nil {
			err = s.store.SaveProfile(profile)
		}
	}
	if err != nil {
		return nil, nil, err
	}
	return dataset, profile, nil
}

// hasColumn also accepts the empty name, which stands for whole rows.
func hasColumn(columns []domain.Column, name string) bool {
	return name == "" || slices.ContainsFunc(columns, func(c domain.Column) bool { return c.Name == name })
}
