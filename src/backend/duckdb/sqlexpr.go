package duckdb

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
)

// Typed SQL expressions for derived and filter_rows.
//
// Expressions support arithmetic, boolean logic, CASE, IN, and selected
// functions, with DuckDB's typing and NULL rules.
//
// A user expression is never trusted as SQL. It is parsed by DuckDB
// (json_serialize_sql, which only parses), and the tree must be exactly one
// expression over the step's columns whose every node and function is on an
// allow-list. Anything else is refused before any data is touched. The
// allow-list is the security boundary: it keeps out subqueries, window and
// aggregate functions, table functions, file and environment access, and
// non-deterministic functions (random, now, uuid), since a replayed run must
// reproduce the original.

const (
	maxSQLExpressionLength = 4000
	maxSQLExpressionNodes  = 500
	maxSQLExpressionDepth  = 100
	exprAlias              = "x"
	exprTable              = "t"
)

// sqlExpressionFunctions are the function names an expression may call, as
// DuckDB reports them: operators appear as functions named by their symbol.
var sqlExpressionFunctions = map[string]string{
	// Arithmetic and comparison operators. "/" is decimal division, "//" is integer division.
	"+": "operator", "-": "operator", "*": "operator", "/": "operator", "//": "operator", "%": "operator",
	"||": "operator", "~~": "operator", "!~~": "operator", "~~*": "operator", "!~~*": "operator",
	"regexp_full_match": "operator",
	// Numbers
	"abs": "number", "round": "number", "floor": "number", "ceil": "number", "sign": "number",
	"sqrt": "number", "ln": "number", "log10": "number", "exp": "number", "pow": "number",
	"greatest": "number", "least": "number", "trunc": "number",
	// Text
	"lower": "text", "upper": "text", "trim": "text", "ltrim": "text", "rtrim": "text", "length": "text",
	"left": "text", "right": "text", "substr": "text", "replace": "text",
	"regexp_replace": "text", "regexp_extract": "text", "regexp_matches": "text",
	"starts_with": "text", "ends_with": "text", "contains": "text", "concat": "text", "concat_ws": "text",
	"strip_accents": "text", "reverse": "text", "split_part": "text", "strpos": "text", "nullif": "text",
	// Dates
	"year": "date", "month": "date", "day": "date", "dayofweek": "date", "dayofyear": "date",
	"week": "date", "quarter": "date", "date_part": "date", "date_diff": "date",
	"date_trunc": "date", "strftime": "date", "strptime": "date", "try_strptime": "date", "make_date": "date",
	"last_day": "date", "to_days": "date", "to_months": "date", "to_years": "date",
	"to_hours": "date", "to_minutes": "date", "to_seconds": "date",
}

// SQLExpressionFunctions lists the allowed function names by group, for the
// step catalog and the editor.
func SQLExpressionFunctions() map[string][]string {
	groups := map[string][]string{}
	for name, group := range sqlExpressionFunctions {
		groups[group] = append(groups[group], name)
	}
	for _, names := range groups {
		sort.Strings(names)
	}
	return groups
}

// sqlExpressionClockNames parse as plain column references, but DuckDB resolves
// them to the clock or the session when no such column exists. They change
// between runs, so they are refused outright; a column with one of these names
// must be renamed first.
var sqlExpressionClockNames = []string{
	"current_date", "current_time", "current_timestamp", "current_user", "current_role", "current_schema",
	"current_catalog", "session_user", "user", "localtime", "localtimestamp",
}

// sqlExpressionOperators are the OPERATOR node types allowed. NOT is folded
// into the comparison it negates, so it has no node of its own.
var sqlExpressionOperators = []string{
	"OPERATOR_IS_NULL", "OPERATOR_IS_NOT_NULL", "COMPARE_IN", "COMPARE_NOT_IN", "OPERATOR_COALESCE", "OPERATOR_NOT",
}

// sqlExpressionCastTypes are the types an expression may cast to.
var sqlExpressionCastTypes = []string{"VARCHAR", "BIGINT", "INTEGER", "DOUBLE", "DECIMAL", "BOOLEAN", "DATE", "TIMESTAMP"}

// sqlExpressionParser is one small, locked-down in-memory DuckDB used only to
// parse. It never holds data.
var sqlExpressionParser struct {
	once sync.Once
	mu   sync.Mutex
	db   *sql.DB
	err  error
}

func parserDB() (*sql.DB, error) {
	p := &sqlExpressionParser
	p.once.Do(func() {
		db, err := OpenDB("")
		if err != nil {
			p.err = err
			return
		}
		db.SetMaxOpenConns(1)
		for _, stmt := range []string{
			"SET memory_limit = '64MB'", "SET threads = 1",
			"SET enable_external_access = false", "SET lock_configuration = true",
		} {
			if _, err := db.Exec(stmt); err != nil {
				db.Close()
				p.err = fmt.Errorf("expression parser: %w", err)
				return
			}
		}
		p.db = db
	})
	return p.db, p.err
}

// CheckSQLExpression verifies that expr is a single allowed expression and
// returns the columns it reads. It does not bind column names to a table;
// unknown columns are reported by DuckDB when the step runs or previews.
func CheckSQLExpression(expr string) (columns []string, err error) {
	if strings.TrimSpace(expr) == "" {
		return nil, errors.New("expression is empty")
	}
	if len(expr) > maxSQLExpressionLength {
		return nil, fmt.Errorf("expression is longer than %d characters", maxSQLExpressionLength)
	}
	if strings.ContainsRune(expr, 0) {
		return nil, errors.New("expression contains a null character")
	}
	db, err := parserDB()
	if err != nil {
		return nil, err
	}
	// The expression is later compiled as "(" expr ")" in front of other SQL,
	// so it must close where its parentheses do. A trailing line comment such as
	// "1) AS x FROM t --" hides the suffix from a one-line parse; parsing with
	// the suffix on its own line refuses that, and the one-line parse keeps
	// refusing a comment that would hide the compiled closing parenthesis.
	var item map[string]any
	for _, suffix := range []string{"\n) AS ", ") AS "} {
		if item, err = parseSQLExpression(db, "SELECT ("+expr+suffix+exprAlias+" FROM "+exprTable); err != nil {
			return nil, err
		}
	}
	w := &exprWalker{columns: map[string]bool{}}
	if err := w.walk(item, 0); err != nil {
		return nil, err
	}
	columns = make([]string, 0, len(w.columns))
	for name := range w.columns {
		columns = append(columns, name)
	}
	sort.Strings(columns)
	return columns, nil
}

// parseSQLExpression parses query without running it and returns its one
// select item.
func parseSQLExpression(db *sql.DB, query string) (map[string]any, error) {
	var raw any
	p := &sqlExpressionParser
	p.mu.Lock()
	// json_serialize_sql requires a constant; the parser database has external
	// access disabled and its configuration locked, and only parses this text.
	scanErr := db.QueryRow("SELECT json_serialize_sql(" + quoteLiteral(query) + ")").Scan(&raw)
	p.mu.Unlock()
	if scanErr != nil {
		return nil, fmt.Errorf("expression could not be parsed: %w", scanErr)
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var tree struct {
		Error      bool   `json:"error"`
		Message    string `json:"error_message"`
		Statements []struct {
			Node json.RawMessage `json:"node"`
		} `json:"statements"`
	}
	if err := json.Unmarshal(encoded, &tree); err != nil {
		return nil, err
	}
	if tree.Error {
		return nil, fmt.Errorf("invalid expression: %s", firstSentence(tree.Message))
	}
	if len(tree.Statements) != 1 {
		return nil, errors.New("an expression must be a single expression, not several statements")
	}
	var node map[string]any
	if err := json.Unmarshal(tree.Statements[0].Node, &node); err != nil {
		return nil, err
	}
	return checkExpressionShape(node)
}

func firstSentence(message string) string {
	line, _, _ := strings.Cut(message, "\n")
	return strings.TrimSpace(line)
}

// checkExpressionShape requires the parsed query to be exactly
// SELECT <one expression> AS x FROM t, and returns that expression.
func checkExpressionShape(node map[string]any) (map[string]any, error) {
	list, _ := node["select_list"].([]any)
	if len(list) != 1 {
		return nil, errors.New("an expression must be a single value, not a list")
	}
	item, _ := list[0].(map[string]any)
	if item == nil || item["alias"] != exprAlias {
		return nil, errors.New("an expression must not set its own name")
	}
	from, _ := node["from_table"].(map[string]any)
	if from == nil || from["type"] != "BASE_TABLE" || from["table_name"] != exprTable || from["schema_name"] != "" || from["catalog_name"] != "" || from["alias"] != "" {
		return nil, errors.New("an expression cannot contain its own FROM clause")
	}
	for _, key := range []string{"where_clause", "having", "qualify", "sample"} {
		if node[key] != nil {
			return nil, fmt.Errorf("an expression cannot contain %s", strings.ToUpper(strings.TrimSuffix(key, "_clause")))
		}
	}
	for _, key := range []string{"group_expressions", "group_sets", "modifiers"} {
		if items, _ := node[key].([]any); len(items) > 0 {
			return nil, errors.New("an expression cannot contain GROUP BY, ORDER BY, LIMIT or DISTINCT")
		}
	}
	if cte, _ := node["cte_map"].(map[string]any); cte != nil {
		if entries, _ := cte["map"].([]any); len(entries) > 0 {
			return nil, errors.New("an expression cannot contain WITH")
		}
	}
	return item, nil
}

type exprWalker struct {
	nodes   int
	columns map[string]bool
}

func (w *exprWalker) walk(v any, depth int) error {
	node, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	if w.nodes++; w.nodes > maxSQLExpressionNodes {
		return fmt.Errorf("expression is too large (more than %d parts)", maxSQLExpressionNodes)
	}
	if depth > maxSQLExpressionDepth {
		return fmt.Errorf("expression is nested more than %d levels deep", maxSQLExpressionDepth)
	}
	class, _ := node["class"].(string)
	typ, _ := node["type"].(string)
	if class == "" {
		// Not an expression node (an ORDER_MODIFIER block, a CASE branch pair,
		// a type description): walk into it so nested expressions are checked.
		return w.walkChildren(node, depth)
	}
	switch class {
	case "COLUMN_REF":
		names, _ := node["column_names"].([]any)
		if len(names) != 1 {
			return errors.New("columns are referenced by name only, without a table prefix")
		}
		name, _ := names[0].(string)
		if slices.Contains(sqlExpressionClockNames, strings.ToLower(name)) {
			return fmt.Errorf("%s is not allowed: it changes between runs. Use a fixed date, or rename a column with this name first", name)
		}
		w.columns[name] = true
	case "CONSTANT", "COMPARISON", "CONJUNCTION", "BETWEEN", "CASE":
	case "CAST":
		if err := checkCast(node); err != nil {
			return err
		}
	case "OPERATOR":
		if !slices.Contains(sqlExpressionOperators, typ) {
			return fmt.Errorf("%s is not allowed in an expression", describeNode(typ))
		}
	case "FUNCTION":
		name, _ := node["function_name"].(string)
		if operator, isPostfix := strings.CutSuffix(name, "__postfix"); isPostfix {
			// DuckDB reads "a ==" as the postfix operator "==".
			return fmt.Errorf("the expression is incomplete: nothing follows %s", operator)
		}
		if _, ok := sqlExpressionFunctions[strings.ToLower(name)]; !ok {
			return fmt.Errorf("function %q is not allowed in an expression", name)
		}
		if node["distinct"] == true || node["filter"] != nil || node["order_bys"] != nil && !isEmptyOrdering(node["order_bys"]) {
			return fmt.Errorf("function %q cannot use DISTINCT, FILTER or ORDER BY", name)
		}
	case "SUBQUERY":
		return errors.New("subqueries are not allowed in an expression")
	case "WINDOW":
		return errors.New("window functions are not allowed in an expression")
	case "PARAMETER":
		return errors.New("parameters are not allowed in an expression")
	case "STAR":
		return errors.New("* is not allowed in an expression")
	default:
		return fmt.Errorf("%s is not allowed in an expression", describeNode(class))
	}
	return w.walkChildren(node, depth)
}

func (w *exprWalker) walkChildren(node map[string]any, depth int) error {
	for key, child := range node {
		if key == "cast_type" {
			continue // a type description, not an expression
		}
		switch c := child.(type) {
		case map[string]any:
			if err := w.walk(c, depth+1); err != nil {
				return err
			}
		case []any:
			for _, item := range c {
				if err := w.walk(item, depth+1); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func isEmptyOrdering(v any) bool {
	if m, ok := v.(map[string]any); ok {
		orders, _ := m["orders"].([]any)
		return len(orders) == 0
	}
	return v == nil
}

func describeNode(kind string) string {
	if kind == "" {
		return "this construct"
	}
	return strings.ToLower(strings.ReplaceAll(kind, "_", " "))
}

func checkCast(node map[string]any) error {
	target, _ := node["cast_type"].(map[string]any)
	id, _ := target["id"].(string)
	if slices.Contains(sqlExpressionCastTypes, id) {
		return nil
	}
	// INTERVAL 'n day' is a cast of a literal; only a literal may become an interval.
	if id == "INTERVAL" {
		if child, _ := node["child"].(map[string]any); child != nil && child["class"] == "CONSTANT" {
			return nil
		}
	}
	return fmt.Errorf("casting to %s is not allowed (use one of %s)", strings.ToLower(id), strings.ToLower(strings.Join(sqlExpressionCastTypes, ", ")))
}
