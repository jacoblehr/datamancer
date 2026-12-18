// Package importer reads raw files into domain.Datasets.
package importer

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/sqlident"

	_ "github.com/marcboeker/go-duckdb"
)

// validateSelectQuery gives a clear early error; the connection authorizer
// (openSQLiteImport) is what actually prevents writes.
func validateSelectQuery(q string) error {
	lower := strings.ToLower(strings.TrimSpace(q))
	if !strings.HasPrefix(lower, "select") && !strings.HasPrefix(lower, "with") {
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
	return "SELECT * FROM " + sqlident.QuoteQualified(source.Table), nil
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

// ListTables opens a connection to the given SQL source and returns the names
// of all user tables visible to that connection.
func ListTables(ctx context.Context, source domain.DatasetSource) ([]string, error) {
	db, err := openSQLiteImport(source)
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
