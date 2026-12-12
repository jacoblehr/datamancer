package server

import (
	"context"
	"fmt"
	"path/filepath"

	"refinery/src/backend/domain"
)

// InspectColumn is the profile of one column. Fields that reveal individual
// values (top values, min and max, sample values) are filled only when the
// caller asks for samples.
type InspectColumn struct {
	Name        string                    `json:"name"`
	Type        domain.ColumnType         `json:"type"`
	NullRate    float64                   `json:"nullRate"`
	UniqueRate  float64                   `json:"uniqueRate"`
	Patterns    []domain.DetectedPattern  `json:"patterns,omitempty"`
	Mean        *float64                  `json:"mean,omitempty"`
	Median      *float64                  `json:"median,omitempty"`
	StdDev      *float64                  `json:"stdDev,omitempty"`
	Min         any                       `json:"min,omitempty"`
	Max         any                       `json:"max,omitempty"`
	TopValues   []domain.TopValue         `json:"topValues,omitempty"`
	LengthStats *domain.StringLengthStats `json:"stringLengthStats,omitempty"`
}

// InspectIssue is a detected data-quality problem with its suggested step.
type InspectIssue struct {
	Column       string               `json:"column,omitempty"`
	Type         domain.IssueType     `json:"type"`
	Severity     domain.IssueSeverity `json:"severity"`
	Message      string               `json:"message"`
	AffectedRows int64                `json:"affectedRows"`
	SampleValues []string             `json:"sampleValues,omitempty"`
	SuggestedFix *domain.SuggestedFix `json:"suggestedFix,omitempty"`
}

// InspectResult describes a file's shape and quality without exposing rows.
type InspectResult struct {
	File          string          `json:"file"`
	Rows          int64           `json:"rows"`
	DuplicateRows int64           `json:"duplicateRows"`
	CandidateKeys []string        `json:"candidateKeys,omitempty"`
	Columns       []InspectColumn `json:"columns"`
	Issues        []InspectIssue  `json:"issues"`
	// SamplesIncluded reports whether value-revealing fields were kept.
	SamplesIncluded bool `json:"samplesIncluded"`
}

// InspectFile imports path into the server's data directory and profiles every
// row. Unless includeSamples is set, the result contains no cell values.
func (s *Server) InspectFile(ctx context.Context, path string, includeSamples bool) (*InspectResult, error) {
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
	result := &InspectResult{
		File: abs, Rows: profile.TotalRows, DuplicateRows: profile.DuplicateRows, CandidateKeys: profile.CandidateKeys,
		Columns: []InspectColumn{}, Issues: []InspectIssue{}, SamplesIncluded: includeSamples,
	}
	for _, cp := range profile.ColumnProfiles {
		column := InspectColumn{
			Name: cp.Name, Type: cp.InferredType, NullRate: cp.NullRate, UniqueRate: cp.UniqueRate,
			Patterns: cp.Patterns, Mean: cp.Mean, Median: cp.Median, StdDev: cp.StdDev, LengthStats: cp.StringLengthStats,
		}
		if includeSamples {
			column.Min, column.Max, column.TopValues = cp.Min, cp.Max, cp.TopValues
		}
		result.Columns = append(result.Columns, column)
	}
	for _, issue := range profile.Issues {
		item := InspectIssue{
			Column: issue.Column, Type: issue.Type, Severity: issue.Severity, Message: issue.Message,
			AffectedRows: issue.AffectedRows, SuggestedFix: issue.SuggestedFix,
		}
		if includeSamples {
			item.SampleValues = issue.SampleValues
		}
		result.Issues = append(result.Issues, item)
	}
	return result, nil
}
