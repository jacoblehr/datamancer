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
	IssueTypeHighNullRate      IssueType = "high_null_rate"
	IssueTypeDuplicateRows     IssueType = "duplicate_rows"
	IssueTypeLeadingTrailing   IssueType = "leading_trailing_whitespace"
	IssueTypeMixedTypes        IssueType = "mixed_types"
	IssueTypeSuspiciousOutlier IssueType = "suspicious_outlier"
)

// SuggestedFix is a pre-built TransformSpec that resolves the issue.
type SuggestedFix struct {
	Label      string                 `json:"label"`
	ColumnName string                 `json:"columnName"`
	Op         TransformOp            `json:"op"`
	Params     map[string]interface{} `json:"params,omitempty"`
}

// Profile is the full auto-profiling result for a Dataset.
type Profile struct {
	DatasetID      string          `json:"datasetId"`
	ColumnProfiles []ColumnProfile `json:"columnProfiles"`
	Issues         []Issue         `json:"issues"`
	DuplicateRows  int64           `json:"duplicateRows"`
	CandidateKeys  []string        `json:"candidateKeys,omitempty"`
}

// ColumnProfile holds per-column statistics from auto-profiling.
type ColumnProfile struct {
	Name         string            `json:"name"`
	InferredType ColumnType        `json:"inferredType"`
	NullRate     float64           `json:"nullRate"`
	UniqueRate   float64           `json:"uniqueRate"`
	Patterns     []DetectedPattern `json:"patterns,omitempty"`
	Distribution []DistributionBin `json:"distribution,omitempty"`
	Min          interface{}       `json:"min,omitempty"`
	Max          interface{}       `json:"max,omitempty"`
	Mean         *float64          `json:"mean,omitempty"`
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
