// Package recipe handles YAML serialization of Workflows: the human-readable,
// version-controllable form of a workflow (its input contract and steps),
// used by the desktop app's import/export and by the headless runner.
//
// Example (workflow.v1):
//
//	version: workflow.v1
//	name: Clean customers
//	inputs:
//	  - id: main
//	    name: customers
//	    columns:
//	      - name: email
//	        type: string
//	        required: true
//	        aliases: [mail, e_mail]
//	      - name: amount
//	        type: float
//	steps:
//	  - id: trim
//	    type: transform
//	    column: email
//	    op: trim
//	  - id: active
//	    type: transform
//	    op: filter_rows
//	    params:
//	      expression: status == "active"
package recipe

import (
	"fmt"

	"datamancer/src/backend/domain"

	"gopkg.in/yaml.v3"
)

const schemaVersion = "workflow.v1"

// Recipe is the YAML-serializable form of a Workflow.
type Recipe struct {
	Version string      `yaml:"version"`
	Name    string      `yaml:"name"`
	Inputs  []InputSpec `yaml:"inputs,omitempty"`
	Steps   []StepSpec  `yaml:"steps,omitempty"`
}

// InputSpec is a workflow input contract. Without columns, the first run
// captures them from its input.
type InputSpec struct {
	ID       string       `yaml:"id"`
	Name     string       `yaml:"name,omitempty"`
	Required bool         `yaml:"required,omitempty"`
	Columns  []ColumnSpec `yaml:"columns,omitempty"`
}

// ColumnSpec is one expected input column.
type ColumnSpec struct {
	Name     string   `yaml:"name"`
	Type     string   `yaml:"type,omitempty"`
	Required bool     `yaml:"required,omitempty"`
	Aliases  []string `yaml:"aliases,omitempty"`
	Drift    string   `yaml:"drift,omitempty"`
	// MaxEmptied fails the run when steps empty more values than this in the column.
	MaxEmptied *int64 `yaml:"max_emptied,omitempty"`
}

// StepSpec represents a single step in the recipe YAML.
// Fields are deliberately generic; type-specific fields use the Config map.
type StepSpec struct {
	ID      string                 `yaml:"id"`
	Type    string                 `yaml:"type,omitempty"` // only "transform"; omitted when written
	Name    string                 `yaml:"name,omitempty"`
	Enabled *bool                  `yaml:"enabled,omitempty"` // nil = true
	Config  map[string]interface{} `yaml:",inline"`
}

// Marshal encodes a workflow as a YAML recipe string, refusing invalid
// correction steps.
func Marshal(wf *domain.Workflow) (string, error) {
	if err := domain.ValidateCorrections(wf); err != nil {
		return "", err
	}
	return Encode(wf)
}

// Encode writes a workflow as a recipe without validating it, for saving a
// workflow that is still being edited.
func Encode(wf *domain.Workflow) (string, error) {
	r := Recipe{
		Version: schemaVersion,
		Name:    wf.Name,
	}

	for _, ic := range wf.InputContracts {
		input := InputSpec{ID: ic.ID, Name: ic.Name, Required: ic.Required}
		for _, c := range ic.Schema {
			input.Columns = append(input.Columns, ColumnSpec{Name: c.Name, Type: string(c.Type), Required: c.Required, Aliases: c.Aliases, Drift: string(c.Drift), MaxEmptied: c.MaxEmptied})
		}
		r.Inputs = append(r.Inputs, input)
	}

	for _, step := range wf.OrderedSteps() {
		spec := StepSpec{ID: step.ID, Name: step.Name}
		if step.Type != domain.StepTypeTransform {
			spec.Type = string(step.Type)
		}
		if !step.Enabled {
			f := false
			spec.Enabled = &f
		}
		if step.Config != nil {
			spec.Config = tidyConfig(step.Config)
		}
		r.Steps = append(r.Steps, spec)
	}

	buf, err := yaml.Marshal(&r)
	if err != nil {
		return "", fmt.Errorf("recipe: marshal: %w", err)
	}
	return string(buf), nil
}

// Unmarshal decodes a YAML recipe string into a Workflow, refusing invalid
// correction steps. The workflow's ID, Version, CreatedAt, and UpdatedAt are
// left as zero values — callers should populate them from the metadata store.
func Unmarshal(yamlStr string) (*domain.Workflow, error) {
	wf, err := Decode(yamlStr)
	if err != nil {
		return nil, err
	}
	if err := domain.ValidateCorrections(wf); err != nil {
		return nil, err
	}
	return wf, nil
}

// Decode reads a recipe without validating its steps, for loading a workflow
// that is still being edited.
func Decode(yamlStr string) (*domain.Workflow, error) {
	var r Recipe
	if err := yaml.Unmarshal([]byte(yamlStr), &r); err != nil {
		return nil, fmt.Errorf("recipe: unmarshal: %w", err)
	}
	if r.Version != schemaVersion {
		return nil, fmt.Errorf("recipe: unsupported version %q (expected %q)", r.Version, schemaVersion)
	}

	wf := &domain.Workflow{Name: r.Name}

	for _, inp := range r.Inputs {
		name := inp.Name
		if name == "" {
			name = inp.ID
		}
		contract := domain.InputContract{ID: inp.ID, Name: name, Required: inp.Required}
		for _, c := range inp.Columns {
			contract.Schema = append(contract.Schema, domain.ColumnContract{
				Name: c.Name, Type: domain.ColumnType(c.Type), Required: c.Required, Aliases: c.Aliases, Drift: domain.DriftPolicy(c.Drift), MaxEmptied: c.MaxEmptied})
		}
		wf.InputContracts = append(wf.InputContracts, contract)
	}

	for i, s := range r.Steps {
		enabled := true
		if s.Enabled != nil {
			enabled = *s.Enabled
		}
		stepType := domain.StepType(s.Type)
		if stepType == "" {
			stepType = domain.StepTypeTransform
		}
		wf.Steps = append(wf.Steps, domain.WorkflowStep{
			ID:       s.ID,
			Type:     stepType,
			Name:     s.Name,
			Enabled:  enabled,
			Config:   domain.StepConfig(tidyConfig(s.Config)),
			Position: i,
		})
	}

	return wf, nil
}

// tidyConfig copies a step's config without a column already listed in
// columns, which says nothing extra.
func tidyConfig(config map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(config))
	for k, v := range config {
		out[k] = v
	}
	if out["op"] == "apply_corrections" {
		out["op"] = string(domain.OpReplaceFromInput)
	}
	if columns, ok := out["columns"].([]interface{}); ok && len(columns) > 0 {
		delete(out, "column")
	} else if columns, ok := out["columns"].([]string); ok && len(columns) > 0 {
		delete(out, "column")
	}
	return out
}
