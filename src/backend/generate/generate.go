// Package generate drafts a workflow.v1 recipe from an issue scan: the
// profiler's detected problems and the fixes it already suggests. It needs no
// model and reads no cell values. Anything it is unsure about is left out of
// the steps or added disabled, and listed for review, so a draft never
// silently changes data in a way the scan could not justify.
//
// A model-assisted generator can start from this draft and refine it; the
// draft is also the fallback when no provider is configured.
package generate

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"datamancer/src/backend/catalog"
	"datamancer/src/backend/domain"
	"datamancer/src/backend/recipe"
)

// Item explains one step or one point left for the user to decide.
type Item struct {
	// Name is a short label, also used as the step name in the recipe.
	Name   string `json:"name,omitempty"`
	Column string `json:"column,omitempty"`
	Op     string `json:"op,omitempty"`
	Reason string `json:"reason"`
	// Config is the step as the workflow editor saves it (op, column, params),
	// so clients can add it without parsing the recipe. Steps only.
	Config map[string]any `json:"config,omitempty"`
	// Disabled marks a step written with enabled: false.
	Disabled bool `json:"disabled,omitempty"`
}

// Draft is a generated recipe and why each part exists.
type Draft struct {
	Recipe string `json:"recipe"`
	// Steps are the steps added, in order. Disabled ones are marked.
	Steps []Item `json:"steps"`
	// Disabled lists steps added with enabled: false because the scan cannot
	// tell whether they are safe (for example ambiguous dates).
	Disabled []Item `json:"disabled"`
	// Review lists problems found that no step was generated for.
	Review     []Item         `json:"review"`
	Validation catalog.Report `json:"validation"`
}

var slug = regexp.MustCompile(`[^a-z0-9]+`)

func stepID(op, column string) string {
	id := op
	if s := strings.Trim(slug.ReplaceAllString(strings.ToLower(column), "-"), "-"); s != "" {
		id += "-" + s
	}
	return id
}

type planned struct {
	order int
	spec  recipe.StepSpec
	item  Item
	off   bool
}

// FromInspect drafts a recipe for the file described by result.
func FromInspect(result *domain.InspectResult) (*Draft, error) {
	if result == nil || len(result.Columns) == 0 {
		return nil, fmt.Errorf("generate: the file has no columns")
	}
	base := strings.TrimSuffix(filepath.Base(result.File), filepath.Ext(result.File))
	r := recipe.Recipe{Version: "workflow.v1", Name: "Clean " + base}
	input := recipe.InputSpec{ID: "main", Name: base}
	// Column names only. The profile's inferred types are not the importer's
	// column types, and a contract that disagrees with the importer blocks the
	// run on the very file the draft was made from. Types can be added once
	// the user has reviewed the draft.
	for _, c := range result.Columns {
		input.Columns = append(input.Columns, recipe.ColumnSpec{Name: c.Name})
	}
	r.Inputs = []recipe.InputSpec{input}

	draft := &Draft{Steps: []Item{}, Disabled: []Item{}, Review: []Item{}}
	var plan []planned
	used := map[string]bool{}
	add := func(order int, op, column, reason string, params map[string]any, off bool) {
		id := stepID(op, column)
		for n := 2; used[id]; n++ {
			id = fmt.Sprintf("%s-%d", stepID(op, column), n)
		}
		used[id] = true
		config := map[string]any{"op": op}
		if column != "" {
			config["column"] = column
		}
		if params != nil {
			config["params"] = params
		}
		name := strings.ReplaceAll(op, "_", " ")
		name = strings.ToUpper(name[:1]) + name[1:]
		if column != "" {
			name += " " + column
		}
		spec := recipe.StepSpec{ID: id, Type: "transform", Name: name, Config: config}
		if off {
			disabled := false
			spec.Enabled = &disabled
		}
		plan = append(plan, planned{order: order, spec: spec, item: Item{Name: name, Column: column, Op: op, Reason: reason, Config: maps.Clone(config), Disabled: off}, off: off})
	}

	// Cleaning runs before parsing and validation; row removal runs last so
	// that rows differing only in whitespace or case are compared cleaned.
	const (
		orderTrim = iota
		orderCase
		orderValidate
		orderParse
		orderDedup
	)
	for _, issue := range result.Issues {
		switch issue.Type {
		case domain.IssueTypeLeadingTrailing:
			add(orderTrim, "trim", issue.Column, issue.Message, nil, false)
		case domain.IssueTypeInconsistentEnum:
			add(orderCase, "lowercase", issue.Column, issue.Message, nil, false)
		case domain.IssueTypeInvalidEmail:
			add(orderValidate, "validate_email", issue.Column, issue.Message+"; invalid values become empty", nil, false)
		case domain.IssueTypeMixedDateFormats:
			// Slash and dash dates can be day-first or month-first; the scan
			// cannot tell, so the user opts in after checking.
			add(orderParse, "parse_date", issue.Column, issue.Message+"; set format (e.g. %d/%m/%Y or %m/%d/%Y), then enable", nil, true)
		case domain.IssueTypeDuplicateRows:
			add(orderDedup, "dedup_rows", "", issue.Message, nil, false)
		case domain.IssueTypeHighNullRate, domain.IssueTypeMixedTypes, domain.IssueTypeSuspiciousOutlier:
			draft.Review = append(draft.Review, Item{Column: issue.Column, Reason: issue.Message + "; no step generated, decide how to handle it"})
		}
	}
	if result.DuplicateRows > 0 && !used["dedup_rows"] {
		add(orderDedup, "dedup_rows", "", fmt.Sprintf("%d exact duplicate rows", result.DuplicateRows), nil, false)
	}
	for order := orderTrim; order <= orderDedup; order++ {
		for _, p := range plan {
			if p.order != order {
				continue
			}
			r.Steps = append(r.Steps, p.spec)
			if p.off {
				draft.Disabled = append(draft.Disabled, p.item)
			}
			draft.Steps = append(draft.Steps, p.item)
		}
	}
	if len(r.Steps) == 0 {
		draft.Review = append(draft.Review, Item{Reason: "the scan found nothing to fix; the recipe has no steps"})
	}
	out, err := yaml.Marshal(&r)
	if err != nil {
		return nil, fmt.Errorf("generate: %w", err)
	}
	draft.Recipe = string(out)
	draft.Validation = catalog.Validate(draft.Recipe)
	return draft, nil
}

// StepsOf lists a valid recipe's steps as items, so clients can show and add
// steps from any recipe (a draft or a model's refinement) the same way.
// Config is the step as the workflow editor saves it.
func StepsOf(text string) ([]Item, error) {
	wf, err := recipe.Unmarshal(text)
	if err != nil {
		return nil, err
	}
	items := []Item{}
	for _, step := range wf.Steps {
		config := maps.Clone(map[string]any(step.Config))
		op, _ := config["op"].(string)
		column, _ := config["column"].(string)
		name := step.Name
		if name == "" {
			name = op
		}
		items = append(items, Item{Name: name, Column: column, Op: op, Config: config, Disabled: !step.Enabled})
	}
	return items, nil
}
