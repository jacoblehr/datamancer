package duckdb

import (
	"fmt"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func runShape(t *testing.T, s *Store, input *domain.Dataset, spec domain.TransformSpec) (*domain.Dataset, error) {
	t.Helper()
	ctx := t.Context()
	query, cleanup, err := s.TransformRelation(ctx, input, spec, nil)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	view := "shape_" + strings.ReplaceAll(t.Name(), "/", "_") + fmt.Sprint(len(spec.Params))
	if err := s.CreateViewAs(ctx, view, query); err != nil {
		return nil, err
	}
	defer s.DropView(ctx, view) //nolint:errcheck
	ds, err := s.LoadRows(ctx, view, 0)
	if err != nil {
		return nil, err
	}
	ds.Columns, err = s.DescribeTable(ctx, view)
	return ds, err
}

func columnNames(ds *domain.Dataset) string {
	var names []string
	for _, c := range ds.Columns {
		names = append(names, c.Name)
	}
	return strings.Join(names, ",")
}

func TestShapeOperations(t *testing.T) {
	s := openTestStore(t)
	orders := snapshotOf(t, s, "shape_orders", `SELECT * FROM (VALUES
		('North', 'Hardware', ' 10 ', 'yes', '2025-01-02'),
		('South', 'Hardware', '2.5', 'no', 'bad'),
		('North', 'Services', '3.0', 'maybe', '2025-01-03'),
		('North', 'Hardware', NULL, 'yes', NULL)) v(region, category, qty, paid, day)`)

	t.Run("select keeps listed columns in order", func(t *testing.T) {
		got, err := runShape(t, s, orders, domain.TransformSpec{Op: domain.OpSelectColumns, Params: map[string]any{"columns": []any{"qty", "region"}}})
		if err != nil || columnNames(got) != "qty,region" || len(got.Rows) != 4 {
			t.Fatalf("%v %v", got, err)
		}
	})
	t.Run("select drop", func(t *testing.T) {
		got, err := runShape(t, s, orders, domain.TransformSpec{Op: domain.OpSelectColumns, Params: map[string]any{"columns": []any{"paid", "day"}, "mode": "drop"}})
		if err != nil || columnNames(got) != "region,category,qty" {
			t.Fatalf("%v %v", got, err)
		}
	})
	t.Run("rename keeps order and rejects clashes", func(t *testing.T) {
		got, err := runShape(t, s, orders, domain.TransformSpec{Op: domain.OpRenameColumns, Params: map[string]any{"mapping": map[string]any{"qty": "quantity", "day": "order_date"}}})
		if err != nil || columnNames(got) != "region,category,quantity,paid,order_date" {
			t.Fatalf("%v %v", got, err)
		}
		if _, err := runShape(t, s, orders, domain.TransformSpec{Op: domain.OpRenameColumns, Params: map[string]any{"mapping": map[string]any{"qty": "Region"}}}); err == nil || !strings.Contains(err.Error(), "would be both") {
			t.Fatalf("clash accepted: %v", err)
		}
	})
	t.Run("cast trims and blanks what does not convert", func(t *testing.T) {
		got, err := runShape(t, s, orders, domain.TransformSpec{Op: domain.OpCast, Columns: []string{"qty"}, Params: map[string]any{"type": "integer"}})
		if err != nil {
			t.Fatal(err)
		}
		var qty []string
		for _, row := range got.Rows {
			qty = append(qty, fmt.Sprint(row["qty"]))
		}
		// " 10 " → 10, "2.5" is not an integer, "3.0" is.
		if strings.Join(qty, ",") != "10,<nil>,3,<nil>" || got.Columns[2].Type != domain.ColumnTypeInteger {
			t.Fatalf("qty: %v (%s)", qty, got.Columns[2].Type)
		}
		dates, err := runShape(t, s, orders, domain.TransformSpec{Op: domain.OpCast, Column: "day", OutputColumn: "day_parsed", Params: map[string]any{"type": "date"}})
		if err != nil || dates.Rows[1]["day_parsed"] != nil || dates.Rows[0]["day_parsed"] == nil {
			t.Fatalf("dates: %v %v", dates, err)
		}
		if _, err := runShape(t, s, orders, domain.TransformSpec{Op: domain.OpCast, Column: "qty", Params: map[string]any{"type": "money"}}); err == nil {
			t.Fatal("unknown type accepted")
		}
	})
	t.Run("pivot keeps absent categories in the schema", func(t *testing.T) {
		got, err := runShape(t, s, orders, domain.TransformSpec{Op: domain.OpAggregate, Params: map[string]any{
			"groupBy": []any{"region"}, "pivotBy": "category",
			"aggregations": []any{
				map[string]any{"fn": "count", "as": "hardware", "equals": "Hardware"},
				map[string]any{"fn": "count", "as": "services", "equals": "Services"},
			},
		}})
		if err != nil {
			t.Fatal(err)
		}
		if columnNames(got) != "region,hardware,services" || len(got.Rows) != 2 ||
			fmt.Sprint(got.Rows[0]["hardware"]) != "2" || fmt.Sprint(got.Rows[1]["services"]) != "0" {
			t.Fatalf("pivot: %s %v", columnNames(got), got.Rows)
		}
	})
	t.Run("aggregate groups deterministically", func(t *testing.T) {
		got, err := runShape(t, s, orders, domain.TransformSpec{Op: domain.OpAggregate, Params: map[string]any{
			"groupBy": []any{"region", "category"},
			"aggregations": []any{
				map[string]any{"fn": "count"},
				map[string]any{"fn": "count_distinct", "column": "paid", "as": "paid_kinds"},
				map[string]any{"fn": "max", "column": "day"},
			},
		}})
		if err != nil {
			t.Fatal(err)
		}
		if columnNames(got) != "region,category,count,paid_kinds,max_day" || len(got.Rows) != 3 {
			t.Fatalf("aggregate: %s %v", columnNames(got), got.Rows)
		}
		first := got.Rows[0]
		if first["region"] != "North" || first["category"] != "Hardware" || fmt.Sprint(first["count"]) != "2" {
			t.Fatalf("first group: %v", first)
		}
		total, err := runShape(t, s, orders, domain.TransformSpec{Op: domain.OpAggregate, Params: map[string]any{"aggregations": []any{map[string]any{"fn": "count", "as": "rows"}}}})
		if err != nil || len(total.Rows) != 1 || fmt.Sprint(total.Rows[0]["rows"]) != "4" {
			t.Fatalf("ungrouped: %v %v", total, err)
		}
		for _, bad := range []map[string]any{
			{"aggregations": []any{map[string]any{"fn": "median", "column": "qty"}}},
			{"aggregations": []any{map[string]any{"fn": "sum"}}},
			{"groupBy": []any{"region"}, "aggregations": []any{map[string]any{"fn": "count", "as": "region"}}},
		} {
			if _, err := runShape(t, s, orders, domain.TransformSpec{Op: domain.OpAggregate, Params: bad}); err == nil {
				t.Errorf("accepted %v", bad)
			}
		}
	})
}
