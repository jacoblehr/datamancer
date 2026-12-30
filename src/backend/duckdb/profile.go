package duckdb

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/profiler"
	"datamancer/src/backend/transform"
)

// ProfileSnapshot profiles every row of a snapshot exactly, computing the
// profiler.ColumnSummary definitions in SQL. Memory stays bounded by DuckDB's
// engine limits; only aggregates, top values and small samples reach Go.
func (s *Store) ProfileSnapshot(ctx context.Context, datasetID, path string, columns []domain.Column) (*domain.Profile, error) {
	view := "profile_" + strings.ReplaceAll(uuid.New().String(), "-", "_")
	texts := make([]string, len(columns))
	for i, column := range columns {
		texts[i] = goTextSQL(column) + " AS c" + strconv.Itoa(i)
	}
	query := "SELECT row_number() OVER () AS __i"
	if len(texts) > 0 {
		query += ", " + strings.Join(texts, ", ")
	}
	if err := s.CreateViewAs(ctx, view, query+" FROM "+SnapshotSource(path)); err != nil {
		return nil, err
	}
	defer s.DropView(context.Background(), view) //nolint:errcheck

	rows, duplicates, members, err := s.duplicateCounts(ctx, view, len(columns))
	if err != nil {
		return nil, err
	}
	summaries := make([]profiler.ColumnSummary, len(columns))
	for i, column := range columns {
		summary, err := s.summarizeColumn(ctx, view, "c"+strconv.Itoa(i), column.Name)
		if err != nil {
			return nil, fmt.Errorf("duckdb: profile %q: %w", column.Name, err)
		}
		summaries[i] = summary
	}
	return profiler.Finish(datasetID, rows, summaries, duplicates, members), nil
}

// duplicateCounts reports the view's rows, the rows that repeat an earlier one
// (extra copies) and every row that shares its values with at least one other
// row. It groups on rowDigestSQL, as the rows view does: a window, or grouping
// on every column, holds whole rows and runs out of memory on large snapshots.
func (s *Store) duplicateCounts(ctx context.Context, view string, columns int) (rows, extra, members int64, err error) {
	keys := make([]string, columns)
	for i := range keys {
		keys[i] = "c" + strconv.Itoa(i)
	}
	query := "SELECT coalesce(sum(n), 0)::BIGINT, count(*), coalesce(sum(n) FILTER (WHERE n > 1), 0)::BIGINT " +
		"FROM (SELECT count(*) AS n FROM " + view + " GROUP BY " + rowDigestSQL(keys) + ")"
	var distinct int64
	if err := s.db.QueryRowContext(ctx, query).Scan(&rows, &distinct, &members); err != nil {
		return 0, 0, 0, fmt.Errorf("duckdb: profile duplicate rows: %w", err)
	}
	return rows, rows - distinct, members, nil
}

// numberSQL, boolSQL and date3SQL classify the trimmed text "val". The profile
// and the rows view share them, so a count and its rows cannot disagree.
func numberSQL() string {
	return "(" + matches("val", transform.NumberPattern) + " AND isfinite(TRY_CAST(val AS DOUBLE)))"
}

func boolSQL() string {
	words := make([]string, len(profiler.BoolWords))
	for i, w := range profiler.BoolWords {
		words[i] = quoteLiteral(w)
	}
	return "(lower(val) IN (" + strings.Join(words, ", ") + "))"
}

func date3SQL() string {
	return "(" + matches("val", profiler.ISODatePattern) + " OR " + matches("val", profiler.SlashDate) + " OR " + matches("val", profiler.DashDate) + ")"
}

// goTextSQL is transform.Text of the column's values (NULL for nil): DuckDB's
// VARCHAR cast for text, integer and boolean columns, the text UDF otherwise.
func goTextSQL(column domain.Column) string {
	switch column.Type {
	case domain.ColumnTypeString, domain.ColumnTypeUnknown, domain.ColumnTypeInteger, domain.ColumnTypeBoolean:
		return "CAST(" + quoteIdent(column.Name) + " AS VARCHAR)"
	}
	return textUDF + "(" + quoteIdent(column.Name) + ")"
}

func matches(value, pattern string) string {
	return "regexp_matches(" + value + ", " + quoteLiteral(pattern) + ")"
}

func floatLiteral(f float64) string {
	return "CAST(" + quoteLiteral(strconv.FormatFloat(f, 'g', -1, 64)) + " AS DOUBLE)"
}

func (s *Store) summarizeColumn(ctx context.Context, view, column, name string) (profiler.ColumnSummary, error) {
	sum := profiler.ColumnSummary{Name: name}
	// v: raw text, trimmed value, and the classification each engine shares.
	isInt := "(" + matches("val", profiler.IntegerPattern) + " AND TRY_CAST(val AS BIGINT) IS NOT NULL)"
	isNum, isBool, isDate3 := numberSQL(), boolSQL(), date3SQL()
	isTypedDate := "(" + isDate3 + " OR " + matches("val", profiler.ISODateTime) + " OR " + matches("val", profiler.YMDSlashDate) + " OR " + matches("val", profiler.ShortDate) + ")"
	base := "(SELECT __i, raw, val, is_int, is_num, CASE WHEN is_num THEN TRY_CAST(val AS DOUBLE) END AS num FROM (" +
		"SELECT __i, raw, val, val <> '' AND " + isInt + " AS is_int, val <> '' AND " + isNum + " AS is_num FROM (" +
		"SELECT __i, " + column + " AS raw, " + unicodeTrim("coalesce("+column+", '')") + " AS val FROM " + view + ")))"
	ne := "val <> ''"
	query := `SELECT
		count(*) FILTER (WHERE raw IS NULL),
		count(DISTINCT raw),
		count(*) FILTER (WHERE ` + ne + `),
		count(*) FILTER (WHERE is_int),
		count(*) FILTER (WHERE is_num AND NOT is_int),
		count(*) FILTER (WHERE ` + ne + ` AND NOT is_num AND ` + isBool + `),
		count(*) FILTER (WHERE ` + ne + ` AND NOT is_num AND NOT ` + isBool + ` AND ` + isTypedDate + `),
		count(*) FILTER (WHERE ` + ne + ` AND ` + matches("val", profiler.EmailPattern) + `),
		count(*) FILTER (WHERE ` + ne + ` AND NOT ` + matches("val", profiler.EmailPattern) + `),
		count(*) FILTER (WHERE ` + ne + ` AND ` + matches("val", profiler.URLPattern) + `),
		count(*) FILTER (WHERE ` + ne + ` AND ` + matches("val", profiler.ISODatePattern) + `),
		count(*) FILTER (WHERE ` + ne + ` AND ` + matches("val", profiler.ISODateTime) + `),
		count(*) FILTER (WHERE ` + ne + ` AND ` + matches("val", profiler.SlashDate) + `),
		count(*) FILTER (WHERE ` + ne + ` AND ` + matches("val", profiler.DashDate) + `),
		count(*) FILTER (WHERE is_num),
		count(*) FILTER (WHERE ` + ne + ` AND NOT is_num AND ` + isDate3 + `),
		count(*) FILTER (WHERE ` + ne + ` AND NOT is_num AND NOT ` + isDate3 + ` AND ` + isBool + `),
		count(*) FILTER (WHERE raw IS NOT NULL AND raw <> val),
		count(*) FILTER (WHERE regexp_full_match(raw, ` + quoteLiteral(profiler.BlankPattern) + `)),
		min(num), max(num), avg(num), stddev_pop(num),
		quantile_cont(num, [0.05, 0.25, 0.5, 0.75, 0.95]),
		min(val) FILTER (WHERE ` + ne + `), max(val) FILTER (WHERE ` + ne + `),
		min(length(val)) FILTER (WHERE ` + ne + `), max(length(val)) FILTER (WHERE ` + ne + `),
		avg(length(val)) FILTER (WHERE ` + ne + `), floor(quantile_cont(length(val), 0.5) FILTER (WHERE ` + ne + `))
	FROM ` + base
	var mean, stddev, numMin, numMax, lenMean, lenMedian sql.NullFloat64
	var lenMin, lenMax sql.NullInt64
	var textMin, textMax sql.NullString
	var quantiles any // NULL when the column has no numbers
	if err := s.db.QueryRowContext(ctx, query).Scan(
		&sum.Nulls, &sum.Distinct, &sum.NonEmpty, &sum.Integers, &sum.Floats, &sum.Bools, &sum.Dates,
		&sum.Emails, &sum.BadEmails, &sum.URLs, &sum.ISODates, &sum.ISODateTimes, &sum.SlashDates, &sum.DashDates,
		&sum.Numbers, &sum.MixDate, &sum.MixBool, &sum.Whitespace, &sum.Blanks,
		&numMin, &numMax, &mean, &stddev, &quantiles,
		&textMin, &textMax, &lenMin, &lenMax, &lenMean, &lenMedian,
	); err != nil {
		return sum, err
	}
	var err error
	sum.MixNumber = sum.Numbers
	sum.MixOther = sum.NonEmpty - sum.MixNumber - sum.MixDate - sum.MixBool
	sum.TextMin, sum.TextMax = textMin.String, textMax.String
	sum.LenMin, sum.LenMax, sum.LenMean, sum.LenMedian = int(lenMin.Int64), int(lenMax.Int64), lenMean.Float64, int(lenMedian.Float64)
	if sum.Numbers > 0 {
		sum.NumMin, sum.NumMax, sum.NumMean, sum.NumStdDev = numMin.Float64, numMax.Float64, mean.Float64, stddev.Float64
		list, _ := quantiles.([]any)
		q := make([]float64, 5)
		for i := range q {
			if i < len(list) {
				q[i], _ = list[i].(float64)
			}
		}
		sum.P5, sum.Q1, sum.Median, sum.Q3, sum.P95 = q[0], q[1], q[2], q[3], q[4]
		if err := s.histogram(ctx, base, &sum); err != nil {
			return sum, err
		}
		if sum.NumStdDev > 0 {
			outlier := "is_num AND abs(num - " + floatLiteral(sum.NumMean) + ") > " + floatLiteral(3*sum.NumStdDev)
			if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM "+base+" WHERE "+outlier).Scan(&sum.Outliers); err != nil {
				return sum, err
			}
			if sum.OutlierSample, err = s.strings(ctx, "SELECT raw FROM "+base+" WHERE "+outlier+" ORDER BY __i LIMIT "+strconv.Itoa(profiler.SampleLimit)); err != nil {
				return sum, err
			}
		}
	}
	if sum.BadEmailSample, err = s.strings(ctx, "SELECT raw FROM "+base+" WHERE "+ne+" AND NOT "+matches("val", profiler.EmailPattern)+
		" ORDER BY __i LIMIT "+strconv.Itoa(profiler.SampleLimit)); err != nil {
		return sum, err
	}
	if err := s.topValues(ctx, base, &sum); err != nil {
		return sum, err
	}
	if err := s.variants(ctx, base, &sum); err != nil {
		return sum, err
	}
	return sum, s.dateBins(ctx, base, &sum)
}

func (s *Store) strings(ctx context.Context, query string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// histogram uses the reference model's bucket arithmetic: floor((f - min) / ((max - min) / 10)).
func (s *Store) histogram(ctx context.Context, base string, sum *profiler.ColumnSummary) error {
	if sum.NumMin == sum.NumMax {
		sum.Histogram = []int64{sum.Numbers}
		return nil
	}
	lo, hi := floatLiteral(sum.NumMin), floatLiteral(sum.NumMax)
	bucket := fmt.Sprintf("least(CAST(floor((num - %s) / ((%s - %s) / %d)) AS BIGINT), %d)", lo, hi, lo, profiler.HistogramBuckets, profiler.HistogramBuckets-1)
	rows, err := s.db.QueryContext(ctx, "SELECT "+bucket+" AS b, count(*) FROM "+base+" WHERE is_num GROUP BY b")
	if err != nil {
		return err
	}
	defer rows.Close()
	sum.Histogram = make([]int64, profiler.HistogramBuckets)
	for rows.Next() {
		var b, count int64
		if err := rows.Scan(&b, &count); err != nil {
			return err
		}
		sum.Histogram[b] = count
	}
	return rows.Err()
}

func (s *Store) topValues(ctx context.Context, base string, sum *profiler.ColumnSummary) error {
	rows, err := s.db.QueryContext(ctx, "SELECT val, count(*) AS c FROM "+base+" WHERE val <> '' GROUP BY val ORDER BY c DESC, val ASC LIMIT "+strconv.Itoa(profiler.TopValueLimit))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var v profiler.ValueCount
		if err := rows.Scan(&v.Value, &v.Count); err != nil {
			return err
		}
		sum.Top = append(sum.Top, v)
	}
	return rows.Err()
}

func (s *Store) variants(ctx context.Context, base string, sum *profiler.ColumnSummary) error {
	groups := "WITH g AS (SELECT lower(val) AS k, raw, count(*) AS c FROM " + base + " WHERE val <> '' GROUP BY k, raw), " +
		"multi AS (SELECT k FROM g GROUP BY k HAVING count(*) > 1) "
	var total sql.NullInt64
	if err := s.db.QueryRowContext(ctx, groups+"SELECT sum(c) FROM g WHERE k IN (SELECT k FROM multi)").Scan(&total); err != nil {
		return err
	}
	sum.Variants = total.Int64
	if sum.Variants == 0 {
		return nil
	}
	var err error
	sum.VariantSample, err = s.strings(ctx, groups+"SELECT raw FROM g WHERE k IN (SELECT k FROM multi) ORDER BY k, raw LIMIT "+strconv.Itoa(profiler.VariantLimit))
	return err
}

// dateBins mirrors profiler's calendarDate and DateBinLayout.
func (s *Store) dateBins(ctx context.Context, base string, sum *profiler.ColumnSummary) error {
	date := "CASE WHEN " + matches("val", profiler.ISODatePattern) + " OR " + matches("val", profiler.RFC3339Date) +
		" THEN CAST(try_strptime(substr(val, 1, 10), '%Y-%m-%d') AS DATE) END"
	dated := "(SELECT " + date + " AS d FROM " + base + ") WHERE d IS NOT NULL"
	var min, max sql.NullTime
	if err := s.db.QueryRowContext(ctx, "SELECT min(d), max(d) FROM "+dated).Scan(&min, &max); err != nil {
		return err
	}
	if !min.Valid {
		return nil
	}
	layout := profiler.DateBinLayout(int(max.Time.Sub(min.Time) / (24 * time.Hour)))
	format := map[string]string{"2006-01-02": "%Y-%m-%d", "2006-01": "%Y-%m", "2006": "%Y"}[layout]
	rows, err := s.db.QueryContext(ctx, "SELECT strftime(d, "+quoteLiteral(format)+") AS label, count(*) FROM "+dated+" GROUP BY label ORDER BY label")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var bin domain.DistributionBin
		if err := rows.Scan(&bin.Label, &bin.Count); err != nil {
			return err
		}
		sum.DateBins = append(sum.DateBins, bin)
	}
	return rows.Err()
}
