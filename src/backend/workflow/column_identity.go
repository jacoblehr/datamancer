package workflow

import (
	"encoding/json"
	"slices"
	"strings"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
)

// SameColumns returns the input columns that still name the same column after
// wf's enabled steps, so a problem gone from that name is gone from that data.
// A name leaves the set for good once a step renames it, renames another column
// to it, drops it, or writes other values over it; a later step that reuses the
// name does not bring it back. A step this cannot follow empties the set.
func SameColumns(wf *domain.Workflow, input []domain.Column) map[string]bool {
	same := make(map[string]bool, len(input))
	for _, column := range input {
		same[column.Name] = true
	}
	// DuckDB compares identifiers without case, so losing a name does too.
	lose := func(names ...string) {
		for name := range same {
			if slices.ContainsFunc(names, func(lost string) bool { return strings.EqualFold(lost, name) }) {
				delete(same, name)
			}
		}
	}
	keepOnly := func(names []string) {
		for name := range same {
			if !slices.Contains(names, name) {
				delete(same, name)
			}
		}
	}
	for _, step := range wf.OrderedSteps() {
		if !step.Enabled {
			continue
		}
		var spec domain.TransformSpec
		data, err := json.Marshal(step.Config)
		if err == nil {
			err = json.Unmarshal(data, &spec)
		}
		if err != nil || step.Type != domain.StepTypeTransform {
			clear(same)
			continue
		}
		switch spec.Op {
		case domain.OpTrim, domain.OpLowerCase, domain.OpUpperCase, domain.OpTitleCase,
			domain.OpParseDate, domain.OpParseNumber, domain.OpParseCurrency, domain.OpParseJSON, domain.OpParseBoolean,
			domain.OpExtractDomain, domain.OpExtractRegex, domain.OpSplit,
			domain.OpReplace, domain.OpMapEnum, domain.OpFill,
			domain.OpValidateEmail, domain.OpValidateURL, domain.OpValidateRegex, domain.OpCast:
			// In place keeps the column; written elsewhere it replaces that one.
			if len(spec.Columns) <= 1 && spec.OutputColumn != "" && spec.OutputColumn != spec.Column &&
				!slices.Equal(spec.Columns, []string{spec.OutputColumn}) {
				lose(spec.OutputColumn)
			}
		case domain.OpDerived:
			lose(spec.OutputColumn)
		case domain.OpRenameColumns:
			mapping, _ := spec.Params["mapping"].(map[string]any)
			for old, value := range mapping {
				name, _ := value.(string)
				if name = strings.TrimSpace(name); name != old {
					lose(old, name)
				}
			}
		case domain.OpSelectColumns:
			listed, _ := duckdb.ParamColumns(spec)
			if spec.Params["mode"] == "drop" {
				lose(listed...)
			} else {
				keepOnly(listed)
			}
		case domain.OpReplaceFromInput:
			replacement, err := domain.ParseReplacementSpec(spec)
			if err != nil {
				clear(same)
				continue
			}
			lose(replacement.Target)
		case domain.OpFilterRows, domain.OpDedupRows, domain.OpSortRows, domain.OpSliceRows,
			domain.OpAssert, domain.OpJoin, domain.OpUnion:
			// Rows change; join adds columns under unused names only.
		default:
			// Aggregates, custom SQL, comparisons and anything new.
			clear(same)
		}
	}
	return same
}
