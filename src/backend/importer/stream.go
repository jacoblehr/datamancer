package importer

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/sqlident"
)

// RowStream yields a source's rows one at a time so imports never hold a
// whole file or query result in memory. The caller writes rows into a DuckDB
// snapshot; CSV and Parquet are read by DuckDB directly and have no stream.
type RowStream struct {
	Name    string
	Meta    map[string]string
	columns []string
	next    func() ([]any, error)
	closers []func() error

	// timestampKinds overrides what the staged values suggest for columns the
	// source declares as date/time; "" means unknown. Complete once Next ends.
	timestampKinds map[string]string
}

// Columns returns the column names, unique and non-empty.
func (r *RowStream) Columns() []string { return r.columns }

// Next returns the next row (one value per column; nil for missing), or io.EOF.
func (r *RowStream) Next() ([]any, error) { return r.next() }

// Close releases the source.
func (r *RowStream) Close() error {
	var errs []error
	for i := len(r.closers) - 1; i >= 0; i-- {
		errs = append(errs, r.closers[i]())
	}
	return errors.Join(errs...)
}

// OpenStream opens an XLSX, JSON or SQL source for streaming.
func OpenStream(ctx context.Context, source domain.DatasetSource) (*RowStream, error) {
	switch source.Type {
	case "", domain.DatasetSourceFile:
		switch strings.ToLower(filepath.Ext(source.FilePath)) {
		case ".csv", ".tsv":
			return openDelimited(source, 0)
		case ".xlsx", ".xls":
			sheet := ""
			if source.Import != nil {
				sheet = source.Import.Sheet
			}
			return openXLSX(source.FilePath, sheet)
		case ".json":
			return openJSON(source.FilePath)
		}
		return nil, fmt.Errorf("importer: unsupported file format %q", filepath.Ext(source.FilePath))
	case domain.DatasetSourceSQLite:
		return openSQL(ctx, source)
	}
	return nil, fmt.Errorf("importer: unsupported dataset source %q", source.Type)
}

// uniqueColumns makes header names usable as columns: empty names become
// column_N and repeats get a numeric suffix.
func uniqueColumns(names []string) []string {
	out := make([]string, len(names))
	used := map[string]bool{}
	for i, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			name = fmt.Sprintf("column_%d", i+1)
		}
		candidate := name
		for n := 2; used[strings.ToLower(candidate)]; n++ {
			candidate = fmt.Sprintf("%s_%d", name, n)
		}
		used[strings.ToLower(candidate)] = true
		out[i] = candidate
	}
	return out
}

// openXLSX streams a worksheet's stored values. Two row iterators run in
// step over the same sheet: one reads raw stored values, the other the values
// as Excel displays them. Raw values are used, so number formats never cut
// precision or add currency signs and separators; the displayed text is only
// consulted to recognise dates and times (stored as serial numbers) and
// booleans, which become ISO text and true/false. The column count comes from
// the widest row (a quick raw pass), so values to the right of the last
// header are imported as column_N rather than dropped.
func openXLSX(path, sheet string) (*RowStream, error) {
	// Worksheet XML above UnzipXMLSizeLimit is extracted to a temporary file
	// rather than held in memory.
	file, err := excelize.OpenFile(path, excelize.Options{UnzipSizeLimit: 4 << 30, UnzipXMLSizeLimit: 16 << 20})
	if err != nil {
		return nil, fmt.Errorf("importer/xlsx: open: %w", err)
	}
	stream := &RowStream{Name: filepath.Base(path), closers: []func() error{file.Close}}
	sheets := file.GetSheetList()
	if len(sheets) == 0 {
		stream.Close()
		return nil, fmt.Errorf("importer/xlsx: no sheets")
	}
	if sheet == "" {
		sheet = sheets[0]
	}
	props, err := file.GetWorkbookProps()
	if err != nil {
		stream.Close()
		return nil, err
	}
	date1904 := props.Date1904 != nil && *props.Date1904
	raw, err := file.Rows(sheet)
	if err != nil {
		stream.Close()
		return nil, err
	}
	stream.closers = append(stream.closers, raw.Close)
	shown, err := file.Rows(sheet)
	if err != nil {
		stream.Close()
		return nil, err
	}
	stream.closers = append(stream.closers, shown.Close)
	read := func() ([]string, bool, error) {
		if !raw.Next() {
			return nil, false, raw.Error()
		}
		shown.Next()
		values, err := raw.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return nil, false, err
		}
		display, err := shown.Columns()
		if err != nil {
			return nil, false, err
		}
		for i, value := range values {
			text := ""
			if i < len(display) {
				text = display[i]
			}
			values[i] = xlsxValue(value, text, date1904)
		}
		return values, true, nil
	}
	headers, ok, err := read()
	if err != nil {
		stream.Close()
		return nil, err
	}
	if !ok {
		stream.next = func() ([]any, error) { return nil, io.EOF }
		return stream, nil
	}
	width, err := xlsxWidth(file, sheet, len(headers))
	if err != nil {
		stream.Close()
		return nil, err
	}
	headers = append(headers, make([]string, width-len(headers))...)
	stream.columns = uniqueColumns(headers)
	stream.next = func() ([]any, error) {
		record, ok, err := read()
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, io.EOF
		}
		values := make([]any, len(stream.columns))
		for i := range values {
			if i < len(record) && record[i] != "" {
				values[i] = record[i]
			}
		}
		return values, nil
	}
	return stream, nil
}

// xlsxWidth is the sheet's widest row, from a raw pass over the sheet. The
// sheet's recorded dimension is not used: writers often leave it stale.
func xlsxWidth(file *excelize.File, sheet string, header int) (int, error) {
	rows, err := file.Rows(sheet)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	width := header
	for rows.Next() {
		values, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return 0, err
		}
		width = max(width, len(values))
	}
	return width, rows.Error()
}

// xlsxDateLike matches displayed text of date and time number formats:
// numeric dates (2024-01-31, 31/01/2024, 1.31.24), clock times and month names.
var xlsxDateLike = regexp.MustCompile(`(?i)\d{1,4}[-/.]\d{1,2}[-/.]\d{1,4}|\d{1,2}:\d{2}|\b(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\b`)

// xlsxValue chooses a cell's imported text from its raw stored value and its
// displayed text. Numbers keep the stored value (rounded to Excel's 15
// significant digits, without exponent) unless the display is a date or time.
func xlsxValue(raw, shown string, date1904 bool) string {
	if raw == shown {
		// Text cells (including digits stored as text, like "00042") and
		// numbers that display as stored.
		return raw
	}
	number, err := strconv.ParseFloat(raw, 64)
	if err != nil || raw == "" {
		return raw
	}
	switch {
	case (raw == "1" && shown == "TRUE") || (raw == "0" && shown == "FALSE"):
		return strings.ToLower(shown)
	case xlsxDateLike.MatchString(shown) && number >= 0:
		if t, err := excelize.ExcelDateToTime(number, date1904); err == nil {
			t = t.Round(time.Millisecond)
			whole := number == math.Trunc(number)
			switch {
			case number < 1 && !whole:
				return t.Format("15:04:05.999")
			case whole:
				return t.Format("2006-01-02")
			default:
				return t.Format("2006-01-02 15:04:05.999")
			}
		}
	}
	if math.IsInf(number, 0) || math.IsNaN(number) {
		return raw
	}
	rounded, _ := strconv.ParseFloat(strconv.FormatFloat(number, 'g', 15, 64), 64)
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

// openJSON streams an array of objects, or the first array-valued key of a
// top-level object, in two passes: one to collect keys (in first-seen order),
// one to yield rows. Non-object array items are skipped. Nested values become
// compact JSON text; numbers keep their exact text.
func openJSON(path string) (*RowStream, error) {
	var keys []string
	seen := map[string]bool{}
	if err := eachJSONRecord(path, func(record map[string]json.RawMessage, order []string) error {
		for _, key := range order {
			if !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	columns := uniqueColumns(keys)
	records := make(chan []any)
	done := make(chan struct{})
	errc := make(chan error, 1)
	go func() {
		defer close(records)
		errc <- eachJSONRecord(path, func(record map[string]json.RawMessage, _ []string) error {
			values := make([]any, len(keys))
			for i, key := range keys {
				value, err := jsonValue(record[key])
				if err != nil {
					return err
				}
				values[i] = value
			}
			select {
			case records <- values:
				return nil
			case <-done:
				return errStopped
			}
		})
	}()
	stream := &RowStream{Name: filepath.Base(path), columns: columns}
	stream.next = func() ([]any, error) {
		if values, ok := <-records; ok {
			return values, nil
		}
		if err := <-errc; err != nil {
			errc <- err
			return nil, err
		}
		errc <- nil
		return nil, io.EOF
	}
	stream.closers = []func() error{func() error {
		close(done)
		for range records {
		}
		return nil
	}}
	return stream, nil
}

var errStopped = errors.New("importer: stream closed")

func jsonValue(raw json.RawMessage) (any, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	switch raw[0] {
	case '"':
		var s string
		err := json.Unmarshal(raw, &s)
		return s, err
	case '{', '[':
		var buf bytes.Buffer
		err := json.Compact(&buf, raw)
		return buf.String(), err
	}
	// Numbers and booleans keep their exact JSON text.
	return string(raw), nil
}

// eachJSONRecord decodes records one at a time with a streaming decoder.
func eachJSONRecord(path string, visit func(map[string]json.RawMessage, []string) error) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("importer/json: open: %w", err)
	}
	defer file.Close()
	// encoding/json replaces invalid UTF-8 with U+FFFD; reject it instead.
	dec := json.NewDecoder(newUTF8Reader(file, false))
	dec.UseNumber()
	token, err := dec.Token()
	if err != nil {
		return fmt.Errorf("importer/json: %w", err)
	}
	switch token {
	case json.Delim('['):
	case json.Delim('{'):
		// Find the first array-valued key in document order.
		found := false
		for dec.More() {
			if _, err := dec.Token(); err != nil { // key
				return fmt.Errorf("importer/json: %w", err)
			}
			value, err := dec.Token()
			if err != nil {
				return fmt.Errorf("importer/json: %w", err)
			}
			if value == json.Delim('[') {
				found = true
				break
			}
			if err := skipValue(dec, value); err != nil {
				return fmt.Errorf("importer/json: %w", err)
			}
		}
		if !found {
			return fmt.Errorf("importer/json: no array of objects found in %q", path)
		}
	default:
		return fmt.Errorf("importer/json: expected an array or object in %q", path)
	}
	for dec.More() {
		var item json.RawMessage
		if err := dec.Decode(&item); err != nil {
			return fmt.Errorf("importer/json: %w", err)
		}
		record, order, ok, err := decodeObject(item)
		if err != nil {
			return fmt.Errorf("importer/json: %w", err)
		}
		if !ok {
			continue
		}
		if err := visit(record, order); err != nil {
			return err
		}
	}
	return nil
}

// skipValue consumes the rest of a value whose first token was already read.
func skipValue(dec *json.Decoder, first json.Token) error {
	if first != json.Delim('{') && first != json.Delim('[') {
		return nil
	}
	for depth := 1; depth > 0; {
		token, err := dec.Token()
		if err != nil {
			return err
		}
		switch token {
		case json.Delim('{'), json.Delim('['):
			depth++
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
	}
	return nil
}

// TimestampKinds reports the kinds only the source itself can tell.
func (s *RowStream) TimestampKinds() map[string]string { return s.timestampKinds }

// decodeObject returns an object's members and key order (ok=false if item
// is not an object).
func decodeObject(item json.RawMessage) (map[string]json.RawMessage, []string, bool, error) {
	dec := json.NewDecoder(bytes.NewReader(item))
	dec.UseNumber()
	token, err := dec.Token()
	if err != nil {
		return nil, nil, false, err
	}
	if token != json.Delim('{') {
		return nil, nil, false, nil
	}
	record := map[string]json.RawMessage{}
	var order []string
	for dec.More() {
		keyToken, err := dec.Token()
		if err != nil {
			return nil, nil, false, err
		}
		key, _ := keyToken.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, nil, false, err
		}
		if _, dup := record[key]; !dup {
			order = append(order, key)
		}
		record[key] = value
	}
	return record, order, true, nil
}

func openSQL(ctx context.Context, source domain.DatasetSource) (*RowStream, error) {
	query, err := selectQuery(source)
	if err != nil {
		return nil, err
	}
	db, err := openSQLiteImport(source)
	if err != nil {
		return nil, fmt.Errorf("importer/%s: open: %w", source.Type, err)
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("importer/%s: query: %w", source.Type, err)
	}
	names, err := rows.Columns()
	if err != nil {
		rows.Close()
		db.Close()
		return nil, err
	}
	rows, temporal, stored, err := sqliteTemporalText(ctx, db, rows, source.Table)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("importer/%s: read original timestamp values: %w", source.Type, err)
	}
	name := source.Name
	if name == "" {
		name = source.Table
	}
	if name == "" {
		name = string(source.Type) + " query"
	}
	stream := &RowStream{Name: name, Meta: sourceMeta(source), columns: uniqueColumns(names),
		closers: []func() error{db.Close, rows.Close}}
	stream.timestampKinds = make(map[string]string, len(temporal))
	for _, i := range temporal {
		stream.timestampKinds[stream.columns[i]] = ""
	}
	seen := make([]string, len(stored))
	stream.next = func() ([]any, error) {
		if !rows.Next() {
			if err := rows.Err(); err != nil {
				return nil, err
			}
			return nil, io.EOF
		}
		values := make([]any, len(names)+len(stored))
		pointers := make([]any, len(values))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, err
		}
		for i, v := range values[len(names):] {
			if seen[i] = mergeTimestampKind(seen[i], v); seen[i] != mixedTimestamps {
				stream.timestampKinds[stream.columns[stored[i]]] = seen[i]
			} else {
				stream.timestampKinds[stream.columns[stored[i]]] = ""
			}
		}
		values = values[:len(names)]
		for i, v := range values {
			switch t := v.(type) {
			case []byte:
				values[i] = string(t)
			case time.Time:
				values[i] = t.Format(time.RFC3339Nano)
			}
		}
		return values, nil
	}
	return stream, nil
}

// sqliteTemporalText reruns a table import so that each row also carries the
// stored text of its date/time columns: the driver reads them as time.Time,
// where an absent offset is indistinguishable from Z. SQLite's unary + leaves
// the stored value intact but removes its declared type. The values themselves
// are read as before. temporal lists the date/time columns and stored the ones
// whose text follows the row. A custom query is never run a second time or
// rewritten, so its date/time columns have no stored text and stay unclassified.
func sqliteTemporalText(ctx context.Context, db *sql.DB, rows *sql.Rows, table string) (_ *sql.Rows, temporal, stored []int, err error) {
	types, err := rows.ColumnTypes()
	if err != nil {
		rows.Close()
		return nil, nil, nil, err
	}
	for i, column := range types {
		switch strings.ToUpper(column.DatabaseTypeName()) {
		// The declared types modernc.org/sqlite reads as time.Time.
		case "DATE", "DATETIME", "TIMESTAMP":
			temporal = append(temporal, i)
		}
	}
	if len(temporal) == 0 || table == "" {
		return rows, temporal, nil, nil
	}
	catalogTable, err := sqliteCatalogTable(ctx, db, table)
	if errors.Is(err, sql.ErrNoRows) {
		return rows, temporal, nil, nil
	}
	if err != nil {
		rows.Close()
		return nil, nil, nil, err
	}
	names, err := rows.Columns()
	if err != nil {
		rows.Close()
		return nil, nil, nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, nil, nil, err
	}
	// Columns are qualified so that SQLite cannot read a name as a string.
	selected := make([]string, 0, len(names)+len(temporal))
	for _, name := range names {
		selected = append(selected, "source."+sqlident.Quote(name))
	}
	for _, i := range temporal {
		selected = append(selected, "+source."+sqlident.Quote(names[i]))
	}
	rows, err = db.QueryContext(ctx, "SELECT "+strings.Join(selected, ", ")+" FROM main."+sqlident.Quote(catalogTable)+" AS source")
	return rows, temporal, temporal, err
}

// sqliteCatalogTable returns the database's own spelling of a requested table
// or view, so that SQL is only built from names read from the database.
func sqliteCatalogTable(ctx context.Context, db *sql.DB, requested string) (string, error) {
	var parts []string
	for _, part := range strings.Split(requested, ".") {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 || len(parts) > 2 || (len(parts) == 2 && !strings.EqualFold(parts[0], "main")) {
		return "", sql.ErrNoRows
	}
	var name string
	err := db.QueryRowContext(ctx, "SELECT name FROM main.sqlite_master WHERE type IN ('table', 'view') AND name = ? COLLATE NOCASE", parts[len(parts)-1]).Scan(&name)
	return name, err
}

const mixedTimestamps = "mixed"

var (
	storedNaiveTime = regexp.MustCompile(`^\d{4}-\d\d-\d\d([T ]\d\d:\d\d(:\d\d(\.\d+)?)?)?$`)
	// The last two groups are Go's time.String form: "+0000 UTC m=+0.5".
	storedZonedTime = regexp.MustCompile(`^\d{4}-\d\d-\d\d[T ]\d\d:\d\d(:\d\d(\.\d+)?)?( ?Z| ?[+-]\d\d(:?\d\d)?)( ([A-Z]{2,5}|[+-]\d{2,4}))?( m=[+-][0-9.]+)?$`)
)

// mergeTimestampKind adds one stored value to a column's kind so far.
func mergeTimestampKind(kind string, value any) string {
	if value == nil {
		return kind
	}
	next := mixedTimestamps
	if text, ok := value.(string); ok {
		switch {
		case storedNaiveTime.MatchString(text):
			next = domain.TimestampNaive
		case storedZonedTime.MatchString(text):
			next = domain.TimestampZoned
		}
	}
	if kind == "" || kind == next {
		return next
	}
	return mixedTimestamps
}
