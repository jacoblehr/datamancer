package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Exercise main's real dispatch paths in separate OS processes without a second build.
func TestWriterLockProcess(t *testing.T) {
	if os.Getenv("DATAMANCER_TEST_WRITER_PROCESS") != "1" {
		return
	}
	for i, arg := range os.Args {
		if arg == "--" {
			os.Args = append([]string{os.Args[0]}, os.Args[i+1:]...)
			main()
			os.Exit(0)
		}
	}
	t.Fatal("missing child argument separator")
}

func writerCommand(t *testing.T, dir string, args ...string) *exec.Cmd {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, executable, append([]string{"-test.run=^TestWriterLockProcess$", "--"}, args...)...)
	cmd.Env = append(os.Environ(), "DATAMANCER_TEST_WRITER_PROCESS=1", "DATAMANCER_DATA_DIR="+dir)
	return cmd
}

func startWriter(t *testing.T, dir string) (stop func(crash bool)) {
	t.Helper()
	cmd := writerCommand(t, dir, "serve")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	t.Cleanup(func() {
		if !stopped {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	reader := bufio.NewReader(stdout)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			stopped = true
			waitErr := cmd.Wait()
			t.Fatalf("writer did not become ready: %v (%v)\n%s", err, waitErr, stderr.String())
		}
		if strings.HasPrefix(line, "PORT=") {
			break
		}
	}
	return func(crash bool) {
		t.Helper()
		stopped = true
		if crash {
			if err := cmd.Process.Kill(); err != nil {
				t.Error(err)
			}
		} else {
			_ = stdin.Close() // Same graceful stop signal as the desktop shell.
		}
		err := cmd.Wait()
		if !crash && err != nil {
			t.Fatalf("writer did not shut down gracefully: %v\n%s", err, stderr.String())
		}
	}
}

func TestDataDirectoryWriterExclusion(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "state")
	stop := startWriter(t, dir)
	recipe := filepath.Join(root, "recipe.yaml")
	if err := os.WriteFile(recipe, []byte("version: workflow.v1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "out.csv")
	for _, test := range []struct {
		name string
		args []string
	}{
		{name: "desktop", args: []string{"serve"}},
		{name: "automation", args: []string{"automate"}},
		{name: "restore", args: []string{"restore", filepath.Join(root, "missing.tar.gz")}},
		{name: "headless", args: []string{"run", "--recipe", recipe, "--input", "missing.csv", "--out", out, "--data-dir", dir}},
	} {
		t.Run(test.name, func(t *testing.T) {
			assertWriterConflict(t, dir, test.args...)
		})
	}
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("competing writer published an output or could not be checked: %v", err)
	}
	t.Run("alias", func(t *testing.T) {
		alias := filepath.Join(root, "alias")
		if err := os.Symlink(dir, alias); err != nil {
			t.Skipf("symlinks are unavailable: %v", err)
		}
		assertWriterConflict(t, alias, "automate")
	})

	// A different directory is independent. Both abrupt and graceful stops
	// permit a new writer without removing or changing the lock file.
	other := startWriter(t, filepath.Join(root, "other"))
	other(false)
	stop(true)
	startWriter(t, dir)(false)
	startWriter(t, dir)(false)
}

func TestAutomateLogsStoppedOnInterrupt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("cannot send an interrupt to a child process on Windows")
	}
	cmd := writerCommand(t, filepath.Join(t.TempDir(), "state"), "automate")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var lines []string
	scanner := bufio.NewScanner(stderr)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
		if strings.Contains(scanner.Text(), "watching configured inboxes") {
			if err := cmd.Process.Signal(os.Interrupt); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("automate did not stop cleanly: %v\n%s", err, strings.Join(lines, "\n"))
	}
	if len(lines) == 0 || !strings.HasSuffix(lines[len(lines)-1], "datamancer-backend: stopped") {
		t.Fatalf("no final stopped line:\n%s", strings.Join(lines, "\n"))
	}
}

func assertWriterConflict(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := writerCommand(t, dir, args...)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != exitFailed ||
		!bytes.Contains(out, []byte("data directory is already in use")) ||
		!bytes.Contains(out, []byte("use a different data directory")) || bytes.Contains(out, []byte("PORT=")) {
		t.Fatalf("expected actionable writer conflict before startup, got %v: %s", err, out)
	}
}
