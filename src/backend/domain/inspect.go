package domain

// InspectColumn is the profile of one column. Fields that reveal individual
// values (top values, min and max, sample values) are filled only when the
// caller asks for samples.
type InspectColumn struct {
	Name string     `json:"name"`
	Type ColumnType `json:"type"`
	// StoredType is the column's type in the imported snapshot (what steps
	// and exports see); Type is the profile's reading of the values' text.
	StoredType  string             `json:"storedType,omitempty"`
	NullRate    float64            `json:"nullRate"`
	BlankCount  int64              `json:"blankCount"`
	UniqueRate  float64            `json:"uniqueRate"`
	Patterns    []DetectedPattern  `json:"patterns,omitempty"`
	Mean        *float64           `json:"mean,omitempty"`
	Median      *float64           `json:"median,omitempty"`
	StdDev      *float64           `json:"stdDev,omitempty"`
	Min         any                `json:"min,omitempty"`
	Max         any                `json:"max,omitempty"`
	TopValues   []TopValue         `json:"topValues,omitempty"`
	LengthStats *StringLengthStats `json:"stringLengthStats,omitempty"`
}

// InspectIssue is a detected data-quality problem with its suggested step.
type InspectIssue struct {
	Column       string        `json:"column,omitempty"`
	Type         IssueType     `json:"type"`
	Severity     IssueSeverity `json:"severity"`
	Message      string        `json:"message"`
	AffectedRows int64         `json:"affectedRows"`
	SampleValues []string      `json:"sampleValues,omitempty"`
	SuggestedFix *SuggestedFix `json:"suggestedFix,omitempty"`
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
