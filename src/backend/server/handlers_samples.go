package server

import (
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	"refinery/src/backend/domain"
	"refinery/src/backend/recipe"
	"refinery/src/backend/samples"

	"github.com/google/uuid"
)

// SampleProject is what installing a sample pack created.
type SampleProject struct {
	Project   *domain.Project    `json:"project"`
	Workflows []*domain.Workflow `json:"workflows"`
	Datasets  []*domain.Dataset  `json:"datasets"`
	// Dir holds the extracted data files, for re-selecting them later.
	Dir string `json:"dir"`
}

// handleListSamples lists the sample packs for the gallery.
func (s *Server) handleListSamples(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, samples.All)
}

// handleInstallSample creates a project from an embedded sample pack: its
// data files are extracted under <data>/samples/<pack> and imported, and its
// recipes become workflows with their starting inputs already selected.
func (s *Server) handleInstallSample(w http.ResponseWriter, r *http.Request) {
	pack, ok := samples.Lookup(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "unknown sample")
		return
	}
	result, err := s.installSample(r, pack)
	if err != nil {
		if result != nil && result.Project != nil {
			_ = s.store.DeleteProject(result.Project.ID)
		}
		s.internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (s *Server) installSample(r *http.Request, pack samples.Pack) (*SampleProject, error) {
	project := &domain.Project{ID: uuid.New().String(), Name: pack.ProjectName, Sample: pack.ID, CreatedAt: time.Now()}
	if err := s.store.SaveProject(project); err != nil {
		return nil, err
	}
	result := &SampleProject{Project: project, Dir: filepath.Join(s.store.Dir(), "samples", pack.ID)}
	if err := pack.Extract(result.Dir); err != nil {
		return result, err
	}
	names, err := pack.DataFiles()
	if err != nil {
		return result, err
	}
	byFile := map[string]string{}
	for _, name := range names {
		ds, err := s.importDataset(r.Context(), domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: filepath.Join(result.Dir, name)}, project.ID)
		if err != nil {
			return result, fmt.Errorf("import sample %s: %w", name, err)
		}
		summary := datasetSummary(ds)
		result.Datasets = append(result.Datasets, &summary)
		byFile[name] = ds.ID
	}
	for _, rec := range pack.Recipes {
		text, err := pack.Read(rec.File)
		if err != nil {
			return result, err
		}
		wf, err := recipe.Unmarshal(string(text))
		if err != nil {
			return result, fmt.Errorf("sample recipe %s: %w", rec.File, err)
		}
		wf.ID = uuid.New().String()
		wf.ProjectID = project.ID
		wf.Version = 1
		wf.SelectedInputs = map[string]string{}
		for input, file := range rec.Inputs {
			key := input
			if key == "" {
				key = domain.SelectedPrimaryInput
			}
			wf.SelectedInputs[key] = byFile[file]
		}
		if err := s.store.SaveWorkflow(wf); err != nil {
			return result, err
		}
		result.Workflows = append(result.Workflows, wf)
	}
	return result, nil
}
