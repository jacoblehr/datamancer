package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"datamancer/src/backend/domain"
)

type publishFixture struct {
	t       *testing.T
	s       *Server
	dir     string
	input   string
	project domain.Project
	dataset domain.Dataset
	wf      domain.Workflow
}

func newPublishFixture(t *testing.T) *publishFixture {
	t.Helper()
	f := &publishFixture{t: t, dir: t.TempDir()}
	// The data folder is private, so exports go beside it, not into it.
	if err := os.Mkdir(filepath.Join(f.dir, "data"), 0o700); err != nil {
		t.Fatal(err)
	}
	f.s, _ = lifecycleServer(t, filepath.Join(f.dir, "data", "metadata.db"))
	var csv strings.Builder
	csv.WriteString("id,name\n")
	for i := range 150 {
		fmt.Fprintf(&csv, "%d, name %d \n", i, i)
	}
	f.input = filepath.Join(f.dir, "ids.csv")
	f.write(f.input, csv.String())
	lifecycleRequest(t, f.s, http.MethodPost, "/projects", map[string]any{"name": "publish"}, &f.project)
	f.dataset = f.importFile(f.input)
	f.wf = f.workflow("clean")
	f.addStep(f.wf.ID, map[string]any{"op": "trim", "column": "name"})
	return f
}

func (f *publishFixture) write(path, text string) {
	f.t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *publishFixture) read(path string) string {
	f.t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatal(err)
	}
	return string(data)
}

func (f *publishFixture) importFile(path string) domain.Dataset {
	f.t.Helper()
	var ds domain.Dataset
	lifecycleRequest(f.t, f.s, http.MethodPost, "/import", map[string]any{"projectId": f.project.ID, "source": map[string]any{"type": "file", "filePath": path}}, &ds)
	return ds
}

func (f *publishFixture) workflow(name string) domain.Workflow {
	f.t.Helper()
	var wf domain.Workflow
	lifecycleRequest(f.t, f.s, http.MethodPost, "/workflows", map[string]any{"projectId": f.project.ID, "name": name}, &wf)
	return wf
}

func (f *publishFixture) addStep(workflowID string, config map[string]any) domain.WorkflowStep {
	f.t.Helper()
	var step domain.WorkflowStep
	lifecycleRequest(f.t, f.s, http.MethodPost, "/workflows/"+workflowID+"/steps", map[string]any{"type": "transform", "name": config["op"], "enabled": true, "config": config}, &step)
	return step
}

func (f *publishFixture) run(workflowID string, inputs map[string]string) domain.Run {
	f.t.Helper()
	var run domain.Run
	lifecycleRequest(f.t, f.s, http.MethodPost, "/workflows/"+workflowID+"/run", map[string]any{"inputFiles": inputs}, &run)
	for deadline := time.Now().Add(time.Minute); run.Status == domain.RunStatusRunning || run.Status == domain.RunStatusPending; {
		if time.Now().After(deadline) {
			f.t.Fatal("run did not finish")
		}
		time.Sleep(10 * time.Millisecond)
		lifecycleRequest(f.t, f.s, http.MethodGet, "/runs/"+run.ID, nil, &run)
	}
	return run
}

func (f *publishFixture) state(workflowID string, inputs map[string]string) publishState {
	f.t.Helper()
	var state publishState
	lifecycleRequest(f.t, f.s, http.MethodPost, "/workflows/"+workflowID+"/publish-state", map[string]any{"inputs": inputs}, &state)
	return state
}

func (f *publishFixture) want(status publishStatus, reason string) {
	f.t.Helper()
	if got := f.state(f.wf.ID, nil); got.State != status || got.Reason != reason {
		f.t.Fatalf("state = %s %q, want %s %q", got.State, got.Reason, status, reason)
	}
}

func (f *publishFixture) publish(workflowID, runID, path string, replace bool) (int, publishResponse) {
	f.t.Helper()
	code, body := call(f.t, f.s, http.MethodPost, "/workflows/"+workflowID+"/publish", publishRequest{RunID: runID, OutputPath: path, Replace: replace})
	var response publishResponse
	if code == http.StatusOK {
		if err := json.Unmarshal(body, &response); err != nil {
			f.t.Fatal(err)
		}
	}
	return code, response
}

// refuse asserts that publishing is refused and writes nothing.
func (f *publishFixture) refuse(workflowID, runID string) {
	f.t.Helper()
	path := filepath.Join(f.dir, "refused.csv")
	f.write(path, "last good\n")
	if code, _ := f.publish(workflowID, runID, path, true); code != http.StatusConflict {
		f.t.Fatalf("publish: status %d, want 409", code)
	}
	if got := f.read(path); got != "last good\n" {
		f.t.Fatalf("refused publish changed the file: %q", got)
	}
}

func TestPublishWritesTheRecordedOutputAndRemembersIt(t *testing.T) {
	f := newPublishFixture(t)
	f.want(publishNeverRun, "")
	run := f.run(f.wf.ID, map[string]string{"main": f.dataset.ID})
	f.want(publishReady, "")

	out := filepath.Join(f.dir, "out.csv")
	code, response := f.publish(f.wf.ID, run.ID, out, false)
	if code != http.StatusOK || response.Failure != nil || response.State != publishPublished {
		t.Fatalf("publish = %d %+v", code, response)
	}
	written := f.read(out)
	if strings.Count(written, "\n") != 151 || !strings.Contains(written, "149,name 149\n") {
		t.Fatalf("published file is not the trimmed run output:\n%.200s", written)
	}

	f.write(out, "mine\n")
	if code, _ := f.publish(f.wf.ID, run.ID, out, false); code != http.StatusConflict || f.read(out) != "mine\n" {
		t.Fatalf("unconfirmed overwrite: status %d, file %q", code, f.read(out))
	}
	if code, _ := f.publish(f.wf.ID, run.ID, out, true); code != http.StatusOK || f.read(out) != written {
		t.Fatalf("confirmed overwrite: status %d", code)
	}

	reopened, _ := lifecycleServer(t, filepath.Join(f.dir, "data", "metadata.db"))
	f.s = reopened
	state := f.state(f.wf.ID, nil)
	if state.State != publishPublished || state.LastPublished == nil || state.LastPublished.Path != out {
		t.Fatalf("after reopening: %+v", state)
	}
}

func TestPublishRefusesOtherAndUnpassedRuns(t *testing.T) {
	f := newPublishFixture(t)
	inputs := map[string]string{"main": f.dataset.ID}
	f.refuse(f.wf.ID, "unknown")
	older := f.run(f.wf.ID, inputs)
	newer := f.run(f.wf.ID, inputs)
	f.refuse(f.wf.ID, older.ID)
	f.refuse(f.wf.ID, "unknown")

	other := f.workflow("other")
	otherRun := f.run(other.ID, inputs)
	f.refuse(f.wf.ID, otherRun.ID)
	f.refuse(other.ID, newer.ID)

	f.addStep(f.wf.ID, map[string]any{"op": "assert", "params": map[string]any{"check": "row_count", "min": 1000}})
	rejected := f.run(f.wf.ID, inputs)
	f.want(publishRejected, "")
	f.refuse(f.wf.ID, rejected.ID)
	f.refuse(f.wf.ID, newer.ID)

	broken := f.run(f.wf.ID, map[string]string{"main": filepath.Join(f.dir, "missing.csv")})
	f.want(publishRunError, "")
	f.refuse(f.wf.ID, broken.ID)
}

func TestPublishGoesOutOfDate(t *testing.T) {
	f := newPublishFixture(t)
	run := f.run(f.wf.ID, map[string]string{"main": f.dataset.ID})

	lifecycleRequest(t, f.s, http.MethodPut, "/workflows/"+f.wf.ID, map[string]any{"name": "renamed"}, nil)
	f.want(publishReady, "")

	replacement := f.importFile(f.input)
	chosen := map[string]string{domain.SelectedPrimaryInput: replacement.ID}
	if got := f.state(f.wf.ID, chosen); got.State != publishStale || got.Reason != staleInput {
		t.Fatalf("unsaved selection: %+v", got)
	}
	path := filepath.Join(f.dir, "stale.csv")
	code, _ := call(t, f.s, http.MethodPost, "/workflows/"+f.wf.ID+"/publish", publishRequest{RunID: run.ID, OutputPath: path, Inputs: chosen})
	if _, err := os.Stat(path); code != http.StatusConflict || err == nil {
		t.Fatalf("stale selection published: status %d", code)
	}
	lifecycleRequest(t, f.s, http.MethodPut, "/workflows/"+f.wf.ID+"/inputs", map[string]any{"inputs": chosen}, nil)
	f.want(publishStale, staleInput)
	f.refuse(f.wf.ID, run.ID)
	lifecycleRequest(t, f.s, http.MethodPut, "/workflows/"+f.wf.ID+"/inputs", map[string]any{"inputs": map[string]string{domain.SelectedPrimaryInput: f.dataset.ID}}, nil)
	f.want(publishReady, "")

	step := f.addStep(f.wf.ID, map[string]any{"op": "assert", "params": map[string]any{"check": "row_count", "min": 1}})
	f.want(publishStale, staleSteps)
	f.refuse(f.wf.ID, run.ID)
	lifecycleRequest(t, f.s, http.MethodDelete, "/workflows/"+f.wf.ID+"/steps/"+step.ID, nil, nil)
	f.want(publishReady, "")
}

func TestPublishNoticesAChangedInputAndReferenceFile(t *testing.T) {
	f := newPublishFixture(t)
	lookup := filepath.Join(f.dir, "lookup.csv")
	f.write(lookup, "id,label\n1,one\n")
	f.addStep(f.wf.ID, map[string]any{"op": "join", "params": map[string]any{"input": "lookup", "on": []string{"id"}, "how": "left"}})
	run := f.run(f.wf.ID, map[string]string{"main": f.input, "lookup": lookup})
	if run.Status != domain.RunStatusSucceeded {
		t.Fatalf("run = %+v", run)
	}
	// The app's remembered selection does not apply to these file inputs.
	lifecycleRequest(t, f.s, http.MethodPut, "/workflows/"+f.wf.ID+"/inputs", map[string]any{"inputs": map[string]string{}}, nil)
	f.want(publishReady, "")
	f.write(lookup, "id,label\n1,uno\n2,dos\n")
	f.want(publishStale, staleReference)
	f.write(f.input, "id,name\n1,a\n")
	f.want(publishStale, staleInput)
	f.refuse(f.wf.ID, run.ID)
}

func TestPublishFailureAndCancelLeaveTheFileUnchanged(t *testing.T) {
	f := newPublishFixture(t)
	run := f.run(f.wf.ID, map[string]string{"main": f.dataset.ID})
	folder := filepath.Join(f.dir, "readonly")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(folder, "out.csv")
	f.write(out, "last good\n")
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
	if probe, err := os.CreateTemp(folder, "probe"); err == nil {
		probe.Close()
		t.Skip("this user can write to read-only folders")
	}
	code, response := f.publish(f.wf.ID, run.ID, out, true)
	if code != http.StatusOK || response.Failure == nil || response.Failure.Detail == "" ||
		!strings.Contains(response.Failure.Message, "previous file is unchanged") || response.LastPublished != nil {
		t.Fatalf("failed write = %d %+v", code, response)
	}
	if code, response := f.publish(f.wf.ID, run.ID, filepath.Join(folder, "new.csv"), false); code != http.StatusOK ||
		response.Failure == nil || !strings.Contains(response.Failure.Message, "No file was written") {
		t.Fatalf("failed new write = %d %+v", code, response)
	}
	if f.read(out) != "last good\n" {
		t.Fatal("failed write changed the file")
	}

	if err := os.Chmod(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(publishRequest{RunID: run.ID, OutputPath: out, Replace: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	request := httptest.NewRequestWithContext(ctx, http.MethodPost, "/workflows/"+f.wf.ID+"/publish", strings.NewReader(string(body)))
	f.s.mux.ServeHTTP(httptest.NewRecorder(), request)
	entries, err := os.ReadDir(folder)
	if err != nil || len(entries) != 1 || f.read(out) != "last good\n" {
		t.Fatalf("cancelled publish left %v, %q", entries, f.read(out))
	}
}

// A client still holding the earlier selection must not publish the run made
// from it once another one is saved.
func TestPublishRefusesAnOutdatedClientSelection(t *testing.T) {
	f := newPublishFixture(t)
	old := map[string]string{domain.SelectedPrimaryInput: f.dataset.ID}
	lifecycleRequest(t, f.s, http.MethodPut, "/workflows/"+f.wf.ID+"/inputs", map[string]any{"inputs": old}, nil)
	run := f.run(f.wf.ID, map[string]string{"main": f.dataset.ID})
	replacement := f.importFile(f.input)
	lifecycleRequest(t, f.s, http.MethodPut, "/workflows/"+f.wf.ID+"/inputs",
		map[string]any{"inputs": map[string]string{domain.SelectedPrimaryInput: replacement.ID}}, nil)

	if got := f.state(f.wf.ID, old); got.State != publishStale || got.Reason != staleInput {
		t.Fatalf("state for the old selection = %+v", got)
	}
	path := filepath.Join(f.dir, "old-client.csv")
	f.write(path, "last good\n")
	code, body := call(t, f.s, http.MethodPost, "/workflows/"+f.wf.ID+"/publish",
		publishRequest{RunID: run.ID, OutputPath: path, Replace: true, Inputs: old})
	if code != http.StatusConflict {
		t.Fatalf("publish: status %d, want 409: %s", code, body)
	}
	if got := f.read(path); got != "last good\n" {
		t.Fatalf("refused publish changed the file: %.80q", got)
	}
}

// The guard on the snapshot folder and the write must mean the same file, so a
// path with ".." is refused and nothing is rewritten on the user's behalf.
func TestPublishRefusesDotDotInTheDestination(t *testing.T) {
	f := newPublishFixture(t)
	run := f.run(f.wf.ID, map[string]string{"main": f.dataset.ID})
	snapshot := f.s.store.DatasetSnapshotPath(f.dataset.ID)
	before := f.read(snapshot)

	// Lexically link/../datasets is under outer; followed, it is the private folder.
	outer := filepath.Join(f.dir, "outer")
	if err := os.MkdirAll(filepath.Join(outer, "datasets"), 0o700); err != nil {
		t.Fatal(err)
	}
	lexical := filepath.Join(outer, "datasets", filepath.Base(snapshot))
	f.write(lexical, "last good\n")
	link := filepath.Join(outer, "link")
	if err := os.Symlink(filepath.Dir(snapshot), link); err != nil {
		t.Skip("symlinks are not available:", err)
	}
	sep := string(os.PathSeparator)
	path := link + sep + ".." + sep + "datasets" + sep + filepath.Base(snapshot)

	code, body := call(t, f.s, http.MethodPost, "/workflows/"+f.wf.ID+"/publish",
		publishRequest{RunID: run.ID, OutputPath: path, Replace: true})
	if code != http.StatusBadRequest || !strings.Contains(string(body), "cannot contain") {
		t.Fatalf("publish = %d %s", code, body)
	}
	if f.read(snapshot) != before || f.read(lexical) != "last good\n" {
		t.Fatal("a refused publish changed a file")
	}

	// Two dots inside a name are not a path component, and the path is kept as given.
	normal := filepath.Join(outer, "report..v2.csv")
	code, response := f.publish(f.wf.ID, run.ID, normal, false)
	if code != http.StatusOK || response.Failure != nil || response.LastPublished.Path != normal {
		t.Fatalf("normal path = %d %+v", code, response)
	}
	if !strings.Contains(f.read(normal), "149,name 149\n") {
		t.Fatal("normal path was not written")
	}
}
