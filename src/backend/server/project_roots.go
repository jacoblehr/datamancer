package server

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/store"

	"github.com/google/uuid"
)

// errProjectRoot marks a project root the user must change: not absolute, a
// file, or already another project's root.
var errProjectRoot = errors.New("project folder")

// projectsBase is where projects go when no folder is chosen: ~/Datamancer, or
// DATAMANCER_PROJECTS_DIR.
func projectsBase() (string, error) {
	if dir := os.Getenv("DATAMANCER_PROJECTS_DIR"); dir != "" {
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine home directory: %w", err)
	}
	return filepath.Join(home, "Datamancer"), nil
}

// defaultProjectRoot is an unused folder under projectsBase named after the
// project.
func defaultProjectRoot(name string) (string, error) {
	base, err := projectsBase()
	if err != nil {
		return "", err
	}
	// Drop characters folders cannot hold ("Sample: orders" -> "Sample orders").
	clean := strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || r < 32 {
			return ' '
		}
		return r
	}, name)), " ")
	// One folder under base: IsLocal refuses "", ".." and, on Windows,
	// device names such as NUL or CON.
	folder := "Project"
	if clean != "." && filepath.IsLocal(clean) {
		folder = clean
	}
	for i := 1; ; i++ {
		dir := filepath.Join(base, folder)
		if i > 1 {
			dir = fmt.Sprintf("%s %d", dir, i)
		}
		if _, err := os.Lstat(dir); os.IsNotExist(err) {
			return dir, nil
		} else if err != nil {
			return "", err
		}
	}
}

// removeEmptyProjectFolders removes a discarded project's folders. os.Remove
// refuses a directory with anything in it, so no file is ever deleted.
func removeEmptyProjectFolders(p *domain.Project) {
	if p.Directory == "" {
		return
	}
	for _, dir := range []string{p.DatasetsDir(), filepath.Join(p.Directory, "workflows"), p.Directory} {
		_ = os.Remove(dir)
	}
}

// prepareProjectRoot creates root/workflows and root/datasets.
func prepareProjectRoot(p *domain.Project) error {
	if !filepath.IsAbs(p.Directory) {
		return fmt.Errorf("%w must be an absolute path", errProjectRoot)
	}
	p.Directory = filepath.Clean(p.Directory)
	if info, err := os.Stat(p.Directory); err == nil && !info.IsDir() {
		return fmt.Errorf("%w %s is a file", errProjectRoot, p.Directory)
	}
	if err := os.MkdirAll(p.Directory, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(p.Directory)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, dir := range []string{"workflows", "datasets"} {
		if err := root.Mkdir(dir, 0o755); err != nil && !os.IsExist(err) {
			return err
		}
		info, err := root.Lstat(dir)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("%w: %s must be a directory, not a symlink or other file", errProjectRoot, dir)
		}
	}
	return nil
}

// createProject makes a project rooted at p.Directory (a new folder under
// projectsBase when empty) and adopts recipe files already in its workflows
// folder, so opening a cloned project brings its workflows with it.
func (s *Server) createProject(p *domain.Project) ([]*domain.Workflow, error) {
	if p.Directory == "" {
		root, err := defaultProjectRoot(p.Name)
		if err != nil {
			return nil, err
		}
		p.Directory = root
	}
	if err := prepareProjectRoot(p); err != nil {
		return nil, err
	}
	if p.Name == "" {
		p.Name = filepath.Base(p.Directory)
	}
	projects, err := s.store.ListProjects()
	if err != nil {
		return nil, err
	}
	for _, other := range projects {
		if other.Directory == p.Directory {
			return nil, fmt.Errorf("%w %s is already the project %q", errProjectRoot, p.Directory, other.Name)
		}
	}
	p.ID = uuid.New().String()
	p.CreatedAt = time.Now()
	if err := s.store.SaveProject(p); err != nil {
		return nil, err
	}
	files, err := store.RecipeFiles(p)
	if err != nil {
		return nil, err
	}
	var adopted []*domain.Workflow
	for _, path := range files {
		wf, err := s.store.AdoptRecipeFile(p.ID, path)
		if err != nil {
			return adopted, fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		adopted = append(adopted, wf)
	}
	return adopted, nil
}

// ensureProjectRoots gives projects created before project folders existed a
// root under projectsBase and writes their workflows' recipe files there.
func (s *Server) ensureProjectRoots() {
	projects, err := s.store.ListProjects()
	if err != nil {
		log.Printf("server: list projects: %v", err)
		return
	}
	for _, p := range projects {
		if p.Directory != "" {
			continue
		}
		root, err := defaultProjectRoot(p.Name)
		if err == nil {
			p.Directory = root
			err = prepareProjectRoot(p)
		}
		if err == nil {
			err = s.store.SaveProject(p)
		}
		if err != nil {
			log.Printf("server: give project %q a folder: %v", p.Name, err)
			continue
		}
		workflows, err := s.store.ListWorkflowsByProject(p.ID)
		if err != nil {
			log.Printf("server: list workflows of %q: %v", p.Name, err)
			continue
		}
		for _, wf := range workflows {
			if err := s.store.SaveWorkflow(wf); err != nil {
				log.Printf("server: write recipe file for %q: %v", wf.Name, err)
			}
		}
	}
}
