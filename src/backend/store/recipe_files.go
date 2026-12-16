package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/recipe"
)

// A project workflow is a recipe file, <root>/workflows/<name>.recipe.yaml.
// The file is its definition: name, inputs and steps. The workflows table
// keeps runtime state beside it (ID, project, revision, remembered inputs,
// captured fingerprints and column roles) and a copy of what was last
// written. Reads apply the file over that copy, so edits made outside the app
// (a text editor, git) are what runs.

const recipeSuffix = ".recipe.yaml"

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// recipeFileFor picks an unused file name in dir for a workflow name.
func recipeFileFor(dir, name string) string {
	base := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if base == "" {
		base = "workflow"
	}
	for i := 1; ; i++ {
		file := base
		if i > 1 {
			file = fmt.Sprintf("%s-%d", base, i)
		}
		path := filepath.Join(dir, file+recipeSuffix)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return path
		}
	}
}

// assignRecipePath gives a new project workflow its recipe file.
func (s *Store) assignRecipePath(wf *domain.Workflow) error {
	if wf.RecipePath != "" || wf.ProjectID == "" {
		return nil
	}
	project, err := s.GetProject(wf.ProjectID)
	if errors.Is(err, ErrNotFound) {
		return nil // the record keeps the definition, as for scratch workflows
	}
	if err != nil {
		return err
	}
	if project.Directory == "" {
		return nil
	}
	dir := project.WorkflowsDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	wf.RecipePath = recipeFileFor(dir, wf.Name)
	return nil
}

// writeRecipeFile replaces the workflow's recipe file atomically.
func writeRecipeFile(wf *domain.Workflow) error {
	if wf.RecipePath == "" {
		return nil
	}
	text, err := recipe.Encode(wf)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(wf.RecipePath), ".recipe-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(text); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), wf.RecipePath)
}

// applyRecipeFile replaces wf's definition with its recipe file. Captured
// fingerprints and column roles, which a recipe does not hold, carry over by
// input ID and column name.
func applyRecipeFile(wf *domain.Workflow) error {
	if wf.RecipePath == "" {
		return nil
	}
	text, err := os.ReadFile(wf.RecipePath)
	if err != nil {
		return fmt.Errorf("recipe file %s: %w", wf.RecipePath, err)
	}
	def, err := recipe.Decode(string(text))
	if err != nil {
		return fmt.Errorf("recipe file %s: %w", wf.RecipePath, err)
	}
	for i := range def.Steps {
		if def.Steps[i].ID == "" {
			def.Steps[i].ID = fmt.Sprintf("step-%d", i+1)
		}
	}
	known := map[string]domain.InputContract{}
	for _, c := range wf.InputContracts {
		known[c.ID] = c
	}
	for i, c := range def.InputContracts {
		old, ok := known[c.ID]
		if !ok {
			continue
		}
		def.InputContracts[i].Fingerprint = old.Fingerprint
		roles := map[string]string{}
		for _, col := range old.Schema {
			roles[col.Name] = col.Role
		}
		for j, col := range c.Schema {
			def.InputContracts[i].Schema[j].Role = roles[col.Name]
		}
	}
	wf.Name, wf.Steps, wf.InputContracts = def.Name, def.Steps, def.InputContracts
	wf.RecipeError = ""
	return nil
}

// AdoptRecipeFile registers an existing recipe file as a workflow of the
// project without rewriting it, so its comments and layout survive until the
// workflow is next edited in the app.
func (s *Store) AdoptRecipeFile(projectID, path string) (*domain.Workflow, error) {
	wf := &domain.Workflow{ProjectID: projectID, RecipePath: path, Version: 1}
	if err := applyRecipeFile(wf); err != nil {
		return nil, err
	}
	return wf, s.saveWorkflowRow(wf)
}

// RecipeFiles lists the recipe files in dir.
func RecipeFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), recipeSuffix) {
			paths = append(paths, filepath.Join(dir, e.Name()))
		}
	}
	return paths, nil
}
