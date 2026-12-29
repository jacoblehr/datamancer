// Package pathguard answers which file a path really reaches, so that a write
// can be refused by the file's identity rather than by the spelling of its name.
package pathguard

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// SideFiles lists a SQLite database and the files SQLite keeps beside it,
// under the name given and, if that is a symlink, the file it leads to.
func SideFiles(path string) []string {
	if path == "" || path == ":memory:" {
		return nil
	}
	var files []string
	for _, name := range LinkChain(path) {
		for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
			files = append(files, name+suffix)
		}
	}
	return files
}

// Private reports whether a write to path would go into dataDir, or onto the
// database at dbPath or its side files, whatever name reaches it: a symlink, a
// hard link or other letter case.
func Private(dataDir, dbPath, path string) bool {
	// The path as the system follows it, and as text: writers make their
	// temporary file in filepath.Dir(path), which cancels "link/..".
	return reachesPrivate(dataDir, dbPath, path) || reachesPrivate(dataDir, dbPath, filepath.Clean(path))
}

func reachesPrivate(dataDir, dbPath, path string) bool {
	chain := LinkChain(path)
	info, err := os.Stat(path)
	if err != nil {
		info = nil // a new file
	}
	// The database may itself be a link out of the data folder.
	for _, kept := range SideFiles(dbPath) {
		if info != nil {
			if other, err := os.Stat(kept); err == nil && os.SameFile(info, other) {
				return true
			}
		}
		if slices.ContainsFunc(chain, func(name string) bool {
			return slices.ContainsFunc(LinkChain(kept), func(other string) bool { return SameName(name, other) })
		}) {
			return true
		}
	}
	// The snapshot folder is named too, in case it is a link elsewhere.
	for _, private := range []string{dataDir, filepath.Join(dataDir, "datasets")} {
		if _, inside := Inside(private, chain, info); inside {
			return true
		}
	}
	return false
}

// SQLiteFile is the file the SQLite driver opens for dsn.
func SQLiteFile(dsn string) string {
	path := dsn
	if !strings.HasPrefix(path, "file:") {
		if i := strings.IndexByte(path, '?'); i >= 1 {
			path = path[:i]
		}
		return path
	}
	path = strings.TrimPrefix(path, "file:")
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	if rest, ok := strings.CutPrefix(path, "//"); ok { // empty or localhost authority
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			path = rest[i:]
		}
	}
	if unescaped, err := url.PathUnescape(path); err == nil {
		path = unescaped
	}
	// A Windows drive letter in a file URI starts after its leading slash.
	if len(path) >= 3 && path[0] == '/' && filepath.VolumeName(path[1:]) != "" {
		path = path[1:]
	}
	return filepath.FromSlash(path)
}

// Inside reports whether any name in chain lies in root_, which need not
// exist yet, or whether info (nil for a new file) is a file there under another
// name, which it then returns.
func Inside(dir string, chain []string, info os.FileInfo) (string, bool) {
	raw := dir
	if !filepath.IsAbs(raw) {
		if wd, err := os.Getwd(); err == nil {
			raw = wd + string(os.PathSeparator) + raw
		}
	}
	// The store joins (and so cleans) its paths; the lock does not.
	for _, root := range []string{RealPath(raw, 0), RealPath(filepath.Clean(raw), 0)} {
		rootInfo, rootErr := os.Stat(root)
		for _, name := range chain {
			for {
				if SameName(name, root) {
					return "", true
				}
				if other, err := os.Stat(name); err == nil && rootErr == nil && os.SameFile(other, rootInfo) {
					return "", true
				}
				parent := filepath.Dir(name)
				if parent == name {
					break
				}
				name = parent
			}
		}
		if info == nil {
			continue
		}
		found := ""
		// Unreadable entries are skipped: the run could not replace them either.
		_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			if other, err := os.Stat(path); err == nil && os.SameFile(info, other) {
				found = path
				return filepath.SkipAll
			}
			return nil
		})
		if found != "" {
			return found, true
		}
	}
	return "", false
}

// RealPath resolves the symlinks in an absolute path as far as it exists, also
// through links whose target has not been created yet.
func RealPath(path string, depth int) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	trimmed := strings.TrimRightFunc(path, func(r rune) bool { return r < 128 && os.IsPathSeparator(uint8(r)) })
	dir, base := filepath.Split(trimmed)
	if dir == "" || base == "" || depth > 255 {
		return path
	}
	parent := RealPath(dir, depth+1)
	name := filepath.Join(parent, base)
	target, err := os.Readlink(name)
	if err != nil {
		return name
	}
	if !filepath.IsAbs(target) {
		target = parent + string(os.PathSeparator) + target
	}
	return RealPath(target, depth+1)
}

// LinkChain lists the names path goes through: itself, then each symlink target,
// ending with the file a write would reach, whether or not it exists yet.
// Directories are resolved as the operating system would.
func LinkChain(path string) []string {
	var names []string
	for range 40 {
		if !filepath.IsAbs(path) {
			if wd, err := os.Getwd(); err == nil {
				path = wd + string(os.PathSeparator) + path // not Join: it would cancel "link/.."
			}
		}
		dir, base := filepath.Split(path)
		dir = RealPath(dir, 0)
		name := filepath.Join(dir, base)
		names = append(names, name)
		target, err := os.Readlink(name)
		if err != nil {
			break
		}
		if !filepath.IsAbs(target) {
			target = dir + string(os.PathSeparator) + target
		}
		path = target
	}
	return names
}

// SameName compares two LinkChain names.
// ponytail: assumes macOS and Windows volumes ignore letter case, the default;
// probe the filesystem if case-sensitive volumes there matter.
func SameName(a, b string) bool {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
