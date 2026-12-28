// Datamancer backend.
//
//	datamancer-backend serve           serve the desktop app: an authenticated HTTP
//	                                 IPC server on a random loopback port; prints
//	                                 TOKEN=<hex> and PORT=<n> for the Tauri shell
//	datamancer-backend run ...         run a recipe headlessly (see runCommand);
//	                                 --dry-run runs it on a scratch copy
//	datamancer-backend test ...        check a recipe, optionally against cases
//	datamancer-backend inspect|steps   machine-readable helpers for scripts and agents
//	                                 (see agent_cmds.go)
//	datamancer-backend --help          list the commands; a bare invocation prints the
//	                                 same list and fails. Neither, nor any
//	                                 subcommand's --help, touches a directory
//	datamancer-backend automate       watch configured inboxes without a window
//	datamancer-backend version        print the version (also --version)
//	datamancer-backend restore <file>  restore a backup into the data directory
//	datamancer-backend restore --verify <file>
//	                                 check a backup without restoring it
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"datamancer/src/backend/backup"
	"datamancer/src/backend/datalock"
	"datamancer/src/backend/domain"
	"datamancer/src/backend/duckdb"
	"datamancer/src/backend/events"
	"datamancer/src/backend/server"
	"datamancer/src/backend/store"
)

// Exit codes of the run command.
const (
	exitOK          = 0
	exitFailed      = 1
	exitNeedsReview = 2 // the input's columns need a mapping decision
	exitDrift       = 3 // --fail-on-drift rejected the input, or a check step failed; nothing was exported
	exitUsage       = 64
)

// version is set by scripts/build-sidecar.mjs from tauri.conf.json; a plain
// "go build" leaves the fallback.
var version = "devel"

func main() { os.Exit(dispatch(os.Args[1:])) }

const usage = `usage: datamancer-backend <command>

  serve                        serve the desktop app (started by the desktop shell)
  run ...                      run a recipe headlessly
  test ...                     check a recipe, optionally against cases
  inspect ...                  scan an input file
  steps [--json | --schema]    list the recipe step types
  automate                     watch configured inboxes without a window
  restore [--verify] <archive> restore or check a backup
  version                      print the version (also --version)

Use "datamancer-backend <command> --help" for details.`

const (
	serveUsage    = "usage: datamancer-backend serve\n\nServes the desktop app on a random loopback port and prints TOKEN and PORT.\nData directory: DATAMANCER_DATA_DIR, default ~/.datamancer."
	automateUsage = "usage: datamancer-backend automate\n\nWatches the configured inboxes until interrupted.\nData directory: DATAMANCER_DATA_DIR, default ~/.datamancer."
	restoreUsage  = "usage: datamancer-backend restore [--verify] <archive>\n\nRestores a backup into the data directory (DATAMANCER_DATA_DIR, default ~/.datamancer).\nWith --verify, checks the archive without restoring it."
	versionUsage  = "usage: datamancer-backend version\n\nPrints the version; a build from source without the build script prints devel."
	testUsage     = "usage: datamancer-backend test --recipe FILE [--cases DIR] [--json]"
	stepsUsage    = "usage: datamancer-backend steps [--json | --schema]"
	inspectUsage  = "usage: datamancer-backend inspect --input FILE [--samples | --draft [--out FILE] [--json]]"
)

func isHelp(arg string) bool {
	return arg == "-h" || arg == "--h" || arg == "-help" || arg == "--help"
}

func dispatch(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return exitUsage
	}
	command, rest := args[0], args[1:]
	if command == "help" || isHelp(command) {
		fmt.Println(usage)
		return exitOK
	}
	// Help is answered before anything opens or creates a directory. run
	// prints its own from its flag set, which does neither.
	help := map[string]string{
		"serve": serveUsage, "automate": automateUsage, "restore": restoreUsage,
		"test": testUsage, "steps": stepsUsage, "inspect": inspectUsage,
		"version": versionUsage, "--version": versionUsage,
	}
	if text, ok := help[command]; ok && slices.ContainsFunc(rest, isHelp) {
		fmt.Println(text)
		return exitOK
	}
	switch command {
	case "version", "--version":
		if len(rest) == 0 {
			fmt.Println("datamancer-backend " + version)
			return exitOK
		}
	case "run":
		return runCommand(rest)
	case "test":
		return testCommand(rest)
	case "steps":
		return stepsCommand(rest)
	case "inspect":
		return inspectCommand(rest)
	case "serve":
		if len(rest) == 0 {
			return withDataDir(func(dataDir string) int {
				runDesktop(dataDir)
				return exitOK
			})
		}
	case "automate":
		if len(rest) == 0 {
			return withDataDir(func(dataDir string) int {
				return commandResult(runAutomationWorker(dataDir))
			})
		}
	case "restore":
		// Verification needs no data directory.
		if len(rest) == 2 && rest[0] == "--verify" {
			return commandResult(verifyArchive(rest[1]))
		}
		// A leading dash is a mistyped flag, not an archive name.
		if len(rest) == 1 && !strings.HasPrefix(rest[0], "-") {
			return withDataDir(func(dataDir string) int {
				return commandResult(restoreArchive(rest[0], dataDir))
			})
		}
	}
	if text, ok := help[command]; ok {
		fmt.Fprintln(os.Stderr, text)
	} else {
		fmt.Fprintln(os.Stderr, usage)
	}
	return exitUsage
}

func withDataDir(fn func(dataDir string) int) int {
	dataDir, err := resolveDataDir()
	if err != nil {
		return commandResult(fmt.Errorf("resolve data dir: %w", err))
	}
	return fn(dataDir)
}

func commandResult(err error) int {
	if err != nil {
		log.Printf("datamancer-backend: %v", err)
		return exitFailed
	}
	return exitOK
}

func verifyArchive(archive string) error {
	if err := backup.Verify(archive); err != nil {
		return err
	}
	log.Printf("datamancer-backend: %s is a complete, readable backup", archive)
	return nil
}

func restoreArchive(archive, dataDir string) error {
	if err := backup.Restore(archive, dataDir); err != nil {
		return err
	}
	log.Printf("datamancer-backend: restored %s into %s", archive, dataDir)
	return nil
}

func runDesktop(dataDir string) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx = stopWithParent(ctx)
	lock, err := datalock.Acquire(dataDir)
	if err != nil {
		log.Fatalf("datamancer-backend: %v", err)
	}
	// Hold the lease until process exit rather than unlocking here:
	// asynchronous jobs submitted by HTTP handlers can outlive the HTTP
	// server's shutdown, and the OS releases the lock when the process ends.
	defer runtime.KeepAlive(lock)
	srv, closeAll, err := openStore(dataDir)
	if err != nil {
		log.Fatalf("datamancer-backend: %v", err)
	}
	defer closeAll()
	gcDone := make(chan struct{})
	go func() {
		defer close(gcDone)
		// Reclaim disk from superseded run intermediates and orphaned files.
		if result, err := srv.CollectGarbage(ctx); err != nil {
			log.Printf("datamancer-backend: garbage collection: %v", err)
		} else if result.DeletedDatasets+result.DeletedFiles > 0 {
			log.Printf("datamancer-backend: garbage collection freed %d bytes (%d datasets, %d files)",
				result.FreedBytes, result.DeletedDatasets, result.DeletedFiles)
		}
	}()
	// Stop the automation loop before closing the shared engine and store.
	automationDone := make(chan struct{})
	go func() {
		defer close(automationDone)
		srv.RunAutomations(ctx, 10*time.Second)
	}()
	log.Printf("datamancer-backend: starting, data=%s", dataDir)
	err = srv.Serve(ctx)
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		// Shutdown may have timed out with a handler still writing. Let the OS
		// release the lock on process exit rather than unlock under that handler.
		log.Fatalf("datamancer-backend: serve: %v", err)
	}
	stop()
	<-automationDone
	<-gcDone
	log.Printf("datamancer-backend: stopped")
}

// runAutomationWorker runs the configured inboxes without the desktop shell.
// The desktop and worker must not share an open data directory.
func runAutomationWorker(dataDir string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv, closeAll, err := open(dataDir)
	if err != nil {
		return err
	}
	// Deferred first so it is logged after the store is closed.
	defer log.Printf("datamancer-backend: stopped")
	defer closeAll()
	log.Printf("datamancer-backend: watching configured inboxes, data=%s", dataDir)
	srv.RunAutomations(ctx, 10*time.Second)
	return nil
}

// stopWithParent cancels ctx when stdin reaches end of file, if stdin is a
// pipe. The desktop shell spawns the backend with a piped stdin that closes
// when the app exits (cleanly or not), so the backend then shuts down
// gracefully instead of being orphaned.
func stopWithParent(ctx context.Context) context.Context {
	info, err := os.Stdin.Stat()
	if err != nil || info.Mode()&os.ModeNamedPipe == 0 {
		return ctx
	}
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		log.Printf("datamancer-backend: parent closed stdin; shutting down")
		cancel()
	}()
	return ctx
}

// open opens the data directory's store and a server over it.
func open(dataDir string) (*server.Server, func(), error) {
	lock, err := datalock.Acquire(dataDir)
	if err != nil {
		return nil, nil, err
	}
	srv, closeStore, err := openStore(dataDir)
	if err != nil {
		_ = lock.Close()
		return nil, nil, err
	}
	return srv, func() {
		closeStore()
		_ = lock.Close()
	}, nil
}

// openStore requires the caller to hold the directory's writer lock.
func openStore(dataDir string) (*server.Server, func(), error) {
	if err := backup.CheckRestorePending(dataDir); err != nil {
		return nil, nil, err
	}
	st, err := store.Open(filepath.Join(dataDir, backup.DatabaseName))
	if err != nil {
		return nil, nil, fmt.Errorf("open store: %w", err)
	}
	srv, err := server.New(st, events.New())
	if err != nil {
		_ = st.Close()
		return nil, nil, err
	}
	return srv, func() {
		_ = srv.Close()
		_ = st.Close()
	}, nil
}

// runCommand implements:
//
//	datamancer-backend run --recipe r.yaml --input march.csv [--input prices=p.csv]
//	                     --out clean.csv [--data-dir DIR] [--fail-on-drift] [--report run.html]
//	                     [--readiness-report ready.html]
//
// --out may contain {yyyy}, {mm}, {dd}, {yyyy-mm}, {yyyy-mm-dd} (today) and
// {input} (the primary input's file name without extension).
//
// It keeps its own data directory (default ~/.datamancer-cli, never the desktop
// app's) so the contract captured by the first run, the drift baseline and
// the step cache persist between scheduled runs.
func runCommand(args []string) int {
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	recipePath := flags.String("recipe", "", "workflow recipe (YAML, workflow.v1)")
	inputs := inputFlags{}
	flags.Var(&inputs, "input", "input file (CSV, Parquet, XLSX or JSON); repeat as NAME=FILE for inputs used by join/union steps")
	output := flags.String("out", "", "output file (.csv, .xlsx or .parquet)")
	targetFile := flags.String("target-file", "", "JSON SQLite export target (instead of --out)")
	dataDir := flags.String("data-dir", "", "data directory (default ~/.datamancer-cli)")
	failOnDrift := flags.Bool("fail-on-drift", false, "reject input drift before export and exit 3")
	reportPath := flags.String("report", "", "also write an HTML run report containing cell values (written for failed runs too)")
	readinessPath := flags.String("readiness-report", "", "also write a shareable HTML readiness report without cell values, keys or file paths (written for failed runs too)")
	lineagePath := flags.String("lineage", "", "also write an OpenLineage run event (JSON; written for failed runs too)")
	asJSON := flags.Bool("json", false, "print a JSON run summary on stdout (exit codes are unchanged)")
	dry := flags.Bool("dry-run", false, "run on a scratch copy and print JSON with the first --limit result rows; nothing is written or remembered")
	limit := flags.Int("limit", 10, "with --dry-run: rows of the result to return (1-100)")
	const usageLine = "usage: datamancer-backend run --recipe FILE --input FILE [--input NAME=FILE ...] (--out FILE | --target-file JSON | --dry-run) [--data-dir DIR] [--fail-on-drift] [--report FILE] [--readiness-report FILE] [--lineage FILE] [--json]"
	flags.Usage = func() {} // errors and help are printed below
	parseErr := flags.Parse(args)
	if errors.Is(parseErr, flag.ErrHelp) {
		fmt.Println(usageLine)
		flags.SetOutput(os.Stdout)
		flags.PrintDefaults()
		return exitOK
	}
	if parseErr == nil && *dry {
		if *recipePath == "" || len(inputs) == 0 || *limit < 1 || *limit > 100 || flags.NArg() != 0 ||
			*output != "" || *targetFile != "" || *dataDir != "" || *failOnDrift || *reportPath != "" || *readinessPath != "" || *lineagePath != "" {
			fmt.Fprintln(os.Stderr, "usage: datamancer-backend run --dry-run --recipe FILE --input FILE [--input NAME=FILE ...] [--limit N]")
			return exitUsage
		}
		return dryRun(*recipePath, inputs, *limit)
	}
	problem := ""
	switch {
	case parseErr != nil:
		problem = "" // the flag package already named it
	case *recipePath == "":
		problem = "missing --recipe"
	case len(inputs) == 0:
		problem = "missing --input"
	case *output == "" && *targetFile == "":
		problem = "need exactly one of --out or --target-file (or --dry-run)"
	case *output != "" && *targetFile != "":
		problem = "--out and --target-file cannot be combined"
	case *readinessPath != "" && server.CheckReportPath(*readinessPath) != nil:
		problem = "--readiness-report must end in .html or .htm"
	case flags.NArg() != 0:
		problem = "unexpected argument " + strconv.Quote(flags.Arg(0))
	}
	if parseErr != nil || problem != "" {
		if problem != "" {
			fmt.Fprintln(os.Stderr, "run: "+problem)
		}
		fmt.Fprintln(os.Stderr, usageLine)
		return exitUsage
	}
	var target *domain.DatasetSource
	if *targetFile != "" {
		var err error
		target, err = readDatabaseTarget(*targetFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "datamancer: target:", err)
			return exitUsage
		}
	}
	// Expand every destination once, so the paths checked are the paths written.
	now := time.Now()
	expand := func(path string) string { return server.ExpandOutputTemplate(path, inputs[""], now) }
	outPath, reportFile, readinessFile, lineageFile := expand(*output), expand(*reportPath), expand(*readinessPath), expand(*lineagePath)
	// Refuse before the data directory is opened, so nothing has run or changed.
	for _, destination := range []struct{ flag, path string }{
		{"--out", outPath}, {"--report", reportFile}, {"--readiness-report", readinessFile}, {"--lineage", lineageFile},
	} {
		if destination.path == "" {
			continue
		}
		written := destination.path
		// The export makes --out absolute; the reports are written to the path as given.
		if destination.flag == "--out" {
			abs, err := filepath.Abs(written)
			if err != nil {
				fmt.Fprintln(os.Stderr, "datamancer:", err)
				return exitFailed
			}
			written = abs
		}
		if input, same, err := inputSameAs(written, inputs); err != nil {
			fmt.Fprintln(os.Stderr, "datamancer:", err)
			return exitFailed
		} else if same {
			fmt.Fprintf(os.Stderr, "run: %s %q is the same file as --input %q; choose a different %s path\n", destination.flag, destination.path, input, destination.flag)
			return exitUsage
		}
	}
	if *dataDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, "datamancer: cannot determine home directory:", err)
			return exitFailed
		}
		*dataDir = filepath.Join(home, ".datamancer-cli")
	}
	protected := []destination{{flag: "--recipe", path: *recipePath}, {flag: "--out", path: outPath}, {flag: "--target-file", path: *targetFile}}
	if target != nil {
		protected = append(protected, databaseFiles("--target-file database", sqliteTargetPath(target))...)
	}
	// Also covers a datamancer.db that links out of the data directory.
	protected = append(protected, databaseFiles("--data-dir database", filepath.Join(*dataDir, backup.DatabaseName))...)
	if problem := reportClash(protected, *dataDir, reportFile, readinessFile, lineageFile); problem != "" {
		fmt.Fprintln(os.Stderr, "run: "+problem)
		return exitUsage
	}
	text, err := os.ReadFile(*recipePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "datamancer:", err)
		return exitFailed
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv, closeAll, err := open(*dataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "datamancer:", err)
		return exitFailed
	}
	defer closeAll()
	result, err := srv.RunHeadlessInputs(ctx, string(text), inputs, outPath, server.HeadlessOptions{FailOnDrift: *failOnDrift, Target: target})
	if result != nil && result.Run != nil {
		if *reportPath != "" {
			writeRunReport(srv, result, err, reportFile)
		}
		if *readinessPath != "" {
			// Like --report, a failure here does not change the exit code.
			if err := srv.WriteReadinessReport(result.Run, readinessFile); err != nil {
				fmt.Fprintln(os.Stderr, "datamancer: readiness report:", err)
			}
		}
		if *lineagePath != "" {
			writeLineage(ctx, srv, result, inputs, target, err, lineageFile)
		}
		printDrift(result.Run.Drift)
		// Rejected runs report emptied values too: they can explain, or hide, findings.
		for _, line := range server.StepWarnings(result.Run) {
			fmt.Fprintln(os.Stderr, "datamancer: "+line)
		}
	}
	if *asJSON {
		if jsonErr := writeJSON(summarizeRun(result, err)); jsonErr != nil {
			fmt.Fprintln(os.Stderr, "datamancer:", jsonErr)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "datamancer:", err)
		return runExitCode(err)
	}
	run := result.Run
	fmt.Fprintf(os.Stderr, "datamancer: %d rows in → %d %s → %s\n", run.Metrics.RowsIn, run.Metrics.RowsOut, run.OutputLabel(), result.Output)
	return exitOK
}

// inputSameAs reports the input that is the same file as output, however either
// is spelled (relative path, symlink, hard link, letter case or a CSV or Parquet
// pattern that matches it). Inputs are made absolute first, as RunHeadlessInputs
// does; output must be the path that will be written.
func inputSameAs(output string, inputs inputFlags) (string, bool, error) {
	stat := func(path string) (os.FileInfo, error) {
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		return os.Stat(abs)
	}
	outInfo, err := os.Stat(output)
	if err != nil {
		return "", false, nil // nothing there to overwrite
	}
	for _, input := range inputs {
		files := []string{input}
		// The importer reads these two formats through DuckDB, which expands patterns.
		if ext := strings.ToLower(filepath.Ext(input)); ext == ".csv" || ext == ".parquet" {
			abs, err := filepath.Abs(input)
			if err != nil {
				return "", false, err
			}
			matches, err := duckdb.Glob(context.Background(), abs)
			if err != nil {
				return "", false, err
			}
			files = append(files, matches...)
		}
		for _, file := range files {
			if info, err := stat(file); err == nil && os.SameFile(outInfo, info) {
				return input, true, nil
			}
		}
	}
	return "", false, nil
}

// destination is a file run writes, or one a report must not replace.
type destination struct {
	flag, path string
	replaces   bool // renamed into place: a symlink there is replaced, not followed
}

// databaseFiles lists a SQLite database and the files SQLite keeps beside it,
// under the name given and, if that is a symlink, the file it leads to.
func databaseFiles(flag, path string) []destination {
	if path == "" || path == ":memory:" {
		return nil
	}
	var files []destination
	for _, name := range linkChain(path) {
		for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
			files = append(files, destination{flag: flag, path: name + suffix})
		}
	}
	return files
}

// sqliteTargetPath is the file the exporter's SQLite driver opens for target.
func sqliteTargetPath(target *domain.DatasetSource) string {
	path := target.DSN
	if path == "" {
		path = target.FilePath
	}
	if !strings.HasPrefix(path, "file:") {
		if i := strings.IndexByte(path, '?'); i >= 1 {
			path = path[:i]
		}
		return path
	}
	path = strings.TrimPrefix(path, "file:")
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	if rest, ok := strings.CutPrefix(path, "//"); ok { // empty or localhost authority
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			path = rest[i:]
		}
	}
	if unescaped, err := url.PathUnescape(path); err == nil {
		path = unescaped
	}
	// A Windows drive letter in a file URI starts after its leading slash.
	if len(path) >= 3 && path[0] == '/' && filepath.VolumeName(path[1:]) != "" {
		path = path[1:]
	}
	return filepath.FromSlash(path)
}

// reportClash explains why a report would replace a protected file or another
// report, or would be written into the data directory, or returns "". The
// reports are written after --out, in the order --report, --readiness-report,
// --lineage. Devices and pipes keep nothing, so they never clash.
func reportClash(protected []destination, dataDir, report, readiness, lineage string) string {
	reports := []destination{{"--report", report, false}, {"--readiness-report", readiness, true}, {"--lineage", lineage, false}}
	clash := func(later, earlier destination) string {
		return fmt.Sprintf("%s %q is the same file as %s %q; choose a different %s path", later.flag, later.path, earlier.flag, earlier.path, later.flag)
	}
	for i, later := range reports {
		if later.path == "" {
			continue
		}
		info, statErr := os.Stat(later.path)
		if statErr == nil && !info.Mode().IsRegular() {
			continue
		}
		chain := linkChain(later.path)
		sameAsExisting := func(path string) bool {
			other, err := os.Stat(path)
			return err == nil && statErr == nil && os.SameFile(info, other)
		}
		// Protected files are refused however the report reaches them.
		for _, kept := range protected {
			if kept.path != "" && (sameAsExisting(kept.path) || slices.ContainsFunc(linkChain(kept.path), func(name string) bool {
				return slices.ContainsFunc(chain, func(other string) bool { return sameName(name, other) })
			})) {
				return clash(later, kept)
			}
		}
		if file, inside := inDataDir(dataDir, chain, info); inside {
			if file != "" {
				return fmt.Sprintf("%s %q is the same file as %q in the data directory %q; choose a different %s path", later.flag, later.path, file, dataDir, later.flag)
			}
			return fmt.Sprintf("%s %q is inside the data directory %q; choose a different %s path", later.flag, later.path, dataDir, later.flag)
		}
		// Between reports, refuse only if the later write lands on the earlier one.
		reached := chain
		if later.replaces {
			reached = chain[:1]
		}
		for _, earlier := range reports[:i] {
			if earlier.path == "" {
				continue
			}
			names := linkChain(earlier.path)
			written := names[len(names)-1]
			if earlier.replaces {
				written = names[0]
			}
			if slices.ContainsFunc(reached, func(name string) bool { return sameName(name, written) }) ||
				!earlier.replaces && !later.replaces && sameAsExisting(earlier.path) {
				return clash(later, earlier)
			}
		}
	}
	return ""
}

// inDataDir reports whether any name in chain lies in dataDir, which need not
// exist yet, or whether info (nil for a new file) is a file there under another
// name, which it then returns.
func inDataDir(dataDir string, chain []string, info os.FileInfo) (string, bool) {
	raw := dataDir
	if !filepath.IsAbs(raw) {
		if wd, err := os.Getwd(); err == nil {
			raw = wd + string(os.PathSeparator) + raw
		}
	}
	// The store joins (and so cleans) its paths; the lock does not.
	for _, root := range []string{realPath(raw, 0), realPath(filepath.Clean(raw), 0)} {
		rootInfo, rootErr := os.Stat(root)
		for _, name := range chain {
			for {
				if sameName(name, root) {
					return "", true
				}
				if other, err := os.Stat(name); err == nil && rootErr == nil && os.SameFile(other, rootInfo) {
					return "", true
				}
				parent := filepath.Dir(name)
				if parent == name {
					break
				}
				name = parent
			}
		}
		if info == nil {
			continue
		}
		found := ""
		// Unreadable entries are skipped: the run could not replace them either.
		_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			if other, err := os.Stat(path); err == nil && os.SameFile(info, other) {
				found = path
				return filepath.SkipAll
			}
			return nil
		})
		if found != "" {
			return found, true
		}
	}
	return "", false
}

// realPath resolves the symlinks in an absolute path as far as it exists, also
// through links whose target has not been created yet.
func realPath(path string, depth int) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	trimmed := strings.TrimRightFunc(path, func(r rune) bool { return r < 128 && os.IsPathSeparator(uint8(r)) })
	dir, base := filepath.Split(trimmed)
	if dir == "" || base == "" || depth > 255 {
		return path
	}
	parent := realPath(dir, depth+1)
	name := filepath.Join(parent, base)
	target, err := os.Readlink(name)
	if err != nil {
		return name
	}
	if !filepath.IsAbs(target) {
		target = parent + string(os.PathSeparator) + target
	}
	return realPath(target, depth+1)
}

// linkChain lists the names path goes through: itself, then each symlink target,
// ending with the file a write would reach, whether or not it exists yet.
// Directories are resolved as the operating system would.
func linkChain(path string) []string {
	var names []string
	for range 40 {
		if !filepath.IsAbs(path) {
			if wd, err := os.Getwd(); err == nil {
				path = wd + string(os.PathSeparator) + path // not Join: it would cancel "link/.."
			}
		}
		dir, base := filepath.Split(path)
		dir = realPath(dir, 0)
		name := filepath.Join(dir, base)
		names = append(names, name)
		target, err := os.Readlink(name)
		if err != nil {
			break
		}
		if !filepath.IsAbs(target) {
			target = dir + string(os.PathSeparator) + target
		}
		path = target
	}
	return names
}

// sameName compares two linkChain names.
// ponytail: assumes macOS and Windows volumes ignore letter case, the default;
// probe the filesystem if case-sensitive volumes there matter.
func sameName(a, b string) bool {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// runExitCode maps a failed run to the documented exit codes.
func runExitCode(err error) int {
	switch {
	case server.IsBindingNotReady(err):
		return exitNeedsReview
	case server.IsFindingGate(err), server.IsCheckFailed(err), errors.Is(err, server.ErrInputDrift):
		return exitDrift
	default:
		return exitFailed
	}
}

// runReason names the cause behind a failed run's exit code, for --json.
func runReason(err error) string {
	switch {
	case server.IsBindingNotReady(err):
		return "needs-review"
	case server.IsFindingGate(err):
		return "gate"
	case server.IsCheckFailed(err):
		return "check"
	case errors.Is(err, server.ErrInputDrift):
		return "drift"
	default:
		return "failed"
	}
}

// writeRunReport writes the HTML run report, for failed runs too; a report
// failure is printed but does not change the run's exit code.
func writeRunReport(srv *server.Server, result *server.HeadlessResult, runErr error, path string) {
	written := ""
	if runErr == nil {
		written = result.Output
	}
	html, err := srv.RunReport(result.Run, written)
	if err == nil {
		err = os.WriteFile(path, html, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "datamancer: report:", err)
	}
}

// writeLineage writes the run's OpenLineage event; like the report, a
// failure is printed but does not change the run's exit code.
func writeLineage(ctx context.Context, srv *server.Server, result *server.HeadlessResult, inputs inputFlags, target *domain.DatasetSource, runErr error, path string) {
	event, err := srv.LineageEvent(ctx, result, inputs, target, runErr)
	if err == nil {
		err = os.WriteFile(path, append(event, '\n'), 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "datamancer: lineage:", err)
	}
}

func printDrift(drift []domain.DriftWarning) {
	for _, w := range drift {
		column := w.Column
		if column == "" {
			column = "dataset"
		}
		if w.InputID != "" {
			column = w.InputID + "." + column
		}
		fmt.Fprintf(os.Stderr, "datamancer: drift: %s: %s\n", column, w.Message)
	}
}

func readDatabaseTarget(path string) (*domain.DatasetSource, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	decoder := json.NewDecoder(io.LimitReader(file, 64<<10))
	decoder.DisallowUnknownFields()
	var target domain.DatasetSource
	if err := decoder.Decode(&target); err != nil {
		return nil, fmt.Errorf("expected a database target JSON object: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("expected exactly one database target")
	}
	if strings.TrimSpace(target.Table) == "" || target.Query != "" {
		return nil, fmt.Errorf("a table name (not a query) is required")
	}
	if target.Type != domain.DatasetSourceSQLite {
		return nil, fmt.Errorf("type must be sqlite")
	}
	if (target.FilePath == "") == (target.DSN == "") {
		return nil, fmt.Errorf("SQLite needs exactly one of filePath or dsn")
	}
	return &target, nil
}

// inputFlags collects --input FILE (the primary input) and --input NAME=FILE.
type inputFlags map[string]string

func (f inputFlags) String() string { return fmt.Sprint(map[string]string(f)) }

func (f inputFlags) Set(value string) error {
	key, path := "", value
	if name, file, ok := strings.Cut(value, "="); ok && name != "" && !strings.ContainsAny(name, `/\.`) {
		key, path = name, file
	}
	if _, dup := f[key]; dup {
		return fmt.Errorf("input %q given twice", key)
	}
	f[key] = path
	return nil
}

// resolveDataDir returns the application data directory.
// Precedence: DATAMANCER_DATA_DIR env var → ~/.datamancer
func resolveDataDir() (string, error) {
	if d := os.Getenv("DATAMANCER_DATA_DIR"); d != "" {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine home directory: %w", err)
	}
	return filepath.Join(home, ".datamancer"), nil
}
