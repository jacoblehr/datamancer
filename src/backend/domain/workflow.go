package domain

import (
	"cmp"
	"slices"
	"time"
)

// Workflow is an ordered, serializable list of steps that transforms one or more inputs.
type Workflow struct {
	ID             string          `json:"id"`
	ProjectID      string          `json:"projectId,omitempty"`
	Name           string          `json:"name"`
	Version        int             `json:"version"`
	InputContracts []InputContract `json:"inputContracts"`
	Steps          []WorkflowStep  `json:"steps"`
	// SelectedInputs remembers the datasets last chosen in the desktop app for
	// each input (primary under SelectedPrimaryInput, references by input ID).
	// It is UI state, not part of the recipe, and does not change Version.
	SelectedInputs map[string]string `json:"selectedInputs,omitempty"`
	// LastPublished is runtime state, not part of the recipe.
	LastPublished *Publication `json:"lastPublished,omitempty"`
	// RecipePath is the workflow's recipe file, <project root>/workflows/*.recipe.yaml.
	// The file holds the definition (name, inputs, steps); this record keeps
	// runtime state and a copy of what was last written. Empty for workflows
	// outside a project, such as a headless run's scratch workflow.
	RecipePath string `json:"recipePath,omitempty"`
	// RecipeError reports a recipe file that could not be read when workflows
	// are listed; the workflow then shows its last saved copy.
	RecipeError string `json:"recipeError,omitempty"`
	// RecipeSHA256 is the current recipe's fingerprint, set on responses so
	// the app can tell when a run's provenance no longer matches the recipe.
	RecipeSHA256 string    `json:"recipeSha256,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// OrderedSteps returns a shallow copy sorted by position, keeping saved array
// order for ties. It includes disabled steps, which can anchor preview cursors.
func (wf *Workflow) OrderedSteps() []WorkflowStep {
	steps := slices.Clone(wf.Steps)
	slices.SortStableFunc(steps, func(a, b WorkflowStep) int { return cmp.Compare(a.Position, b.Position) })
	return steps
}

// SelectedPrimaryInput is the SelectedInputs key for the primary input.
const SelectedPrimaryInput = "_primary"

// InputContract describes the expected schema of a workflow input.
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

// WorkflowStep is a saved operation at a position in the workflow.
type WorkflowStep struct {
	ID       string     `json:"id"`
	Type     StepType   `json:"type"`
	Name     string     `json:"name"`
	Enabled  bool       `json:"enabled"`
	Config   StepConfig `json:"config"`
	Position int        `json:"position"`
}

// StepType classifies a WorkflowStep. Transform is the only kind; the field
// stays so a step from a newer or hand-edited recipe is refused, not skipped.
type StepType string

const StepTypeTransform StepType = "transform"

// StepConfig is an open map of step-specific parameters.
type StepConfig map[string]any
