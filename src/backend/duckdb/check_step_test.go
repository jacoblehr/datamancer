package duckdb

import (
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func TestCheckStepAcceptsStepsTheEngineRuns(t *testing.T) {
	steps := []domain.TransformSpec{
		{Op: domain.OpTrim, Column: "a"},
		{Op: domain.OpReplace, Columns: []string{"a", "b"}, Params: map[string]any{"from": "-", "to": " ", "mode": "exact"}},
		{Op: domain.OpParseDate, Column: "d", Params: map[string]any{"format": "%d/%m/%Y", "outputType": "timestamp"}},
		{Op: domain.OpParseCurrency, Column: "p", Params: map[string]any{"scale": 4}},
		{Op: domain.OpExtractRegex, Column: "r", Params: map[string]any{"pattern": `ORD-(\d+)`}},
		{Op: domain.OpCast, Column: "q", Params: map[string]any{"type": "integer"}},
		{Op: domain.OpDerived, OutputColumn: "t", Params: map[string]any{"expression": "price * quantity"}},
		{Op: domain.OpFilterRows, Params: map[string]any{"expression": "qty > 3", "mode": "remove"}},
		{Op: domain.OpSelectColumns, Params: map[string]any{"columns": []any{"a", "b"}, "mode": "drop"}},
		{Op: domain.OpRenameColumns, Params: map[string]any{"mapping": map[string]any{"a": "b"}}},
		{Op: domain.OpAggregate, Params: map[string]any{"groupBy": []any{"g"}, "aggregations": []any{map[string]any{"fn": "count"}, map[string]any{"fn": "sum", "column": "v"}}}},
		{Op: domain.OpAssert, Params: map[string]any{"check": "row_count", "min": 1}},
		{Op: domain.OpAssert, Params: map[string]any{"check": "not_null", "column": "id", "minPercent": "95%"}},
		{Op: domain.OpJoin, Params: map[string]any{"dataset": "d", "on": []any{"k"}, "how": "left", "matches": "many"}},
		{Op: domain.OpSQL, Params: map[string]any{"query": "SELECT * FROM input;"}},
		// Steps the UI saves before they are configured run as no-ops.
		{Op: domain.OpSortRows},
		{Op: domain.OpSliceRows},
		{Op: domain.OpDedupRows},
		{Op: domain.OpUnion, Params: map[string]any{"dataset": "d"}},
		{Op: domain.OpFilterRows},
		{Op: domain.OpReplace, Column: "a"},
		{Op: domain.OpExtractRegex, Column: "a"},
	}
	for _, spec := range steps {
		if err := CheckStep(spec); err != nil {
			t.Errorf("%s %v: %v", spec.Op, spec.Params, err)
		}
	}
}

func TestCheckStepRejectsWhatTheEngineRefuses(t *testing.T) {
	cases := []struct {
		spec domain.TransformSpec
		want string
	}{
		{domain.TransformSpec{Op: "trimm", Column: "a"}, "unsupported operation"},
		{domain.TransformSpec{Op: domain.OpTrim}, "column is required"},
		{domain.TransformSpec{Op: domain.OpReplace, Column: "a", Params: map[string]any{"from": "x", "mode": "regex"}}, "mode must be substring or exact"},
		{domain.TransformSpec{Op: domain.OpParseDate, Column: "d", Params: map[string]any{"format": "02/01/2006"}}, "no % codes"},
		{domain.TransformSpec{Op: domain.OpParseDate, Column: "d", Params: map[string]any{"outputType": "time"}}, "outputType"},
		{domain.TransformSpec{Op: domain.OpParseNumber, Column: "n", Params: map[string]any{"scale": 19}}, "scale must be a whole number"},
		{domain.TransformSpec{Op: domain.OpValidateRegex, Column: "r", Params: map[string]any{"pattern": "("}}, "invalid regex"},
		{domain.TransformSpec{Op: domain.OpCast, Column: "q", Params: map[string]any{"type": "money"}}, "type must be one of"},
		{domain.TransformSpec{Op: domain.OpDerived, Params: map[string]any{"expression": "a + 1"}}, "outputColumn is required"},
		{domain.TransformSpec{Op: domain.OpDerived, OutputColumn: "o", Params: map[string]any{"expression": "random()"}}, `"random" is not allowed`},
		{domain.TransformSpec{Op: domain.OpFilterRows, Params: map[string]any{"expression": "a > 1", "mode": "drop"}}, "mode must be keep or remove"},
		{domain.TransformSpec{Op: domain.OpSelectColumns, Params: map[string]any{"columns": []any{"a", "a"}}}, "listed twice"},
		{domain.TransformSpec{Op: domain.OpRenameColumns, Params: map[string]any{"mapping": map[string]any{"a": " "}}}, "new name for \"a\" is empty"},
		{domain.TransformSpec{Op: domain.OpAggregate, Params: map[string]any{"aggregations": []any{map[string]any{"fn": "median", "column": "v"}}}}, "function must be one of"},
		{domain.TransformSpec{Op: domain.OpAggregate, Params: map[string]any{"aggregations": []any{map[string]any{"fn": "count_distinct"}}}}, "count_distinct needs a column"},
		{domain.TransformSpec{Op: domain.OpAggregate, Params: map[string]any{"groupBy": []any{"Total"}, "aggregations": []any{map[string]any{"fn": "sum", "column": "v", "as": "total"}}}}, "appears twice"},
		{domain.TransformSpec{Op: domain.OpAssert, Params: map[string]any{"check": "unique"}}, "choose the key columns"},
		{domain.TransformSpec{Op: domain.OpAssert, Params: map[string]any{"check": "row_count", "min": -1.5}}, "whole number"},
		{domain.TransformSpec{Op: domain.OpAssert, Params: map[string]any{"check": "row_count"}}, "set min, max or both"},
		{domain.TransformSpec{Op: domain.OpAssert, Params: map[string]any{"check": "not_null", "column": "c", "minPercent": 120}}, "between 0 and 100"},
		{domain.TransformSpec{Op: domain.OpJoin, Params: map[string]any{"dataset": "d"}}, "needs at least one key column"},
		{domain.TransformSpec{Op: domain.OpJoin, Params: map[string]any{"dataset": "d", "on": "k", "how": "outer"}}, "how must be"},
		{domain.TransformSpec{Op: domain.OpSQL, Params: map[string]any{"query": "DELETE FROM input"}}, "must be a SELECT"},
		{domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{"input": "r"}}, "params.keys"},
		{domain.TransformSpec{Op: domain.OpReplaceFromInput, Column: "label", Params: map[string]any{"input": "r"}}, "replace_from_input"},
	}
	for _, c := range cases {
		err := CheckStep(c.spec)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %v: error = %v, want %q", c.spec.Op, c.spec.Params, err, c.want)
		}
	}
}
