package server

import (
	"net/http"
)

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /health", s.handleHealth)

	// Import
	s.mux.HandleFunc("POST /import", s.handleImport)
	s.mux.HandleFunc("POST /import/preview", s.handleImportPreview)

	// Datasets
	s.mux.HandleFunc("GET /datasets/{id}", s.handleGetDataset)
	s.mux.HandleFunc("GET /datasets/{id}/rows", s.handleGetRows)
	s.mux.HandleFunc("POST /datasets/{id}/query", s.handleQueryRows)
	s.mux.HandleFunc("DELETE /datasets/{id}", s.handleDeleteDataset)

	// Profile
	s.mux.HandleFunc("POST /profile/{id}", s.handleProfile)
	s.mux.HandleFunc("GET /profile/{id}", s.handleGetProfile)

	// Recipe assistance: no model, no data changes
	s.mux.HandleFunc("POST /datasets/{id}/generate-recipe", s.handleGenerateRecipe)
	s.mux.HandleFunc("POST /recipes/validate", s.handleValidateRecipe)
	s.mux.HandleFunc("GET /catalog", s.handleCatalog)

	// Optional model assistance (off until configured)
	s.mux.HandleFunc("GET /assist/settings", s.handleAssistSettings)
	s.mux.HandleFunc("PUT /assist/settings", s.handlePutAssistSettings)
	s.mux.HandleFunc("PUT /assist/key", s.handlePutAssistKey)
	s.mux.HandleFunc("DELETE /assist/key", s.handleDeleteAssistKey)
	s.mux.HandleFunc("POST /assist/test", s.handleAssistTest)
	s.mux.HandleFunc("POST /datasets/{id}/assist/prompt", s.handleAssistPrompt)
	s.mux.HandleFunc("POST /datasets/{id}/assist/generate", s.handleAssistGenerate)
	s.mux.HandleFunc("GET /assist/jobs/{id}", s.handleAssistJob)
	s.mux.HandleFunc("DELETE /assist/jobs/{id}", s.handleCancelAssistJob)

	// Workflows
	s.mux.HandleFunc("GET /workflows", s.handleListWorkflows)
	s.mux.HandleFunc("POST /workflows", s.handleCreateWorkflow)
	s.mux.HandleFunc("POST /workflows/import", s.handleImportWorkflow)
	s.mux.HandleFunc("POST /workflows/{id}/export", s.handleExportWorkflow)
	s.mux.HandleFunc("GET /workflows/{id}", s.handleGetWorkflow)
	s.mux.HandleFunc("PUT /workflows/{id}", s.handleUpdateWorkflow)
	s.mux.HandleFunc("GET /maintenance/disk", s.handleDiskUsage)
	s.mux.HandleFunc("POST /maintenance/retention", s.handleRetention)
	s.mux.HandleFunc("POST /maintenance/backup", s.handleBackup)
	s.mux.HandleFunc("PUT /workflows/{id}/contracts/{contractId}/schema", s.handleUpdateContractSchema)
	s.mux.HandleFunc("DELETE /workflows/{id}", s.handleDeleteWorkflow)

	// Steps (within a workflow)
	s.mux.HandleFunc("POST /workflows/{id}/steps", s.handleAddStep)
	s.mux.HandleFunc("PUT /workflows/{id}/steps/{stepId}", s.handleUpdateStep)
	s.mux.HandleFunc("DELETE /workflows/{id}/steps/{stepId}", s.handleRemoveStep)
	s.mux.HandleFunc("PUT /workflows/{id}/steps/{stepId}/position", s.handleReorderStep)
	s.mux.HandleFunc("POST /workflows/{id}/materialize", s.handleMaterialize)
	s.mux.HandleFunc("POST /workflows/{id}/corrections", s.handleSaveCorrection)
	s.mux.HandleFunc("PUT /workflows/{id}/inputs", s.handleSelectInputs)

	// Workflow runs
	s.mux.HandleFunc("GET /workflows/{id}/runs", s.handleListRuns)

	// Recipe (YAML import/export)
	s.mux.HandleFunc("GET /workflows/{id}/recipe", s.handleGetRecipe)
	s.mux.HandleFunc("POST /workflows/{id}/recipe", s.handleImportRecipe)
	s.mux.HandleFunc("GET /workflows/{id}/automation", s.handleGetAutomation)
	s.mux.HandleFunc("PUT /workflows/{id}/automation", s.handleSaveAutomation)
	s.mux.HandleFunc("DELETE /workflows/{id}/automation", s.handleDeleteAutomation)
	s.mux.HandleFunc("POST /workflows/{id}/automation/run", s.handleRunAutomationNow)
	s.mux.HandleFunc("POST /workflows/{id}/automation/jobs/{jobId}/retry", s.handleRetryInboxJob)
	s.mux.HandleFunc("GET /workflows/{id}/versions", s.handleListWorkflowVersions)
	s.mux.HandleFunc("GET /workflows/{id}/versions/{version}/recipe", s.handleGetVersionRecipe)
	s.mux.HandleFunc("POST /workflows/{id}/versions/{version}/restore", s.handleRestoreVersion)

	// Transform
	s.mux.HandleFunc("POST /transform/preview", s.handleTransformPreview)
	s.mux.HandleFunc("POST /transform/commit", s.handleTransformCommit)
	s.mux.HandleFunc("POST /transform/revert", s.handleTransformRevert)

	// Binding
	s.mux.HandleFunc("POST /bind", s.handleBind)

	// Export
	s.mux.HandleFunc("POST /export", s.handleExport)

	// Runs
	s.mux.HandleFunc("POST /workflows/{id}/run", s.handleRun)
	s.mux.HandleFunc("GET /runs/{id}", s.handleGetRun)
	s.mux.HandleFunc("POST /runs/{id}/cancel", s.handleCancelRun)
	s.mux.HandleFunc("POST /runs/{id}/report", s.handleRunReport)
	s.mux.HandleFunc("POST /runs/{id}/replay", s.handleReplayRun)
	s.mux.HandleFunc("GET /runs/{id}/check-sample", s.handleCheckSample)
	s.mux.HandleFunc("GET /runs/{id}/fix", s.handleRunFix)
	s.mux.HandleFunc("GET /report-templates", s.handleListReportTemplates)
	s.mux.HandleFunc("PUT /report-templates", s.handleSaveReportTemplate)
	s.mux.HandleFunc("POST /reports/snapshot", s.handleSnapshotReport)

	// Projects
	s.mux.HandleFunc("GET /projects", s.handleListProjects)
	s.mux.HandleFunc("GET /projects/overview", s.handleProjectOverviews)
	s.mux.HandleFunc("GET /projects/{id}/overview", s.handleProjectOverview)
	s.mux.HandleFunc("POST /projects", s.handleCreateProject)
	s.mux.HandleFunc("GET /projects/{id}", s.handleGetProject)
	s.mux.HandleFunc("PUT /projects/{id}", s.handleUpdateProject)
	s.mux.HandleFunc("DELETE /projects/{id}", s.handleDeleteProject)
	s.mux.HandleFunc("GET /projects/{id}/workflows", s.handleListProjectWorkflows)
	s.mux.HandleFunc("GET /projects/{id}/datasets", s.handleListProjectDatasets)
	s.mux.HandleFunc("GET /samples", s.handleListSamples)
	s.mux.HandleFunc("POST /samples/{id}", s.handleInstallSample)

	// SQL utilities
	s.mux.HandleFunc("POST /sql/tables", s.handleSQLTables)

	// DSL expressions
	s.mux.HandleFunc("POST /expressions/validate", s.handleExprValidate)
	s.mux.HandleFunc("POST /expressions/preview", s.handleExprPreview)

	// WebSocket event stream
	s.mux.HandleFunc("GET /events", s.handleEvents)

	// Execution event log
	s.mux.HandleFunc("GET /runs/{id}/events", s.handleGetRunEvents)
}

// ── Health ────────────────────────────────────────────────────────────────────

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ── WebSocket events ──────────────────────────────────────────────────────────

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	s.hub.ServeHTTP(w, r)
}
