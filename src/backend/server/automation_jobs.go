package server

import "refinery/src/backend/domain"

// An approval is scoped to the attempt and captured input versions the user saw.
type inboxApproval struct {
	RunID       string                            `json:"runId"`
	Mappings    map[string][]domain.ColumnMapping `json:"mappings"`
	SaveAliases bool                              `json:"saveAliases"`
}

type reviewedInboxRun struct {
	files      map[string]string
	primary    *domain.InputBinding
	references map[string]domain.InputBinding
}
