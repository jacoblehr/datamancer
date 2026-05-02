// Package dsl implements the Refinery DSL parser and expression IR.
//
// DSL is safe authoring syntax over Expression IR (per technical spec §15).
// It is not arbitrary code — it is a constrained expression language that
// compiles to either DuckDB SQL or Go evaluation.
//
// Example expressions:
//
//	lower(trim(email))
//	extract_domain(email)
//	if(status == "ACTIVE", "active", "inactive")
//	coalesce(name, "Unknown")
package dsl

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// ── Expression IR ─────────────────────────────────────────────────────────────

// ExprKind identifies the kind of an expression node.
type ExprKind string

const (
	ExprColumn      ExprKind = "column"      // bare column reference
	ExprLiteral     ExprKind = "literal"     // string/number/bool literal
	ExprCall        ExprKind = "call"        // function call
	ExprBinary      ExprKind = "binary"      // a op b
	ExprConditional ExprKind = "conditional" // if(cond, then, else)
)

// Expression is a node in the expression IR tree.
type Expression struct {
	Kind  ExprKind     `json:"kind"`
	Value interface{}  `json:"value,omitempty"` // for column (string name) or literal (any)
	Name  string       `json:"name,omitempty"`  // for call (function name)
	Op    string       `json:"op,omitempty"`    // for binary
	Args  []Expression `json:"args,omitempty"`  // for call args or [cond, then, else]
	Left  *Expression  `json:"left,omitempty"`
	Right *Expression  `json:"right,omitempty"`
}

// ── Stdlib ───────────────────────────────────────────────────────────────────

// stdlib describes the DSL standard library functions per spec §15.
var stdlib = map[string]struct {
	minArgs, maxArgs int
	sqlTemplate      string // use %s for positional args; "" = unsupported in SQL
}{
	"trim":                 {1, 1, "trim(%s)"},
	"lower":                {1, 1, "lower(%s)"},
	"upper":                {1, 1, "upper(%s)"},
	"normalize_whitespace": {1, 1, "regexp_replace(trim(%s), '\\s+', ' ', 'g')"},
	"replace":              {3, 3, "replace(%s, %s, %s)"},
	"split":                {2, 3, "string_split(%s, %s)"},
	"regex_extract":        {2, 3, "regexp_extract(%s, %s)"},
	"extract_domain":       {1, 1, "regexp_extract(%s, '@([^@]+)$', 1)"},
	"parse_date":           {1, 2, "strptime(%s, %s)"},
	"parse_number":         {1, 1, "TRY_CAST(%s AS DOUBLE)"},
	"coalesce":             {1, -1, "coalesce(%s)"},
	"contains":             {2, 2, "contains(%s, %s)"},
	"starts_with":          {2, 2, "starts_with(%s, %s)"},
	"ends_with":            {2, 2, "ends_with(%s, %s)"},
	"is_blank":             {1, 1, "(%s IS NULL OR trim(%s) = '')"},
	"is_valid_email":       {1, 1, "regexp_matches(%s, '^[^@]+@[^@]+\\.[^@]+$')"},
	"map":                  {2, 2, ""}, // map requires special handling
	"if":                   {3, 3, "CASE WHEN %s THEN %s ELSE %s END"},
}

// ── Parser ───────────────────────────────────────────────────────────────────

// Parse parses a DSL expression string into an Expression IR tree.
func Parse(expr string) (Expression, error) {
	p := &parser{input: strings.TrimSpace(expr), pos: 0}
	e, err := p.parseExpr()
	if err != nil {
		return Expression{}, fmt.Errorf("dsl: parse %q: %w", expr, err)
	}
	if p.pos < len(p.input) {
		return Expression{}, fmt.Errorf("dsl: unexpected trailing input at pos %d in %q", p.pos, expr)
	}
	return e, nil
}

// ToSQL compiles an Expression IR tree to a DuckDB SQL expression string.
// Column names are quoted as identifiers.
func ToSQL(e Expression) (string, error) {
	switch e.Kind {
	case ExprColumn:
		name, ok := e.Value.(string)
		if !ok {
			return "", fmt.Errorf("dsl: column name must be string")
		}
		return quoteIdent(name), nil

	case ExprLiteral:
		switch v := e.Value.(type) {
		case string:
			return quoteLiteral(v), nil
		case float64:
			return fmt.Sprintf("%g", v), nil
		case bool:
			if v {
				return "TRUE", nil
			}
			return "FALSE", nil
		case nil:
			return "NULL", nil
		default:
			return fmt.Sprintf("%v", v), nil
		}

	case ExprBinary:
		if e.Left == nil || e.Right == nil {
			return "", fmt.Errorf("dsl: binary expr missing operands")
		}
		left, err := ToSQL(*e.Left)
		if err != nil {
			return "", err
		}
		right, err := ToSQL(*e.Right)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("(%s %s %s)", left, e.Op, right), nil

	case ExprConditional:
		if len(e.Args) != 3 {
			return "", fmt.Errorf("dsl: conditional requires 3 args (cond, then, else)")
		}
		parts := make([]string, 3)
		for i, arg := range e.Args {
			s, err := ToSQL(arg)
			if err != nil {
				return "", err
			}
			parts[i] = s
		}
		return fmt.Sprintf("CASE WHEN %s THEN %s ELSE %s END", parts[0], parts[1], parts[2]), nil

	case ExprCall:
		fn, ok := stdlib[e.Name]
		if !ok {
			return "", fmt.Errorf("dsl: unknown function %q", e.Name)
		}
		if fn.sqlTemplate == "" {
			return "", fmt.Errorf("dsl: function %q not supported in SQL target", e.Name)
		}
		if fn.maxArgs == -1 {
			// variadic
		} else if len(e.Args) < fn.minArgs || len(e.Args) > fn.maxArgs {
			return "", fmt.Errorf("dsl: %s expects %d-%d args, got %d", e.Name, fn.minArgs, fn.maxArgs, len(e.Args))
		}
		argSQLs := make([]string, len(e.Args))
		for i, arg := range e.Args {
			s, err := ToSQL(arg)
			if err != nil {
				return "", fmt.Errorf("dsl: %s arg %d: %w", e.Name, i, err)
			}
			argSQLs[i] = s
		}
		// Special case: is_blank needs to repeat the arg
		if e.Name == "is_blank" {
			return fmt.Sprintf("(%s IS NULL OR trim(%s) = '')", argSQLs[0], argSQLs[0]), nil
		}
		// Inject args into template
		result := fn.sqlTemplate
		for _, arg := range argSQLs {
			result = strings.Replace(result, "%s", arg, 1)
		}
		return result, nil
	}
	return "", fmt.Errorf("dsl: unknown expr kind %q", e.Kind)
}

// ValidateExpr type-checks an expression and returns any errors.
func ValidateExpr(e Expression) []string {
	var errs []string
	switch e.Kind {
	case ExprCall:
		fn, ok := stdlib[e.Name]
		if !ok {
			errs = append(errs, fmt.Sprintf("unknown function: %s", e.Name))
			return errs
		}
		if fn.maxArgs != -1 && (len(e.Args) < fn.minArgs || len(e.Args) > fn.maxArgs) {
			errs = append(errs, fmt.Sprintf("%s: expected %d-%d args, got %d",
				e.Name, fn.minArgs, fn.maxArgs, len(e.Args)))
		}
		for i, arg := range e.Args {
			for _, childErr := range ValidateExpr(arg) {
				errs = append(errs, fmt.Sprintf("%s arg %d: %s", e.Name, i, childErr))
			}
		}
	case ExprBinary:
		if e.Left != nil {
			errs = append(errs, ValidateExpr(*e.Left)...)
		}
		if e.Right != nil {
			errs = append(errs, ValidateExpr(*e.Right)...)
		}
	case ExprConditional:
		for _, arg := range e.Args {
			errs = append(errs, ValidateExpr(arg)...)
		}
	}
	return errs
}

// ── Internal parser ───────────────────────────────────────────────────────────

type parser struct {
	input string
	pos   int
}

func (p *parser) peek() byte {
	if p.pos >= len(p.input) {
		return 0
	}
	return p.input[p.pos]
}

func (p *parser) consume() byte {
	c := p.input[p.pos]
	p.pos++
	return c
}

func (p *parser) skipWS() {
	for p.pos < len(p.input) && (p.input[p.pos] == ' ' || p.input[p.pos] == '\t') {
		p.pos++
	}
}

func (p *parser) parseExpr() (Expression, error) {
	p.skipWS()
	return p.parseComparison()
}

func (p *parser) parseComparison() (Expression, error) {
	left, err := p.parsePrimary()
	if err != nil {
		return Expression{}, err
	}
	p.skipWS()
	op := ""
	if p.pos+1 < len(p.input) {
		two := p.input[p.pos : p.pos+2]
		if two == "==" || two == "!=" || two == ">=" || two == "<=" {
			op = two
			p.pos += 2
		}
	}
	if op == "" && p.pos < len(p.input) {
		single := p.input[p.pos]
		if single == '>' || single == '<' {
			op = string(single)
			p.pos++
		}
	}
	if op == "" {
		return left, nil // no binary op
	}
	p.skipWS()
	right, err := p.parsePrimary()
	if err != nil {
		return Expression{}, err
	}
	return Expression{Kind: ExprBinary, Op: op, Left: &left, Right: &right}, nil
}

func (p *parser) parsePrimary() (Expression, error) {
	p.skipWS()
	if p.pos >= len(p.input) {
		return Expression{}, fmt.Errorf("unexpected end of expression")
	}
	c := p.peek()

	// String literal
	if c == '"' || c == '\'' {
		return p.parseString()
	}

	// Number literal
	if c >= '0' && c <= '9' || (c == '-' && p.pos+1 < len(p.input) && p.input[p.pos+1] >= '0') {
		return p.parseNumber()
	}

	// Identifier (function call or column reference)
	if isIdentStart(c) {
		return p.parseIdentOrCall()
	}

	return Expression{}, fmt.Errorf("unexpected character %q at pos %d", c, p.pos)
}

func (p *parser) parseString() (Expression, error) {
	quote := p.consume()
	var sb strings.Builder
	for p.pos < len(p.input) {
		c := p.consume()
		if c == quote {
			return Expression{Kind: ExprLiteral, Value: sb.String()}, nil
		}
		if c == '\\' && p.pos < len(p.input) {
			escaped := p.consume()
			switch escaped {
			case 'n':
				sb.WriteByte('\n')
			case 't':
				sb.WriteByte('\t')
			default:
				sb.WriteByte(escaped)
			}
			continue
		}
		sb.WriteByte(c)
	}
	return Expression{}, fmt.Errorf("unterminated string literal")
}

func (p *parser) parseNumber() (Expression, error) {
	start := p.pos
	if p.peek() == '-' {
		p.pos++
	}
	for p.pos < len(p.input) && (p.input[p.pos] >= '0' && p.input[p.pos] <= '9' || p.input[p.pos] == '.') {
		p.pos++
	}
	tok := p.input[start:p.pos]
	var n float64
	fmt.Sscanf(tok, "%g", &n)
	return Expression{Kind: ExprLiteral, Value: n}, nil
}

func (p *parser) parseIdentOrCall() (Expression, error) {
	start := p.pos
	for p.pos < len(p.input) && isIdentPart(p.input[p.pos]) {
		p.pos++
	}
	name := p.input[start:p.pos]

	// Boolean literals
	if name == "true" {
		return Expression{Kind: ExprLiteral, Value: true}, nil
	}
	if name == "false" {
		return Expression{Kind: ExprLiteral, Value: false}, nil
	}
	if name == "null" || name == "NULL" {
		return Expression{Kind: ExprLiteral, Value: nil}, nil
	}

	p.skipWS()
	if p.pos < len(p.input) && p.peek() == '(' {
		// Function call
		p.consume() // consume '('
		args, err := p.parseArgList()
		if err != nil {
			return Expression{}, fmt.Errorf("in call to %s: %w", name, err)
		}
		// Special case: 'if' becomes ExprConditional
		if name == "if" {
			return Expression{Kind: ExprConditional, Args: args}, nil
		}
		return Expression{Kind: ExprCall, Name: name, Args: args}, nil
	}

	// Column reference
	return Expression{Kind: ExprColumn, Value: name}, nil
}

func (p *parser) parseArgList() ([]Expression, error) {
	var args []Expression
	p.skipWS()
	if p.pos < len(p.input) && p.peek() == ')' {
		p.consume()
		return args, nil
	}
	for {
		p.skipWS()
		arg, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
		p.skipWS()
		if p.pos >= len(p.input) {
			return nil, fmt.Errorf("unterminated argument list")
		}
		c := p.consume()
		if c == ')' {
			break
		}
		if c != ',' {
			return nil, fmt.Errorf("expected ',' or ')' in argument list, got %q", c)
		}
	}
	return args, nil
}

func isIdentStart(c byte) bool {
	return c == '_' || unicode.IsLetter(rune(c))
}

func isIdentPart(c byte) bool {
	return c == '_' || unicode.IsLetter(rune(c)) || (c >= '0' && c <= '9')
}

func quoteIdent(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func quoteLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// ── Row Evaluator ────────────────────────────────────────────────────────────

// EvalRow evaluates expr against a row of data.
// Column references are resolved from row.
func EvalRow(expr Expression, row map[string]interface{}) (interface{}, error) {
	return evalExpr(expr, row)
}

func evalExpr(expr Expression, row map[string]interface{}) (interface{}, error) {
	switch expr.Kind {
	case ExprLiteral:
		return expr.Value, nil

	case ExprColumn:
		name, _ := expr.Value.(string)
		return row[name], nil

	case ExprBinary:
		if expr.Left == nil || expr.Right == nil {
			return nil, fmt.Errorf("binary expression missing operand")
		}
		left, err := evalExpr(*expr.Left, row)
		if err != nil {
			return nil, err
		}
		right, err := evalExpr(*expr.Right, row)
		if err != nil {
			return nil, err
		}
		return evalBinary(expr.Op, left, right)

	case ExprConditional:
		if len(expr.Args) != 3 {
			return nil, fmt.Errorf("conditional requires exactly 3 args")
		}
		cond, err := evalExpr(expr.Args[0], row)
		if err != nil {
			return nil, err
		}
		if isTruthy(cond) {
			return evalExpr(expr.Args[1], row)
		}
		return evalExpr(expr.Args[2], row)

	case ExprCall:
		args := make([]interface{}, len(expr.Args))
		for i, arg := range expr.Args {
			val, err := evalExpr(arg, row)
			if err != nil {
				return nil, err
			}
			args[i] = val
		}
		return evalCall(expr.Name, args)
	}
	return nil, fmt.Errorf("unknown expression kind: %s", expr.Kind)
}

func evalBinary(op string, left, right interface{}) (interface{}, error) {
	ls := fmt.Sprint(left)
	rs := fmt.Sprint(right)
	switch op {
	case "==":
		return ls == rs, nil
	case "!=":
		return ls != rs, nil
	case "<":
		return asFloat(ls) < asFloat(rs), nil
	case "<=":
		return asFloat(ls) <= asFloat(rs), nil
	case ">":
		return asFloat(ls) > asFloat(rs), nil
	case ">=":
		return asFloat(ls) >= asFloat(rs), nil
	case "+":
		lf, lerr := strconv.ParseFloat(ls, 64)
		rf, rerr := strconv.ParseFloat(rs, 64)
		if lerr == nil && rerr == nil {
			return lf + rf, nil
		}
		return ls + rs, nil
	case "-":
		return asFloat(ls) - asFloat(rs), nil
	case "*":
		return asFloat(ls) * asFloat(rs), nil
	case "/":
		rf := asFloat(rs)
		if rf == 0 {
			return nil, nil
		}
		return asFloat(ls) / rf, nil
	case "&&", "and":
		return isTruthy(left) && isTruthy(right), nil
	case "||", "or":
		return isTruthy(left) || isTruthy(right), nil
	}
	return nil, fmt.Errorf("unknown operator: %s", op)
}

// reEvalEmail is used for is_valid_email evaluation.
var reEvalEmail = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

func evalCall(name string, args []interface{}) (interface{}, error) {
	str0 := func() string {
		if len(args) > 0 && args[0] != nil {
			return fmt.Sprint(args[0])
		}
		return ""
	}
	switch name {
	case "trim":
		return strings.TrimSpace(str0()), nil
	case "lower":
		return strings.ToLower(str0()), nil
	case "upper":
		return strings.ToUpper(str0()), nil
	case "normalize_whitespace":
		return strings.Join(strings.Fields(str0()), " "), nil
	case "replace":
		if len(args) < 3 {
			return str0(), nil
		}
		return strings.ReplaceAll(str0(), fmt.Sprint(args[1]), fmt.Sprint(args[2])), nil
	case "extract_domain":
		s := str0()
		if idx := strings.Index(s, "@"); idx >= 0 {
			return s[idx+1:], nil
		}
		return nil, nil
	case "coalesce":
		for _, a := range args {
			if a != nil && fmt.Sprint(a) != "" {
				return a, nil
			}
		}
		return nil, nil
	case "is_blank":
		return strings.TrimSpace(str0()) == "", nil
	case "is_valid_email":
		return reEvalEmail.MatchString(str0()), nil
	case "contains":
		if len(args) < 2 {
			return false, nil
		}
		return strings.Contains(str0(), fmt.Sprint(args[1])), nil
	case "starts_with":
		if len(args) < 2 {
			return false, nil
		}
		return strings.HasPrefix(str0(), fmt.Sprint(args[1])), nil
	case "ends_with":
		if len(args) < 2 {
			return false, nil
		}
		return strings.HasSuffix(str0(), fmt.Sprint(args[1])), nil
	case "split":
		if len(args) < 2 {
			return []string{str0()}, nil
		}
		return strings.Split(str0(), fmt.Sprint(args[1])), nil
	case "regex_extract":
		if len(args) < 2 {
			return str0(), nil
		}
		re, err := regexp.Compile(fmt.Sprint(args[1]))
		if err != nil {
			return nil, fmt.Errorf("invalid regex: %w", err)
		}
		match := re.FindString(str0())
		if match == "" {
			return nil, nil
		}
		return match, nil
	case "parse_date":
		fmts := []string{"2006-01-02", "01/02/2006", "02-01-2006", "January 2, 2006"}
		for _, f := range fmts {
			if t, err := time.Parse(f, strings.TrimSpace(str0())); err == nil {
				return t.Format("2006-01-02"), nil
			}
		}
		return nil, nil
	case "parse_number":
		s := strings.TrimSpace(strings.ReplaceAll(str0(), ",", ""))
		var f float64
		if _, err := fmt.Sscanf(s, "%f", &f); err == nil {
			return f, nil
		}
		return nil, nil
	case "if":
		if len(args) < 3 {
			return nil, fmt.Errorf("if requires 3 args")
		}
		if isTruthy(args[0]) {
			return args[1], nil
		}
		return args[2], nil
	case "map":
		if len(args) >= 2 {
			if m, ok := args[1].(map[string]interface{}); ok {
				if v, ok := m[str0()]; ok {
					return v, nil
				}
			}
		}
		return str0(), nil
	}
	return nil, fmt.Errorf("unknown function: %s", name)
}

func isTruthy(v interface{}) bool {
	if v == nil {
		return false
	}
	switch vt := v.(type) {
	case bool:
		return vt
	case string:
		lo := strings.ToLower(vt)
		return lo != "" && lo != "false" && lo != "0" && lo != "no"
	case float64:
		return vt != 0
	case int:
		return vt != 0
	case int64:
		return vt != 0
	}
	return fmt.Sprint(v) != ""
}

func asFloat(s string) float64 {
	var f float64
	fmt.Sscanf(s, "%f", &f)
	return f
}
