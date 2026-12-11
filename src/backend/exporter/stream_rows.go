package exporter

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"

	duckdbdriver "github.com/marcboeker/go-duckdb"
	"github.com/xuri/excelize/v2"
)

// StreamRows consumes one SQL row at a time. The caller owns rows and writer;
// CSV preserves existing Go formatting, while XLSX uses Excelize's spillable
// streaming writer instead of accumulating worksheet cells in memory.
func StreamRows(ctx context.Context, rows *sql.Rows, format string, output io.Writer) error {
	columns, err := rows.Columns()
	if err != nil {
		return err
	}
	var write func(int, []any) error
	var finish func() error
	if format == ".csv" {
		writer := csv.NewWriter(output)
		if err := writer.Write(columns); err != nil {
			return err
		}
		write = func(_ int, values []any) error {
			record := make([]string, len(values))
			for i, value := range values {
				if value != nil {
					record[i] = fmt.Sprint(value)
				}
			}
			return writer.Write(record)
		}
		finish = func() error { writer.Flush(); return writer.Error() }
	} else if format == ".xlsx" {
		file := excelize.NewFile()
		defer file.Close()
		writer, err := file.NewStreamWriter("Sheet1")
		if err != nil {
			return err
		}
		header := make([]any, len(columns))
		for i, column := range columns {
			header[i] = column
		}
		if err := writer.SetRow("A1", header); err != nil {
			return err
		}
		write = func(index int, values []any) error {
			if index > 1_048_576 {
				return fmt.Errorf("XLSX worksheet row limit exceeded")
			}
			cell, err := excelize.CoordinatesToCellName(1, index)
			if err != nil {
				return err
			}
			return writer.SetRow(cell, values)
		}
		finish = func() error {
			if err := writer.Flush(); err != nil {
				return err
			}
			return file.Write(output)
		}
	} else {
		return fmt.Errorf("unsupported streaming format %q", format)
	}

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
			// fmt.Sprint of a Decimal value prints its raw struct; CSV keeps the
			// exact decimal text, XLSX gets a numeric cell.
			if decimal, ok := value.(duckdbdriver.Decimal); ok {
				if format == ".csv" {
					values[i] = decimal.String()
				} else {
					values[i] = decimal.Float64()
				}
				continue
			}
			if bytes, ok := value.([]byte); ok {
				var decoded any
				if json.Unmarshal(bytes, &decoded) == nil {
					values[i] = decoded
				} else {
					values[i] = string(bytes)
				}
			}
		}
		if err := write(index, values); err != nil {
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
	return finish()
}
