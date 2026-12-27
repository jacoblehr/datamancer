package store

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"datamancer/src/backend/domain"
)

// Each breaker makes one stage of a workflow save fail for real.
var saveFailures = map[string]func(t *testing.T, s *Store, recipePath string){
	"database write": func(t *testing.T, s *Store, _ string) {
		exec(t, s,
			`CREATE TRIGGER fail_insert BEFORE INSERT ON workflows BEGIN SELECT RAISE(ABORT, 'forced'); END`,
			`CREATE TRIGGER fail_update BEFORE UPDATE ON workflows BEGIN SELECT RAISE(ABORT, 'forced'); END`)
	},
	// A deferred foreign key violation is only reported by COMMIT.
	"database commit": func(t *testing.T, s *Store, _ string) {
		exec(t, s,
			`PRAGMA foreign_keys = ON`,
			`CREATE TABLE parent (id INTEGER PRIMARY KEY)`,
			`CREATE TABLE child (parent_id INTEGER REFERENCES parent(id) DEFERRABLE INITIALLY DEFERRED)`,
			`CREATE TRIGGER fail_insert AFTER INSERT ON workflows BEGIN INSERT INTO child VALUES (1); END`,
			`CREATE TRIGGER fail_update AFTER UPDATE ON workflows BEGIN INSERT INTO child VALUES (1); END`)
	},
}

func exec(t *testing.T, s *Store, statements ...string) {
	t.Helper()
	for _, statement := range statements {
		if _, err := s.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
}

func recipeStore(t *testing.T) (*Store, *domain.Project, *domain.Workflow) {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	project := &domain.Project{Name: "p", Directory: t.TempDir()}
	if err := s.SaveProject(project); err != nil {
		t.Fatal(err)
	}
	wf := &domain.Workflow{Name: "before", ProjectID: project.ID, Version: 1,
		SelectedInputs: map[string]string{domain.SelectedPrimaryInput: "primary"}}
	if err := s.SaveWorkflow(wf); err != nil {
		t.Fatal(err)
	}
	// A hand-written comment shows the previous bytes survive, not a re-encoding.
	text := readText(t, wf.RecipePath)
	if err := os.WriteFile(wf.RecipePath, []byte("# kept\n"+text), 0o644); err != nil {
		t.Fatal(err)
	}
	return s, project, wf
}

func readText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func record(t *testing.T, s *Store, id string) string {
	t.Helper()
	var row string
	if err := s.db.QueryRow(`SELECT version || name || updated_at || data FROM workflows WHERE id = ?`, id).Scan(&row); err != nil {
		t.Fatal(err)
	}
	return row
}

func assertOnlyRecipe(t *testing.T, project *domain.Project, count int) {
	t.Helper()
	entries, err := os.ReadDir(project.WorkflowsDir())
	if err != nil || len(entries) != count {
		t.Fatalf("workflows directory: %v, %v; want %d entries", entries, err, count)
	}
}

func bindReference(wf *domain.Workflow) (bool, error) {
	wf.Name = "after"
	wf.InputContracts = append(wf.InputContracts, domain.InputContract{ID: "lookup", Name: "lookup", Required: true})
	wf.SelectedInputs["lookup"] = "reference"
	return true, nil
}

func TestFailedWorkflowSaveChangesNeitherStore(t *testing.T) {
	for name, breakSave := range saveFailures {
		t.Run(name, func(t *testing.T) {
			s, project, wf := recipeStore(t)
			file, row := readText(t, wf.RecipePath), record(t, s, wf.ID)
			breakSave(t, s, wf.RecipePath)
			assertUnchanged := func() {
				t.Helper()
				if got := readText(t, wf.RecipePath); got != file {
					t.Errorf("recipe changed:\n%s", got)
				}
				if got := record(t, s, wf.ID); got != row {
					t.Errorf("record changed: %s", got)
				}
				assertOnlyRecipe(t, project, 1)
			}

			if _, err := s.EditWorkflow(context.Background(), wf.ID, bindReference); err == nil {
				t.Fatal("edit succeeded")
			}
			assertUnchanged()

			replacement := *wf
			replacement.Name = "after"
			if err := s.SaveWorkflow(&replacement); err == nil {
				t.Fatal("save succeeded")
			}
			assertUnchanged()

			added := &domain.Workflow{Name: "new", ProjectID: project.ID, Version: 1}
			if err := s.SaveWorkflow(added); err == nil {
				t.Fatal("create succeeded")
			}
			assertUnchanged()

			// The connection is usable again once the fault is gone.
			exec(t, s, `DROP TRIGGER fail_insert`, `DROP TRIGGER fail_update`)
			if _, err := s.EditWorkflow(context.Background(), wf.ID, bindReference); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFailedRecipePublishRestoresRecord(t *testing.T) {
	s, _, wf := recipeStore(t)
	row := record(t, s, wf.ID)
	_, err := s.EditWorkflow(context.Background(), wf.ID, func(edited *domain.Workflow) (bool, error) {
		// A directory in the file's place lets staging succeed and the rename fail.
		if err := os.Remove(wf.RecipePath); err != nil {
			return false, err
		}
		if err := os.MkdirAll(filepath.Join(wf.RecipePath, "occupied"), 0o755); err != nil {
			return false, err
		}
		return bindReference(edited)
	})
	if err == nil {
		t.Fatal("edit succeeded")
	}
	if got := record(t, s, wf.ID); got != row {
		t.Errorf("record changed: %s", got)
	}
}

// A crash after COMMIT and before the rename leaves the old file beside the new
// record.
func TestCrashBeforePublishKeepsPreviousRecipe(t *testing.T) {
	s, _, wf := recipeStore(t)
	file := readText(t, wf.RecipePath)
	if _, err := s.EditWorkflow(context.Background(), wf.ID, bindReference); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wf.RecipePath, []byte(file), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetWorkflow(wf.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "before" || len(got.InputContracts) != 0 {
		t.Fatalf("definition = %q %#v", got.Name, got.InputContracts)
	}
}
