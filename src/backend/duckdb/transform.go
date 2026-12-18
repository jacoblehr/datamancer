package duckdb

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/transform"
)

// ErrUnsupportedTransform is internal: an expression or operation has no
// native SQL form and is routed to a Go UDF instead. It never escapes
// TransformSQL/TransformQuery.
var ErrUnsupportedTransform = errors.New("no native SQL form")

func SnapshotSource(path string) string { return "read_parquet(" + quoteLiteral(path) + ")" }

// BindingSQL projects a previously validated one-to-one mapping. The server
// remains responsible for validating approval IDs, types and rename collisions.
// A column the contract declares as string is cast to text when the import
// inferred another type, so the contract overrides inference.
func BindingSQL(path string, columns []domain.Column, contract domain.InputContract, resolved domain.InputBinding) string {
	return bindingSQL(path, columns, contract, resolved, false)
}

// BindingSQLWithOrdinal preserves the hidden immutable source locator when a
// bound projection is created from an imported snapshot.
func BindingSQLWithOrdinal(path string, columns []domain.Column, contract domain.InputContract, resolved domain.InputBinding) string {
	return bindingSQL(path, columns, contract, resolved, true)
}

func bindingSQL(path string, columns []domain.Column, contract domain.InputContract, resolved domain.InputBinding, includeOrdinal bool) string {
	declared := map[string]domain.ColumnType{}
	for _, column := range contract.Schema {
		declared[column.Name] = column.Type
	}
	renames := map[string]string{}
	var missing []string
	for _, mapping := range resolved.ColumnMappings {
		if mapping.Missing {
			missing = append(missing, mapping.ExpectedName)
		} else {
			renames[mapping.ActualName] = mapping.ExpectedName
		}
	}
	var expressions []string
	for _, column := range columns {
		name := column.Name
		if target, ok := renames[name]; ok {
			name = target
		}
		value := quoteIdent(column.Name)
		if declared[name] == domain.ColumnTypeString && column.Type != domain.ColumnTypeString && column.Type != domain.ColumnTypeUnknown {
			value = "CAST(" + value + " AS VARCHAR)"
		}
		expressions = append(expressions, value+" AS "+quoteIdent(name))
	}
	for _, name := range missing {
		typ := "VARCHAR"
		for _, column := range contract.Schema {
			if column.Name != name {
				continue
			}
			switch column.Type {
			case domain.ColumnTypeInteger:
				typ = "BIGINT"
			case domain.ColumnTypeFloat:
				typ = "DOUBLE"
			case domain.ColumnTypeBoolean:
				typ = "BOOLEAN"
			case domain.ColumnTypeDate:
				typ = "DATE"
			}
		}
		expressions = append(expressions, "CAST(NULL AS "+typ+") AS "+quoteIdent(name))
	}
	if includeOrdinal {
		expressions = append(expressions, quoteIdent(SourceOrdinalColumn)+" AS "+quoteIdent(SourceOrdinalColumn))
	}
	return "SELECT " + strings.Join(expressions, ", ") + " FROM " + SnapshotSource(path)
}

// TransformSQL deliberately supports only operations with matching Go semantics.
// Paths, names and values are quoted, never interpreted as user SQL.
func TransformSQL(path string, columns []domain.Column, spec domain.TransformSpec, total int64) (string, error) {
	return transformSQL(path, columns, spec, total, false)
}

// TransformQuery is TransformSQL for callers that hold a Store.
func (s *Store) TransformQuery(ctx context.Context, path string, columns []domain.Column, spec domain.TransformSpec, total int64) (string, error) {
	_ = ctx
	return transformSQL(path, columns, spec, total, false)
}

func transformSQL(path string, columns []domain.Column, spec domain.TransformSpec, total int64, preserveOrdinal bool) (string, error) {
	source := SnapshotSource(path)
	// columns may include the persisted lineage column so projections can carry
	// it forward, but it is never a user column and must not affect operation
	// semantics (notably whole-row deduplication).
	byName := map[string]domain.Column{}
	for _, column := range columns {
		if column.Name != SourceOrdinalColumn {
			byName[column.Name] = column
		}
	}
	if spec.Op == domain.OpSliceRows {
		start, end := intParam(spec.Params, "start", 0), intParam(spec.Params, "end", -1)
		count := intParam(spec.Params, "count", -1)
		if start < 0 {
			start = 0
		}
		if start > total {
			start = total
		}
		if count > 0 {
			if count > total-start {
				end = total
			} else {
				end = start + count
			}
		}
		if end < 0 || end > total {
			end = total
		}
		if end < start {
			end = start
		}
		return fmt.Sprintf("SELECT * FROM %s LIMIT %d OFFSET %d", source, end-start, start), nil
	}
	switch spec.Op {
	case domain.OpSQL:
		return "", fmt.Errorf("transform: sql steps run in a sandbox; use Store.TransformRelation")
	case domain.OpSortRows:
		return sortSQL(source, columns, byName, spec)
	case domain.OpFilterRows:
		return filterSQL(source, spec)
	case domain.OpDerived:
		return derivedSQL(source, columns, spec)
	case domain.OpSelectColumns:
		return selectColumnsSQL(source, columns, byName, spec)
	case domain.OpRenameColumns:
		return renameColumnsSQL(source, columns, byName, spec)
	case domain.OpAggregate:
		return aggregateSQL(source, byName, spec)
	case domain.OpAssert:
		return assertSQL(source, byName, spec)
	}
	if spec.Op == domain.OpDedupRows {
		keys := []string{}
		if configured, ok := spec.Params["columns"].([]any); ok {
			for _, value := range configured {
				if name, ok := value.(string); ok && name != "" {
					keys = append(keys, name)
				}
			}
		}
		if len(keys) == 0 {
			for _, column := range columns {
				if column.Name != SourceOrdinalColumn {
					keys = append(keys, column.Name)
				}
			}
		}
		for i, name := range keys {
			if _, ok := byName[name]; !ok {
				return "", fmt.Errorf("dedup column %q not found", name)
			}
			keys[i] = quoteIdent(name)
		}
		// Keep original group order even when retaining each group's last row.
		index, first, rank := internalName(columns, "__datamancer_index"), internalName(columns, "__datamancer_first"), internalName(columns, "__datamancer_rank")
		direction := "ASC"
		if spec.Params["keep"] == "last" {
			direction = "DESC"
		}
		selected := []string{}
		for _, column := range columns {
			selected = append(selected, quoteIdent(column.Name))
		}
		partition := strings.Join(keys, ", ")
		orderColumn := index
		if preserveOrdinal {
			// The ordinal is the import-time identity. Use it for both survivor
			// selection and output ordering so duplicate removal is replay-stable.
			orderColumn = quoteIdent(SourceOrdinalColumn)
		}
		return fmt.Sprintf(`WITH indexed AS (SELECT *, row_number() OVER () AS %s FROM %s), ranked AS (
SELECT *, min(%s) OVER (PARTITION BY %s) AS %s,
row_number() OVER (PARTITION BY %s ORDER BY %s %s) AS %s FROM indexed)
SELECT %s FROM ranked WHERE %s = 1 ORDER BY %s`, index, source, orderColumn, partition, first, partition, orderColumn, direction, rank,
			strings.Join(selected, ", "), rank, first), nil
	}
	targets := spec.Columns
	if len(targets) == 0 && spec.Column != "" {
		targets = []string{spec.Column}
	}
	if len(targets) == 0 {
		return "", fmt.Errorf("transform: column is required")
	}
	replacements := map[string]string{}
	var extraName, extraExpression string
	for _, name := range targets {
		column, ok := byName[name]
		if !ok {
			return "", fmt.Errorf("column %q not found", name)
		}
		expression, err := cellExpression(name, column, spec)
		if err != nil {
			return "", err
		}
		output := name
		if len(targets) == 1 && spec.OutputColumn != "" {
			output = spec.OutputColumn
		}
		if err := checkOutputName(columns, output); err != nil {
			return "", err
		}
		if _, exists := byName[output]; exists {
			replacements[output] = expression
		} else {
			extraName, extraExpression = output, expression
		}
	}
	selected := []string{}
	for _, column := range columns {
		expression, replaced := replacements[column.Name]
		if !replaced {
			expression = quoteIdent(column.Name)
		}
		selected = append(selected, expression+" AS "+quoteIdent(column.Name))
	}
	if extraName != "" {
		selected = append(selected, extraExpression+" AS "+quoteIdent(extraName))
	}
	return "SELECT " + strings.Join(selected, ", ") + " FROM " + source, nil
}

// sortSQL reproduces transform.CompareSortValues with a stable original-order
// tiebreak: nulls, then numbers by value, then text bytewise (DuckDB VARCHAR
// comparison is bytewise under the default binary collation). Descending
// reverses the keys but keeps ties in original order, like sort.SliceStable.
func sortSQL(source string, columns []domain.Column, byName map[string]domain.Column, spec domain.TransformSpec) (string, error) {
	name, _ := spec.Params["column"].(string)
	if strings.TrimSpace(name) == "" {
		return "SELECT * FROM " + source, nil
	}
	column, ok := byName[name]
	if !ok {
		return "", fmt.Errorf("sort_rows: column %q not found", name)
	}
	index := internalName(columns, "__datamancer_index")
	v := quoteIdent(name)
	var class, number, text string
	switch column.Type {
	case domain.ColumnTypeString, domain.ColumnTypeUnknown, domain.ColumnTypeBoolean:
		// Booleans print as "true"/"false" in both engines, so they sort as text.
		txt := "CAST(" + v + " AS VARCHAR)"
		matches := "regexp_full_match(" + txt + ", " + quoteLiteral(transform.NumberPattern) + ")"
		class = "CASE WHEN " + v + " IS NULL THEN 0 WHEN " + matches + " THEN 1 ELSE 2 END"
		number = "CASE WHEN " + matches + " THEN TRY_CAST(" + txt + " AS DOUBLE) END"
		text = "CASE WHEN NOT " + matches + " THEN " + txt + " END"
	case domain.ColumnTypeInteger, domain.ColumnTypeFloat:
		// Go prints finite numbers in a NumberPattern form; NaN and ±Inf print
		// as "NaN", "+Inf", "-Inf" and sort as text.
		d := "CAST(" + v + " AS DOUBLE)"
		class = "CASE WHEN " + v + " IS NULL THEN 0 WHEN isfinite(" + d + ") THEN 1 ELSE 2 END"
		number = "CASE WHEN isfinite(" + d + ") THEN " + d + " END"
		text = "CASE WHEN isnan(" + d + ") THEN 'NaN' WHEN " + d + " > 0 THEN '+Inf' WHEN " + d + " < 0 THEN '-Inf' END"
	default:
		// Dates, JSON and other types print differently in Go and DuckDB;
		// compute Go's own sort key through UDFs.
		class = sortClassUDF + "(" + v + ")"
		number = sortNumberUDF + "(" + v + ")"
		text = sortTextUDF + "(" + v + ")"
	}
	direction := "ASC"
	if spec.Params["direction"] == "desc" {
		direction = "DESC"
	}
	selected := []string{}
	for _, c := range columns {
		selected = append(selected, quoteIdent(c.Name))
	}
	return fmt.Sprintf(`WITH indexed AS (SELECT *, row_number() OVER () AS %s FROM %s)
SELECT %s FROM indexed ORDER BY %s %s, %s %s, %s %s, %s ASC`,
		index, source, strings.Join(selected, ", "),
		class, direction, number, direction, text, direction, index), nil
}

// cellExpression computes a cell operation for one column. Go applies cell
// operations to fmt.Sprint text, which equals DuckDB's VARCHAR cast for text,
// integer and boolean columns, so those use native SQL. Floats, decimals,
// dates and JSON print differently, and parse_date/parse_json have no native
// equivalent: those call transform.Cell through a cell UDF.
func cellExpression(name string, column domain.Column, spec domain.TransformSpec) (string, error) {
	if pattern, _ := spec.Params["pattern"].(string); pattern != "" &&
		(spec.Op == domain.OpExtractRegex || spec.Op == domain.OpValidateRegex) {
		if _, err := regexp.Compile(pattern); err != nil {
			return "", fmt.Errorf("transform: invalid regex: %w", err)
		}
	}
	if err := transform.ValidateOperation(spec.Op); err != nil {
		return "", err
	}
	if spec.Op == domain.OpCast {
		return castExpression(name, column, spec)
	}
	if spec.Op == domain.OpParseNumber || spec.Op == domain.OpParseCurrency {
		scale, exact, err := transform.DecimalScale(spec.Op, spec.Params)
		if err != nil {
			return "", err
		}
		if exact {
			text := "coalesce(" + goTextSQL(column) + ", '')"
			if spec.Op == domain.OpParseCurrency {
				text = currencyStripSQL(text)
			}
			return parseDecimalSQL(text, scale), nil
		}
	}
	if (column.Type == domain.ColumnTypeInteger && transform.IntegerTextNoOp(spec.Op)) ||
		(column.Type == domain.ColumnTypeBoolean && transform.BooleanTextNoOp(spec.Op)) {
		// transform.KeepsValue: the column keeps its values and type.
		return quoteIdent(name), nil
	}
	native := spec.Op != domain.OpParseDate && spec.Op != domain.OpParseJSON
	switch column.Type {
	case domain.ColumnTypeString, domain.ColumnTypeUnknown, domain.ColumnTypeInteger, domain.ColumnTypeBoolean:
	default:
		native = false
	}
	if native {
		expression, err := cellSQL("coalesce(CAST("+quoteIdent(name)+" AS VARCHAR), '')", spec)
		if !errors.Is(err, ErrUnsupportedTransform) {
			if err != nil || spec.Op == domain.OpFill {
				return expression, err
			}
			// Like transform.Cell, a null stays null; only fill_null fills it.
			return "CASE WHEN " + quoteIdent(name) + " IS NOT NULL THEN " + expression + " END", nil
		}
	}
	return cellUDFSQL(spec, name)
}

// internalName returns base, suffixed if needed so it differs from every
// column name (DuckDB compares names case-insensitively).
func internalName(columns []domain.Column, base string) string {
	name := base
	for n := 2; ; n++ {
		taken := false
		for _, c := range columns {
			if strings.EqualFold(c.Name, name) {
				taken = true
				break
			}
		}
		if !taken {
			return name
		}
		name = fmt.Sprintf("%s_%d", base, n)
	}
}

// checkOutputName rejects output names that differ from an existing column
// only by case: DuckDB column names are case-insensitive, so both cannot exist.
func checkOutputName(columns []domain.Column, output string) error {
	for _, existing := range columns {
		if strings.EqualFold(existing.Name, output) && existing.Name != output {
			return fmt.Errorf("transform: output column %q differs from existing column %q only by case", output, existing.Name)
		}
	}
	return nil
}

// parseNumberSQL mirrors transform's parseNumber: trim, drop commas, accept
// NumberPattern only, and null out-of-range values.
func parseNumberSQL(value string) string {
	cleaned := "replace(" + unicodeTrim(value) + ", ',', '')"
	parsed := "TRY_CAST(" + cleaned + " AS DOUBLE)"
	return "CASE WHEN regexp_full_match(" + cleaned + ", " + quoteLiteral(transform.NumberPattern) + ") AND isfinite(" + parsed + ") THEN " + parsed + " END"
}

// currencyStripSQL mirrors transform's stripCurrency.
func currencyStripSQL(value string) string {
	return "regexp_replace(" + unicodeTrim(value) + ", " + quoteLiteral("["+regexp.QuoteMeta(transform.CurrencySymbols)+",]") + ", '', 'g')"
}

// parseDecimalSQL mirrors transform's parseDecimal: plain decimal text with
// at most scale fractional digits and 38-scale integer digits becomes a
// DECIMAL(38, scale); anything else is null, never rounded.
func parseDecimalSQL(value string, scale int) string {
	cleaned := "replace(" + unicodeTrim(value) + ", ',', '')"
	unsigned := "ltrim(" + cleaned + ", '+-')"
	whole := "ltrim(split_part(" + unsigned + ", '.', 1), '0')"
	fraction := "split_part(" + unsigned + ", '.', 2)"
	// Rebuild a canonical literal so the cast never depends on DuckDB's
	// leniency for forms such as "+.5" or "5.".
	literal := "CASE WHEN starts_with(" + cleaned + ", '-') THEN '-' ELSE '' END || CASE WHEN " + whole + " = '' THEN '0' ELSE " + whole + " END"
	if scale > 0 {
		literal += " || '.' || rpad(" + fraction + ", " + fmt.Sprint(scale) + ", '0')"
	}
	return fmt.Sprintf("CASE WHEN regexp_full_match(%s, %s) AND length(%s) <= %d AND length(%s) <= %d THEN CAST(%s AS DECIMAL(%d,%d)) END",
		cleaned, quoteLiteral(transform.DecimalPattern), fraction, scale, whole, transform.DecimalPrecision-scale,
		literal, transform.DecimalPrecision, scale)
}

// goSpaceClass is unicode.IsSpace / fmt's space set, as a regex class.
const goSpaceClass = `[\t\n\v\f\r \x{85}\p{Z}]`

// unicodeTrim matches strings.TrimSpace, not DuckDB's ASCII-space-only trim.
func unicodeTrim(value string) string {
	return "regexp_replace(" + value + ", " + quoteLiteral(`^[\t\n\v\f\r\x{0085}\p{Z}]+|[\t\n\v\f\r\x{0085}\p{Z}]+$`) + ", '', 'g')"
}

// goUpper matches strings.ToUpper. DuckDB and Go both map case one rune at a
// time and agree on every code point except U+00DF (ß), which DuckDB maps to
// U+1E9E (ẞ) while Go leaves it unchanged; see TestCaseMappingMatchesGo. So
// uppercase the segments between each ß and rejoin them. lower() needs no
// adjustment.
func goUpper(value string) string {
	return "array_to_string(list_transform(string_split(" + value + ", 'ß'), segment -> upper(segment)), 'ß')"
}

func cellSQL(value string, spec domain.TransformSpec) (string, error) {
	switch spec.Op {
	case domain.OpTrim:
		return unicodeTrim(value), nil
	case domain.OpLowerCase:
		return "lower(" + value + ")", nil
	case domain.OpUpperCase:
		return goUpper(value), nil
	case domain.OpTitleCase:
		return titleCaseSQL(value), nil
	case domain.OpReplace:
		return replaceSQL(value, spec.Params)
	case domain.OpFill:
		return "CASE WHEN " + value + " = '' THEN " + quoteLiteral(textParam(spec.Params, "value")) + " ELSE " + value + " END", nil
	case domain.OpMapEnum:
		return mapEnumSQL(value, spec.Params), nil
	case domain.OpValidateEmail:
		return "CASE WHEN regexp_full_match(" + value + ", " + quoteLiteral(transform.EmailPattern) + ") THEN " + value + " ELSE NULL END", nil
	case domain.OpExtractDomain:
		return "CASE WHEN strpos(" + value + ", '@') > 0 THEN substr(" + value + ", strpos(" + value + ", '@') + 1) ELSE NULL END", nil
	case domain.OpParseNumber:
		return parseNumberSQL(value), nil
	case domain.OpParseCurrency:
		return parseNumberSQL(currencyStripSQL(value)), nil
	case domain.OpValidateURL:
		return "CASE WHEN regexp_full_match(" + value + ", " + quoteLiteral(transform.URLPattern) + ") THEN " + value + " END", nil
	case domain.OpSplit:
		return splitSQL(value, spec.Params), nil
	case domain.OpExtractRegex, domain.OpValidateRegex:
		return regexSQL(value, spec.Op, textParam(spec.Params, "pattern"))
	case domain.OpParseBoolean:
		normalized := "lower(" + unicodeTrim(value) + ")"
		return "CASE WHEN " + normalized + " IN ('true','yes','1','on') THEN TRUE WHEN " + normalized + " IN ('false','no','0','off') THEN FALSE ELSE NULL END", nil
	default:
		return "", ErrUnsupportedTransform
	}
}

func textParam(params map[string]any, key string) string {
	text, _ := params[key].(string)
	return text
}

// titleCaseSQL matches strings.Fields, then upper-cases each word's first
// rune and lower-cases the rest, joined by single spaces.
func titleCaseSQL(value string) string {
	words := "regexp_split_to_array(" + unicodeTrim(value) + ", " + quoteLiteral(goSpaceClass+"+") + ")"
	return "array_to_string(list_transform(" + words + ", word -> " + goUpper("substr(word, 1, 1)") + " || lower(substr(word, 2))), ' ')"
}

func replaceSQL(value string, params map[string]any) (string, error) {
	if textParam(params, "from") == "" {
		return value, nil
	}
	exact, err := transform.ReplaceExact(params)
	if err != nil {
		return "", err
	}
	from, to := quoteLiteral(textParam(params, "from")), quoteLiteral(textParam(params, "to"))
	if exact {
		// encode compares bytes, so collation cannot make unequal text match.
		return "CASE WHEN encode(" + value + ") = encode(" + from + ") THEN " + to + " ELSE " + value + " END", nil
	}
	return "replace(" + value + ", " + from + ", " + to + ")", nil
}

func mapEnumSQL(value string, params map[string]any) string {
	mapping, ok := params["mapping"].(map[string]any)
	if !ok || len(mapping) == 0 {
		return value
	}
	keys := make([]string, 0, len(mapping))
	for key := range mapping {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var expression strings.Builder
	expression.WriteString("CASE " + value)
	for _, key := range keys {
		expression.WriteString(" WHEN " + quoteLiteral(key) + " THEN " + quoteLiteral(fmt.Sprint(mapping[key])))
	}
	expression.WriteString(" ELSE " + value + " END")
	return expression.String()
}

func splitSQL(value string, params map[string]any) string {
	sep := textParam(params, "sep")
	if sep == "" {
		sep = ","
	}
	index := intParam(params, "index", 0)
	if index < 0 {
		return "CAST(NULL AS VARCHAR)"
	}
	return unicodeTrim(fmt.Sprintf("string_split(%s, %s)[%d]", value, quoteLiteral(sep), index+1))
}

func regexSQL(value string, op domain.TransformOp, pattern string) (string, error) {
	if pattern == "" {
		return value, nil
	}
	if _, err := regexp.Compile(pattern); err != nil {
		return "", fmt.Errorf("transform: invalid regex: %w", err)
	}
	if op == domain.OpExtractRegex {
		// Leftmost match; an empty match is null.
		return "nullif(regexp_extract(" + value + ", " + quoteLiteral(pattern) + "), '')", nil
	}
	// Empty values pass through; otherwise null unless the pattern matches.
	return "CASE WHEN " + value + " = '' OR regexp_matches(" + value + ", " + quoteLiteral(pattern) + ") THEN " + value + " END", nil
}

func intParam(params map[string]any, key string, fallback int64) int64 {
	switch value := params[key].(type) {
	case int:
		return int64(value)
	case int64:
		return value
	case float64:
		if value >= -float64(1<<63) && value < float64(1<<63) {
			return int64(value)
		}
	case string:
		if parsed, err := strconv.ParseInt(value, 10, 64); err == nil {
			return parsed
		}
	}
	return fallback
}
