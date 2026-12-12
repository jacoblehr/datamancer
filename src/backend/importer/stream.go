package importer

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"refinery/src/backend/domain"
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
	case domain.DatasetSourceSQLite, domain.DatasetSourceMySQL, domain.DatasetSourcePostgres:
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
	rows, err := file.Rows(sheet)
	if err != nil {
		stream.Close()
		return nil, err
	}
	stream.closers = append(stream.closers, rows.Close)
	if !rows.Next() {
		if err := rows.Error(); err != nil {
			stream.Close()
			return nil, err
		}
		stream.next = func() ([]any, error) { return nil, io.EOF }
		return stream, nil
	}
	headers, err := rows.Columns()
	if err != nil {
		stream.Close()
		return nil, err
	}
	stream.columns = uniqueColumns(headers)
	stream.next = func() ([]any, error) {
		if !rows.Next() {
			if err := rows.Error(); err != nil {
				return nil, err
			}
			return nil, io.EOF
		}
		record, err := rows.Columns()
		if err != nil {
			return nil, err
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
	dec := json.NewDecoder(file)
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
	driverName, dsn, err := sqlDriverAndDSN(source)
	if err != nil {
		return nil, err
	}
	query, err := selectQuery(source)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open(driverName, dsn)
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
	name := source.Name
	if name == "" {
		name = source.Table
	}
	if name == "" {
		name = string(source.Type) + " query"
	}
	stream := &RowStream{Name: name, Meta: sourceMeta(source), columns: uniqueColumns(names),
		closers: []func() error{db.Close, rows.Close}}
	stream.next = func() ([]any, error) {
		if !rows.Next() {
			if err := rows.Err(); err != nil {
				return nil, err
			}
			return nil, io.EOF
		}
		values := make([]any, len(names))
		pointers := make([]any, len(names))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, err
		}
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
