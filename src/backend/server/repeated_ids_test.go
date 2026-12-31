package server

import (
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
)

// Run and publish a file with two independent ID observations. The observations
// follow file column order, don't hide whole-row duplicates, and can't change
// publish readiness or the exact bytes written by the same run.
func TestRepeatedIDsObserveAndPublishTheSameOutput(t *testing.T) {
	f := newPublishFixture(t)
	const csv = "z_key,customer_id,name\nz0,00124,Ada\nz1,124,Alan\nz2,1240,Grace\nz0,00124,Ada\nz4,1241,Linus\nz5,1242,Barbara\nz6,1243,Claude\n"
	inputs := map[string]string{"_primary": f.importRepeatedIDFile(csv).ID}
	run := f.run(f.wf.ID, inputs)
	before := f.state(f.wf.ID, inputs)
	if before.State != publishReady {
		t.Fatalf("before observations: state = %s, want ready", before.State)
	}
	out := filepath.Join(f.dir, "out.csv")
	if code, _ := f.publish(f.wf.ID, run.ID, out, false); code != http.StatusOK {
		t.Fatalf("initial publish: status %d", code)
	}
	got := f.observe(run)
	want := []runObservation{
		{Type: duckdb.AffectedKindRepeatedID, Column: "z_key", Rows: 2},
		{Type: duckdb.AffectedKindRepeatedID, Column: "customer_id", Rows: 2},
		{Type: duckdb.AffectedKindDuplicateRows, Rows: 2},
	}
	if !slices.Equal(got.Still, want) {
		t.Fatalf("still = %+v, want %+v", got.Still, want)
	}
	page := f.repeatedIDPage(got.OutputDatasetID, "customer_id", 0)
	if !slices.Equal(page.RowIndexes, []int64{0, 3}) || len(page.Rows) != 2 {
		t.Fatalf("customer_id rows = %+v", page)
	}
	for _, row := range page.Rows {
		if row["customer_id"] != "00124" {
			t.Fatalf("customer_id was not preserved: %v", row)
		}
	}
	if f.read(out) != csv {
		t.Fatal("checking observations changed the published bytes")
	}
	if code, res := f.publish(f.wf.ID, run.ID, out, true); code != http.StatusOK || res.State != publishPublished || f.read(out) != csv {
		t.Fatalf("publish after observations: status %d, state %s, bytes %q", code, res.State, f.read(out))
	}
}

// Only exact non-blank values count; the threshold uses non-blank rows as its
// denominator. Neither exactly half nor a majority qualifies.
func TestRepeatedIDsIgnoreExactnessLookalikesBlanksAndFrequentReferences(t *testing.T) {
	f := newPublishFixture(t)
	const csv = "customer_id,half_key,order_id,code,name\n124,ref,A,x,n0\n00124,ref,A,x,n1\nCase,k1,A,c1,n2\ncase,k2,B,c2,n3\n A,,B,c3,n4\nA ,,A,c4,n5\n,,D,c5,n6\n, ,E,c6,n7\n   , ,F,c7,n8\n   ,,G,c8,n9\n"
	run := f.run(f.wf.ID, map[string]string{"_primary": f.importRepeatedIDFile(csv).ID})
	got := f.observe(run)
	for _, line := range got.Still {
		if line.Type == duckdb.AffectedKindRepeatedID {
			t.Errorf("unexpected observation: %+v", line)
		}
	}
	if want := (runObservation{Type: duckdb.AffectedKindBlank, Column: "customer_id", Rows: 4}); !slices.Contains(got.Still, want) {
		t.Errorf("the four blank IDs should have their own line: %+v", got.Still)
	}
	for _, column := range []string{"customer_id", "half_key", "order_id", "code"} {
		if page := f.repeatedIDPage(got.OutputDatasetID, column, 0); page.Total != 0 || len(page.Rows) != 0 {
			t.Errorf("unexpected repeated IDs for %q: %+v", column, page)
		}
	}
}

// Interleave first and last members in the snapshot and include a group that
// crosses the 100-row boundary. Paging must neither skip nor repeat a member.
func TestRepeatedIDsPageInGroupOrder(t *testing.T) {
	f := newPublishFixture(t)
	const groups = 55
	const repeats = 2*groups + 1
	var csv strings.Builder
	csv.WriteString("customer_id,name\n")
	for i := range groups {
		fmt.Fprintf(&csv, "R%03d,first%d\n", i, i)
	}
	for i := range repeats + 1 {
		fmt.Fprintf(&csv, "U%03d,only%d\n", i, i)
	}
	for i := range groups {
		fmt.Fprintf(&csv, "R%03d,last%d\n", i, i)
	}
	csv.WriteString("R000,third0\n")
	input := f.importRepeatedIDFile(csv.String())
	run := f.run(f.wf.ID, map[string]string{"_primary": input.ID})
	got := f.observe(run)
	wantLine := runObservation{Type: duckdb.AffectedKindRepeatedID, Column: "customer_id", Rows: repeats}
	if len(got.Still) != 1 || got.Still[0] != wantLine {
		t.Fatalf("still = %+v, want %+v", got.Still, wantLine)
	}
	lastStart := int64(groups + repeats + 1)
	want := []int64{0, lastStart, lastStart + groups}
	for i := int64(1); i < groups; i++ {
		want = append(want, i, lastStart+i)
	}
	for offset := 0; offset <= 200; offset += 100 {
		page := f.repeatedIDPage(got.OutputDatasetID, "customer_id", offset)
		wantPage := want[min(offset, repeats):min(offset+100, repeats)]
		if page.Total != repeats || len(page.Rows) != len(wantPage) || !slices.Equal(page.RowIndexes, wantPage) {
			t.Errorf("page at offset %d: total %d, positions %v, want %v", offset, page.Total, page.RowIndexes, wantPage)
		}
	}
}

// With the same column on both sides, removing the only repeated pair merits
// a fixed line (and no repeated ID line in the output).
func TestRepeatedIDsCanBeFixedBySteps(t *testing.T) {
	f := newPublishFixture(t)
	f.addStep(f.wf.ID, map[string]any{"op": "dedup_rows"})
	input := f.importRepeatedIDFile("customer_id,name\n00124,Ada\n1,Alan\n2,Grace\n00124,Ada\n3,Linus\n")
	got := f.observe(f.run(f.wf.ID, map[string]string{"_primary": input.ID}))
	want := runObservation{Type: duckdb.AffectedKindRepeatedID, Column: "customer_id"}
	if len(got.Still) != 0 || !slices.Contains(got.Fixed, want) {
		t.Fatalf("still = %+v, fixed = %+v, want %+v fixed", got.Still, got.Fixed, want)
	}
}

func (f *publishFixture) importRepeatedIDFile(csv string) domain.Dataset {
	f.t.Helper()
	path := filepath.Join(f.dir, "customers.csv")
	f.write(path, csv)
	return f.importFile(path)
}

func (f *publishFixture) repeatedIDPage(datasetID, column string, offset int) duckdb.AffectedRowsPage {
	f.t.Helper()
	var page duckdb.AffectedRowsPage
	lifecycleRequest(f.t, f.s, http.MethodPost, "/datasets/"+datasetID+"/affected-rows",
		duckdb.AffectedRowsQuery{Kind: duckdb.AffectedKindRepeatedID, Column: column, Offset: offset, Limit: 100}, &page)
	return page
}
