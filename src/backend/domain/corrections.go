package domain

import (
	"fmt"
	"regexp"
	"strings"
)

var correctionInputName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// CorrectionSpec is the portable, one-field correction configuration.
type CorrectionSpec struct {
	Input, Key, Target, Value string
}

func ParseCorrectionSpec(spec TransformSpec) (CorrectionSpec, error) {
	input, _ := spec.Params["input"].(string)
	key, _ := spec.Params["key"].(string)
	value, _ := spec.Params["value"].(string)
	if len(spec.Params) != 3 || !correctionInputName.MatchString(input) {
		return CorrectionSpec{}, fmt.Errorf("replace_from_input: set only params.input (a declared name), params.key and params.value")
	}
	if strings.TrimSpace(key) == "" || strings.TrimSpace(value) == "" || strings.TrimSpace(spec.Column) == "" || len(spec.Columns) != 0 || spec.OutputColumn != "" {
		return CorrectionSpec{}, fmt.Errorf("replace_from_input: choose one shared key, one target column and one replacement column")
	}
	if strings.EqualFold(key, spec.Column) {
		return CorrectionSpec{}, fmt.Errorf("replace_from_input: the target column cannot be the key")
	}
	return CorrectionSpec{Input: input, Key: key, Target: spec.Column, Value: value}, nil
}

// CorrectionInputNames lists the symbolic inputs declared for corrections.
func CorrectionInputNames(wf *Workflow) map[string]bool {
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

// ValidateCorrections checks all saved corrections steps, including disabled
// steps, so a portable recipe cannot contain fixed snapshot IDs or paths.
func ValidateCorrections(wf *Workflow) error {
	for _, step := range wf.Steps {
		if step.Config["op"] != string(OpReplaceFromInput) {
			continue
		}
		if err := validateCorrectionStep(step, wf.InputContracts); err != nil {
			return fmt.Errorf("step %q: %w", step.Name, err)
		}
	}
	return nil
}

func validateCorrectionStep(step WorkflowStep, contracts []InputContract) error {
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
	cfg, err := ParseCorrectionSpec(TransformSpec{Column: column, Params: params})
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
