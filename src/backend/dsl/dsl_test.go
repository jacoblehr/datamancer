package dsl_test

import (
	"strings"
	"testing"

	"refinery/src/backend/dsl"
)

// ── Parse tests ───────────────────────────────────────────────────────────────

func TestParse_ColumnReference(t *testing.T) {
	e, err := dsl.Parse("email")
	if err != nil {
		t.Fatal(err)
	}
	if e.Kind != dsl.ExprColumn {
		t.Fatalf("kind = %q, want column", e.Kind)
	}
	if e.Value != "email" {
		t.Fatalf("value = %v, want email", e.Value)
	}
}

func TestParse_StringLiteralDoubleQuote(t *testing.T) {
	e, err := dsl.Parse(`"hello"`)
	if err != nil {
		t.Fatal(err)
	}
	if e.Kind != dsl.ExprLiteral {
		t.Fatalf("kind = %q, want literal", e.Kind)
	}
	if e.Value != "hello" {
		t.Fatalf("value = %v, want hello", e.Value)
	}
}

func TestParse_StringLiteralSingleQuote(t *testing.T) {
	e, err := dsl.Parse(`'world'`)
	if err != nil {
		t.Fatal(err)
	}
	if e.Value != "world" {
		t.Fatalf("value = %v, want world", e.Value)
	}
}

func TestParse_NumberLiteral(t *testing.T) {
	e, err := dsl.Parse("42")
	if err != nil {
		t.Fatal(err)
	}
	if e.Kind != dsl.ExprLiteral {
		t.Fatalf("kind = %q, want literal", e.Kind)
	}
	if e.Value.(float64) != 42 {
		t.Fatalf("value = %v, want 42", e.Value)
	}
}

func TestParse_FloatLiteral(t *testing.T) {
	e, err := dsl.Parse("3.14")
	if err != nil {
		t.Fatal(err)
	}
	if e.Value.(float64) != 3.14 {
		t.Fatalf("value = %v, want 3.14", e.Value)
	}
}

func TestParse_BooleanLiterals(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  bool
	}{
		{"true", true},
		{"false", false},
	} {
		e, err := dsl.Parse(tc.input)
		if err != nil {
			t.Fatalf("Parse(%q): %v", tc.input, err)
		}
		if e.Value.(bool) != tc.want {
			t.Fatalf("Parse(%q) = %v, want %v", tc.input, e.Value, tc.want)
		}
	}
}

func TestParse_NullLiteral(t *testing.T) {
	for _, input := range []string{"null", "NULL"} {
		e, err := dsl.Parse(input)
		if err != nil {
			t.Fatalf("Parse(%q): %v", input, err)
		}
		if e.Value != nil {
			t.Fatalf("Parse(%q) = %v, want nil", input, e.Value)
		}
	}
}

func TestParse_FunctionCall(t *testing.T) {
	e, err := dsl.Parse(`lower(email)`)
	if err != nil {
		t.Fatal(err)
	}
	if e.Kind != dsl.ExprCall {
		t.Fatalf("kind = %q, want call", e.Kind)
	}
	if e.Name != "lower" {
		t.Fatalf("name = %q, want lower", e.Name)
	}
	if len(e.Args) != 1 {
		t.Fatalf("args len = %d, want 1", len(e.Args))
	}
}

func TestParse_NestedFunctionCall(t *testing.T) {
	e, err := dsl.Parse(`lower(trim(email))`)
	if err != nil {
		t.Fatal(err)
	}
	if e.Kind != dsl.ExprCall || e.Name != "lower" {
		t.Fatalf("outer call = %+v", e)
	}
	inner := e.Args[0]
	if inner.Kind != dsl.ExprCall || inner.Name != "trim" {
		t.Fatalf("inner call = %+v", inner)
	}
}

func TestParse_IfBecomesConditional(t *testing.T) {
	e, err := dsl.Parse(`if(status == "ACTIVE", "active", "inactive")`)
	if err != nil {
		t.Fatal(err)
	}
	if e.Kind != dsl.ExprConditional {
		t.Fatalf("kind = %q, want conditional", e.Kind)
	}
	if len(e.Args) != 3 {
		t.Fatalf("args len = %d, want 3", len(e.Args))
	}
}

func TestParse_BinaryOperators(t *testing.T) {
	for _, op := range []string{"==", "!=", ">", "<", ">=", "<="} {
		expr := "age " + op + " 18"
		e, err := dsl.Parse(expr)
		if err != nil {
			t.Fatalf("Parse(%q): %v", expr, err)
		}
		if e.Kind != dsl.ExprBinary {
			t.Fatalf("Parse(%q) kind = %q, want binary", expr, e.Kind)
		}
		if e.Op != op {
			t.Fatalf("Parse(%q) op = %q, want %q", expr, e.Op, op)
		}
	}
}

func TestParse_TrailingInputError(t *testing.T) {
	_, err := dsl.Parse("lower(email) GARBAGE")
	if err == nil {
		t.Fatal("expected error for trailing input")
	}
}

func TestParse_UnterminatedStringError(t *testing.T) {
	_, err := dsl.Parse(`"unterminated`)
	if err == nil {
		t.Fatal("expected error for unterminated string")
	}
}

func TestParse_EmptyArgList(t *testing.T) {
	// coalesce with no args
	_, err := dsl.Parse("coalesce()")
	if err != nil {
		t.Fatalf("empty arg list should be valid, got: %v", err)
	}
}

func TestParse_MultiArgFunction(t *testing.T) {
	e, err := dsl.Parse(`replace(name, "foo", "bar")`)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Args) != 3 {
		t.Fatalf("expected 3 args, got %d", len(e.Args))
	}
}

// ── ToSQL tests ───────────────────────────────────────────────────────────────

func TestToSQL_Column(t *testing.T) {
	e, _ := dsl.Parse("email")
	sql, err := dsl.ToSQL(e)
	if err != nil {
		t.Fatal(err)
	}
	if sql != `"email"` {
		t.Fatalf("sql = %q, want %q", sql, `"email"`)
	}
}

func TestToSQL_StringLiteral(t *testing.T) {
	e, _ := dsl.Parse(`"hello"`)
	sql, err := dsl.ToSQL(e)
	if err != nil {
		t.Fatal(err)
	}
	if sql != `'hello'` {
		t.Fatalf("sql = %q, want 'hello'", sql)
	}
}

func TestToSQL_BoolLiteral(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
	}{
		{"true", "TRUE"},
		{"false", "FALSE"},
	} {
		e, _ := dsl.Parse(tc.input)
		sql, err := dsl.ToSQL(e)
		if err != nil {
			t.Fatalf("ToSQL(%q): %v", tc.input, err)
		}
		if sql != tc.want {
			t.Fatalf("ToSQL(%q) = %q, want %q", tc.input, sql, tc.want)
		}
	}
}

func TestToSQL_NullLiteral(t *testing.T) {
	e, _ := dsl.Parse("null")
	sql, err := dsl.ToSQL(e)
	if err != nil {
		t.Fatal(err)
	}
	if sql != "NULL" {
		t.Fatalf("sql = %q, want NULL", sql)
	}
}

func TestToSQL_FunctionLower(t *testing.T) {
	e, _ := dsl.Parse("lower(email)")
	sql, err := dsl.ToSQL(e)
	if err != nil {
		t.Fatal(err)
	}
	if sql != `lower("email")` {
		t.Fatalf("sql = %q, want lower(\"email\")", sql)
	}
}

func TestToSQL_FunctionIsBlank(t *testing.T) {
	e, _ := dsl.Parse("is_blank(name)")
	sql, err := dsl.ToSQL(e)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, "IS NULL") {
		t.Fatalf("is_blank sql should contain IS NULL, got: %q", sql)
	}
}

func TestToSQL_BinaryExpr(t *testing.T) {
	e, _ := dsl.Parse(`status == "ACTIVE"`)
	sql, err := dsl.ToSQL(e)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, "==") {
		t.Fatalf("binary sql = %q, expected ==", sql)
	}
}

func TestToSQL_ConditionalExpr(t *testing.T) {
	e, _ := dsl.Parse(`if(status == "ACTIVE", "active", "inactive")`)
	sql, err := dsl.ToSQL(e)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(sql, "CASE WHEN") {
		t.Fatalf("conditional sql = %q, want CASE WHEN ...", sql)
	}
}

func TestToSQL_UnknownFunction(t *testing.T) {
	e := dsl.Expression{Kind: dsl.ExprCall, Name: "not_a_real_function"}
	_, err := dsl.ToSQL(e)
	if err == nil {
		t.Fatal("expected error for unknown function")
	}
}

func TestToSQL_MapFunctionNotInSQL(t *testing.T) {
	e, _ := dsl.Parse("map(status, null)")
	_, err := dsl.ToSQL(e)
	if err == nil {
		t.Fatal("map() is not supported in SQL target, expected error")
	}
}

// ── ValidateExpr tests ────────────────────────────────────────────────────────

func TestValidateExpr_UnknownFunction(t *testing.T) {
	e := dsl.Expression{Kind: dsl.ExprCall, Name: "nonexistent"}
	errs := dsl.ValidateExpr(e)
	if len(errs) == 0 {
		t.Fatal("expected validation error for unknown function")
	}
}

func TestValidateExpr_WrongArgCount(t *testing.T) {
	// trim takes exactly 1 arg
	e := dsl.Expression{
		Kind: dsl.ExprCall,
		Name: "trim",
		Args: []dsl.Expression{
			{Kind: dsl.ExprColumn, Value: "a"},
			{Kind: dsl.ExprColumn, Value: "b"},
		},
	}
	errs := dsl.ValidateExpr(e)
	if len(errs) == 0 {
		t.Fatal("expected validation error for wrong arg count")
	}
}

func TestValidateExpr_ValidFunction(t *testing.T) {
	e, _ := dsl.Parse("lower(email)")
	errs := dsl.ValidateExpr(e)
	if len(errs) != 0 {
		t.Fatalf("unexpected validation errors: %v", errs)
	}
}

func TestValidateExpr_NestedError(t *testing.T) {
	// lower(nonexistent_fn())
	e := dsl.Expression{
		Kind: dsl.ExprCall,
		Name: "lower",
		Args: []dsl.Expression{
			{Kind: dsl.ExprCall, Name: "unknown_fn"},
		},
	}
	errs := dsl.ValidateExpr(e)
	if len(errs) == 0 {
		t.Fatal("expected nested validation error")
	}
}

// ── EvalRow tests ─────────────────────────────────────────────────────────────

func TestEvalRow_Column(t *testing.T) {
	e, _ := dsl.Parse("name")
	result, err := dsl.EvalRow(e, map[string]interface{}{"name": "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	if result != "Ada" {
		t.Fatalf("result = %v, want Ada", result)
	}
}

func TestEvalRow_Literal(t *testing.T) {
	e, _ := dsl.Parse(`"constant"`)
	result, err := dsl.EvalRow(e, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result != "constant" {
		t.Fatalf("result = %v, want constant", result)
	}
}

func TestEvalRow_Trim(t *testing.T) {
	e, _ := dsl.Parse("trim(name)")
	result, err := dsl.EvalRow(e, map[string]interface{}{"name": "  Ada  "})
	if err != nil {
		t.Fatal(err)
	}
	if result != "Ada" {
		t.Fatalf("result = %v, want Ada", result)
	}
}

func TestEvalRow_Lower(t *testing.T) {
	e, _ := dsl.Parse("lower(email)")
	result, err := dsl.EvalRow(e, map[string]interface{}{"email": "ALICE@EXAMPLE.COM"})
	if err != nil {
		t.Fatal(err)
	}
	if result != "alice@example.com" {
		t.Fatalf("result = %v, want alice@example.com", result)
	}
}

func TestEvalRow_Upper(t *testing.T) {
	e, _ := dsl.Parse("upper(code)")
	result, err := dsl.EvalRow(e, map[string]interface{}{"code": "abc"})
	if err != nil {
		t.Fatal(err)
	}
	if result != "ABC" {
		t.Fatalf("result = %v, want ABC", result)
	}
}

func TestEvalRow_ExtractDomain(t *testing.T) {
	e, _ := dsl.Parse("extract_domain(email)")
	result, err := dsl.EvalRow(e, map[string]interface{}{"email": "alice@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if result != "example.com" {
		t.Fatalf("result = %v, want example.com", result)
	}
}

func TestEvalRow_ExtractDomainNoAt(t *testing.T) {
	e, _ := dsl.Parse("extract_domain(email)")
	result, err := dsl.EvalRow(e, map[string]interface{}{"email": "not_an_email"})
	if err != nil {
		t.Fatal(err)
	}
	if result != nil {
		t.Fatalf("result = %v, want nil for no @", result)
	}
}

func TestEvalRow_Coalesce(t *testing.T) {
	e, _ := dsl.Parse(`coalesce(a, b, "default")`)
	result, err := dsl.EvalRow(e, map[string]interface{}{"a": nil, "b": nil})
	if err != nil {
		t.Fatal(err)
	}
	if result != "default" {
		t.Fatalf("result = %v, want default", result)
	}
}

func TestEvalRow_Coalesce_FirstNonNull(t *testing.T) {
	e, _ := dsl.Parse(`coalesce(a, b, "default")`)
	result, err := dsl.EvalRow(e, map[string]interface{}{"a": nil, "b": "found"})
	if err != nil {
		t.Fatal(err)
	}
	if result != "found" {
		t.Fatalf("result = %v, want found", result)
	}
}

func TestEvalRow_IsBlank_True(t *testing.T) {
	e, _ := dsl.Parse("is_blank(name)")
	result, err := dsl.EvalRow(e, map[string]interface{}{"name": "  "})
	if err != nil {
		t.Fatal(err)
	}
	if result != true {
		t.Fatalf("result = %v, want true", result)
	}
}

func TestEvalRow_IsBlank_False(t *testing.T) {
	e, _ := dsl.Parse("is_blank(name)")
	result, err := dsl.EvalRow(e, map[string]interface{}{"name": "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	if result != false {
		t.Fatalf("result = %v, want false", result)
	}
}

func TestEvalRow_IsValidEmail(t *testing.T) {
	e, _ := dsl.Parse("is_valid_email(email)")
	for _, tc := range []struct {
		email string
		want  bool
	}{
		{"alice@example.com", true},
		{"bad-email", false},
		{"@nodomain", false},
		{"user@sub.domain.co", true},
	} {
		result, err := dsl.EvalRow(e, map[string]interface{}{"email": tc.email})
		if err != nil {
			t.Fatalf("EvalRow(%q): %v", tc.email, err)
		}
		if result != tc.want {
			t.Fatalf("is_valid_email(%q) = %v, want %v", tc.email, result, tc.want)
		}
	}
}

func TestEvalRow_Contains(t *testing.T) {
	e, _ := dsl.Parse(`contains(name, "Ada")`)
	result, err := dsl.EvalRow(e, map[string]interface{}{"name": "Ada Lovelace"})
	if err != nil {
		t.Fatal(err)
	}
	if result != true {
		t.Fatalf("result = %v, want true", result)
	}
}

func TestEvalRow_StartsWith(t *testing.T) {
	e, _ := dsl.Parse(`starts_with(code, "US")`)
	result, err := dsl.EvalRow(e, map[string]interface{}{"code": "US-123"})
	if err != nil {
		t.Fatal(err)
	}
	if result != true {
		t.Fatalf("result = %v, want true", result)
	}
}

func TestEvalRow_EndsWith(t *testing.T) {
	e, _ := dsl.Parse(`ends_with(filename, ".csv")`)
	result, err := dsl.EvalRow(e, map[string]interface{}{"filename": "data.csv"})
	if err != nil {
		t.Fatal(err)
	}
	if result != true {
		t.Fatalf("result = %v, want true", result)
	}
}

func TestEvalRow_Conditional(t *testing.T) {
	e, _ := dsl.Parse(`if(status == "ACTIVE", "yes", "no")`)
	for _, tc := range []struct {
		status string
		want   string
	}{
		{"ACTIVE", "yes"},
		{"INACTIVE", "no"},
	} {
		result, err := dsl.EvalRow(e, map[string]interface{}{"status": tc.status})
		if err != nil {
			t.Fatalf("EvalRow(status=%q): %v", tc.status, err)
		}
		if result != tc.want {
			t.Fatalf("if(status=%q) = %v, want %q", tc.status, result, tc.want)
		}
	}
}

func TestEvalRow_BinaryComparisons(t *testing.T) {
	for _, tc := range []struct {
		expr string
		row  map[string]interface{}
		want bool
	}{
		{`age > 18`, map[string]interface{}{"age": "20"}, true},
		{`age > 18`, map[string]interface{}{"age": "15"}, false},
		{`age >= 18`, map[string]interface{}{"age": "18"}, true},
		{`age < 18`, map[string]interface{}{"age": "15"}, true},
		{`age <= 18`, map[string]interface{}{"age": "18"}, true},
		{`name != "Bob"`, map[string]interface{}{"name": "Alice"}, true},
	} {
		e, err := dsl.Parse(tc.expr)
		if err != nil {
			t.Fatalf("Parse(%q): %v", tc.expr, err)
		}
		result, err := dsl.EvalRow(e, tc.row)
		if err != nil {
			t.Fatalf("EvalRow(%q): %v", tc.expr, err)
		}
		if result != tc.want {
			t.Fatalf("EvalRow(%q) = %v, want %v", tc.expr, result, tc.want)
		}
	}
}

func TestEvalRow_ParseDate(t *testing.T) {
	e, _ := dsl.Parse(`parse_date(dt)`)
	result, err := dsl.EvalRow(e, map[string]interface{}{"dt": "2024-01-15"})
	if err != nil {
		t.Fatal(err)
	}
	if result != "2024-01-15" {
		t.Fatalf("result = %v, want 2024-01-15", result)
	}
}

func TestEvalRow_ParseNumber(t *testing.T) {
	e, _ := dsl.Parse(`parse_number(amount)`)
	result, err := dsl.EvalRow(e, map[string]interface{}{"amount": "1,234.56"})
	if err != nil {
		t.Fatal(err)
	}
	if result.(float64) != 1234.56 {
		t.Fatalf("result = %v, want 1234.56", result)
	}
}

func TestEvalRow_NormalizeWhitespace(t *testing.T) {
	e, _ := dsl.Parse("normalize_whitespace(name)")
	result, err := dsl.EvalRow(e, map[string]interface{}{"name": "  Ada   Lovelace  "})
	if err != nil {
		t.Fatal(err)
	}
	if result != "Ada Lovelace" {
		t.Fatalf("result = %v, want 'Ada Lovelace'", result)
	}
}

func TestEvalRow_Replace(t *testing.T) {
	e, _ := dsl.Parse(`replace(name, "foo", "bar")`)
	result, err := dsl.EvalRow(e, map[string]interface{}{"name": "foo baz foo"})
	if err != nil {
		t.Fatal(err)
	}
	if result != "bar baz bar" {
		t.Fatalf("result = %v, want 'bar baz bar'", result)
	}
}

func TestEvalRow_UnknownFunction(t *testing.T) {
	e := dsl.Expression{Kind: dsl.ExprCall, Name: "not_a_function", Args: []dsl.Expression{}}
	_, err := dsl.EvalRow(e, nil)
	if err == nil {
		t.Fatal("expected error for unknown function")
	}
}

func TestEvalRow_Split(t *testing.T) {
	e, _ := dsl.Parse(`split(tags, ",")`)
	result, err := dsl.EvalRow(e, map[string]interface{}{"tags": "a,b,c"})
	if err != nil {
		t.Fatal(err)
	}
	parts, ok := result.([]string)
	if !ok {
		t.Fatalf("result type = %T, want []string", result)
	}
	if len(parts) != 3 {
		t.Fatalf("parts len = %d, want 3", len(parts))
	}
}
