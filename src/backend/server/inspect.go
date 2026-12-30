package server

import (
	"context"
	"fmt"
	"path/filepath"

	"datamancer/src/backend/domain"
)

// InspectFile imports path into the server's data directory and profiles every
// row. Unless includeSamples is set, the result contains no cell values.
func (s *Server) InspectFile(ctx context.Context, path string, includeSamples bool) (*domain.InspectResult, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	ds, err := s.importDataset(ctx, domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: abs}, "")
	if err != nil {
		return nil, fmt.Errorf("import %s: %w", path, err)
	}
	profile, err := s.profileDataset(ctx, ds.ID)
	if err != nil {
		return nil, fmt.Errorf("profile %s: %w", path, err)
	}
	result := InspectProfile(abs, profile, includeSamples)
	stored := map[string]string{}
	for _, c := range ds.Columns {
		stored[c.Name] = c.DBType
	}
	for i := range result.Columns {
		result.Columns[i].StoredType = stored[result.Columns[i].Name]
	}
	return result, nil
}

// InspectProfile summarises a profile. Unless includeSamples is set, the
// result contains no cell values.
func InspectProfile(file string, profile *domain.Profile, includeSamples bool) *domain.InspectResult {
	result := &domain.InspectResult{
		File: file, Rows: profile.TotalRows, DuplicateRows: profile.DuplicateRows, CandidateKeys: profile.CandidateKeys,
		Columns: []domain.InspectColumn{}, Issues: []domain.InspectIssue{}, SamplesIncluded: includeSamples,
	}
	for _, cp := range profile.ColumnProfiles {
		column := domain.InspectColumn{
			Name: cp.Name, Type: cp.InferredType, NullRate: cp.NullRate, BlankCount: cp.BlankCount, UniqueRate: cp.UniqueRate,
			Patterns: cp.Patterns, Mean: cp.Mean, Median: cp.Median, StdDev: cp.StdDev, LengthStats: cp.StringLengthStats,
		}
		if includeSamples {
			column.Min, column.Max, column.TopValues = cp.Min, cp.Max, cp.TopValues
		}
		result.Columns = append(result.Columns, column)
	}
	for _, issue := range profile.Issues {
		item := domain.InspectIssue{
			Column: issue.Column, Type: issue.Type, Severity: issue.Severity, Message: issue.Message,
			AffectedRows: issue.AffectedRows, SuggestedFix: issue.SuggestedFix,
		}
		if includeSamples {
			item.SampleValues = issue.SampleValues
		}
		result.Issues = append(result.Issues, item)
	}
	return result
}
