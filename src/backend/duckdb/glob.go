package duckdb

import (
	"context"
	"database/sql"
	"fmt"
)

// Glob returns the files read_csv and read_parquet would match for path.
func Glob(ctx context.Context, path string) ([]string, error) {
	db, err := sql.Open("duckdb", "")
	if err != nil {
		return nil, fmt.Errorf("duckdb: glob: %w", err)
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, "SELECT file FROM glob("+quoteLiteral(path)+")")
	if err != nil {
		return nil, fmt.Errorf("duckdb: glob: %w", err)
	}
	defer rows.Close()
	var files []string
	for rows.Next() {
		var file string
		if err := rows.Scan(&file); err != nil {
			return nil, fmt.Errorf("duckdb: glob: %w", err)
		}
		files = append(files, file)
	}
	return files, rows.Err()
}
