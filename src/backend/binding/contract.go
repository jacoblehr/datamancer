package binding

import (
	"fmt"
	"strings"

	"datamancer/src/backend/domain"
)

var contractTypes = map[domain.ColumnType]bool{
	"": true, domain.ColumnTypeUnknown: true, domain.ColumnTypeString: true, domain.ColumnTypeInteger: true,
	domain.ColumnTypeFloat: true, domain.ColumnTypeBoolean: true, domain.ColumnTypeDate: true, domain.ColumnTypeJSON: true,
}

// ValidateContract checks an input contract before it is saved: column names
// are non-empty and unique, types are known, and no alias is empty, repeated,
// or equal to another column's name or alias (matching is case-insensitive,
// so ambiguity would make binding unpredictable).
func ValidateContract(contract domain.InputContract) error {
	if strings.TrimSpace(contract.ID) == "" {
		return fmt.Errorf("contract id is required")
	}
	owner := map[string]string{} // lowercase name/alias → column
	claim := func(label, column string) error {
		key := strings.ToLower(strings.TrimSpace(label))
		if key == "" {
			return fmt.Errorf("column %q has an empty name or alias", column)
		}
		if other, taken := owner[key]; taken {
			if other == column {
				return fmt.Errorf("column %q lists %q twice", column, label)
			}
			return fmt.Errorf("%q is used by both %q and %q", label, other, column)
		}
		owner[key] = column
		return nil
	}
	for _, column := range contract.Schema {
		if column.Drift != domain.DriftTrack && column.Drift != domain.DriftStats && column.Drift != domain.DriftIgnore {
			return fmt.Errorf("column %q has unknown drift policy %q (use stats or ignore)", column.Name, column.Drift)
		}
		if !contractTypes[column.Type] {
			return fmt.Errorf("column %q has unknown type %q", column.Name, column.Type)
		}
		if column.MaxEmptied != nil && *column.MaxEmptied < 0 {
			return fmt.Errorf("column %q: the emptied-values limit cannot be negative", column.Name)
		}
		if err := claim(column.Name, column.Name); err != nil {
			return err
		}
	}
	for _, column := range contract.Schema {
		for _, alias := range column.Aliases {
			if err := claim(alias, column.Name); err != nil {
				return err
			}
		}
	}
	return nil
}
