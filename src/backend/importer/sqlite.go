package importer

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"datamancer/src/backend/domain"

	"modernc.org/sqlite"
)

// sqliteImportURI constructs the options, rather than passing caller-supplied
// connection options to the driver (which can run PRAGMAs during open).
func sqliteImportURI(source domain.DatasetSource) (string, error) {
	if source.Type != domain.DatasetSourceSQLite {
		return "", fmt.Errorf("importer: unsupported SQL source %q", source.Type)
	}
	path := source.FilePath
	if source.DSN != "" {
		path = source.DSN
		if strings.HasPrefix(path, "file:") {
			u, err := url.Parse(path)
			if err != nil || u.Fragment != "" || u.User != nil || (u.Host != "" && !strings.EqualFold(u.Host, "localhost")) {
				return "", fmt.Errorf("importer/sqlite: choose a local SQLite file")
			}
			if u.RawQuery != "" && u.RawQuery != "mode=ro" {
				return "", fmt.Errorf("importer/sqlite: connection options are not supported for imports")
			}
			path = u.Path
			if u.Opaque != "" {
				path, err = url.PathUnescape(u.Opaque)
				if err != nil {
					return "", fmt.Errorf("importer/sqlite: invalid file path")
				}
			}
			path = filepath.FromSlash(path)
			// A Windows drive letter in a file URI starts after its leading slash.
			if len(path) >= 3 && path[0] == filepath.Separator && filepath.VolumeName(path[1:]) != "" {
				path = path[1:]
			}
		}
	}
	if path == "" || path == ":memory:" || strings.ContainsRune(path, 0) {
		return "", fmt.Errorf("importer/sqlite: choose an existing SQLite file")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	uriPath := filepath.ToSlash(absolute)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	u := url.URL{Scheme: "file", Path: uriPath, RawQuery: "mode=ro&_pragma=trusted_schema%3DOFF"}
	return u.String(), nil
}

// Authorize reads at the engine, not just in query text. This also denies
// writes to temporary objects, attachments, PRAGMAs and extension loading.
func sqliteImportAuthorizer(action sqlite.AuthorizerActionCode, _, function, database, _ string) sqlite.AuthorizerReturnCode {
	switch action {
	case sqlite.AuthSelect, sqlite.AuthRecursive:
		return sqlite.AuthorizerOK
	case sqlite.AuthRead:
		if database == "main" || database == "" {
			return sqlite.AuthorizerOK
		}
	case sqlite.AuthFunction:
		switch strings.ToLower(function) {
		case "load_extension", "readfile", "writefile":
		default:
			return sqlite.AuthorizerOK
		}
	}
	return sqlite.AuthorizerDeny
}

type sqliteImportConnector struct{ driver.Connector }

func (c sqliteImportConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	authorizer, ok := conn.(sqlite.AuthorizerRegisterer)
	if !ok {
		_ = conn.Close()
		return nil, fmt.Errorf("importer/sqlite: read-only query authorizer is unavailable")
	}
	if err := authorizer.RegisterAuthorizer(sqliteImportAuthorizer); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("importer/sqlite: could not install read-only query authorizer: %w", err)
	}
	return conn, nil
}

func openSQLiteImport(source domain.DatasetSource) (*sql.DB, error) {
	dsn, err := sqliteImportURI(source)
	if err != nil {
		return nil, err
	}
	connector, err := sqlite.NewConnector(dsn)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(sqliteImportConnector{connector}), nil
}
