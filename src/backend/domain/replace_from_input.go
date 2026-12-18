package domain

import (
	"fmt"
	"regexp"
	"strings"
)

var replacementInputName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// ReplacementSpec is the portable, one-field replace_from_input configuration.
type ReplacementSpec struct {
	Input, Key, Target, Value string
}

func ParseReplacementSpec(spec TransformSpec) (ReplacementSpec, error) {
	input, _ := spec.Params["input"].(string)
	key, _ := spec.Params["key"].(string)
	value, _ := spec.Params["value"].(string)
	if len(spec.Params) != 3 || !replacementInputName.MatchString(input) {
		return ReplacementSpec{}, fmt.Errorf("replace_from_input: set only params.input (a declared name), params.key and params.value")
	}
	if strings.TrimSpace(key) == "" || strings.TrimSpace(value) == "" || strings.TrimSpace(spec.Column) == "" || len(spec.Columns) != 0 || spec.OutputColumn != "" {
		return ReplacementSpec{}, fmt.Errorf("replace_from_input: choose one shared key, one target column and one replacement column")
	}
	if strings.EqualFold(key, spec.Column) {
		return ReplacementSpec{}, fmt.Errorf("replace_from_input: the target column cannot be the key")
	}
	return ReplacementSpec{Input: input, Key: key, Target: spec.Column, Value: value}, nil
}

// ReplacementInputNames lists the symbolic inputs read by replace_from_input steps.
func ReplacementInputNames(wf *Workflow) map[string]bool {
	names := map[string]bool{}
	for _, step := range wf.Steps {
		if step.Config["op"] == string(OpReplaceFromInput) {
			params, _ := step.Config["params"].(map[string]any)
			if name, ok := params["input"].(string); ok && name != "" {
				names[name] = true
			}
		}
	}
	return names
}

// ValidateReplacements checks all saved replacement steps, including disabled
// steps, so a portable recipe cannot contain fixed snapshot IDs or paths.
func ValidateReplacements(wf *Workflow) error {
	for _, step := range wf.Steps {
		if step.Config["op"] != string(OpReplaceFromInput) {
			continue
		}
		if err := validateReplacementStep(step, wf.InputContracts); err != nil {
			return fmt.Errorf("step %q: %w", step.Name, err)
		}
	}
	return nil
}

func validateReplacementStep(step WorkflowStep, contracts []InputContract) error {
	if step.Type != StepTypeTransform {
		return fmt.Errorf("replace_from_input: requires a transform step")
	}
	for k := range step.Config {
		switch k {
		case "op", "column", "params":
		default:
			return fmt.Errorf("replace_from_input: set only op, column and params")
		}
	}
	column, _ := step.Config["column"].(string)
	params, _ := step.Config["params"].(map[string]any)
	cfg, err := ParseReplacementSpec(TransformSpec{Column: column, Params: params})
	if err != nil {
		return err
	}
	matches := 0
	for _, c := range contracts {
		if c.ID == cfg.Input {
			matches++
		}
	}
	if matches != 1 {
		return fmt.Errorf("replace_from_input: reference input %q must be declared exactly once", cfg.Input)
	}
	return nil
}
