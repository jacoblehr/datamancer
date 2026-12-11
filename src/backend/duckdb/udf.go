package duckdb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"sync"

	"refinery/src/backend/domain"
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

func registerCellUDFs(db *sql.DB) error {
	conn, err := db.Conn(context.Background())
	if err != nil {
		return err
	}
	defer conn.Close()
	for name, result := range map[string]duckdbdriver.Type{
		cellTextUDF:   duckdbdriver.TYPE_VARCHAR,
		cellDoubleUDF: duckdbdriver.TYPE_DOUBLE,
		cellBoolUDF:   duckdbdriver.TYPE_BOOLEAN,
	} {
		if err := duckdbdriver.RegisterScalarUDF(conn, name, &cellUDF{result: result}); err != nil {
			return fmt.Errorf("duckdb: register %s: %w", name, err)
		}
	}
	return nil
}
