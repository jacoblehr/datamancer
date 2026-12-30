package domain

// Issue is an auto-detected data quality problem in a Dataset.
type Issue struct {
	ID           string        `json:"id"`
	DatasetID    string        `json:"datasetId"`
	Column       string        `json:"column,omitempty"` // empty = dataset-level issue
	Type         IssueType     `json:"type"`
	Severity     IssueSeverity `json:"severity"`
	Message      string        `json:"message"`
	AffectedRows int64         `json:"affectedRows"`
	SampleValues []string      `json:"sampleValues,omitempty"`
	SuggestedFix *SuggestedFix `json:"suggestedFix,omitempty"`
}

// IssueSeverity rates the urgency of an Issue.
type IssueSeverity string

const (
	IssueSeverityInfo    IssueSeverity = "info"
	IssueSeverityWarning IssueSeverity = "warning"
	IssueSeverityError   IssueSeverity = "error"
)

// IssueType enumerates known categories of data quality problems.
type IssueType string

const (
	IssueTypeInvalidEmail      IssueType = "invalid_email"
	IssueTypeMixedDateFormats  IssueType = "mixed_date_formats"
	IssueTypeInconsistentEnum  IssueType = "inconsistent_enum"
	IssueTypeBlankValues       IssueType = "blank_values"
	IssueTypeDuplicateRows     IssueType = "duplicate_rows"
	IssueTypeLeadingTrailing   IssueType = "leading_trailing_whitespace"
	IssueTypeMixedTypes        IssueType = "mixed_types"
	IssueTypeSuspiciousOutlier IssueType = "suspicious_outlier"
)

// SuggestedFix is a pre-built TransformSpec that resolves the issue.
type SuggestedFix struct {
	Label      string         `json:"label"`
	ColumnName string         `json:"columnName"`
	Op         TransformOp    `json:"op"`
	Params     map[string]any `json:"params,omitempty"`
}

// Profile describes every row of a dataset.
// ProfileVersion changes when a profile gains or redefines fields, so a saved
// profile from an earlier version is recomputed instead of read as zeroes.
// 1 added blank counts and the blank_values issue.
const ProfileVersion = 1

type Profile struct {
	Version        int             `json:"version"`
	DatasetID      string          `json:"datasetId"`
	TotalRows      int64           `json:"totalRows"`
	ColumnProfiles []ColumnProfile `json:"columnProfiles"`
	Issues         []Issue         `json:"issues"`
	DuplicateRows  int64           `json:"duplicateRows"`
	CandidateKeys  []string        `json:"candidateKeys,omitempty"`
}

// TopValue is a top-frequency value in a column with its count and percentage.
type TopValue struct {
	Value string  `json:"value"`
	Count int64   `json:"count"`
	Pct   float64 `json:"pct"`
}

// StringLengthStats summarises string length distribution in a column.
type StringLengthStats struct {
	Min int     `json:"min"`
	Max int     `json:"max"`
	Avg float64 `json:"avg"`
	P50 int     `json:"p50"`
}

// ColumnProfile holds per-column statistics from auto-profiling.
type ColumnProfile struct {
	Name         string     `json:"name"`
	InferredType ColumnType `json:"inferredType"`
	NullRate     float64    `json:"nullRate"`
	NullCount    int64      `json:"nullCount"`
	// Blank is null, empty or whitespace-only (profiler.BlankPattern), so
	// BlankCount and BlankRate include the nulls.
	BlankCount        int64              `json:"blankCount"`
	BlankRate         float64            `json:"blankRate"`
	UniqueRate        float64            `json:"uniqueRate"`
	Patterns          []DetectedPattern  `json:"patterns,omitempty"`
	Distribution      []DistributionBin  `json:"distribution,omitempty"`
	Min               any                `json:"min,omitempty"`
	Max               any                `json:"max,omitempty"`
	Mean              *float64           `json:"mean,omitempty"`
	StdDev            *float64           `json:"stdDev,omitempty"`
	Median            *float64           `json:"median,omitempty"`
	Q1                *float64           `json:"q1,omitempty"`
	Q3                *float64           `json:"q3,omitempty"`
	P5                *float64           `json:"p5,omitempty"`
	P95               *float64           `json:"p95,omitempty"`
	TopValues         []TopValue         `json:"topValues,omitempty"`
	StringLengthStats *StringLengthStats `json:"stringLengthStats,omitempty"`
}

// DetectedPattern records a detected format (e.g. "email", "url", "iso_date").
type DetectedPattern struct {
	Pattern  string  `json:"pattern"`
	Coverage float64 `json:"coverage"` // fraction of non-null rows matching
}

// DistributionBin is one bucket in a value-frequency histogram.
type DistributionBin struct {
	Label string `json:"label"`
	Count int64  `json:"count"`
}
