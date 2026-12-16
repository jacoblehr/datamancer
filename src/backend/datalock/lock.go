// Package datalock grants a single Datamancer backend write access to a data directory.
package datalock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// FileName is reserved for the writer lock and is not part of a backup.
const FileName = ".datamancer-writer.lock"

var ErrInUse = errors.New("data directory is already in use")

// Acquire takes a nonblocking, exclusive OS lock. Keep the returned file open
// until all work in the directory has stopped. Close releases the lock, and
// process exit (including a crash) releases it as well. Never delete the file:
// another process could still be holding or trying to lock that same inode.
func Acquire(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	file, err := os.OpenFile(filepath.Join(dir, FileName), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf("open writer lock for %q: %w", dir, err)
	}
	if err := tryLock(file); err != nil {
		_ = file.Close()
		if errors.Is(err, ErrInUse) {
			return nil, fmt.Errorf("%w: %q; close the other Datamancer window or stop its backend command, then retry, or use a different data directory", ErrInUse, dir)
		}
		return nil, fmt.Errorf("lock data directory %q: %w", dir, err)
	}
	return file, nil
}
