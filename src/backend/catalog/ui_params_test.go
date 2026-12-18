package catalog

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

// uiOnlyParams are params the desktop form writes that recipes don't use:
// join and union accept a fixed dataset ID in the app.
var uiOnlyParams = map[string][]string{"join": {"dataset"}, "union": {"dataset"}}

// The desktop keeps a step's params when its operation changes only if the
// new operation reads them (OP_PARAMS in views/transform/spec.ts). A param
// missing there would be silently dropped on an operation switch.
func TestUIOpParamsMatchCatalog(t *testing.T) {
	ts, err := os.ReadFile(filepath.Join("..", "..", "ui", "src", "views", "transform", "spec.ts"))
	if err != nil {
		t.Fatal(err)
	}
	table := regexp.MustCompile(`(?s)export const OP_PARAMS[^{]*\{(.*?)\n\}`).FindSubmatch(ts)
	if table == nil {
		t.Fatal("OP_PARAMS not found in views/transform/spec.ts")
	}
	ui := map[string][]string{}
	for _, row := range regexp.MustCompile(`(?m)^\s*([a-z_]+): \[(.*?)\],`).FindAllSubmatch(table[1], -1) {
		names := []string{}
		for _, m := range regexp.MustCompile(`'([A-Za-z_]+)'`).FindAllSubmatch(row[2], -1) {
			names = append(names, string(m[1]))
		}
		ui[string(row[1])] = names
	}
	steps := Steps()
	if len(ui) != len(steps) {
		t.Errorf("OP_PARAMS has %d ops, catalog has %d", len(ui), len(steps))
	}
	for _, step := range steps {
		want := uiOnlyParams[string(step.Op)]
		for _, p := range step.Params {
			want = append(want, p.Name)
		}
		got := ui[string(step.Op)]
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("OP_PARAMS[%s] = %v, want %v", step.Op, got, want)
		}
	}
}
