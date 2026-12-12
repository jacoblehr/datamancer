package domain

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The desktop's TypeScript interfaces mirror these structs. A field the UI
// declares but the backend never sends is always undefined, which is how a
// renamed or removed Go field breaks the UI without a compile error. The
// reverse (a Go field the UI does not declare) is allowed: the UI only needs
// what it shows.
func TestUITypesMatchDomainStructs(t *testing.T) {
	ts, err := os.ReadFile(filepath.Join("..", "..", "ui", "src", "types", "index.ts"))
	if err != nil {
		t.Fatal(err)
	}
	structs := map[string]reflect.Type{}
	for _, v := range []any{
		Artifact{}, DiffSummary{}, ColumnDiff{}, Automation{}, AutomationEvent{}, AutomationJob{}, InputBinding{}, ColumnMapping{},
		DriftWarning{}, BindingProfile{}, CorrectionSpec{}, Dataset{}, Column{}, DatasetSource{}, FileImportOptions{}, Issue{},
		SuggestedFix{}, Profile{}, TopValue{}, StringLengthStats{}, ColumnProfile{}, DetectedPattern{}, DistributionBin{}, Project{},
		Run{}, RunProvenance{}, RunCheckFailure{}, RunReferenceInput{}, RunMetrics{}, StepMetrics{}, TransformSpec{}, Workflow{},
		InputContract{}, ColumnContract{}, SchemaFingerprint{}, OutputContract{}, WorkflowStep{},
	} {
		structs[reflect.TypeOf(v).Name()] = reflect.TypeOf(v)
	}
	// UI fields served by a wrapper in the server package rather than by the
	// domain struct (server.AutomationStatus adds them to Automation).
	extra := map[string]map[string]bool{"Automation": {"jobs": true, "nextRun": true, "pending": true}}
	for _, m := range regexp.MustCompile(`(?s)export interface (\w+)(?:<[^>]*>)? (?:extends [\w, ]+ )?\{(.*?)\n\}`).FindAllStringSubmatch(string(ts), -1) {
		name, body := m[1], m[2]
		typ, ok := structs[name]
		if !ok {
			continue
		}
		uiFields := map[string]bool{}
		for _, f := range regexp.MustCompile(`(?m)^  (\w+)\??:`).FindAllStringSubmatch(body, -1) {
			uiFields[f[1]] = true
		}
		goFields := jsonFields(typ)
		var missing []string
		for f := range uiFields {
			if !goFields[f] && !extra[name][f] {
				missing = append(missing, f)
			}
		}
		sort.Strings(missing)
		if len(missing) > 0 {
			t.Errorf("%s: the UI declares %v, which the backend does not send", name, missing)
		}
	}
}

func jsonFields(typ reflect.Type) map[string]bool {
	out := map[string]bool{}
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		tag := field.Tag.Get("json")
		name, _, _ := strings.Cut(tag, ",")
		if name == "-" {
			continue
		}
		if name == "" {
			if field.Anonymous {
				for f := range jsonFields(field.Type) {
					out[f] = true
				}
				continue
			}
			name = field.Name
		}
		out[name] = true
	}
	return out
}
