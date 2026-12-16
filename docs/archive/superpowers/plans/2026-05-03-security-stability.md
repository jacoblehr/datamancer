# Security & Stability Fixes — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fix 7 confirmed security and resource-leak issues in the Go backend with no new dependencies.

**Architecture:** All changes are in `src/backend/server/` and `src/backend/{importer,scheduler}/`. Each task is an independent, self-contained change. Tasks can be worked in order; each compiles and tests independently.

**Tech Stack:** Go 1.25, `net/http`, `encoding/json`. No new packages.

**Spec:** `docs/superpowers/specs/2026-05-03-security-stability-design.md`

---

### Task 1: Request body size limit

**Files:**
- Modify: `src/backend/server/server.go` — `readBody` function and new constant
- Modify: `src/backend/server/handlers.go` — all 17 `readBody(r,` call sites
- Test: `src/backend/server/handlers_test.go`

**Context for implementer:**
`readBody` is at the bottom of `server.go` (around line 106). Signature: `readBody(r *http.Request, v interface{}) error`. There are 17 call sites in `handlers.go` all using `readBody(r, &something)`. The test file is `handlers_test.go`.

- [ ] **Step 1.1:** In `server.go`, add constant `const maxRequestBodyBytes = 4 << 20` and update `readBody` signature to `readBody(w http.ResponseWriter, r *http.Request, v interface{}) error`. Inside, set `r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)` before decoding. If the decoder returns an error containing "http: request body too large", return a distinct sentinel or just return the error as-is (caller checks for 400 vs 500).

- [ ] **Step 1.2:** Update `handlers.go` — change all 17 occurrences of `readBody(r,` to `readBody(w, r,`. Use your editor's find-and-replace; verify count stays at 17.

- [ ] **Step 1.3:** Write a failing test in `handlers_test.go` that POSTs a body larger than 4 MB to any endpoint and asserts HTTP 400.

  ```go
  func TestReadBodySizeLimit(t *testing.T) {
      // create a test server with the handler under test
      // POST 5MB of 'x' bytes
      // assert response status == 400
  }
  ```

- [ ] **Step 1.4:** Run `go build ./src/backend/...` — must compile clean. Fix any call-site misses.

- [ ] **Step 1.5:** Run `go test ./src/backend/server/ -run TestReadBodySizeLimit -v` — must pass.

- [ ] **Step 1.6:** Run `go test ./src/backend/server/ -v` — all existing tests still pass.

- [ ] **Step 1.7:** Commit: `fix(server): enforce 4 MB request body size limit`

---

### Task 2: SQL injection guard in importer

**Files:**
- Modify: `src/backend/importer/importer.go` — `selectQuery` function
- Test: `src/backend/importer/source_test.go` (already exists; add cases)

**Context for implementer:**
`selectQuery` is around line 305 of `importer.go`. It already validates that `Query` and `Table` are mutually exclusive. Add a SELECT-only check when `source.Query != ""`. The test file `source_test.go` already has test infrastructure.

- [ ] **Step 2.1:** Add private helper `validateSelectQuery(q string) error` in `importer.go`:
  ```go
  func validateSelectQuery(q string) error {
      if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(q)), "select") {
          return errors.New("query must be a SELECT statement")
      }
      return nil
  }
  ```
  Ensure `strings` and `errors` are imported (they likely already are).

- [ ] **Step 2.2:** In `selectQuery`, call `validateSelectQuery` before returning `source.Query`:
  ```go
  if source.Query != "" {
      if err := validateSelectQuery(source.Query); err != nil {
          return "", fmt.Errorf("importer/%s: %w", source.Type, err)
      }
      return source.Query, nil
  }
  ```

- [ ] **Step 2.3:** Write failing tests in `source_test.go`:
  ```go
  func TestSelectQuery_Validation(t *testing.T) {
      cases := []struct {
          query string
          valid bool
      }{
          {"SELECT * FROM t", true},
          {"select id from t", true},
          {"  SELECT id FROM t", true},
          {"INSERT INTO t VALUES (1)", false},
          {"DROP TABLE t", false},
          {"UPDATE t SET a=1", false},
          {"DELETE FROM t", false},
          {"CREATE TABLE t (id int)", false},
      }
      for _, c := range cases {
          src := domain.DatasetSource{Type: domain.DatasetSourceSQLite, Query: c.query}
          _, err := selectQuery(src)
          if c.valid && err != nil {
              t.Errorf("query %q should be valid, got error: %v", c.query, err)
          }
          if !c.valid && err == nil {
              t.Errorf("query %q should be rejected, got no error", c.query)
          }
      }
  }
  ```

- [ ] **Step 2.4:** Run `go test ./src/backend/importer/ -run TestSelectQuery_Validation -v` — confirm it fails before implementation, passes after.

- [ ] **Step 2.5:** Run `go test ./src/backend/importer/ -v` — all existing tests still pass.

- [ ] **Step 2.6:** Commit: `fix(importer): restrict SQL queries to SELECT statements`

---

### Task 3: CORS origin restriction

**Files:**
- Modify: `src/backend/server/server.go` — `corsMiddleware`
- Test: `src/backend/server/handlers_test.go`

**Context for implementer:**
`corsMiddleware` is around line 67 of `server.go`. It currently sets `Access-Control-Allow-Origin: *` unconditionally. Rewrite it to check the request `Origin` header.

- [ ] **Step 3.1:** Add helper `isTrustedOrigin(origin string) bool` to `server.go`:
  ```go
  func isTrustedOrigin(origin string) bool {
      return origin == "tauri://localhost" ||
          strings.HasPrefix(origin, "http://localhost:")
  }
  ```
  Add `"strings"` import if not already present.

- [ ] **Step 3.2:** Rewrite `corsMiddleware` to only set CORS headers for trusted origins and return 403 for untrusted CORS preflight:
  ```go
  func corsMiddleware(next http.Handler) http.Handler {
      return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
          origin := r.Header.Get("Origin")
          if origin != "" && isTrustedOrigin(origin) {
              w.Header().Set("Access-Control-Allow-Origin", origin)
              w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
              w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
          }
          if r.Method == http.MethodOptions {
              if origin == "" || !isTrustedOrigin(origin) {
                  w.WriteHeader(http.StatusForbidden)
                  return
              }
              w.WriteHeader(http.StatusNoContent)
              return
          }
          next.ServeHTTP(w, r)
      })
  }
  ```

- [ ] **Step 3.3:** Write failing tests:
  ```go
  func TestCORSMiddleware(t *testing.T) {
      handler := corsMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
          w.WriteHeader(http.StatusOK)
      }))

      // Trusted origin gets CORS headers
      req := httptest.NewRequest("GET", "/", nil)
      req.Header.Set("Origin", "tauri://localhost")
      w := httptest.NewRecorder()
      handler.ServeHTTP(w, req)
      if got := w.Header().Get("Access-Control-Allow-Origin"); got != "tauri://localhost" {
          t.Errorf("expected tauri://localhost, got %q", got)
      }

      // Untrusted origin gets no CORS header
      req2 := httptest.NewRequest("GET", "/", nil)
      req2.Header.Set("Origin", "https://evil.example.com")
      w2 := httptest.NewRecorder()
      handler.ServeHTTP(w2, req2)
      if got := w2.Header().Get("Access-Control-Allow-Origin"); got != "" {
          t.Errorf("expected no ACAO header for untrusted origin, got %q", got)
      }

      // Untrusted preflight gets 403
      req3 := httptest.NewRequest("OPTIONS", "/", nil)
      req3.Header.Set("Origin", "https://evil.example.com")
      w3 := httptest.NewRecorder()
      handler.ServeHTTP(w3, req3)
      if w3.Code != http.StatusForbidden {
          t.Errorf("expected 403 for untrusted preflight, got %d", w3.Code)
      }

      // Localhost dev server is trusted
      req4 := httptest.NewRequest("GET", "/", nil)
      req4.Header.Set("Origin", "http://localhost:5173")
      w4 := httptest.NewRecorder()
      handler.ServeHTTP(w4, req4)
      if got := w4.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
          t.Errorf("expected localhost:5173, got %q", got)
      }
  }
  ```

- [ ] **Step 3.4:** Run `go test ./src/backend/server/ -run TestCORSMiddleware -v` — confirm fails then passes.

- [ ] **Step 3.5:** Run `go test ./src/backend/server/ -v` — all tests pass.

- [ ] **Step 3.6:** Commit: `fix(server): restrict CORS to trusted origins (tauri + localhost)`

---

### Task 4: Internal error message sanitization

**Files:**
- Modify: `src/backend/server/server.go` — add `internalError` helper
- Modify: `src/backend/server/handlers.go` — replace 18 `writeError(w, http.StatusInternalServerError, err.Error())` calls

**Context for implementer:**
There are exactly 18 instances of `writeError(w, http.StatusInternalServerError, err.Error())` in `handlers.go` (confirmed via grep). Add a helper to `server.go` and replace every occurrence.

- [ ] **Step 4.1:** Add to `server.go` (after `writeError` definition):
  ```go
  // internalError logs err and returns a generic 500 to the client.
  // Never use err.Error() directly in HTTP responses — it may leak internals.
  func (s *Server) internalError(w http.ResponseWriter, err error) {
      log.Printf("ERROR: %v", err)
      writeError(w, http.StatusInternalServerError, "internal server error")
  }
  ```
  Add `"log"` to imports.

- [ ] **Step 4.2:** In `handlers.go`, replace all 18 occurrences of:
  ```
  writeError(w, http.StatusInternalServerError, err.Error())
  ```
  with:
  ```
  s.internalError(w, err)
  ```
  Verify with: `grep -c 'writeError.*StatusInternalServerError.*err.Error' src/backend/server/handlers.go` — must return 0.

- [ ] **Step 4.3:** Run `go build ./src/backend/...` — clean compile.

- [ ] **Step 4.4:** Run `go test ./src/backend/server/ -v` — all tests pass.

- [ ] **Step 4.5:** Commit: `fix(server): sanitize 500 error messages, log internally`

---

### Task 5: Route `executeRun` through the scheduler

**Files:**
- Modify: `src/backend/server/handlers.go` — `handleRun` and `executeRun`

**Context for implementer:**
`handleRun` is around line 830 of `handlers.go`. It currently does `go s.executeRun(run, wf)` at line 862. `executeRun` starts at approximately line 867. The scheduler is at `s.sched` (type `*scheduler.Scheduler`). Import path for the scheduler package is `datamancer/src/backend/scheduler`. `scheduler.WithIDs` takes `(runID, workflowID, nodeID string)`. The scheduler's `Submit` handles panic recovery and context cancellation internally.

- [ ] **Step 5.1:** Change `executeRun` signature from:
  ```go
  func (s *Server) executeRun(run *domain.Run, wf *domain.Workflow) {
  ```
  to:
  ```go
  func (s *Server) executeRun(ctx context.Context, run *domain.Run, wf *domain.Workflow) error {
  ```
  Change the function body: replace every `return` (bare) with `return nil`, and add `return fmt.Errorf(...)` where the function currently calls `s.failRun` and returns — instead call `s.failRun` then `return fmt.Errorf(...)` with the same message. At the start of each step iteration (in the steps loop), add:
  ```go
  if ctx.Err() != nil {
      s.failRun(run, "cancelled")
      return ctx.Err()
  }
  ```

- [ ] **Step 5.2:** In `handleRun`, replace:
  ```go
  go s.executeRun(run, wf)
  writeJSON(w, http.StatusAccepted, run)
  ```
  with:
  ```go
  if _, err := s.sched.Submit(
      scheduler.QueueLocalTransform,
      func(ctx context.Context) error {
          return s.executeRun(ctx, run, wf)
      },
      scheduler.WithIDs(run.ID, wf.ID, ""),
  ); err != nil {
      s.internalError(w, err)
      return
  }
  writeJSON(w, http.StatusAccepted, run)
  ```
  Ensure `context` and `datamancer/src/backend/scheduler` are imported.

- [ ] **Step 5.3:** Run `go build ./src/backend/...` — must compile clean.

- [ ] **Step 5.4:** Run `go test ./src/backend/server/ -v` — all tests pass.

- [ ] **Step 5.5:** Commit: `fix(server): route executeRun through scheduler (enables cancel, panic recovery)`

---

### Task 6: Dataset cache FIFO eviction

**Files:**
- Modify: `src/backend/server/server.go` — `Server` struct and `cacheDataset`

**Context for implementer:**
`Server` struct is defined around line 22 of `server.go`. Fields `datasetMu sync.RWMutex` and `datasets map[string]*domain.Dataset` already exist. `New()` initialises `datasets: make(map[string]*domain.Dataset)`. `cacheDataset` is around line 42.

- [ ] **Step 6.1:** Add constant and field to `server.go`:
  ```go
  const maxDatasetCacheSize = 20
  ```
  In `Server` struct, add:
  ```go
  datasetKeys []string // insertion order for FIFO eviction
  ```

- [ ] **Step 6.2:** Rewrite `cacheDataset`:
  ```go
  func (s *Server) cacheDataset(ds *domain.Dataset) {
      s.datasetMu.Lock()
      defer s.datasetMu.Unlock()
      if _, exists := s.datasets[ds.ID]; !exists {
          s.datasetKeys = append(s.datasetKeys, ds.ID)
          if len(s.datasetKeys) > maxDatasetCacheSize {
              oldest := s.datasetKeys[0]
              s.datasetKeys = s.datasetKeys[1:]
              delete(s.datasets, oldest)
          }
      }
      s.datasets[ds.ID] = ds
  }
  ```

- [ ] **Step 6.3:** Run `go build ./src/backend/...` — clean.

- [ ] **Step 6.4:** Run `go test ./src/backend/server/ -v` — all pass.

- [ ] **Step 6.5:** Commit: `fix(server): cap dataset cache at 20 entries with FIFO eviction`

---

### Task 7: Scheduler completed-job TTL cleanup

**Files:**
- Modify: `src/backend/scheduler/scheduler.go` — `runJob`

**Context for implementer:**
`runJob` is around line 170 of `scheduler.go`. It sets `j.State` to `JobStateDone`, `JobStateFailed`, or `JobStateCancelled` based on the outcome, then calls `s.onStateChange(j)`. Add cleanup after the final `s.onStateChange(j)` call.

- [ ] **Step 7.1:** At the very end of `runJob` (after the final `s.onStateChange(j)` call), add:
  ```go
  // Remove terminal jobs from the map after a TTL so the map stays bounded.
  go func(id string) {
      time.Sleep(5 * time.Minute)
      s.mu.Lock()
      delete(s.jobs, id)
      s.mu.Unlock()
  }(j.ID)
  ```
  `time` is already imported.

- [ ] **Step 7.2:** Run `go build ./src/backend/...` — clean.

- [ ] **Step 7.3:** Run `go test ./src/backend/...` — all tests pass.

- [ ] **Step 7.4:** Commit: `fix(scheduler): remove terminal jobs from map after 5-minute TTL`

---

### Final verification

- [ ] Run `go test ./src/backend/... -v` — all tests pass, including new ones.
- [ ] Run `grep -c 'writeError.*StatusInternalServerError.*err.Error' src/backend/server/handlers.go` — output must be `0`.
- [ ] Run `GOARCH=amd64 GOOS=linux go build -o src-tauri/binaries/datamancer-backend-x86_64-unknown-linux-gnu ./src/backend/` — production binary builds clean.
- [ ] Run `node_modules/typescript/bin/tsc --noEmit -p src/ui/tsconfig.json` — TypeScript clean (no regressions).
- [ ] Commit: `chore: rebuild backend sidecar binary` (if binary is tracked)
