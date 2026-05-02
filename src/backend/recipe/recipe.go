// Package recipe handles YAML serialization and deserialization of Workflows.
// The recipe format is the human-readable, version-controlled representation
// of a workflow — suitable for git, manual editing, and sharing.
//
// Example recipe (per technical spec §27):
//
//	version: workflow.v1
//	name: Clean Customers
//	inputs:
//	  - id: customers
//	    kind: table
//	    required: true
//	steps:
//	  - id: import_customers
//	    type: import
//	    source: input.customers
//	  - id: normalize_email
//	    type: transform.column
//	    column: email
//	    operation: lower_trim
//	    output_mode: replace
//	  - id: domain
//	    type: transform.derived_column
//	    output_column: domain
//	    expression: extract_domain(email)
//	  - id: export_clean
//	    type: export
//	    format: xlsx
package recipe

import (
	"fmt"

	"refinery/src/backend/domain"

	"gopkg.in/yaml.v3"
)

const schemaVersion = "workflow.v1"

// Recipe is the YAML-serializable form of a Workflow.
type Recipe struct {
	Version string       `yaml:"version"`
	Name    string       `yaml:"name"`
	Inputs  []InputSpec  `yaml:"inputs,omitempty"`
	Steps   []StepSpec   `yaml:"steps,omitempty"`
	Outputs []OutputSpec `yaml:"outputs,omitempty"`
}

// InputSpec describes a workflow input in the recipe.
type InputSpec struct {
	ID       string `yaml:"id"`
	Kind     string `yaml:"kind,omitempty"` // table, file, etc.
	Required bool   `yaml:"required,omitempty"`
}

// OutputSpec describes a workflow output in the recipe.
type OutputSpec struct {
	ID     string `yaml:"id"`
	Format string `yaml:"format,omitempty"`
}

// StepSpec represents a single step in the recipe YAML.
// Fields are deliberately generic; type-specific fields use the Config map.
type StepSpec struct {
	ID      string                 `yaml:"id"`
	Type    string                 `yaml:"type"`
	Name    string                 `yaml:"name,omitempty"`
	Enabled *bool                  `yaml:"enabled,omitempty"` // nil = true
	Config  map[string]interface{} `yaml:",inline"`
}

// Marshal encodes a workflow as a YAML recipe string.
func Marshal(wf *domain.Workflow) (string, error) {
	r := Recipe{
		Version: schemaVersion,
		Name:    wf.Name,
	}

	for _, ic := range wf.InputContracts {
		r.Inputs = append(r.Inputs, InputSpec{
			ID:       ic.ID,
			Kind:     "table",
			Required: ic.Required,
		})
	}

	for _, step := range wf.Steps {
		spec := StepSpec{
			ID:   step.ID,
			Type: string(step.Type),
			Name: step.Name,
		}
		if !step.Enabled {
			f := false
			spec.Enabled = &f
		}
		if step.Config != nil {
			spec.Config = make(map[string]interface{})
			for k, v := range step.Config {
				spec.Config[k] = v
			}
		}
		r.Steps = append(r.Steps, spec)
	}

	for _, oc := range wf.OutputContracts {
		r.Outputs = append(r.Outputs, OutputSpec{ID: oc.ID})
	}

	buf, err := yaml.Marshal(&r)
	if err != nil {
		return "", fmt.Errorf("recipe: marshal: %w", err)
	}
	return string(buf), nil
}

// Unmarshal decodes a YAML recipe string into a Workflow.
// The workflow's ID, Version, CreatedAt, and UpdatedAt are left as zero values —
// callers should populate them from the metadata store.
func Unmarshal(yamlStr string) (*domain.Workflow, error) {
	var r Recipe
	if err := yaml.Unmarshal([]byte(yamlStr), &r); err != nil {
		return nil, fmt.Errorf("recipe: unmarshal: %w", err)
	}
	if r.Version != schemaVersion {
		return nil, fmt.Errorf("recipe: unsupported version %q (expected %q)", r.Version, schemaVersion)
	}

	wf := &domain.Workflow{Name: r.Name}

	for _, inp := range r.Inputs {
		wf.InputContracts = append(wf.InputContracts, domain.InputContract{
			ID:       inp.ID,
			Name:     inp.ID,
			Required: inp.Required,
		})
	}

	for i, s := range r.Steps {
		enabled := true
		if s.Enabled != nil {
			enabled = *s.Enabled
		}
		cfg := domain.StepConfig{}
		for k, v := range s.Config {
			cfg[k] = v
		}
		wf.Steps = append(wf.Steps, domain.WorkflowStep{
			ID:       s.ID,
			Type:     domain.StepType(s.Type),
			Name:     s.Name,
			Enabled:  enabled,
			Config:   cfg,
			Position: i,
		})
	}

	for _, out := range r.Outputs {
		wf.OutputContracts = append(wf.OutputContracts, domain.OutputContract{
			ID:   out.ID,
			Name: out.ID,
		})
	}

	return wf, nil
}
