// Refinery backend sidecar entry point.
// Starts an HTTP IPC server on a random port and prints "PORT=<n>" to stdout
// so the Tauri shell can discover and proxy to it.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"refinery/src/backend/backup"
	"refinery/src/backend/events"
	"refinery/src/backend/scheduler"
	"refinery/src/backend/server"
	"refinery/src/backend/store"
)

func main() {
	dataDir, err := resolveDataDir()
	if err != nil {
		log.Fatalf("refinery-backend: resolve data dir: %v", err)
	}
	// refinery-backend restore <archive>: restore a backup into the (empty)
	// data directory, then exit. Run while the app is closed.
	if len(os.Args) == 3 && os.Args[1] == "restore" {
		if err := backup.Restore(os.Args[2], dataDir); err != nil {
			log.Fatalf("refinery-backend: %v", err)
		}
		log.Printf("refinery-backend: restored %s into %s", os.Args[2], dataDir)
		return
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		log.Fatalf("refinery-backend: create data dir: %v", err)
	}

	dbPath := filepath.Join(dataDir, "refinery.db")
	st, err := store.Open(dbPath)
	if err != nil {
		log.Fatalf("refinery-backend: open store: %v", err)
	}
	defer st.Close()

	hub := events.New()

	sched := scheduler.New()

	srv := server.New(st, hub, sched)
	go func() {
		// Reclaim disk from superseded run intermediates and orphaned files.
		if result, err := srv.CollectGarbage(context.Background()); err != nil {
			log.Printf("refinery-backend: garbage collection: %v", err)
		} else if result.DeletedDatasets+result.DeletedFiles > 0 {
			log.Printf("refinery-backend: garbage collection freed %d bytes (%d datasets, %d files)",
				result.FreedBytes, result.DeletedDatasets, result.DeletedFiles)
		}
	}()
	log.Printf("refinery-backend: starting, db=%s", dbPath)

	if err := srv.Start(); err != nil {
		log.Fatalf("refinery-backend: serve: %v", err)
	}
}

// resolveDataDir returns the application data directory.
// Precedence: REFINERY_DATA_DIR env var → ~/.refinery
func resolveDataDir() (string, error) {
	if d := os.Getenv("REFINERY_DATA_DIR"); d != "" {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine home directory: %w", err)
	}
	return filepath.Join(home, ".refinery"), nil
}
