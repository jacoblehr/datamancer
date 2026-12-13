package duckdb

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
)

// Phase 23.1 depends on DuckDB parsing and type-checking a user expression
// inside the same locked-down mode the SQL-step sandbox uses. These tests pin
// the behaviours that design relies on, so a DuckDB upgrade that changes one
// fails here rather than in a user's recipe.

func lockedDownDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("duckdb", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	for _, stmt := range []string{
		"SET autoinstall_known_extensions = false",
		"SET autoload_known_extensions = false",
		"CREATE TABLE t (qty BIGINT, price DOUBLE, name VARCHAR, d DATE)",
		"SET enable_external_access = false",
		"SET lock_configuration = true",
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	return db
}

// resultType returns the type DuckDB infers for expr over table t, or the binder error.
func resultType(db *sql.DB, expr string) (string, error) {
	rows, err := db.Query("DESCRIBE SELECT " + expr + " AS x FROM t")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var name, typ string
	var null, key, def, extra sql.NullString
	for rows.Next() {
		if err := rows.Scan(&name, &typ, &null, &key, &def, &extra); err != nil {
			return "", err
		}
	}
	return typ, rows.Err()
}

func TestExpressionTypesComeFromTheBinderInTheSandbox(t *testing.T) {
	db := lockedDownDB(t)
	for expr, want := range map[string]string{
		"qty * price":         "DOUBLE",
		"qty // 2":            "BIGINT", // integer division is //
		"qty / 2":             "DOUBLE", // and / is not
		"round(price, 2) + 1": "DOUBLE",
		"name IN ('a', 'b')":  "BOOLEAN",
		"year(d)":             "BIGINT",
		"upper(name) || 'x'":  "VARCHAR",
		"CASE WHEN qty > 3 AND name IS NOT NULL THEN 'big' ELSE 'small' END": "VARCHAR",
	} {
		if got, err := resultType(db, expr); err != nil || got != want {
			t.Errorf("%s: type %q, err %v, want %s", expr, got, err, want)
		}
	}
}

func TestBinderErrorsNameTheClosestColumn(t *testing.T) {
	db := lockedDownDB(t)
	_, err := resultType(db, "qty * prise")
	if err == nil || !strings.Contains(err.Error(), `Candidate bindings: "t.price"`) {
		t.Fatalf("a misspelled column should come with a suggestion: %v", err)
	}
}

// parseTree returns json_serialize_sql's tree for one SELECT.
func parseTree(t *testing.T, db *sql.DB, query string) map[string]any {
	t.Helper()
	var raw any
	if err := db.QueryRow("SELECT json_serialize_sql(" + quoteLiteral(query) + ")").Scan(&raw); err != nil {
		t.Fatalf("json_serialize_sql under the sandbox settings: %v", err)
	}
	tree, ok := raw.(map[string]any)
	if !ok {
		t.Fatalf("unexpected tree type %T", raw)
	}
	return tree
}

// nodeClasses collects every "class" in a parse tree, which is what an
// allow-list walker inspects.
func nodeClasses(v any, found map[string]bool) {
	switch node := v.(type) {
	case map[string]any:
		if class, ok := node["class"].(string); ok {
			found[class] = true
		}
		if name, ok := node["function_name"].(string); ok {
			found["fn:"+name] = true
		}
		for _, child := range node {
			nodeClasses(child, found)
		}
	case []any:
		for _, child := range node {
			nodeClasses(child, found)
		}
	}
}

func TestParseTreeExposesWhatAnAllowListMustBlock(t *testing.T) {
	db := lockedDownDB(t)
	classes := func(expr string) map[string]bool {
		tree := parseTree(t, db, "SELECT "+expr+" AS x FROM t")
		if tree["error"] != false {
			t.Fatalf("%s: %v", expr, tree)
		}
		found := map[string]bool{}
		nodeClasses(tree, found)
		return found
	}
	// Binding accepts both of these, so only a tree walk can refuse them.
	if got := classes("random()"); !got["fn:random"] {
		t.Errorf("random() should appear as a function node: %v", got)
	}
	if got := classes("(SELECT count(*) FROM t)"); !got["SUBQUERY"] {
		t.Errorf("a scalar subquery should appear as a SUBQUERY node: %v", got)
	}
	// Arithmetic is a FUNCTION node named by its operator, so an allow-list
	// must cover operators by name, not by a separate operator class.
	if got := classes("qty * price + 1"); !got["COLUMN_REF"] || !got["CONSTANT"] || !got["fn:*"] || !got["fn:+"] {
		t.Errorf("column and constant nodes, and + and * as functions, expected: %v", got)
	}
}

// An expression is spliced into SELECT <expr> AS x FROM t, so anything that
// escapes the expression position must be visible in the tree's outer shape.
func TestSmuggledClausesShowUpInTheOuterShape(t *testing.T) {
	db := lockedDownDB(t)
	shape := func(expr string) (selectItems int, hasWhere bool, statements int, err error) {
		var raw any
		if err = db.QueryRow("SELECT json_serialize_sql(" + quoteLiteral("SELECT "+expr+" AS x FROM t") + ")").Scan(&raw); err != nil {
			return
		}
		encoded, _ := json.Marshal(raw)
		var tree struct {
			Error      bool `json:"error"`
			Statements []struct {
				Node struct {
					SelectList []any `json:"select_list"`
					Where      any   `json:"where_clause"`
				} `json:"node"`
			} `json:"statements"`
		}
		if err = json.Unmarshal(encoded, &tree); err != nil {
			return
		}
		if tree.Error || len(tree.Statements) == 0 {
			return 0, false, len(tree.Statements), nil
		}
		node := tree.Statements[0].Node
		return len(node.SelectList), node.Where != nil, len(tree.Statements), nil
	}
	if n, where, stmts, err := shape("qty * price"); err != nil || n != 1 || where || stmts != 1 {
		t.Errorf("a plain expression: %d items, where=%v, %d statements, %v", n, where, stmts, err)
	}
	if n, _, _, _ := shape("1 AS y, 2"); n == 1 {
		t.Error("a second select item must change the shape")
	}
	if _, where, _, _ := shape("1 FROM t WHERE qty > 0 --"); !where {
		t.Error("a smuggled WHERE must change the shape")
	}
	if _, _, stmts, _ := shape("1 FROM t; DROP TABLE t; --"); stmts == 1 {
		t.Error("a second statement must change the shape")
	}
}
