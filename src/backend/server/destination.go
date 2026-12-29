package server

import (
	"errors"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/exporter"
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
		dsn, err := exporter.SQLiteDSN(target)
		if err != nil {
			return err
		}
		file := pathguard.SQLiteFile(dsn)
		if file == "" || file == ":memory:" {
			return nil
		}
		// The name the driver is given, then what SQLite keeps beside it.
		for _, name := range append([]string{file}, pathguard.SideFiles(file)...) {
			if err := s.checkDestination(name); err != nil {
				return err
			}
		}
	}
	return nil
}
