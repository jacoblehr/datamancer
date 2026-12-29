package profiler

import (
	"datamancer/src/backend/domain"
)

// Profiling has two layers:
//
//  1. A ColumnSummary of exact aggregates per column, computed in SQL over a
//     whole snapshot by duckdb.ProfileSummaries (the reference package holds
//     an in-memory model of the same definitions for parity tests).
//  2. Finish turns summaries into a Profile (inferred types, patterns,
//     distributions, issues).
//
// Definitions (patterns are RE2, valid in Go and DuckDB):
//   - raw text: transform.Text of a non-nil value; nil values are nulls.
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
	// Blanks counts non-null values that match BlankPattern.
	Blanks         int64
	BadEmailSample []string
	Variants       int64 // raw values in case-variant groups
	VariantSample  []string
	Outliers       int64 // numbers more than 3 standard deviations from the mean
	OutlierSample  []string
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

// numberedValue is a numeric cell with its original text, for outlier samples.
