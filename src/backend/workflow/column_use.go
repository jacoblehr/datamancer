package workflow

import (
	"encoding/json"
	"slices"
	"strings"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
)

// ColumnUses records which enabled steps read each column of an input, so a new file lacking a column that nothing reads can still run.
//
// The analysis errs towards "used": names are collected from every step,
// whether they name an input column or one an earlier step made, and a step
// whose reads cannot be determined uses every column.
type ColumnUses struct {
	named map[string][]string // lower-case column name → step labels
	all   []string            // steps that may read any column
}

// Steps names the steps that read column; none means no enabled step does.
// DuckDB compares identifiers without case, so this does too.
func (u ColumnUses) Steps(column string) []string {
	labels := slices.Concat(u.named[strings.ToLower(column)], u.all)
	slices.Sort(labels)
	return slices.Compact(labels)
}

// PrimaryColumnUses analyses wf's enabled steps. referenceColumns returns a
// join, union or compare step's reference column names, and false when they
// are not known.
func PrimaryColumnUses(wf *domain.Workflow, referenceColumns func(domain.TransformSpec) ([]string, bool)) ColumnUses {
	u := ColumnUses{named: map[string][]string{}}
	for _, step := range wf.OrderedSteps() {
		if !step.Enabled {
			continue
		}
		label := step.Name
		if label == "" {
			label, _ = step.Config["op"].(string)
		}
		var spec domain.TransformSpec
		data, err := json.Marshal(step.Config)
		if err == nil {
			err = json.Unmarshal(data, &spec)
		}
		if err != nil || step.Type != domain.StepTypeTransform {
			u.all = append(u.all, label)
			continue
		}
		names, known := stepReads(spec, referenceColumns)
		if !known {
			u.all = append(u.all, label)
		}
		for _, name := range names {
			if name != "" {
				key := strings.ToLower(name)
				u.named[key] = append(u.named[key], label)
			}
		}
	}
	return u
}

// ReferenceColumnUses analyses which columns of the reference input named input
// the enabled steps read; columns are those its contract expects. Join and
// union carry every reference column into the output, so they use them all.
func ReferenceColumnUses(wf *domain.Workflow, input string, columns []string) ColumnUses {
	u := ColumnUses{named: map[string][]string{}}
	for _, step := range wf.OrderedSteps() {
		if !step.Enabled || step.Type != domain.StepTypeTransform {
			continue
		}
		var spec domain.TransformSpec
		data, err := json.Marshal(step.Config)
		if err == nil {
			err = json.Unmarshal(data, &spec)
		}
		if name, _ := spec.Params["input"].(string); name != input {
			continue
		}
		label := step.Name
		if label == "" {
			label = string(spec.Op)
		}
		names, known := referenceReads(spec, columns)
		if err != nil || !known {
			u.all = append(u.all, label)
		}
		for _, name := range names {
			if name != "" {
				key := strings.ToLower(name)
				u.named[key] = append(u.named[key], label)
			}
		}
	}
	return u
}

// referenceReads is stepReads for a step's reference input.
func referenceReads(spec domain.TransformSpec, columns []string) (names []string, known bool) {
	switch spec.Op {
	case domain.OpReplaceFromInput:
		replacement, err := domain.ParseReplacementSpec(spec)
		return []string{replacement.Key, replacement.Value}, err == nil
	case domain.OpCompare:
		compare, err := domain.ParseCompareSpec(spec.Params)
		if err != nil {
			return nil, false
		}
		unknown := func(domain.TransformSpec) ([]string, bool) { return nil, false }
		for _, step := range compare.ReferenceSteps {
			read, ok := stepReads(step, unknown)
			if !ok {
				return nil, false
			}
			names = append(names, read...)
		}
		for _, key := range compare.Keys {
			names = append(names, key.Actual)
		}
		for _, field := range compare.Fields {
			if field.ActualExpression != "" {
				return names, false
			}
			names = append(names, field.Actual)
		}
		if len(compare.Fields) > 0 {
			return names, true
		}
		// Without mappings every same-named column is compared unless ignored.
		for _, column := range columns {
			if !slices.Contains(compare.Ignore, column) {
				names = append(names, column)
			}
		}
		return names, true
	}
	return nil, false // join, union and anything new
}

// stepReads returns the column names spec reads. known is false when it may
// read others too.
func stepReads(spec domain.TransformSpec, referenceColumns func(domain.TransformSpec) ([]string, bool)) (names []string, known bool) {
	names = append(slices.Clone(spec.Columns), spec.Column, spec.OutputColumn)
	params := spec.Params
	// reference covers steps that match columns by name: a column the reference
	// also has changes the result when the input lacks it.
	reference := func() bool {
		columns, ok := referenceColumns(spec)
		names = append(names, columns...)
		return ok
	}
	switch spec.Op {
	case domain.OpTrim, domain.OpLowerCase, domain.OpUpperCase, domain.OpTitleCase,
		domain.OpParseDate, domain.OpParseNumber, domain.OpParseCurrency, domain.OpParseJSON, domain.OpParseBoolean,
		domain.OpExtractDomain, domain.OpExtractRegex, domain.OpSplit,
		domain.OpReplace, domain.OpMapEnum, domain.OpFill,
		domain.OpValidateEmail, domain.OpValidateURL, domain.OpValidateRegex,
		domain.OpCast, domain.OpSliceRows:
		return names, true
	case domain.OpSortRows, domain.OpDerived, domain.OpFilterRows, domain.OpDedupRows,
		domain.OpSelectColumns, domain.OpRenameColumns, domain.OpAssert, domain.OpAggregate:
		read, known := duckdb.ParamColumns(spec)
		return append(names, read...), known
	case domain.OpReplaceFromInput:
		replacement, err := domain.ParseReplacementSpec(spec)
		return append(names, replacement.Key, replacement.Target), err == nil
	case domain.OpJoin:
		ok := reference()
		return append(names, duckdb.JoinKeys(spec)...), ok
	case domain.OpUnion:
		ok := reference()
		return names, ok
	case domain.OpCompare:
		compare, err := domain.ParseCompareSpec(params)
		if err != nil || len(compare.ReferenceSteps) > 0 {
			return names, false
		}
		for _, key := range compare.Keys {
			names = append(names, key.Expected)
		}
		for _, field := range compare.Fields {
			if field.ExpectedExpression != "" {
				return names, false
			}
			names = append(names, field.Expected)
		}
		if len(compare.Fields) > 0 {
			return names, true
		}
		// Without mappings every same-named column is compared unless ignored.
		columns, ok := referenceColumns(spec)
		for _, column := range columns {
			if !slices.Contains(compare.Ignore, column) {
				names = append(names, column)
			}
		}
		return names, ok
	}
	return names, false // custom SQL and anything new
}
