package duckdb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/transform"

	duckdbdriver "github.com/marcboeker/go-duckdb"
)

// Cell UDFs run transform.Cell inside DuckDB for operations without a native
// SQL equivalent (parse_date, parse_json) and for typed columns whose Go text
// (transform.Text of float, DECIMAL, date values) differs from DuckDB's casts.
// Values reach the UDF as the same Go types a row scan produces and are
// normalized with coerceValue, so results equal the Go path by construction,
// while DuckDB still streams the data and writes the snapshot.
//
// Signature: datamancer_cell_<result>(spec VARCHAR, value ANY), where spec is
// the JSON-encoded {op, params}. NULL values are passed through (Go treats
// nil as ""), so SpecialNullHandling is on.
const (
	cellTextUDF      = "datamancer_cell_text"
	cellDoubleUDF    = "datamancer_cell_double"
	cellBoolUDF      = "datamancer_cell_bool"
	cellDateUDF      = "datamancer_cell_date"
	cellTimestampUDF = "datamancer_cell_timestamp"
)

// cellSpec is the UDF's spec argument.
type cellSpec struct {
	Op     domain.TransformOp `json:"op"`
	Params map[string]any     `json:"params,omitempty"`
}

// cellResultUDF returns the UDF whose result type fits the spec's Go results.
func cellResultUDF(spec domain.TransformSpec) string {
	switch spec.Op {
	case domain.OpParseNumber, domain.OpParseCurrency:
		return cellDoubleUDF
	case domain.OpParseBoolean:
		return cellBoolUDF
	case domain.OpParseDate:
		if format, _ := spec.Params["outputFormat"].(string); format != "" {
			return cellTextUDF
		}
		if timestamp, _ := transform.DateOutputTimestamp(spec.Params); timestamp {
			return cellTimestampUDF
		}
		return cellDateUDF
	}
	return cellTextUDF
}

// cellUDFSQL calls the cell UDF for spec on a raw (uncast) column.
func cellUDFSQL(spec domain.TransformSpec, column string) (string, error) {
	if spec.Op == domain.OpParseDate {
		if _, err := transform.DateOutputTimestamp(spec.Params); err != nil {
			return "", err
		}
	}
	encoded, err := json.Marshal(cellSpec{Op: spec.Op, Params: spec.Params})
	if err != nil {
		return "", ErrUnsupportedTransform
	}
	return cellResultUDF(spec) + "(" + quoteLiteral(string(encoded)) + ", " + quoteIdent(column) + ")", nil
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
		return nil, fmt.Errorf("datamancer cell UDF: spec must be text")
	}
	cached, ok := u.specs.Load(raw)
	if !ok {
		var spec cellSpec
		if err := json.Unmarshal([]byte(raw), &spec); err != nil {
			return nil, fmt.Errorf("datamancer cell UDF: %w", err)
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
	case duckdbdriver.TYPE_DATE, duckdbdriver.TYPE_TIMESTAMP:
		if _, ok := result.(time.Time); ok {
			return result, nil
		}
	}
	return nil, fmt.Errorf("datamancer cell UDF: %s returned %T", spec.Op, result)
}

// Sort-key UDFs return transform.SortKey's parts for any value type, so
// columns without a native SQL sort key (dates, JSON) sort exactly as in Go.
const (
	sortClassUDF  = "datamancer_sort_class"
	sortNumberUDF = "datamancer_sort_number"
	sortTextUDF   = "datamancer_sort_text"
)

// textUDF returns a value's Go text (transform.Text after coerceValue; NULL for
// nil), for typed columns whose DuckDB VARCHAR cast prints differently.
const textUDF = "datamancer_text"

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

func registerUDFs(db *sql.DB) error {
	conn, err := db.Conn(context.Background())
	if err != nil {
		return err
	}
	defer conn.Close()
	udfs := map[string]duckdbdriver.ScalarFunc{
		cellTextUDF:      &cellUDF{result: duckdbdriver.TYPE_VARCHAR},
		cellDoubleUDF:    &cellUDF{result: duckdbdriver.TYPE_DOUBLE},
		cellBoolUDF:      &cellUDF{result: duckdbdriver.TYPE_BOOLEAN},
		cellDateUDF:      &cellUDF{result: duckdbdriver.TYPE_DATE},
		cellTimestampUDF: &cellUDF{result: duckdbdriver.TYPE_TIMESTAMP},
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
		textUDF: &rowUDF{inputs: []duckdbdriver.Type{duckdbdriver.TYPE_ANY}, result: duckdbdriver.TYPE_VARCHAR,
			fn: func(v []driver.Value) (any, error) {
				if value := coerceValue(v[0]); value != nil {
					return transform.Text(value), nil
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
