package server

import (
	"net/http"
)

func (s *Server) registerRoutes() {
	heavy := operationBudget(heavyOperationSlots)
	// Only the single-run lookup and cancellation have reserved capacity.
	// History, reports, findings, and new runs still use the heavy budget.
	runControl := operationBudget(runControlOperationSlots)
	handle := func(pattern string, handler http.HandlerFunc) {
		s.mux.HandleFunc(pattern, heavy(handler))
	}
	handleInbox := func(pattern string, handler http.HandlerFunc) {
		s.mux.HandleFunc(pattern, s.inboxOperation(heavy, handler))
	}

	handle("GET /health", s.handleHealth)

	// Import
	handle("POST /import", s.handleImport)
	handle("POST /import/preview", s.handleImportPreview)
	handle("POST /import/validate-file", s.handleValidateImportFile)

	// Datasets
	handle("GET /datasets/{id}", s.handleGetDataset)
	handle("GET /datasets/{id}/rows", s.handleGetRows)
	handle("POST /datasets/{id}/query", s.handleQueryRows)
	handle("POST /datasets/{id}/affected-rows", s.handleAffectedRows)
	handle("DELETE /datasets/{id}", s.handleDeleteDataset)

	// Profile
	handle("POST /profile/{id}", s.handleProfile)
	handle("GET /profile/{id}", s.handleGetProfile)

	// Recipe assistance: no model, no data changes
	handle("POST /datasets/{id}/generate-recipe", s.handleGenerateRecipe)
	handle("POST /recipes/validate", s.handleValidateRecipe)
	handle("GET /catalog", s.handleCatalog)

	// Workflows
	handle("GET /workflows", s.handleListWorkflows)
	handle("POST /workflows", s.handleCreateWorkflow)
	handle("POST /workflows/import", s.handleImportWorkflow)
	handle("GET /workflows/{id}", s.handleGetWorkflow)
	handle("GET /workflows/{id}/recipe", s.handleGetWorkflowRecipe)
	handle("PUT /workflows/{id}", s.handleUpdateWorkflow)
	handle("GET /maintenance/disk", s.handleDiskUsage)
	handle("POST /maintenance/retention", s.handleRetention)
	handle("POST /maintenance/backup", s.handleBackup)
	handle("PUT /workflows/{id}/contracts/{contractId}/schema", s.handleUpdateContractSchema)
	handle("DELETE /workflows/{id}", s.handleDeleteWorkflow)

	// Steps (within a workflow)
	handle("POST /workflows/{id}/steps", s.handleAddStep)
	handle("PUT /workflows/{id}/steps/{stepId}", s.handleUpdateStep)
	handle("DELETE /workflows/{id}/steps/{stepId}", s.handleRemoveStep)
	handle("PUT /workflows/{id}/steps/{stepId}/position", s.handleReorderStep)
	handle("POST /workflows/{id}/materialize", s.handleMaterialize)
	handle("POST /workflows/{id}/replacements", s.handleSaveReplacement)
	handle("PUT /workflows/{id}/inputs", s.handleSelectInputs)

	// Workflow runs
	handle("GET /workflows/{id}/runs", s.handleListRuns)

	handle("GET /workflows/{id}/automation", s.handleGetAutomation)
	handleInbox("PUT /workflows/{id}/automation", s.handleSaveAutomation)
	handleInbox("DELETE /workflows/{id}/automation", s.handleDeleteAutomation)
	s.mux.HandleFunc("POST /workflows/{id}/automation/run", s.backgroundInboxOperation(heavy, s.prepareRunAutomationNow))
	s.mux.HandleFunc("POST /workflows/{id}/automation/jobs/{jobId}/retry", s.backgroundInboxOperation(heavy, s.prepareRetryInboxJob))

	// Transform
	handle("POST /transform/preview", s.handleTransformPreview)

	// Binding
	handle("POST /bind", s.handleBind)

	// Export
	handle("POST /export", s.handleExport)
	handle("POST /workflows/{id}/publish-state", s.handlePublishState)
	handle("POST /workflows/{id}/publish", s.handlePublish)

	// Runs
	handle("POST /workflows/{id}/run", s.handleRun)
	s.mux.HandleFunc("GET /runs/{id}", runControl(s.handleGetRun))
	handle("GET /runs/{id}/compare/{stepId}/findings", s.handleGetFindings)
	handle("GET /runs/{id}/compare/{stepId}/source-rows", s.handleGetSourceRows)
	handle("POST /runs/{id}/compare/{stepId}/export", s.handleExportFindings)
	// Its own slot: the check after a run never holds up publishing.
	s.mux.HandleFunc("GET /runs/{id}/observations", operationBudget(1)(s.handleRunObservations))
	s.mux.HandleFunc("POST /runs/{id}/cancel", runControl(s.handleCancelRun))
	handle("POST /runs/{id}/report", s.handleRunReport)
	handle("POST /runs/{id}/replay", s.handleReplayRun)
	handle("GET /runs/{id}/check-sample", s.handleCheckSample)
	handle("GET /runs/{id}/fix", s.handleRunFix)

	// Projects
	handle("GET /projects", s.handleListProjects)
	handle("GET /projects/overview", s.handleProjectOverviews)
	handle("GET /projects/{id}/overview", s.handleProjectOverview)
	handle("POST /projects", s.handleCreateProject)
	handle("GET /projects/{id}", s.handleGetProject)
	handle("PUT /projects/{id}", s.handleUpdateProject)
	handle("DELETE /projects/{id}", s.handleDeleteProject)
	handle("GET /projects/{id}/workflows", s.handleListProjectWorkflows)
	handle("GET /projects/{id}/datasets", s.handleListProjectDatasets)
	handle("GET /samples", s.handleListSamples)
	handle("POST /samples/{id}", s.handleInstallSample)

	// SQL utilities
	handle("POST /sql/tables", s.handleSQLTables)

	// The authenticated WebSocket event stream is long-lived and takes no slot.
	s.mux.HandleFunc("GET /events", s.handleEvents)
}

// ── Health ────────────────────────────────────────────────────────────────────

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ── WebSocket events ──────────────────────────────────────────────────────────

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	s.hub.ServeHTTP(w, r)
}
