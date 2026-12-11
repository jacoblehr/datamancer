package duckdb

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"refinery/src/backend/domain"
	"refinery/src/backend/transform"
)

// ErrUnsupportedTransform is internal: an expression or operation has no
// native SQL form and is routed to a Go UDF instead. It never escapes
// TransformSQL/TransformQuery.
var ErrUnsupportedTransform = errors.New("no native SQL form")

func SnapshotSource(path string) string { return "read_parquet(" + quoteLiteral(path) + ")" }

// BindingSQL projects a previously validated one-to-one mapping. The server
// remains responsible for validating approval IDs, types and rename collisions.
func BindingSQL(path string, columns []domain.Column, contract domain.InputContract, resolved domain.InputBinding) string {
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
		expressions = append(expressions, quoteIdent(column.Name)+" AS "+quoteIdent(name))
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
			}
		}
		expressions = append(expressions, "CAST(NULL AS "+typ+") AS "+quoteIdent(name))
	}
	return "SELECT " + strings.Join(expressions, ", ") + " FROM " + SnapshotSource(path)
}

// TransformSQL deliberately supports only operations with matching Go semantics.
// Paths, names and values are quoted, never interpreted as user SQL.
func TransformSQL(path string, columns []domain.Column, spec domain.TransformSpec, total int64) (string, error) {
	return transformSQL(path, columns, spec, total, nil)
}

// TransformQuery is TransformSQL with every operation supported: derived
// expressions the DSL compiler cannot translate are evaluated in Go through a
// UDF, with their column type chosen by scanning the input.
func (s *Store) TransformQuery(ctx context.Context, path string, columns []domain.Column, spec domain.TransformSpec, total int64) (string, error) {
	return transformSQL(path, columns, spec, total, func(source, kindCall string) (string, error) {
		return s.derivedType(ctx, source, kindCall)
	})
}

// derivedType maps the result kinds of every row to one column type: all
// booleans → BOOLEAN, all numbers → DOUBLE (BIGINT if all integers),
// otherwise VARCHAR holding Go's text. Nulls do not affect the choice.
func (s *Store) derivedType(ctx context.Context, source, kindCall string) (string, error) {
	var kinds int64
	if err := s.db.QueryRowContext(ctx, "SELECT coalesce(bit_or(1 << "+kindCall+"), 0) FROM "+source).Scan(&kinds); err != nil {
		return "", fmt.Errorf("transform: %w", err)
	}
	kinds &^= 1 << kindNull
	switch kinds {
	case 1 << kindBool:
		return "BOOLEAN", nil
	case 1 << kindInt:
		return "BIGINT", nil
	case 1 << kindFloat, 1<<kindFloat | 1<<kindInt:
		return "DOUBLE", nil
	}
	return "VARCHAR", nil
}

func transformSQL(path string, columns []domain.Column, spec domain.TransformSpec, total int64, resolve TypeResolver) (string, error) {
	source := SnapshotSource(path)
	byName := map[string]domain.Column{}
	for _, column := range columns {
		byName[column.Name] = column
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
		return filterSQL(source, byName, spec)
	case domain.OpDerived:
		return derivedSQL(source, columns, byName, spec, resolve)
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
				keys = append(keys, column.Name)
			}
		}
		for i, name := range keys {
			if _, ok := byName[name]; !ok {
				return "", fmt.Errorf("dedup column %q not found", name)
			}
			keys[i] = quoteIdent(name)
		}
		// Keep original group order even when retaining each group's last row.
		index, first, rank := internalName(columns, "__refinery_index"), internalName(columns, "__refinery_first"), internalName(columns, "__refinery_rank")
		direction := "ASC"
		if spec.Params["keep"] == "last" {
			direction = "DESC"
		}
		selected := []string{}
		for _, column := range columns {
			selected = append(selected, quoteIdent(column.Name))
		}
		partition := strings.Join(keys, ", ")
		return fmt.Sprintf(`WITH indexed AS (SELECT *, row_number() OVER () AS %s FROM %s), ranked AS (
SELECT *, min(%s) OVER (PARTITION BY %s) AS %s,
row_number() OVER (PARTITION BY %s ORDER BY %s %s) AS %s FROM indexed)
SELECT %s FROM ranked WHERE %s = 1 ORDER BY %s`, index, source, index, partition, first, partition, index, direction, rank,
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
	index := internalName(columns, "__refinery_index")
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
	native := spec.Op != domain.OpParseDate && spec.Op != domain.OpParseJSON
	switch column.Type {
	case domain.ColumnTypeString, domain.ColumnTypeUnknown, domain.ColumnTypeInteger, domain.ColumnTypeBoolean:
	default:
		native = false
	}
	if native {
		expression, err := cellSQL("coalesce(CAST("+quoteIdent(name)+" AS VARCHAR), '')", spec)
		if !errors.Is(err, ErrUnsupportedTransform) {
			return expression, err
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
	text := func(key string) string { result, _ := spec.Params[key].(string); return result }
	switch spec.Op {
	case domain.OpTrim:
		return unicodeTrim(value), nil
	case domain.OpLowerCase:
		return "lower(" + value + ")", nil
	case domain.OpUpperCase:
		return goUpper(value), nil
	case domain.OpReplace:
		if text("from") == "" {
			return value, nil
		}
		return "replace(" + value + ", " + quoteLiteral(text("from")) + ", " + quoteLiteral(text("to")) + ")", nil
	case domain.OpFill:
		return "CASE WHEN " + value + " = '' THEN " + quoteLiteral(text("value")) + " ELSE " + value + " END", nil
	case domain.OpMapEnum:
		mapping, ok := spec.Params["mapping"].(map[string]any)
		if !ok || len(mapping) == 0 {
			return value, nil
		}
		keys := []string{}
		for key := range mapping {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		expression := "CASE " + value
		for _, key := range keys {
			expression += " WHEN " + quoteLiteral(key) + " THEN " + quoteLiteral(fmt.Sprint(mapping[key]))
		}
		return expression + " ELSE " + value + " END", nil
	case domain.OpValidateEmail:
		pattern := `^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`
		return "CASE WHEN regexp_full_match(" + value + ", " + quoteLiteral(pattern) + ") THEN " + value + " ELSE NULL END", nil
	case domain.OpExtractDomain:
		return "CASE WHEN strpos(" + value + ", '@') > 0 THEN substr(" + value + ", strpos(" + value + ", '@') + 1) ELSE NULL END", nil
	case domain.OpParseNumber:
		return parseNumberSQL(value), nil
	case domain.OpParseCurrency:
		stripped := "regexp_replace(" + unicodeTrim(value) + ", " + quoteLiteral("["+regexp.QuoteMeta(transform.CurrencySymbols)+",]") + ", '', 'g')"
		return parseNumberSQL(stripped), nil
	case domain.OpValidateURL:
		return "CASE WHEN regexp_full_match(" + value + ", " + quoteLiteral(transform.URLPattern) + ") THEN " + value + " END", nil
	case domain.OpTitleCase:
		// strings.Fields, then upper-case each word's first rune and lower-case
		// the rest, joined by single spaces.
		words := "regexp_split_to_array(" + unicodeTrim(value) + ", " + quoteLiteral(goSpaceClass+"+") + ")"
		return "array_to_string(list_transform(" + words + ", word -> " + goUpper("substr(word, 1, 1)") + " || lower(substr(word, 2))), ' ')", nil
	case domain.OpSplit:
		sep := text("sep")
		if sep == "" {
			sep = ","
		}
		index := intParam(spec.Params, "index", 0)
		if index < 0 {
			return "CAST(NULL AS VARCHAR)", nil
		}
		return unicodeTrim(fmt.Sprintf("string_split(%s, %s)[%d]", value, quoteLiteral(sep), index+1)), nil
	case domain.OpExtractRegex, domain.OpValidateRegex:
		pattern := text("pattern")
		if pattern == "" {
			return value, nil
		}
		if _, err := regexp.Compile(pattern); err != nil {
			return "", fmt.Errorf("transform: invalid regex: %w", err)
		}
		if spec.Op == domain.OpExtractRegex {
			// Leftmost match; an empty match is null.
			return "nullif(regexp_extract(" + value + ", " + quoteLiteral(pattern) + "), '')", nil
		}
		// Empty values pass through; otherwise null unless the pattern matches.
		return "CASE WHEN " + value + " = '' OR regexp_matches(" + value + ", " + quoteLiteral(pattern) + ") THEN " + value + " END", nil
	case domain.OpParseBoolean:
		normalized := "lower(" + unicodeTrim(value) + ")"
		return "CASE WHEN " + normalized + " IN ('true','yes','1','on') THEN TRUE WHEN " + normalized + " IN ('false','no','0','off') THEN FALSE ELSE NULL END", nil
	default:
		return "", ErrUnsupportedTransform
	}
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
