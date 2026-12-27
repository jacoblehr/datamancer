package store

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/recipe"
	"github.com/google/uuid"
)

// A project workflow is a recipe file, <root>/workflows/<name>.recipe.yaml.
// The file is its definition: name, inputs and steps. The workflows table
// keeps runtime state beside it (ID, project, revision, remembered inputs,
// captured fingerprints and column roles) and a copy of what was last
// written. Reads apply the file over that copy, so edits made outside the app
// (a text editor, git) are what runs.

const recipeSuffix = ".recipe.yaml"

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// recipeFileFor picks an unused leaf in the opened workflows directory.
func recipeFileFor(root *os.Root, name string) (string, error) {
	base := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if base == "" {
		base = "workflow"
	}
	for i := 1; ; i++ {
		file := base
		if i > 1 {
			file = fmt.Sprintf("%s-%d", base, i)
		}
		leaf := file + recipeSuffix
		if _, err := root.Lstat(leaf); os.IsNotExist(err) {
			return leaf, nil
		} else if err != nil {
			return "", err
		}
	}
}

// openWorkflows keeps operations rooted in the explicitly selected project and
// refuses a workflows directory redirected through a symlink.
func openWorkflows(p *domain.Project, create bool) (*os.Root, error) {
	project, err := os.OpenRoot(p.Directory)
	if err != nil {
		return nil, err
	}
	defer project.Close()
	if create {
		if err := project.Mkdir("workflows", 0o755); err != nil && !os.IsExist(err) {
			return nil, err
		}
	}
	info, err := project.Lstat("workflows")
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("project workflows must be a directory, not a symlink or other file")
	}
	return project.OpenRoot("workflows")
}

type recipeQueryer interface {
	QueryRow(string, ...any) *sql.Row
}

// workflowRecipe checks the recorded path against its owning project, then
// supplies a rooted handle and a single filename for subsequent operations.
func (s *Store) workflowRecipe(q recipeQueryer, wf *domain.Workflow) (*os.Root, string, error) {
	if wf.RecipePath == "" {
		return nil, "", nil
	}
	p, err := s.scanProject(q.QueryRow(`SELECT data FROM projects WHERE id = ?`, wf.ProjectID))
	if err != nil {
		return nil, "", err
	}
	leaf, err := filepath.Rel(p.WorkflowsDir(), wf.RecipePath)
	if p.Directory == "" || err != nil || !filepath.IsLocal(leaf) || filepath.Base(leaf) != leaf || !strings.HasSuffix(leaf, recipeSuffix) {
		return nil, "", fmt.Errorf("workflow recipe must be a .recipe.yaml file in the project's workflows directory")
	}
	root, err := openWorkflows(p, false)
	return root, leaf, err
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
	root, err := openWorkflows(project, true)
	if err != nil {
		return err
	}
	defer root.Close()
	leaf, err := recipeFileFor(root, wf.Name)
	if err != nil {
		return err
	}
	wf.RecipePath = filepath.Join(project.WorkflowsDir(), leaf)
	return nil
}

// stagedRecipe is a recipe written beside its file and not yet published. A nil
// value stands for a workflow without a recipe file.
type stagedRecipe struct {
	root      *os.Root
	tmp, leaf string
}

// publish atomically replaces the recipe file with the staged text.
func (r *stagedRecipe) publish() error {
	if r == nil {
		return nil
	}
	return r.root.Rename(r.tmp, r.leaf)
}

// discard removes anything left unpublished.
func (r *stagedRecipe) discard() {
	if r != nil {
		_ = r.root.Remove(r.tmp) // already gone once published
		r.root.Close()
	}
}

// previous reads the recipe file publish would replace; nil means there is none.
func (r *stagedRecipe) previous() ([]byte, error) {
	if r == nil {
		return nil, nil
	}
	text, err := r.root.ReadFile(r.leaf)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return text, err
}

// restore puts back what previous returned.
func (r *stagedRecipe) restore(text []byte) error {
	if r == nil {
		return nil
	}
	if text == nil {
		return r.root.Remove(r.leaf)
	}
	if err := writeTemp(r.root, r.tmp, string(text)); err != nil {
		return err
	}
	return r.publish()
}

func (s *Store) stageRecipeFile(q recipeQueryer, wf *domain.Workflow) (*stagedRecipe, error) {
	root, leaf, err := s.workflowRecipe(q, wf)
	if err != nil || root == nil {
		return nil, err
	}
	staged := &stagedRecipe{root: root, tmp: ".recipe-" + uuid.NewString() + ".tmp", leaf: leaf}
	text, err := recipe.Encode(wf)
	if err == nil {
		err = writeTemp(root, staged.tmp, text)
	}
	if err != nil {
		staged.discard()
		return nil, err
	}
	return staged, nil
}

func writeTemp(root *os.Root, name, text string) error {
	tmp, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := tmp.WriteString(text); err != nil {
		tmp.Close()
		return err
	}
	return tmp.Close()
}

// applyRecipeFile replaces wf's definition with its recipe file. Captured
// fingerprints and column roles, which a recipe does not hold, carry over by
// input ID and column name.
func (s *Store) applyRecipeFile(q recipeQueryer, wf *domain.Workflow) error {
	root, leaf, err := s.workflowRecipe(q, wf)
	if err != nil || root == nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(leaf)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("workflow recipe must be a regular file")
	}
	text, err := root.ReadFile(leaf)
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
	if err := s.applyRecipeFile(s.db, wf); err != nil {
		return nil, err
	}
	return wf, s.saveWorkflowRow(wf)
}

// RecipeFiles lists regular recipe files in the project's workflows directory.
func RecipeFiles(project *domain.Project) ([]string, error) {
	root, err := openWorkflows(project, false)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasSuffix(e.Name(), recipeSuffix) {
			paths = append(paths, filepath.Join(project.WorkflowsDir(), e.Name()))
		}
	}
	return paths, nil
}
