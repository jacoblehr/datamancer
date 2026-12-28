package duckdb

import (
	"database/sql"
	"fmt"
)

// OpenDB opens a DuckDB database with extension autoinstall and autoload off,
// so DuckDB never fetches or loads an extension on its own. Every DuckDB open
// in the backend goes through it, and there is no setting to turn them back
// on. Both settings are global to the database instance, so they hold for
// every connection in the pool.
func OpenDB(path string) (*sql.DB, error) {
	db, err := sql.Open("duckdb", path)
	if err != nil {
		return nil, err
	}
	for _, stmt := range []string{
		"SET autoinstall_known_extensions = false",
		"SET autoload_known_extensions = false",
	} {
		if _, err := db.Exec(stmt); err != nil {
			db.Close()
			return nil, fmt.Errorf("disable extension autoloading: %w", err)
		}
	}
	return db, nil
}
