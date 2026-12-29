package server

import (
	"errors"
	"net/url"
	"slices"
	"strings"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/pathguard"
)

var errDestinationPrivate = errors.New("export destination must be outside Datamancer’s private data folder")

// checkDestination refuses a path an export must never write.
func (s *Server) checkDestination(path string) error {
	if pathguard.Private(s.store.Dir(), s.store.DBPath(), path) {
		return errDestinationPrivate
	}
	return nil
}

// checkTarget applies checkDestination to the files an export to target writes.
// Database targets other than SQLite write no local file.
func (s *Server) checkTarget(target domain.DatasetSource) error {
	switch target.Type {
	case domain.DatasetSourceFile, domain.DatasetSourceParquet:
		return s.checkDestination(target.FilePath)
	case domain.DatasetSourceSQLite:
		if err := checkSQLiteDSN(target.DSN); err != nil {
			return err
		}
		file := pathguard.SQLiteFile(&target)
		if file == "" || file == ":memory:" {
			return nil
		}
		for _, name := range pathguard.SideFiles(file) {
			if err := s.checkDestination(name); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkSQLiteDSN refuses a DSN whose file cannot be told for certain, or whose
// options could reach another file. The driver runs each _pragma as SQL, several
// statements included, so one could ATTACH the app database.
func checkSQLiteDSN(dsn string) error {
	if i := strings.IndexByte(dsn, '?'); i >= 0 {
		options, err := url.ParseQuery(dsn[i+1:])
		if err != nil {
			return errors.New("SQLite DSN options cannot be read")
		}
		if slices.ContainsFunc(options["_pragma"], func(pragma string) bool { return strings.Contains(pragma, ";") }) {
			return errors.New("a SQLite DSN _pragma must be a single statement, without “;”")
		}
	}
	if strings.HasPrefix(dsn, "file:") {
		// SQLite ends the name at %00 and keeps an invalid escape as written.
		if decoded, err := url.PathUnescape(dsn); err != nil || strings.ContainsRune(decoded, 0) {
			return errors.New("SQLite DSN has an invalid percent escape")
		}
	}
	return nil
}
