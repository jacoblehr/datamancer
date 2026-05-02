package binding
// Package binding matches a new input file's schema to a saved Workflow InputContract.
package binding

import (
	"fmt"
	"sort"
	"strings"

	"refinery/src/backend/domain"
)

// Match computes an InputBinding between a contract and an actual dataset's columns.
func Match(contract domain.InputContract, actual *domain.Dataset) domain.InputBinding {
	binding := domain.InputBinding{
		ContractID: contract.ID,
	}

	actualNames := make([]string, len(actual.Columns))
	for i, c := range actual.Columns {
		actualNames[i] = c.Name
	}

	mappings := make([]domain.ColumnMapping, 0, len(contract.Schema))
	totalScore := 0.0

	for _, expected := range contract.Schema {
		m := matchColumn(expected, actualNames)
		mappings = append(mappings, m)
		totalScore += m.Confidence
	}

	if len(mappings) > 0 {
		binding.Confidence = totalScore / float64(len(mappings))
	}

	binding.ColumnMappings = mappings
	binding.Status = computeStatus(mappings, contract, binding.Confidence)
	return binding
}

func matchColumn(expected domain.ColumnContract, actualNames []string) domain.ColumnMapping {
	m := domain.ColumnMapping{
		ExpectedName: expected.Name,
		Missing:      true,
	}

	// 1. Exact name match
	for _, a := range actualNames {
		if strings.EqualFold(a, expected.Name) {
			m.ActualName = a
			m.Confidence = 1.0
			m.Reason = "exact_match"
			m.Missing = false
			return m
		}
	}

	// 2. Alias match
	for _, alias := range expected.Aliases {
		for _, a := range actualNames {
			if strings.EqualFold(a, alias) {
				m.ActualName = a
				m.Confidence = 0.9
				m.Reason = "alias_match"
				m.Missing = false
				return m
			}
		}
	}

	// 3. Token-based fuzzy match
	expTokens := tokenize(expected.Name)
	best := 0.0
	bestName := ""
	for _, a := range actualNames {
		score := tokenSimilarity(expTokens, tokenize(a))
		if score > best {
			best = score
			bestName = a
		}
	}
	if best >= 0.6 {
		m.ActualName = bestName
		m.Confidence = best * 0.8 // penalise fuzzy
		m.Reason = "fuzzy_match"
		m.Missing = false
		return m
	}

	// No match found
	if expected.Required {
		m.Confidence = 0
	} else {
		m.Confidence = 0.5 // optional column missing is non-blocking
	}
	return m
}

func tokenize(name string) []string {
	name = strings.ToLower(name)
	// Split on non-alphanumeric and camelCase boundaries
	var tokens []string
	var cur strings.Builder
	for i, r := range name {
		if r == '_' || r == '-' || r == ' ' || r == '.' {
			if cur.Len() > 0 {
				tokens = append(tokens, cur.String())
				cur.Reset()
			}
		} else if i > 0 && r >= 'A' && r <= 'Z' {
			// camelCase boundary
			if cur.Len() > 0 {
				tokens = append(tokens, strings.ToLower(cur.String()))
				cur.Reset()
			}
			cur.WriteRune(r)
		} else {
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

func tokenSimilarity(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	setA := make(map[string]struct{}, len(a))
	for _, t := range a {
		setA[t] = struct{}{}
	}
	matches := 0
	for _, t := range b {
		if _, ok := setA[t]; ok {
			matches++
		}
	}
	// Jaccard-like
	union := len(a) + len(b) - matches
	if union == 0 {
		return 0
	}
	return float64(matches) / float64(union)
}

func computeStatus(mappings []domain.ColumnMapping, contract domain.InputContract, confidence float64) domain.BindingStatus {
	// Check for any required-but-missing columns
	requiredMissing := 0
	for _, m := range mappings {
		if m.Missing {
			for _, cc := range contract.Schema {
				if cc.Name == m.ExpectedName && cc.Required {
					requiredMissing++
				}
			}
		}
	}

	if requiredMissing > 0 {
		return domain.BindingStatusBlocked
	}
	if confidence < 0.8 {
		return domain.BindingStatusNeedsReview
	}
	return domain.BindingStatusReady
}

// DetectDrift compares a current dataset profile against a previous binding profile,
// returning any statistical drift that should be surfaced to the user.
func DetectDrift(prev, curr *domain.Dataset, mappings []domain.ColumnMapping) []domain.DriftWarning {
	var warnings []domain.DriftWarning

	prevIndex := indexColumns(prev.Columns)
	currIndex := indexColumns(curr.Columns)

	for _, m := range mappings {
		if m.Missing || m.ActualName == "" {
			continue
		}
		pc, ok1 := prevIndex[m.ExpectedName]
		cc, ok2 := currIndex[m.ActualName]
		if !ok1 || !ok2 {
			continue
		}

		// Null rate drift
		prevNR := pc.NullRate(prev.RowCount)
		currNR := cc.NullRate(curr.RowCount)
		if delta := currNR - prevNR; delta > 0.1 {
			warnings = append(warnings, domain.DriftWarning{
				Column:  m.ActualName,
				Kind:    domain.DriftKindNullRateChange,
				Before:  prevNR,
				After:   currNR,
				Message: fmt.Sprintf("null rate increased by %.0f%%", delta*100),
			})
		}

		// Type change
		if pc.Type != domain.ColumnTypeUnknown && cc.Type != domain.ColumnTypeUnknown && pc.Type != cc.Type {
			warnings = append(warnings, domain.DriftWarning{
				Column:  m.ActualName,
				Kind:    domain.DriftKindTypeChange,
				Before:  string(pc.Type),
				After:   string(cc.Type),
				Message: "column type changed",
			})
		}
	}

	sort.Slice(warnings, func(i, j int) bool {
		return warnings[i].Column < warnings[j].Column
	})
	return warnings
}

func indexColumns(cols []domain.Column) map[string]domain.Column {
	idx := make(map[string]domain.Column, len(cols))
	for _, c := range cols {
		idx[c.Name] = c
	}
	return idx
}
