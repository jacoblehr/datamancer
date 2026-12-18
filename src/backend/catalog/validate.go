package catalog

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"datamancer/src/backend/binding"
	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/recipe"
	"datamancer/src/backend/transform"
	"datamancer/src/backend/workflow"
)

// Issue is one problem found in a recipe. Step is 1-based; 0 means the issue
// is about the recipe as a whole.
type Issue struct {
	Step    int    `json:"step,omitempty"`
	StepID  string `json:"stepId,omitempty"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

func (i Issue) String() string {
	where := "recipe"
	if i.Step > 0 {
		where = fmt.Sprintf("step %d", i.Step)
		if i.StepID != "" {
			where += " (" + i.StepID + ")"
		}
	}
	if i.Field != "" {
		where += " " + i.Field
	}
	return where + ": " + i.Message
}

// Report is the result of Validate. Valid is true when Errors is empty.
// Warnings never fail validation.
type Report struct {
	Valid    bool    `json:"valid"`
	Name     string  `json:"name,omitempty"`
	Steps    int     `json:"steps"`
	Errors   []Issue `json:"errors"`
	Warnings []Issue `json:"warnings"`
}

var stepFields = []string{"id", "type", "name", "enabled", "column", "columns", "op", "params", "outputColumn"}

// Validate checks a workflow.v1 recipe without reading any data. It reports
// every problem it can find per step; it then runs the same parse and
// compile checks the runner applies, so a valid report means the runner will
// accept the recipe's structure. Column names are not checked against data;
// use preview for that.
func Validate(text string) Report {
	report := Report{Errors: []Issue{}, Warnings: []Issue{}}
	var r recipe.Recipe
	decoder := yaml.NewDecoder(bytes.NewReader([]byte(text)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&r); err != nil && !errors.Is(err, io.EOF) {
		report.Errors = append(report.Errors, Issue{Message: cleanYAMLError(err)})
		return report
	}
	report.Name = r.Name
	report.Steps = len(r.Steps)
	if r.Version != "workflow.v1" {
		report.Errors = append(report.Errors, Issue{Field: "version", Message: fmt.Sprintf("must be workflow.v1 (got %q)", r.Version)})
	}
	if strings.TrimSpace(r.Name) == "" {
		report.Errors = append(report.Errors, Issue{Field: "name", Message: "name is required"})
	}
	inputs := map[string]bool{}
	for _, in := range r.Inputs {
		if in.ID == "" {
			report.Errors = append(report.Errors, Issue{Field: "inputs", Message: "every input needs an id"})
		} else if inputs[in.ID] {
			report.Errors = append(report.Errors, Issue{Field: "inputs", Message: fmt.Sprintf("input %q is declared twice", in.ID)})
		}
		inputs[in.ID] = true
	}
	ids := map[string]int{}
	for i, step := range r.Steps {
		checkStep(&report, i+1, step, inputs)
		if step.ID != "" {
			if first, dup := ids[step.ID]; dup {
				report.Errors = append(report.Errors, Issue{Step: i + 1, StepID: step.ID, Field: "id", Message: fmt.Sprintf("duplicate id; also used by step %d", first)})
			}
			ids[step.ID] = i + 1
		}
	}
	if len(report.Errors) == 0 {
		// The runner's own checks, for anything the catalog does not know about.
		wf, err := recipe.Unmarshal(text)
		if err == nil {
			for _, contract := range wf.InputContracts {
				if len(contract.Schema) > 0 {
					if cerr := binding.ValidateContract(contract); cerr != nil {
						err = fmt.Errorf("input %q: %w", contract.ID, cerr)
						break
					}
				}
			}
		}
		if err == nil {
			_, err = workflow.Compile(wf)
		}
		if err != nil {
			report.Errors = append(report.Errors, Issue{Message: strings.TrimPrefix(err.Error(), "recipe: ")})
		}
	}
	report.Valid = len(report.Errors) == 0
	return report
}

func cleanYAMLError(err error) string {
	msg := strings.TrimPrefix(err.Error(), "yaml: ")
	return strings.ReplaceAll(msg, "recipe.", "")
}

func checkStep(report *Report, n int, step recipe.StepSpec, inputs map[string]bool) {
	fail := func(field, format string, args ...any) {
		report.Errors = append(report.Errors, Issue{Step: n, StepID: step.ID, Field: field, Message: fmt.Sprintf(format, args...)})
	}
	warn := func(field, format string, args ...any) {
		report.Warnings = append(report.Warnings, Issue{Step: n, StepID: step.ID, Field: field, Message: fmt.Sprintf(format, args...)})
	}
	if step.ID == "" {
		warn("id", "give every step a unique id so runs and errors can refer to it")
	}
	if step.Type != "" && step.Type != "transform" {
		fail("type", "must be transform or omitted (got %q)", step.Type)
		return
	}
	for key := range step.Config {
		if !slices.Contains(stepFields, key) {
			fail(key, "unknown field; a step may only set %s", strings.Join(stepFields, ", "))
		}
	}
	op, _ := step.Config["op"].(string)
	if op == "" {
		fail("op", "op is required")
		return
	}
	entry, ok := ByOp(domain.TransformOp(op))
	if !ok {
		fail("op", "unknown operation %q; run `datamancer-backend steps` for the list", op)
		return
	}
	column, hasColumn := step.Config["column"]
	columns, hasColumns := step.Config["columns"]
	switch entry.Target {
	case TargetColumn:
		switch {
		case hasColumns && !isStringList(columns):
			fail("columns", "must be a list of column names")
		case !hasColumn && !hasColumns:
			fail("column", "%s needs column (or columns)", op)
		case hasColumn && !isNonEmptyString(column):
			fail("column", "must be a column name")
		}
	case TargetDerived:
		if hasColumn || hasColumns {
			warn("column", "derived creates a new column and ignores column; use outputColumn")
		}
		if !isNonEmptyString(step.Config["outputColumn"]) {
			fail("outputColumn", "derived needs outputColumn, the name of the new column")
		}
	default:
		if hasColumn || hasColumns {
			warn("column", "%s does not use column; name columns in params", op)
		}
	}
	if _, has := step.Config["outputColumn"]; has && !entry.OutputColumn && entry.Target != TargetDerived {
		warn("outputColumn", "%s ignores outputColumn", op)
	}
	params, hasParams := step.Config["params"].(map[string]any)
	if raw, present := step.Config["params"]; present && !hasParams && raw != nil {
		fail("params", "must be a mapping")
		return
	}
	known := map[string]Param{}
	for _, p := range entry.Params {
		known[p.Name] = p
	}
	for _, p := range entry.Params {
		value, present := params[p.Name]
		if !present || value == nil {
			if p.Required {
				fail("params."+p.Name, "%s is required", p.Name)
			}
			continue
		}
		if msg := checkParam(p, value); msg != "" {
			fail("params."+p.Name, "%s", msg)
		}
	}
	if op != string(domain.OpReplaceFromInput) {
		for name := range params {
			if _, ok := known[name]; !ok && len(entry.Params) > 0 {
				warn("params."+name, "not a parameter of %s (expected: %s)", op, paramNames(entry))
			}
		}
	}
	switch op {
	case "parse_date":
		for _, key := range []string{"format", "outputFormat"} {
			if format, ok := params[key].(string); ok && format != "" {
				if _, err := transform.DateLayout(format, key == "format"); err != nil {
					fail("params."+key, "%v", err)
				}
			}
		}
	case "join", "union":
		input, _ := params["input"].(string)
		dataset, _ := params["dataset"].(string)
		switch {
		case input == "" && dataset == "":
			fail("params.input", "set params.input to the id of a declared reference input")
		case input != "" && !inputs[input]:
			fail("params.input", "input %q is not declared under inputs:", input)
		}
	case "compare":
		validateCompare(params, inputs, fail)
	case "replace_from_input":
		if input, _ := params["input"].(string); input != "" && !inputs[input] {
			fail("params.input", "input %q is not declared under inputs:", input)
		}
	case "filter_rows", "derived":
		checkExpression(params, fail)
	case "assert":
		checkAssert(params, fail)
	}
}

var compareReservedAdapterNames = map[string]bool{
	"fieldResult":    true,
	"rowCount":       true,
	"expectedRowIds": true,
	"actualRowIds":   true,
	"expectedRawKey": true,
	"actualRawKey":   true,
	"expectedType":   true,
	"actualType":     true,
}

func rejectReservedCompareName(field, name string, fail func(field, format string, args ...any)) {
	if compareReservedAdapterNames[name] {
		fail(field, "column %q uses a name reserved for compare UI adapter metadata", name)
	}
}

func validateCompare(params map[string]any, inputs map[string]bool, fail func(field, format string, args ...any)) {
	input, _ := params["input"].(string)
	if input == "" {
		fail("params.input", "set params.input to the id of a declared reference input")
	} else if !inputs[input] {
		fail("params.input", "input %q is not declared under inputs:", input)
	}
	keys, ok := params["keys"].([]any)
	keyExpected, keyActual := map[string]bool{}, map[string]bool{}
	if !ok || len(keys) == 0 {
		fail("params.keys", "compare needs at least one positional key mapping")
	} else {
		seenExpected, seenActual := map[string]bool{}, map[string]bool{}
		for i, raw := range keys {
			m, ok := raw.(map[string]any)
			if !ok {
				fail(fmt.Sprintf("params.keys[%d]", i), "must be a mapping with expected and actual")
				continue
			}
			expected, _ := m["expected"].(string)
			actual, _ := m["actual"].(string)
			if expected == "" {
				expected, _ = m["left"].(string)
			}
			if actual == "" {
				actual, _ = m["right"].(string)
			}
			if !isNonEmptyString(expected) || !isNonEmptyString(actual) {
				fail(fmt.Sprintf("params.keys[%d]", i), "needs non-empty expected and actual column names")
				continue
			}
			rejectReservedCompareName(fmt.Sprintf("params.keys[%d].expected", i), expected, fail)
			rejectReservedCompareName(fmt.Sprintf("params.keys[%d].actual", i), actual, fail)
			if seenExpected[expected] || seenActual[actual] {
				fail(fmt.Sprintf("params.keys[%d]", i), "key columns must be unique")
			}
			seenExpected[expected], seenActual[actual] = true, true
			keyExpected[expected], keyActual[actual] = true, true
			if normalization, exists := m["normalization"]; exists {
				n, valid := normalization.(string)
				if !valid || !slices.Contains([]string{"none", "trim", "lowercase", "uppercase"}, n) {
					fail(fmt.Sprintf("params.keys[%d].normalization", i), "must be one of none, trim, lowercase, uppercase")
				}
			}
			if cast, exists := m["cast"]; exists {
				name, valid := cast.(string)
				if !valid || !duckdb.CompareCastTypeAllowed(name) {
					fail(fmt.Sprintf("params.keys[%d].cast", i), "must be one of string, integer, float, boolean, date")
				}
			}
		}
	}
	if fields, ok := params["fields"].([]any); ok {
		seenExpected, seenActual := map[string]bool{}, map[string]bool{}
		for i, raw := range fields {
			m, ok := raw.(map[string]any)
			if !ok {
				fail(fmt.Sprintf("params.fields[%d]", i), "must be a mapping")
				continue
			}
			expected, _ := m["expected"].(string)
			actual, _ := m["actual"].(string)
			if expected == "" {
				expected, _ = m["left"].(string)
			}
			if actual == "" {
				actual, _ = m["right"].(string)
			}
			if !isNonEmptyString(expected) || !isNonEmptyString(actual) {
				fail(fmt.Sprintf("params.fields[%d]", i), "needs non-empty expected and actual column names")
				continue
			}
			rejectReservedCompareName(fmt.Sprintf("params.fields[%d].expected", i), expected, fail)
			rejectReservedCompareName(fmt.Sprintf("params.fields[%d].actual", i), actual, fail)
			if seenExpected[expected] {
				fail(fmt.Sprintf("params.fields[%d]", i), "field is mapped more than once")
			}
			if seenActual[actual] {
				fail(fmt.Sprintf("params.fields[%d]", i), "actual field is mapped more than once")
			}
			if keyExpected[expected] || keyActual[actual] {
				fail(fmt.Sprintf("params.fields[%d]", i), "key columns cannot also be compared as fields")
			}
			seenExpected[expected], seenActual[actual] = true, true
			for _, name := range []string{"absolute", "relative"} {
				if v, exists := m[name]; exists {
					if !isNumber(v) || !isFiniteNumber(numberValue(v)) || numberValue(v) < 0 {
						fail(fmt.Sprintf("params.fields[%d].%s", i, name), "tolerance must be a finite number greater than or equal to zero")
					}
				}
			}
		}
	}
	if ignored, ok := params["ignore"].([]any); ok {
		for _, raw := range ignored {
			if name, ok := raw.(string); ok && name == "" {
				fail("params.ignore", "column names must not be empty")
			} else if ok && keyExpected[name] {
				fail("params.ignore", "key column %q cannot be ignored", name)
			}
		}
	}
	if steps, ok := params["reference_steps"].([]any); ok {
		for i, raw := range steps {
			m, ok := raw.(map[string]any)
			if !ok {
				fail(fmt.Sprintf("params.reference_steps[%d]", i), "must be a transform mapping")
				continue
			}
			op, _ := m["op"].(string)
			p, _ := m["params"].(map[string]any)
			if op == "compare" || op == "join" || op == "union" || op == "replace_from_input" {
				fail(fmt.Sprintf("params.reference_steps[%d].op", i), "operation %q is not allowed in reference_steps", op)
			}
			if op == "sql" {
				query, _ := p["query"].(string)
				lower := strings.ToLower(query)
				for _, banned := range []string{"random(", "now(", "current_timestamp", "current_date"} {
					if strings.Contains(lower, banned) {
						fail(fmt.Sprintf("params.reference_steps[%d].params.query", i), "nondeterministic SQL function %q is not allowed", banned)
					}
				}
			}
			if p != nil {
				if _, exists := p["input"]; exists {
					fail(fmt.Sprintf("params.reference_steps[%d].params.input", i), "reference steps cannot bind another input")
				}
				if _, exists := p["dataset"]; exists {
					fail(fmt.Sprintf("params.reference_steps[%d].params.dataset", i), "reference steps cannot use a fixed dataset")
				}
			}
		}
	}
}

func isFiniteNumber(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func numberValue(v any) float64 {
	switch n := v.(type) {
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case uint64:
		return float64(n)
	case float64:
		return n
	}
	return 0
}

func checkAssert(params map[string]any, fail func(field, format string, args ...any)) {
	switch params["check"] {
	case "unique":
		if !isStringList(params["columns"]) {
			fail("params.columns", "check unique needs the key columns as a list")
		}
	case "not_null":
		if !isNonEmptyString(params["column"]) {
			fail("params.column", "check not_null needs a column")
		}
	case "row_count":
		if params["min"] == nil && params["max"] == nil {
			fail("params.min", "check row_count needs min and/or max")
		}
	}
}

func paramNames(s Step) string {
	names := make([]string, len(s.Params))
	for i, p := range s.Params {
		names[i] = p.Name
	}
	return strings.Join(names, ", ")
}

func checkParam(p Param, value any) string {
	switch p.Type {
	case "string":
		text, ok := value.(string)
		if !ok {
			return fmt.Sprintf("%s must be text", p.Name)
		}
		if len(p.Enum) > 0 && !slices.Contains(p.Enum, text) {
			return fmt.Sprintf("%s must be one of %s (got %q)", p.Name, strings.Join(p.Enum, ", "), text)
		}
		if p.Required && text == "" && p.Name != "to" {
			return fmt.Sprintf("%s must not be empty", p.Name)
		}
	case "integer":
		if !isNumber(value) {
			return fmt.Sprintf("%s must be a number", p.Name)
		}
	case "number":
		if !isNumber(value) {
			return fmt.Sprintf("%s must be a number", p.Name)
		}
	case "string[]":
		if text, ok := value.(string); ok && p.Name == "on" && text != "" {
			return ""
		}
		if len(p.Enum) > 0 {
			// A list of choices may be empty (for example fail_on: [] makes
			// compare findings advisory).
			list, ok := value.([]any)
			if !ok {
				return fmt.Sprintf("%s must be a list", p.Name)
			}
			for _, item := range list {
				if text, _ := item.(string); !slices.Contains(p.Enum, text) {
					return fmt.Sprintf("%s items must be one of %s (got %v)", p.Name, strings.Join(p.Enum, ", "), item)
				}
			}
			return ""
		}
		if !isStringList(value) {
			return fmt.Sprintf("%s must be a list of column names", p.Name)
		}
	case "map":
		if _, ok := value.(map[string]any); !ok {
			return fmt.Sprintf("%s must be a mapping", p.Name)
		}
	case "object[]":
		list, ok := value.([]any)
		if !ok || len(list) == 0 {
			return fmt.Sprintf("%s must be a non-empty list", p.Name)
		}
	}
	return ""
}

func isNumber(v any) bool {
	switch v.(type) {
	case int, int64, float64, uint64:
		return true
	}
	return false
}

func isNonEmptyString(v any) bool {
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) != ""
}

func isStringList(v any) bool {
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return false
	}
	for _, item := range list {
		if !isNonEmptyString(item) {
			return false
		}
	}
	return true
}

// checkExpression validates params.expression as SQL.
func checkExpression(params map[string]any, fail func(field, format string, args ...any)) {
	expression, ok := params["expression"].(string)
	if !ok || strings.TrimSpace(expression) == "" {
		return
	}
	if _, err := duckdb.CheckSQLExpression(expression); err != nil {
		fail("params.expression", "%v", err)
	}
}
