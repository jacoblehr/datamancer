package server

import (
	"context"
	"net/http"
	"os/exec"
	"sync"
	"time"

	"github.com/google/uuid"

	"refinery/src/backend/assist"
	"refinery/src/backend/generate"
)

// assistState holds the optional assistant's runtime state. Model calls can
// outlast an ordinary request's two-minute budget and would occupy one of its
// two slots, so generation runs as a background job the app polls.
type assistState struct {
	keys        assist.KeyStore
	newProvider func(assist.Settings, assist.KeyStore) (assist.Provider, error)
	mu          sync.Mutex
	jobs        map[string]*assistJob
	order       []string
}

type assistJob struct {
	ID      string         `json:"id"`
	State   string         `json:"state"` // running, done, failed, cancelled
	Result  *assist.Result `json:"result,omitempty"`
	Error   string         `json:"error,omitempty"`
	Started time.Time      `json:"startedAt"`
	cancel  context.CancelFunc
}

const maxAssistJobs = 20

func (s *Server) cancelAssistJobs() {
	s.assist.mu.Lock()
	defer s.assist.mu.Unlock()
	for _, job := range s.assist.jobs {
		if job.State == "running" {
			job.cancel()
		}
	}
}

type assistSettingsView struct {
	Settings   assist.Settings `json:"settings"`
	Configured bool            `json:"configured"`
	Local      bool            `json:"local"`
	// KeyStored is true when the keychain holds a key for the selected kind.
	// The key itself is never returned.
	KeyStored bool `json:"keyStored"`
	// Installed reports which subscription CLIs are on PATH.
	Installed map[string]bool `json:"installed"`
}

func (s *Server) assistSettings() (assist.Settings, error) { return assist.LoadSettings(s.store.Dir()) }

func (s *Server) assistView(settings assist.Settings) assistSettingsView {
	view := assistSettingsView{Settings: settings, Configured: settings.Configured(), Local: settings.Local(), Installed: map[string]bool{}}
	for _, name := range []string{"claude", "codex"} {
		_, err := exec.LookPath(name)
		view.Installed[name] = err == nil
	}
	if settings.Kind == assist.KindOpenAI || settings.Kind == assist.KindAnthropic {
		key, err := s.assist.keys.Get(settings.Kind)
		view.KeyStored = err == nil && key != ""
	}
	return view
}

func (s *Server) handleAssistSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.assistSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.assistView(settings))
}

func (s *Server) handlePutAssistSettings(w http.ResponseWriter, r *http.Request) {
	var settings assist.Settings
	if err := readBody(w, r, &settings); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if err := assist.SaveSettings(s.store.Dir(), settings); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.assistView(settings))
}

func (s *Server) handlePutAssistKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key string `json:"key"`
	}
	if err := readBody(w, r, &req); err != nil || req.Key == "" {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	settings, err := s.assistSettings()
	if err != nil || (settings.Kind != assist.KindOpenAI && settings.Kind != assist.KindAnthropic) {
		writeError(w, http.StatusConflict, "choose an API provider before storing a key")
		return
	}
	if err := s.assist.keys.Set(settings.Kind, req.Key); err != nil {
		// The keychain error is not shown: it can be long and the fix is the same.
		writeError(w, http.StatusConflict, "this system's keychain is not available; name an environment variable holding the key instead")
		return
	}
	writeJSON(w, http.StatusOK, s.assistView(settings))
}

func (s *Server) handleDeleteAssistKey(w http.ResponseWriter, r *http.Request) {
	settings, err := s.assistSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.assist.keys.Delete(settings.Kind); err != nil {
		writeError(w, http.StatusConflict, "could not remove the stored key")
		return
	}
	writeJSON(w, http.StatusOK, s.assistView(settings))
}

// provider builds the configured provider or explains why there is none.
func (s *Server) provider() (assist.Provider, assist.Settings, int, error) {
	settings, err := s.assistSettings()
	if err != nil {
		return nil, settings, http.StatusInternalServerError, err
	}
	if !settings.Configured() {
		return nil, settings, http.StatusConflict, errAssistOff
	}
	p, err := s.assist.newProvider(settings, s.assist.keys)
	if err != nil {
		return nil, settings, http.StatusConflict, err
	}
	return p, settings, 0, nil
}

type assistError string

func (e assistError) Error() string { return string(e) }

const errAssistOff = assistError("the assistant is not set up; choose a provider in Settings")

// handleAssistTest sends a fixed message that contains no dataset data.
func (s *Server) handleAssistTest(w http.ResponseWriter, r *http.Request) {
	p, settings, status, err := s.provider()
	if err != nil {
		writeError(w, status, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	if _, err := p.Complete(ctx, assist.Request{System: "You are a connection test.", Prompt: "Reply with the single word: ok"}); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "provider": p.Describe(), "local": settings.Local()})
}

type assistGoal struct {
	Goal       string `json:"goal"`
	PromptHash string `json:"promptHash"`
}

// assistRequest builds the exact request for a dataset from its issue scan.
func (s *Server) assistRequest(r *http.Request, goal string) (assist.Request, int, error) {
	id := r.PathValue("id")
	ds, err := s.bindingDataset(r.Context(), id)
	if err != nil {
		return assist.Request{}, http.StatusNotFound, err
	}
	profile, err := s.profileDataset(r.Context(), id)
	if err != nil {
		return assist.Request{}, http.StatusNotFound, err
	}
	scan := InspectProfile(ds.Name, profile, false)
	draft, err := generate.FromInspect(scan)
	if err != nil {
		return assist.Request{}, http.StatusUnprocessableEntity, err
	}
	req, err := assist.BuildRequest(assist.Input{Goal: goal, Profile: scan, Draft: draft})
	if err != nil {
		return assist.Request{}, http.StatusUnprocessableEntity, err
	}
	return req, 0, nil
}

// handleAssistPrompt returns exactly what a refinement would send, so the app
// can show it before the first request. Nothing is sent.
func (s *Server) handleAssistPrompt(w http.ResponseWriter, r *http.Request) {
	var body assistGoal
	if err := readBody(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	p, settings, status, err := s.provider()
	if err != nil {
		writeError(w, status, err.Error())
		return
	}
	req, status, err := s.assistRequest(r, body.Goal)
	if err != nil {
		s.datasetErrorStatus(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"provider": p.Describe(), "local": settings.Local(), "request": req,
		"hash": assist.Hash(req), "bytes": len(req.System) + len(req.Prompt),
	})
}

// handleAssistGenerate starts a refinement job. The caller must send the hash
// of the prompt it showed the user; a different prompt is refused.
func (s *Server) handleAssistGenerate(w http.ResponseWriter, r *http.Request) {
	var body assistGoal
	if err := readBody(w, r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid body")
		return
	}
	p, _, status, err := s.provider()
	if err != nil {
		writeError(w, status, err.Error())
		return
	}
	req, status, err := s.assistRequest(r, body.Goal)
	if err != nil {
		s.datasetErrorStatus(w, status, err)
		return
	}
	if body.PromptHash != assist.Hash(req) {
		writeError(w, http.StatusConflict, "the data changed since the prompt was shown; review it again")
		return
	}
	s.assist.mu.Lock()
	for _, job := range s.assist.jobs {
		if job.State == "running" {
			s.assist.mu.Unlock()
			writeError(w, http.StatusConflict, "a refinement is already running")
			return
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &assistJob{ID: uuid.NewString(), State: "running", Started: time.Now(), cancel: cancel}
	if s.assist.jobs == nil {
		s.assist.jobs = map[string]*assistJob{}
	}
	s.assist.jobs[job.ID] = job
	s.assist.order = append(s.assist.order, job.ID)
	for len(s.assist.order) > maxAssistJobs {
		delete(s.assist.jobs, s.assist.order[0])
		s.assist.order = s.assist.order[1:]
	}
	s.assist.mu.Unlock()

	go func() {
		defer cancel()
		result, err := assist.Refine(ctx, p, req)
		s.assist.mu.Lock()
		defer s.assist.mu.Unlock()
		switch {
		case ctx.Err() != nil:
			job.State = "cancelled"
		case err != nil:
			job.State, job.Error = "failed", err.Error()
		default:
			job.State, job.Result = "done", result
		}
	}()
	writeJSON(w, http.StatusAccepted, map[string]string{"jobId": job.ID})
}

func (s *Server) handleAssistJob(w http.ResponseWriter, r *http.Request) {
	s.assist.mu.Lock()
	job, ok := s.assist.jobs[r.PathValue("id")]
	var snapshot assistJob
	if ok {
		snapshot = *job
	}
	s.assist.mu.Unlock()
	if !ok {
		writeError(w, http.StatusNotFound, "no such job")
		return
	}
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Server) handleCancelAssistJob(w http.ResponseWriter, r *http.Request) {
	s.assist.mu.Lock()
	defer s.assist.mu.Unlock()
	job, ok := s.assist.jobs[r.PathValue("id")]
	if !ok {
		writeError(w, http.StatusNotFound, "no such job")
		return
	}
	if job.State == "running" {
		job.cancel()
		job.State = "cancelled"
	}
	writeJSON(w, http.StatusOK, map[string]string{"state": job.State})
}

// datasetErrorStatus reports an error from building a dataset's request.
func (s *Server) datasetErrorStatus(w http.ResponseWriter, status int, err error) {
	if status == http.StatusNotFound {
		s.datasetError(w, err)
		return
	}
	writeError(w, status, err.Error())
}
