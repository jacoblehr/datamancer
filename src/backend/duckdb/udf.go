package duckdb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"sync"

	"refinery/src/backend/domain"
	"refinery/src/backend/dsl"
	"refinery/src/backend/transform"

	duckdbdriver "github.com/marcboeker/go-duckdb"
)

// Cell UDFs run transform.Cell inside DuckDB for operations without a native
// SQL equivalent (parse_date, parse_json) and for typed columns whose Go text
// (fmt.Sprint of float, DECIMAL, date values) differs from DuckDB's casts.
// Values reach the UDF as the same Go types a row scan produces and are
// normalized with coerceValue, so results equal the Go path by construction,
// while DuckDB still streams the data and writes the snapshot.
//
// Signature: refinery_cell_<result>(spec VARCHAR, value ANY), where spec is
// the JSON-encoded {op, params}. NULL values are passed through (Go treats
// nil as ""), so SpecialNullHandling is on.
const (
	cellTextUDF   = "refinery_cell_text"
	cellDoubleUDF = "refinery_cell_double"
	cellBoolUDF   = "refinery_cell_bool"
)

// cellSpec is the UDF's spec argument.
type cellSpec struct {
	Op     domain.TransformOp `json:"op"`
	Params map[string]any     `json:"params,omitempty"`
}

// cellResultUDF returns the UDF whose result type fits op's Go results.
func cellResultUDF(op domain.TransformOp) string {
	switch op {
	case domain.OpParseNumber, domain.OpParseCurrency:
		return cellDoubleUDF
	case domain.OpParseBoolean:
		return cellBoolUDF
	}
	return cellTextUDF
}

// cellUDFSQL calls the cell UDF for spec on a raw (uncast) column.
func cellUDFSQL(spec domain.TransformSpec, column string) (string, error) {
	encoded, err := json.Marshal(cellSpec{Op: spec.Op, Params: spec.Params})
	if err != nil {
		return "", ErrUnsupportedTransform
	}
	return cellResultUDF(spec.Op) + "(" + quoteLiteral(string(encoded)) + ", " + quoteIdent(column) + ")", nil
}

type cellUDF struct {
	result duckdbdriver.Type
	specs  sync.Map // spec JSON → cellSpec; DuckDB may call from several threads
}

func (u *cellUDF) Config() duckdbdriver.ScalarFuncConfig {
	text, _ := duckdbdriver.NewTypeInfo(duckdbdriver.TYPE_VARCHAR)
	anyType, _ := duckdbdriver.NewTypeInfo(duckdbdriver.TYPE_ANY)
	result, _ := duckdbdriver.NewTypeInfo(u.result)
	return duckdbdriver.ScalarFuncConfig{
		InputTypeInfos:      []duckdbdriver.TypeInfo{text, anyType},
		ResultTypeInfo:      result,
		SpecialNullHandling: true,
	}
}

func (u *cellUDF) Executor() duckdbdriver.ScalarFuncExecutor {
	return duckdbdriver.ScalarFuncExecutor{RowExecutor: u.execute}
}

func (u *cellUDF) execute(values []driver.Value) (any, error) {
	raw, ok := values[0].(string)
	if !ok {
		return nil, fmt.Errorf("refinery cell UDF: spec must be text")
	}
	cached, ok := u.specs.Load(raw)
	if !ok {
		var spec cellSpec
		if err := json.Unmarshal([]byte(raw), &spec); err != nil {
			return nil, fmt.Errorf("refinery cell UDF: %w", err)
		}
		cached, _ = u.specs.LoadOrStore(raw, spec)
	}
	spec := cached.(cellSpec)
	result, err := transform.Cell(spec.Op, coerceValue(values[1]), spec.Params)
	if err != nil || result == nil {
		return nil, err
	}
	switch u.result {
	case duckdbdriver.TYPE_VARCHAR:
		if _, ok := result.(string); ok {
			return result, nil
		}
	case duckdbdriver.TYPE_DOUBLE:
		if _, ok := result.(float64); ok {
			return result, nil
		}
	case duckdbdriver.TYPE_BOOLEAN:
		if _, ok := result.(bool); ok {
			return result, nil
		}
	}
	return nil, fmt.Errorf("refinery cell UDF: %s returned %T", spec.Op, result)
}

// Sort-key UDFs return transform.SortKey's parts for any value type, so
// columns without a native SQL sort key (dates, JSON) sort exactly as in Go.
const (
	sortClassUDF  = "refinery_sort_class"
	sortNumberUDF = "refinery_sort_number"
	sortTextUDF   = "refinery_sort_text"
)

// textUDF returns a value's Go text (fmt.Sprint after coerceValue; NULL for
// nil), for typed columns whose DuckDB VARCHAR cast prints differently.
const textUDF = "refinery_text"

// Expression UDFs (see newExprUDF): filterUDF returns filter_rows truthiness;
// exprKindUDF a result kind and exprValueUDF the result as text, for derived
// steps the DSL compiler cannot translate; scanFloatUDF is dsl.asFloat's
// fmt.Sscanf("%f") for numbers SQL does not parse identically.
const (
	filterUDF    = "refinery_filter"
	exprKindUDF  = "refinery_expr_kind"
	exprValueUDF = "refinery_expr_value"
	scanFloatUDF = "refinery_scan_float"
)

// rowUDF is a scalar UDF with a fixed signature backed by a Go function.
// NULLs are passed to fn (SpecialNullHandling), since Go treats nil itself.
type rowUDF struct {
	inputs   []duckdbdriver.Type
	variadic bool // further arguments of any type
	result   duckdbdriver.Type
	fn       func([]driver.Value) (any, error)
}

func (u *rowUDF) Config() duckdbdriver.ScalarFuncConfig {
	config := duckdbdriver.ScalarFuncConfig{SpecialNullHandling: true}
	for _, t := range u.inputs {
		info, _ := duckdbdriver.NewTypeInfo(t)
		config.InputTypeInfos = append(config.InputTypeInfos, info)
	}
	config.ResultTypeInfo, _ = duckdbdriver.NewTypeInfo(u.result)
	if u.variadic {
		config.VariadicTypeInfo, _ = duckdbdriver.NewTypeInfo(duckdbdriver.TYPE_ANY)
	}
	return config
}

func (u *rowUDF) Executor() duckdbdriver.ScalarFuncExecutor {
	return duckdbdriver.ScalarFuncExecutor{RowExecutor: u.fn}
}

func sortKeyUDF(result duckdbdriver.Type, part func(class int, number float64, text string) any) *rowUDF {
	return &rowUDF{inputs: []duckdbdriver.Type{duckdbdriver.TYPE_ANY}, result: result, fn: func(v []driver.Value) (any, error) {
		return part(transform.SortKey(coerceValue(v[0]))), nil
	}}
}

// newExprUDF evaluates a DSL expression in Go on each row's referenced column
// values: name(expression, column_names_json, values...). Parsed expressions
// are cached by text.
func newExprUDF(result duckdbdriver.Type, finish func(expr dsl.Expression, row map[string]any) (any, error)) *rowUDF {
	var cache sync.Map
	type compiled struct {
		expr  dsl.Expression
		names []string
	}
	return &rowUDF{
		inputs:   []duckdbdriver.Type{duckdbdriver.TYPE_VARCHAR, duckdbdriver.TYPE_VARCHAR},
		variadic: true,
		result:   result,
		fn: func(v []driver.Value) (any, error) {
			expression, _ := v[0].(string)
			names, _ := v[1].(string)
			key := expression + "\x00" + names
			cached, ok := cache.Load(key)
			if !ok {
				expr, err := dsl.Parse(expression)
				if err != nil {
					return nil, err
				}
				var columns []string
				if err := json.Unmarshal([]byte(names), &columns); err != nil {
					return nil, err
				}
				cached, _ = cache.LoadOrStore(key, compiled{expr: expr, names: columns})
			}
			c := cached.(compiled)
			row := make(map[string]any, len(c.names))
			for i, name := range c.names {
				row[name] = coerceValue(v[2+i])
			}
			return finish(c.expr, row)
		},
	}
}

// Result kinds reported by exprKindUDF.
const (
	kindNull = iota
	kindBool
	kindFloat
	kindInt
	kindText // strings and any other value, stored as their Go text
)

func valueKind(v any) int32 {
	switch v.(type) {
	case nil:
		return kindNull
	case bool:
		return kindBool
	case float64:
		return kindFloat
	case int64:
		return kindInt
	}
	return kindText
}

func registerUDFs(db *sql.DB) error {
	conn, err := db.Conn(context.Background())
	if err != nil {
		return err
	}
	defer conn.Close()
	udfs := map[string]duckdbdriver.ScalarFunc{
		cellTextUDF:   &cellUDF{result: duckdbdriver.TYPE_VARCHAR},
		cellDoubleUDF: &cellUDF{result: duckdbdriver.TYPE_DOUBLE},
		cellBoolUDF:   &cellUDF{result: duckdbdriver.TYPE_BOOLEAN},
		sortClassUDF: sortKeyUDF(duckdbdriver.TYPE_INTEGER, func(class int, _ float64, _ string) any {
			return int32(class)
		}),
		sortNumberUDF: sortKeyUDF(duckdbdriver.TYPE_DOUBLE, func(class int, number float64, _ string) any {
			if class != 1 {
				return nil
			}
			return number
		}),
		sortTextUDF: sortKeyUDF(duckdbdriver.TYPE_VARCHAR, func(class int, _ float64, text string) any {
			if class != 2 {
				return nil
			}
			return text
		}),
		filterUDF: newExprUDF(duckdbdriver.TYPE_BOOLEAN, func(expr dsl.Expression, row map[string]any) (any, error) {
			return transform.FilterMatches(expr, row), nil
		}),
		exprKindUDF: newExprUDF(duckdbdriver.TYPE_INTEGER, func(expr dsl.Expression, row map[string]any) (any, error) {
			value, err := dsl.EvalRow(expr, row)
			return valueKind(value), err
		}),
		exprValueUDF: newExprUDF(duckdbdriver.TYPE_VARCHAR, func(expr dsl.Expression, row map[string]any) (any, error) {
			value, err := dsl.EvalRow(expr, row)
			if text, ok := StageText(value); ok && err == nil {
				return text, nil
			}
			return nil, err
		}),
		scanFloatUDF: &rowUDF{inputs: []duckdbdriver.Type{duckdbdriver.TYPE_VARCHAR}, result: duckdbdriver.TYPE_DOUBLE,
			fn: func(v []driver.Value) (any, error) {
				text, _ := v[0].(string)
				var f float64
				fmt.Sscanf(text, "%f", &f) //nolint:errcheck // 0 on error, as in dsl.asFloat
				return f, nil
			}},
		textUDF: &rowUDF{inputs: []duckdbdriver.Type{duckdbdriver.TYPE_ANY}, result: duckdbdriver.TYPE_VARCHAR,
			fn: func(v []driver.Value) (any, error) {
				if value := coerceValue(v[0]); value != nil {
					return fmt.Sprint(value), nil
				}
				return nil, nil
			}},
	}
	for name, udf := range udfs {
		if err := duckdbdriver.RegisterScalarUDF(conn, name, udf); err != nil {
			return fmt.Errorf("duckdb: register %s: %w", name, err)
		}
	}
	return nil
}
