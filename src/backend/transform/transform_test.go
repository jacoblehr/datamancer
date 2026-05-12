package transform

import (
	"testing"

	"refinery/src/backend/domain"
)

func TestApplyRefreshesColumnMetadata(t *testing.T) {
	ds := dataset([]domain.Column{
		{Name: "amount", Type: domain.ColumnTypeString},
	}, []domain.Row{
		{"amount": "1,200.50"},
		{"amount": "45"},
		{"amount": ""},
	})

	out, err := Apply(ds, domain.TransformSpec{
		Column: "amount",
		Op:     domain.OpParseNumber,
	})
	if err != nil {
		t.Fatalf("Apply() error = %v", err)
	}

	col := out.Columns[0]
	if col.Type != domain.ColumnTypeFloat {
		t.Fatalf("amount type = %q, want %q", col.Type, domain.ColumnTypeFloat)
	}
	if col.NullCount != 1 {
		t.Fatalf("amount null count = %d, want 1", col.NullCount)
	}
	if got := out.Rows[0]["amount"]; got != 1200.50 {
		t.Fatalf("first amount = %#v, want 1200.50", got)
	}
}

func TestPreviewCountsDerivedColumnAsChanged(t *testing.T) {
	ds := dataset([]domain.Column{
		{Name: "first", Type: domain.ColumnTypeString},
		{Name: "last", Type: domain.ColumnTypeString},
	}, []domain.Row{
		{"first": "Ada", "last": "Lovelace"},
		{"first": "Grace", "last": "Hopper"},
	})

	diff, err := Preview(ds, domain.TransformSpec{
		Op:           domain.OpDerived,
		OutputColumn: "full_name",
		Params: map[string]interface{}{
			"expression": "first",
		},
	}, 100)
	if err != nil {
		t.Fatalf("Preview() error = %v", err)
	}

	if diff.Summary.ChangedRows != 2 {
		t.Fatalf("changed rows = %d, want 2", diff.Summary.ChangedRows)
	}
	if got := diff.After.Rows[0]["full_name"]; got != "Ada" {
		t.Fatalf("derived value = %#v, want Ada", got)
	}
}

func TestApplyRejectsMissingColumns(t *testing.T) {
	ds := dataset([]domain.Column{
		{Name: "name", Type: domain.ColumnTypeString},
	}, []domain.Row{{"name": "Ada"}})

	_, err := Apply(ds, domain.TransformSpec{
		Column: "email",
		Op:     domain.OpTrim,
	})
	if err == nil {
		t.Fatal("Apply() error = nil, want missing column error")
	}
}

func TestSplitNegativeIndexReturnsNull(t *testing.T) {
	got, err := applyOp(domain.OpSplit, "a,b", map[string]interface{}{"index": -1.0}, nil)
	if err != nil {
		t.Fatalf("applyOp() error = %v", err)
	}
	if got != nil {
		t.Fatalf("split result = %#v, want nil", got)
	}
}

func dataset(columns []domain.Column, rows []domain.Row) *domain.Dataset {
	return &domain.Dataset{
		ID:       "dataset-1",
		Name:     "test.csv",
		Columns:  columns,
		Rows:     rows,
		RowCount: int64(len(rows)),
	}
}

// ── Cleaning operations ───────────────────────────────────────────────────────

func TestApplyTrim(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "name", Type: domain.ColumnTypeString}},
		[]domain.Row{{"name": "  Ada  "}, {"name": "  Grace"}})
	out, err := Apply(ds, domain.TransformSpec{Column: "name", Op: domain.OpTrim})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["name"] != "Ada" {
		t.Fatalf("got %q, want Ada", out.Rows[0]["name"])
	}
	if out.Rows[1]["name"] != "Grace" {
		t.Fatalf("got %q, want Grace", out.Rows[1]["name"])
	}
}

func TestApplyLowerCase(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "email", Type: domain.ColumnTypeString}},
		[]domain.Row{{"email": "ALICE@EXAMPLE.COM"}})
	out, err := Apply(ds, domain.TransformSpec{Column: "email", Op: domain.OpLowerCase})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["email"] != "alice@example.com" {
		t.Fatalf("got %q, want alice@example.com", out.Rows[0]["email"])
	}
}

func TestApplyUpperCase(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "code", Type: domain.ColumnTypeString}},
		[]domain.Row{{"code": "abc"}})
	out, err := Apply(ds, domain.TransformSpec{Column: "code", Op: domain.OpUpperCase})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["code"] != "ABC" {
		t.Fatalf("got %q, want ABC", out.Rows[0]["code"])
	}
}

func TestApplyTitleCase(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "name", Type: domain.ColumnTypeString}},
		[]domain.Row{{"name": "ada lovelace"}})
	out, err := Apply(ds, domain.TransformSpec{Column: "name", Op: domain.OpTitleCase})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["name"] != "Ada Lovelace" {
		t.Fatalf("got %q, want Ada Lovelace", out.Rows[0]["name"])
	}
}

func TestApplyReplace(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "text", Type: domain.ColumnTypeString}},
		[]domain.Row{{"text": "foo bar foo"}})
	out, err := Apply(ds, domain.TransformSpec{
		Column: "text",
		Op:     domain.OpReplace,
		Params: map[string]interface{}{"from": "foo", "to": "baz"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["text"] != "baz bar baz" {
		t.Fatalf("got %q, want 'baz bar baz'", out.Rows[0]["text"])
	}
}

func TestApplyFillNull(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "status", Type: domain.ColumnTypeString}},
		[]domain.Row{{"status": ""}, {"status": "active"}})
	out, err := Apply(ds, domain.TransformSpec{
		Column: "status",
		Op:     domain.OpFill,
		Params: map[string]interface{}{"value": "unknown"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["status"] != "unknown" {
		t.Fatalf("got %q, want unknown", out.Rows[0]["status"])
	}
	if out.Rows[1]["status"] != "active" {
		t.Fatalf("got %q, want active (non-null not overwritten)", out.Rows[1]["status"])
	}
}

// ── Extraction operations ─────────────────────────────────────────────────────

func TestApplyExtractDomain(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "email", Type: domain.ColumnTypeString}},
		[]domain.Row{{"email": "alice@example.com"}, {"email": "no-at"}})
	out, err := Apply(ds, domain.TransformSpec{Column: "email", Op: domain.OpExtractDomain})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["email"] != "example.com" {
		t.Fatalf("got %q, want example.com", out.Rows[0]["email"])
	}
	if out.Rows[1]["email"] != nil {
		t.Fatalf("got %q, want nil for no @", out.Rows[1]["email"])
	}
}

func TestApplyExtractRegex(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "text", Type: domain.ColumnTypeString}},
		[]domain.Row{{"text": "order #12345"}, {"text": "no digits here... wait, 99"}})
	out, err := Apply(ds, domain.TransformSpec{
		Column: "text",
		Op:     domain.OpExtractRegex,
		Params: map[string]interface{}{"pattern": `\d+`},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["text"] != "12345" {
		t.Fatalf("got %q, want 12345", out.Rows[0]["text"])
	}
}

func TestApplySplit_ValidIndex(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "full_name", Type: domain.ColumnTypeString}},
		[]domain.Row{{"full_name": "Ada Lovelace"}})
	out, err := Apply(ds, domain.TransformSpec{
		Column: "full_name",
		Op:     domain.OpSplit,
		Params: map[string]interface{}{"sep": " ", "index": 0.0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["full_name"] != "Ada" {
		t.Fatalf("got %q, want Ada", out.Rows[0]["full_name"])
	}
}

// ── Parsing operations ────────────────────────────────────────────────────────

func TestApplyParseNumber_Comma(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "amount", Type: domain.ColumnTypeString}},
		[]domain.Row{{"amount": "1,234.56"}})
	out, err := Apply(ds, domain.TransformSpec{Column: "amount", Op: domain.OpParseNumber})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["amount"] != 1234.56 {
		t.Fatalf("got %v, want 1234.56", out.Rows[0]["amount"])
	}
}

func TestApplyParseCurrency(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "price", Type: domain.ColumnTypeString}},
		[]domain.Row{{"price": "$1,200.00"}})
	out, err := Apply(ds, domain.TransformSpec{Column: "price", Op: domain.OpParseCurrency})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["price"] != 1200.0 {
		t.Fatalf("got %v, want 1200.0", out.Rows[0]["price"])
	}
}

func TestApplyParseBoolean(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "active", Type: domain.ColumnTypeString}},
		[]domain.Row{{"active": "yes"}, {"active": "no"}, {"active": "1"}, {"active": "off"}, {"active": "???"}})
	out, err := Apply(ds, domain.TransformSpec{Column: "active", Op: domain.OpParseBoolean})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["active"] != true {
		t.Fatalf("yes → %v, want true", out.Rows[0]["active"])
	}
	if out.Rows[1]["active"] != false {
		t.Fatalf("no → %v, want false", out.Rows[1]["active"])
	}
	if out.Rows[2]["active"] != true {
		t.Fatalf("1 → %v, want true", out.Rows[2]["active"])
	}
	if out.Rows[3]["active"] != false {
		t.Fatalf("off → %v, want false", out.Rows[3]["active"])
	}
	if out.Rows[4]["active"] != nil {
		t.Fatalf("??? → %v, want nil", out.Rows[4]["active"])
	}
}

func TestApplyParseDate(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "dob", Type: domain.ColumnTypeString}},
		[]domain.Row{{"dob": "01/15/2024"}, {"dob": "not-a-date"}})
	out, err := Apply(ds, domain.TransformSpec{Column: "dob", Op: domain.OpParseDate})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["dob"] != "2024-01-15" {
		t.Fatalf("got %q, want 2024-01-15", out.Rows[0]["dob"])
	}
	if out.Rows[1]["dob"] != nil {
		t.Fatalf("unparseable date → %v, want nil", out.Rows[1]["dob"])
	}
}

func TestApplyParseJSON(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "data", Type: domain.ColumnTypeString}},
		[]domain.Row{
			{"data": `{"name":"Ada","age":36}`},
			{"data": "invalid json"},
		})
	out, err := Apply(ds, domain.TransformSpec{
		Column: "data",
		Op:     domain.OpParseJSON,
		Params: map[string]interface{}{"key": "name"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["data"] != "Ada" {
		t.Fatalf("got %v, want Ada", out.Rows[0]["data"])
	}
	if out.Rows[1]["data"] != nil {
		t.Fatalf("invalid json → %v, want nil", out.Rows[1]["data"])
	}
}

// ── Validation operations ─────────────────────────────────────────────────────

func TestApplyValidateEmail(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "email", Type: domain.ColumnTypeString}},
		[]domain.Row{{"email": "alice@example.com"}, {"email": "bad-email"}})
	out, err := Apply(ds, domain.TransformSpec{Column: "email", Op: domain.OpValidateEmail})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["email"] != "alice@example.com" {
		t.Fatalf("valid email got nullified: %v", out.Rows[0]["email"])
	}
	if out.Rows[1]["email"] != nil {
		t.Fatalf("invalid email should be nil, got %v", out.Rows[1]["email"])
	}
}

func TestApplyValidateURL(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "url", Type: domain.ColumnTypeString}},
		[]domain.Row{{"url": "https://example.com"}, {"url": "not-a-url"}})
	out, err := Apply(ds, domain.TransformSpec{Column: "url", Op: domain.OpValidateURL})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["url"] != "https://example.com" {
		t.Fatalf("valid url got nullified: %v", out.Rows[0]["url"])
	}
	if out.Rows[1]["url"] != nil {
		t.Fatalf("invalid url should be nil, got %v", out.Rows[1]["url"])
	}
}

func TestApplyValidateRegex(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "code", Type: domain.ColumnTypeString}},
		[]domain.Row{{"code": "US-123"}, {"code": "X"}})
	out, err := Apply(ds, domain.TransformSpec{
		Column: "code",
		Op:     domain.OpValidateRegex,
		Params: map[string]interface{}{"pattern": `^[A-Z]{2}-\d+$`},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["code"] != "US-123" {
		t.Fatalf("matching value should be kept, got %v", out.Rows[0]["code"])
	}
	if out.Rows[1]["code"] != nil {
		t.Fatalf("non-matching should be nil, got %v", out.Rows[1]["code"])
	}
}

// ── Mapping operations ────────────────────────────────────────────────────────

func TestApplyMapEnum(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "status", Type: domain.ColumnTypeString}},
		[]domain.Row{{"status": "A"}, {"status": "B"}, {"status": "C"}})
	out, err := Apply(ds, domain.TransformSpec{
		Column: "status",
		Op:     domain.OpMapEnum,
		Params: map[string]interface{}{"mapping": map[string]interface{}{"A": "Active", "B": "Blocked"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["status"] != "Active" {
		t.Fatalf("got %q, want Active", out.Rows[0]["status"])
	}
	if out.Rows[1]["status"] != "Blocked" {
		t.Fatalf("got %q, want Blocked", out.Rows[1]["status"])
	}
	if out.Rows[2]["status"] != "C" {
		t.Fatalf("unmapped value should be unchanged, got %q", out.Rows[2]["status"])
	}
}

// ── Row-level operations ──────────────────────────────────────────────────────

func TestApplyFilterRows_Keep(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "status", Type: domain.ColumnTypeString}},
		[]domain.Row{{"status": "active"}, {"status": "inactive"}, {"status": "active"}})
	out, err := Apply(ds, domain.TransformSpec{
		Op:     domain.OpFilterRows,
		Params: map[string]interface{}{"expression": `status == "active"`, "mode": "keep"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.RowCount != 2 {
		t.Fatalf("row count = %d, want 2", out.RowCount)
	}
}

func TestApplyFilterRows_Remove(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "status", Type: domain.ColumnTypeString}},
		[]domain.Row{{"status": "active"}, {"status": "inactive"}, {"status": "active"}})
	out, err := Apply(ds, domain.TransformSpec{
		Op:     domain.OpFilterRows,
		Params: map[string]interface{}{"expression": `status == "active"`, "mode": "remove"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.RowCount != 1 {
		t.Fatalf("row count = %d, want 1", out.RowCount)
	}
}

func TestApplyFilterRows_EmptyExpression(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "x", Type: domain.ColumnTypeString}},
		[]domain.Row{{"x": "a"}, {"x": "b"}})
	out, err := Apply(ds, domain.TransformSpec{
		Op:     domain.OpFilterRows,
		Params: map[string]interface{}{"expression": ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Empty expression → identity; all rows kept
	if out.RowCount != 2 {
		t.Fatalf("row count = %d, want 2 for empty expression", out.RowCount)
	}
}

func TestApplyDedupRows_AllColumns(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "name", Type: domain.ColumnTypeString}},
		[]domain.Row{{"name": "Ada"}, {"name": "Ada"}, {"name": "Grace"}})
	out, err := Apply(ds, domain.TransformSpec{Op: domain.OpDedupRows})
	if err != nil {
		t.Fatal(err)
	}
	if out.RowCount != 2 {
		t.Fatalf("row count = %d, want 2", out.RowCount)
	}
}

func TestApplyDedupRows_KeepLast(t *testing.T) {
	ds := dataset([]domain.Column{
		{Name: "id", Type: domain.ColumnTypeString},
		{Name: "v", Type: domain.ColumnTypeString},
	}, []domain.Row{
		{"id": "1", "v": "first"},
		{"id": "1", "v": "last"},
	})
	out, err := Apply(ds, domain.TransformSpec{
		Op:     domain.OpDedupRows,
		Params: map[string]interface{}{"columns": []interface{}{"id"}, "keep": "last"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.RowCount != 1 {
		t.Fatalf("row count = %d, want 1", out.RowCount)
	}
	if out.Rows[0]["v"] != "last" {
		t.Fatalf("v = %q, want last", out.Rows[0]["v"])
	}
}

func TestApplySortRows_Asc(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "score", Type: domain.ColumnTypeString}},
		[]domain.Row{{"score": "30"}, {"score": "10"}, {"score": "20"}})
	out, err := Apply(ds, domain.TransformSpec{
		Op:     domain.OpSortRows,
		Params: map[string]interface{}{"column": "score", "direction": "asc"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["score"] != "10" {
		t.Fatalf("first row = %q, want 10 (asc)", out.Rows[0]["score"])
	}
}

func TestApplySortRows_Desc(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "score", Type: domain.ColumnTypeString}},
		[]domain.Row{{"score": "30"}, {"score": "10"}, {"score": "20"}})
	out, err := Apply(ds, domain.TransformSpec{
		Op:     domain.OpSortRows,
		Params: map[string]interface{}{"column": "score", "direction": "desc"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["score"] != "30" {
		t.Fatalf("first row = %q, want 30 (desc)", out.Rows[0]["score"])
	}
}

func TestApplySliceRows(t *testing.T) {
	rows := []domain.Row{{"n": "1"}, {"n": "2"}, {"n": "3"}, {"n": "4"}, {"n": "5"}}
	ds := dataset([]domain.Column{{Name: "n", Type: domain.ColumnTypeString}}, rows)
	out, err := Apply(ds, domain.TransformSpec{
		Op:     domain.OpSliceRows,
		Params: map[string]interface{}{"start": 1.0, "count": 3.0},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.RowCount != 3 {
		t.Fatalf("row count = %d, want 3", out.RowCount)
	}
	if out.Rows[0]["n"] != "2" {
		t.Fatalf("first row n = %q, want 2", out.Rows[0]["n"])
	}
}

// ── Multi-column transform ────────────────────────────────────────────────────

func TestApplyMultiColumnTrim(t *testing.T) {
	ds := dataset([]domain.Column{
		{Name: "first", Type: domain.ColumnTypeString},
		{Name: "last", Type: domain.ColumnTypeString},
	}, []domain.Row{{"first": "  Ada  ", "last": "  Lovelace  "}})
	out, err := Apply(ds, domain.TransformSpec{
		Columns: []string{"first", "last"},
		Op:      domain.OpTrim,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["first"] != "Ada" {
		t.Fatalf("first = %q, want Ada", out.Rows[0]["first"])
	}
	if out.Rows[0]["last"] != "Lovelace" {
		t.Fatalf("last = %q, want Lovelace", out.Rows[0]["last"])
	}
}

// ── Output column ─────────────────────────────────────────────────────────────

func TestApplyOutputColumn(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "email", Type: domain.ColumnTypeString}},
		[]domain.Row{{"email": "ALICE@EXAMPLE.COM"}})
	out, err := Apply(ds, domain.TransformSpec{
		Column:       "email",
		Op:           domain.OpLowerCase,
		OutputColumn: "email_lower",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Rows[0]["email_lower"] != "alice@example.com" {
		t.Fatalf("email_lower = %q, want alice@example.com", out.Rows[0]["email_lower"])
	}
	// Original column should be preserved
	if out.Rows[0]["email"] != "ALICE@EXAMPLE.COM" {
		t.Fatalf("email = %q should be unchanged", out.Rows[0]["email"])
	}
}

// ── Validation errors ─────────────────────────────────────────────────────────

func TestApplyMissingOp(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "name", Type: domain.ColumnTypeString}},
		[]domain.Row{{"name": "Ada"}})
	_, err := Apply(ds, domain.TransformSpec{Column: "name"})
	if err == nil {
		t.Fatal("expected error for missing op")
	}
}

func TestApplyDerivedMissingExpression(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "name", Type: domain.ColumnTypeString}},
		[]domain.Row{{"name": "Ada"}})
	_, err := Apply(ds, domain.TransformSpec{
		Op:           domain.OpDerived,
		OutputColumn: "full",
		Params:       map[string]interface{}{"expression": ""},
	})
	if err == nil {
		t.Fatal("expected error for empty derived expression")
	}
}

func TestApplyDerivedMissingOutputColumn(t *testing.T) {
	ds := dataset([]domain.Column{{Name: "name", Type: domain.ColumnTypeString}},
		[]domain.Row{{"name": "Ada"}})
	_, err := Apply(ds, domain.TransformSpec{
		Op:     domain.OpDerived,
		Params: map[string]interface{}{"expression": "name"},
	})
	if err == nil {
		t.Fatal("expected error for missing outputColumn in derived transform")
	}
}
