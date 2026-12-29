package duckdb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"time"

	duckdbdriver "github.com/marcboeker/go-duckdb"

	"datamancer/src/backend/domain"
)

// A compare in a zone other than UTC converts wall-clock times in Go: DuckDB
// needs the ICU extension for that, and extensions are never loaded.
const localToUTCName = "dm_local_to_utc"

// reimportGuidance ends every refusal of a column whose meaning was not recorded.
const reimportGuidance = "reimport the source file or database table (a custom import query does not record this; values are never guessed or rewritten), or compare with timezone: UTC"

type localToUTCFunc struct{ timestamp, text duckdbdriver.TypeInfo }

func (f localToUTCFunc) Config() duckdbdriver.ScalarFuncConfig {
	return duckdbdriver.ScalarFuncConfig{
		InputTypeInfos: []duckdbdriver.TypeInfo{f.timestamp, f.text, f.text},
		ResultTypeInfo: f.timestamp,
	}
}

func (localToUTCFunc) Executor() duckdbdriver.ScalarFuncExecutor {
	return duckdbdriver.ScalarFuncExecutor{RowExecutor: func(values []driver.Value) (any, error) {
		wall, okWall := values[0].(time.Time)
		zone, okZone := values[1].(string)
		field, okField := values[2].(string)
		if !okWall || !okZone || !okField {
			return nil, errors.New("compare: invalid local time conversion arguments")
		}
		converted, err := localToUTC(wall, zone)
		if err != nil {
			return nil, fmt.Errorf("compare: field %q: %w", field, err)
		}
		return converted, nil
	}}
}

func registerTimezoneFunction(db *sql.DB) error {
	timestamp, err := duckdbdriver.NewTypeInfo(duckdbdriver.TYPE_TIMESTAMP)
	if err != nil {
		return err
	}
	text, err := duckdbdriver.NewTypeInfo(duckdbdriver.TYPE_VARCHAR)
	if err != nil {
		return err
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		return err
	}
	defer conn.Close()
	return duckdbdriver.RegisterScalarUDF(conn, localToUTCName, localToUTCFunc{timestamp: timestamp, text: text})
}

// localToUTC reads wall (a clock reading carried in UTC) as local time in zone.
// A reading that the clocks skipped, or showed twice, has no single instant and
// is refused.
func localToUTC(wall time.Time, zone string) (time.Time, error) {
	location, err := domain.LoadCompareZone(zone)
	if err != nil {
		return time.Time{}, err
	}
	wall = wall.UTC()
	var matches []time.Time
	seen := map[int]bool{}
	// Zone transitions move clocks by at most a day, so the offsets in force two
	// days either side include every offset this reading could have had.
	for hours := -48; hours <= 48; hours += 12 {
		_, offset := wall.Add(time.Duration(hours) * time.Hour).In(location).Zone()
		if seen[offset] {
			continue
		}
		seen[offset] = true
		instant := wall.Add(-time.Duration(offset) * time.Second)
		if _, actual := instant.In(location).Zone(); actual == offset {
			matches = append(matches, instant)
		}
	}
	shown := wall.Format("2006-01-02 15:04:05.999999")
	switch len(matches) {
	case 0:
		return time.Time{}, fmt.Errorf("nonexistent local time %s in %s (the clocks skipped it)", shown, zone)
	case 1:
		return matches[0], nil
	}
	return time.Time{}, fmt.Errorf("ambiguous local time %s in %s (the clocks showed it twice)", shown, zone)
}

// compareSide is one side of a field or key in a compare outside UTC.
type compareSide struct {
	dataset          *domain.Dataset
	name, expression string
	column           domain.Column
	role             string // "expected" or "actual"
}

// timestampKind classifies a side, and reports the DuckDB type it is read as.
// Only a recorded column, or an expression that states a zone, is classified.
func (s *Store) timestampKind(side compareSide) (kind, dbType string, err error) {
	name, column := side.name, side.column
	if side.expression != "" {
		if _, dbType, _, err = s.sideType(side.dataset, column, name, side.expression); err != nil {
			return "", "", err
		}
		reference := timestampReference(side.dataset.Columns, side.expression)
		if reference == "" {
			if domain.IsZonedTimestamp(dbType) {
				return domain.TimestampZoned, dbType, nil
			}
			return "", "", fmt.Errorf("the %s expression yields %s, whose zone is not stated; parse text that carries an offset with strptime(..., '%%z'), use the column itself, or compare with timezone: UTC", side.role, dbType)
		}
		name, column = reference, columnMap(side.dataset.Columns)[reference]
	}
	if !domain.IsTimestamp(column.DBType) {
		if column.Type == domain.ColumnTypeString {
			return "", "", fmt.Errorf("the %s column %q is text, not a timestamp, so a timezone cannot be applied to it; times with an offset or Z but no seconds (10:00+02:00), and columns mixing times with and without an offset, are imported as text: correct the source (10:00:00+02:00) and reimport, or compare with timezone: UTC", side.role, name)
		}
		return "", "", fmt.Errorf("the %s column %q is %s, not a timestamp, so a timezone cannot be applied to it; if it holds times, %s", side.role, name, typeName(column), reimportGuidance)
	}
	if kind = side.dataset.TimestampKind(name); kind == "" {
		return "", "", fmt.Errorf("the %s column %q does not record whether its times have a zone; %s", side.role, name, reimportGuidance)
	}
	return kind, column.DBType, nil
}

// zonedSide compiles one field side outside UTC: utc is what is compared, and
// shown is what findings display, so that equal-looking clock readings that
// differ as instants can be told apart.
type zonedSide struct{ utc, shown func(value string) string }

// zonedValue compiles one field side to its UTC clock reading. Every row of a
// zone-less side is converted once here, so a skipped or repeated local time
// fails the compare even on a row that pairs with nothing.
func (s *Store) zonedValue(side compareSide, field domain.CompareField) (*zonedSide, error) {
	kind, dbType, err := s.timestampKind(side)
	if err != nil {
		return nil, fmt.Errorf("compare: field %q with timezone %q: %w", field.Expected, field.Timezone, err)
	}
	if strings.EqualFold(dbType, "TIMESTAMP_NS") {
		return nil, fmt.Errorf("compare: field %q with timezone %q: the %s side has nanosecond times, which cannot be converted without losing digits; compare with timezone: UTC", field.Expected, field.Timezone, side.role)
	}
	if kind == domain.TimestampZoned {
		utc := func(value string) string { return value }
		if domain.IsZonedTimestamp(dbType) {
			utc = func(value string) string { return "make_timestamp(epoch_us(" + value + "))" }
		}
		return &zonedSide{utc: utc, shown: func(value string) string {
			return "CAST(" + utc(value) + " AS VARCHAR) || ' UTC'"
		}}, nil
	}
	convert := func(value string) string {
		return localToUTCName + "(CAST(" + value + " AS TIMESTAMP), " + quoteLiteral(field.Timezone) + ", " + quoteLiteral(field.Expected) + ")"
	}
	if err := s.checkLocalTimes(side, field); err != nil {
		return nil, fmt.Errorf("compare: read %s field %q in %s: %w", side.role, field.Expected, field.Timezone, err)
	}
	return &zonedSide{utc: convert, shown: func(value string) string {
		return "CAST(" + value + " AS VARCHAR) || " + quoteLiteral(" "+field.Timezone+" = ") + " || CAST(" + convert(value) + " AS VARCHAR) || ' UTC'"
	}}, nil
}

// checkLocalTimes converts every value of a zone-less side. Such a side is
// always a column, possibly named by an expression: a computed zone-less value
// is refused before this. The column name is the snapshot's own and everything
// else is bound.
func (s *Store) checkLocalTimes(side compareSide, field domain.CompareField) error {
	requested := side.name
	if side.expression != "" {
		requested = timestampReference(side.dataset.Columns, side.expression)
	}
	ctx := context.Background()
	columns, err := s.snapshotColumns(ctx, side.dataset.SnapshotPath)
	if err != nil {
		return err
	}
	column, err := columnAsStored(columns, requested)
	if err != nil {
		return err
	}
	var converted int64
	return s.DB().QueryRowContext(ctx, "SELECT count("+localToUTCName+"(CAST("+quoteIdent(column)+" AS TIMESTAMP), ?, ?)) FROM read_parquet(?)",
		field.Timezone, field.Expected, side.dataset.SnapshotPath).Scan(&converted)
}

// nonUTCZone returns a field timezone that needs conversion, or "".
func nonUTCZone(zone string) string {
	if zone == "" || strings.EqualFold(zone, "UTC") {
		return ""
	}
	return zone
}

// checkZonedKeys refuses, in a compare outside UTC, timestamp keys that could
// pair a local time with a UTC one. Keys are matched as stored.
func (s *Store) checkZonedKeys(expected, actual *domain.Dataset, keys []domain.CompareKey, fields []domain.CompareField) error {
	zoned := false
	for _, f := range fields {
		zoned = zoned || nonUTCZone(f.Timezone) != ""
	}
	if !zoned {
		return nil
	}
	expectedColumns, actualColumns := columnMap(expected.Columns), columnMap(actual.Columns)
	for _, key := range keys {
		e, a := expectedColumns[key.Expected], actualColumns[key.Actual]
		if !domain.IsTimestamp(e.DBType) && !domain.IsTimestamp(a.DBType) {
			continue
		}
		expectedKind, _, err := s.timestampKind(compareSide{dataset: expected, name: key.Expected, column: e, role: "expected"})
		if err != nil {
			return fmt.Errorf("compare: key %q: %w", key.Expected, err)
		}
		actualKind, _, err := s.timestampKind(compareSide{dataset: actual, name: key.Actual, column: a, role: "actual"})
		if err != nil {
			return fmt.Errorf("compare: key %q: %w", key.Expected, err)
		}
		if expectedKind != actualKind {
			return fmt.Errorf("compare: key %q is %s on the expected side and %s on the actual side; keys are matched as stored, so use a key that is not a time", key.Expected, expectedKind, actualKind)
		}
	}
	return nil
}
