// Package binding matches incoming schemas to saved workflow contracts.
package binding

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"refinery/src/backend/domain"
)

// Match proposes mappings. Exact names and declared aliases may run without
// review; every fuzzy or ambiguous match requires a human decision.
func Match(contract domain.InputContract, actual *domain.Dataset) domain.InputBinding {
	b := domain.InputBinding{ContractID: contract.ID, DatasetID: actual.ID}
	names := make([]string, len(actual.Columns))
	for i, column := range actual.Columns {
		names[i] = column.Name
	}
	for _, expected := range contract.Schema {
		b.ColumnMappings = append(b.ColumnMappings, matchColumn(expected, names))
	}
	return evaluate(contract, actual, b)
}

func matchColumn(expected domain.ColumnContract, names []string) domain.ColumnMapping {
	m := domain.ColumnMapping{ExpectedName: expected.Name, Missing: true}
	// Prefer a literal name over case-insensitive alternatives.
	for _, name := range names {
		if name == expected.Name {
			m.ActualName, m.Confidence, m.Reason, m.Missing = name, 1, "exact_match", false
			return m
		}
	}
	var matches []string
	for _, name := range names {
		if strings.EqualFold(name, expected.Name) {
			matches = append(matches, name)
		}
	}
	confidence, reason := 1.0, "exact_match"
	if len(matches) == 0 {
		confidence, reason = 0.9, "alias_match"
		for _, name := range names {
			for _, alias := range expected.Aliases {
				if strings.EqualFold(name, alias) {
					matches = append(matches, name)
					break
				}
			}
		}
	}
	if len(matches) > 1 {
		m.Reason = "ambiguous_match"
		return m
	}
	if len(matches) == 1 {
		m.ActualName, m.Confidence, m.Reason, m.Missing = matches[0], confidence, reason, false
		return m
	}
	best := 0.0
	for _, name := range names {
		score := tokenSimilarity(tokenize(expected.Name), tokenize(name))
		if score > best {
			best, matches = score, []string{name}
		} else if score == best && score > 0 {
			matches = append(matches, name)
		}
	}
	if best >= 0.6 {
		if len(matches) > 1 {
			m.Reason = "ambiguous_match"
		} else {
			m.ActualName, m.Confidence, m.Reason, m.Missing = matches[0], best*0.8, "fuzzy_match", false
		}
	}
	return m
}

func tokenize(name string) []string {
	runes := []rune(name)
	var tokens []string
	var current strings.Builder
	flush := func() {
		if current.Len() > 0 {
			tokens = append(tokens, current.String())
			current.Reset()
		}
	}
	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			continue
		}
		if i > 0 && unicode.IsUpper(r) &&
			(unicode.IsLower(runes[i-1]) || unicode.IsDigit(runes[i-1]) ||
				(unicode.IsUpper(runes[i-1]) && i+1 < len(runes) && unicode.IsLower(runes[i+1]))) {
			flush()
		}
		current.WriteRune(unicode.ToLower(r))
	}
	flush()
	return tokens
}

func tokenSimilarity(a, b []string) float64 {
	left, right := map[string]bool{}, map[string]bool{}
	for _, token := range a {
		left[token] = true
	}
	for _, token := range b {
		right[token] = true
	}
	intersection := 0
	for token := range left {
		if right[token] {
			intersection++
		}
	}
	union := len(left) + len(right) - intersection
	if union == 0 {
		return 0
	}
	return float64(intersection) / float64(union)
}

// DetectDrift compares column statistics from two captured datasets.
func DetectDrift(prev, curr *domain.Dataset, mappings []domain.ColumnMapping) []domain.DriftWarning {
	var warnings []domain.DriftWarning
	prevIndex, currIndex := indexColumns(prev.Columns), indexColumns(curr.Columns)
	for _, m := range mappings {
		if m.Missing || m.ActualName == "" {
			continue
		}
		pc, ok1 := prevIndex[m.ExpectedName]
		cc, ok2 := currIndex[m.ActualName]
		if !ok1 || !ok2 {
			continue
		}
		prevNR, currNR := pc.NullRate(prev.RowCount), cc.NullRate(curr.RowCount)
		if delta := currNR - prevNR; delta > 0.1 {
			warnings = append(warnings, domain.DriftWarning{Column: m.ActualName, Kind: domain.DriftKindNullRateChange,
				Before: prevNR, After: currNR, Message: fmt.Sprintf("null rate increased by %.0f%%", delta*100)})
		}
		if pc.Type != domain.ColumnTypeUnknown && cc.Type != domain.ColumnTypeUnknown && pc.Type != cc.Type {
			warnings = append(warnings, domain.DriftWarning{Column: m.ActualName, Kind: domain.DriftKindTypeChange,
				Before: string(pc.Type), After: string(cc.Type), Message: "column type changed"})
		}
	}
	sort.Slice(warnings, func(i, j int) bool { return warnings[i].Column < warnings[j].Column })
	return warnings
}

func indexColumns(cols []domain.Column) map[string]domain.Column {
	idx := make(map[string]domain.Column, len(cols))
	for _, column := range cols {
		idx[column.Name] = column
	}
	return idx
}
