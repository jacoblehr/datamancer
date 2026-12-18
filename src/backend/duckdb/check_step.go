package duckdb

import (
	"datamancer/src/backend/domain"
)

// CheckStep reports why the engine would refuse spec whatever its input:
// an unknown operation or params it cannot apply. Problems that depend on
// the data, such as a column that does not exist, surface when the step runs.
// Each case calls the parser the step's SQL compiler uses, so a step that
// passes here fails at run time only because of its input.
func CheckStep(spec domain.TransformSpec) error {
	if err := spec.Op.Validate(); err != nil {
		return err
	}
	var err error
	switch spec.Op {
	case domain.OpSQL:
		query, _ := spec.Params["query"].(string)
		_, err = CheckSQLStep(query)
	case domain.OpJoin:
		_, err = parseJoin(spec)
	case domain.OpCompare:
		_, err = domain.ParseCompareSpec(spec.Params)
	case domain.OpReplaceFromInput:
		_, err = domain.ParseReplacementSpec(spec)
	case domain.OpFilterRows:
		_, _, err = parseFilter(spec)
	case domain.OpDerived:
		_, err = parseDerived(spec)
	case domain.OpSelectColumns:
		_, err = parseSelect(spec)
	case domain.OpRenameColumns:
		_, err = parseRename(spec)
	case domain.OpAggregate:
		_, err = parseAggregate(spec)
	case domain.OpAssert:
		_, err = parseAssert(spec)
	case domain.OpUnion, domain.OpDedupRows, domain.OpSortRows, domain.OpSliceRows:
		// Every params value is accepted; absent or unusable ones fall back.
	default:
		err = checkColumnStep(spec)
	}
	return err
}
