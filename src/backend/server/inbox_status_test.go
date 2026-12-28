package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/automation"
	"datamancer/src/backend/domain"
)

// A readable empty folder is idle. A missing folder or a path replaced by a
// regular file must return an actionable error instead of zero pending.
func TestInboxStatusDistinguishesFolderErrorsFromIdle(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	folder := filepath.Join(t.TempDir(), "inbox")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	saveWorkflowFixtures(t, s.store, "wf")
	if err := s.store.SaveAutomation(&domain.Automation{WorkflowID: "wf", Folder: folder}); err != nil {
		t.Fatal(err)
	}
	const path = "/workflows/wf/automation"
	var idle AutomationStatus
	lifecycleRequest(t, s, http.MethodGet, path, nil, &idle)
	if idle.Automation == nil || idle.Pending == nil || *idle.Pending != 0 || idle.StatusError != "" {
		t.Fatalf("empty inbox was not idle: %+v", idle)
	}
	if err := os.Remove(folder); err != nil {
		t.Fatal(err)
	}
	requireInboxStatusError(t, s, path, "Cannot read the inbox folder")
	if err := os.WriteFile(folder, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	requireInboxStatusError(t, s, path, "Cannot read the inbox folder")
}

// Corrupt a job in and outside the recent list so both reads must reject
// incomplete status. A failed settings response must also leave settings intact.
func TestInboxStatusRejectsFailedJobReads(t *testing.T) {
	s, _ := lifecycleServer(t, filepath.Join(t.TempDir(), "metadata.db"))
	const path = "/workflows/wf/automation"
	folder := t.TempDir()
	file := filepath.Join(folder, "in.csv")
	if err := os.WriteFile(file, []byte("name\nAda\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	saveWorkflowFixtures(t, s.store, "wf")
	if err := s.store.SaveAutomation(&domain.Automation{WorkflowID: "wf", Enabled: true, Folder: folder}); err != nil {
		t.Fatal(err)
	}
	key := automation.FileVersionKey(info)
	jobID := inboxJobID("wf", file, key)
	if err := s.store.SaveAutomationJob(&domain.AutomationJob{ID: jobID, WorkflowID: "wf", State: domain.AutomationQueued, UpdatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.store.DB().Exec(`UPDATE automation_jobs SET data = '{' WHERE id = ?`, jobID); err != nil {
		t.Fatal(err)
	}
	requireInboxStatusError(t, s, path, "Could not read inbox job status")
	for i := range domain.AutomationHistoryLimit {
		if err := s.store.SaveAutomationJob(&domain.AutomationJob{ID: fmt.Sprintf("newer-%d", i), WorkflowID: "wf",
			State: domain.AutomationSucceeded, UpdatedAt: time.Now().Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	// The history query succeeds now; the pending-count lookup must still fail.
	requireInboxStatusError(t, s, path, "Could not read inbox job status")
	// A failed status read must not block pausing, or claim an idle inbox.
	code, body := call(t, s, http.MethodPut, path, map[string]any{"enabled": false, "folder": folder})
	requireStatusError(t, code, body, "Could not read inbox job status")
	stored, err := s.store.GetAutomation("wf")
	if err != nil || stored == nil || stored.Enabled {
		t.Fatalf("pause was not saved: %+v, %v", stored, err)
	}
}

func requireInboxStatusError(t *testing.T, s *Server, path, wantMessage string) {
	t.Helper()
	code, body := call(t, s, http.MethodGet, path, nil)
	requireStatusError(t, code, body, wantMessage)
}

// The settings come back with the error, but never with a pending count.
func requireStatusError(t *testing.T, code int, body []byte, wantMessage string) {
	t.Helper()
	if code != http.StatusOK || !strings.Contains(string(body), wantMessage) ||
		!strings.Contains(string(body), `"folder"`) || strings.Contains(string(body), `"pending"`) {
		t.Fatalf("status: want settings and %q without a pending count, got %d %s", wantMessage, code, body)
	}
}
