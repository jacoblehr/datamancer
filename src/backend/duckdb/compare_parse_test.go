package duckdb

import (
	"strconv"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

// What the guided setup saves (ui/src/lib/compareParse.ts).
var (
	parseNumberV = strictDecimalSQL(`NULLIF(TRIM("v"), '')`)
	parseDateV   = `CAST(strptime(NULLIF(TRIM("v"), ''), '%d/%m/%Y') AS DATE)`
)

// compareOneValue compares one field of one keyed row. Each side is a SQL
// literal with its column type; a text side is read with expression.
func compareOneValue(t *testing.T, s *Store, name, legacy, replacement, expression string, extra map[string]any) (domain.CompareSummary, error) {
	t.Helper()
	side := func(suffix, literal string) (*domain.Dataset, bool) {
		ds := compareSnapshotOf(t, s, name+suffix, "SELECT 1 AS id, "+literal+" AS v")
		var dbType string
		if err := s.DB().QueryRow("SELECT typeof(v) FROM " + SnapshotSource(ds.SnapshotPath)).Scan(&dbType); err != nil {
			t.Fatal(err)
		}
		ds.ID, ds.Columns = name, []domain.Column{{Name: "id", Type: domain.ColumnTypeInteger}, {Name: "v", Type: mapDuckDBType(dbType), DBType: dbType}}
		return ds, ds.Columns[1].Type == domain.ColumnTypeString
	}
	expected, expectedText := side("e", legacy)
	actual, actualText := side("a", replacement)
	field := map[string]any{"expected": "v", "actual": "v"}
	if expectedText {
		field["expected_expression"] = expression
	}
	if actualText {
		field["actual_expression"] = expression
	}
	for key, value := range extra {
		field[key] = value
	}
	return s.compareSummaryOf(t, expected, actual, domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
		"keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "fields": []any{field},
	}})
}

func TestCompareParsedNumbersAreExact(t *testing.T) {
	s := openTestStore(t)
	cases := []struct {
		legacy, replacement string
		different           bool
	}{
		{"9007199254740993::BIGINT", "'9007199254740992'", true},
		{"'9007199254740992'", "9007199254740993::BIGINT", true},
		{"9007199254740993::BIGINT", "'9007199254740993'", false},
		{"9007199254740992::DOUBLE", "'9007199254740993'", true},
		{"0.1::DOUBLE", "'0.100000000000000001'", true},
		{"0.1::DOUBLE", "'0.10'", false},
		{"1000::BIGINT", "'1_000'", false},
		{"1000::BIGINT", "'1e3'", false},
		{"10.50::DECIMAL(10,2)", "' 10.5 '", false},
	}
	for i, c := range cases {
		summary, err := compareOneValue(t, s, "exact"+strconv.Itoa(i), c.legacy, c.replacement, parseNumberV, nil)
		if err != nil {
			t.Fatalf("%s against %s: %v", c.legacy, c.replacement, err)
		}
		if (summary.Discrepant == 1) != c.different {
			t.Fatalf("%s against %s: discrepant %d, want different %v", c.legacy, c.replacement, summary.Discrepant, c.different)
		}
	}
}

func TestCompareParsedNumbersKeepTolerances(t *testing.T) {
	s := openTestStore(t)
	for i, extra := range []map[string]any{{"absolute": 0.5}, {"relative": 0.1}} {
		for j, sides := range [][2]string{{"'10'", "10.4::DOUBLE"}, {"10::BIGINT", "'10.4'"}} {
			summary, err := compareOneValue(t, s, "tolerance"+strconv.Itoa(i*2+j), sides[0], sides[1], parseNumberV, extra)
			if err != nil || summary.Tolerated != 1 {
				t.Fatalf("%v %v: tolerated %d, err %v", sides, extra, summary.Tolerated, err)
			}
		}
	}
	_, err := compareOneValue(t, s, "tolerance_text", "'a'", "'b'", `upper("v")`, map[string]any{"absolute": 1.0})
	if err == nil || !strings.Contains(err.Error(), "do not both read as numbers") {
		t.Fatalf("a tolerance on text must be rejected, got %v", err)
	}
}

// An unreadable value must fail the run, never turn into an empty or rounded
// value that compares as equal.
func TestCompareStrictParseExpressionsFailOnUnreadableValues(t *testing.T) {
	s := openTestStore(t)
	numbers := []string{"bad", "1,50", "nan", "0.1234567890123456785", "1e-30", "1.5e-18", "1e-30\t", "100000000000000000000"}
	for i, bad := range numbers {
		if _, err := compareOneValue(t, s, "bad"+strconv.Itoa(i), quoteLiteral(bad), quoteLiteral(bad), parseNumberV, nil); err == nil {
			t.Fatalf("%q compared as a number", bad)
		}
	}
	if _, err := compareOneValue(t, s, "baddate", "'bad'", "'bad'", parseDateV, nil); err == nil {
		t.Fatal("unreadable dates compared")
	}
}

// A floating point result often has more than 18 decimal places; it is rounded,
// not refused.
func TestCompareFloatingExpressionResultsAreRounded(t *testing.T) {
	s := openTestStore(t)
	cases := []struct {
		name, legacy, replacement string
		fields                    map[string]any
		tolerated                 int64
	}{
		{"third", "0.0033::DOUBLE AS v", "1 AS v, 300 AS w", map[string]any{"actual_expression": "v / w", "absolute": 0.0001}, 1},
		{"both", "1 AS v, 300 AS w", "1 AS v, 300 AS w", map[string]any{"expected_expression": "v / w", "actual_expression": "v / w"}, 0},
		{"percent", "0.0035::DOUBLE AS v", "0.35::DOUBLE AS v", map[string]any{"actual_expression": "v / 100"}, 0},
		{"column", "1.0::DOUBLE / 300 AS v", "'0.003333333333333334' AS v", map[string]any{"actual_expression": parseNumberV}, 0},
	}
	for _, c := range cases {
		side := func(suffix, columns string) *domain.Dataset {
			ds := compareSnapshotOf(t, s, c.name+suffix, "SELECT 1 AS id, "+columns)
			rows, err := s.DB().Query("SELECT column_name, column_type FROM (DESCRIBE SELECT * EXCLUDE (" + quoteIdent(SourceOrdinalColumn) + ") FROM " + SnapshotSource(ds.SnapshotPath) + ")")
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			ds.ID, ds.Columns = c.name+suffix, nil
			for rows.Next() {
				var name, dbType string
				if err := rows.Scan(&name, &dbType); err != nil {
					t.Fatal(err)
				}
				ds.Columns = append(ds.Columns, domain.Column{Name: name, Type: mapDuckDBType(dbType), DBType: dbType})
			}
			return ds
		}
		field := map[string]any{"expected": "v", "actual": "v"}
		for key, value := range c.fields {
			field[key] = value
		}
		summary, err := s.compareSummaryOf(t, side("e", c.legacy), side("a", c.replacement), domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
			"keys": []any{map[string]any{"expected": "id", "actual": "id"}}, "fields": []any{field},
		}})
		if err != nil || summary.Discrepant != c.tolerated || summary.Tolerated != c.tolerated {
			t.Fatalf("%s: discrepant %d, tolerated %d, err %v", c.name, summary.Discrepant, summary.Tolerated, err)
		}
	}
}
