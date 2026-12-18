package exporter

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	duckdbdriver "github.com/marcboeker/go-duckdb"

	"datamancer/src/backend/dbvalue"

	"github.com/xuri/excelize/v2"
)

// rowSink receives streamed rows. write gets the 1-based worksheet row number;
// finish completes the output; close releases resources and is always called.
type rowSink struct {
	write  func(index int, values []any) error
	finish func() error
	close  func()
}

func newCSVSink(columns []string, output io.Writer) (*rowSink, error) {
	writer := csv.NewWriter(output)
	if err := writer.Write(columns); err != nil {
		return nil, err
	}
	return &rowSink{
		write: func(_ int, values []any) error {
			record := make([]string, len(values))
			for i, value := range values {
				if value != nil {
					record[i] = fmt.Sprint(value)
				}
			}
			return writer.Write(record)
		},
		finish: func() error { writer.Flush(); return writer.Error() },
		close:  func() {},
	}, nil
}

func newXLSXSink(columns []string, output io.Writer) (*rowSink, error) {
	file := excelize.NewFile()
	writer, err := file.NewStreamWriter("Sheet1")
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	header := make([]any, len(columns))
	for i, column := range columns {
		header[i] = column
	}
	if err := writer.SetRow("A1", header); err != nil {
		_ = file.Close()
		return nil, err
	}
	return &rowSink{
		write: func(index int, values []any) error {
			if index > 1_048_576 {
				return fmt.Errorf("XLSX worksheet row limit exceeded")
			}
			cell, err := excelize.CoordinatesToCellName(1, index)
			if err != nil {
				return err
			}
			return writer.SetRow(cell, values)
		},
		finish: func() error {
			if err := writer.Flush(); err != nil {
				return err
			}
			return file.Write(output)
		},
		close: func() { _ = file.Close() },
	}, nil
}

// exportCell converts a scanned driver value for output. fmt.Sprint of a
// Decimal prints its raw struct, so CSV keeps the exact decimal text and XLSX
// gets a numeric cell. JSON objects and arrays stay JSON text (formatting a Go
// map would print "map[k:1]"); JSON scalars become plain cells; other bytes are text.
func exportCell(value any, format string) any {
	switch v := value.(type) {
	case duckdbdriver.Decimal:
		if format == ".csv" {
			return dbvalue.DecimalText(v)
		}
		return v.Float64()
	case map[string]any, []any:
		// The DuckDB driver returns JSON-typed columns already decoded.
		if compact, err := json.Marshal(v); err == nil {
			return string(compact)
		}
		return fmt.Sprint(v)
	case []byte:
		var decoded any
		if json.Unmarshal(v, &decoded) != nil {
			return string(v)
		}
		switch decoded.(type) {
		case map[string]any, []any:
			if compact, err := json.Marshal(decoded); err == nil {
				return string(compact)
			}
			return string(v)
		}
		return decoded
	}
	return value
}

// csvTime renders date and time values as ISO text for CSV (fmt.Sprint of a
// time.Time would print "2024-01-31 00:00:00 +0000 UTC"): DATE 2024-01-31,
// TIME 14:30:00, TIMESTAMP 2024-01-31 14:30:00[.ffffff], and a time-zone
// aware timestamp in UTC with a Z.
func csvTime(value any, dbType string) any {
	t, ok := value.(time.Time)
	if !ok {
		return value
	}
	switch {
	case dbType == "DATE":
		return t.Format("2006-01-02")
	case strings.HasPrefix(dbType, "TIME") && !strings.HasPrefix(dbType, "TIMESTAMP"):
		return t.Format("15:04:05.999999")
	case strings.Contains(dbType, "TZ") || strings.Contains(dbType, "TIME ZONE"):
		return t.UTC().Format("2006-01-02 15:04:05.999999Z")
	}
	return t.Format("2006-01-02 15:04:05.999999")
}

// StreamRows consumes one SQL row at a time. The caller owns rows and writer;
// CSV preserves existing Go formatting, while XLSX uses Excelize's spillable
// streaming writer instead of accumulating worksheet cells in memory.
func StreamRows(ctx context.Context, rows *sql.Rows, format string, output io.Writer) error {
	columns, err := rows.Columns()
	if err != nil {
		return err
	}
	columnTypes, err := rows.ColumnTypes()
	if err != nil {
		return err
	}
	dbTypes := make([]string, len(columnTypes))
	for i, c := range columnTypes {
		dbTypes[i] = strings.ToUpper(c.DatabaseTypeName())
	}
	var sink *rowSink
	switch format {
	case ".csv":
		sink, err = newCSVSink(columns, output)
	case ".xlsx":
		sink, err = newXLSXSink(columns, output)
	default:
		return fmt.Errorf("unsupported streaming format %q", format)
	}
	if err != nil {
		return err
	}
	defer sink.close()

	index := 2
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return err
		}
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return err
		}
		for i, value := range values {
			values[i] = exportCell(value, format)
			if format == ".csv" {
				values[i] = csvTime(values[i], dbTypes[i])
			}
		}
		if err := sink.write(index, values); err != nil {
			return err
		}
		index++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return sink.finish()
}
