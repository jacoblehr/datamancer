package catalog

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"refinery/src/backend/domain"
	"refinery/src/backend/transform"
)

// engineOps reads the TransformOp constants from domain/step.go, so adding an
// operation without cataloguing it fails here.
func engineOps(t *testing.T) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "../domain/step.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var ops []string
	ast.Inspect(file, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok || spec.Type == nil {
			return true
		}
		if ident, ok := spec.Type.(*ast.Ident); !ok || ident.Name != "TransformOp" {
			return true
		}
		for _, v := range spec.Values {
			if lit, ok := v.(*ast.BasicLit); ok {
				value, _ := strconv.Unquote(lit.Value)
				ops = append(ops, value)
			}
		}
		return true
	})
	if len(ops) < 20 {
		t.Fatalf("found only %d operations in domain/step.go; parser out of date?", len(ops))
	}
	return ops
}

func TestCatalogMatchesEngineOperations(t *testing.T) {
	var catalogued []string
	for _, s := range Steps() {
		catalogued = append(catalogued, string(s.Op))
		if err := transform.ValidateOperation(s.Op); err != nil {
			t.Errorf("catalog lists %q but the engine rejects it: %v", s.Op, err)
		}
		if s.Summary == "" || s.Category == "" || s.Example == nil {
			t.Errorf("%s: summary, category and example are required", s.Op)
		}
	}
	for _, op := range engineOps(t) {
		if !slices.Contains(catalogued, op) {
			t.Errorf("engine operation %q is missing from the catalog", op)
		}
	}
	if len(catalogued) != len(engineOps(t)) {
		t.Errorf("catalog has %d operations, engine has %d", len(catalogued), len(engineOps(t)))
	}
}

func TestEveryCatalogExampleValidates(t *testing.T) {
	for _, s := range Steps() {
		inputs := []any{map[string]any{"id": "main"}}
		if params, ok := s.Example["params"].(map[string]any); ok {
			if name, ok := params["input"].(string); ok {
				inputs = append(inputs, map[string]any{"id": name})
			}
		}
		doc := map[string]any{"version": "workflow.v1", "name": "example", "inputs": inputs, "steps": []any{s.Example}}
		text, err := json.Marshal(doc) // JSON is YAML
		if err != nil {
			t.Fatal(err)
		}
		report := Validate(string(text))
		if !report.Valid || len(report.Warnings) > 0 {
			t.Errorf("%s example: errors=%v warnings=%v", s.Op, report.Errors, report.Warnings)
		}
	}
}

func TestShippedRecipesValidate(t *testing.T) {
	var recipes []string
	for _, pattern := range []string{"../../../examples/*.recipe.yaml", "../../../examples/*/*.yaml", "../../../examples/*/*.yml"} {
		matches, _ := filepath.Glob(pattern)
		recipes = append(recipes, matches...)
	}
	if len(recipes) == 0 {
		t.Skip("no example recipes found")
	}
	for _, path := range recipes {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), "workflow.v1") {
			continue
		}
		if report := Validate(string(raw)); !report.Valid {
			t.Errorf("%s: %v", path, report.Errors)
		}
	}
}

func TestValidateReportsStepLevelErrors(t *testing.T) {
	cases := []struct {
		name, recipe, want string
		step               int
	}{
		{"unknown op", step("op: trimm\n    column: a"), "unknown operation", 1},
		{"missing column", step("op: trim"), "needs column", 1},
		{"missing param", step("op: replace\n    column: a\n    params: {to: x}"), "from is required", 1},
		{"bad enum", step("op: cast\n    column: a\n    params: {type: money}"), "must be one of", 1},
		{"typo field", step("op: trim\n    colum: a\n    column: a"), "unknown field", 1},
		{"bad expression", step("op: filter_rows\n    params: {lang: sql, expression: 'a =='}"), "the expression is incomplete", 1},
		{"undeclared input", step("op: join\n    params: {input: nope, on: [k]}"), "not declared", 1},
		{"derived output", step("op: derived\n    params: {expression: a + 1}"), "needs outputColumn", 1},
		{"not a step", "version: workflow.v1\nname: x\nsteps:\n  - id: s\n    type: graph\n", "must be transform", 1},
	}
	for _, c := range cases {
		report := Validate(c.recipe)
		if report.Valid || len(report.Errors) == 0 {
			t.Errorf("%s: expected an error", c.name)
			continue
		}
		got := report.Errors[0]
		if got.Step != c.step || !strings.Contains(got.Message, c.want) {
			t.Errorf("%s: got %+v, want step %d containing %q", c.name, got, c.step, c.want)
		}
	}
}

func TestValidateRecipeLevel(t *testing.T) {
	for name, text := range map[string]string{
		"wrong version": "version: workflow.v2\nname: x\n",
		"no name":       "version: workflow.v1\n",
		"unknown key":   "version: workflow.v1\nname: x\nstepz: []\n",
		"not yaml":      "version: [",
	} {
		if report := Validate(text); report.Valid {
			t.Errorf("%s: expected invalid", name)
		}
	}
	dup := "version: workflow.v1\nname: x\nsteps:\n  - {id: a, type: transform, op: trim, column: c}\n  - {id: a, type: transform, op: trim, column: c}\n"
	if report := Validate(dup); report.Valid || report.Errors[0].Step != 2 {
		t.Errorf("duplicate ids: %+v", report)
	}
}

func TestSchemaListsEveryOperation(t *testing.T) {
	raw, err := json.Marshal(Schema())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range Steps() {
		if !strings.Contains(string(raw), `"`+string(s.Op)+`"`) {
			t.Errorf("schema does not mention %s", s.Op)
		}
	}
	if !strings.Contains(string(raw), string(domain.StepTypeTransform)) {
		t.Error("schema does not constrain step type")
	}
}

func step(body string) string {
	return "version: workflow.v1\nname: x\ninputs:\n  - id: main\nsteps:\n  - id: s\n    type: transform\n    " + body + "\n"
}

func TestSQLExpressionsAreValidatedPerStep(t *testing.T) {
	step := func(body string) string {
		return "version: workflow.v1\nname: x\ninputs:\n  - id: main\nsteps:\n  - id: s\n    type: transform\n    " + body + "\n"
	}
	good := []string{
		"op: derived\n    outputColumn: total\n    params: {lang: sql, expression: 'price * quantity'}",
		"op: filter_rows\n    params: {lang: sql, expression: 'qty > 3 AND price < 10', mode: remove}",
		"op: derived\n    outputColumn: n\n    params: {lang: sql, expression: \"CASE WHEN a IN ('x', 'y') THEN 1 ELSE 0 END\"}",
	}
	for _, body := range good {
		if report := Validate(step(body)); !report.Valid {
			t.Errorf("%s: %v", body, report.Errors)
		}
	}
	bad := []struct{ body, want string }{
		{"op: derived\n    outputColumn: o\n    params: {lang: sql, expression: 'random()'}", `"random" is not allowed`},
		{"op: filter_rows\n    params: {lang: sql, expression: '(SELECT 1)'}", "subqueries"},
		{"op: derived\n    outputColumn: o\n    params: {lang: python, expression: 'a'}", "lang must be one of sql"},
		{"op: derived\n    outputColumn: o\n    params: {expression: 'price * quantity'}", "classic expression language was removed"},
	}
	for _, c := range bad {
		report := Validate(step(c.body))
		if report.Valid || report.Errors[0].Step != 1 || !strings.Contains(report.Errors[0].Message, c.want) {
			t.Errorf("%s: %+v, want error containing %q", c.body, report.Errors, c.want)
		}
	}
	doc := Expressions()
	if len(doc.Functions["operator"]) == 0 || len(doc.Notes) == 0 {
		t.Fatalf("the typed mode is undocumented: %+v", doc)
	}
	for _, example := range doc.Examples {
		body := "op: derived\n    outputColumn: o\n    params: {lang: sql, expression: \"" + strings.ReplaceAll(example, `"`, `\"`) + "\"}"
		if report := Validate(step(body)); !report.Valid {
			t.Errorf("documented example %q is invalid: %v", example, report.Errors)
		}
	}
}

func TestSQLIsTheOnlyExpressionLanguage(t *testing.T) {
	for _, op := range []string{"derived", "filter_rows"} {
		entry, ok := ByOp(domain.TransformOp(op))
		if !ok {
			t.Fatalf("%s missing from the catalog", op)
		}
		params, _ := entry.Example["params"].(map[string]any)
		if params["lang"] != "sql" {
			t.Errorf("the %s example must show lang: sql, got %v", op, params)
		}
		var lang *Param
		for i := range entry.Params {
			if entry.Params[i].Name == "lang" {
				lang = &entry.Params[i]
			}
		}
		if lang == nil || !lang.Required || len(lang.Enum) != 1 || lang.Enum[0] != "sql" {
			t.Errorf("%s: lang must be a required parameter whose only value is sql: %+v", op, lang)
		}
	}
	raw, err := json.Marshal(Expressions())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(raw)), "classic") {
		t.Errorf("the expression documentation should not mention the removed language: %s", raw)
	}
}

// The classic language was removed. A step written for it must fail with a
// message that says what happened and how to fix it, not be read as SQL (a
// classic expression like lower(trim(x)) is valid SQL with different meaning).
func TestClassicStepsFailWithAMigrationMessage(t *testing.T) {
	for _, body := range []string{
		"op: filter_rows\n    params: {expression: 'status == \"paid\"'}",
		"op: derived\n    outputColumn: o\n    params: {expression: 'lower(trim(name))'}",
		"op: derived\n    outputColumn: o\n    params: {lang: '', expression: 'a'}",
	} {
		report := Validate(step(body))
		if report.Valid || len(report.Errors) != 1 {
			t.Errorf("%s: want exactly one error, got %+v", body, report.Errors)
			continue
		}
		got := report.Errors[0]
		if got.Step != 1 || got.Field != "params.lang" || !strings.Contains(got.Message, "classic expression language was removed") || !strings.Contains(got.Message, "status = 'paid'") {
			t.Errorf("%s: %+v", body, got)
		}
	}
	if report := Validate(step("op: filter_rows\n    params: {lang: sql, expression: \"status = 'paid'\"}")); !report.Valid {
		t.Errorf("the SQL form must be valid: %+v", report.Errors)
	}
}

// The cookbook is how most "new cleaning steps" are done: one derived or
// filter step. Each entry must validate as a step, and the duckdb tests run it.
func TestCookbookIsPublishedAndEveryEntryValidatesAsAStep(t *testing.T) {
	doc := Expressions()
	if len(doc.Cookbook) < 15 {
		t.Fatalf("the published cookbook is thin: %d entries", len(doc.Cookbook))
	}
	for _, item := range doc.Cookbook {
		expression := "\"" + strings.ReplaceAll(strings.ReplaceAll(item.Expression, `\`, `\\`), `"`, `\"`) + "\""
		body := "op: derived\n    outputColumn: out\n    params: {lang: sql, expression: " + expression + "}"
		if item.Filter {
			body = "op: filter_rows\n    params: {lang: sql, expression: " + expression + "}"
		}
		if report := Validate(step(body)); !report.Valid {
			t.Errorf("%s: %v", item.Task, report.Errors)
		}
	}
}
