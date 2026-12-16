package automation

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// File is a file found in an inbox folder.
type File struct {
	Path    string
	ModTime time.Time
	// Key identifies this version of the file (modification time and size),
	// so a file replaced with new contents runs again.
	Key string
}

// FileVersionKey is the persisted identity used by both discovery and retry.
func FileVersionKey(info os.FileInfo) string {
	return fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
}

// DefaultPattern matches the file types Datamancer imports.
const DefaultPattern = "*.{csv,tsv,xlsx,xls,json,parquet}"

// MatchPattern reports whether name matches a glob pattern. Besides
// filepath.Match syntax it accepts one {a,b,c} alternation, and matching is
// case-insensitive (exports are often named .CSV). A blank pattern uses DefaultPattern.
func MatchPattern(pattern, name string) (bool, error) {
	if pattern == "" {
		pattern = DefaultPattern
	}
	pattern, name = strings.ToLower(pattern), strings.ToLower(name)
	if open := strings.Index(pattern, "{"); open >= 0 {
		end := strings.Index(pattern[open:], "}")
		if end < 0 {
			return false, fmt.Errorf("pattern %q: unclosed {", pattern)
		}
		prefix, suffix := pattern[:open], pattern[open+end+1:]
		for _, alt := range strings.Split(pattern[open+1:open+end], ",") {
			if ok, err := filepath.Match(prefix+alt+suffix, name); err != nil || ok {
				return ok, err
			}
		}
		return false, nil
	}
	return filepath.Match(pattern, name)
}

// Scan lists the files in folder that match pattern and are not in
// processed (path → Key), oldest first. Files modified within settle of now
// are skipped as possibly still being written.
func Scan(folder, pattern string, processed map[string]string, settle time.Duration, now time.Time) ([]File, error) {
	all, err := List(folder, pattern)
	if err != nil {
		return nil, err
	}
	var fresh []File
	for _, f := range all {
		if processed[f.Path] == f.Key || now.Sub(f.ModTime) < settle {
			continue
		}
		fresh = append(fresh, f)
	}
	return fresh, nil
}

// List returns every file in folder matching pattern, oldest first.
func List(folder, pattern string) ([]File, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	var files []File
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		ok, err := MatchPattern(pattern, e.Name())
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue // removed while scanning, or not a regular file (e.g. a symlink or pipe)
		}
		files = append(files, File{
			Path:    filepath.Join(folder, e.Name()),
			ModTime: info.ModTime(),
			Key:     FileVersionKey(info),
		})
	}
	sort.Slice(files, func(i, j int) bool {
		if !files[i].ModTime.Equal(files[j].ModTime) {
			return files[i].ModTime.Before(files[j].ModTime)
		}
		return files[i].Path < files[j].Path
	})
	return files, nil
}
