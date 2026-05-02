package domain

import "time"

// TransformSpec describes a single column transformation operation.
type TransformSpec struct {
	// Column is the source column name.
	Column string `json:"column"`
	// Op is the operation to perform.
	Op TransformOp `json:"op"`
	// Params holds op-specific parameters.
	Params map[string]interface{} `json:"params,omitempty"`
	// OutputColumn, if set, writes the result to a new column instead of overwriting.
	OutputColumn string `json:"outputColumn,omitempty"`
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
)

// DerivedColumnSpec describes a computed column built from an expression.
type DerivedColumnSpec struct {
	Name       string `json:"name"`
	Expression string `json:"expression"`
}

// CommitRecord tracks a transform that was applied to a dataset.
type CommitRecord struct {
	DatasetID   string        `json:"datasetId"`
	StepID      string        `json:"stepId"`
	Spec        TransformSpec `json:"spec"`
	AppliedAt   time.Time     `json:"appliedAt"`
	RowsChanged int64         `json:"rowsChanged"`
}
