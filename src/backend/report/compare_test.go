package report

import (
	"bytes"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func TestCompareReportIsBoundedEscapedAndDeterministic(t *testing.T) {
	d := Data{Workflow: "<workflow>", Run: &domain.Run{ID: "volatile", Status: domain.RunStatusSucceeded}, Compare: []*CompareData{{
		StepID: "compare", InputFingerprint: "input-sha", RecipeFingerprint: "recipe-sha",
		Summary:    domain.CompareSummary{ExpectedRows: 10, ActualRows: 11, Matched: 5, Discrepant: 3, Missing: 2, Unexpected: 1, Tolerated: 1, FieldsCompared: 4, FailOn: []string{"tolerated"}},
		Categories: []CompareCategory{{Name: "value_discrepancy", Total: 100, Shown: 2, Omitted: 98, Samples: []CompareSample{{Key: `["a"]`, ExpectedRawKey: "<expected>", ActualRawKey: "&actual", Field: "amount", Expected: "10.10", Actual: "10.11", Delta: "0.01", Tolerance: "0", Reason: "<reason>"}}}},
	}}}
	var first, second bytes.Buffer
	if err := Write(&first, d); err != nil {
		t.Fatal(err)
	}
	if err := Write(&second, d); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Fatal("identical report inputs produced different bytes")
	}
	html := first.String()
	for _, want := range []string{"Blocking policy", "<code>tolerated</code>", "Paired by key", "including 1 within tolerance", "Input fingerprint", "Recipe fingerprint", "Expected rows", "10", "Actual rows", "11", "Paired by key", "5", "Field differences", "3", "Missing", "2", "Unexpected", "1", "Within tolerance (tolerated)", "1", "Fields compared", "4", "shown 2", "omitted 98", "&lt;expected&gt;", "&amp;actual"} {
		if !strings.Contains(html, want) {
			t.Fatalf("report missing %q: %s", want, html)
		}
	}
	if strings.Contains(html, "<expected>") || strings.Contains(html, "<reason>") {
		t.Fatal("report did not escape dataset text")
	}
	if strings.Contains(html, "https://") || strings.Contains(html, "<script") {
		t.Fatal("report is not standalone")
	}
}

func TestCompareReportRendersEveryCompareStep(t *testing.T) {
	d := Data{Workflow: "workflow", Run: &domain.Run{Status: domain.RunStatusSucceeded}, Compare: []*CompareData{
		{StepID: "a", Summary: domain.CompareSummary{Missing: 1}},
		{StepID: "b", Summary: domain.CompareSummary{Unexpected: 2}},
	}}
	var out bytes.Buffer
	if err := Write(&out, d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Comparison: <code>a</code>") || !strings.Contains(out.String(), "Comparison: <code>b</code>") {
		t.Fatalf("report omitted compare step: %s", out.String())
	}
}

func TestReadinessHeaderSaysHowFarTheRunGot(t *testing.T) {
	gate := &domain.RunCheckFailure{StepID: "compare"}
	compared := map[string]domain.CompareSummary{"compare": {GateFailed: true}}
	for want, run := range map[string]*domain.Run{
		"comparison finished, output held back by checks": {Status: domain.RunStatusFailed, CheckFailure: gate, CompareSummaries: compared},
		"run could not finish":                            {Status: domain.RunStatusFailed},
		"run finished":                                    {Status: domain.RunStatusSucceeded},
		"run cancelled":                                   {Status: domain.RunStatusCancelled},
		"run in progress":                                 {Status: domain.RunStatusRunning},
	} {
		var out bytes.Buffer
		if err := WriteReadiness(&out, run, ""); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "· "+want+"</p>") || strings.Contains(out.String(), "execution:") {
			t.Fatalf("status %s: want %q in %s", run.Status, want, out.String())
		}
	}
}
