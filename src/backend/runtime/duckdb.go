package runtime

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"refinery/src/backend/domain"
	"refinery/src/backend/duckdb"
)

// DuckDBAdapter executes sql_transform nodes via DuckDB.
// It satisfies the RuntimeAdapter interface.
type DuckDBAdapter struct {
	store *duckdb.Store
}

// NewDuckDBAdapter creates a DuckDBAdapter backed by the given store.
func NewDuckDBAdapter(store *duckdb.Store) *DuckDBAdapter {
	return &DuckDBAdapter{store: store}
}

// Kind returns "duckdb".
func (d *DuckDBAdapter) Kind() string { return "duckdb" }

// Validate checks that the SQLTransformSpec contains a non-empty SELECT statement.
func (d *DuckDBAdapter) Validate(_ context.Context, req *ValidationRequest) (*ValidationResult, error) {
	spec, err := parseSQLSpec(req.Node)
	if err != nil {
		return &ValidationResult{Valid: false, Errors: []string{err.Error()}}, nil
	}

	if err := checkSelectSQL(spec.SQL); err != nil {
		return &ValidationResult{Valid: false, Errors: []string{err.Error()}}, nil
	}
	return &ValidationResult{Valid: true}, nil
}

// Plan computes a stable cache key from the SQL and upstream cache keys.
func (d *DuckDBAdapter) Plan(_ context.Context, req *PlanRequest) (*RuntimePlan, error) {
	spec, err := parseSQLSpec(req.Node)
	if err != nil {
		return nil, fmt.Errorf("duckdb plan: %w", err)
	}

	h := sha256.New()
	h.Write([]byte(spec.SQL))
	for _, id := range spec.InputArtifactIDs {
		h.Write([]byte(id))
	}
	for _, k := range req.UpstreamCacheKeys {
		h.Write([]byte(k))
	}
	return &RuntimePlan{CacheKey: fmt.Sprintf("duckdb-%x", h.Sum(nil)[:8])}, nil
}

// Preview runs the SQL with a row limit for lazy UI preview.
func (d *DuckDBAdapter) Preview(ctx context.Context, req *PreviewRequest) (*PreviewResult, error) {
	spec, err := parseSQLSpec(req.Node)
	if err != nil {
		return nil, fmt.Errorf("duckdb preview: %w", err)
	}

	limit := req.RowLimit
	if limit <= 0 {
		limit = 100
	}

	q := fmt.Sprintf(`SELECT * FROM (%s) AS _preview LIMIT %d`, spec.SQL, limit)
	ds, err := queryToDataset(ctx, d.store, q)
	if err != nil {
		return nil, fmt.Errorf("duckdb preview: %w", err)
	}

	cols := make([]string, len(ds.Columns))
	for i, c := range ds.Columns {
		cols[i] = c.Name
	}
	rows := make([]map[string]any, len(ds.Rows))
	for i, r := range ds.Rows {
		rows[i] = r
	}
	return &PreviewResult{Rows: rows, Columns: cols, Total: len(rows)}, nil
}

// Execute runs the SQL fully and stores the result as a DuckDB table.
// The table name is derived from the RunID and returned as the ArtifactID.
func (d *DuckDBAdapter) Execute(ctx context.Context, req *ExecutionRequest) (*ExecutionResult, error) {
	spec, err := parseSQLSpec(req.Node)
	if err != nil {
		return &ExecutionResult{
			Success: false,
			Error:   &domain.ExecutionError{Code: "SPEC_INVALID", Message: err.Error()},
		}, nil
	}

	tableName := duckdb.ArtifactTableName(req.RunID)
	if err := d.store.CreateTableAs(ctx, tableName, spec.SQL); err != nil {
		return &ExecutionResult{
			Success: false,
			Error:   &domain.ExecutionError{Code: "SQL_EXEC_FAILED", Message: err.Error()},
		}, nil
	}

	return &ExecutionResult{
		Success:    true,
		ArtifactID: tableName,
	}, nil
}

// ── helpers ───────────────────────────────────────────────────────────────────

// checkSelectSQL enforces the single-SELECT contract. Preview and Execute wrap
// the SQL inside other statements, so they must apply it too, not only Validate.
func checkSelectSQL(sql string) error {
	trimmed := strings.TrimSpace(sql)
	if trimmed == "" {
		return fmt.Errorf("sql must not be empty")
	}
	if !strings.HasPrefix(strings.ToLower(trimmed), "select") {
		return fmt.Errorf("sql must be a SELECT statement")
	}
	if strings.Contains(trimmed, ";") {
		return fmt.Errorf("sql must be a single statement without ';'")
	}
	return nil
}

// parseSQLSpec decodes a node spec and rejects anything but a single SELECT.
func parseSQLSpec(n *domain.Node) (*domain.SQLTransformSpec, error) {
	if len(n.SpecJSON) == 0 {
		return nil, fmt.Errorf("node %q has no spec", n.ID)
	}
	var spec domain.SQLTransformSpec
	if err := json.Unmarshal(n.SpecJSON, &spec); err != nil {
		return nil, fmt.Errorf("parse sql spec for node %q: %w", n.ID, err)
	}
	if err := checkSelectSQL(spec.SQL); err != nil {
		return nil, fmt.Errorf("node %q: %w", n.ID, err)
	}
	return &spec, nil
}

// queryToDataset runs the SQL and returns a Dataset with the results.
func queryToDataset(ctx context.Context, store *duckdb.Store, sql string) (*domain.Dataset, error) {
	// Random suffix: concurrent previews of identical SQL must not share (and
	// drop) each other's temporary table.
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return nil, err
	}
	tmpTable := fmt.Sprintf("preview_tmp_%x", suffix)
	if err := store.CreateTableAs(ctx, tmpTable, sql); err != nil {
		return nil, err
	}
	defer store.DropTable(ctx, tmpTable) //nolint:errcheck
	return store.LoadRows(ctx, tmpTable, 0)
}
