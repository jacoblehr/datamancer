package duckdb

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/transform"
)

// removedSample returns up to limit of the input rows a dedup, filter or slice
// leaves out, in snapshot order, and nil for any other op. It reads the
// snapshot rather than comparing input with result: a set difference over
// whole rows runs out of memory on large snapshots.
func (s *Store) removedSample(ctx context.Context, input *domain.Dataset, spec domain.TransformSpec, limit int, maxBytes int64) (*domain.RowSet, error) {
	public := filterPublicColumns(input.Columns)
	names := make([]string, len(public))
	taken := map[string]bool{}
	for i, column := range public {
		names[i] = quoteIdent(column.Name)
		taken[strings.ToLower(column.Name)] = true
	}
	position := quoteIdent(internalName(input.Columns, "__datamancer_position"))
	numbered := "(SELECT * EXCLUDE (file_row_number), file_row_number AS " + position +
		" FROM read_parquet(" + quoteLiteral(input.SnapshotPath) + ", file_row_number = true))"
	if taken["file_row_number"] {
		numbered = "(SELECT *, (row_number() OVER () - 1) AS " + position + " FROM " + SnapshotSource(input.SnapshotPath) + ")"
	}

	var where string
	switch spec.Op {
	case domain.OpSliceRows:
		start, end := transform.SliceBounds(spec.Params, input.RowCount)
		where = fmt.Sprintf("%s < %d OR %s >= %d", position, start, position, end)
	case domain.OpFilterRows:
		expression, remove, err := parseFilter(spec)
		if err != nil || expression == "" {
			return nil, err
		}
		where = "(" + expression + ") IS NOT TRUE"
		if remove {
			where = "(" + expression + ") IS TRUE"
		}
	case domain.OpDedupRows:
		positions, err := s.duplicatePositions(ctx, numbered, position, public, spec, limit)
		if err != nil || len(positions) == 0 {
			return nil, err
		}
		where = position + " IN (" + strings.Join(positions, ", ") + ")"
	default:
		return nil, nil
	}
	rows, err := s.previewRows(ctx, "SELECT "+strings.Join(names, ", ")+" FROM "+numbered+" WHERE "+where, public, limit, maxBytes)
	if err != nil {
		return nil, err
	}
	rows.Columns = public
	return rows, nil
}

// optionalRemovedSample is removedSample for a preview that must not fail with
// it: the counts stand on their own, so a sample that cannot be computed (out
// of memory, over the page budget) is logged and left out.
func (s *Store) optionalRemovedSample(ctx context.Context, input *domain.Dataset, spec domain.TransformSpec, limit int, maxBytes int64) *domain.RowSet {
	rows, err := s.removedSample(ctx, input, spec, limit, maxBytes)
	if err != nil {
		log.Printf("duckdb: sample removed rows of %s: %v", input.ID, err)
		return nil
	}
	return rows
}

// digestThreads bounds the digest scan: each thread buffers its own row group,
// and more than one exceeds a small memory budget on a wide snapshot.
const digestThreads = 1

// execFewThreads runs statement with at most digestThreads threads. The setting
// is global, so it holds the only connection until the old count is back.
func (s *Store) execFewThreads(ctx context.Context, statement string) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	var threads int64
	if err := conn.QueryRowContext(ctx, "SELECT current_setting('threads')").Scan(&threads); err != nil {
		return err
	}
	if threads > digestThreads {
		if _, err := conn.ExecContext(ctx, "SET threads = "+strconv.Itoa(digestThreads)); err != nil {
			return err
		}
		defer func() {
			// Not ctx: a cancelled request must still restore the setting.
			if _, err := conn.ExecContext(context.Background(), "SET threads = "+strconv.FormatInt(threads, 10)); err != nil {
				log.Printf("duckdb: restore threads: %v", err)
			}
		}()
	}
	_, err = conn.ExecContext(ctx, statement)
	return err
}

// duplicatePositions finds the positions of up to limit rows a dedup drops:
// every row of a group but the first, or the last with params.keep "last". The
// snapshot is read once into a temporary table of position and key digest, so
// grouping never holds the rows themselves.
func (s *Store) duplicatePositions(ctx context.Context, numbered, position string, columns []domain.Column, spec domain.TransformSpec, limit int) ([]string, error) {
	var keys []string
	if configured, ok := spec.Params["columns"].([]any); ok {
		for _, value := range configured {
			if name, ok := value.(string); ok && name != "" {
				keys = append(keys, name)
			}
		}
	}
	if len(keys) == 0 {
		for _, column := range columns {
			keys = append(keys, column.Name)
		}
	}
	for i, name := range keys {
		keys[i] = "CAST(" + quoteIdent(name) + " AS VARCHAR)"
	}
	kept := "min"
	if spec.Params["keep"] == "last" {
		kept = "max"
	}

	table := "removed_" + strings.ReplaceAll(uuid.New().String(), "-", "_")
	create := "CREATE TEMP TABLE " + table + " AS SELECT " + position + " AS pos, " + rowDigestSQL(keys) + " AS digest FROM " + numbered
	if err := s.execFewThreads(ctx, create); err != nil {
		return nil, err
	}
	defer func() {
		// Not ctx: a cancelled request must still free the table.
		if _, err := s.db.ExecContext(context.Background(), "DROP TABLE IF EXISTS "+table); err != nil {
			log.Printf("duckdb: drop %s: %v", table, err)
		}
	}()

	found, err := s.db.QueryContext(ctx, "SELECT k.pos FROM "+table+" k JOIN (SELECT digest, "+kept+"(pos) AS kept FROM "+table+
		" GROUP BY digest HAVING count(*) > 1) g ON k.digest = g.digest WHERE k.pos <> g.kept ORDER BY k.pos LIMIT "+strconv.Itoa(limit))
	if err != nil {
		return nil, err
	}
	defer found.Close()
	var positions []string
	for found.Next() {
		var pos int64
		if err := found.Scan(&pos); err != nil {
			return nil, err
		}
		positions = append(positions, strconv.FormatInt(pos, 10))
	}
	return positions, found.Err()
}

// rowDigestSQL is a SHA-256 identifying a row by the text of its values. Each
// value is encoded as its length, a colon and the text (NULL as "-"), so
// different rows never share an encoding.
func rowDigestSQL(texts []string) string {
	parts := []string{"''"}
	for _, text := range texts {
		parts = append(parts, "coalesce(length("+text+") || ':' || "+text+", '-')")
	}
	return "sha256(" + strings.Join(parts, " || ") + ")"
}
