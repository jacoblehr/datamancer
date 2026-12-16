// Package profiler builds dataset profiles: inferred types, patterns,
// distributions, statistics and data-quality issues. See summary.go for the
// two-layer design and the shared value definitions.
package profiler

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"datamancer/src/backend/domain"
)

// Profile profiles rows held in memory.
func Profile(ds *domain.Dataset) *domain.Profile {
	return Finish(ds.ID, int64(len(ds.Rows)), Summarize(ds), Duplicates(ds))
}

// Duplicates counts rows identical to an earlier row, comparing raw texts
// with nil distinct from any text.
func Duplicates(ds *domain.Dataset) int64 {
	seen := make(map[string]bool, len(ds.Rows))
	var dups int64
	for _, row := range ds.Rows {
		key := make([]*string, len(ds.Columns))
		for i, col := range ds.Columns {
			if v := row[col.Name]; v != nil {
				text := fmt.Sprint(v)
				key[i] = &text
			}
		}
		encoded, _ := json.Marshal(key)
		if seen[string(encoded)] {
			dups++
		}
		seen[string(encoded)] = true
	}
	return dups
}

// Finish builds a profile from exact column summaries.
func Finish(datasetID string, rows int64, summaries []ColumnSummary, duplicates int64) *domain.Profile {
	p := &domain.Profile{DatasetID: datasetID, TotalRows: rows, DuplicateRows: duplicates}
	p.ColumnProfiles = make([]domain.ColumnProfile, 0, len(summaries))
	p.Issues = []domain.Issue{}
	for i := range summaries {
		s := &summaries[i]
		cp := columnProfile(s, rows)
		p.ColumnProfiles = append(p.ColumnProfiles, cp)
		p.Issues = append(p.Issues, columnIssues(datasetID, s, cp, rows)...)
		if rows > 0 && s.Distinct == rows && s.Nulls == 0 {
			p.CandidateKeys = append(p.CandidateKeys, s.Name)
		}
	}
	if duplicates > 0 {
		p.Issues = append(p.Issues, domain.Issue{
			ID: issueID(datasetID, "", domain.IssueTypeDuplicateRows), DatasetID: datasetID,
			Type: domain.IssueTypeDuplicateRows, Severity: domain.IssueSeverityWarning,
			Message: fmt.Sprintf("%d duplicate rows detected", duplicates), AffectedRows: duplicates,
			SuggestedFix: &domain.SuggestedFix{Label: "Remove exact duplicate rows", Op: domain.OpDedupRows},
		})
	}
	return p
}

func issueID(datasetID, column string, t domain.IssueType) string {
	return datasetID + ":" + column + ":" + string(t)
}

func rate(count, total int64) float64 {
	if total == 0 {
		return 0
	}
	return float64(count) / float64(total)
}

// inferType picks the type covering at least 90% of non-empty values.
func inferType(s *ColumnSummary) domain.ColumnType {
	if s.NonEmpty == 0 {
		return domain.ColumnTypeUnknown
	}
	threshold := int64(float64(s.NonEmpty) * 0.9)
	switch {
	case s.Bools >= threshold:
		return domain.ColumnTypeBoolean
	case s.Integers >= threshold:
		return domain.ColumnTypeInteger
	case s.Floats+s.Integers >= threshold:
		return domain.ColumnTypeFloat
	case s.Dates >= threshold:
		return domain.ColumnTypeDate
	}
	return domain.ColumnTypeString
}

func patterns(s *ColumnSummary) []domain.DetectedPattern {
	var out []domain.DetectedPattern
	for _, p := range []struct {
		name  string
		count int64
	}{{"email", s.Emails}, {"url", s.URLs}, {"iso_date", s.ISODates}, {"iso_datetime", s.ISODateTimes}} {
		if c := rate(p.count, s.NonEmpty); c >= 0.5 {
			out = append(out, domain.DetectedPattern{Pattern: p.name, Coverage: c})
		}
	}
	return out
}

func columnProfile(s *ColumnSummary, rows int64) domain.ColumnProfile {
	cp := domain.ColumnProfile{
		Name:         s.Name,
		InferredType: inferType(s),
		NullRate:     rate(s.Nulls, rows),
		UniqueRate:   rate(s.Distinct, rows),
		Patterns:     patterns(s),
	}
	numeric := cp.InferredType == domain.ColumnTypeInteger || cp.InferredType == domain.ColumnTypeFloat
	switch {
	case cp.InferredType == domain.ColumnTypeString || cp.InferredType == domain.ColumnTypeBoolean:
		for _, v := range s.Top {
			cp.Distribution = append(cp.Distribution, domain.DistributionBin{Label: v.Value, Count: v.Count})
		}
	case cp.InferredType == domain.ColumnTypeDate:
		cp.Distribution = s.DateBins
	case s.Numbers > 0:
		cp.Distribution = numericBins(s)
	}
	if s.NonEmpty == 0 {
		return cp
	}
	if numeric {
		cp.Min, cp.Max = s.NumMin, s.NumMax
		for _, f := range []struct {
			dst **float64
			v   float64
		}{{&cp.Mean, s.NumMean}, {&cp.StdDev, s.NumStdDev}, {&cp.Median, s.Median},
			{&cp.Q1, s.Q1}, {&cp.Q3, s.Q3}, {&cp.P5, s.P5}, {&cp.P95, s.P95}} {
			v := f.v
			*f.dst = &v
		}
	} else {
		cp.Min, cp.Max = s.TextMin, s.TextMax
	}
	total := rows
	if total == 0 {
		total = s.NonEmpty
	}
	for i, v := range s.Top {
		if i == 10 {
			break
		}
		cp.TopValues = append(cp.TopValues, domain.TopValue{Value: v.Value, Count: v.Count, Pct: rate(v.Count, total)})
	}
	if cp.InferredType == domain.ColumnTypeString {
		cp.StringLengthStats = &domain.StringLengthStats{Min: s.LenMin, Max: s.LenMax, Avg: s.LenMean, P50: s.LenMedian}
	}
	return cp
}

func numericBins(s *ColumnSummary) []domain.DistributionBin {
	label := func(f float64) string { return strconv.FormatFloat(f, 'f', 2, 64) }
	if len(s.Histogram) == 1 {
		return []domain.DistributionBin{{Label: label(s.NumMin), Count: s.Histogram[0]}}
	}
	width := (s.NumMax - s.NumMin) / HistogramBuckets
	bins := make([]domain.DistributionBin, len(s.Histogram))
	for i, count := range s.Histogram {
		bins[i] = domain.DistributionBin{Label: label(s.NumMin + float64(i)*width), Count: count}
	}
	return bins
}

func columnIssues(datasetID string, s *ColumnSummary, cp domain.ColumnProfile, rows int64) []domain.Issue {
	var issues []domain.Issue
	add := func(t domain.IssueType, severity domain.IssueSeverity, message string, affected int64, samples []string, fix *domain.SuggestedFix) {
		issues = append(issues, domain.Issue{
			ID: issueID(datasetID, s.Name, t), DatasetID: datasetID, Column: s.Name, Type: t, Severity: severity,
			Message: message, AffectedRows: affected, SampleValues: samples, SuggestedFix: fix,
		})
	}
	fix := func(label string, op domain.TransformOp) *domain.SuggestedFix {
		return &domain.SuggestedFix{Label: label, ColumnName: s.Name, Op: op}
	}
	if cp.NullRate > 0.2 {
		severity := domain.IssueSeverityWarning
		if cp.NullRate >= 0.5 {
			severity = domain.IssueSeverityError
		}
		add(domain.IssueTypeHighNullRate, severity,
			fmt.Sprintf("%.0f%% of values in %q are null", cp.NullRate*100, s.Name), int64(math.Round(cp.NullRate*float64(rows))), nil, nil)
	}
	if coverage := rate(s.Emails, s.NonEmpty); coverage > 0 && coverage < 0.95 && s.BadEmails > 0 {
		add(domain.IssueTypeInvalidEmail, domain.IssueSeverityWarning,
			fmt.Sprintf("%d rows in %q contain invalid email addresses", s.BadEmails, s.Name), s.BadEmails, s.BadEmailSample,
			fix("Validate emails (flag invalid)", domain.OpValidateEmail))
	}
	if s.Whitespace > 0 {
		add(domain.IssueTypeLeadingTrailing, domain.IssueSeverityInfo,
			fmt.Sprintf("%d rows in %q have leading/trailing whitespace", s.Whitespace, s.Name), s.Whitespace, nil,
			fix("Trim whitespace", domain.OpTrim))
	}
	if cp.InferredType == domain.ColumnTypeString && cp.UniqueRate < 0.05 && s.Variants > 0 {
		add(domain.IssueTypeInconsistentEnum, domain.IssueSeverityWarning,
			fmt.Sprintf("%q has inconsistent capitalisation variants", s.Name), s.Variants, s.VariantSample,
			fix("Normalise to lowercase", domain.OpLowerCase))
	}
	formats := 0
	for _, count := range []int64{s.ISODates, s.SlashDates, s.DashDates} {
		if count > 0 {
			formats++
		}
	}
	if formats > 1 {
		add(domain.IssueTypeMixedDateFormats, domain.IssueSeverityWarning,
			fmt.Sprintf("%q contains dates in %d different formats", s.Name, formats), s.SlashDates+s.DashDates, nil,
			fix("Parse supported dates; review ambiguous values first", domain.OpParseDate))
	}
	if s.NonEmpty > 0 {
		threshold := float64(s.NonEmpty) * 0.05
		var present []string
		for name, count := range map[string]int64{"numeric": s.MixNumber, "date": s.MixDate, "boolean": s.MixBool, "string": s.MixOther} {
			if float64(count) >= threshold {
				present = append(present, name)
			}
		}
		sort.Strings(present)
		if len(present) >= 2 {
			add(domain.IssueTypeMixedTypes, domain.IssueSeverityWarning,
				fmt.Sprintf("%q contains values of multiple data types (%s)", s.Name, strings.Join(present, ", ")), 0, nil, nil)
		}
	}
	numeric := cp.InferredType == domain.ColumnTypeInteger || cp.InferredType == domain.ColumnTypeFloat
	if numeric && s.Outliers > 0 {
		add(domain.IssueTypeSuspiciousOutlier, domain.IssueSeverityInfo,
			fmt.Sprintf("%d value(s) in %q are statistical outliers (>3σ from the mean)", s.Outliers, s.Name), s.Outliers, s.OutlierSample, nil)
	}
	return issues
}
