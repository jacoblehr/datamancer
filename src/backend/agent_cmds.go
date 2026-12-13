package main

// Machine-readable commands for scripts and assistants. None of them needs the
// desktop app, and none writes outside a scratch directory or stdout:
//
//	steps [--json]                     the step catalog and expression language
//	schema                             JSON Schema for workflow.v1 recipes
//	validate --recipe FILE [--json]    structural check, no data needed
//	inspect --input FILE [--samples]   shape and quality of one file (JSON)
//	generate --input FILE [--out F]    draft a recipe from an issue scan (no model)
//	preview --recipe FILE --input ...  run on a scratch copy, return a bounded
//	                                   result and per-step row counts (JSON)

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"refinery/src/backend/assist"
	"refinery/src/backend/catalog"
	"refinery/src/backend/domain"
	"refinery/src/backend/generate"
	"refinery/src/backend/server"
)

func writeJSON(v any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(v)
}

func stepsCommand(args []string) int {
	flags := flag.NewFlagSet("steps", flag.ContinueOnError)
	asJSON := flags.Bool("json", false, "print JSON instead of a summary")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: refinery-backend steps [--json]")
		return exitUsage
	}
	if *asJSON {
		return commandResult(writeJSON(map[string]any{
			"version":     "workflow.v1",
			"steps":       catalog.Steps(),
			"expressions": catalog.Expressions(),
		}))
	}
	last := ""
	for _, step := range catalog.Steps() {
		if step.Category != last {
			fmt.Printf("\n%s\n", strings.ToUpper(step.Category))
			last = step.Category
		}
		fmt.Printf("  %-18s %s\n", step.Op, step.Summary)
	}
	fmt.Println("\nUse --json for parameters, examples and the expression language.")
	return exitOK
}

func schemaCommand(args []string) int {
	if len(args) != 0 {
		fmt.Fprintln(os.Stderr, "usage: refinery-backend schema")
		return exitUsage
	}
	return commandResult(writeJSON(catalog.Schema()))
}

// validateCommand exits 0 for a valid recipe and 1 for an invalid one.
func validateCommand(args []string) int {
	flags := flag.NewFlagSet("validate", flag.ContinueOnError)
	recipePath := flags.String("recipe", "", "workflow recipe (YAML, workflow.v1)")
	asJSON := flags.Bool("json", false, "print the report as JSON")
	if err := flags.Parse(args); err != nil || *recipePath == "" {
		fmt.Fprintln(os.Stderr, "usage: refinery-backend validate --recipe FILE [--json]")
		return exitUsage
	}
	text, err := os.ReadFile(*recipePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "refinery:", err)
		return exitFailed
	}
	report := catalog.Validate(string(text))
	if *asJSON {
		if err := writeJSON(report); err != nil {
			return commandResult(err)
		}
	} else {
		for _, issue := range report.Errors {
			fmt.Fprintln(os.Stderr, "error:   "+issue.String())
		}
		for _, issue := range report.Warnings {
			fmt.Fprintln(os.Stderr, "warning: "+issue.String())
		}
		for _, issue := range report.Notes {
			fmt.Fprintln(os.Stderr, "note:    "+issue.String())
		}
		if report.Valid {
			fmt.Fprintf(os.Stderr, "refinery: %s is valid (%d steps)\n", *recipePath, report.Steps)
		}
	}
	if !report.Valid {
		return exitFailed
	}
	return exitOK
}

// withScratch runs fn against a server over a throwaway data directory, so
// inspecting or previewing never touches ~/.refinery or ~/.refinery-cli.
func withScratch(fn func(ctx context.Context, srv *server.Server) error) error {
	scratch, err := os.MkdirTemp("", "refinery-agent-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv, closeAll, err := open(filepath.Join(scratch, "data"))
	if err != nil {
		return err
	}
	defer closeAll()
	return fn(ctx, srv)
}

func inspectCommand(args []string) int {
	flags := flag.NewFlagSet("inspect", flag.ContinueOnError)
	input := flags.String("input", "", "input file (CSV, Parquet, XLSX or JSON)")
	samples := flags.Bool("samples", false, "include value-revealing fields: top values, min/max and sample values")
	if err := flags.Parse(args); err != nil || *input == "" || flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: refinery-backend inspect --input FILE [--samples]")
		return exitUsage
	}
	return commandResult(withScratch(func(ctx context.Context, srv *server.Server) error {
		result, err := srv.InspectFile(ctx, *input, *samples)
		if err != nil {
			return err
		}
		return writeJSON(result)
	}))
}

// StepSummary is one step's effect on the row count, as reported by run --json
// and preview.
type StepSummary struct {
	ID      string           `json:"id,omitempty"`
	Name    string           `json:"name,omitempty"`
	Op      string           `json:"op"`
	RowsIn  int64            `json:"rowsIn"`
	RowsOut int64            `json:"rowsOut"`
	Emptied map[string]int64 `json:"emptied,omitempty"`
}

// RunSummary is the machine-readable outcome of a run.
type RunSummary struct {
	OK           bool                    `json:"ok"`
	ExitCode     int                     `json:"exitCode"`
	Error        string                  `json:"error,omitempty"`
	Output       string                  `json:"output,omitempty"`
	RowsIn       int64                   `json:"rowsIn"`
	RowsOut      int64                   `json:"rowsOut"`
	Steps        []StepSummary           `json:"steps"`
	Drift        []domain.DriftWarning   `json:"drift"`
	Warnings     []string                `json:"warnings"`
	CheckFailure *domain.RunCheckFailure `json:"checkFailure,omitempty"`
}

func summarizeRun(result *server.HeadlessResult, runErr error) RunSummary {
	summary := RunSummary{OK: runErr == nil, Steps: []StepSummary{}, Drift: []domain.DriftWarning{}, Warnings: []string{}}
	if runErr != nil {
		summary.ExitCode = runExitCode(runErr)
		summary.Error = runErr.Error()
	}
	if result == nil {
		return summary
	}
	summary.Output = result.Output
	run := result.Run
	if run == nil {
		return summary
	}
	summary.RowsIn, summary.RowsOut = run.Metrics.RowsIn, run.Metrics.RowsOut
	summary.CheckFailure = run.CheckFailure
	if run.Drift != nil {
		summary.Drift = run.Drift
	}
	for _, m := range run.StepMetrics {
		summary.Steps = append(summary.Steps, StepSummary{ID: m.StepID, Name: m.Name, Op: m.Op, RowsIn: m.RowsIn, RowsOut: m.RowsOut, Emptied: m.NewNulls})
	}
	if runErr == nil {
		summary.Warnings = append(summary.Warnings, server.StepWarnings(run)...)
	}
	return summary
}

// PreviewResult is what preview prints: the run summary plus a bounded view of
// the result. Rows are cell values, returned because the caller asked to see
// the effect of the recipe; limit bounds how many.
type PreviewResult struct {
	RunSummary
	Columns   []string   `json:"columns"`
	Rows      [][]string `json:"rows"`
	Truncated bool       `json:"truncated"`
}

func previewCommand(args []string) int {
	flags := flag.NewFlagSet("preview", flag.ContinueOnError)
	recipePath := flags.String("recipe", "", "workflow recipe (YAML, workflow.v1)")
	inputs := inputFlags{}
	flags.Var(&inputs, "input", "input file; repeat as NAME=FILE for join/union inputs")
	limit := flags.Int("limit", 10, "rows of the result to return (1-100)")
	if err := flags.Parse(args); err != nil || *recipePath == "" || len(inputs) == 0 || *limit < 1 || *limit > 100 || flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: refinery-backend preview --recipe FILE --input FILE [--input NAME=FILE ...] [--limit N]")
		return exitUsage
	}
	text, err := os.ReadFile(*recipePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "refinery:", err)
		return exitFailed
	}
	if report := catalog.Validate(string(text)); !report.Valid {
		summary := RunSummary{ExitCode: exitFailed, Steps: []StepSummary{}, Drift: []domain.DriftWarning{}, Warnings: []string{}}
		summary.Error = "recipe is not valid: " + report.Errors[0].String()
		return finishPreview(PreviewResult{RunSummary: summary, Columns: []string{}, Rows: [][]string{}}, exitFailed)
	}
	var out PreviewResult
	code := exitOK
	err = withScratch(func(ctx context.Context, srv *server.Server) error {
		scratch := filepath.Join(os.TempDir(), fmt.Sprintf("refinery-preview-%d.csv", time.Now().UnixNano()))
		defer os.Remove(scratch)
		result, runErr := srv.RunHeadlessInputs(ctx, string(text), inputs, scratch, server.HeadlessOptions{})
		out.RunSummary = summarizeRun(result, runErr)
		out.Output = ""
		out.Columns, out.Rows = []string{}, [][]string{}
		if runErr != nil {
			code = out.ExitCode
			return nil
		}
		columns, rows, truncated, readErr := readCSVHead(scratch, *limit)
		if readErr != nil {
			return readErr
		}
		out.Columns, out.Rows, out.Truncated = columns, rows, truncated
		return nil
	})
	if err != nil {
		return commandResult(err)
	}
	return finishPreview(out, code)
}

func finishPreview(out PreviewResult, code int) int {
	if err := writeJSON(out); err != nil {
		return commandResult(err)
	}
	return code
}

func readCSVHead(path string, limit int) ([]string, [][]string, bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, false, err
	}
	defer file.Close()
	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1
	columns, err := reader.Read()
	if errors.Is(err, io.EOF) {
		return []string{}, [][]string{}, false, nil
	}
	if err != nil {
		return nil, nil, false, err
	}
	rows := [][]string{}
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return columns, rows, false, nil
		}
		if err != nil {
			return nil, nil, false, err
		}
		if len(rows) == limit {
			return columns, rows, true, nil
		}
		rows = append(rows, record)
	}
}

// generateCommand drafts a recipe from an issue scan of one file. It never
// runs the recipe. The recipe goes to stdout (or --out, which must not exist);
// the reasoning goes to stderr, or to stdout as JSON with --json.
func generateCommand(args []string) int {
	flags := flag.NewFlagSet("generate", flag.ContinueOnError)
	input := flags.String("input", "", "input file (CSV, Parquet, XLSX or JSON)")
	out := flags.String("out", "", "write the recipe to this new file instead of stdout")
	asJSON := flags.Bool("json", false, "print recipe, steps, review items and validation as JSON")
	goal := flags.String("goal", "", "with --ai: what the recipe is for, in one line")
	ai := flags.String("ai", "", "refine the draft with a model: claude or codex (your logged-in CLI), openai or anthropic (API)")
	model := flags.String("model", "", "with --ai: model name (required for openai and anthropic)")
	baseURL := flags.String("base-url", "", "with --ai openai: server address, e.g. http://localhost:11434/v1 for a local model")
	keyEnv := flags.String("key-env", "", "with --ai openai|anthropic: environment variable holding the API key")
	if err := flags.Parse(args); err != nil || *input == "" || flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: refinery-backend generate --input FILE [--out FILE] [--json] [--ai claude|codex|openai|anthropic [--goal TEXT] [--model M] [--base-url URL] [--key-env VAR]]")
		return exitUsage
	}
	var draft *generate.Draft
	var scan *domain.InspectResult
	err := withScratch(func(ctx context.Context, srv *server.Server) error {
		result, err := srv.InspectFile(ctx, *input, false)
		if err != nil {
			return err
		}
		scan = result
		draft, err = generate.FromInspect(result)
		return err
	})
	if err != nil {
		return commandResult(err)
	}
	if *ai != "" {
		refined, err := refineDraft(scan, draft, *ai, *goal, *model, *baseURL, *keyEnv)
		if err != nil {
			return commandResult(err)
		}
		draft = refined
	}
	if *out != "" {
		file, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return commandResult(err)
		}
		_, werr := file.WriteString(draft.Recipe)
		if cerr := file.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			return commandResult(werr)
		}
	}
	switch {
	case *asJSON:
		if err := writeJSON(draft); err != nil {
			return commandResult(err)
		}
	default:
		if *out == "" {
			fmt.Print(draft.Recipe)
		}
		for _, step := range draft.Steps {
			fmt.Fprintf(os.Stderr, "step:    %s %s: %s\n", step.Op, step.Column, step.Reason)
		}
		for _, item := range draft.Review {
			fmt.Fprintf(os.Stderr, "review:  %s: %s\n", item.Column, item.Reason)
		}
		for _, issue := range draft.Validation.Errors {
			fmt.Fprintln(os.Stderr, "error:   "+issue.String())
		}
		fmt.Fprintln(os.Stderr, "refinery: draft only; check it with `preview` before running")
	}
	if !draft.Validation.Valid {
		return exitFailed
	}
	return exitOK
}

// refineDraft asks a model to improve the draft. The request is the same one
// the desktop app shows before sending; what it contains is printed here too.
// A refinement that fails validation is returned as invalid, never repaired.
func refineDraft(scan *domain.InspectResult, draft *generate.Draft, ai, goal, model, baseURL, keyEnv string) (*generate.Draft, error) {
	settings := assist.Settings{Kind: assist.Kind(ai), Model: model, BaseURL: baseURL, KeyEnv: keyEnv}
	if ai == "claude" || ai == "codex" {
		settings.Kind, settings.Command = assist.KindCLI, ai
	}
	provider, err := assist.New(settings, assist.Keychain{})
	if err != nil {
		return nil, err
	}
	req, err := assist.BuildRequest(assist.Input{Goal: goal, Profile: scan, Draft: draft})
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(os.Stderr, "refinery: sending %d bytes (schema, issue scan and step catalog; no cell values) to %s; local: %t\n",
		len(req.System)+len(req.Prompt), provider.Describe(), settings.Local())
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	result, err := assist.Refine(ctx, provider, req)
	if err != nil {
		return nil, err
	}
	if result.Retried {
		fmt.Fprintln(os.Stderr, "refinery: the first reply did not validate; retried once")
	}
	refined := &generate.Draft{Recipe: result.Recipe, Steps: result.Steps, Disabled: []generate.Item{}, Review: draft.Review, Validation: result.Validation}
	for _, step := range result.Steps {
		if step.Disabled {
			refined.Disabled = append(refined.Disabled, step)
		}
	}
	return refined, nil
}
