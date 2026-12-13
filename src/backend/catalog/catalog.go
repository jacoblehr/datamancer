// Package catalog describes, in machine-readable form, what a workflow.v1
// recipe may contain: the step operations with their parameters, a JSON Schema
// for the recipe, and a structural validator that reports errors per step.
//
// It exists so that tools and assistants can write recipes without guessing.
// It adds no execution path: validation reuses recipe.Unmarshal and
// workflow.Compile, and the catalog is tied to the engine by tests
// (every operation the engine accepts has an entry, and vice versa).
package catalog

import (
	"maps"

	"refinery/src/backend/domain"
	"refinery/src/backend/dsl"
	"refinery/src/backend/duckdb"
)

// Param describes one entry of a step's params map.
type Param struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"` // string, integer, number, string[], map, object[]
	Required    bool     `json:"required,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Description string   `json:"description"`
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
			Op: domain.OpReplace, Category: "cleaning", Summary: "Replace every occurrence of one text with another.",
			Target: TargetColumn, OutputColumn: true,
			Params: []Param{
				text("from", "Text to find. Exact match, not a pattern.", true),
				text("to", "Replacement text. May be empty.", false),
			},
			Example: example("replace", "dash-to-space", map[string]any{"column": "phone", "params": map[string]any{"from": "-", "to": " "}}),
		},
		{
			Op: domain.OpFill, Category: "cleaning", Summary: "Replace empty values with a fixed value.",
			Target: TargetColumn, OutputColumn: true,
			Params:  []Param{text("value", "Value to use where the cell is empty.", true)},
			Example: example("fill_null", "fill-region", map[string]any{"column": "region", "params": map[string]any{"value": "unknown"}}),
		},
		{
			Op: domain.OpMapEnum, Category: "cleaning", Summary: "Map listed values to canonical ones.",
			Target: TargetColumn, OutputColumn: true,
			Params:  []Param{{Name: "mapping", Type: "map", Required: true, Description: "Object of {existing value: replacement}. Unlisted values are kept."}},
			Example: example("map_enum", "country-codes", map[string]any{"column": "country", "params": map[string]any{"mapping": map[string]any{"USA": "US", "United States": "US"}}}),
		},
		{
			Op: domain.OpParseDate, Category: "parsing", Summary: "Parse text dates into ISO dates; unparseable values become empty.",
			Target: TargetColumn, OutputColumn: true,
			Params: []Param{
				text("format", "Go reference layout tried before the built-in formats, e.g. 02/01/2006.", false),
				text("outputFormat", "Go reference layout for the result. Default 2006-01-02.", false),
			},
			Example: example("parse_date", "order-date", map[string]any{"column": "order_date"}),
			Notes:   []string{"Values that cannot be parsed become empty and are counted in the run's emptied-values warnings."},
		},
		{
			Op: domain.OpParseNumber, Category: "parsing", Summary: "Parse plain decimal text into numbers, removing thousands separators.",
			Target: TargetColumn, OutputColumn: true,
			Example: example("parse_number", "amount-number", map[string]any{"column": "amount"}),
		},
		{
			Op: domain.OpParseCurrency, Category: "parsing", Summary: "Parse currency text such as $1,234.50 into a number.",
			Target: TargetColumn, OutputColumn: true,
			Example: example("parse_currency", "price-number", map[string]any{"column": "price"}),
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
				text("expression", "A SQL expression over the input's columns, e.g. round(price * quantity, 2) or CASE WHEN qty > 10 THEN 'bulk' ELSE 'small' END. Requires lang: sql. See `refinery-backend steps --json` expressions.", true),
				{Name: "lang", Type: "string", Enum: []string{"sql"}, Description: "Always set to sql for new steps: typed SQL expressions with arithmetic, and/or/not, CASE, IN, rounding, string and date functions. Omitting it selects the legacy classic language, which is frozen and has no arithmetic or and/or."},
			},
			Example: example("derived", "line-total", map[string]any{
				"outputColumn": "total", "params": map[string]any{"lang": "sql", "expression": "round(price * quantity, 2)"}}),
			Notes: []string{
				"outputColumn is required and names the new column.",
				"Always write lang: sql. Without it the expression uses the legacy classic language (frozen, text comparisons, no arithmetic); only existing recipes should omit it.",
			},
		},
		{
			Op: domain.OpCast, Category: "shape", Summary: "Convert a column to another type; values that cannot convert become empty.",
			Target:  TargetColumn,
			Params:  []Param{{Name: "type", Type: "string", Required: true, Enum: []string{"string", "integer", "float", "boolean", "date"}, Description: "Target type."}},
			Example: example("cast", "quantity-int", map[string]any{"column": "quantity", "params": map[string]any{"type": "integer"}}),
		},
		{
			Op: domain.OpFilterRows, Category: "rows", Summary: "Keep or remove rows where an expression is true.",
			Target: TargetNone,
			Params: []Param{
				text("expression", "A SQL condition evaluated per row, e.g. status IN ('paid', 'shipped') AND amount > 0. Requires lang: sql. See the expression language.", true),
				{Name: "lang", Type: "string", Enum: []string{"sql"}, Description: "Always set to sql for new steps: typed SQL expressions with arithmetic, and/or/not, CASE, IN, rounding, string and date functions. Omitting it selects the legacy classic language, which is frozen and has no arithmetic or and/or."},
				{Name: "mode", Type: "string", Enum: []string{"keep", "remove"}, Description: "Keep (default) or remove matching rows. With lang: sql an empty (NULL) result counts as not true: keep drops those rows and remove keeps them."},
			},
			Example: example("filter_rows", "active-only", map[string]any{"params": map[string]any{"lang": "sql", "expression": "status = 'active'"}}),
			Notes:   []string{"Always write lang: sql. Without it the expression uses the legacy classic language."},
		},
		{
			Op: domain.OpDedupRows, Category: "rows", Summary: "Remove duplicate rows, optionally by key columns.",
			Target: TargetNone,
			Params: []Param{
				{Name: "columns", Type: "string[]", Description: "Key columns. Omit to compare whole rows."},
				{Name: "keep", Type: "string", Enum: []string{"first", "last"}, Description: "Which duplicate to keep. Default first."},
			},
			Example: example("dedup_rows", "dedup-email", map[string]any{"params": map[string]any{"columns": []any{"email"}}}),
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
			},
			Example: example("join", "add-prices", map[string]any{"params": map[string]any{"input": "prices", "on": []any{"sku"}, "how": "left"}}),
			Notes:   []string{"Set params.input (a run input) or params.dataset (a fixed dataset); recipes should use input."},
		},
		{
			Op: domain.OpUnion, Category: "combine", Summary: "Append the rows of a reference input, matching columns by name.",
			Target:  TargetNone,
			Params:  []Param{text("input", "ID of the named input to append.", false)},
			Example: example("union", "add-archive", map[string]any{"params": map[string]any{"input": "archive"}}),
			Notes:   []string{"Set params.input (a run input) or params.dataset (a fixed dataset); recipes should use input."},
		},
		{
			Op: domain.OpApplyCorrections, Category: "combine", Summary: "Replace one text column by exact key from a named corrections input.",
			Target: TargetColumn,
			Params: []Param{
				text("input", "ID of the declared corrections input (an `inputs:` entry).", true),
				text("key", "Column shared with the corrections input that identifies each row.", true),
				text("value", "Column of the corrections input holding the replacement text.", true),
			},
			Example: example("apply_corrections", "fix-label", map[string]any{"column": "label", "params": map[string]any{"input": "corrections", "key": "customer_id", "value": "replacement"}}),
			Notes: []string{
				"Set only op, column and params: no outputColumn or columns, and exactly the three params above.",
				"Declare the corrections input once under inputs:. See docs/KEYED-CORRECTIONS.md.",
			},
		},
		{
			Op: domain.OpAssert, Category: "checks", Summary: "Pass data through unchanged, or fail the run when a data-quality check is violated.",
			Target: TargetNone,
			Params: []Param{
				{Name: "check", Type: "string", Required: true, Enum: []string{"unique", "not_null", "row_count"}, Description: "Which check to run."},
				{Name: "columns", Type: "string[]", Description: "unique: key columns."},
				text("column", "not_null: the column that must be filled in.", false),
				{Name: "minPercent", Type: "number", Description: "not_null: required fill percentage. Default 100."},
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
			Notes:   []string{"Prefer a dedicated step when one exists; SQL steps are harder to review."},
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

// SQLExpressionDoc describes the typed expression mode (lang: sql).
type SQLExpressionDoc struct {
	Functions map[string][]string `json:"functions"`
	Notes     []string            `json:"notes"`
	Examples  []string            `json:"examples"`
}

// ClassicExpressionDoc describes the legacy classic language. It is frozen:
// no new functions or behaviour, so saved recipes and replays are unchanged.
type ClassicExpressionDoc struct {
	// Status says plainly that this language is legacy.
	Status      string         `json:"status"`
	Functions   []dsl.Function `json:"functions"`
	Comparisons []string       `json:"comparisons"`
	Literals    []string       `json:"literals"`
	Notes       []string       `json:"notes"`
	Examples    []string       `json:"examples"`
}

// ExpressionDoc describes the expression languages of derived and
// filter_rows steps. SQL is the language for new steps; classic is legacy.
type ExpressionDoc struct {
	// Recommended names the language new steps should use.
	Recommended string               `json:"recommended"`
	SQL         SQLExpressionDoc     `json:"sql"`
	Classic     ClassicExpressionDoc `json:"classic"`
}

// Expressions describes both languages. The classic function list comes from
// the parser's own standard library; the SQL list from the allow-list.
func Expressions() ExpressionDoc {
	return ExpressionDoc{
		Recommended: "sql",
		SQL: SQLExpressionDoc{
			Functions: duckdb.SQLExpressionFunctions(),
			Notes: []string{
				"Write lang: sql on every new derived or filter_rows step. Steps without lang use the legacy classic language exactly as before.",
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
		},
		Classic: ClassicExpressionDoc{
			Status:      "legacy: frozen, kept only so existing recipes and replays give the same results. Do not use for new steps.",
			Functions:   dsl.Functions(),
			Comparisons: []string{"==", "!=", "<", "<=", ">", ">="},
			Literals:    []string{`"text" or 'text'`, "numbers such as 42 or -3.5", "column names written bare, e.g. status"},
			Notes: []string{
				"An expression is one value or ONE comparison between two values; values are literals, columns or function calls.",
				"There is no arithmetic (+ - * /) and no and/or/not. Values compare as printed text, an empty value prints as <nil>, and < and > parse both sides as numbers.",
				"if(condition, then, else) is the conditional; coalesce(a, b, ...) returns the first non-empty value.",
				"Column names with spaces or punctuation cannot be written bare; rename them first with rename_columns.",
			},
			Examples: []string{
				`status == "paid"`,
				`on_hand <= reorder_point`,
				`lower(trim(email))`,
				`if(is_blank(region), "unknown", region)`,
				`coalesce(nickname, name)`,
			},
		},
	}
}
