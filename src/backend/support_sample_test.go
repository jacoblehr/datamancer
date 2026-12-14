package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSupportSample(t *testing.T) {
	sample := filepath.Join("..", "..", "examples", "sample-support")
	triage := filepath.Join(sample, "triage.recipe.yaml")
	if code := dispatch([]string{"test", "--recipe", triage, "--cases", filepath.Join(sample, "cases")}); code != exitOK {
		t.Fatalf("sample cases: exit %d", code)
	}

	work := t.TempDir()
	data := filepath.Join(work, "data")
	detail := filepath.Join(work, "detail.csv")
	if code := runCommand([]string{"--recipe", triage, "--input", filepath.Join(sample, "email-week-1.csv"),
		"--input", "chat=" + filepath.Join(sample, "chat-week-1.json"), "--out", detail, "--data-dir", data}); code != exitOK {
		t.Fatalf("triage: exit %d", code)
	}
	out := filepath.Join(work, "summary.csv")
	if code := runCommand([]string{"--recipe", filepath.Join(sample, "response-summary.recipe.yaml"),
		"--input", detail, "--out", out, "--data-dir", data}); code != exitOK {
		t.Fatalf("summary: exit %d", code)
	}
	want := "channel,response_status,tickets\nchat,on_time,2\nemail,late,1\nemail,needs_review,1\nemail,on_time,1\n"
	if got, err := os.ReadFile(out); err != nil || string(got) != want {
		t.Fatalf("summary output %q, want %q (error %v)", got, want, err)
	}
}
