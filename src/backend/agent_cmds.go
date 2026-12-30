package main

// Machine-readable commands for scripts and agents. None of them needs the
// desktop app, and none writes outside a scratch directory or stdout (except
// inspect --draft --out, which creates a new file):
//
//	steps [--json | --schema]           the step catalog, or a JSON Schema for workflow.v1
//	test --recipe FILE [--json]         structural check, no data needed (testcmd.go)
//	inspect --input FILE [--samples]    shape and quality of one file (JSON)
//	inspect --input FILE --draft        draft a recipe from an issue scan (no model)
//	run --dry-run --recipe FILE --input ...
//	                                    run on a scratch copy, return a bounded result
//	                                    and per-step row counts (JSON)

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

	"datamancer/src/backend/catalog"
	"datamancer/src/backend/domain"
	"datamancer/src/backend/generate"
	"datamancer/src/backend/server"
)

func writeJSON(v any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(v)
}

func stepsCommand(args []string) int {
	flags := flag.NewFlagSet("steps", flag.ContinueOnError)
	asJSON := flags.Bool("json", false, "print JSON instead of a summary")
	schema := flags.Bool("schema", false, "print a JSON Schema for workflow.v1 recipes")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || (*asJSON && *schema) {
		fmt.Fprintln(os.Stderr, stepsUsage)
		return exitUsage
	}
	if *schema {
		return commandResult(writeJSON(catalog.Schema()))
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

// validateRecipe checks a recipe without data: exit 0 when valid, 1 when not.
// quiet prints nothing for a valid recipe (test --cases goes on to run it).
func validateRecipe(recipePath string, asJSON, quiet bool) int {
	text, err := os.ReadFile(recipePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "datamancer:", err)
		return exitFailed
	}
	report := catalog.Validate(string(text))
	if quiet && report.Valid {
		return exitOK
	}
	if asJSON {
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
		if report.Valid {
			fmt.Fprintf(os.Stderr, "datamancer: %s is valid (%d steps)\n", recipePath, report.Steps)
		}
	}
	if !report.Valid {
		return exitFailed
	}
	return exitOK
}

// withScratch runs fn against a server over a throwaway data directory, so
// inspecting or previewing never touches ~/.datamancer or ~/.datamancer-cli.
func withScratch(fn func(ctx context.Context, srv *server.Server) error) error {
	scratch, err := os.MkdirTemp("", "datamancer-agent-")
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
	draft := flags.Bool("draft", false, "print a draft recipe from the issue scan instead of the scan")
	out := flags.String("out", "", "with --draft: write the recipe to this new file instead of stdout")
	asJSON := flags.Bool("json", false, "with --draft: print recipe, steps, review items and validation as JSON")
	if err := flags.Parse(args); err != nil || *input == "" || flags.NArg() != 0 ||
		(*draft && *samples) || (!*draft && (*out != "" || *asJSON)) {
		fmt.Fprintln(os.Stderr, inspectUsage)
		return exitUsage
	}
	if *draft {
		return draftRecipe(*input, *out, *asJSON)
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
	// ReferenceEmptied counts values a compare's reference_steps emptied.
	ReferenceEmptied map[string]int64 `json:"referenceEmptied,omitempty"`
}

// RunSummary is the machine-readable outcome of a run.
type RunSummary struct {
	OK       bool   `json:"ok"`
	ExitCode int    `json:"exitCode"`
	Error    string `json:"error,omitempty"`
	// Reason says why a failed run exited as it did: "needs-review" (exit 2),
	// "gate", "check" or "drift" (all exit 3), or "failed" (exit 1).
	Reason       string                  `json:"reason,omitempty"`
	Output       string                  `json:"output,omitempty"`
	RowsIn       int64                   `json:"rowsIn"`
	RowsOut      int64                   `json:"rowsOut"`
	Steps        []StepSummary           `json:"steps"`
	Drift        []domain.DriftWarning   `json:"drift"`
	Warnings     []string                `json:"warnings"`
	CheckFailure *domain.RunCheckFailure `json:"checkFailure,omitempty"`
	// Column changes that did not stop the run: columns the inputs lack (and
	// which of those were filled with empty values), columns the primary input
	// adds, and columns the output had last time.
	NotInFile      []string `json:"notInFile,omitempty"`
	FilledEmpty    []string `json:"filledEmpty,omitempty"`
	NewColumns     []string `json:"newColumns,omitempty"`
	DroppedColumns []string `json:"droppedColumns,omitempty"`
}

func summarizeRun(result *server.HeadlessResult, runErr error) RunSummary {
	summary := RunSummary{OK: runErr == nil, Steps: []StepSummary{}, Drift: []domain.DriftWarning{}, Warnings: []string{}}
	if runErr != nil {
		summary.ExitCode = runExitCode(runErr)
		summary.Error = runErr.Error()
		summary.Reason = runReason(runErr)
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
	summary.NotInFile, summary.FilledEmpty, summary.DroppedColumns = run.ColumnsNotInFile(), run.ColumnsFilledEmpty(), run.DroppedColumns
	if run.Binding != nil {
		summary.NewColumns = run.Binding.NewColumns
	}
	if run.Drift != nil {
		summary.Drift = run.Drift
	}
	for _, m := range run.StepMetrics {
		summary.Steps = append(summary.Steps, StepSummary{ID: m.StepID, Name: m.Name, Op: m.Op, RowsIn: m.RowsIn, RowsOut: m.RowsOut, Emptied: m.NewNulls, ReferenceEmptied: m.ReferenceNewNulls})
	}
	// Rejected runs too: emptied values can explain, or hide, findings.
	summary.Warnings = append(summary.Warnings, server.StepWarnings(run)...)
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

// dryRun runs a recipe on a scratch copy (run --dry-run) and prints the run
// summary with the first limit result rows. Nothing persists.
func dryRun(recipePath string, inputs inputFlags, limit int) int {
	text, err := os.ReadFile(recipePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "datamancer:", err)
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
		scratch := filepath.Join(os.TempDir(), fmt.Sprintf("datamancer-preview-%d.csv", time.Now().UnixNano()))
		defer os.Remove(scratch)
		result, runErr := srv.RunHeadlessInputs(ctx, string(text), inputs, scratch, server.HeadlessOptions{})
		out.RunSummary = summarizeRun(result, runErr)
		out.Output = ""
		out.Columns, out.Rows = []string{}, [][]string{}
		if runErr != nil {
			code = out.ExitCode
			return nil
		}
		columns, rows, truncated, readErr := readCSVHead(scratch, limit)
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

// draftRecipe drafts a recipe from an issue scan of one file (inspect
// --draft). It never runs the recipe. The recipe goes to stdout (or out, which
// must not exist); the reasoning goes to stderr, or to stdout as JSON.
func draftRecipe(input, out string, asJSON bool) int {
	var draft *generate.Draft
	err := withScratch(func(ctx context.Context, srv *server.Server) error {
		result, err := srv.InspectFile(ctx, input, false)
		if err != nil {
			return err
		}
		draft, err = generate.FromInspect(result)
		return err
	})
	if err != nil {
		return commandResult(err)
	}
	if out != "" {
		file, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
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
	case asJSON:
		if err := writeJSON(draft); err != nil {
			return commandResult(err)
		}
	default:
		if out == "" {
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
		fmt.Fprintln(os.Stderr, "datamancer: draft only; check it with `run --dry-run` before running")
	}
	if !draft.Validation.Valid {
		return exitFailed
	}
	return exitOK
}
