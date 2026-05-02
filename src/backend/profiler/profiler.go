// Package profiler auto-profiles a Dataset, inferring column types,
// computing statistics, detecting patterns, and generating actionable Issues.
package profiler

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"refinery/src/backend/domain"

	"github.com/google/uuid"
)

var (
	reEmail    = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	reURL      = regexp.MustCompile(`^https?://[^\s]+$`)
	reDate1    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	reDate2    = regexp.MustCompile(`^\d{2}/\d{2}/\d{4}$`)
	reDate3    = regexp.MustCompile(`^\d{2}-\d{2}-\d{4}$`)
	reDate4    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}`)   // ISO datetime
	reDate5    = regexp.MustCompile(`^\d{4}/\d{2}/\d{2}$`)
	reDate6    = regexp.MustCompile(`^\d{1,2}/\d{1,2}/\d{2,4}$`)
)

// Profile analyses ds and returns a full Profile with per-column statistics and issues.
func Profile(ds *domain.Dataset) *domain.Profile {
	p := &domain.Profile{
		DatasetID: ds.ID,
	}

	p.ColumnProfiles = make([]domain.ColumnProfile, 0, len(ds.Columns))
	for _, col := range ds.Columns {
		cp := profileColumn(col, ds)
		p.ColumnProfiles = append(p.ColumnProfiles, cp)
	}

	p.Issues = detectIssues(ds, p.ColumnProfiles)
	p.DuplicateRows = countDuplicates(ds)

	// Candidate keys: columns where every value is unique and non-null.
	total := int64(len(ds.Rows))
	for _, col := range ds.Columns {
		if total > 0 && col.UniqueCount == total && col.NullCount == 0 {
			p.CandidateKeys = append(p.CandidateKeys, col.Name)
		}
	}

	return p
}

func profileColumn(col domain.Column, ds *domain.Dataset) domain.ColumnProfile {
	values := extractValues(col.Name, ds.Rows)
	nonNull := filterNulls(values)

	cp := domain.ColumnProfile{
		Name:         col.Name,
		InferredType: inferType(nonNull),
	}

	total := int64(len(ds.Rows))
	if total > 0 {
		cp.NullRate = float64(col.NullCount) / float64(total)
		cp.UniqueRate = float64(col.UniqueCount) / float64(total)
	}

	cp.Patterns = detectPatterns(nonNull)
	cp.Distribution = buildDistribution(nonNull, cp.InferredType)

	if len(nonNull) > 0 {
		cp.Min, cp.Max = minMax(nonNull, cp.InferredType)
		if cp.InferredType == domain.ColumnTypeFloat || cp.InferredType == domain.ColumnTypeInteger {
			m := mean(nonNull)
			cp.Mean = &m
			sd := stddev(nonNull)
			cp.StdDev = &sd
			med := median(nonNull)
			cp.Median = &med
			q1 := percentile(nonNull, 0.25)
			cp.Q1 = &q1
			q3 := percentile(nonNull, 0.75)
			cp.Q3 = &q3
			p5 := percentile(nonNull, 0.05)
			cp.P5 = &p5
			p95 := percentile(nonNull, 0.95)
			cp.P95 = &p95
		}
		cp.TopValues = buildTopValues(nonNull, len(ds.Rows))
		if cp.InferredType == domain.ColumnTypeString {
			cp.StringLengthStats = computeStringLengthStats(nonNull)
		}
	}

	return cp
}

func extractValues(colName string, rows []domain.Row) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		if v, ok := row[colName]; ok && v != nil {
			out = append(out, strings.TrimSpace(fmt.Sprint(v)))
		} else {
			out = append(out, "")
		}
	}
	return out
}

func filterNulls(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func inferType(values []string) domain.ColumnType {
	if len(values) == 0 {
		return domain.ColumnTypeUnknown
	}
	intCount, floatCount, boolCount, dateCount := 0, 0, 0, 0
	for _, v := range values {
		if _, err := strconv.ParseInt(v, 10, 64); err == nil {
			intCount++
			continue
		}
		if _, err := strconv.ParseFloat(v, 64); err == nil {
			floatCount++
			continue
		}
		lo := strings.ToLower(v)
		if lo == "true" || lo == "false" || lo == "yes" || lo == "no" || lo == "1" || lo == "0" {
			boolCount++
			continue
		}
		if reDate1.MatchString(v) || reDate2.MatchString(v) || reDate3.MatchString(v) ||
			reDate4.MatchString(v) || reDate5.MatchString(v) || reDate6.MatchString(v) {
			dateCount++
		}
	}
	n := len(values)
	threshold := int(float64(n) * 0.9)
	switch {
	case boolCount >= threshold:
		return domain.ColumnTypeBoolean
	case intCount >= threshold:
		return domain.ColumnTypeInteger
	case floatCount+intCount >= threshold:
		return domain.ColumnTypeFloat
	case dateCount >= threshold:
		return domain.ColumnTypeDate
	default:
		return domain.ColumnTypeString
	}
}

func detectPatterns(values []string) []domain.DetectedPattern {
	if len(values) == 0 {
		return nil
	}
	emailCount, urlCount, isoDateCount, isoDateTimeCount := 0, 0, 0, 0
	for _, v := range values {
		if reEmail.MatchString(v) {
			emailCount++
		}
		if reURL.MatchString(v) {
			urlCount++
		}
		if reDate1.MatchString(v) {
			isoDateCount++
		}
		if reDate4.MatchString(v) {
			isoDateTimeCount++
		}
	}
	n := float64(len(values))
	var patterns []domain.DetectedPattern
	if c := float64(emailCount) / n; c >= 0.5 {
		patterns = append(patterns, domain.DetectedPattern{Pattern: "email", Coverage: c})
	}
	if c := float64(urlCount) / n; c >= 0.5 {
		patterns = append(patterns, domain.DetectedPattern{Pattern: "url", Coverage: c})
	}
	if c := float64(isoDateCount) / n; c >= 0.5 {
		patterns = append(patterns, domain.DetectedPattern{Pattern: "iso_date", Coverage: c})
	}
	if c := float64(isoDateTimeCount) / n; c >= 0.5 {
		patterns = append(patterns, domain.DetectedPattern{Pattern: "iso_datetime", Coverage: c})
	}
	return patterns
}

func buildDistribution(values []string, t domain.ColumnType) []domain.DistributionBin {
	if len(values) == 0 {
		return nil
	}
	if t == domain.ColumnTypeString || t == domain.ColumnTypeBoolean {
		freq := make(map[string]int64)
		for _, v := range values {
			freq[v]++
		}
		type kv struct {
			k string
			v int64
		}
		pairs := make([]kv, 0, len(freq))
		for k, v := range freq {
			pairs = append(pairs, kv{k, v})
		}
		sort.Slice(pairs, func(i, j int) bool { return pairs[i].v > pairs[j].v })
		maxBins := 20
		if len(pairs) < maxBins {
			maxBins = len(pairs)
		}
		bins := make([]domain.DistributionBin, maxBins)
		for i := 0; i < maxBins; i++ {
			bins[i] = domain.DistributionBin{Label: pairs[i].k, Count: pairs[i].v}
		}
		return bins
	}
	if t == domain.ColumnTypeDate {
		return buildDateDistribution(values)
	}
	// Numeric histogram (10 equal-width bins)
	nums := make([]float64, 0, len(values))
	for _, v := range values {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			nums = append(nums, f)
		}
	}
	if len(nums) == 0 {
		return nil
	}
	minV, maxV := nums[0], nums[0]
	for _, f := range nums {
		if f < minV {
			minV = f
		}
		if f > maxV {
			maxV = f
		}
	}
	if minV == maxV {
		return []domain.DistributionBin{{Label: strconv.FormatFloat(minV, 'f', 2, 64), Count: int64(len(nums))}}
	}
	buckets := 10
	width := (maxV - minV) / float64(buckets)
	counts := make([]int64, buckets)
	for _, f := range nums {
		idx := int((f - minV) / width)
		if idx >= buckets {
			idx = buckets - 1
		}
		counts[idx]++
	}
	bins := make([]domain.DistributionBin, buckets)
	for i := range bins {
		lo := minV + float64(i)*width
		bins[i] = domain.DistributionBin{
			Label: strconv.FormatFloat(lo, 'f', 2, 64),
			Count: counts[i],
		}
	}
	return bins
}

// buildDateDistribution bins parsed ISO-date strings by an auto-chosen granularity.
// Daily for spans ≤ 90 days, monthly for ≤ 3 years, yearly otherwise.
func buildDateDistribution(values []string) []domain.DistributionBin {
	type parsed struct{ t time.Time }
	dates := make([]parsed, 0, len(values))
	for _, v := range values {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			t, err = time.Parse(time.RFC3339, v)
		}
		if err == nil {
			dates = append(dates, parsed{t})
		}
	}
	if len(dates) == 0 {
		return nil
	}
	minT, maxT := dates[0].t, dates[0].t
	for _, d := range dates {
		if d.t.Before(minT) {
			minT = d.t
		}
		if d.t.After(maxT) {
			maxT = d.t
		}
	}
	span := maxT.Sub(minT)
	const day = 24 * time.Hour
	freq := make(map[string]int64, len(dates))
	switch {
	case span <= 90*day:
		for _, d := range dates {
			freq[d.t.Format("2006-01-02")]++
		}
	case span <= 3*365*day:
		for _, d := range dates {
			freq[d.t.Format("2006-01")]++
		}
	default:
		for _, d := range dates {
			freq[d.t.Format("2006")]++
		}
	}
	type kv struct {
		k string
		v int64
	}
	pairs := make([]kv, 0, len(freq))
	for k, v := range freq {
		pairs = append(pairs, kv{k, v})
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].k < pairs[j].k })
	bins := make([]domain.DistributionBin, len(pairs))
	for i, p := range pairs {
		bins[i] = domain.DistributionBin{Label: p.k, Count: p.v}
	}
	return bins
}

func minMax(values []string, t domain.ColumnType) (interface{}, interface{}) {
	if t == domain.ColumnTypeInteger || t == domain.ColumnTypeFloat {
		var mn, mx float64
		first := true
		for _, v := range values {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				continue
			}
			if first || f < mn {
				mn = f
			}
			if first || f > mx {
				mx = f
			}
			first = false
		}
		return mn, mx
	}
	sorted := make([]string, len(values))
	copy(sorted, values)
	sort.Strings(sorted)
	return sorted[0], sorted[len(sorted)-1]
}

func mean(values []string) float64 {
	sum, n := 0.0, 0
	for _, v := range values {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			sum += f
			n++
		}
	}
	if n == 0 {
		return math.NaN()
	}
	return sum / float64(n)
}

func median(values []string) float64 {
	nums := parseFloats(values)
	if len(nums) == 0 {
		return math.NaN()
	}
	sorted := make([]float64, len(nums))
	copy(sorted, nums)
	sort.Float64s(sorted)
	n := len(sorted)
	if n%2 == 0 {
		return (sorted[n/2-1] + sorted[n/2]) / 2
	}
	return sorted[n/2]
}

func parseFloats(values []string) []float64 {
	out := make([]float64, 0, len(values))
	for _, v := range values {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			out = append(out, f)
		}
	}
	return out
}

// percentile returns the p-th percentile (0 <= p <= 1) using linear interpolation.
func percentile(values []string, p float64) float64 {
	nums := parseFloats(values)
	if len(nums) == 0 {
		return math.NaN()
	}
	sorted := make([]float64, len(nums))
	copy(sorted, nums)
	sort.Float64s(sorted)
	n := len(sorted)
	if n == 1 {
		return sorted[0]
	}
	idx := p * float64(n-1)
	lo := int(idx)
	hi := lo + 1
	if hi >= n {
		return sorted[n-1]
	}
	frac := idx - float64(lo)
	return sorted[lo] + frac*(sorted[hi]-sorted[lo])
}

// buildTopValues returns the top-N most frequent values with their counts and percentages.
func buildTopValues(values []string, totalRows int) []domain.TopValue {
	const maxTop = 10
	if len(values) == 0 {
		return nil
	}
	freq := make(map[string]int64, len(values))
	for _, v := range values {
		freq[v]++
	}
	type kv struct {
		k string
		v int64
	}
	pairs := make([]kv, 0, len(freq))
	for k, v := range freq {
		pairs = append(pairs, kv{k, v})
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].v > pairs[j].v })
	n := maxTop
	if len(pairs) < n {
		n = len(pairs)
	}
	total := float64(totalRows)
	if total == 0 {
		total = float64(len(values))
	}
	out := make([]domain.TopValue, n)
	for i := 0; i < n; i++ {
		out[i] = domain.TopValue{
			Value: pairs[i].k,
			Count: pairs[i].v,
			Pct:   float64(pairs[i].v) / total,
		}
	}
	return out
}

// computeStringLengthStats computes min/max/avg/p50 rune-length for string columns.
func computeStringLengthStats(values []string) *domain.StringLengthStats {
	if len(values) == 0 {
		return nil
	}
	lengths := make([]int, len(values))
	sum := 0
	mn, mx := math.MaxInt32, 0
	for i, v := range values {
		l := len([]rune(v))
		lengths[i] = l
		sum += l
		if l < mn {
			mn = l
		}
		if l > mx {
			mx = l
		}
	}
	sort.Ints(lengths)
	n := len(lengths)
	var p50 int
	if n%2 == 0 {
		p50 = (lengths[n/2-1] + lengths[n/2]) / 2
	} else {
		p50 = lengths[n/2]
	}
	return &domain.StringLengthStats{
		Min: mn,
		Max: mx,
		Avg: float64(sum) / float64(n),
		P50: p50,
	}
}

func countDuplicates(ds *domain.Dataset) int64 {
	seen := make(map[string]struct{}, len(ds.Rows))
	var dups int64
	for _, row := range ds.Rows {
		key := rowKey(row)
		if _, ok := seen[key]; ok {
			dups++
		} else {
			seen[key] = struct{}{}
		}
	}
	return dups
}

func rowKey(row domain.Row) string {
	var sb strings.Builder
	keys := make([]string, 0, len(row))
	for k := range row {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		sb.WriteString(k)
		sb.WriteByte('=')
		sb.WriteString(fmt.Sprint(row[k]))
		sb.WriteByte(';')
	}
	return sb.String()
}

func detectIssues(ds *domain.Dataset, profiles []domain.ColumnProfile) []domain.Issue {
	var issues []domain.Issue

	for _, cp := range profiles {
		if cp.NullRate > 0.2 {
			issues = append(issues, domain.Issue{
				ID:           uuid.New().String(),
				DatasetID:    ds.ID,
				Column:       cp.Name,
				Type:         domain.IssueTypeHighNullRate,
				Severity:     issueSeverityFromNullRate(cp.NullRate),
				Message:      fmt.Sprintf("%.0f%% of values in %q are null", cp.NullRate*100, cp.Name),
				AffectedRows: nullCount(cp.NullRate, int64(len(ds.Rows))),
			})
		}

		// Email pattern but some rows are invalid
		hasEmail := patternCoverage(cp, "email") > 0
		if hasEmail && patternCoverage(cp, "email") < 0.95 {
			badEmails := collectBadEmails(cp.Name, ds.Rows)
			if len(badEmails) > 0 {
				issues = append(issues, domain.Issue{
					ID:           uuid.New().String(),
					DatasetID:    ds.ID,
					Column:       cp.Name,
					Type:         domain.IssueTypeInvalidEmail,
					Severity:     domain.IssueSeverityWarning,
					Message:      fmt.Sprintf("%d rows in %q contain invalid email addresses", len(badEmails), cp.Name),
					AffectedRows: int64(len(badEmails)),
					SampleValues: sample(badEmails, 5),
					SuggestedFix: &domain.SuggestedFix{
						Label:      "Validate emails (flag invalid)",
						ColumnName: cp.Name,
						Op:         domain.OpValidateEmail,
					},
				})
			}
		}

		// Whitespace issues
		if ws := detectWhitespace(cp.Name, ds.Rows); ws > 0 {
			issues = append(issues, domain.Issue{
				ID:           uuid.New().String(),
				DatasetID:    ds.ID,
				Column:       cp.Name,
				Type:         domain.IssueTypeLeadingTrailing,
				Severity:     domain.IssueSeverityInfo,
				Message:      fmt.Sprintf("%d rows in %q have leading/trailing whitespace", ws, cp.Name),
				AffectedRows: ws,
				SuggestedFix: &domain.SuggestedFix{
					Label:      "Trim whitespace",
					ColumnName: cp.Name,
					Op:         domain.OpTrim,
				},
			})
		}

		// Inconsistent enum (low-cardinality string with case variants)
		if cp.InferredType == domain.ColumnTypeString && cp.UniqueRate < 0.05 {
			if variants := detectEnumVariants(cp.Name, ds.Rows); len(variants) > 0 {
				issues = append(issues, domain.Issue{
					ID:           uuid.New().String(),
					DatasetID:    ds.ID,
					Column:       cp.Name,
					Type:         domain.IssueTypeInconsistentEnum,
					Severity:     domain.IssueSeverityWarning,
					Message:      fmt.Sprintf("%q has inconsistent capitalisation variants", cp.Name),
					AffectedRows: int64(len(variants)),
					SampleValues: variants,
					SuggestedFix: &domain.SuggestedFix{
						Label:      "Normalise to lowercase",
						ColumnName: cp.Name,
						Op:         domain.OpLowerCase,
					},
				})
			}
		}

		// Pre-extract non-null values for remaining checks.
		colNonNull := filterNulls(extractValues(cp.Name, ds.Rows))

		// Mixed date formats: dates in the column span more than one format.
		if len(colNonNull) > 0 {
			d1 := countRegexMatches(colNonNull, reDate1)
			d2 := countRegexMatches(colNonNull, reDate2)
			d3 := countRegexMatches(colNonNull, reDate3)
			fmtCount := 0
			if d1 > 0 {
				fmtCount++
			}
			if d2 > 0 {
				fmtCount++
			}
			if d3 > 0 {
				fmtCount++
			}
			if fmtCount > 1 {
				issues = append(issues, domain.Issue{
					ID:           uuid.New().String(),
					DatasetID:    ds.ID,
					Column:       cp.Name,
					Type:         domain.IssueTypeMixedDateFormats,
					Severity:     domain.IssueSeverityWarning,
					Message:      fmt.Sprintf("%q contains dates in %d different formats", cp.Name, fmtCount),
					AffectedRows: int64(d2 + d3),
				})
			}
		}

		// Mixed types: significant presence of multiple type categories.
		if len(colNonNull) > 0 {
			if hasMixed, detail := isMixedType(colNonNull); hasMixed {
				issues = append(issues, domain.Issue{
					ID:        uuid.New().String(),
					DatasetID: ds.ID,
					Column:    cp.Name,
					Type:      domain.IssueTypeMixedTypes,
					Severity:  domain.IssueSeverityWarning,
					Message:   fmt.Sprintf("%q contains values of multiple data types (%s)", cp.Name, detail),
				})
			}
		}

		// Suspicious outliers for numeric columns (±3σ from mean).
		if (cp.InferredType == domain.ColumnTypeInteger || cp.InferredType == domain.ColumnTypeFloat) && cp.Mean != nil {
			sd := stddev(colNonNull)
			if sd > 0 {
				outliers := collectOutliers(cp.Name, ds.Rows, *cp.Mean, sd)
				if len(outliers) > 0 {
					issues = append(issues, domain.Issue{
						ID:           uuid.New().String(),
						DatasetID:    ds.ID,
						Column:       cp.Name,
						Type:         domain.IssueTypeSuspiciousOutlier,
						Severity:     domain.IssueSeverityInfo,
						Message:      fmt.Sprintf("%d value(s) in %q are statistical outliers (>3σ from the mean)", len(outliers), cp.Name),
						AffectedRows: int64(len(outliers)),
						SampleValues: sample(outliers, 5),
					})
				}
			}
		}
	}

	// Dataset-level: duplicates
	dups := countDuplicates(ds)
	if dups > 0 {
		issues = append(issues, domain.Issue{
			ID:           uuid.New().String(),
			DatasetID:    ds.ID,
			Type:         domain.IssueTypeDuplicateRows,
			Severity:     domain.IssueSeverityWarning,
			Message:      fmt.Sprintf("%d duplicate rows detected", dups),
			AffectedRows: dups,
		})
	}

	return issues
}

// patternCoverage returns the coverage of a named pattern in the profile, or 0.
func patternCoverage(cp domain.ColumnProfile, name string) float64 {
	for _, p := range cp.Patterns {
		if p.Pattern == name {
			return p.Coverage
		}
	}
	return 0
}

func issueSeverityFromNullRate(rate float64) domain.IssueSeverity {
	if rate >= 0.5 {
		return domain.IssueSeverityError
	}
	if rate >= 0.2 {
		return domain.IssueSeverityWarning
	}
	return domain.IssueSeverityInfo
}

func nullCount(rate float64, total int64) int64 {
	return int64(math.Round(rate * float64(total)))
}

func collectBadEmails(col string, rows []domain.Row) []string {
	var bad []string
	for _, row := range rows {
		v := fmt.Sprint(row[col])
		if v != "" && v != "<nil>" && !reEmail.MatchString(v) {
			bad = append(bad, v)
		}
	}
	return bad
}

func detectWhitespace(col string, rows []domain.Row) int64 {
	var count int64
	for _, row := range rows {
		v := fmt.Sprint(row[col])
		if v != "" && v != "<nil>" && (strings.HasPrefix(v, " ") || strings.HasSuffix(v, " ")) {
			count++
		}
	}
	return count
}

func detectEnumVariants(col string, rows []domain.Row) []string {
	seen := make(map[string][]string) // lowercase key → list of raw values
	for _, row := range rows {
		v := fmt.Sprint(row[col])
		if v != "" {
			key := strings.ToLower(strings.TrimSpace(v))
			seen[key] = appendUnique(seen[key], v)
		}
	}
	var variants []string
	for _, raws := range seen {
		if len(raws) > 1 {
			variants = append(variants, raws...)
		}
	}
	return sample(variants, 10)
}

func appendUnique(slice []string, s string) []string {
	for _, v := range slice {
		if v == s {
			return slice
		}
	}
	return append(slice, s)
}

func sample(values []string, n int) []string {
	if len(values) <= n {
		return values
	}
	return values[:n]
}

// countRegexMatches counts how many values in the slice match re.
func countRegexMatches(values []string, re *regexp.Regexp) int {
	count := 0
	for _, v := range values {
		if re.MatchString(v) {
			count++
		}
	}
	return count
}

// isMixedType returns true when values contain 2+ major type categories
// (numeric, date, boolean, string) each representing ≥5% of values.
func isMixedType(values []string) (bool, string) {
	if len(values) == 0 {
		return false, ""
	}
	counts := map[string]int{"numeric": 0, "date": 0, "boolean": 0, "string": 0}
	for _, v := range values {
		switch {
		case isNumericStr(v):
			counts["numeric"]++
		case isDateStr(v):
			counts["date"]++
		case isBoolStr(v):
			counts["boolean"]++
		default:
			counts["string"]++
		}
	}
	threshold := float64(len(values)) * 0.05
	var present []string
	for t, c := range counts {
		if float64(c) >= threshold {
			present = append(present, t)
		}
	}
	sort.Strings(present)
	return len(present) >= 2, strings.Join(present, ", ")
}

func isNumericStr(v string) bool {
	_, err := strconv.ParseFloat(v, 64)
	return err == nil
}

func isDateStr(v string) bool {
	return reDate1.MatchString(v) || reDate2.MatchString(v) || reDate3.MatchString(v)
}

func isBoolStr(v string) bool {
	lo := strings.ToLower(v)
	return lo == "true" || lo == "false" || lo == "yes" || lo == "no" || lo == "1" || lo == "0"
}

// stddev computes the population standard deviation of numeric values.
func stddev(values []string) float64 {
	nums := make([]float64, 0, len(values))
	for _, v := range values {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			nums = append(nums, f)
		}
	}
	if len(nums) < 2 {
		return 0
	}
	m := 0.0
	for _, f := range nums {
		m += f
	}
	m /= float64(len(nums))
	var variance float64
	for _, f := range nums {
		d := f - m
		variance += d * d
	}
	return math.Sqrt(variance / float64(len(nums)))
}

// collectOutliers returns string values more than 3σ from the mean.
func collectOutliers(col string, rows []domain.Row, m, sd float64) []string {
	limit := sd * 3
	var out []string
	for _, row := range rows {
		v := fmt.Sprint(row[col])
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			if math.Abs(f-m) > limit {
				out = append(out, v)
			}
		}
	}
	return out
}
