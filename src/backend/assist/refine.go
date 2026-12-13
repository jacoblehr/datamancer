package assist

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"refinery/src/backend/catalog"
	"refinery/src/backend/domain"
	"refinery/src/backend/generate"
)

// System is the fixed instruction sent with every refinement.
const System = `You write data-cleaning recipes for Refinery (format workflow.v1, YAML).
Reply with ONLY the complete recipe YAML: no prose and no code fences.

Rules:
- Use only operations from the step catalog, with the parameters it lists.
- For any derived or filter_rows expression, write lang: sql and a SQL expression, using only the functions the catalog lists. Never use the classic expression language: it is legacy and has no arithmetic or and/or.
- Declare one input with id main, and give every step a unique id and type: transform.
- Use only the columns listed in the profile; never invent columns.
- Keep what the starting draft gets right. Add or change steps only for the goal or for problems the profile shows.
- Steps that could lose or change data in ways the profile cannot justify must not be added.`

// Input is what a refinement is built from. Profile must not include samples:
// the prompt never contains cell values.
type Input struct {
	Goal    string
	Profile *domain.InspectResult
	Draft   *generate.Draft
}

// BuildRequest returns exactly what will be sent to the provider. The desktop
// app shows this text before the first request.
func BuildRequest(in Input) (Request, error) {
	if in.Profile == nil || in.Draft == nil {
		return Request{}, errors.New("a profile and a draft are required")
	}
	if in.Profile.SamplesIncluded {
		return Request{}, errors.New("refusing to send a profile that includes sample values")
	}
	profile, err := json.Marshal(in.Profile)
	if err != nil {
		return Request{}, err
	}
	steps, err := json.Marshal(map[string]any{"steps": catalog.Steps(), "expressions": catalog.Expressions()})
	if err != nil {
		return Request{}, err
	}
	goal := strings.TrimSpace(in.Goal)
	if goal == "" {
		goal = "Clean this file so it is ready to use."
	}
	var prompt strings.Builder
	fmt.Fprintf(&prompt, "Goal: %s\n\nProfile of the input file (no cell values):\n%s\n\n", goal, profile)
	fmt.Fprintf(&prompt, "Step catalog and expression language:\n%s\n\n", steps)
	fmt.Fprintf(&prompt, "Starting draft from a deterministic scan of the same profile:\n%s", in.Draft.Recipe)
	return Request{System: System, Prompt: prompt.String()}, nil
}

// Hash identifies a request, so the app can prove that what it displayed is
// what it sends.
func Hash(r Request) string {
	sum := sha256.Sum256([]byte(r.System + "\x00" + r.Prompt))
	return hex.EncodeToString(sum[:])
}

// Result is a refined recipe. Steps is empty unless Validation.Valid.
type Result struct {
	Recipe     string          `json:"recipe"`
	Validation catalog.Report  `json:"validation"`
	Steps      []generate.Item `json:"steps"`
	Retried    bool            `json:"retried"`
	Provider   string          `json:"provider"`
}

// Refine asks the provider for a recipe, validates it, and retries once with
// the validation errors. A reply that still does not validate is returned as
// invalid with no steps: it is never repaired silently or offered for use.
func Refine(ctx context.Context, p Provider, req Request) (*Result, error) {
	reply, err := p.Complete(ctx, req)
	if err != nil {
		return nil, err
	}
	result := &Result{Provider: p.Describe()}
	recipe := ExtractYAML(reply)
	report := catalog.Validate(recipe)
	if !report.Valid {
		retry := Request{System: req.System, Prompt: req.Prompt + "\n\nYour previous reply was:\n" + recipe +
			"\nIt failed validation:\n" + describeErrors(report) + "\nReply with the corrected recipe YAML only."}
		reply, err = p.Complete(ctx, retry)
		if err != nil {
			return nil, err
		}
		recipe = ExtractYAML(reply)
		report = catalog.Validate(recipe)
		result.Retried = true
	}
	result.Recipe, result.Validation, result.Steps = recipe, report, []generate.Item{}
	if report.Valid {
		if result.Steps, err = generate.StepsOf(recipe); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func describeErrors(r catalog.Report) string {
	var lines []string
	for i, issue := range r.Errors {
		if i == 8 {
			break
		}
		lines = append(lines, "- "+issue.String())
	}
	return strings.Join(lines, "\n")
}

var fence = regexp.MustCompile("(?s)```(?:ya?ml)?\\s*\n(.*?)```")

// ExtractYAML returns the recipe from a reply, tolerating a code fence or
// leading prose.
func ExtractYAML(reply string) string {
	text := strings.TrimSpace(reply)
	if m := fence.FindStringSubmatch(text); m != nil {
		return strings.TrimSpace(m[1]) + "\n"
	}
	if i := strings.Index(text, "version:"); i > 0 {
		text = text[i:]
	}
	return text + "\n"
}
