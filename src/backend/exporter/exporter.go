// Package exporter writes Datasets to files and database tables.
package exporter

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"refinery/src/backend/domain"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/marcboeker/go-duckdb"
	"github.com/xuri/excelize/v2"
	_ "modernc.org/sqlite"
)

// Export writes ds to outputPath. Format is inferred from the file extension.
func Export(ds *domain.Dataset, outputPath string) error {
	return ExportSource(context.Background(), ds, domain.DatasetSource{
		Type:     domain.DatasetSourceFile,
		FilePath: outputPath,
	})
}

// ExportSource writes ds to a structured external target.
func ExportSource(ctx context.Context, ds *domain.Dataset, target domain.DatasetSource) error {
	if target.Type == "" {
		target.Type = domain.DatasetSourceFile
	}
	switch target.Type {
	case domain.DatasetSourceFile:
		return exportFile(ctx, ds, target.FilePath)
	case domain.DatasetSourceParquet:
		return exportParquet(ctx, ds, target.FilePath)
	case domain.DatasetSourceSQLite, domain.DatasetSourceMySQL, domain.DatasetSourcePostgres:
		return exportSQL(ctx, ds, target)
	default:
		return fmt.Errorf("exporter: unsupported dataset target %q", target.Type)
	}
}

func exportFile(ctx context.Context, ds *domain.Dataset, outputPath string) error {
	ext := strings.ToLower(filepath.Ext(outputPath))
	switch ext {
	case ".csv":
		return exportCSV(ds, outputPath)
	case ".xlsx":
		return exportXLSX(ds, outputPath)
	case ".parquet":
		return exportParquet(ctx, ds, outputPath)
	default:
		return fmt.Errorf("exporter: unsupported format %q", ext)
	}
}

func exportCSV(ds *domain.Dataset, outputPath string) error {
	f, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("exporter/csv: create %q: %w", outputPath, err)
	}
	defer f.Close()

	w := csv.NewWriter(f)
	defer w.Flush()

	// Write header
	headers := make([]string, len(ds.Columns))
	for i, c := range ds.Columns {
		headers[i] = c.Name
	}
	if err := w.Write(headers); err != nil {
		return err
	}

	// Write rows
	for _, row := range ds.Rows {
		record := make([]string, len(headers))
		for i, h := range headers {
			if v := row[h]; v != nil {
				record[i] = fmt.Sprint(v)
			}
		}
		if err := w.Write(record); err != nil {
			return err
		}
	}
	return w.Error()
}

func exportXLSX(ds *domain.Dataset, outputPath string) error {
	f := excelize.NewFile()
	defer f.Close()

	sheet := "Sheet1"
	if ds.Name != "" {
		sheet = ds.Name
	}
	f.SetSheetName("Sheet1", sheet)

	headers := make([]string, len(ds.Columns))
	for i, c := range ds.Columns {
		headers[i] = c.Name
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		f.SetCellStr(sheet, cell, c.Name)
	}

	for rowIdx, row := range ds.Rows {
		for colIdx, h := range headers {
			cell, _ := excelize.CoordinatesToCellName(colIdx+1, rowIdx+2)
			if v := row[h]; v != nil {
				f.SetCellValue(sheet, cell, v)
			}
		}
	}

	return f.SaveAs(outputPath)
}

func exportParquet(ctx context.Context, ds *domain.Dataset, outputPath string) error {
	if outputPath == "" {
		return fmt.Errorf("exporter/parquet: filePath is required")
	}
	db, err := openSQLTarget(domain.DatasetSource{Type: domain.DatasetSourceParquet})
	if err != nil {
		return err
	}
	defer db.Close()

	table := "export_dataset"
	if err := replaceSQLTable(ctx, db, domain.DatasetSourceParquet, table, ds); err != nil {
		return fmt.Errorf("exporter/parquet: stage table: %w", err)
	}
	q := fmt.Sprintf(`COPY %s TO %s (FORMAT PARQUET)`,
		quoteQualifiedIdent(table, `"`), quoteLiteral(outputPath))
	if _, err := db.ExecContext(ctx, q); err != nil {
		return fmt.Errorf("exporter/parquet: copy: %w", err)
	}
	return nil
}

func exportSQL(ctx context.Context, ds *domain.Dataset, target domain.DatasetSource) error {
	if target.Table == "" {
		return fmt.Errorf("exporter/%s: table is required", target.Type)
	}
	db, err := openSQLTarget(target)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := replaceSQLTable(ctx, db, target.Type, target.Table, ds); err != nil {
		return fmt.Errorf("exporter/%s: replace table: %w", target.Type, err)
	}
	return nil
}

func openSQLTarget(target domain.DatasetSource) (*sql.DB, error) {
	switch target.Type {
	case domain.DatasetSourceParquet:
		return sql.Open("duckdb", "")
	case domain.DatasetSourceSQLite:
		dsn := target.DSN
		if dsn == "" {
			dsn = target.FilePath
		}
		if dsn == "" {
			return nil, fmt.Errorf("exporter/sqlite: filePath or dsn is required")
		}
		return sql.Open("sqlite", dsn)
	case domain.DatasetSourceMySQL:
		if target.DSN == "" {
			return nil, fmt.Errorf("exporter/mysql: dsn is required")
		}
		return sql.Open("mysql", target.DSN)
	case domain.DatasetSourcePostgres:
		if target.DSN == "" {
			return nil, fmt.Errorf("exporter/postgres: dsn is required")
		}
		return sql.Open("pgx", target.DSN)
	default:
		return nil, fmt.Errorf("exporter: unsupported SQL target %q", target.Type)
	}
}

func replaceSQLTable(ctx context.Context, db *sql.DB, kind domain.DatasetSourceKind, table string, ds *domain.Dataset) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	q := identQuote(kind)
	quotedTable := quoteQualifiedIdent(table, q)
	if _, err := tx.ExecContext(ctx, "DROP TABLE IF EXISTS "+quotedTable); err != nil {
		return err
	}

	colDefs := make([]string, 0, len(ds.Columns))
	for _, col := range ds.Columns {
		colDefs = append(colDefs, quoteIdent(col.Name, q)+" "+columnSQLType(kind, col.Type))
	}
	if len(colDefs) == 0 {
		return fmt.Errorf("dataset has no columns")
	}
	if _, err := tx.ExecContext(ctx,
		fmt.Sprintf("CREATE TABLE %s (%s)", quotedTable, strings.Join(colDefs, ", "))); err != nil {
		return err
	}

	placeholders := make([]string, len(ds.Columns))
	colNames := make([]string, len(ds.Columns))
	for i, col := range ds.Columns {
		placeholders[i] = placeholder(kind, i+1)
		colNames[i] = quoteIdent(col.Name, q)
	}
	insertSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)",
		quotedTable, strings.Join(colNames, ", "), strings.Join(placeholders, ", "))

	for _, row := range ds.Rows {
		args := make([]interface{}, len(ds.Columns))
		for i, col := range ds.Columns {
			args[i] = row[col.Name]
		}
		if _, err := tx.ExecContext(ctx, insertSQL, args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func columnSQLType(kind domain.DatasetSourceKind, typ domain.ColumnType) string {
	switch kind {
	case domain.DatasetSourceMySQL:
		switch typ {
		case domain.ColumnTypeInteger:
			return "BIGINT"
		case domain.ColumnTypeFloat:
			return "DOUBLE"
		case domain.ColumnTypeBoolean:
			return "BOOLEAN"
		case domain.ColumnTypeDate:
			return "DATETIME"
		case domain.ColumnTypeJSON:
			return "JSON"
		default:
			return "TEXT"
		}
	case domain.DatasetSourcePostgres:
		switch typ {
		case domain.ColumnTypeInteger:
			return "BIGINT"
		case domain.ColumnTypeFloat:
			return "DOUBLE PRECISION"
		case domain.ColumnTypeBoolean:
			return "BOOLEAN"
		case domain.ColumnTypeDate:
			return "TIMESTAMP"
		case domain.ColumnTypeJSON:
			return "JSONB"
		default:
			return "TEXT"
		}
	default:
		switch typ {
		case domain.ColumnTypeInteger:
			return "BIGINT"
		case domain.ColumnTypeFloat:
			return "DOUBLE"
		case domain.ColumnTypeBoolean:
			return "BOOLEAN"
		case domain.ColumnTypeDate:
			return "TIMESTAMP"
		case domain.ColumnTypeJSON:
			return "JSON"
		default:
			return "TEXT"
		}
	}
}

func placeholder(kind domain.DatasetSourceKind, n int) string {
	if kind == domain.DatasetSourcePostgres {
		return fmt.Sprintf("$%d", n)
	}
	return "?"
}

func identQuote(kind domain.DatasetSourceKind) string {
	if kind == domain.DatasetSourceMySQL {
		return "`"
	}
	return `"`
}

func quoteQualifiedIdent(name, quote string) string {
	parts := strings.Split(name, ".")
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		quoted = append(quoted, quote+strings.ReplaceAll(part, quote, quote+quote)+quote)
	}
	return strings.Join(quoted, ".")
}

func quoteIdent(name, quote string) string {
	return quote + strings.ReplaceAll(name, quote, quote+quote) + quote
}

func quoteLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
