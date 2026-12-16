package binding

import (
	"fmt"

	"datamancer/src/backend/domain"
)

// Review treats only mapping names as user decisions. Client-supplied confidence,
// readiness, missing and type-mismatch flags are never trusted.
func Review(contract domain.InputContract, actual *domain.Dataset, mappings []domain.ColumnMapping) domain.InputBinding {
	b := domain.InputBinding{ContractID: contract.ID, DatasetID: actual.ID}
	expected := make(map[string]bool, len(contract.Schema))
	for _, column := range contract.Schema {
		expected[column.Name] = true
	}
	selected := make(map[string]string, len(mappings))
	for _, mapping := range mappings {
		if !expected[mapping.ExpectedName] {
			b.Problems = append(b.Problems, fmt.Sprintf("unknown expected column %q", mapping.ExpectedName))
			continue
		}
		if _, exists := selected[mapping.ExpectedName]; exists {
			b.Problems = append(b.Problems, fmt.Sprintf("duplicate mapping for %q", mapping.ExpectedName))
		}
		selected[mapping.ExpectedName] = mapping.ActualName
	}
	for _, column := range contract.Schema {
		name := selected[column.Name]
		b.ColumnMappings = append(b.ColumnMappings, domain.ColumnMapping{
			ExpectedName: column.Name, ActualName: name, Missing: name == "", Confidence: 1, Reason: "manual",
		})
	}
	return evaluate(contract, actual, b)
}

func evaluate(contract domain.InputContract, actual *domain.Dataset, b domain.InputBinding) domain.InputBinding {
	b.Status = domain.BindingStatusReady
	columns := indexColumns(actual.Columns)
	if len(columns) != len(actual.Columns) {
		b.Problems = append(b.Problems, "input contains duplicate column names")
	}
	expected, used := map[string]bool{}, map[string]string{}
	var total float64
	var matched int
	for i, column := range contract.Schema {
		if column.Name == "" || expected[column.Name] {
			b.Problems = append(b.Problems, fmt.Sprintf("empty or duplicate contract column %q", column.Name))
		}
		expected[column.Name] = true
		m := &b.ColumnMappings[i]
		if m.ActualName == "" {
			m.Missing = true
			if column.Required {
				b.Problems = append(b.Problems, fmt.Sprintf("required column %q is not mapped", column.Name))
			} else if m.Reason == "ambiguous_match" {
				b.Status = domain.BindingStatusNeedsReview
			}
			continue
		}
		actualColumn, exists := columns[m.ActualName]
		if !exists {
			m.Missing, m.Confidence = true, 0
			b.Problems = append(b.Problems, fmt.Sprintf("source column %q does not exist", m.ActualName))
			continue
		}
		m.Missing = false
		if previous, exists := used[m.ActualName]; exists {
			b.Problems = append(b.Problems, fmt.Sprintf("source column %q is mapped to both %q and %q", m.ActualName, previous, column.Name))
		}
		used[m.ActualName] = column.Name
		m.TypeMismatch = !compatibleTypes(column.Type, actualColumn.Type)
		if m.TypeMismatch {
			message := fmt.Sprintf("column %q expects %s, but %q is %s; normalize its type before rerunning", column.Name, column.Type, m.ActualName, actualColumn.Type)
			b.Problems = append(b.Problems, message)
			b.DriftWarnings = append(b.DriftWarnings, domain.DriftWarning{Column: column.Name, Kind: domain.DriftKindTypeChange,
				Before: column.Type, After: actualColumn.Type, Message: message})
		}
		if m.Reason == "fuzzy_match" {
			b.Status = domain.BindingStatusNeedsReview
		}
		total += m.Confidence
		matched++
	}
	// Simultaneous renames may swap columns, but must not overwrite unrelated
	// columns. Include optional-null placeholders in this collision check.
	outputNames := map[string]bool{}
	for _, column := range actual.Columns {
		name := column.Name
		if target, ok := used[name]; ok {
			name = target
		}
		if outputNames[name] {
			b.Problems = append(b.Problems, fmt.Sprintf("mapping would overwrite column %q", name))
		}
		outputNames[name] = true
	}
	for _, m := range b.ColumnMappings {
		if m.ActualName == "" && !m.Missing {
			continue
		}
		if m.ActualName == "" && outputNames[m.ExpectedName] {
			b.Problems = append(b.Problems, fmt.Sprintf("unmapped column %q conflicts with an existing column", m.ExpectedName))
		}
	}
	b.Confidence = 1
	if matched > 0 {
		b.Confidence = total / float64(matched)
	}
	if len(b.Problems) > 0 {
		b.Status = domain.BindingStatusBlocked
	}
	return b
}

// compatibleTypes reports whether a column of the actual type can be bound
// to the expected one. A string contract column accepts any type: import
// inference only types a column when its values convert back to the same
// text, so binding casts it to text (duckdb.BindingSQL) and the contract's
// type wins over the guess.
func compatibleTypes(expected, actual domain.ColumnType) bool {
	return expected == "" || expected == domain.ColumnTypeUnknown || expected == actual ||
		expected == domain.ColumnTypeString ||
		(expected == domain.ColumnTypeFloat && actual == domain.ColumnTypeInteger)
}
