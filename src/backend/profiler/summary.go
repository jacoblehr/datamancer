package profiler

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/transform"
)

// Profiling has two layers:
//
//  1. A ColumnSummary of exact aggregates per column. Summarize computes it
//     in Go for datasets held as rows; duckdb.ProfileSummaries computes the
//     same definitions in SQL over a whole snapshot.
//  2. Finish turns summaries into a Profile (inferred types, patterns,
//     distributions, issues). It is shared, so both engines produce the same
//     profile from the same summaries.
//
// Definitions, shared by both engines (patterns are RE2, valid in Go and DuckDB):
//   - raw text: fmt.Sprint of a non-nil value; nil values are nulls.
//   - value: raw text trimmed with strings.TrimSpace; "" counts as empty.
//   - number: a value matching transform.NumberPattern that parses finitely.
//   - integer: a value matching IntegerPattern that fits in int64.

// Value classification patterns.
const (
	IntegerPattern = `^[+-]?[0-9]+$`
	EmailPattern   = `^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`
	URLPattern     = `^https?://[^\s]+$`
	ISODatePattern = `^\d{4}-\d{2}-\d{2}$`
	SlashDate      = `^\d{2}/\d{2}/\d{4}$`
	DashDate       = `^\d{2}-\d{2}-\d{4}$`
	ISODateTime    = `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}`
	YMDSlashDate   = `^\d{4}/\d{2}/\d{2}$`
	ShortDate      = `^\d{1,2}/\d{1,2}/\d{2,4}$`
	// RFC3339Date marks date-times whose calendar date (first 10 characters)
	// feeds the date distribution.
	RFC3339Date = `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$`
)

// BoolWords are the boolean spellings (compared lowercased).
var BoolWords = []string{"true", "false", "yes", "no", "1", "0"}

var (
	reInteger   = regexp.MustCompile(IntegerPattern)
	reNumber    = regexp.MustCompile(transform.NumberPattern)
	reEmail     = regexp.MustCompile(EmailPattern)
	reURL       = regexp.MustCompile(URLPattern)
	reISODate   = regexp.MustCompile(ISODatePattern)
	reSlash     = regexp.MustCompile(SlashDate)
	reDash      = regexp.MustCompile(DashDate)
	reDateTime  = regexp.MustCompile(ISODateTime)
	reYMDSlash  = regexp.MustCompile(YMDSlashDate)
	reShort     = regexp.MustCompile(ShortDate)
	reRFC3339   = regexp.MustCompile(RFC3339Date)
	boolWordSet = map[string]bool{}
)

func init() {
	for _, w := range BoolWords {
		boolWordSet[w] = true
	}
}

// Limits on summary lists.
const (
	TopValueLimit    = 20 // most frequent values kept (distribution uses 20, TopValues 10)
	SampleLimit      = 5  // sample values for invalid emails and outliers
	VariantLimit     = 10 // sample values for case variants
	HistogramBuckets = 10
)

// ValueCount is a value with its frequency.
type ValueCount struct {
	Value string
	Count int64
}

// ColumnSummary holds the exact aggregates Finish needs for one column.
type ColumnSummary struct {
	Name     string
	Nulls    int64 // nil values
	Distinct int64 // distinct raw texts among non-nil values
	NonEmpty int64 // values with non-empty trimmed text

	// Type classes, first match in this order: integer, number, bool, date.
	Integers, Floats, Bools, Dates int64
	// Pattern matches among non-empty values.
	Emails, URLs, ISODates, ISODateTimes, SlashDates, DashDates int64
	// Mixed-type categories, first match: number, date (ISO/slash/dash), bool, other.
	MixNumber, MixDate, MixBool, MixOther int64

	// Numeric statistics over number values (Numbers > 0).
	Numbers                   int64
	NumMin, NumMax            float64
	NumMean, NumStdDev        float64 // population standard deviation
	P5, Q1, Median, Q3, P95   float64 // linear interpolation (R-7)
	Histogram                 []int64 // HistogramBuckets equal-width bins; one bin if min == max
	TextMin, TextMax          string  // bytewise, over non-empty values
	Top                       []ValueCount
	LenMin, LenMax, LenMedian int     // rune lengths of non-empty values; median of the two middle values truncated
	LenMean                   float64 //
	DateBins                  []domain.DistributionBin
	BadEmails, Whitespace     int64
	BadEmailSample            []string
	Variants                  int64 // raw values in case-variant groups
	VariantSample             []string
	Outliers                  int64 // numbers more than 3 standard deviations from the mean
	OutlierSample             []string
}

// Classification of a single trimmed, non-empty value.

func isInteger(v string) bool {
	if !reInteger.MatchString(v) {
		return false
	}
	_, err := strconv.ParseInt(v, 10, 64)
	return err == nil
}

// ParseNumber returns v's value if it is a number (finite NumberPattern value).
func ParseNumber(v string) (float64, bool) {
	if !reNumber.MatchString(v) {
		return 0, false
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func isBool(v string) bool { return boolWordSet[strings.ToLower(v)] }

func isTypedDate(v string) bool {
	return reISODate.MatchString(v) || reSlash.MatchString(v) || reDash.MatchString(v) ||
		reDateTime.MatchString(v) || reYMDSlash.MatchString(v) || reShort.MatchString(v)
}

// calendarDate returns the date used for date distributions: ISO dates and
// RFC 3339 date-times, by their first 10 characters if that is a real date.
func calendarDate(v string) (time.Time, bool) {
	if !reISODate.MatchString(v) && !reRFC3339.MatchString(v) {
		return time.Time{}, false
	}
	t, err := time.Parse("2006-01-02", v[:10])
	return t, err == nil
}

// DateBinLayout chooses daily, monthly or yearly bins from the span in days.
func DateBinLayout(spanDays int) string {
	switch {
	case spanDays <= 90:
		return "2006-01-02"
	case spanDays <= 3*365:
		return "2006-01"
	default:
		return "2006"
	}
}

// Summarize computes column summaries for rows held in memory.
func Summarize(ds *domain.Dataset) []ColumnSummary {
	summaries := make([]ColumnSummary, 0, len(ds.Columns))
	for _, col := range ds.Columns {
		summaries = append(summaries, summarizeColumn(col.Name, ds.Rows))
	}
	return summaries
}

func summarizeColumn(name string, rows []domain.Row) ColumnSummary {
	s := ColumnSummary{Name: name}
	distinct := map[string]bool{}
	freq := map[string]int64{}
	variantGroups := map[string]map[string]int64{} // lower(value) → raw → count
	var numbers []float64
	var lengths []int
	var dates []time.Time
	var numberRows []numberedValue
	for _, row := range rows {
		v := row[name]
		if v == nil {
			s.Nulls++
			continue
		}
		raw := fmt.Sprint(v)
		distinct[raw] = true
		value := strings.TrimSpace(raw)
		if raw != value {
			s.Whitespace++
		}
		if value == "" {
			continue
		}
		s.NonEmpty++
		freq[value]++
		key := strings.ToLower(value)
		if variantGroups[key] == nil {
			variantGroups[key] = map[string]int64{}
		}
		variantGroups[key][raw]++
		lengths = append(lengths, utf8.RuneCountInString(value))
		if s.TextMin == "" || value < s.TextMin {
			s.TextMin = value
		}
		if value > s.TextMax {
			s.TextMax = value
		}

		f, isNumber := s.countFormats(raw, value)
		if isNumber {
			numbers = append(numbers, f)
			numberRows = append(numberRows, numberedValue{raw: raw, f: f})
		}
		if t, ok := calendarDate(value); ok {
			dates = append(dates, t)
		}
	}
	s.Distinct = int64(len(distinct))
	s.Top = topValues(freq)

	s.addLengthStats(lengths)
	s.addNumberStats(numbers, numberRows)

	s.DateBins = dateBins(dates)
	s.Variants, s.VariantSample = variants(variantGroups)
	return s
}

// numberedValue is a numeric cell with its original text, for outlier samples.
type numberedValue struct {
	raw string
	f   float64
}

// countFormats tallies which formats a non-empty cell matches (types, mixed
// content, emails, URLs and date shapes) and returns its parsed number.
func (s *ColumnSummary) countFormats(raw, value string) (float64, bool) {
	f, isNumber := ParseNumber(value)
	switch {
	case isInteger(value):
		s.Integers++
	case isNumber:
		s.Floats++
	case isBool(value):
		s.Bools++
	case isTypedDate(value):
		s.Dates++
	}
	isDate := reISODate.MatchString(value) || reSlash.MatchString(value) || reDash.MatchString(value)
	switch {
	case isNumber:
		s.MixNumber++
	case isDate:
		s.MixDate++
	case isBool(value):
		s.MixBool++
	default:
		s.MixOther++
	}
	if reEmail.MatchString(value) {
		s.Emails++
	} else {
		s.BadEmails++
		if len(s.BadEmailSample) < SampleLimit {
			s.BadEmailSample = append(s.BadEmailSample, raw)
		}
	}
	if reURL.MatchString(value) {
		s.URLs++
	}
	if reISODate.MatchString(value) {
		s.ISODates++
	}
	if reDateTime.MatchString(value) {
		s.ISODateTimes++
	}
	if reSlash.MatchString(value) {
		s.SlashDates++
	}
	if reDash.MatchString(value) {
		s.DashDates++
	}
	return f, isNumber
}

func (s *ColumnSummary) addLengthStats(lengths []int) {
	if n := len(lengths); n > 0 {
		sort.Ints(lengths)
		sum := 0
		for _, l := range lengths {
			sum += l
		}
		s.LenMin, s.LenMax, s.LenMean = lengths[0], lengths[n-1], float64(sum)/float64(n)
		if n%2 == 0 {
			s.LenMedian = (lengths[n/2-1] + lengths[n/2]) / 2
		} else {
			s.LenMedian = lengths[n/2]
		}
	}
}

func (s *ColumnSummary) addNumberStats(numbers []float64, numberRows []numberedValue) {
	if n := len(numbers); n > 0 {
		s.Numbers = int64(n)
		sorted := append([]float64(nil), numbers...)
		sort.Float64s(sorted)
		s.NumMin, s.NumMax = sorted[0], sorted[n-1]
		sum := 0.0
		for _, f := range numbers {
			sum += f
		}
		s.NumMean = sum / float64(n)
		variance := 0.0
		for _, f := range numbers {
			variance += (f - s.NumMean) * (f - s.NumMean)
		}
		s.NumStdDev = math.Sqrt(variance / float64(n))
		s.P5, s.Q1, s.Median = quantile(sorted, 0.05), quantile(sorted, 0.25), quantile(sorted, 0.5)
		s.Q3, s.P95 = quantile(sorted, 0.75), quantile(sorted, 0.95)
		s.Histogram = histogram(numbers, s.NumMin, s.NumMax)
		if s.NumStdDev > 0 {
			limit := 3 * s.NumStdDev
			for _, nr := range numberRows {
				if math.Abs(nr.f-s.NumMean) > limit {
					s.Outliers++
					if len(s.OutlierSample) < SampleLimit {
						s.OutlierSample = append(s.OutlierSample, nr.raw)
					}
				}
			}
		}
	}
}

// quantile interpolates linearly between order statistics (R-7), matching
// DuckDB's quantile_cont.
func quantile(sorted []float64, p float64) float64 {
	n := len(sorted)
	idx := p * float64(n-1)
	lo := int(idx)
	if lo+1 >= n {
		return sorted[n-1]
	}
	return sorted[lo] + (idx-float64(lo))*(sorted[lo+1]-sorted[lo])
}

// HistogramBucket is the equal-width bucket of f over [min, max].
func HistogramBucket(f, min, max float64) int {
	idx := int(math.Floor((f - min) / ((max - min) / HistogramBuckets)))
	if idx >= HistogramBuckets {
		idx = HistogramBuckets - 1
	}
	return idx
}

func histogram(numbers []float64, min, max float64) []int64 {
	if min == max {
		return []int64{int64(len(numbers))}
	}
	counts := make([]int64, HistogramBuckets)
	for _, f := range numbers {
		counts[HistogramBucket(f, min, max)]++
	}
	return counts
}

func topValues(freq map[string]int64) []ValueCount {
	out := make([]ValueCount, 0, len(freq))
	for v, c := range freq {
		out = append(out, ValueCount{Value: v, Count: c})
	}
	SortValueCounts(out)
	if len(out) > TopValueLimit {
		out = out[:TopValueLimit]
	}
	return out
}

// SortValueCounts orders by count descending, then value ascending (bytewise).
func SortValueCounts(values []ValueCount) {
	sort.Slice(values, func(i, j int) bool {
		if values[i].Count != values[j].Count {
			return values[i].Count > values[j].Count
		}
		return values[i].Value < values[j].Value
	})
}

func dateBins(dates []time.Time) []domain.DistributionBin {
	if len(dates) == 0 {
		return nil
	}
	min, max := dates[0], dates[0]
	for _, d := range dates {
		if d.Before(min) {
			min = d
		}
		if d.After(max) {
			max = d
		}
	}
	layout := DateBinLayout(int(max.Sub(min).Hours() / 24))
	freq := map[string]int64{}
	for _, d := range dates {
		freq[d.Format(layout)]++
	}
	bins := make([]domain.DistributionBin, 0, len(freq))
	for label, count := range freq {
		bins = append(bins, domain.DistributionBin{Label: label, Count: count})
	}
	sort.Slice(bins, func(i, j int) bool { return bins[i].Label < bins[j].Label })
	return bins
}

// variants groups raw texts of non-empty values by lowercase value; groups with
// more than one distinct raw text are case/spacing variants. Returns the number
// of raw values in such groups and up to VariantLimit distinct raw texts,
// ordered by group then raw text.
func variants(groups map[string]map[string]int64) (int64, []string) {
	var keys []string
	for key, raws := range groups {
		if len(raws) > 1 {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	var total int64
	var sample []string
	for _, key := range keys {
		raws := make([]string, 0, len(groups[key]))
		for raw, count := range groups[key] {
			raws = append(raws, raw)
			total += count
		}
		sort.Strings(raws)
		for _, raw := range raws {
			if len(sample) < VariantLimit {
				sample = append(sample, raw)
			}
		}
	}
	return total, sample
}
