package server

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"

	"datamancer/src/backend/domain"
)

// A profile saved before blank counts existed would read as "0 blank". Reading
// it again must recompute it from the snapshot, and keep the result.
func TestSavedProfileFromBeforeBlankCountsIsRecomputed(t *testing.T) {
	dir := t.TempDir()
	s, closeServer := lifecycleServer(t, filepath.Join(dir, "datamancer.db"))
	defer closeServer()
	ds := replayImport(t, s, dir, "blank.csv", "id,name\n1,Ada\n   ,Barbara\n")
	old := &domain.Profile{DatasetID: ds.ID, TotalRows: 2, ColumnProfiles: []domain.ColumnProfile{{Name: "id"}}, Issues: []domain.Issue{}}
	if err := s.store.SaveProfile(old); err != nil {
		t.Fatal(err)
	}

	rec := serve(s, http.MethodGet, "/profile/"+ds.ID, "")
	var p domain.Profile
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if p.Version != domain.ProfileVersion || p.ColumnProfiles[0].BlankCount != 1 {
		t.Fatalf("saved profile was not recomputed: %+v", p)
	}
	saved, err := s.store.GetProfile(ds.ID)
	if err != nil || saved.Version != domain.ProfileVersion {
		t.Fatalf("recomputed profile was not saved: %v %+v", err, saved)
	}
}
