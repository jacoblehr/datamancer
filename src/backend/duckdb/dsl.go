package duckdb

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"

	"refinery/src/backend/domain"
	"refinery/src/backend/dsl"
)

// DSL → SQL compilation with Go-evaluator parity.
//
// dsl.EvalRow works on fmt.Sprint text: nil prints as "<nil>", comparisons
// compare that text, and < > parse it with fmt.Sscanf("%f"). The compiler
// types every node statically and only emits SQL where DuckDB provably gives
// the same value. Anything else returns ErrUnsupportedTransform, so the caller
// keeps the bounded Go path. dsl.ToSQL is a different, non-parity dialect and
// is not used here.

type dslType int

const (
	dslText dslType = iota // nullable VARCHAR (Go: string or nil)
	dslNull                // the null literal
	dslBool                // non-null BOOLEAN
	dslNum                 // number literal; Go value kept in num
)

type dslValue struct {
	sql string
	typ dslType
	num float64
}

type dslCompiler struct {
	columns map[string]domain.Column
}

func compileDSL(expression string, columns map[string]domain.Column) (dslValue, error) {
	expr, err := dsl.Parse(expression)
	if err != nil {
		// Let the Go path produce its own parse error.
		return dslValue{}, ErrUnsupportedTransform
	}
	return (&dslCompiler{columns: columns}).compile(expr)
}

func (c *dslCompiler) compile(e dsl.Expression) (dslValue, error) {
	switch e.Kind {
	case dsl.ExprLiteral:
		switch v := e.Value.(type) {
		case nil:
			return dslValue{sql: "CAST(NULL AS VARCHAR)", typ: dslNull}, nil
		case string:
			return dslValue{sql: quoteLiteral(v), typ: dslText}, nil
		case bool:
			return dslValue{sql: map[bool]string{true: "TRUE", false: "FALSE"}[v], typ: dslBool}, nil
		case float64:
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return dslValue{}, ErrUnsupportedTransform
			}
			return dslValue{sql: fmt.Sprintf("CAST(%s AS DOUBLE)", quoteLiteral(fmt.Sprint(v))), typ: dslNum, num: v}, nil
		}
	case dsl.ExprColumn:
		name, _ := e.Value.(string)
		column, ok := c.columns[name]
		if !ok {
			// Go reads a missing key as nil.
			return dslValue{sql: "CAST(NULL AS VARCHAR)", typ: dslNull}, nil
		}
		// Typed values print differently in Go (fmt.Sprint) and DuckDB.
		if column.Type != domain.ColumnTypeString && column.Type != domain.ColumnTypeUnknown {
			return dslValue{}, ErrUnsupportedTransform
		}
		return dslValue{sql: "CAST(" + quoteIdent(name) + " AS VARCHAR)", typ: dslText}, nil
	case dsl.ExprBinary:
		if e.Left == nil || e.Right == nil {
			return dslValue{}, ErrUnsupportedTransform
		}
		left, err := c.compile(*e.Left)
		if err != nil {
			return dslValue{}, err
		}
		right, err := c.compile(*e.Right)
		if err != nil {
			return dslValue{}, err
		}
		return compare(e.Op, left, right)
	case dsl.ExprConditional:
		if len(e.Args) != 3 {
			return dslValue{}, ErrUnsupportedTransform
		}
		cond, err := c.compile(e.Args[0])
		if err != nil {
			return dslValue{}, err
		}
		then, err := c.compile(e.Args[1])
		if err != nil {
			return dslValue{}, err
		}
		otherwise, err := c.compile(e.Args[2])
		if err != nil {
			return dslValue{}, err
		}
		typ, ok := unify(then.typ, otherwise.typ)
		if !ok {
			return dslValue{}, ErrUnsupportedTransform
		}
		return dslValue{sql: "CASE WHEN " + truthyDSL(cond) + " THEN " + then.sql + " ELSE " + otherwise.sql + " END", typ: typ}, nil
	case dsl.ExprCall:
		return c.call(e)
	}
	return dslValue{}, ErrUnsupportedTransform
}

// unify allows branches of the same type, or text with null (both nullable
// VARCHAR). Number literals are not unified: Go keeps them as float64.
func unify(a, b dslType) (dslType, bool) {
	switch {
	case a == b && a != dslNum:
		return a, true
	case (a == dslText || a == dslNull) && (b == dslText || b == dslNull):
		return dslText, true
	}
	return 0, false
}

var dslArity = map[string][2]int{
	"trim": {1, 1}, "lower": {1, 1}, "upper": {1, 1}, "normalize_whitespace": {1, 1},
	"replace": {3, 3}, "extract_domain": {1, 1}, "coalesce": {1, -1}, "is_blank": {1, 1},
	"is_valid_email": {1, 1}, "contains": {2, 2}, "starts_with": {2, 2}, "ends_with": {2, 2},
	"regex_extract": {2, 3},
}

func (c *dslCompiler) call(e dsl.Expression) (dslValue, error) {
	arity, ok := dslArity[e.Name]
	if !ok || len(e.Args) < arity[0] || (arity[1] >= 0 && len(e.Args) > arity[1]) {
		// split, parse_date, parse_number, map and unknown functions.
		return dslValue{}, ErrUnsupportedTransform
	}
	args := make([]dslValue, len(e.Args))
	for i, arg := range e.Args {
		value, err := c.compile(arg)
		if err != nil {
			return dslValue{}, err
		}
		args[i] = value
	}
	s := str0(args[0])
	text := func(sql string) (dslValue, error) { return dslValue{sql: sql, typ: dslText}, nil }
	boolean := func(sql string) (dslValue, error) { return dslValue{sql: sql, typ: dslBool}, nil }
	switch e.Name {
	case "trim":
		return text(unicodeTrim(s))
	case "lower":
		return text("lower(" + s + ")")
	case "upper":
		return text(goUpper(s))
	case "normalize_whitespace":
		// strings.Fields splits on unicode.IsSpace, the class unicodeTrim uses.
		return text("regexp_replace(" + unicodeTrim(s) + ", " + quoteLiteral(goSpaceClass+"+") + ", ' ', 'g')")
	case "replace":
		// strings.ReplaceAll with an empty old string inserts between runes.
		from, ok := literalText(e.Args[1])
		if !ok || from == "" {
			return dslValue{}, ErrUnsupportedTransform
		}
		return text("replace(" + s + ", " + quoteLiteral(from) + ", " + sprint(args[2]) + ")")
	case "extract_domain":
		return text("CASE WHEN strpos(" + s + ", '@') > 0 THEN substr(" + s + ", strpos(" + s + ", '@') + 1) END")
	case "coalesce":
		// First argument that is non-nil and prints non-empty, else nil.
		var whens []string
		for _, arg := range args {
			switch arg.typ {
			case dslNull:
				continue
			case dslText:
				whens = append(whens, "WHEN "+arg.sql+" IS NOT NULL AND "+arg.sql+" <> '' THEN "+arg.sql)
			default:
				// A bool or number would be returned with its Go type.
				return dslValue{}, ErrUnsupportedTransform
			}
		}
		if len(whens) == 0 {
			return dslValue{sql: "CAST(NULL AS VARCHAR)", typ: dslNull}, nil
		}
		return text("CASE " + strings.Join(whens, " ") + " END")
	case "is_blank":
		return boolean("(" + unicodeTrim(s) + " = '')")
	case "is_valid_email":
		return boolean("regexp_matches(" + s + ", " + quoteLiteral(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`) + ")")
	case "contains":
		return boolean("contains(" + s + ", " + sprint(args[1]) + ")")
	case "starts_with":
		return boolean("starts_with(" + s + ", " + sprint(args[1]) + ")")
	case "ends_with":
		return boolean("ends_with(" + s + ", " + sprint(args[1]) + ")")
	case "regex_extract":
		// Go ignores the group argument and returns the leftmost match, or nil
		// for an empty match. Only literal, valid patterns are compiled; Go
		// reports invalid ones.
		pattern, ok := literalText(e.Args[1])
		if !ok {
			return dslValue{}, ErrUnsupportedTransform
		}
		if _, err := regexp.Compile(pattern); err != nil {
			return dslValue{}, ErrUnsupportedTransform
		}
		return text("nullif(regexp_extract(" + s + ", " + quoteLiteral(pattern) + "), '')")
	}
	return dslValue{}, ErrUnsupportedTransform
}

func literalText(e dsl.Expression) (string, bool) {
	if e.Kind != dsl.ExprLiteral {
		return "", false
	}
	s, ok := e.Value.(string)
	return s, ok
}

// str0 is the DSL functions' first-argument text: "" for nil, else fmt.Sprint.
func str0(v dslValue) string {
	switch v.typ {
	case dslNull:
		return "''"
	case dslText:
		return "coalesce(" + v.sql + ", '')"
	}
	return sprint(v)
}

// sprint is fmt.Sprint of the value, with nil as "<nil>".
func sprint(v dslValue) string {
	switch v.typ {
	case dslNull:
		return "'<nil>'"
	case dslText:
		return "coalesce(" + v.sql + ", '<nil>')"
	case dslBool:
		return "CASE WHEN " + v.sql + " THEN 'true' ELSE 'false' END"
	default:
		return quoteLiteral(fmt.Sprint(v.num))
	}
}

func compare(op string, left, right dslValue) (dslValue, error) {
	switch op {
	case "==", "!=":
		sqlOp := map[string]string{"==": "=", "!=": "<>"}[op]
		return dslValue{sql: "(" + sprint(left) + " " + sqlOp + " " + sprint(right) + ")", typ: dslBool}, nil
	case "<", "<=", ">", ">=":
		l, r := scanFloat(left), scanFloat(right)
		// Go comparisons involving NaN are false; DuckDB orders NaN highest.
		return dslValue{sql: "(NOT isnan(" + l + ") AND NOT isnan(" + r + ") AND " + l + " " + op + " " + r + ")", typ: dslBool}, nil
	}
	return dslValue{}, ErrUnsupportedTransform
}

// goSpaceClass is unicode.IsSpace / fmt's space set, as a regex class.
const goSpaceClass = `[\t\n\v\f\r \x{85}\p{Z}]`

// fmtFloatToken reproduces fmt's %f token scan (fmt/scan.go floatToken) after
// SkipSpace: "nan", a signed "inf", or a greedy run of sign, digits and
// underscores, a point, and one exponent letter from "eEpP" with its sign and
// digits. A newline before the token stops the scan here (empty token), which
// matches fmt's "unexpected newline" error.
const fmtFloatToken = `^[\t\v\f\r \x{85}\p{Z}]*((?i:nan)|[+-]?(?i:inf)|[+-]?[0-9_]*(\.[0-9_]*)?([eEpP][+-]?[0-9_]*)?)`

// goDigits is Go literal decimal_digits: underscores only between digits.
const goDigits = `[0-9]+(_[0-9]+)*`

// strictFloat is the decimal token syntax strconv.ParseFloat accepts (Go
// float literal syntax, so "1_000" is 1000); any other token is an fmt error,
// which leaves dsl.asFloat at 0.
const strictFloat = `^(?i:nan)$|^[+-]?(?i:inf)$|^[+-]?(` + goDigits + `(\.(` + goDigits + `)?)?|\.` + goDigits + `)([eE][+-]?` + goDigits + `)?$`

// exoticFloat matches inputs fmt parses with rules not reproduced in SQL:
// hexadecimal mantissas ("0x1p4") and decimal mantissas with a binary
// exponent ("1.5p3", via math.Ldexp). The generated SQL raises
// GoFallbackMarker for them so the caller reruns the transform in Go.
const exoticFloat = `^[\t\v\f\r \x{85}\p{Z}]*([+-]?0[xX]|[+-]?(` + goDigits + `(\.(` + goDigits + `)?)?|\.` + goDigits + `)p[+-]?[0-9]+([^0-9_]|$))`

// GoFallbackMarker is raised by generated SQL when a value needs Go
// semantics; IsGoFallback detects it so callers retry on the bounded Go path.
const GoFallbackMarker = "refinery: value requires the Go transform path"

// IsGoFallback reports whether err was raised by GoFallbackMarker.
func IsGoFallback(err error) bool {
	return err != nil && strings.Contains(err.Error(), GoFallbackMarker)
}

// scanFloat is dsl.asFloat: fmt.Sscanf(fmt.Sprint(v), "%f"), 0 on error.
func scanFloat(v dslValue) string {
	if v.typ == dslNum {
		var f float64
		fmt.Sscanf(fmt.Sprint(v.num), "%f", &f) //nolint:errcheck // 0 on error, as in dsl.asFloat
		return fmt.Sprintf("CAST(%s AS DOUBLE)", quoteLiteral(fmt.Sprint(f)))
	}
	text := sprint(v)
	token := "regexp_extract(" + text + ", " + quoteLiteral(fmtFloatToken) + ", 1)"
	parsed := "TRY_CAST(replace(" + token + ", '_', '') AS DOUBLE)"
	// ParseFloat overflow is an fmt error (0), where DuckDB yields ±inf; a
	// literal "inf" token is a genuine infinity in both.
	return "(CASE WHEN regexp_matches(" + text + ", " + quoteLiteral(exoticFloat) + ") THEN error(" + quoteLiteral(GoFallbackMarker) + ")" +
		" WHEN regexp_full_match(" + token + ", " + quoteLiteral(strictFloat) + ") AND (isnan(" + parsed + ") OR isfinite(" + parsed + ") OR lower(" + token + ") LIKE '%inf')" +
		" THEN " + parsed + " ELSE CAST(0 AS DOUBLE) END)"
}

// truthyDSL is dsl.isTruthy (used by if): "", "false", "0" and "no" are false.
func truthyDSL(v dslValue) string {
	switch v.typ {
	case dslNull:
		return "FALSE"
	case dslBool:
		return v.sql
	case dslNum:
		return map[bool]string{true: "TRUE", false: "FALSE"}[v.num != 0]
	}
	return "(" + v.sql + " IS NOT NULL AND lower(" + v.sql + ") NOT IN ('', 'false', '0', 'no'))"
}

// truthyFilter is transform.isTruthy (used by filter_rows): the value is
// trimmed, and "no" is true.
func truthyFilter(v dslValue) string {
	if v.typ == dslText {
		return "(" + v.sql + " IS NOT NULL AND lower(" + unicodeTrim(v.sql) + ") NOT IN ('', '0', 'false'))"
	}
	return truthyDSL(v)
}

// filterSQL keeps (or removes) rows whose expression is truthy.
func filterSQL(source string, byName map[string]domain.Column, spec domain.TransformSpec) (string, error) {
	expression, _ := spec.Params["expression"].(string)
	mode, _ := spec.Params["mode"].(string)
	if mode == "" {
		mode = "keep"
	}
	if strings.TrimSpace(expression) == "" {
		return "SELECT * FROM " + source, nil
	}
	var condition string
	value, err := compileDSL(expression, byName)
	switch {
	case err == nil:
		condition = truthyFilter(value)
	case errors.Is(err, ErrUnsupportedTransform):
		// Not compilable to SQL: evaluate the expression in Go per row.
		if condition, err = filterUDFSQL(expression, byName); err != nil {
			return "", err
		}
	default:
		return "", err
	}
	switch mode {
	case "keep":
	case "remove":
		condition = "NOT " + condition
	default:
		condition = "FALSE" // Go keeps nothing for unknown modes.
	}
	return "SELECT * FROM " + source + " WHERE " + condition, nil
}

// filterUDFSQL calls the filter UDF with the expression's referenced columns
// (raw, so the UDF sees the same Go values as the Go path). A parse error
// stays ErrUnsupportedTransform so Go reports it.
func filterUDFSQL(expression string, byName map[string]domain.Column) (string, error) {
	expr, err := dsl.Parse(expression)
	if err != nil {
		return "", ErrUnsupportedTransform
	}
	seen := map[string]bool{}
	var names, args []string
	var visit func(dsl.Expression)
	visit = func(e dsl.Expression) {
		if e.Kind == dsl.ExprColumn {
			name, _ := e.Value.(string)
			if _, exists := byName[name]; exists && !seen[name] {
				seen[name] = true
				names = append(names, name)
				args = append(args, quoteIdent(name))
			}
		}
		for _, child := range e.Args {
			visit(child)
		}
		if e.Left != nil {
			visit(*e.Left)
		}
		if e.Right != nil {
			visit(*e.Right)
		}
	}
	visit(expr)
	encoded, err := json.Marshal(append([]string{}, names...))
	if err != nil {
		return "", err
	}
	call := filterUDF + "(" + quoteLiteral(expression) + ", " + quoteLiteral(string(encoded))
	for _, arg := range args {
		call += ", " + arg
	}
	return call + ")", nil
}

// derivedSQL writes the expression's value to OutputColumn, replacing an
// existing column in place or appending a new one.
func derivedSQL(source string, columns []domain.Column, byName map[string]domain.Column, spec domain.TransformSpec) (string, error) {
	expression, _ := spec.Params["expression"].(string)
	output := spec.OutputColumn
	if strings.TrimSpace(expression) == "" || strings.TrimSpace(output) == "" {
		return "", ErrUnsupportedTransform // Go reports the validation error.
	}
	for _, column := range columns {
		if strings.EqualFold(column.Name, output) && column.Name != output {
			return "", ErrUnsupportedTransform
		}
	}
	value, err := compileDSL(expression, byName)
	if err != nil {
		return "", err
	}
	selected := []string{}
	replaced := false
	for _, column := range columns {
		if column.Name == output {
			selected = append(selected, value.sql+" AS "+quoteIdent(output))
			replaced = true
		} else {
			selected = append(selected, quoteIdent(column.Name))
		}
	}
	if !replaced {
		selected = append(selected, value.sql+" AS "+quoteIdent(output))
	}
	return "SELECT " + strings.Join(selected, ", ") + " FROM " + source, nil
}
