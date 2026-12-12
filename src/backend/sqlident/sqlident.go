// Package sqlident quotes identifiers for the external SQL databases (SQLite,
// MySQL, Postgres) that Refinery imports from and exports to.
package sqlident

import (
	"strings"

	"refinery/src/backend/domain"
)

// QuoteChar is the identifier quote of a database kind: a backtick for MySQL,
// a double quote for everything else.
func QuoteChar(kind domain.DatasetSourceKind) string {
	if kind == domain.DatasetSourceMySQL {
		return "`"
	}
	return `"`
}

// Quote quotes one identifier, doubling any quote character inside it.
func Quote(name, quote string) string {
	return quote + strings.ReplaceAll(name, quote, quote+quote) + quote
}

// QuoteQualified quotes each dot-separated part of a possibly schema-qualified
// name. Blank parts are dropped.
func QuoteQualified(name, quote string) string {
	parts := strings.Split(name, ".")
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			quoted = append(quoted, Quote(part, quote))
		}
	}
	return strings.Join(quoted, ".")
}
