// Package catalog describes, in machine-readable form, what a workflow.v1
// recipe may contain: the step operations with their parameters, a JSON Schema
// for the recipe, and a structural validator that reports errors per step.
//
// It exists so that tools and assistants can write recipes without guessing.
// It adds no execution path or step rules of its own beyond the published
// parameter schema: each well-formed step is then checked by the engine
// (duckdb.CheckStep) and the recipe by workflow.Compile, and tests tie the
// catalog to the engine (every operation the engine accepts has an entry,
// and vice versa).
package catalog

import (
	"maps"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
)

// Param describes one entry of a step's params map.
type Param struct {
	Name string `json:"name"`
	Type string `json:"type"` // string, integer, number, string[], map, object[]
	// ItemProperties, for object[], closes each item to these JSON Schema properties.
	ItemProperties map[string]any `json:"-"`
	Required       bool           `json:"required,omitempty"`
	Enum           []string       `json:"enum,omitempty"`
	Description    string         `json:"description"`
}

// Step describes one transform operation (the `op` of a `type: transform` step).
type Step struct {
	Op       domain.TransformOp `json:"op"`
	Category string             `json:"category"`
	Summary  string             `json:"summary"`
	// Target is "column" when the step needs `column` or `columns`, "derived"
	// when it needs `outputColumn` plus params.expression, and "none" otherwise.
	Target string `json:"target"`
	// OutputColumn reports that `outputColumn` may write the result to a new
	// column instead of overwriting the source column.
	OutputColumn bool    `json:"outputColumn,omitempty"`
	Params       []Param `json:"params,omitempty"`
	// Example is a complete step as it appears under `steps:` in a recipe.
	Example map[string]any `json:"example"`
	// Notes lists behaviour an author is likely to trip over.
	Notes []string `json:"notes,omitempty"`
}

const (
	TargetColumn  = "column"
	TargetDerived = "derived"
	TargetNone    = "none"
)

func example(op, id string, fields map[string]any) map[string]any {
	m := map[string]any{"id": id, "type": "transform", "op": op}
	maps.Copy(m, fields)
	return m
}

func cleaning(op domain.TransformOp, summary string) Step {
	return Step{
		Op: op, Category: "cleaning", Summary: summary, Target: TargetColumn, OutputColumn: true,
		Example: example(string(op), string(op)+"-name", map[string]any{"column": "name"}),
	}
}

// mappingProperties is the JSON Schema of each key a compare mapping accepts.
func mappingProperties(keys []string) map[string]any {
	out := map[string]any{}
	for _, key := range keys {
		schema := map[string]any{"type": "string"}
		switch key {
		case "absolute", "relative":
			schema = map[string]any{"type": "number", "minimum": 0}
		case "normalization":
			schema["enum"] = anyStrings(domain.CompareKeyNormalizations)
		case "cast":
			schema["enum"] = anyStrings(domain.CastTypes)
		case "expected_expression", "actual_expression", "timezone":
			schema = map[string]any{"type": []any{"string", "null"}}
		}
		out[key] = schema
	}
	return out
}

func anyStrings(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

// Steps returns every operation a recipe step may use, in a stable order.
func Steps() []Step {
	text := func(name, description string, required bool) Param {
		return Param{Name: name, Type: "string", Required: required, Description: description}
	}
	return []Step{
		cleaning(domain.OpTrim, "Remove leading and trailing whitespace."),
		cleaning(domain.OpLowerCase, "Convert text to lower case."),
		cleaning(domain.OpUpperCase, "Convert text to upper case."),
		cleaning(domain.OpTitleCase, "Capitalise the first letter of each word."),
		{
			Op: domain.OpReplace, Category: "cleaning", Summary: "Replace matching text within cells or replace only whole-cell matches.",
			Target: TargetColumn, OutputColumn: true,
			Params: []Param{
				text("from", "Literal, case-sensitive text to find.", true),
				text("to", "Replacement text. May be empty.", false),
				{Name: "mode", Type: "string", Enum: []string{"substring", "exact"}, Description: "Substring (default) replaces every occurrence. Exact requires the entire cell to match."},
			},
			Example: example("replace", "dash-to-space", map[string]any{"column": "phone", "params": map[string]any{"from": "-", "to": " "}}),
		},
		{
			Op: domain.OpFill, Category: "cleaning", Summary: "Replace empty values (null or blank text) with a fixed value. Other cleaning steps leave empty cells empty.",
			Target: TargetColumn, OutputColumn: true,
			Params:  []Param{text("value", "Value to use where the cell is empty.", true)},
			Example: example("fill_null", "fill-region", map[string]any{"column": "region", "params": map[string]any{"value": "unknown"}}),
		},
		{
			Op: domain.OpMapEnum, Category: "cleaning", Summary: "Map listed values to canonical ones.",
			Target: TargetColumn, OutputColumn: true,
			Params:  []Param{{Name: "mapping", Type: "map", Required: true, Description: "Object of {existing value: replacement}. Unlisted values are kept; empty (null) cells stay empty, so use fill_null for them."}},
			Example: example("map_enum", "country-codes", map[string]any{"column": "country", "params": map[string]any{"mapping": map[string]any{"USA": "US", "United States": "US"}}}),
		},
		{
			Op: domain.OpParseDate, Category: "parsing", Summary: "Parse text dates into typed dates (or timestamps); values that do not match become empty.",
			Target: TargetColumn, OutputColumn: true,
			Params: []Param{
				text("format", "The input format in strftime codes, e.g. %d/%m/%Y. Unambiguous dates, year-first (2025-04-03) or with a written month (3 Apr 2025), are always read; the format adds the one form, such as day/month, that cannot be read without it.", false),
				{Name: "outputType", Type: "string", Enum: []string{"date", "timestamp"}, Description: "Default date: the calendar date as written, time of day dropped. timestamp keeps the time; text with a UTC offset (Z, +02:00) is converted to UTC."},
				text("outputFormat", "Return text in this strftime format instead of a typed date, e.g. %d %b %Y.", false),
			},
			Example: example("parse_date", "order-date", map[string]any{"column": "order_date", "params": map[string]any{"format": "%d/%m/%Y"}}),
			Notes: []string{
				"Day/month order is never guessed: 03/04/2025 needs a format.",
				"Values that do not match become empty and are counted in the run's emptied-values warnings.",
			},
		},
		{
			Op: domain.OpParseNumber, Category: "parsing", Summary: "Parse plain decimal text into numbers, removing thousands separators.",
			Target: TargetColumn, OutputColumn: true,
			Params:  []Param{{Name: "scale", Type: "integer", Description: "Decimal places (0-18) for an exact DECIMAL result; values with more decimal places become empty instead of being rounded. Omit for a floating-point (DOUBLE) result."}},
			Example: example("parse_number", "amount-number", map[string]any{"column": "amount"}),
		},
		{
			Op: domain.OpParseCurrency, Category: "parsing", Summary: "Parse currency text such as $1,234.50 into an exact decimal amount.",
			Target: TargetColumn, OutputColumn: true,
			Params:  []Param{{Name: "scale", Type: "integer", Description: "Decimal places (0-18). Default 2. Values with more decimal places become empty instead of being rounded."}},
			Example: example("parse_currency", "price-number", map[string]any{"column": "price"}),
			Notes:   []string{"The result is a DECIMAL, so sums and comparisons are exact (no floating-point rounding)."},
		},
		{
			Op: domain.OpParseBoolean, Category: "parsing", Summary: "Parse yes/no, true/false and similar text into booleans.",
			Target: TargetColumn, OutputColumn: true,
			Example: example("parse_boolean", "active-flag", map[string]any{"column": "active"}),
		},
		{
			Op: domain.OpParseJSON, Category: "parsing", Summary: "Parse JSON text, optionally extracting one key.",
			Target: TargetColumn, OutputColumn: true,
			Params:  []Param{text("key", "Key to extract from the parsed object.", false)},
			Example: example("parse_json", "plan-name", map[string]any{"column": "meta", "outputColumn": "plan", "params": map[string]any{"key": "plan"}}),
		},
		{
			Op: domain.OpExtractDomain, Category: "extraction", Summary: "Extract the domain from an email address or URL.",
			Target: TargetColumn, OutputColumn: true,
			Example: example("extract_domain", "email-domain", map[string]any{"column": "email", "outputColumn": "domain"}),
		},
		{
			Op: domain.OpExtractRegex, Category: "extraction", Summary: "Extract the first match (or first capture group) of a regular expression.",
			Target: TargetColumn, OutputColumn: true,
			Params:  []Param{text("pattern", "Regular expression (Go RE2 syntax).", true)},
			Example: example("extract_regex", "order-number", map[string]any{"column": "reference", "outputColumn": "order_no", "params": map[string]any{"pattern": "ORD-(\\d+)"}}),
		},
		{
			Op: domain.OpSplit, Category: "extraction", Summary: "Split text on a separator and keep one part.",
			Target: TargetColumn, OutputColumn: true,
			Params: []Param{
				text("sep", "Separator text.", true),
				{Name: "index", Type: "integer", Description: "Zero-based part to keep. Default 0."},
			},
			Example: example("split", "first-name", map[string]any{"column": "name", "outputColumn": "first_name", "params": map[string]any{"sep": " ", "index": 0}}),
		},
		{
			Op: domain.OpValidateEmail, Category: "validation", Summary: "Blank out values that are not valid email addresses.",
			Target: TargetColumn, OutputColumn: true,
			Example: example("validate_email", "valid-email", map[string]any{"column": "email"}),
		},
		{
			Op: domain.OpValidateURL, Category: "validation", Summary: "Blank out values that are not valid URLs.",
			Target: TargetColumn, OutputColumn: true,
			Example: example("validate_url", "valid-url", map[string]any{"column": "website"}),
		},
		{
			Op: domain.OpValidateRegex, Category: "validation", Summary: "Blank out values that do not match a regular expression.",
			Target: TargetColumn, OutputColumn: true,
			Params:  []Param{text("pattern", "Regular expression (Go RE2 syntax).", true)},
			Example: example("validate_regex", "valid-sku", map[string]any{"column": "sku", "params": map[string]any{"pattern": "^[A-Z]{3}-\\d{4}$"}}),
		},
		{
			Op: domain.OpDerived, Category: "derived", Summary: "Compute a new column from an expression over other columns.",
			Target: TargetDerived,
			Params: []Param{
				text("expression", "A SQL expression over the input's columns, e.g. round(price * quantity, 2) or CASE WHEN qty > 10 THEN 'bulk' ELSE 'small' END. See `datamancer-backend steps --json` expressions.", true),
			},
			Example: example("derived", "line-total", map[string]any{
				"outputColumn": "total", "params": map[string]any{"expression": "round(price * quantity, 2)"}}),
			Notes: []string{
				"outputColumn is required and names the new column.",
			},
		},
		{
			Op: domain.OpCast, Category: "shape", Summary: "Convert a column to another type; values that cannot convert become empty.",
			Target:  TargetColumn,
			Params:  []Param{{Name: "type", Type: "string", Required: true, Enum: domain.CastTypes, Description: "Target type."}},
			Example: example("cast", "quantity-int", map[string]any{"column": "quantity", "params": map[string]any{"type": "integer"}}),
		},
		{
			Op: domain.OpFilterRows, Category: "rows", Summary: "Keep or remove rows where an expression is true.",
			Target: TargetNone,
			Params: []Param{
				text("expression", "A SQL condition evaluated per row, e.g. status IN ('paid', 'shipped') AND amount > 0. See the expressions section of `datamancer-backend steps --json`.", true),
				{Name: "mode", Type: "string", Enum: []string{"keep", "remove"}, Description: "Keep (default) or remove matching rows. An empty (NULL) result counts as not true: keep drops those rows and remove keeps them."},
			},
			Example: example("filter_rows", "active-only", map[string]any{"params": map[string]any{"expression": "status = 'active'"}}),
		},
		{
			Op: domain.OpDedupRows, Category: "rows", Summary: "Remove duplicate rows, optionally by key columns.",
			Target: TargetNone,
			Params: []Param{
				{Name: "columns", Type: "string[]", Description: "Key columns. Omit to compare whole rows."},
				{Name: "keep", Type: "string", Enum: []string{"first", "last"}, Description: "Which duplicate to keep. Default first."},
			},
			Example: example("dedup_rows", "dedup-email", map[string]any{"params": map[string]any{"columns": []any{"email"}}}),
			Notes:   []string{"Null key values are treated as equal, so rows whose keys are all empty count as duplicates of each other (join, by contrast, never matches a null key)."},
		},
		{
			Op: domain.OpSortRows, Category: "rows", Summary: "Sort rows by one column; ties keep their original order.",
			Target: TargetNone,
			Params: []Param{
				text("column", "Column to sort by.", true),
				{Name: "direction", Type: "string", Enum: []string{"asc", "desc"}, Description: "Default asc."},
			},
			Example: example("sort_rows", "sort-date", map[string]any{"params": map[string]any{"column": "order_date", "direction": "desc"}}),
		},
		{
			Op: domain.OpSliceRows, Category: "rows", Summary: "Keep a range of rows.",
			Target: TargetNone,
			Params: []Param{
				{Name: "start", Type: "integer", Description: "First row, zero-based. Default 0."},
				{Name: "end", Type: "integer", Description: "End row (exclusive). Default: to the end."},
				{Name: "count", Type: "integer", Description: "Number of rows to keep."},
			},
			Example: example("slice_rows", "first-100", map[string]any{"params": map[string]any{"count": 100}}),
		},
		{
			Op: domain.OpSelectColumns, Category: "shape", Summary: "Keep or drop the listed columns.",
			Target: TargetNone,
			Params: []Param{
				{Name: "columns", Type: "string[]", Required: true, Description: "Columns to keep or drop."},
				{Name: "mode", Type: "string", Enum: []string{"keep", "drop"}, Description: "Default keep."},
			},
			Example: example("select_columns", "drop-notes", map[string]any{"params": map[string]any{"columns": []any{"notes"}, "mode": "drop"}}),
		},
		{
			Op: domain.OpRenameColumns, Category: "shape", Summary: "Rename columns.",
			Target:  TargetNone,
			Params:  []Param{{Name: "mapping", Type: "map", Required: true, Description: "Object of {old name: new name}."}},
			Example: example("rename_columns", "rename", map[string]any{"params": map[string]any{"mapping": map[string]any{"cust_nm": "customer"}}}),
		},
		{
			Op: domain.OpAggregate, Category: "shape", Summary: "Group rows and summarise them.",
			Target: TargetNone,
			Params: []Param{
				{Name: "groupBy", Type: "string[]", Description: "Columns to group by."},
				{Name: "aggregations", Type: "object[]", Required: true, Description: "Items of {fn, column, as}. fn is count, count_distinct, sum, avg, min or max; count may omit column."},
				text("pivotBy", "Optional column whose categories become output columns.", false),
			},
			Example: example("aggregate", "by-region", map[string]any{"params": map[string]any{
				"groupBy":      []any{"region"},
				"aggregations": []any{map[string]any{"fn": "sum", "column": "amount", "as": "total"}},
			}}),
		},
		{
			Op: domain.OpJoin, Category: "combine", Summary: "Join a reference input on key columns.",
			Target: TargetNone,
			Params: []Param{
				text("input", "ID of the named input (an `inputs:` entry supplied with --input NAME=FILE) to join.", false),
				{Name: "on", Type: "string[]", Required: true, Description: "Key columns that exist in both datasets."},
				{Name: "how", Type: "string", Enum: []string{"inner", "left"}, Description: "Default inner."},
				{Name: "matches", Type: "string", Enum: []string{"one", "many"}, Description: "Default one: the run fails if the reference repeats a key, because each repeat would add rows. many keeps one output row per match."},
			},
			Example: example("join", "add-prices", map[string]any{"params": map[string]any{"input": "prices", "on": []any{"sku"}, "how": "left"}}),
			Notes: []string{"Set params.input (a run input) or params.dataset (a fixed dataset); recipes should use input.",
				"Keys match with SQL equality: a null key never matches anything (dedup_rows, by contrast, treats null keys as equal)."},
		},
		{
			Op: domain.OpUnion, Category: "combine", Summary: "Append the rows of a reference input, matching columns by name.",
			Target:  TargetNone,
			Params:  []Param{text("input", "ID of the named input to append.", false)},
			Example: example("union", "add-archive", map[string]any{"params": map[string]any{"input": "archive"}}),
			Notes:   []string{"Set params.input (a run input) or params.dataset (a fixed dataset); recipes should use input."},
		},
		{
			Op: domain.OpCompare, Category: "combine", Summary: "Compare the current expected dataset with a named reference input.",
			Target: TargetNone,
			Params: []Param{
				text("input", "Declared named reference input; the current dataset remains the expected side.", true),
				{Name: "keys", Type: "object[]", Required: true, Description: "Positional key mappings with expected and actual column names, and optionally normalization and cast. Other keys are rejected.", ItemProperties: mappingProperties(domain.CompareKeyMappingKeys)},
				{Name: "fields", Type: "object[]", Description: "Optional field mappings with expected and actual; optional absolute and relative tolerance numbers, expected_expression, actual_expression and timezone. timezone is UTC or an IANA zone name and is required when a side is a date and time. With UTC, times without a zone are compared as UTC. With another zone they are read as local times in it; columns whose kind is not recorded (old imports, custom SQL, computed values) and skipped or repeated local times are refused. Other keys are rejected.", ItemProperties: mappingProperties(domain.CompareFieldMappingKeys)},
				{Name: "ignore", Type: "string[]", Description: "Expected/reference columns excluded from automatic comparison."},
				{Name: "reference_steps", Type: "object[]", Description: "Bounded ordered single-input transforms applied only to the reference."},
				{Name: "include_matches", Type: "boolean", Description: "Include matched records as match rows; summary counts are unchanged."},
				{Name: "fail_on", Type: "string[]", Enum: domain.CompareCategories, Description: "Categories that reject the run (default: value_discrepancy, missing, unexpected, duplicate_key). Use [] to make findings advisory."},
			},
			Example: example("compare", "reconcile-customers", map[string]any{"params": map[string]any{
				"input": "reference", "keys": []any{map[string]any{"expected": "customer_id", "actual": "external_id"}},
				"fields": []any{map[string]any{"expected": "full_name", "actual": "full_name"}},
			}}),
			Notes: []string{
				"The expected side is the current pipeline dataset; missing is expected-only and unexpected is reference-only.",
				"Categories are match, value_discrepancy, missing, unexpected, duplicate_key; field results are equal, tolerated, different.",
				"Tolerances are flat keys on the field mapping, written as YAML numbers: {expected: balance, actual: balance, absolute: 0.05} or relative: 0.001. There is no nested tolerance block.",
				"reference_steps cannot bind another input, fixed datasets, nested compare, or multi-input operations.",
			},
		},
		{
			Op: domain.OpReplaceFromInput, Category: "cleaning", Summary: "Replace values in one text column using a named reference input matched by exact text key.",
			Target: TargetColumn,
			Params: []Param{
				text("input", "ID of the declared replacement input (an `inputs:` entry).", true),
				text("key", "Column shared with the replacement input that identifies each row.", true),
				text("value", "Column of the replacement input holding the replacement text.", true),
			},
			Example: example("replace_from_input", "fix-label", map[string]any{"column": "label", "params": map[string]any{"input": "reviewed", "key": "customer_id", "value": "replacement"}}),
			Notes: []string{
				"Set only op, column and params: no outputColumn or columns, and exactly the three params above.",
				"Declare the replacement input once under inputs:. See docs/REPEATABLE-FIXES.md.",
			},
		},
		{
			Op: domain.OpAssert, Category: "checks", Summary: "Pass data through unchanged, or fail the run when a data-quality check is violated.",
			Target: TargetNone,
			Params: []Param{
				{Name: "check", Type: "string", Required: true, Enum: []string{"unique", "not_null", "nonblank", "row_count"}, Description: "Which check to run."},
				{Name: "columns", Type: "string[]", Description: "unique: key columns."},
				text("column", "not_null: the column that must not be null (empty text and spaces pass). nonblank: the column whose values must not be null, empty or whitespace-only.", false),
				{Name: "minPercent", Type: "number", Description: "not_null: required percentage of values that are not null. Default 100."},
				{Name: "min", Type: "integer", Description: "row_count: minimum rows."},
				{Name: "max", Type: "integer", Description: "row_count: maximum rows."},
			},
			Example: example("assert", "unique-id", map[string]any{"params": map[string]any{"check": "unique", "columns": []any{"id"}}}),
			Notes:   []string{"A failed check exits the headless run with code 3 and exports nothing."},
		},
		{
			Op: domain.OpSQL, Category: "advanced", Summary: "Run a SELECT over the table named input in an isolated DuckDB sandbox.",
			Target:  TargetNone,
			Params:  []Param{text("query", "A single SELECT statement reading from the table input.", true)},
			Example: example("sql", "top-customers", map[string]any{"params": map[string]any{"query": "SELECT * FROM input ORDER BY amount DESC LIMIT 10"}}),
			Notes:   []string{"Prefer a dedicated step when one exists; SQL steps are harder to review.", "Values a query leaves empty in a new column (such as a failed TRY_CAST) are not reported; use derived when that warning matters."},
		},
	}
}

// ByOp returns the catalog entry for op.
func ByOp(op domain.TransformOp) (Step, bool) {
	for _, s := range Steps() {
		if s.Op == op {
			return s, true
		}
	}
	return Step{}, false
}

// SQLExpressionDoc describes the typed SQL expressions.
type SQLExpressionDoc struct {
	Functions map[string][]string `json:"functions"`
	Notes     []string            `json:"notes"`
	Examples  []string            `json:"examples"`
	// Cookbook lists common cleaning tasks as expressions. Each one is run
	// against the real engine by a test, so none of them is aspirational.
	Cookbook []CookbookItem `json:"cookbook"`
}

// CookbookItem is one tested recipe: a task and the expression that does it.
type CookbookItem struct {
	Task       string `json:"task"`
	Expression string `json:"expression"`
	Note       string `json:"note,omitempty"`
	// Filter marks a condition for filter_rows; otherwise it is a derived column.
	Filter bool `json:"filter,omitempty"`
}

// Expressions describes the expression language of derived and filter_rows
// steps: SQL, checked by DuckDB and limited to an allow-list. The function list
// comes from that allow-list.
func Expressions() SQLExpressionDoc {
	cookbook := []CookbookItem{}
	for _, entry := range duckdb.SQLExpressionCookbook() {
		cookbook = append(cookbook, CookbookItem{Task: entry.Task, Expression: entry.Expression, Note: entry.Note, Filter: entry.Filter})
	}
	return SQLExpressionDoc{
		Cookbook:  cookbook,
		Functions: duckdb.SQLExpressionFunctions(),
		Notes: []string{
			"Reference columns by name; quote names with spaces or punctuation in double quotes, e.g. \"unit price\" * qty. Text is in single quotes.",
			"Arithmetic: + - * /, // for integer division and % for remainder. / always gives a decimal result; qty // 2 stays an integer.",
			"Logic: AND, OR, NOT, comparisons, IS NULL, IN (...), BETWEEN, LIKE, and CASE WHEN ... THEN ... ELSE ... END.",
			"An empty value is NULL and propagates: NULL * 2 is NULL, and false OR NULL is NULL, not false. Use coalesce(x, default) to replace it.",
			"Conversions: CAST(x AS type) fails on a bad value; TRY_CAST(x AS type) gives NULL instead. Types: VARCHAR, BIGINT, INTEGER, DOUBLE, DECIMAL, BOOLEAN, DATE, TIMESTAMP.",
			"Dates: d + INTERVAL 7 DAY, year(d), date_diff('day', a, b), strftime(d, '%Y-%m'), strptime(text, '%d/%m/%Y').",
			"Not allowed: subqueries, aggregate and window functions, lists and structs, anything that reads files or the environment, and anything that changes between runs (random, now, current_date, uuid). Use a fixed date instead of today's.",
		},
		Examples: []string{
			`price * quantity`,
			`round(price * 1.2, 2)`,
			`CASE WHEN qty > 100 THEN 'bulk' WHEN qty > 10 THEN 'regular' ELSE 'small' END`,
			`status IN ('paid', 'shipped') AND amount > 0`,
			`coalesce(TRY_CAST(amount AS DOUBLE), 0)`,
			`date_diff('day', ordered, shipped)`,
		},
	}
}
