# Security & Stability Fixes — Design

**Date:** 2026-05-03  
**Sprint:** P0/P1 security and resource-leak hardening

---

## Context

An audit of the Datamancer backend identified 7 confirmed issues in the server, importer, and scheduler layers. All are independent changes with no new dependencies.

---

## Fix 1: Request body size limit

**File:** `src/backend/server/server.go` — `readBody`  
**Problem:** Unbounded `json.NewDecoder(r.Body).Decode(v)` on every handler allows an attacker (or malfunctioning client) to exhaust process memory.  
**Fix:** Add `http.MaxBytesReader(w, r.Body, 4<<20)` (4 MB) inside `readBody`. Signature changes to `readBody(w http.ResponseWriter, r *http.Request, v interface{}) error`. All 17 call sites in `handlers.go` updated.  
**Error handling:** `http.MaxBytesReader` returns a descriptive error when the limit is exceeded; surface that as a 400 Bad Request, not 500.

---

## Fix 2: SQL injection guard in importer

**File:** `src/backend/importer/importer.go` — `selectQuery`  
**Problem:** `source.Query` is passed to the database driver verbatim. A crafted recipe or UI payload can run `DROP TABLE`, `UPDATE`, or arbitrary DDL/DML.  
**Fix:** In `selectQuery`, when `source.Query != ""`, validate it starts with `SELECT` (case-insensitive, after trimming whitespace). Return an error for any other prefix. Import is a read-only operation.  
**Test:** Add a test in `source_test.go` covering `SELECT`, `select`, mixed-case, leading whitespace, and rejected verbs (`INSERT`, `DROP`, `UPDATE`, `DELETE`, `CREATE`).

---

## Fix 3: CORS origin restriction

**File:** `src/backend/server/server.go` — `corsMiddleware`  
**Problem:** `Access-Control-Allow-Origin: *` allows any web page the user visits to make authenticated requests to the locally-bound backend API.  
**Fix:** Replace `*` with an origin allowlist check. Trusted origins:
- `tauri://localhost` — Tauri WebView in production
- `http://localhost` prefix with any port — Vite dev server

If `Origin` is absent or untrusted, omit the `Access-Control-Allow-Origin` header (browser treats that as CORS denied). Preflight (`OPTIONS`) returns 204 only for trusted origins.

---

## Fix 4: Internal error message sanitization

**File:** `src/backend/server/server.go` (new helper) + `src/backend/server/handlers.go` (18 call sites)  
**Problem:** `writeError(w, 500, err.Error())` exposes raw store/SQL error strings including file paths, table names, and SQL schema fragments.  
**Fix:** Add helper to `server.go`:
```go
func (s *Server) internalError(w http.ResponseWriter, err error) {
    log.Printf("ERROR: %v", err)
    writeError(w, http.StatusInternalServerError, "internal server error")
}
```
Replace all 18 instances of `writeError(w, http.StatusInternalServerError, err.Error())` in `handlers.go` with `s.internalError(w, err)`.

---

## Fix 5: Route `executeRun` through the scheduler

**Files:** `src/backend/server/handlers.go`  
**Problem:** `go s.executeRun(run, wf)` spawns a raw goroutine that bypasses the scheduler entirely — no concurrency control via `QueueLocalTransform`, no panic recovery, and cancel (`CancelByRun`) always returns false.  
**Fix:**
1. Change `executeRun` signature to `executeRun(ctx context.Context, run *domain.Run, wf *domain.Workflow) error`.
2. Add `ctx.Err()` checks at each step loop boundary to honour cancellation.
3. In `handleRun`, replace raw goroutine with:
```go
_, err = s.sched.Submit(
    scheduler.QueueLocalTransform,
    func(ctx context.Context) error {
        return s.executeRun(ctx, run, wf)
    },
    scheduler.WithIDs(run.ID, wf.ID, ""),
)
```
`CancelByRun(run.ID)` resolves to `job_<runID>` which is now registered — cancel will work correctly.

---

## Fix 6: Dataset cache eviction (FIFO cap)

**File:** `src/backend/server/server.go`  
**Problem:** `s.datasets map[string]*domain.Dataset` grows without bound — each `cacheDataset` call adds an entry that is never removed.  
**Fix:** Add `datasetKeys []string` to `Server` tracking insertion order. In `cacheDataset`, append to the slice; when `len > maxDatasetCacheSize` (20), delete the oldest key from both slice and map. Existing entries are updated in-place (slice not re-appended).

---

## Fix 7: Scheduler completed-job TTL cleanup

**File:** `src/backend/scheduler/scheduler.go` — `runJob`  
**Problem:** `s.jobs map[string]*Job` accumulates every completed/failed/cancelled job for the process lifetime.  
**Fix:** At the end of `runJob`, after setting terminal state, spawn a cleanup goroutine:
```go
go func(id string) {
    time.Sleep(5 * time.Minute)
    s.mu.Lock()
    delete(s.jobs, id)
    s.mu.Unlock()
}(j.ID)
```
Jobs remain queryable for 5 minutes after completion (sufficient for any polling UI), then are freed.

---

## Success criteria

- `go test ./src/backend/...` passes with new tests for body limit, SQL guard, and CORS helper.
- `grep 'writeError.*err.Error()' src/backend/server/handlers.go` returns 0 matches.
- `go build ./...` is clean.
- Manual smoke: cancel a workflow run from the UI; the run status transitions to `cancelled`.
