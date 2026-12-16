package importer

import (
	"testing"

	"datamancer/src/backend/domain"
)

func TestSelectQuery_Validation(t *testing.T) {
	cases := []struct {
		query string
		valid bool
	}{
		{"SELECT * FROM t", true},
		{"select id from t", true},
		{"  SELECT id FROM t", true}, // leading whitespace
		{"INSERT INTO t VALUES (1)", false},
		{"DROP TABLE t", false},
		{"UPDATE t SET a=1", false},
		{"DELETE FROM t", false},
		{"CREATE TABLE t (id int)", false},
	}
	for _, c := range cases {
		src := domain.DatasetSource{Type: domain.DatasetSourceSQLite, Query: c.query}
		_, err := selectQuery(src)
		if c.valid && err != nil {
			t.Errorf("query %q should be valid, got error: %v", c.query, err)
		}
		if !c.valid && err == nil {
			t.Errorf("query %q should be rejected, got no error", c.query)
		}
	}
}
