package generate

import (
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func scan() *domain.InspectResult {
	return &domain.InspectResult{
		File: "/data/Customer Export.csv", Rows: 100, DuplicateRows: 3,
		Columns: []domain.InspectColumn{
			{Name: "name", Type: domain.ColumnTypeString}, {Name: "email", Type: domain.ColumnTypeString},
			{Name: "signup date", Type: domain.ColumnTypeString}, {Name: "status", Type: domain.ColumnTypeString},
			{Name: "notes", Type: domain.ColumnTypeUnknown},
		},
		Issues: []domain.InspectIssue{
			{Type: domain.IssueTypeHighNullRate, Column: "notes", Message: "80% of values in \"notes\" are null"},
			{Type: domain.IssueTypeInvalidEmail, Column: "email", Message: "4 invalid emails"},
			{Type: domain.IssueTypeMixedDateFormats, Column: "signup date", Message: "mixed date formats"},
			{Type: domain.IssueTypeLeadingTrailing, Column: "name", Message: "5 rows have whitespace"},
			{Type: domain.IssueTypeInconsistentEnum, Column: "status", Message: "status capitalisation"},
			{Type: domain.IssueTypeDuplicateRows, Message: "3 exact duplicate rows"},
		},
	}
}

func TestDraftOrdersStepsAndValidates(t *testing.T) {
	draft, err := FromInspect(scan())
	if err != nil {
		t.Fatal(err)
	}
	if !draft.Validation.Valid {
		t.Fatalf("draft is invalid: %v\n%s", draft.Validation.Errors, draft.Recipe)
	}
	var ops []string
	for _, s := range draft.Steps {
		ops = append(ops, s.Op)
	}
	if got, want := strings.Join(ops, ","), "trim,lowercase,validate_email,parse_date,dedup_rows"; got != want {
		t.Errorf("step order = %s, want %s", got, want)
	}
	if !strings.Contains(draft.Recipe, "name: Clean Customer Export") {
		t.Errorf("recipe name: %s", draft.Recipe)
	}
}

func TestRiskyStepsAreDisabledAndUnsureProblemsAreReviewed(t *testing.T) {
	draft, err := FromInspect(scan())
	if err != nil {
		t.Fatal(err)
	}
	if len(draft.Disabled) != 1 || draft.Disabled[0].Op != "parse_date" {
		t.Errorf("disabled = %+v", draft.Disabled)
	}
	if !strings.Contains(draft.Recipe, "enabled: false") {
		t.Errorf("parse_date should be written disabled:\n%s", draft.Recipe)
	}
	if len(draft.Review) != 1 || draft.Review[0].Column != "notes" {
		t.Errorf("review = %+v", draft.Review)
	}
	for _, step := range draft.Steps {
		if step.Column == "notes" {
			t.Errorf("a step was generated for the mostly-empty column: %+v", step)
		}
	}
}

func TestCleanFileYieldsNoStepsAndAReviewNote(t *testing.T) {
	draft, err := FromInspect(&domain.InspectResult{File: "a.csv", Columns: []domain.InspectColumn{{Name: "id", Type: domain.ColumnTypeInteger}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(draft.Steps) != 0 || len(draft.Review) != 1 || !draft.Validation.Valid {
		t.Errorf("clean file: %+v", draft)
	}
}

func TestStepIDsAreUnique(t *testing.T) {
	result := scan()
	result.Issues = append(result.Issues, domain.InspectIssue{Type: domain.IssueTypeLeadingTrailing, Column: "Name!", Message: "again"})
	draft, err := FromInspect(result)
	if err != nil || !draft.Validation.Valid {
		t.Fatalf("err %v, %+v", err, draft.Validation)
	}
}

func TestStepsCarryEditorConfigAndShortNames(t *testing.T) {
	draft, err := FromInspect(scan())
	if err != nil {
		t.Fatal(err)
	}
	first := draft.Steps[0]
	if first.Name != "Trim name" || first.Config["op"] != "trim" || first.Config["column"] != "name" {
		t.Errorf("first step: %+v", first)
	}
	if strings.Contains(draft.Recipe, "leading/trailing") {
		t.Errorf("step names should be short, not scan messages:\n%s", draft.Recipe)
	}
	last := draft.Steps[len(draft.Steps)-1]
	if last.Op != "dedup_rows" || last.Config["column"] != nil {
		t.Errorf("dedup step: %+v", last)
	}
}
