package server

import (
	"strings"
	"testing"

	"datamancer/src/backend/domain"
)

func TestBindingQueryOmitsOrdinalWhenSnapshotHasNone(t *testing.T) {
	raw := &domain.Dataset{SnapshotPath: "no-ordinal.parquet", Columns: []domain.Column{{Name: "id"}}}
	contract := domain.InputContract{Schema: []domain.ColumnContract{{Name: "id", Required: true}}}
	resolved := domain.InputBinding{ColumnMappings: []domain.ColumnMapping{{ExpectedName: "id", ActualName: "id"}}}
	query := bindingQuery(raw, contract, resolved)
	if strings.Contains(query, "__datamancer_source_ordinal") {
		t.Fatalf("binding referenced a missing ordinal: %s", query)
	}
}
