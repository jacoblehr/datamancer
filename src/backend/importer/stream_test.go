package importer

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"datamancer/src/backend/domain"
)

func readStream(t *testing.T, path string) ([]string, [][]any, error) {
	t.Helper()
	stream, err := OpenStream(context.Background(), domain.DatasetSource{Type: domain.DatasetSourceFile, FilePath: path})
	if err != nil {
		return nil, nil, err
	}
	defer stream.Close()
	var rows [][]any
	for {
		row, err := stream.Next()
		if errors.Is(err, io.EOF) {
			return stream.Columns(), rows, nil
		}
		if err != nil {
			return stream.Columns(), rows, err
		}
		rows = append(rows, row)
	}
}

func TestOpenStreamFileFormats(t *testing.T) {
	cases := []struct {
		name, file, text string
		columns          []string
		rows             [][]any
	}{
		{
			name: "csv headers are made unique and non-empty", file: "a.csv",
			text:    "a,,A,a\n1,2,3,4\n",
			columns: []string{"a", "column_2", "A_2", "a_3"},
			rows:    [][]any{{"1", "2", "3", "4"}},
		},
		{
			name: "tsv", file: "a.tsv",
			text:    "name\tcity\nAda\tLondon, UK\n",
			columns: []string{"name", "city"},
			rows:    [][]any{{"Ada", "London, UK"}},
		},
		{
			name: "json array unions keys in first-seen order", file: "a.json",
			text:    `[{"id": 1, "name": "Ada"}, {"id": 2, "email": "b@x.io"}]`,
			columns: []string{"id", "name", "email"},
			rows:    [][]any{{"1", "Ada", nil}, {"2", nil, "b@x.io"}},
		},
		{
			name: "json object uses its first array and skips non-object items", file: "a.json",
			text:    `{"meta": {"n": 2}, "data": [{"id": 1}, 7, {"id": 2}], "more": [{"x": 1}]}`,
			columns: []string{"id"},
			rows:    [][]any{{"1"}, {"2"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tc.file)
			if err := os.WriteFile(path, []byte(tc.text), 0o600); err != nil {
				t.Fatal(err)
			}
			columns, rows, err := readStream(t, path)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(columns, tc.columns) {
				t.Errorf("columns = %q, want %q", columns, tc.columns)
			}
			if !reflect.DeepEqual(rows, tc.rows) {
				t.Errorf("rows = %#v, want %#v", rows, tc.rows)
			}
		})
	}
}

func TestOpenStreamRejectsUnreadableInput(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for name, path := range map[string]string{
		"unsupported extension": write("a.txt", "x\n"),
		"missing file":          filepath.Join(dir, "missing.csv"),
		"malformed json":        write("bad.json", `[{"id": 1}, {"id": `),
		"json without an array": write("scalar.json", `{"id": 1}`),
		// JSON Lines is deliberately unsupported (roadmap Phase 19 gate).
		"json lines": write("lines.json", "{\"id\": 1}\n{\"id\": 2}\n"),
	} {
		if _, _, err := readStream(t, path); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
