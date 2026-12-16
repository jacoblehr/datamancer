// Package sqlident quotes identifiers for the SQLite databases Datamancer
// imports from and exports to.
package sqlident

import "strings"

// Quote double-quotes one identifier, doubling any quote inside it.
func Quote(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// QuoteQualified quotes each dot-separated part of a possibly schema-qualified
// name. Blank parts are dropped.
func QuoteQualified(name string) string {
	parts := strings.Split(name, ".")
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			quoted = append(quoted, Quote(part))
		}
	}
	return strings.Join(quoted, ".")
}
