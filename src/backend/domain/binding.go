package domain

// InputBinding maps an actual input file's schema to a Workflow's InputContract.
type InputBinding struct {
	DatasetID      string          `json:"datasetId"`
	Problems       []string        `json:"problems,omitempty"`
	ContractID     string          `json:"contractId"`
	ColumnMappings []ColumnMapping `json:"columnMappings"`
	Confidence     float64         `json:"confidence"` // 0–1
	Status         BindingStatus   `json:"status"`
	// DriftWarnings lists detected schema drift vs the last successful binding.
	DriftWarnings []DriftWarning `json:"driftWarnings,omitempty"`
	// NewColumns are the input's columns the workflow did not expect.
	NewColumns []string `json:"newColumns,omitempty"`
}

// BindingStatus describes how much human review is required.
type BindingStatus string

const (
	BindingStatusReady       BindingStatus = "ready"
	BindingStatusNeedsReview BindingStatus = "needs_review"
	BindingStatusBlocked     BindingStatus = "blocked"
)

// ColumnMapping maps one expected column (from the contract) to an actual column.
type ColumnMapping struct {
	ExpectedName string  `json:"expectedName"`
	ActualName   string  `json:"actualName"`
	Confidence   float64 `json:"confidence"`
	Reason       string  `json:"reason"` // e.g. "exact_match", "alias_match", "semantic_match"
	TypeMismatch bool    `json:"typeMismatch"`
	// Missing is true when the expected column has no match in the input.
	Missing bool `json:"missing"`
	// Unused marks a missing column no enabled step reads: the run goes on
	// without it.
	Unused bool `json:"unused,omitempty"`
	// UsedBy names the steps that need a missing column.
	UsedBy []string `json:"usedBy,omitempty"`
}

// DriftWarning highlights a statistical change in a column between runs.
type DriftWarning struct {
	InputID string    `json:"inputId,omitempty"` // named reference; empty for the primary input
	Column  string    `json:"column"`
	Kind    DriftKind `json:"kind"`
	Before  any       `json:"before"`
	After   any       `json:"after"`
	Message string    `json:"message"`
}

// DriftKind categorizes the type of schema or statistical drift.
type DriftKind string

const (
	DriftKindNullRateChange     DriftKind = "null_rate_change"
	DriftKindNewEnumValues      DriftKind = "new_enum_values"
	DriftKindTypeChange         DriftKind = "type_change"
	DriftKindDistributionChange DriftKind = "distribution_change"
	DriftKindRowCountChange     DriftKind = "row_count_change"
	DriftKindColumnAdded        DriftKind = "column_added"
	DriftKindColumnRemoved      DriftKind = "column_removed"
)

// LeftOut names the columns this run went on without: missing from the input
// and read by no enabled step.
func (b *InputBinding) LeftOut() []string {
	if b == nil {
		return nil
	}
	var names []string
	for _, mapping := range b.ColumnMappings {
		if mapping.Unused && mapping.Missing {
			names = append(names, mapping.ExpectedName)
		}
	}
	return names
}
