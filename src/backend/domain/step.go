package domain

import "fmt"

// TransformSpec describes a single column transformation operation.
type TransformSpec struct {
	// Column is the source column name (used for derived op and single-column transforms).
	Column string `json:"column"`
	// Columns, if non-empty, specifies multiple source columns and takes precedence over Column.
	// Each column is transformed in-place with the same op and params.
	// OutputColumn is ignored when more than one column is specified.
	Columns []string `json:"columns,omitempty"`
	// Op is the operation to perform.
	Op TransformOp `json:"op"`
	// Params holds op-specific parameters.
	Params map[string]any `json:"params,omitempty"`
	// OutputColumn, if set, writes the result to a new column instead of overwriting.
	OutputColumn string `json:"outputColumn,omitempty"`
	// BoundReferenceID is resolved by the runner and never saved or accepted from JSON.
	BoundReferenceID string `json:"-"`
}

// TransformOp is the type of column transform operation.
type TransformOp string

const (
	// Cleaning
	OpTrim      TransformOp = "trim"
	OpLowerCase TransformOp = "lowercase"
	OpUpperCase TransformOp = "uppercase"
	OpTitleCase TransformOp = "titlecase"

	// Parsing
	OpParseDate     TransformOp = "parse_date"
	OpParseNumber   TransformOp = "parse_number"
	OpParseCurrency TransformOp = "parse_currency"
	OpParseJSON     TransformOp = "parse_json"
	OpParseBoolean  TransformOp = "parse_boolean"

	// Extraction
	OpExtractDomain TransformOp = "extract_domain"
	OpExtractRegex  TransformOp = "extract_regex"
	OpSplit         TransformOp = "split"

	// Replacement / mapping
	OpReplace TransformOp = "replace"
	OpMapEnum TransformOp = "map_enum"
	OpFill    TransformOp = "fill_null"

	// Validation / filtering
	OpValidateEmail TransformOp = "validate_email"
	OpValidateURL   TransformOp = "validate_url"
	OpValidateRegex TransformOp = "validate_regex"

	// Derived
	OpDerived TransformOp = "derived"

	// Row-level operations
	OpFilterRows TransformOp = "filter_rows"
	OpDedupRows  TransformOp = "dedup_rows"
	OpSortRows   TransformOp = "sort_rows"
	OpSliceRows  TransformOp = "slice_rows"

	// OpJoin joins a reference dataset (params.dataset) on key columns
	// (params.on); params.how is "inner" (default) or "left".
	OpJoin TransformOp = "join"
	// OpUnion appends a reference dataset's rows (params.dataset), matching
	// columns by name.
	OpUnion TransformOp = "union"
	// OpCompare compares the current expected dataset with a named reference
	// dataset and replaces the current dataset with deterministic findings.
	OpCompare TransformOp = "compare"
	// OpReplaceFromInput replaces one text field by exact text key from a named input.
	OpReplaceFromInput TransformOp = "replace_from_input"

	// OpSQL runs a user-written SELECT over the table "input" in an isolated
	// DuckDB sandbox (params.query).
	OpSQL TransformOp = "sql"

	// Shape: change which columns exist or summarise rows (SQL only).
	OpSelectColumns TransformOp = "select_columns" // params.columns, params.mode keep|drop
	OpRenameColumns TransformOp = "rename_columns" // params.mapping {old: new}
	OpCast          TransformOp = "cast"           // column(s), params.type
	OpAggregate     TransformOp = "aggregate"      // params.groupBy, params.aggregations [{column, fn, as}]

	// OpAssert passes data through unchanged and fails the run when a
	// data-quality check is violated (params.check: unique|not_null|row_count).
	OpAssert TransformOp = "assert"
)

// Validate rejects unknown operations even for empty datasets, where
// the per-row execution loop would otherwise never discover the error.
func (op TransformOp) Validate() error {
	switch op {
	case OpTrim, OpLowerCase, OpUpperCase, OpTitleCase,
		OpParseDate, OpParseNumber, OpParseCurrency, OpParseJSON, OpParseBoolean,
		OpExtractDomain, OpExtractRegex, OpSplit,
		OpReplace, OpMapEnum, OpFill,
		OpValidateEmail, OpValidateURL, OpValidateRegex,
		OpDerived, OpFilterRows, OpDedupRows, OpSortRows, OpSliceRows,
		OpSQL, OpJoin, OpUnion, OpCompare, OpReplaceFromInput,
		OpSelectColumns, OpRenameColumns, OpCast, OpAggregate, OpAssert:
		return nil
	case "":
		return fmt.Errorf("transform: op is required")
	default:
		return fmt.Errorf("transform: unsupported operation %q", op)
	}
}
