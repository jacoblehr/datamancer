// Package importer reads raw files into domain.Datasets.
package importer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"refinery/src/backend/domain"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/marcboeker/go-duckdb"
	_ "modernc.org/sqlite"
)

func sqlDriverAndDSN(source domain.DatasetSource) (string, string, error) {
	switch source.Type {
	case domain.DatasetSourceSQLite:
		dsn := source.DSN
		if dsn == "" {
			dsn = source.FilePath
		}
		if dsn == "" {
			return "", "", fmt.Errorf("importer/sqlite: filePath or dsn is required")
		}
		return "sqlite", dsn, nil
	case domain.DatasetSourceMySQL:
		if source.DSN == "" {
			return "", "", fmt.Errorf("importer/mysql: dsn is required")
		}
		return "mysql", source.DSN, nil
	case domain.DatasetSourcePostgres:
		if source.DSN == "" {
			return "", "", fmt.Errorf("importer/postgres: dsn is required")
		}
		return "pgx", source.DSN, nil
	default:
		return "", "", fmt.Errorf("importer: unsupported SQL source %q", source.Type)
	}
}

func validateSelectQuery(q string) error {
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(q)), "select") {
		return errors.New("query must be a SELECT statement")
	}
	return nil
}

func selectQuery(source domain.DatasetSource) (string, error) {
	if source.Query != "" && source.Table != "" {
		return "", fmt.Errorf("importer/%s: specify query or table, not both", source.Type)
	}
	if source.Query != "" {
		if err := validateSelectQuery(source.Query); err != nil {
			return "", fmt.Errorf("importer/%s: %w", source.Type, err)
		}
		return source.Query, nil
	}
	if source.Table == "" {
		return "", fmt.Errorf("importer/%s: table or query is required", source.Type)
	}
	return "SELECT * FROM " + quoteQualifiedIdent(source.Table, identQuote(source.Type)), nil
}

func sourceMeta(source domain.DatasetSource) map[string]string {
	meta := map[string]string{"sourceType": string(source.Type)}
	if source.FilePath != "" {
		meta["filePath"] = source.FilePath
	}
	if source.Table != "" {
		meta["table"] = source.Table
	}
	if source.Query != "" {
		meta["query"] = source.Query
	}
	return meta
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

func quoteLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// ListTables opens a connection to the given SQL source and returns the names
// of all user tables visible to that connection.
func ListTables(ctx context.Context, source domain.DatasetSource) ([]string, error) {
	driver, dsn, err := sqlDriverAndDSN(source)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, fmt.Errorf("importer/%s: open: %w", source.Type, err)
	}
	defer db.Close()

	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("importer/%s: connect: %w", source.Type, err)
	}

	var q string
	switch source.Type {
	case domain.DatasetSourceSQLite:
		q = `SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`
	case domain.DatasetSourceMySQL:
		q = `SHOW TABLES`
	case domain.DatasetSourcePostgres:
		q = `SELECT tablename FROM pg_tables WHERE schemaname NOT IN ('pg_catalog','information_schema') ORDER BY schemaname, tablename`
	default:
		return nil, fmt.Errorf("importer: unsupported SQL source %q", source.Type)
	}

	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("importer/%s: list tables: %w", source.Type, err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tables = append(tables, name)
	}
	return tables, rows.Err()
}
