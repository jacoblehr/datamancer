package duckdb

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"datamancer/src/backend/domain"
)

// SQL steps run user-written SQL in an isolated DuckDB:
//
//  1. A new sandbox database file is created in this store's private temp
//     directory, and the input snapshot is copied into its table "input".
//  2. External access (files, COPY, ATTACH, extensions) is disabled and the
//     configuration locked.
//  3. The user's single SELECT runs into the table "result"; the sandbox is
//     closed.
//  4. The main engine attaches the sandbox file read-only, so the result can
//     be snapshotted like any other relation, then detaches and deletes it.
//
// The user's SQL can therefore read only the input and cannot touch files,
// other databases or the application's own tables.

// DatasetResolver returns a dataset's metadata by ID (for join/union).
type DatasetResolver func(id string) (*domain.Dataset, error)

// TransformRelation returns a query for spec's result over input, plus a
// cleanup to call once the query is no longer needed.
func (s *Store) TransformRelation(ctx context.Context, input *domain.Dataset, spec domain.TransformSpec, resolve DatasetResolver) (string, func(), error) {
	switch spec.Op {
	case domain.OpSQL:
		query, _ := spec.Params["query"].(string)
		return s.sqlStepRelation(ctx, input.SnapshotPath, input.Columns, query)
	case domain.OpJoin, domain.OpUnion:
		id, _ := spec.Params["dataset"].(string)
		if id == "" {
			return "", nil, fmt.Errorf("%s: params.dataset is required", spec.Op)
		}
		if resolve == nil {
			return "", nil, fmt.Errorf("%s: no dataset resolver", spec.Op)
		}
		right, err := resolve(id)
		if err != nil {
			return "", nil, fmt.Errorf("%s: %w", spec.Op, err)
		}
		if right.SnapshotPath == "" {
			return "", nil, fmt.Errorf("%s: dataset %q has no snapshot", spec.Op, id)
		}
		query, err := combineSQL(input, right, spec)
		if err != nil {
			return "", nil, err
		}
		if spec.Op == domain.OpJoin {
			if err := s.checkJoinReference(ctx, right, spec); err != nil {
				return "", nil, err
			}
		}
		return query, func() {}, nil
	}
	columns := input.Columns
	if input.Meta != nil && input.Meta["sourceOrdinal"] == "true" {
		columns = append(append([]domain.Column(nil), columns...), domain.Column{Name: SourceOrdinalColumn, Type: domain.ColumnTypeInteger})
	}
	query, err := transformSQL(input.SnapshotPath, columns, spec, input.RowCount, input.Meta != nil && input.Meta["sourceOrdinal"] == "true")
	return query, func() {}, err
}

// CheckSQLStep validates a SQL step's query: one SELECT (or WITH … SELECT)
// statement; a single trailing semicolon is allowed.
func CheckSQLStep(query string) (string, error) {
	q := strings.TrimSpace(query)
	q = strings.TrimSpace(strings.TrimSuffix(q, ";"))
	if q == "" {
		return "", fmt.Errorf("sql step: query is required")
	}
	lower := strings.ToLower(q)
	if !strings.HasPrefix(lower, "select") && !strings.HasPrefix(lower, "with") {
		return "", fmt.Errorf("sql step: query must be a SELECT statement")
	}
	if strings.Contains(q, ";") {
		return "", fmt.Errorf("sql step: query must be a single statement")
	}
	if regexp.MustCompile(`(?i)(^|[^a-z0-9_])("` + regexp.QuoteMeta(SourceOrdinalColumn) + `"|` + regexp.QuoteMeta(SourceOrdinalColumn) + `)([^a-z0-9_]|$)`).MatchString(maskSQLNonIdentifiers(q)) {
		return "", fmt.Errorf("sql step: %s is reserved and cannot be referenced", SourceOrdinalColumn)
	}
	return q, nil
}

// maskSQLNonIdentifiers removes SQL string literals and comments while leaving
// bare and double-quoted identifiers available to the reserved-name check.
func maskSQLNonIdentifiers(sqlText string) string {
	var out strings.Builder
	for i := 0; i < len(sqlText); {
		switch {
		case sqlText[i] == '\'' :
			out.WriteByte(' ')
			i++
			for i < len(sqlText) {
				if sqlText[i] == '\'' {
					out.WriteByte(' ')
					i++
					if i < len(sqlText) && sqlText[i] == '\'' {
						out.WriteByte(' ')
						i++
						continue
					}
					break
				}
				out.WriteByte(' ')
				i++
			}
		case sqlText[i] == '-' && i+1 < len(sqlText) && sqlText[i+1] == '-':
			for i < len(sqlText) && sqlText[i] != '\n' {
				out.WriteByte(' ')
				i++
			}
		case sqlText[i] == '/' && i+1 < len(sqlText) && sqlText[i+1] == '*':
			out.WriteString("  ")
			i += 2
			for i < len(sqlText) {
				if i+1 < len(sqlText) && sqlText[i] == '*' && sqlText[i+1] == '/' {
					out.WriteString("  ")
					i += 2
					break
				}
				out.WriteByte(' ')
				i++
			}
		case sqlText[i] == '$':
			if end := dollarQuoteEnd(sqlText, i); end > i {
				out.WriteString(strings.Repeat(" ", end-i))
				i = end
				continue
			}
			out.WriteByte(sqlText[i])
			i++
		default:
			out.WriteByte(sqlText[i])
			i++
		}
	}
	return out.String()
}

func dollarQuoteEnd(sqlText string, start int) int {
	endTag := strings.IndexByte(sqlText[start+1:], '$')
	if endTag < 0 {
		return 0
	}
	endTag += start + 1
	for i := start + 1; i < endTag; i++ {
		c := sqlText[i]
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return 0
		}
	}
	tag := sqlText[start : endTag+1]
	close := strings.Index(sqlText[endTag+1:], tag)
	if close < 0 {
		return 0
	}
	return endTag + 1 + close + len(tag)
}

func (s *Store) sqlStepRelation(ctx context.Context, inputPath string, inputColumns []domain.Column, query string) (string, func(), error) {
	q, err := CheckSQLStep(query)
	if err != nil {
		return "", nil, err
	}
	id := strings.ReplaceAll(uuid.New().String(), "-", "_")
	dir := filepath.Join(s.tempDir, "sqlstep_"+id)
	if err := os.MkdirAll(filepath.Join(dir, "spill"), 0700); err != nil {
		return "", nil, err
	}
	file := filepath.Join(dir, "sandbox.duckdb")
	alias := "sqlstep_" + id
	attached := false
	cleanup := func() {
		if attached {
			_ = s.ExecSQL(context.Background(), "DETACH "+quoteIdent(alias))
		}
		_ = os.RemoveAll(dir)
	}
	if err := runSandbox(ctx, s.budget, file, filepath.Join(dir, "spill"), inputPath, inputColumns, q); err != nil {
		cleanup()
		return "", nil, err
	}
	if err := s.ExecSQL(ctx, "ATTACH "+quoteLiteral(file)+" AS "+quoteIdent(alias)+" (READ_ONLY)"); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("sql step: %w", err)
	}
	attached = true
	return "SELECT * FROM " + quoteIdent(alias) + ".result", cleanup, nil
}

func runSandbox(ctx context.Context, budget Budget, file, spill, inputPath string, inputColumns []domain.Column, query string) error {
	db, err := sql.Open("duckdb", file)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	setup := append(budget.settings(spill),
		"SET autoinstall_known_extensions = false",
		"SET autoload_known_extensions = false",
		"CREATE TABLE input AS "+publicProjection(SnapshotSource(inputPath), inputColumns),
		"SET enable_external_access = false",
		"SET lock_configuration = true",
	)
	for _, stmt := range setup {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("sql step sandbox: %w", err)
		}
	}
	if _, err := db.ExecContext(ctx, "CREATE TABLE result AS "+query); err != nil {
		return fmt.Errorf("sql step: %w", err)
	}
	return db.Close()
}
