package duckdb

import (
	"strings"
	"testing"
)

// These tests pin the allow-list's limits and its defence-in-depth checks. Some
// of those checks cannot be reached through real SQL, because DuckDB's parser
// already rejects the input, so they are exercised on crafted syntax trees.
// They exist because mutation testing showed that changing these conditions
// went unnoticed: a security boundary should not have untested edges.

func callNode(name string, children ...any) map[string]any {
	return map[string]any{"class": "FUNCTION", "function_name": name, "children": children}
}

func constNode() map[string]any { return map[string]any{"class": "CONSTANT"} }

func colRef(name string) map[string]any {
	return map[string]any{"class": "COLUMN_REF", "column_names": []any{name}}
}

func TestSQLExpressionLengthLimitIsExact(t *testing.T) {
	atLimit := "qty" + strings.Repeat(" ", maxSQLExpressionLength-len("qty"))
	if len(atLimit) != maxSQLExpressionLength {
		t.Fatal("test setup")
	}
	if _, err := CheckSQLExpression(atLimit); err != nil {
		t.Errorf("an expression of exactly %d characters should be accepted: %v", maxSQLExpressionLength, err)
	}
	if _, err := CheckSQLExpression(atLimit + " "); err == nil || !strings.Contains(err.Error(), "longer than") {
		t.Errorf("one character over the limit should be refused: %v", err)
	}
}

func TestWalkerNodeLimitIsExact(t *testing.T) {
	wide := func(children int) map[string]any {
		kids := make([]any, children)
		for i := range kids {
			kids[i] = constNode()
		}
		return callNode("concat", kids...)
	}
	// The function node counts as one, so max-1 children is exactly max nodes.
	if err := (&exprWalker{columns: map[string]bool{}}).walk(wide(maxSQLExpressionNodes-1), 0); err != nil {
		t.Errorf("exactly %d nodes should be accepted: %v", maxSQLExpressionNodes, err)
	}
	if err := (&exprWalker{columns: map[string]bool{}}).walk(wide(maxSQLExpressionNodes), 0); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("one node over the limit should be refused: %v", err)
	}
}

func TestWalkerDepthLimitIsExact(t *testing.T) {
	chain := func(levels int) map[string]any {
		var node any = constNode()
		for range levels {
			node = callNode("abs", node)
		}
		return node.(map[string]any)
	}
	// A chain of N calls around a constant puts the constant at depth N.
	if err := (&exprWalker{columns: map[string]bool{}}).walk(chain(maxSQLExpressionDepth), 0); err != nil {
		t.Errorf("nesting to depth %d should be accepted: %v", maxSQLExpressionDepth, err)
	}
	if err := (&exprWalker{columns: map[string]bool{}}).walk(chain(maxSQLExpressionDepth+1), 0); err == nil || !strings.Contains(err.Error(), "levels deep") {
		t.Errorf("nesting one level past the limit should be refused: %v", err)
	}
}

// Nesting through a single child (a cast's operand) is counted by a different
// branch of the walker than nesting through a list of arguments.
func TestWalkerDepthLimitAppliesToSingleChildNesting(t *testing.T) {
	chain := func(levels int) map[string]any {
		var node any = constNode()
		for range levels {
			node = map[string]any{"class": "CAST", "cast_type": map[string]any{"id": "VARCHAR"}, "child": node}
		}
		return node.(map[string]any)
	}
	if err := (&exprWalker{columns: map[string]bool{}}).walk(chain(maxSQLExpressionDepth), 0); err != nil {
		t.Errorf("casts nested to depth %d should be accepted: %v", maxSQLExpressionDepth, err)
	}
	if err := (&exprWalker{columns: map[string]bool{}}).walk(chain(maxSQLExpressionDepth+1), 0); err == nil || !strings.Contains(err.Error(), "levels deep") {
		t.Errorf("casts nested one level past the limit should be refused: %v", err)
	}
}

func TestShapeCheckRefusesEveryClauseOutsideTheExpression(t *testing.T) {
	valid := func() map[string]any {
		return map[string]any{
			"select_list":       []any{map[string]any{"alias": exprAlias, "class": "CONSTANT"}},
			"from_table":        map[string]any{"type": "BASE_TABLE", "table_name": exprTable, "schema_name": "", "catalog_name": "", "alias": ""},
			"where_clause":      nil,
			"having":            nil,
			"qualify":           nil,
			"sample":            nil,
			"group_expressions": []any{},
			"group_sets":        []any{},
			"modifiers":         []any{},
			"cte_map":           map[string]any{"map": []any{}},
		}
	}
	if _, err := checkExpressionShape(valid()); err != nil {
		t.Fatalf("the plain shape must pass: %v", err)
	}
	mutations := map[string]func(map[string]any){
		"WHERE":          func(n map[string]any) { n["where_clause"] = map[string]any{"class": "CONSTANT"} },
		"HAVING":         func(n map[string]any) { n["having"] = map[string]any{"class": "CONSTANT"} },
		"QUALIFY":        func(n map[string]any) { n["qualify"] = map[string]any{"class": "CONSTANT"} },
		"SAMPLE":         func(n map[string]any) { n["sample"] = map[string]any{"size": 1} },
		"group by":       func(n map[string]any) { n["group_expressions"] = []any{colRef("a")} },
		"group sets":     func(n map[string]any) { n["group_sets"] = []any{[]any{0}} },
		"order by/limit": func(n map[string]any) { n["modifiers"] = []any{map[string]any{"type": "LIMIT_MODIFIER"}} },
		"WITH":           func(n map[string]any) { n["cte_map"] = map[string]any{"map": []any{map[string]any{"key": "a"}}} },
		"second item": func(n map[string]any) {
			n["select_list"] = []any{map[string]any{"alias": exprAlias}, map[string]any{"alias": "y"}}
		},
		"other alias": func(n map[string]any) { n["select_list"] = []any{map[string]any{"alias": "y"}} },
		"other table": func(n map[string]any) { n["from_table"].(map[string]any)["table_name"] = "other" },
		"schema":      func(n map[string]any) { n["from_table"].(map[string]any)["schema_name"] = "main" },
		"catalog":     func(n map[string]any) { n["from_table"].(map[string]any)["catalog_name"] = "db" },
		"table alias": func(n map[string]any) { n["from_table"].(map[string]any)["alias"] = "z" },
		"subquery":    func(n map[string]any) { n["from_table"].(map[string]any)["type"] = "SUBQUERY" },
	}
	for name, mutate := range mutations {
		node := valid()
		mutate(node)
		if _, err := checkExpressionShape(node); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	// An absent cte_map is not a WITH clause.
	node := valid()
	delete(node, "cte_map")
	if _, err := checkExpressionShape(node); err != nil {
		t.Errorf("a missing cte_map must not be an error: %v", err)
	}
}

func TestFunctionModifiersAreRefusedOnAllowedFunctions(t *testing.T) {
	with := func(key string, value any) map[string]any {
		node := callNode("lower", colRef("name"))
		node[key] = value
		return node
	}
	for name, node := range map[string]map[string]any{
		"DISTINCT": with("distinct", true),
		"FILTER":   with("filter", map[string]any{"class": "CONSTANT"}),
		"ORDER BY": with("order_bys", map[string]any{"orders": []any{map[string]any{"type": "ORDER_BY"}}}),
	} {
		if err := (&exprWalker{columns: map[string]bool{}}).walk(node, 0); err == nil || !strings.Contains(err.Error(), "cannot use DISTINCT, FILTER or ORDER BY") {
			t.Errorf("%s on an allowed function: %v", name, err)
		}
	}
	for name, node := range map[string]map[string]any{
		"no modifiers":      callNode("lower", colRef("name")),
		"distinct false":    with("distinct", false),
		"filter null":       with("filter", nil),
		"empty order_bys":   with("order_bys", map[string]any{"orders": []any{}, "type": "ORDER_MODIFIER"}),
		"order_bys null":    with("order_bys", nil),
		"order_bys no list": with("order_bys", map[string]any{}),
	} {
		if err := (&exprWalker{columns: map[string]bool{}}).walk(node, 0); err != nil {
			t.Errorf("%s should be accepted: %v", name, err)
		}
	}
}

func TestIsEmptyOrdering(t *testing.T) {
	for _, c := range []struct {
		value any
		want  bool
	}{
		{nil, true},
		{map[string]any{}, true},
		{map[string]any{"orders": []any{}}, true},
		{map[string]any{"orders": []any{1}}, false},
		{"unexpected", false},
		{[]any{}, false},
	} {
		if got := isEmptyOrdering(c.value); got != c.want {
			t.Errorf("isEmptyOrdering(%v) = %v, want %v", c.value, got, c.want)
		}
	}
}

func TestCastsToIntervalMustBeLiterals(t *testing.T) {
	cast := func(target string, child map[string]any) map[string]any {
		return map[string]any{"class": "CAST", "cast_type": map[string]any{"id": target}, "child": child}
	}
	walk := func(node map[string]any) error { return (&exprWalker{columns: map[string]bool{}}).walk(node, 0) }
	if err := walk(cast("INTERVAL", constNode())); err != nil {
		t.Errorf("an interval literal should be accepted: %v", err)
	}
	for name, node := range map[string]map[string]any{
		"column":     cast("INTERVAL", colRef("name")),
		"function":   cast("INTERVAL", callNode("lower", colRef("name"))),
		"no child":   {"class": "CAST", "cast_type": map[string]any{"id": "INTERVAL"}},
		"blob":       cast("BLOB", constNode()),
		"unknown":    cast("", constNode()),
		"list type":  cast("LIST", constNode()),
		"struct":     cast("STRUCT", constNode()),
		"no type":    {"class": "CAST", "child": constNode()},
		"union type": cast("UNION", constNode()),
	} {
		if err := walk(node); err == nil || !strings.Contains(err.Error(), "not allowed") {
			t.Errorf("%s should be refused: %v", name, err)
		}
	}
	for _, target := range sqlExpressionCastTypes {
		if err := walk(cast(target, colRef("name"))); err != nil {
			t.Errorf("casting to %s should be allowed: %v", target, err)
		}
	}
}

func TestUnknownNodesAreRefusedWithAReadableName(t *testing.T) {
	walk := func(node map[string]any) error { return (&exprWalker{columns: map[string]bool{}}).walk(node, 0) }
	if err := walk(map[string]any{"class": "LAMBDA"}); err == nil || !strings.Contains(err.Error(), "lambda is not allowed") {
		t.Errorf("an unknown class: %v", err)
	}
	if err := walk(map[string]any{"class": "OPERATOR", "type": "ARRAY_EXTRACT"}); err == nil || !strings.Contains(err.Error(), "array extract is not allowed") {
		t.Errorf("a refused operator: %v", err)
	}
	if err := walk(map[string]any{"class": "OPERATOR"}); err == nil || !strings.Contains(err.Error(), "this construct is not allowed") {
		t.Errorf("an operator with no type: %v", err)
	}
	if got := describeNode(""); got != "this construct" {
		t.Errorf("describeNode(\"\") = %q", got)
	}
	if got := describeNode("LIST_VALUE"); got != "list value" {
		t.Errorf("describeNode = %q", got)
	}
	// A node without a class is a container: its children are still checked.
	container := map[string]any{"orders": []any{callNode("random")}}
	if err := walk(container); err == nil || !strings.Contains(err.Error(), `"random" is not allowed`) {
		t.Errorf("a classless container must be walked: %v", err)
	}
}

func TestClockNamesAreRefusedWhateverTheirCase(t *testing.T) {
	for _, name := range []string{"current_date", "CURRENT_TIMESTAMP", "Localtime", "user"} {
		if _, err := CheckSQLExpression(name); err == nil || !strings.Contains(err.Error(), "changes between runs") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
