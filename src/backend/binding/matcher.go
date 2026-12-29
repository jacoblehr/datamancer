// Package binding matches incoming schemas to saved workflow contracts.
package binding

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
	"unicode"

	"datamancer/src/backend/domain"
)

// Match proposes mappings. Exact names and declared aliases may run without
// review; every fuzzy or ambiguous match requires a human decision.
func Match(contract domain.InputContract, actual *domain.Dataset) domain.InputBinding {
	return MatchUses(contract, actual, nil)
}

// MatchUses is Match for a run that may go on without a missing column that
// uses reports no step reads. Guessed matches still need review.
func MatchUses(contract domain.InputContract, actual *domain.Dataset, uses Uses) domain.InputBinding {
	b := domain.InputBinding{ContractID: contract.ID, DatasetID: actual.ID}
	names := make([]string, len(actual.Columns))
	for i, column := range actual.Columns {
		names[i] = column.Name
	}
	for _, expected := range contract.Schema {
		b.ColumnMappings = append(b.ColumnMappings, matchColumn(expected, names))
	}
	return evaluate(contract, actual, b, uses)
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

// Drift thresholds.
const (
	RowCountChangeRatio = 0.5 // ±50% rows
	nullRateIncreasePct = 10  // +10 percentage points
	MeanShiftStdDevs    = 3.0 // mean moved by more than 3 previous standard deviations
)

// CompareStats reports statistical changes between a workflow's previous and
// current canonical inputs. Warnings never block a run.
func CompareStats(prev, curr *domain.InputStats) []domain.DriftWarning {
	if prev == nil || curr == nil {
		return nil
	}
	var warnings []domain.DriftWarning
	if prev.Rows > 0 {
		ratio := float64(curr.Rows-prev.Rows) / float64(prev.Rows)
		if ratio > RowCountChangeRatio || ratio < -RowCountChangeRatio {
			warnings = append(warnings, domain.DriftWarning{Kind: domain.DriftKindRowCountChange, Before: prev.Rows, After: curr.Rows,
				Message: fmt.Sprintf("row count changed by %+.0f%% (%d → %d)", ratio*100, prev.Rows, curr.Rows)})
		}
	}
	before := map[string]domain.ColumnStats{}
	for _, c := range prev.Columns {
		before[c.Name] = c
	}
	seen := map[string]bool{}
	for _, c := range curr.Columns {
		seen[c.Name] = true
		p, ok := before[c.Name]
		if !ok {
			warnings = append(warnings, domain.DriftWarning{Column: c.Name, Kind: domain.DriftKindColumnAdded, Message: "new column"})
			continue
		}
		if p.Type != c.Type && p.Type != domain.ColumnTypeUnknown && c.Type != domain.ColumnTypeUnknown {
			warnings = append(warnings, domain.DriftWarning{Column: c.Name, Kind: domain.DriftKindTypeChange, Before: string(p.Type), After: string(c.Type),
				Message: fmt.Sprintf("type changed from %s to %s", p.Type, c.Type)})
		}
		prevRate, currRate := rate(p.Nulls, prev.Rows), rate(c.Nulls, curr.Rows)
		if nullRateIncreased(p.Nulls, prev.Rows, c.Nulls, curr.Rows) {
			warnings = append(warnings, domain.DriftWarning{Column: c.Name, Kind: domain.DriftKindNullRateChange, Before: prevRate, After: currRate,
				Message: fmt.Sprintf("null rate rose from %.0f%% to %.0f%%", prevRate*100, currRate*100)})
		}
		if p.Values != nil && c.Values != nil {
			known := map[string]bool{}
			for _, v := range p.Values {
				known[strings.TrimSpace(v)] = true
			}
			var added []string
			for _, v := range c.Values {
				if !known[strings.TrimSpace(v)] {
					added = append(added, v)
				}
			}
			if len(added) > 0 {
				warnings = append(warnings, domain.DriftWarning{Column: c.Name, Kind: domain.DriftKindNewEnumValues, After: added,
					Message: fmt.Sprintf("%d new value(s): %s", len(added), strings.Join(sample(added, 5), ", "))})
			}
		}
		if p.Mean != nil && c.Mean != nil && p.StdDev != nil && *p.StdDev > 0 {
			if shift := (*c.Mean - *p.Mean) / *p.StdDev; shift > MeanShiftStdDevs || shift < -MeanShiftStdDevs {
				warnings = append(warnings, domain.DriftWarning{Column: c.Name, Kind: domain.DriftKindDistributionChange, Before: *p.Mean, After: *c.Mean,
					Message: fmt.Sprintf("mean moved from %.4g to %.4g (%.1f standard deviations)", *p.Mean, *c.Mean, shift)})
			}
		}
	}
	for _, p := range prev.Columns {
		if !seen[p.Name] {
			warnings = append(warnings, domain.DriftWarning{Column: p.Name, Kind: domain.DriftKindColumnRemoved, Message: "column no longer present"})
		}
	}
	sort.SliceStable(warnings, func(i, j int) bool { return warnings[i].Column < warnings[j].Column })
	return warnings
}

// ApplyDriftPolicies drops warnings a contract's columns opted out of:
// "ignore" drops every warning for the column, "stats" drops new-value
// warnings (for free-text columns whose values are expected to change).
func ApplyDriftPolicies(warnings []domain.DriftWarning, contract *domain.InputContract) []domain.DriftWarning {
	if contract == nil {
		return warnings
	}
	policy := map[string]domain.DriftPolicy{}
	for _, column := range contract.Schema {
		policy[column.Name] = column.Drift
	}
	kept := warnings[:0:0]
	for _, w := range warnings {
		switch policy[w.Column] {
		case domain.DriftIgnore:
			continue
		case domain.DriftStats:
			if w.Kind == domain.DriftKindNewEnumValues {
				continue
			}
		}
		kept = append(kept, w)
	}
	return kept
}

// Compare the fractions exactly: 40% minus 30% in floating point can
// exceed 0.1 and incorrectly reject a run with strict drift checking.
func nullRateIncreased(beforeNulls, beforeRows, afterNulls, afterRows int64) bool {
	var before, after big.Rat
	if beforeRows != 0 {
		before.SetFrac64(beforeNulls, beforeRows)
	}
	if afterRows != 0 {
		after.SetFrac64(afterNulls, afterRows)
	}
	return after.Sub(&after, &before).Cmp(big.NewRat(nullRateIncreasePct, 100)) > 0
}

func rate(count, total int64) float64 {
	if total == 0 {
		return 0
	}
	return float64(count) / float64(total)
}

func sample(values []string, n int) []string {
	if len(values) > n {
		return values[:n]
	}
	return values
}

func indexColumns(cols []domain.Column) map[string]domain.Column {
	idx := make(map[string]domain.Column, len(cols))
	for _, column := range cols {
		idx[column.Name] = column
	}
	return idx
}
