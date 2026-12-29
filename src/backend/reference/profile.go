package reference

import (
	"datamancer/src/backend/domain"
	"datamancer/src/backend/profiler"
	"datamancer/src/backend/transform"
	"encoding/json"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Profile is the in-memory model of duckdb.Store's profile: the same
// ColumnSummary definitions (see the profiler package) computed over rows.
var (
	reBlank     = regexp.MustCompile("^(?:" + profiler.BlankPattern + ")$")
	reInteger   = regexp.MustCompile(profiler.IntegerPattern)
	reNumber    = regexp.MustCompile(transform.NumberPattern)
	reEmail     = regexp.MustCompile(profiler.EmailPattern)
	reURL       = regexp.MustCompile(profiler.URLPattern)
	reISODate   = regexp.MustCompile(profiler.ISODatePattern)
	reSlash     = regexp.MustCompile(profiler.SlashDate)
	reDash      = regexp.MustCompile(profiler.DashDate)
	reDateTime  = regexp.MustCompile(profiler.ISODateTime)
	reYMDSlash  = regexp.MustCompile(profiler.YMDSlashDate)
	reShort     = regexp.MustCompile(profiler.ShortDate)
	reRFC3339   = regexp.MustCompile(profiler.RFC3339Date)
	boolWordSet = map[string]bool{}
)

type numberedValue struct {
	raw string
	f   float64
}

// Profile profiles rows held in memory.
func Profile(ds *domain.RowSet) *domain.Profile {
	extra, members := Duplicates(ds)
	return profiler.Finish(ds.ID, int64(len(ds.Rows)), Summarize(ds), extra, members)
}

// Duplicates returns the extra copies (rows identical to an earlier row) and
// the number of rows in any group of identical rows. Texts are compared with
// nil distinct from any text.
func Duplicates(ds *domain.RowSet) (extra, members int64) {
	groups := make(map[string]int64, len(ds.Rows))
	for _, row := range ds.Rows {
		key := make([]*string, len(ds.Columns))
		for i, col := range ds.Columns {
			if v := row[col.Name]; v != nil {
				text := transform.Text(v)
				key[i] = &text
			}
		}
		encoded, _ := json.Marshal(key)
		groups[string(encoded)]++
	}
	for _, count := range groups {
		if count > 1 {
			extra += count - 1
			members += count
		}
	}
	return extra, members
}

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

// Summarize computes column summaries for rows held in memory.
func Summarize(ds *domain.RowSet) []profiler.ColumnSummary {
	summaries := make([]profiler.ColumnSummary, 0, len(ds.Columns))
	for _, col := range ds.Columns {
		summaries = append(summaries, summarizeColumn(col.Name, ds.Rows))
	}
	return summaries
}

func summarizeColumn(name string, rows []domain.Row) profiler.ColumnSummary {
	s := profiler.ColumnSummary{Name: name}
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
		raw := transform.Text(v)
		distinct[raw] = true
		if reBlank.MatchString(raw) {
			s.Blanks++
		}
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

		f, isNumber := countFormats(&s, raw, value)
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

	addLengthStats(&s, lengths)
	addNumberStats(&s, numbers, numberRows)

	s.DateBins = dateBins(dates)
	s.Variants, s.VariantSample = variants(variantGroups)
	return s
}

// countFormats tallies which formats a non-empty cell matches (types, mixed
// content, emails, URLs and date shapes) and returns its parsed number.
func countFormats(s *profiler.ColumnSummary, raw, value string) (float64, bool) {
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
		if len(s.BadEmailSample) < profiler.SampleLimit {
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

func addLengthStats(s *profiler.ColumnSummary, lengths []int) {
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

func addNumberStats(s *profiler.ColumnSummary, numbers []float64, numberRows []numberedValue) {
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
					if len(s.OutlierSample) < profiler.SampleLimit {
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
	idx := int(math.Floor((f - min) / ((max - min) / profiler.HistogramBuckets)))
	if idx >= profiler.HistogramBuckets {
		idx = profiler.HistogramBuckets - 1
	}
	return idx
}

func histogram(numbers []float64, min, max float64) []int64 {
	if min == max {
		return []int64{int64(len(numbers))}
	}
	counts := make([]int64, profiler.HistogramBuckets)
	for _, f := range numbers {
		counts[HistogramBucket(f, min, max)]++
	}
	return counts
}

func topValues(freq map[string]int64) []profiler.ValueCount {
	out := make([]profiler.ValueCount, 0, len(freq))
	for v, c := range freq {
		out = append(out, profiler.ValueCount{Value: v, Count: c})
	}
	SortValueCounts(out)
	if len(out) > profiler.TopValueLimit {
		out = out[:profiler.TopValueLimit]
	}
	return out
}

// SortValueCounts orders by count descending, then value ascending (bytewise).
func SortValueCounts(values []profiler.ValueCount) {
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
	layout := profiler.DateBinLayout(int(max.Sub(min).Hours() / 24))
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
// of raw values in such groups and up to profiler.VariantLimit distinct raw texts,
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
			if len(sample) < profiler.VariantLimit {
				sample = append(sample, raw)
			}
		}
	}
	return total, sample
}

func init() {
	for _, w := range profiler.BoolWords {
		boolWordSet[w] = true
	}
}
