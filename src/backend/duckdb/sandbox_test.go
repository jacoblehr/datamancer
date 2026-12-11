package duckdb

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSandboxBlocksFileAccessButRunsQueries(t *testing.T) {
	s, err := OpenSandbox()
	if err != nil {
		t.Fatalf("OpenSandbox: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	ctx := context.Background()

	secret := filepath.Join(t.TempDir(), "secret.csv")
	if err := os.WriteFile(secret, []byte("a\n1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out.csv")

	if err := s.CreateTableAs(ctx, "ok", "SELECT 1 AS x UNION ALL SELECT 2"); err != nil {
		t.Fatalf("plain SELECT failed in sandbox: %v", err)
	}
	if err := s.CreateTableAs(ctx, "chained", "SELECT sum(x) AS total FROM ok"); err != nil {
		t.Fatalf("reading sandbox tables failed: %v", err)
	}

	blocked := map[string]string{
		"read_csv":         "SELECT * FROM read_csv_auto(" + quoteLiteral(secret) + ")",
		"implicit file":    "SELECT * FROM " + quoteLiteral(secret),
		"read_text":        "SELECT * FROM read_text(" + quoteLiteral(secret) + ")",
		"re-enable access": "SET enable_external_access = true",
		"copy to file":     "COPY ok TO " + quoteLiteral(out),
		"attach":           "ATTACH " + quoteLiteral(filepath.Join(t.TempDir(), "x.db")),
	}
	for name, q := range blocked {
		var err error
		if q[:6] == "SELECT" {
			err = s.CreateTableAs(ctx, "leak", q)
		} else {
			err = s.ExecSQL(ctx, q)
		}
		if err == nil {
			t.Errorf("%s: expected sandbox to block %q", name, q)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("COPY wrote a file from the sandbox")
	}
}
