package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // Zone names resolve on machines without a zone database.
)

// Compare finding categories; CompareCategories lists them in gate order.
const (
	CompareValueDiscrepancy = "value_discrepancy"
	CompareMissing          = "missing"
	CompareUnexpected       = "unexpected"
	CompareDuplicateKey     = "duplicate_key"
	CompareTolerated        = "tolerated"
	CompareMatch            = "match"
)

var (
	CompareCategories = []string{CompareValueDiscrepancy, CompareMissing, CompareUnexpected, CompareDuplicateKey, CompareTolerated, CompareMatch}
	// DefaultCompareFailOn rejects a run on any unexplained difference.
	DefaultCompareFailOn = []string{CompareValueDiscrepancy, CompareMissing, CompareUnexpected, CompareDuplicateKey}
	// CompareKeyNormalizations are the text normalizations a key may apply.
	CompareKeyNormalizations = []string{"none", "trim", "lowercase", "uppercase"}
	// CastTypes are the portable type names of the cast step and compare key casts.
	CastTypes = []string{"string", "integer", "float", "boolean", "date"}
)

// MaxCompareReferenceSteps bounds the transforms a compare applies to its reference.
const MaxCompareReferenceSteps = 32

// CompareFindingColumns are the findings relation's own columns; the expected
// key columns sit between field_result and expected_raw_key.
var CompareFindingColumns = []string{"category", "field_result", "expected_raw_key", "actual_raw_key", "field", "expected", "actual",
	"expected_type", "actual_type", "delta", "tolerance", "reason", "row_count", "expected_row_ids", "actual_row_ids"}

// compareAdapterNames are the camel-case names the UI gives findings metadata;
// a compared column with one of these names would be mistaken for metadata.
var compareAdapterNames = []string{"fieldResult", "rowCount", "expectedRowIds", "actualRowIds", "expectedRawKey", "actualRawKey", "expectedType", "actualType"}

// CompareKey maps one expected key column to one actual key column.
type CompareKey struct {
	Expected, Actual string
	Normalization    string // "" or "none" keeps the value; trim, lowercase, uppercase compare text
	Cast             string // "" or one of CastTypes
}

// CompareField maps one compared value. An expression, when set, replaces the
// column as that side's value. Absolute and relative are numeric tolerances.
type CompareField struct {
	Expected, Actual                     string
	ExpectedExpression, ActualExpression string
	Timezone                             string
	Absolute, Relative                   float64
}

// CompareSpec is a validated compare step configuration. The reference itself
// (params.input or params.dataset) is resolved by the workflow, not here.
type CompareSpec struct {
	Keys []CompareKey
	// Fields are the explicit field mappings; none compares every same-named
	// column that is neither a key nor ignored.
	Fields         []CompareField
	Ignore         []string
	ReferenceSteps []TransformSpec
	IncludeMatches bool
	FailOn         []string // categories that reject the run, in CompareCategories order
}

// ParamError is a problem with one step parameter, named by its path below
// params (for example "keys[0].cast").
type ParamError struct {
	Param, Message string
}

func (e *ParamError) Error() string { return "compare: params." + e.Param + ": " + e.Message }

func paramErr(param, format string, args ...any) *ParamError {
	return &ParamError{Param: param, Message: fmt.Sprintf(format, args...)}
}

// ParseCompareSpec validates a compare step's params. It is the one definition
// of a valid compare: planning, execution and recipe validation all use it.
func ParseCompareSpec(params map[string]any) (CompareSpec, error) {
	var spec CompareSpec
	var err error
	if spec.Keys, err = compareKeys(params["keys"]); err != nil {
		return spec, err
	}
	keyExpected, keyActual := map[string]bool{}, map[string]bool{}
	for _, k := range spec.Keys {
		keyExpected[k.Expected], keyActual[k.Actual] = true, true
	}
	if spec.Fields, err = compareFields(params["fields"], keyExpected, keyActual); err != nil {
		return spec, err
	}
	if spec.Ignore, err = compareIgnore(params["ignore"], keyExpected); err != nil {
		return spec, err
	}
	if spec.ReferenceSteps, err = compareReferenceSteps(params["reference_steps"]); err != nil {
		return spec, err
	}
	if raw, present := params["include_matches"]; present && raw != nil {
		include, ok := raw.(bool)
		if !ok {
			return spec, paramErr("include_matches", "must be true or false")
		}
		spec.IncludeMatches = include
	}
	if spec.FailOn, err = compareFailOn(params); err != nil {
		return spec, err
	}
	// Checked last, so the rest of spec is complete when only a zone is refused.
	return spec, compareTimezones(spec.Fields)
}

// ErrCompareTimezone marks a field timezone that names no zone.
var ErrCompareTimezone = errors.New(`unknown timezone; use "UTC" or an IANA name such as "Europe/Paris"`)

var compareZones sync.Map // zone name to *time.Location

// LoadCompareZone resolves an IANA zone name. "Local" is refused: a compare
// must give the same result on every machine.
func LoadCompareZone(name string) (*time.Location, error) {
	if cached, ok := compareZones.Load(name); ok {
		return cached.(*time.Location), nil
	}
	if name == "" || name == "Local" {
		return nil, ErrCompareTimezone
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		return nil, ErrCompareTimezone
	}
	compareZones.Store(name, location)
	return location, nil
}

// compareTimezones refuses unknown zones rather than silently ignoring them.
func compareTimezones(fields []CompareField) error {
	for i, f := range fields {
		if f.Timezone == "" || strings.EqualFold(f.Timezone, "UTC") {
			continue
		}
		if _, err := LoadCompareZone(f.Timezone); err != nil {
			return fmt.Errorf("compare: params.fields[%d].timezone %q: %w", i, f.Timezone, err)
		}
	}
	return nil
}

// mappingNames reads a mapping's expected and actual names; left and right
// are accepted as older spellings.
func mappingNames(m map[string]any) (expected, actual string) {
	expected, _ = m["expected"].(string)
	actual, _ = m["actual"].(string)
	if expected == "" {
		expected, _ = m["left"].(string)
	}
	if actual == "" {
		actual, _ = m["right"].(string)
	}
	return expected, actual
}

func mappingList(raw any, param string) ([]map[string]any, error) {
	list, ok := raw.([]any)
	if !ok {
		return nil, paramErr(param, "must be a list of mappings")
	}
	out := make([]map[string]any, len(list))
	for i, item := range list {
		if out[i], ok = item.(map[string]any); !ok {
			return nil, paramErr(fmt.Sprintf("%s[%d]", param, i), "must be a mapping with expected and actual")
		}
	}
	return out, nil
}

// The keys a key or field mapping may carry; left and right are older
// spellings of expected and actual.
var (
	CompareKeyMappingKeys   = []string{"expected", "actual", "left", "right", "normalization", "cast"}
	CompareFieldMappingKeys = []string{"expected", "actual", "left", "right", "absolute", "relative", "expected_expression", "actual_expression", "timezone"}
)

// checkMappingKeys rejects a key the compare would otherwise silently ignore,
// such as a misspelt tolerance that leaves the comparison exact.
func checkMappingKeys(at string, m map[string]any, allowed []string) error {
	for _, key := range slices.Sorted(maps.Keys(m)) {
		if !slices.Contains(allowed, key) {
			return paramErr(at, "unknown key %q; allowed keys are %s", key, strings.Join(allowed, ", "))
		}
	}
	return nil
}

func checkCompareName(param, name string, reserved []string) error {
	if strings.TrimSpace(name) == "" {
		return paramErr(param, "needs non-empty expected and actual column names")
	}
	if slices.Contains(reserved, name) || slices.Contains(compareAdapterNames, name) {
		return paramErr(param, "column %q uses a name reserved for compare findings metadata", name)
	}
	return nil
}

func compareKeys(raw any) ([]CompareKey, error) {
	if raw == nil {
		return nil, paramErr("keys", "compare needs at least one positional key mapping")
	}
	list, err := mappingList(raw, "keys")
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, paramErr("keys", "compare needs at least one positional key mapping")
	}
	keys := make([]CompareKey, len(list))
	seenExpected, seenActual := map[string]bool{}, map[string]bool{}
	for i, m := range list {
		at := fmt.Sprintf("keys[%d]", i)
		if err := checkMappingKeys(at, m, CompareKeyMappingKeys); err != nil {
			return nil, err
		}
		expected, actual := mappingNames(m)
		// The expected key names become findings columns.
		if err := checkCompareName(at+".expected", expected, CompareFindingColumns); err != nil {
			return nil, err
		}
		if err := checkCompareName(at+".actual", actual, nil); err != nil {
			return nil, err
		}
		if seenExpected[expected] || seenActual[actual] {
			return nil, paramErr(at, "key columns must be unique")
		}
		seenExpected[expected], seenActual[actual] = true, true
		key := CompareKey{Expected: expected, Actual: actual}
		if value, present := m["normalization"]; present {
			if key.Normalization, _ = value.(string); !slices.Contains(CompareKeyNormalizations, key.Normalization) {
				return nil, paramErr(at+".normalization", "must be one of %s", strings.Join(CompareKeyNormalizations, ", "))
			}
		}
		if value, present := m["cast"]; present {
			if key.Cast, _ = value.(string); !slices.Contains(CastTypes, key.Cast) {
				return nil, paramErr(at+".cast", "must be one of %s", strings.Join(CastTypes, ", "))
			}
		}
		keys[i] = key
	}
	return keys, nil
}

func compareFields(raw any, keyExpected, keyActual map[string]bool) ([]CompareField, error) {
	if raw == nil {
		return nil, nil
	}
	list, err := mappingList(raw, "fields")
	if err != nil {
		return nil, err
	}
	fields := make([]CompareField, len(list))
	seenExpected, seenActual := map[string]bool{}, map[string]bool{}
	for i, m := range list {
		at := fmt.Sprintf("fields[%d]", i)
		if err := checkMappingKeys(at, m, CompareFieldMappingKeys); err != nil {
			return nil, err
		}
		f := CompareField{}
		f.Expected, f.Actual = mappingNames(m)
		if err := checkCompareName(at+".expected", f.Expected, nil); err != nil {
			return nil, err
		}
		if err := checkCompareName(at+".actual", f.Actual, nil); err != nil {
			return nil, err
		}
		switch {
		case seenExpected[f.Expected]:
			return nil, paramErr(at, "expected field is mapped more than once")
		case seenActual[f.Actual]:
			return nil, paramErr(at, "actual field is mapped more than once")
		case keyExpected[f.Expected] || keyActual[f.Actual]:
			return nil, paramErr(at, "key columns cannot also be compared as fields")
		}
		seenExpected[f.Expected], seenActual[f.Actual] = true, true
		if f.Absolute, err = tolerance(m, at+".absolute", "absolute"); err != nil {
			return nil, err
		}
		if f.Relative, err = tolerance(m, at+".relative", "relative"); err != nil {
			return nil, err
		}
		for _, text := range []struct {
			param string
			dst   *string
		}{{"expected_expression", &f.ExpectedExpression}, {"actual_expression", &f.ActualExpression}, {"timezone", &f.Timezone}} {
			if value, present := m[text.param]; present && value != nil {
				var ok bool
				if *text.dst, ok = value.(string); !ok {
					return nil, paramErr(at+"."+text.param, "must be text")
				}
			}
		}
		fields[i] = f
	}
	return fields, nil
}

func tolerance(m map[string]any, param, key string) (float64, error) {
	raw, present := m[key]
	if !present {
		return 0, nil
	}
	var n float64
	switch v := raw.(type) {
	case float64:
		n = v
	case int:
		n = float64(v)
	case int64:
		n = float64(v)
	case uint64:
		n = float64(v)
	default:
		n = math.NaN()
	}
	if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return 0, paramErr(param, "tolerance must be a finite number greater than or equal to zero")
	}
	return n, nil
}

func compareIgnore(raw any, keyExpected map[string]bool) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, paramErr("ignore", "must be a list of column names")
	}
	out := make([]string, len(list))
	for i, item := range list {
		name, ok := item.(string)
		switch {
		case !ok || name == "":
			return nil, paramErr("ignore", "column names must not be empty")
		case keyExpected[name]:
			return nil, paramErr("ignore", "key column %q cannot be ignored", name)
		}
		out[i] = name
	}
	return out, nil
}

// nondeterministicSQL are functions a reference step may not call: a compare
// must classify the same inputs the same way on every run.
var nondeterministicSQL = []string{"random(", "now(", "current_timestamp", "current_date"}

func compareReferenceSteps(raw any) ([]TransformSpec, error) {
	if raw == nil {
		return nil, nil
	}
	list, err := mappingList(raw, "reference_steps")
	if err != nil {
		return nil, err
	}
	if len(list) > MaxCompareReferenceSteps {
		return nil, paramErr("reference_steps", "is limited to %d steps", MaxCompareReferenceSteps)
	}
	steps := make([]TransformSpec, len(list))
	for i, m := range list {
		at := fmt.Sprintf("reference_steps[%d]", i)
		data, err := json.Marshal(m)
		if err != nil {
			return nil, paramErr(at, "%v", err)
		}
		var step TransformSpec
		if err := json.Unmarshal(data, &step); err != nil {
			return nil, paramErr(at, "must be a transform mapping: %v", err)
		}
		if err := step.Op.Validate(); err != nil {
			return nil, paramErr(at+".op", "%v", err)
		}
		switch step.Op {
		case OpCompare, OpJoin, OpUnion, OpReplaceFromInput:
			return nil, paramErr(at+".op", "operation %q is not allowed in reference_steps; it reads a second input", step.Op)
		case OpSQL:
			query, _ := step.Params["query"].(string)
			for _, banned := range nondeterministicSQL {
				if strings.Contains(strings.ToLower(query), banned) {
					return nil, paramErr(at+".params.query", "nondeterministic SQL function %q is not allowed", banned)
				}
			}
		}
		if _, ok := step.Params["input"]; ok {
			return nil, paramErr(at+".params.input", "reference steps cannot bind another input")
		}
		if _, ok := step.Params["dataset"]; ok {
			return nil, paramErr(at+".params.dataset", "reference steps cannot use a fixed dataset")
		}
		steps[i] = step
	}
	return steps, nil
}

// compareFailOn reads fail_on: absent means DefaultCompareFailOn, an empty or
// null list makes findings advisory.
func compareFailOn(params map[string]any) ([]string, error) {
	raw, present := params["fail_on"]
	if !present {
		return slices.Clone(DefaultCompareFailOn), nil
	}
	var names []string
	switch values := raw.(type) {
	case nil:
	case []string:
		names = values
	case []any:
		for _, item := range values {
			name, ok := item.(string)
			if !ok {
				return nil, paramErr("fail_on", "categories must be text")
			}
			names = append(names, name)
		}
	default:
		return nil, paramErr("fail_on", "must be a list of categories")
	}
	selected := map[string]bool{}
	for _, name := range names {
		name = strings.TrimSpace(name)
		if !slices.Contains(CompareCategories, name) {
			return nil, paramErr("fail_on", "category %q is not one of %s", name, strings.Join(CompareCategories, ", "))
		}
		selected[name] = true
	}
	out := []string{}
	for _, category := range CompareCategories {
		if selected[category] {
			out = append(out, category)
		}
	}
	return out, nil
}
