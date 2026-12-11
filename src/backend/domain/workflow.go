package domain

import "time"

// Workflow is an ordered, serializable DAG of Steps that transforms one or more inputs.
type Workflow struct {
	ID              string           `json:"id"`
	ProjectID       string           `json:"projectId,omitempty"`
	Name            string           `json:"name"`
	Version         int              `json:"version"`
	InputContracts  []InputContract  `json:"inputContracts"`
	Steps           []WorkflowStep   `json:"steps"`
	OutputContracts []OutputContract `json:"outputContracts"`
	// SelectedInputs remembers the datasets last chosen in the desktop app for
	// each input (primary under SelectedPrimaryInput, references by input ID).
	// It is UI state, not part of the recipe, and does not change Version.
	SelectedInputs map[string]string `json:"selectedInputs,omitempty"`
	CreatedAt      time.Time         `json:"createdAt"`
	UpdatedAt      time.Time         `json:"updatedAt"`
}

// InputContract describes the expected schema of a workflow input.
// SelectedPrimaryInput is the SelectedInputs key for the primary input.
const SelectedPrimaryInput = "_primary"

type InputContract struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Required    bool              `json:"required"`
	Schema      []ColumnContract  `json:"schema"`
	Fingerprint SchemaFingerprint `json:"fingerprint"`
}

// ColumnContract describes a single expected column within an InputContract.
type ColumnContract struct {
	Name     string     `json:"name"`
	Aliases  []string   `json:"aliases,omitempty"`
	Type     ColumnType `json:"type"`
	Required bool       `json:"required"`
	// Drift is how run-to-run drift is checked for this column: "" (track
	// value sets and statistics), "stats" (statistics only, for free text)
	// or "ignore".
	Drift DriftPolicy `json:"drift,omitempty"`
	// MaxEmptied, when set, fails a run whose steps turn more than this many
	// values of the column empty (parse failures, invalid values blanked),
	// before anything is exported.
	MaxEmptied *int64 `json:"maxEmptied,omitempty"`
	// Role is a semantic label (e.g. "email", "date", "amount") used during matching.
	Role string `json:"role,omitempty"`
}

// DriftPolicy selects which drift checks apply to a contract column.
type DriftPolicy string

const (
	DriftTrack  DriftPolicy = ""
	DriftStats  DriftPolicy = "stats"
	DriftIgnore DriftPolicy = "ignore"
)

// SchemaFingerprint is a compact representation of an input schema used for fuzzy matching.
type SchemaFingerprint struct {
	Names    []string          `json:"names"`
	Tokens   []string          `json:"tokens"`
	Patterns map[string]string `json:"patterns"`
}

// OutputContract describes the expected shape of a workflow output.
type OutputContract struct {
	ID     string           `json:"id"`
	Name   string           `json:"name"`
	Schema []ColumnContract `json:"schema"`
}

// WorkflowStep is a single transformation node in the workflow DAG.
type WorkflowStep struct {
	ID       string     `json:"id"`
	Type     StepType   `json:"type"`
	Name     string     `json:"name"`
	Enabled  bool       `json:"enabled"`
	Config   StepConfig `json:"config"`
	Position int        `json:"position"`
}

// StepType classifies a WorkflowStep.
type StepType string

const (
	StepTypeImport    StepType = "import"
	StepTypeTransform StepType = "transform"
	StepTypeAnalysis  StepType = "analysis"
	StepTypeVisual    StepType = "visual"
	StepTypeScript    StepType = "script"
	StepTypeExport    StepType = "export"
)

// StepConfig is an open map of step-specific parameters.
type StepConfig map[string]interface{}
