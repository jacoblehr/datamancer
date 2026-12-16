package transform

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"

	"datamancer/src/backend/domain"
)

// The desktop's TransformOp union and the engine's operations are one
// contract: an op missing on either side cannot be authored or cannot run.
func TestUITransformOpsMatchEngine(t *testing.T) {
	ts, err := os.ReadFile(filepath.Join("..", "..", "ui", "src", "types", "index.ts"))
	if err != nil {
		t.Fatal(err)
	}
	union := regexp.MustCompile(`(?s)export type TransformOp =(.*?)\n\n`).FindSubmatch(ts)
	if union == nil {
		t.Fatal("TransformOp union not found in types/index.ts")
	}
	var ui []string
	for _, m := range regexp.MustCompile(`'([a-z_]+)'`).FindAllSubmatch(union[1], -1) {
		ui = append(ui, string(m[1]))
	}

	files, err := filepath.Glob(filepath.Join("..", "domain", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var engine []string
	fset := token.NewFileSet()
	for _, file := range files {
		f, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			spec, ok := n.(*ast.ValueSpec)
			if !ok || len(spec.Values) != len(spec.Names) {
				return true
			}
			if ident, ok := spec.Type.(*ast.Ident); !ok || ident.Name != "TransformOp" {
				return true
			}
			for _, v := range spec.Values {
				if lit, ok := v.(*ast.BasicLit); ok {
					value, _ := strconv.Unquote(lit.Value)
					engine = append(engine, value)
				}
			}
			return true
		})
	}

	slices.Sort(ui)
	slices.Sort(engine)
	if !slices.Equal(ui, engine) {
		t.Fatalf("UI TransformOp %v\nengine ops     %v", ui, engine)
	}
	for _, op := range engine {
		if err := ValidateOperation(domain.TransformOp(op)); err != nil {
			t.Errorf("declared op %q is not runnable: %v", op, err)
		}
	}
}
