package duckdb

import "testing"

// An accepted expression is compiled as "(" expr ")" in front of other SQL. A
// line comment must not let it close that parenthesis itself and cut off the
// FROM clause that follows.
func TestSQLExpressionCannotCommentOutWhatFollows(t *testing.T) {
	for _, expr := range []string{
		"1) AS x FROM t --",
		"amount) AS x FROM t --",
		"amount > 0) AS x FROM t; --",
		"amount -- trailing note",
	} {
		if _, err := CheckSQLExpression(expr); err == nil {
			t.Errorf("accepted %q", expr)
		}
	}
	// A comment that ends before the expression does is still allowed.
	for _, expr := range []string{"amount -- note\n > 0", "amount /* note */ > 0", "'--' || name"} {
		if _, err := CheckSQLExpression(expr); err != nil {
			t.Errorf("refused %q: %v", expr, err)
		}
	}
}
