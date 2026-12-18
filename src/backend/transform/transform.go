// Package transform validates operations and provides scalar transforms for
// DuckDB, plus an in-memory reference for parity tests.
package transform

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"datamancer/src/backend/domain"

	"github.com/google/uuid"
)

// Apply is the in-memory reference for operations with a parity model.
// It returns a new dataset without mutating the input.
// If spec.Columns is non-empty, the same op is applied to each column in-place
// (OutputColumn is ignored for multi-column transforms).
func Apply(ds *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	if spec.Op == domain.OpSQL || spec.Op == domain.OpJoin || spec.Op == domain.OpUnion || spec.Op == domain.OpReplaceFromInput ||
		spec.Op == domain.OpDerived || spec.Op == domain.OpFilterRows || ShapeOp(spec.Op) {
		return nil, fmt.Errorf("transform: %s steps run only in DuckDB", spec.Op)
	}
	if err := ValidateOperation(spec.Op); err != nil {
		return nil, err
	}

	// Row-level ops operate on the whole dataset, not per-cell.
	switch spec.Op {
	case domain.OpDedupRows:
		return applyDedupRows(ds, spec)
	case domain.OpSortRows:
		return applySortRows(ds, spec)
	case domain.OpSliceRows:
		return applySliceRows(ds, spec)
	}

	return applyCells(ds, spec)
}

func applyCells(ds *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	targets := effectiveColumns(spec)
	if len(targets) == 0 {
		return nil, fmt.Errorf("transform: column is required")
	}
	for _, col := range targets {
		if !hasColumn(ds.Columns, col) {
			return nil, fmt.Errorf("transform: column %q not found", col)
		}
	}

	// OutputColumn only applies when there is exactly one target.
	output := ""
	if len(targets) == 1 {
		output = spec.OutputColumn
	}

	rows := copyRows(ds.Rows)
	for i, row := range rows {
		for _, targetCol := range targets {
			result, err := Cell(spec.Op, row[targetCol], spec.Params)
			if err != nil {
				return nil, fmt.Errorf("transform: row %d, column %q: %w", i, targetCol, err)
			}
			dest := targetCol
			if output != "" {
				dest = output
			}
			row[dest] = result
		}
	}
	return datasetFromRows(ds, rows, buildColumns(rows, ds.Columns, output)), nil
}

// effectiveColumns returns the list of columns to transform from a spec.
// spec.Columns takes precedence over spec.Column.
func effectiveColumns(spec domain.TransformSpec) []string {
	if len(spec.Columns) > 0 {
		return spec.Columns
	}
	if strings.TrimSpace(spec.Column) != "" {
		return []string{spec.Column}
	}
	return nil
}

// CellOp reports whether op transforms each targeted cell independently
// (Cell), keeping every row in place.
func CellOp(op domain.TransformOp) bool {
	switch op {
	case domain.OpTrim, domain.OpLowerCase, domain.OpUpperCase, domain.OpTitleCase,
		domain.OpParseDate, domain.OpParseNumber, domain.OpParseCurrency, domain.OpParseJSON, domain.OpParseBoolean,
		domain.OpExtractDomain, domain.OpExtractRegex, domain.OpSplit,
		domain.OpReplace, domain.OpMapEnum, domain.OpFill,
		domain.OpValidateEmail, domain.OpValidateURL, domain.OpValidateRegex:
		return true
	}
	return false
}

// CanEmpty reports whether a cell op can turn a present value into null.
// Text edits (trim, case, replace, map_enum, fill_null) cannot: they keep
// nulls null and return text for text.
func CanEmpty(op domain.TransformOp) bool {
	switch op {
	case domain.OpTrim, domain.OpLowerCase, domain.OpUpperCase, domain.OpTitleCase,
		domain.OpReplace, domain.OpMapEnum, domain.OpFill:
		return false
	}
	return true
}

// ValidateOperation rejects unknown operations even for empty datasets, where
// the per-row execution loop would otherwise never discover the error.
func ValidateOperation(op domain.TransformOp) error {
	switch op {
	case domain.OpTrim, domain.OpLowerCase, domain.OpUpperCase, domain.OpTitleCase,
		domain.OpParseDate, domain.OpParseNumber, domain.OpParseCurrency, domain.OpParseJSON, domain.OpParseBoolean,
		domain.OpExtractDomain, domain.OpExtractRegex, domain.OpSplit,
		domain.OpReplace, domain.OpMapEnum, domain.OpFill,
		domain.OpValidateEmail, domain.OpValidateURL, domain.OpValidateRegex,
		domain.OpDerived, domain.OpFilterRows, domain.OpDedupRows, domain.OpSortRows, domain.OpSliceRows,
		domain.OpSQL, domain.OpJoin, domain.OpUnion, domain.OpCompare, domain.OpReplaceFromInput,
		domain.OpSelectColumns, domain.OpRenameColumns, domain.OpCast, domain.OpAggregate, domain.OpAssert:
		return nil
	case "":
		return fmt.Errorf("transform: op is required")
	default:
		return fmt.Errorf("transform: unsupported operation %q", op)
	}
}

func hasColumn(columns []domain.Column, name string) bool {
	for _, c := range columns {
		if c.Name == name {
			return true
		}
	}
	return false
}

// Cell applies a single-cell operation to a raw value, exactly as Apply does
// for each targeted cell. A null stays null, except for fill_null, which
// treats null and "" alike as blank. Other values are processed as their
// fmt.Sprint text, except that operations which cannot change an integer
// (trim, case changes) or a boolean (trim, lowercase) return it unchanged, so
// the column keeps its type. The DuckDB path calls Cell through a scalar UDF
// for operations it has no native SQL for, so both paths share one
// implementation.
func Cell(op domain.TransformOp, raw interface{}, params map[string]interface{}) (interface{}, error) {
	if raw == nil {
		if op != domain.OpFill {
			if _, err := applyOp(op, "", params); err != nil {
				return nil, err // still report invalid parameters
			}
			return nil, nil
		}
		return applyOp(op, "", params)
	}
	if KeepsValue(op, raw) {
		return raw, nil
	}
	if t, ok := raw.(time.Time); ok && op == domain.OpParseDate {
		return parseDateValue(t, params)
	}
	return applyOp(op, fmt.Sprint(raw), params)
}

// KeepsValue reports whether op leaves raw unchanged by construction:
// integers have no surrounding space or letters, and "true"/"false" are
// already trimmed and lower case.
func KeepsValue(op domain.TransformOp, raw any) bool {
	switch raw.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return IntegerTextNoOp(op)
	case bool:
		return BooleanTextNoOp(op)
	}
	return false
}

// IntegerTextNoOp reports whether op cannot change an integer's text.
func IntegerTextNoOp(op domain.TransformOp) bool {
	switch op {
	case domain.OpTrim, domain.OpLowerCase, domain.OpUpperCase, domain.OpTitleCase:
		return true
	}
	return false
}

// BooleanTextNoOp reports whether op cannot change a boolean's text.
func BooleanTextNoOp(op domain.TransformOp) bool {
	return op == domain.OpTrim || op == domain.OpLowerCase
}

// ReplaceExact reports whether a replace step matches whole cells
// (params.mode "exact") rather than every occurrence ("substring", the
// default). Any other mode is an error, so a typo is not silently ignored.
func ReplaceExact(params map[string]any) (bool, error) {
	switch mode, _ := params["mode"].(string); mode {
	case "", "substring":
		return false, nil
	case "exact":
		return true, nil
	default:
		return false, fmt.Errorf("replace: mode must be substring or exact (got %q)", mode)
	}
}

func applyOp(op domain.TransformOp, value string, params map[string]any) (any, error) {
	switch op {
	case domain.OpTrim:
		return strings.TrimSpace(value), nil
	case domain.OpLowerCase:
		return strings.ToLower(value), nil
	case domain.OpUpperCase:
		return strings.ToUpper(value), nil
	case domain.OpTitleCase:
		return toTitleCase(value), nil
	case domain.OpReplace:
		return replaceValue(value, params)
	case domain.OpFill:
		if value == "" {
			fill, _ := params["value"].(string)
			return fill, nil
		}
		return value, nil
	case domain.OpExtractDomain:
		if idx := strings.Index(value, "@"); idx >= 0 {
			return value[idx+1:], nil
		}
		return nil, nil
	case domain.OpExtractRegex:
		return extractRegex(value, params)
	case domain.OpSplit:
		return splitValue(value, params), nil
	case domain.OpMapEnum:
		return mapEnumValue(value, params), nil
	case domain.OpValidateEmail:
		return nullUnless(value != "" && emailPattern.MatchString(value), value), nil
	case domain.OpParseBoolean:
		return parseBoolean(value), nil
	case domain.OpParseJSON:
		return parseJSONValue(value, params), nil
	case domain.OpValidateURL:
		return nullUnless(value != "" && urlPattern.MatchString(value), value), nil
	case domain.OpValidateRegex:
		return validateRegex(value, params)
	case domain.OpParseDate:
		return parseDate(value, params)
	case domain.OpParseNumber, domain.OpParseCurrency:
		return parseNumeric(op, value, params)
	default:
		return value, nil
	}
}

// nullUnless returns value when keep is true and nil (an empty cell) otherwise.
func nullUnless(keep bool, value string) any {
	if keep {
		return value
	}
	return nil
}

func replaceValue(value string, params map[string]any) (any, error) {
	from, _ := params["from"].(string)
	if from == "" {
		return value, nil
	}
	to, _ := params["to"].(string)
	exact, err := ReplaceExact(params)
	if err != nil {
		return nil, err
	}
	if !exact {
		return strings.ReplaceAll(value, from, to), nil
	}
	if value == from {
		return to, nil
	}
	return value, nil
}

func extractRegex(value string, params map[string]any) (any, error) {
	pattern, _ := params["pattern"].(string)
	if pattern == "" {
		return value, nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regex: %w", err)
	}
	match := re.FindString(value)
	return nullUnless(match != "", match), nil
}

func validateRegex(value string, params map[string]any) (any, error) {
	pattern, _ := params["pattern"].(string)
	if pattern == "" || value == "" {
		return value, nil
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid pattern: %w", err)
	}
	return nullUnless(re.MatchString(value), value), nil
}

func splitValue(value string, params map[string]any) any {
	sep, _ := params["sep"].(string)
	if sep == "" {
		sep = ","
	}
	idx := intParam(params, "index", 0)
	parts := strings.Split(value, sep)
	if idx >= 0 && idx < len(parts) {
		return strings.TrimSpace(parts[idx])
	}
	return nil
}

func mapEnumValue(value string, params map[string]any) any {
	mapping, _ := params["mapping"].(map[string]any)
	if mapped, ok := mapping[value]; ok {
		return fmt.Sprint(mapped)
	}
	return value
}

func parseBoolean(value string) any {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "yes", "1", "on":
		return true
	case "false", "no", "0", "off":
		return false
	}
	return nil
}

// parseJSONValue re-serialises JSON to a normalised string, or extracts the
// top-level params.key. Unparseable JSON is an empty cell.
func parseJSONValue(value string, params map[string]any) any {
	if value == "" {
		return nil
	}
	var parsed any
	if err := json.Unmarshal([]byte(value), &parsed); err != nil {
		return nil
	}
	if key, ok := params["key"].(string); ok && key != "" {
		if m, ok := parsed.(map[string]any); ok {
			return fmt.Sprint(m[key])
		}
		return nil
	}
	out, _ := json.Marshal(parsed)
	return string(out)
}

func parseNumeric(op domain.TransformOp, value string, params map[string]any) (any, error) {
	scale, exact, err := DecimalScale(op, params)
	if err != nil {
		return nil, err
	}
	if op == domain.OpParseCurrency {
		value = stripCurrency(value)
	}
	if exact {
		return parseDecimal(value, scale), nil
	}
	return parseNumber(value), nil
}

// unambiguousDateLayouts are read when parse_date has no format. Each one says
// which part is the day and which the month: ISO 8601 and other year-first
// dates, and dates with a written month. Numeric day/month dates such as
// 03/04/2025 are not guessed; they need a format.
var unambiguousDateLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05.999999999",
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05 MST",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02 15:04:05",
	"2006-01-02",
	"2006/01/02",
	"2006.01.02",
	"January 2, 2006",
	"Jan 2, 2006",
	"2 January 2006",
	"2 Jan 2006",
	"Jan 2 2006",
	time.RFC1123,
	time.RFC1123Z,
	"January 2006",
	"Jan 2006",
}

// parseDate reads text as a date. Unambiguous forms are always read (see
// unambiguousDateLayouts). params.format (strftime codes, as in SQL
// expressions: %d/%m/%Y) adds one more form, tried first; it is how a
// day/month order is chosen, so a column mixing ISO dates with 01/20/2025
// parses in one step. Anything else becomes empty, so a day/month guess never
// reaches the output; emptied values are counted by every run.
//
// The result is typed: a date (the calendar date as written, time of day
// dropped) by default, or with params.outputType "timestamp" a timestamp
// converted to UTC when the text carries an offset. params.outputFormat
// instead returns text in that strftime format.
func parseDate(value string, params map[string]interface{}) (interface{}, error) {
	var out string
	if format := stringParam(params, "outputFormat", ""); format != "" {
		layout, err := DateLayout(format, false)
		if err != nil {
			return nil, fmt.Errorf("outputFormat: %w", err)
		}
		out = layout
	}
	asTimestamp, err := DateOutputTimestamp(params)
	if err != nil {
		return nil, err
	}
	layouts := unambiguousDateLayouts
	if format := stringParam(params, "format", ""); format != "" {
		layout, err := DateLayout(format, true)
		if err != nil {
			return nil, fmt.Errorf("format: %w", err)
		}
		layouts = append([]string{layout}, unambiguousDateLayouts...)
	}
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, nil
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return dateResult(t, out, asTimestamp), nil
		}
	}
	return nil, nil
}

// dateResult is parse_date's output for a parsed time: text in the out
// layout when set, else a UTC timestamp or a date.
func dateResult(t time.Time, out string, asTimestamp bool) any {
	switch {
	case out != "":
		return t.Format(out)
	case asTimestamp:
		return t.UTC()
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// parseDateValue is parse_date for a value that is already a date or
// timestamp (a column the import typed): it is converted, not re-read as text.
func parseDateValue(t time.Time, params map[string]any) (any, error) {
	if _, err := parseDate("", params); err != nil {
		return nil, err // report invalid parameters
	}
	out := ""
	if format := stringParam(params, "outputFormat", ""); format != "" {
		out, _ = DateLayout(format, false)
	}
	asTimestamp, _ := DateOutputTimestamp(params)
	return dateResult(t, out, asTimestamp), nil
}

// DateOutputTimestamp reads parse_date's params.outputType: "date" (the
// default) or "timestamp". It is ignored when params.outputFormat is set.
func DateOutputTimestamp(params map[string]any) (bool, error) {
	switch stringParam(params, "outputType", "date") {
	case "date":
		return false, nil
	case "timestamp":
		return stringParam(params, "outputFormat", "") == "", nil
	}
	return false, fmt.Errorf("parse_date: outputType must be \"date\" or \"timestamp\"")
}

func stringParam(params map[string]interface{}, key, fallback string) string {
	if v, ok := params[key].(string); ok && v != "" {
		return v
	}
	return fallback
}

// dateCodes maps strftime codes to Go layout elements. When reading, numbers
// accept one or two digits (3/4/2025); when writing they are zero-padded.
var dateCodes = map[byte]struct{ read, write string }{
	'Y': {"2006", "2006"}, 'y': {"06", "06"},
	'm': {"1", "01"}, 'd': {"2", "02"},
	'H': {"15", "15"}, 'I': {"3", "03"}, 'M': {"4", "04"}, 'S': {"5", "05"}, 'p': {"PM", "PM"},
	'b': {"Jan", "Jan"}, 'B': {"January", "January"}, 'a': {"Mon", "Mon"}, 'A': {"Monday", "Monday"},
	'z': {"-0700", "-0700"}, 'Z': {"MST", "MST"},
}

// DateLayout turns a strftime-style format (%Y-%m-%d) into a Go time layout.
// Text between codes may only be separators, spaces and the letter T, since
// Go would read letters and digits as layout elements. A format without any %
// code is refused: it is most likely an old Go layout such as 02/01/2006.
func DateLayout(format string, reading bool) (string, error) {
	if !strings.Contains(format, "%") {
		return "", fmt.Errorf("%q has no %% codes; write formats like %%d/%%m/%%Y (day/month/year)", format)
	}
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		c := format[i]
		if c != '%' {
			if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z' && c != 'T') {
				return "", fmt.Errorf("%q: only %% codes, separators and T may appear in a date format", format)
			}
			b.WriteByte(c)
			continue
		}
		if i+1 == len(format) {
			return "", fmt.Errorf("%q ends with a lone %%", format)
		}
		i++
		if format[i] == '%' {
			b.WriteByte('%')
			continue
		}
		code, ok := dateCodes[format[i]]
		if !ok {
			return "", fmt.Errorf("%q: %%%c is not supported (use %%Y %%y %%m %%d %%H %%I %%M %%S %%p %%b %%B %%a %%A %%z %%Z)", format, format[i])
		}
		if reading {
			b.WriteString(code.read)
		} else {
			b.WriteString(code.write)
		}
	}
	return b.String(), nil
}

// parseNumber trims the value, removes thousands separators (commas) and
// accepts only plain decimal/exponent syntax (NumberPattern). Hex, NaN, Inf,
// underscores and out-of-range values are null. duckdb.TransformSQL applies
// the same rule.
func parseNumber(value string) interface{} {
	value = strings.ReplaceAll(strings.TrimSpace(value), ",", "")
	if !numberPattern.MatchString(value) {
		return nil
	}
	f, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsInf(f, 0) {
		return nil
	}
	return f
}

// CurrencySymbols are removed, with commas, before parse_currency parses a number.
const CurrencySymbols = "$€£¥"

// stripCurrency removes currency symbols and thousands separators.
func stripCurrency(value string) string {
	return strings.Map(func(r rune) rune {
		if r == ',' || strings.ContainsRune(CurrencySymbols, r) {
			return -1
		}
		return r
	}, strings.TrimSpace(value))
}

// MaxDecimalScale bounds params.scale; results are DECIMAL(38, scale).
const (
	MaxDecimalScale      = 18
	DecimalPrecision     = 38
	DefaultCurrencyScale = 2
)

// DecimalPattern is NumberPattern without an exponent: the forms an exact
// decimal parse accepts.
const DecimalPattern = `^[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)$`

var decimalPattern = regexp.MustCompile(DecimalPattern)

// DecimalScale reads params.scale for parse_number and parse_currency. exact
// is true when the result is a DECIMAL(38, scale): when scale is set, and by
// default for parse_currency (scale 2). parse_number without a scale parses
// to DOUBLE.
func DecimalScale(op domain.TransformOp, params map[string]any) (scale int, exact bool, err error) {
	raw, ok := params["scale"]
	if !ok || raw == nil {
		if op == domain.OpParseCurrency {
			return DefaultCurrencyScale, true, nil
		}
		return 0, false, nil
	}
	var n float64
	switch v := raw.(type) {
	case int:
		n = float64(v)
	case int64:
		n = float64(v)
	case float64:
		n = v
	default:
		return 0, false, fmt.Errorf("%s: scale must be a whole number from 0 to %d", op, MaxDecimalScale)
	}
	if n != math.Trunc(n) || n < 0 || n > MaxDecimalScale {
		return 0, false, fmt.Errorf("%s: scale must be a whole number from 0 to %d", op, MaxDecimalScale)
	}
	return int(n), true, nil
}

// parseDecimal reads plain decimal text exactly as a DECIMAL(38, scale),
// returned as its canonical text (-1234.50). Values with more fractional
// digits than scale, or too many integer digits, are null: an exact parse
// never rounds. duckdb's parseDecimalSQL applies the same rule.
func parseDecimal(value string, scale int) interface{} {
	value = strings.ReplaceAll(strings.TrimSpace(value), ",", "")
	if !decimalPattern.MatchString(value) {
		return nil
	}
	negative := strings.HasPrefix(value, "-")
	value = strings.TrimLeft(value, "+-")
	whole, fraction, _ := strings.Cut(value, ".")
	if len(fraction) > scale {
		return nil
	}
	whole = strings.TrimLeft(whole, "0")
	if len(whole) > DecimalPrecision-scale {
		return nil
	}
	if whole == "" {
		whole = "0"
	}
	fraction += strings.Repeat("0", scale-len(fraction))
	if negative && strings.Trim(whole+fraction, "0") == "" {
		negative = false
	}
	text := whole
	if scale > 0 {
		text += "." + fraction
	}
	if negative {
		text = "-" + text
	}
	return text
}

func toTitleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		runes := []rune(w)
		if len(runes) > 0 {
			runes[0] = unicode.ToUpper(runes[0])
			for j := 1; j < len(runes); j++ {
				runes[j] = unicode.ToLower(runes[j])
			}
		}
		words[i] = string(runes)
	}
	return strings.Join(words, " ")
}

func intParam(params map[string]interface{}, key string, fallback int) int {
	switch v := params[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case string:
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}

func copyRows(rows []domain.Row) []domain.Row {
	out := make([]domain.Row, len(rows))
	for i, row := range rows {
		out[i] = cloneRow(row)
	}
	return out
}

func cloneRow(row domain.Row) domain.Row {
	clone := make(domain.Row, len(row))
	maps.Copy(clone, row)
	return clone
}

func buildColumns(rows []domain.Row, existing []domain.Column, outputCol string) []domain.Column {
	names := make([]string, 0, len(existing)+1)
	seen := make(map[string]struct{}, len(existing)+1)
	for _, col := range existing {
		names = append(names, col.Name)
		seen[col.Name] = struct{}{}
	}
	if outputCol != "" {
		if _, ok := seen[outputCol]; !ok {
			names = append(names, outputCol)
			seen[outputCol] = struct{}{}
		}
	}
	var extras []string
	for _, row := range rows {
		for name := range row {
			if _, ok := seen[name]; !ok {
				extras = append(extras, name)
				seen[name] = struct{}{}
			}
		}
	}
	sort.Strings(extras)
	names = append(names, extras...)

	columns := make([]domain.Column, 0, len(names))
	for _, name := range names {
		columns = append(columns, describeColumn(name, rows))
	}
	return columns
}

func describeColumn(name string, rows []domain.Row) domain.Column {
	col := domain.Column{Name: name}
	unique := make(map[string]struct{})
	samples := make([]string, 0, 5)
	values := make([]string, 0, len(rows))
	for _, row := range rows {
		v := row[name]
		if v == nil || fmt.Sprint(v) == "" {
			col.NullCount++
			continue
		}
		s := fmt.Sprint(v)
		values = append(values, s)
		unique[s] = struct{}{}
		if len(samples) < 5 {
			samples = appendIfMissing(samples, s)
		}
	}
	col.UniqueCount = int64(len(unique))
	col.SampleValues = samples
	col.Type = inferColumnType(values)
	return col
}

func inferColumnType(values []string) domain.ColumnType {
	if len(values) == 0 {
		return domain.ColumnTypeUnknown
	}
	ints, floats, bools, dates, jsons := 0, 0, 0, 0, 0
	for _, v := range values {
		trimmed := strings.TrimSpace(v)
		if _, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
			ints++
			floats++
			continue
		}
		if _, err := strconv.ParseFloat(trimmed, 64); err == nil {
			floats++
			continue
		}
		switch strings.ToLower(trimmed) {
		case "true", "false":
			bools++
			continue
		}
		if parsed, _ := parseDate(trimmed, nil); parsed != nil {
			dates++
			continue
		}
		var js interface{}
		if json.Unmarshal([]byte(trimmed), &js) == nil {
			jsons++
		}
	}
	threshold := int(float64(len(values)) * 0.9)
	if threshold == 0 {
		threshold = 1
	}
	switch {
	case bools >= threshold:
		return domain.ColumnTypeBoolean
	case ints == len(values):
		return domain.ColumnTypeInteger
	case floats >= threshold:
		return domain.ColumnTypeFloat
	case dates >= threshold:
		return domain.ColumnTypeDate
	case jsons >= threshold:
		return domain.ColumnTypeJSON
	default:
		return domain.ColumnTypeString
	}
}

func appendIfMissing(slice []string, s string) []string {
	for _, v := range slice {
		if v == s {
			return slice
		}
	}
	return append(slice, s)
}

// ── Row-level operations ──────────────────────────────────────────────────────

// ShapeOp reports operations that change the set of columns or summarise
// rows; they run only in DuckDB.
func ShapeOp(op domain.TransformOp) bool {
	switch op {
	case domain.OpSelectColumns, domain.OpRenameColumns, domain.OpCast, domain.OpAggregate, domain.OpAssert:
		return true
	}
	return false
}

func applyDedupRows(ds *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	keepLast := false
	if keep, _ := spec.Params["keep"].(string); keep == "last" {
		keepLast = true
	}
	var keyColumns []string
	if cols, ok := spec.Params["columns"].([]interface{}); ok {
		for _, c := range cols {
			if s, _ := c.(string); s != "" {
				keyColumns = append(keyColumns, s)
			}
		}
	}
	if len(keyColumns) == 0 {
		for _, col := range ds.Columns {
			keyColumns = append(keyColumns, col.Name)
		}
	}
	for _, column := range keyColumns {
		if !hasColumn(ds.Columns, column) {
			return nil, fmt.Errorf("dedup_rows: column %q not found", column)
		}
	}
	seen := make(map[string]int) // key → index in result
	result := make([]domain.Row, 0, len(ds.Rows))
	for _, row := range ds.Rows {
		key, err := dedupRowKey(row, keyColumns)
		if err != nil {
			return nil, fmt.Errorf("dedup_rows: invalid row key: %w", err)
		}
		if idx, exists := seen[key]; exists {
			if keepLast {
				result[idx] = cloneRow(row)
			}
			continue
		}
		seen[key] = len(result)
		result = append(result, cloneRow(row))
	}
	return datasetFromRows(ds, result, ds.Columns), nil
}

// applySortRows sorts rows by a column value.
// Params:
//   - column (string): column to sort by
//   - direction (string): "asc" (default) or "desc"
func applySortRows(ds *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	column, _ := spec.Params["column"].(string)
	direction, _ := spec.Params["direction"].(string)
	if direction == "" {
		direction = "asc"
	}
	if strings.TrimSpace(column) == "" {
		return copyDataset(ds), nil
	}
	if !hasColumn(ds.Columns, column) {
		return nil, fmt.Errorf("sort_rows: column %q not found", column)
	}
	rows := copyRows(ds.Rows)
	sort.SliceStable(rows, func(i, j int) bool {
		cmp := CompareSortValues(rows[i][column], rows[j][column])
		if direction == "desc" {
			return cmp > 0
		}
		return cmp < 0
	})
	return datasetFromRows(ds, rows, ds.Columns), nil
}

// applySliceRows keeps a contiguous range of rows.
// Params:
//   - start (int): 0-based start index (default 0)
//   - end (int): exclusive end index; -1 means EOF (default -1)
//   - count (int): alternative to end — keep this many rows from start
func applySliceRows(ds *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	start := intParam(spec.Params, "start", 0)
	count := intParam(spec.Params, "count", -1)
	end := intParam(spec.Params, "end", -1)
	if count > 0 {
		end = start + count
	}
	total := len(ds.Rows)
	if start < 0 {
		start = 0
	}
	if start > total {
		start = total
	}
	if end < 0 || end > total {
		end = total
	}
	if end < start {
		end = start
	}
	return datasetFromRows(ds, copyRows(ds.Rows[start:end]), ds.Columns), nil
}

// copyDataset implements a no-op transform, preserving the source row count.
func copyDataset(ds *domain.Dataset) *domain.Dataset {
	out := datasetFromRows(ds, copyRows(ds.Rows), ds.Columns)
	out.RowCount = ds.RowCount
	return out
}

func datasetFromRows(ds *domain.Dataset, rows []domain.Row, columns []domain.Column) *domain.Dataset {
	return &domain.Dataset{
		ID:        uuid.NewString(),
		Name:      ds.Name,
		Columns:   columns,
		Rows:      rows,
		RowCount:  int64(len(rows)),
		CreatedAt: time.Now(),
		SourceID:  ds.ID,
	}
}

// NumberPattern defines which values sort numerically. It is deliberately
// narrower than strconv.ParseFloat (no spaces, NaN, Inf, hex or underscores)
// so DuckDB's sort keys can apply exactly the same rule; see duckdb.SortSQL.
const NumberPattern = `^[+-]?([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?$`

var numberPattern = regexp.MustCompile(NumberPattern)

// URLPattern defines validate_url (shared with duckdb.TransformSQL): an
// http/https scheme in any case, optional user info, a host or bracketed IPv6
// address, an optional port, and an optional path/query/fragment, with no
// whitespace or control characters anywhere.
const URLPattern = `^(?i:https?)://([^\x00-\x20\x7f\p{Z}/?#@]+@)?(\[[0-9A-Fa-f:.]+\]|[^\x00-\x20\x7f\p{Z}/?#@:\[\]]+)(:[0-9]{1,5})?([/?#][^\x00-\x20\x7f\p{Z}]*)?$`

var urlPattern = regexp.MustCompile(URLPattern)

// EmailPattern defines validate_email (shared with duckdb.TransformSQL).
const EmailPattern = `^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`

var emailPattern = regexp.MustCompile(EmailPattern)

// Sort classes, in ascending order.
const (
	sortNull = iota
	sortNumber
	sortText
)

// SortKey classifies a value by its fmt.Sprint text: null, number (if the
// text matches NumberPattern; out-of-range values become ±Inf, as in DuckDB),
// or text compared bytewise.
func SortKey(v interface{}) (class int, number float64, text string) {
	if v == nil {
		return sortNull, 0, ""
	}
	text = fmt.Sprint(v)
	if numberPattern.MatchString(text) {
		number, _ = strconv.ParseFloat(text, 64) // ErrRange still yields ±Inf/0
		return sortNumber, number, ""
	}
	return sortText, 0, text
}

// CompareSortValues is a total order: nulls, then numbers by value, then text
// bytewise. Returns -1, 0, or 1; equal values keep their original order in a
// stable sort. (The previous comparator mixed numeric and text comparison per
// pair, which is not transitive for mixed columns.)
func CompareSortValues(a, b interface{}) int {
	ac, an, as := SortKey(a)
	bc, bn, bs := SortKey(b)
	switch {
	case ac != bc:
		return cmp.Compare(ac, bc)
	case ac == sortNumber:
		return cmp.Compare(an, bn)
	default:
		return cmp.Compare(as, bs)
	}
}

// dedupRowKey uses a structured key so delimiter-containing values and literal
// "<nil>" strings cannot collide with other tuples or missing values.
func dedupRowKey(row domain.Row, columns []string) (string, error) {
	values := make([]any, len(columns))
	for i, column := range columns {
		values[i] = row[column]
	}
	encoded, err := json.Marshal(values)
	return string(encoded), err
}
