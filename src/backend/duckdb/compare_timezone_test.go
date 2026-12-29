// Goal: a compare outside UTC reads zone-less times in the configured zone and
// refuses whatever it cannot read exactly. Method: compare small snapshots whose
// recorded kinds are set by hand.
package duckdb

import (
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func zonedDataset(t *testing.T, s *Store, name, query string, kinds map[string]string) *domain.Dataset {
	t.Helper()
	ds := compareSnapshotOf(t, s, name, query)
	if kinds != nil {
		ds.Meta[domain.MetaTemporalVersion] = domain.TemporalVersion
		for column, kind := range kinds {
			ds.Meta[domain.MetaTemporal+column] = kind
		}
	}
	return ds
}

func zoneSpec(field map[string]any) domain.TransformSpec {
	return domain.TransformSpec{Op: domain.OpCompare, Params: map[string]any{
		"keys":   []any{map[string]any{"expected": "id", "actual": "id"}},
		"fields": []any{field},
	}}
}

func atField(zone string) map[string]any {
	return map[string]any{"expected": "at", "actual": "at", "timezone": zone}
}

func TestCompareReadsNaiveTimesInZone(t *testing.T) {
	s := openTestStore(t)
	naive, zoned := map[string]string{"at": domain.TimestampNaive}, map[string]string{"at": domain.TimestampZoned}
	// Paris is +01:00 in winter and +02:00 in summer. Row 3 differs on purpose.
	local := zonedDataset(t, s, "local", `SELECT * FROM (VALUES (1, TIMESTAMP '2025-01-15 10:00'), (2, TIMESTAMP '2025-07-15 10:00'), (3, TIMESTAMP '2025-07-15 10:00'), (4, NULL)) t(id, at)`, naive)
	utc := `SELECT * FROM (VALUES (1, TIMESTAMP '2025-01-15 09:00'), (2, TIMESTAMP '2025-07-15 08:00'), (3, TIMESTAMP '2025-07-15 10:00'), (4, NULL)) t(id, at)`
	for name, actual := range map[string]*domain.Dataset{
		"timestamp":   zonedDataset(t, s, "utc_plain", utc, zoned),
		"timestamptz": zonedDataset(t, s, "utc_tz", "SELECT id, CAST(CAST(at AS VARCHAR) || '+00' AS TIMESTAMPTZ) AS at FROM ("+utc+")", zoned),
	} {
		summary, err := s.compareSummaryOf(t, local, actual, zoneSpec(atField("Europe/Paris")))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if summary.Matched != 4 || summary.Discrepant != 1 {
			t.Errorf("%s: matched %d discrepant %d, want 4 rows paired and 1 different", name, summary.Matched, summary.Discrepant)
		}
		// UTC keeps reading the wall clock as written.
		summary, err = s.compareSummaryOf(t, local, actual, zoneSpec(atField("UTC")))
		if err != nil {
			t.Fatalf("%s UTC: %v", name, err)
		}
		if summary.Discrepant != 2 {
			t.Errorf("%s UTC: discrepant %d, want 2", name, summary.Discrepant)
		}
	}
}

// Goal: findings tell apart clock readings that look alike but differ as
// instants. Method: compare the same reading, zone-less against UTC.
func TestCompareFindingsShowZones(t *testing.T) {
	s := openTestStore(t)
	rows := `SELECT 1 AS id, TIMESTAMP '2025-01-15 10:00' AS at`
	local := zonedDataset(t, s, "shown_local", rows, map[string]string{"at": domain.TimestampNaive})
	utc := zonedDataset(t, s, "shown_utc", rows, map[string]string{"at": domain.TimestampZoned})
	query, err := s.compareRelationOf(t, local, utc, zoneSpec(atField("Europe/Paris")))
	if err != nil {
		t.Fatal(err)
	}
	var expected, actual string
	if err := s.DB().QueryRow("SELECT expected, actual FROM ("+query+")").Scan(&expected, &actual); err != nil {
		t.Fatal(err)
	}
	if expected != "TIMESTAMP:2025-01-15 10:00:00 Europe/Paris = 2025-01-15 09:00:00 UTC" || actual != "TIMESTAMP:2025-01-15 10:00:00 UTC" {
		t.Errorf("expected %q, actual %q", expected, actual)
	}
}

func TestCompareRefusesSkippedAndRepeatedLocalTimes(t *testing.T) {
	s := openTestStore(t)
	naive := map[string]string{"at": domain.TimestampNaive}
	other := zonedDataset(t, s, "other", `SELECT 1 AS id, TIMESTAMP '2025-06-01 00:00' AS at`, naive)
	for name, c := range map[string]struct{ at, want string }{
		"spring": {"2025-03-30 02:30:00", "nonexistent local time 2025-03-30 02:30:00 in Europe/Paris"},
		"autumn": {"2025-10-26 02:30:00", "ambiguous local time 2025-10-26 02:30:00 in Europe/Paris"},
	} {
		// The bad time is on a row that pairs with nothing.
		bad := zonedDataset(t, s, name, "SELECT 2 AS id, TIMESTAMP '"+c.at+"' AS at", naive)
		_, err := s.compareRelationOf(t, other, bad, zoneSpec(atField("Europe/Paris")))
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), `field "at"`) {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := s.compareRelationOf(t, other, bad, zoneSpec(atField("UTC"))); err != nil {
			t.Errorf("%s UTC: %v", name, err)
		}
	}
}

func TestLocalToUTCTransitionEdges(t *testing.T) {
	s := openTestStore(t)
	for local, want := range map[string]string{
		"2025-03-30 01:59:59": "2025-03-30 00:59:59",
		"2025-03-30 03:00:00": "2025-03-30 01:00:00",
		"2025-10-26 01:59:59": "2025-10-25 23:59:59",
		"2025-10-26 03:00:00": "2025-10-26 02:00:00",
	} {
		var got string
		if err := s.DB().QueryRow("SELECT CAST(dm_local_to_utc(TIMESTAMP '" + local + "', 'Europe/Paris', 'at') AS VARCHAR)").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s = %s, want %s", local, got, want)
		}
	}
}

func TestCompareRefusesUnclassifiedInZone(t *testing.T) {
	s := openTestStore(t)
	rows := `SELECT 1 AS id, TIMESTAMP '2025-06-01 00:00' AS at, '2025-06-01 00:00' AS raw, DATE '2025-06-01' AS day, TIMESTAMP '2025-06-02 00:00' AS at2`
	old := zonedDataset(t, s, "old", rows, nil)
	known := zonedDataset(t, s, "known", rows, map[string]string{"at": domain.TimestampNaive, "at2": domain.TimestampNaive})
	aware := zonedDataset(t, s, "aware", rows, map[string]string{"at": domain.TimestampZoned, "at2": domain.TimestampNaive})
	field := func(name string, extra ...string) map[string]any {
		f := map[string]any{"expected": name, "actual": name, "timezone": "Europe/Paris"}
		for i := 0; i < len(extra); i += 2 {
			f[extra[i]] = extra[i+1]
		}
		return f
	}
	refused := map[string]struct {
		expected, actual *domain.Dataset
		field            map[string]any
		want             string
	}{
		"old expected":     {old, known, field("at"), "reimport"},
		"old actual":       {known, old, field("at"), "reimport"},
		"text":             {known, known, field("raw"), "10:00+02:00"},
		"date":             {known, known, field("day"), "not a timestamp"},
		"naive expression": {known, known, field("at", "actual_expression", "at + INTERVAL 1 DAY"), "zone is not stated"},
		"old reference":    {old, known, field("at", "expected_expression", `"at"`), "reimport"},
	}
	for name, c := range refused {
		_, err := s.compareRelationOf(t, c.expected, c.actual, zoneSpec(c.field))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	for name, f := range map[string]map[string]any{
		"column expression": field("at", "actual_expression", "at"),
		"stated zone":       field("at", "actual_expression", "strptime(raw || '+0200', '%Y-%m-%d %H:%M%z')"),
	} {
		summary, err := s.compareSummaryOf(t, known, aware, zoneSpec(f))
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if name == "stated zone" && summary.Discrepant != 0 {
			t.Errorf("%s: discrepant %d", name, summary.Discrepant)
		}
	}

	// Timestamp keys are matched as stored, so both sides must mean the same.
	spec := zoneSpec(field("at2"))
	spec.Params["keys"] = []any{map[string]any{"expected": "at", "actual": "at"}}
	if _, err := s.compareRelationOf(t, known, aware, spec); err == nil || !strings.Contains(err.Error(), "matched as stored") {
		t.Errorf("mixed keys: %v", err)
	}
	if _, err := s.compareRelationOf(t, known, known, spec); err != nil {
		t.Errorf("matching keys: %v", err)
	}
}

// Goal: the check that converts every local time handles any column name.
func TestCompareZoneQuotedColumnName(t *testing.T) {
	s := openTestStore(t)
	const name = `a"t'; --`
	rows := `SELECT 1 AS id, TIMESTAMP '2025-03-30 02:30' AS "a""t'; --"`
	ds := zonedDataset(t, s, "quoted", rows, map[string]string{name: domain.TimestampNaive})
	spec := zoneSpec(map[string]any{"expected": name, "actual": name, "timezone": "Europe/Paris"})
	if _, err := s.compareRelationOf(t, ds, ds, spec); err == nil || !strings.Contains(err.Error(), "nonexistent local time") {
		t.Fatalf("err = %v", err)
	}
}
