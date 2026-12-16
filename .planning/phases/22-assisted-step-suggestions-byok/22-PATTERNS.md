# Phase 22: Assisted step suggestions (BYOK) - Pattern Map

**Mapped:** 2026-12-14
**Files analyzed:** 8 likely new/modified files or file groups
**Analogs found:** 7 / 8 (one exact new evaluator has no existing implementation)

## Scope

Phase 22 is substantially shipped. The remaining work is Step 4 evaluation plus explicit acceptance/version and no-mutation regression coverage. The likely implementation should remain offline-first: fixed synthetic fixtures, deterministic provider stand-ins, existing `validate`/`preview`/normal workflow mutation paths, and opt-in provider runs outside default CI. No credentials or live providers are needed.

## File Classification

| New/Modified File | Role | Data Flow | Closest Analog | Match Quality |
|---|---|---|---|---|
| `scripts/step4-eval.py` (likely new; name TBD) | utility/evaluator | batch / transform | `scripts/step0-generate-eval.py` | role-match |
| `examples/phase22-eval/cases/*` (likely new; directory name TBD) | fixed fixtures/config | file-I/O / batch | `examples/sample-reconciliation/cases/*` | exact fixture convention |
| `src/backend/testcmd.go` | CLI harness | batch / file-I/O | itself, plus `src/backend/agent_cmds_test.go` | exact existing harness |
| `src/backend/agent_cmds_test.go` | CLI integration test | request-response / transform preview | itself | exact |
| `src/backend/server/handlers_assist_ai_test.go` | backend integration test | request-response / async job | itself | exact |
| `src/backend/server/versions_test.go` | persistence/integration test | CRUD / versioning | itself | exact |
| `src/ui/e2e/assist.spec.ts` | Playwright acceptance test | request-response / UI workflow | itself | exact |
| `src/backend/generate/generate_test.go` (reference; possible extension) | generator unit test | transform / deterministic baseline | itself | exact |

The exact name and placement of the new evaluator/fixture set should be decided during planning; no existing file implements the required fixed quality threshold or reviewer-effort report.

## Pattern Assignments

### `scripts/step4-eval.py` (likely new evaluator, batch transform)

**Analog:** `scripts/step0-generate-eval.py` (tracked source)

**CLI/build and scratch pattern** (lines 1-18, 119-124):

```python
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
TIMEOUT = 420

def run(cmd, **kw):
    return subprocess.run(cmd, capture_output=True, text=True, cwd=ROOT, **kw)

work = tempfile.mkdtemp(prefix="datamancer-gen-eval-")
rb = os.path.join(work, "rb")
subprocess.run(["go", "build", "-o", rb, "./src/backend"], cwd=ROOT, check=True)
```

Copy the repository-root execution, temporary working directory, built backend binary, bounded subprocess calls, and JSON parsing. Do not copy the provider invocation (`ask`, lines 61-75) into the offline evaluator: Step 4 must use canned replies or the existing scripted/loopback stand-ins. Provider-enabled comparisons should be an explicit opt-in mode, never default CI.

**Baseline and validation/preview pattern** (lines 78-116):

```python
def validate(rb, path):
    res = run([rb, "validate", "--recipe", path, "--json"])
    ...

def preview(rb, recipe_path, input_path):
    res = run([rb, "preview", "--recipe", recipe_path, "--input", input_path, "--limit", "1"])
    ...

baseline = run([rb, "generate", "--input", input_path]).stdout
```

The evaluator should compare scan-only `generate` output against a refined candidate using these existing commands and record structured results: parse/validation, preview success, expected row/key retention, unintended changes, and reviewer score/effort. A successful preview is not sufficient: the protected unreadable-count row must remain.

**Existing comparison/report shape** (lines 22-58, 140-148):

```python
def pairs(recipe_text):
    ...
    return out

row = {"valid": report["valid"], "preview": False,
       "recall": None, "extra": None, "note": ""}
...
print(json.dumps(row), flush=True)
```

Retain line-oriented JSON results and a human-readable summary, but replace the old crude `(op, column)` recall as the sole quality signal with pre-registered task assertions and a pinned threshold. Keep the hand-written recipe as intent reference where useful, not as the only oracle.

**Important safety distinction:** `step0-generate-eval.py` calls `claude`/`codex` and explicitly spends quota (module docstring, lines 1-18). That is unsuitable for default evaluation. Use its orchestration/reporting shape only; do not invoke providers or read credentials during offline tests.

---

### `examples/phase22-eval/cases/*` (likely new fixed synthetic fixtures, file-I/O/batch)

**Analog:** `examples/sample-reconciliation/cases/january/` (tracked source)

**Manifest pattern** (`case.json`):

```json
{"inputs": {"": "../../statement-2025-01.csv", "ledger": "../../ledger.csv"}, "exit": 0, "expect": "expected.csv"}
```

Each case is a directory with `case.json`, relative input paths, expected exit code, and optional expected output. Add a minimal synthetic inventory/count case that protects a row with an unreadable count and makes a plausible valid `filter_rows` proposal fail if it silently drops that row. Keep fixture data synthetic and local; do not use real credentials or user data.

**Expected-output pattern** (`expected.csv`):

```csv
transaction_id,statement_minor,ledger_minor,status
TX-A,-1250,-1250,matched
TX-B,200,,missing_in_ledger
TX-C,450,400,amount_mismatch
```

Use stable headers, deterministic ordering, and explicit expected rows/keys. If the evaluator needs richer evidence than CSV, add a small evaluator-specific manifest/report rather than changing recipe semantics.

---

### `src/backend/testcmd.go` (CLI test harness, batch/file-I/O)

**Analog:** existing implementation, lines 1-129.

**Case discovery and isolated execution** (lines 30-76, 81-121):

```go
for _, e := range entries {
    dir := filepath.Join(*casesDir, e.Name())
    if !e.IsDir() { continue }
    if _, err := os.Stat(filepath.Join(dir, "case.json")); err != nil { continue }
    msg := runRecipeCase(*recipePath, dir)
    ...
}

scratch, err := os.MkdirTemp("", "datamancer-case-")
...
args := []string{"--recipe", recipe, "--out", out,
    "--data-dir", filepath.Join(scratch, "data")}
```

Reuse fresh per-case data directories, relative input resolution, expected exit codes, optional expected output, and cleanup. The current `test --cases` harness is the closest repository convention for a fixed evaluation manifest. Do not introduce provider/network requirements into this default command; an evaluator can be a separate script or an explicitly opt-in CLI mode.

**Diff/error pattern** (lines 123-159):

```go
return lineDiff(string(want), string(got))
```

Keep failures actionable and deterministic. For the protected-row regression, report the missing key/row explicitly in addition to ordinary output diffing if the new evaluator has a richer result format.

---

### `src/backend/agent_cmds_test.go` (CLI integration, request-response/preview)

**Analog:** exact existing file, especially lines 91-143 and 146-178.

**Temporary fixture and command capture pattern** (lines 20-36, 91-116):

```go
dir := t.TempDir()
input := writeFixture(t, dir, "in.csv", "name,email\n Ada ,ada@example.com\n...")
out, code := captureStdout(t, func() int {
    return previewCommand([]string{"--recipe", recipe, "--input", input, "--limit", "2"})
})
var result PreviewResult
if err := json.Unmarshal([]byte(out), &result); err != nil || code != exitOK { ... }
```

Use `t.TempDir`, `writeFixture`, `captureStdout`, JSON unmarshalling, exit-code assertions, row counts, bounded rows, per-step metrics, and a final assertion that preview leaves no files beside the input. This is the strongest analog for an offline protected-row preview test.

**Generated-draft regression pattern** (lines 181-209):

```go
preview, code := captureStdout(t, func() int {
    return previewCommand([]string{"--recipe", out, "--input", sample})
})
if code != exitOK { ... }
```

Extend this style only if the fixed evaluation belongs in Go. The test should execute the real preview engine, not a model-side simulator.

---

### `src/backend/generate/generate_test.go` (deterministic baseline, transform)

**Analog:** exact existing file, lines 9-82.

**Synthetic inspect fixture and deterministic assertions:**

```go
func scan() *domain.InspectResult {
    return &domain.InspectResult{
        File: "/data/Customer Export.csv", Rows: 100, DuplicateRows: 3,
        Columns: []domain.InspectColumn{...},
        Issues: []domain.InspectIssue{...},
    }
}

if got, want := strings.Join(ops, ","),
    "trim,lowercase,validate_email,parse_date,dedup_rows"; got != want { ... }
```

Copy the in-memory domain fixture style and exact ordering/disabled/review assertions when pinning the scan-only baseline. This is useful for proving that evaluation compares against the shipped deterministic draft, not a blank recipe.

---

### `src/backend/server/handlers_assist_ai_test.go` (backend async/provider boundary, request-response)

**Analog:** exact existing file, especially lines 13-83, 151-228.

**Deterministic provider seam:**

```go
type scriptedProvider struct {
    reply string
    gate chan struct{}
    prompts []string
}
func (p *scriptedProvider) Complete(ctx context.Context, r assist.Request) (string, error) {
    p.prompts = append(p.prompts, r.Prompt)
    ...
    return p.reply, nil
}
```

Use the scripted provider and `assistFixture` with in-memory keys and a temporary imported CSV. This gives deterministic valid/invalid/retry/cancel coverage without a real provider.

**No-silent-offer pattern** (lines 203-215):

```go
if job.State != "done" || job.Result.Validation.Valid ||
    len(job.Result.Steps) != 0 || !job.Result.Retried {
    t.Fatalf("an invalid refinement must come back invalid, retried once, with no steps: %+v", job.Result)
}
```

Extend this pattern for invalid final refinement: no offered steps, no workflow mutation, and no new version. Keep prompt-hash and no-cell-value checks from the existing tests.

---

### `src/backend/server/versions_test.go` (workflow persistence, CRUD/versioning)

**Analog:** exact existing file, lines 13-75.

**Normal add creates one version:**

```go
lifecycleRequest(t, s, http.MethodPost, "/workflows/"+wf.ID+"/steps", ...)
...
if len(versions) != 3 || versions[0].Version != 3 || versions[0].StepCount != 2 { ... }
```

Use `lifecycleServer`, `lifecycleRequest`, workflow creation, ordinary `POST /workflows/{id}/steps`, then fetch `/versions` and `/versions/{n}/recipe`. The acceptance test should assert that a refined step is persisted only through this normal path and appears in exactly one new recipe version.

**No-mutation assertion:** snapshot workflow/version count before rejecting an assistant draft or receiving an invalid final result; assert the workflow, current version, step count, and version list are unchanged afterward. This is the closest persistence analog even though it currently tests restore/version edits rather than assistant rejection.

---

### `src/ui/e2e/assist.spec.ts` (Playwright acceptance, request-response/UI)

**Analog:** exact existing file, lines 1-79.

**Loopback provider stand-in:**

```ts
const model = createServer((req, res) => {
  let body = ''
  req.on('data', (chunk) => { body += chunk })
  req.on('end', () => {
    bodies.push(body)
    res.setHeader('Content-Type', 'application/json')
    res.end(JSON.stringify({ choices: [{ message: { content: refined } }] }))
  })
})
await new Promise<void>((resolve) => model.listen(0, '127.0.0.1', resolve))
```

Keep the provider loopback-only, capture requests, and close it in `finally`. Never use a hosted endpoint or real key in E2E.

**Review-before-send and no-values assertions** (lines 39-64):

```ts
await sending.getByText('Show the exact text').click()
const shown = (await sending.locator('pre').textContent()) ?? ''
expect(shown).toContain('Goal: Normalise regions for reporting')
expect(shown).not.toMatch(/@example\./)
expect(bodies).toHaveLength(1)
...
expect(bodies[1]).not.toMatch(/@example\./)
```

Retain exact-payload review, no cell values, and request-count assertions. Add version/history verification after `Add selected`, and a separate invalid/rejected flow asserting no step/version change. Use accessible roles and text selectors as in the existing test; keep screenshots only as supplemental evidence.

## Shared Patterns

### Offline-first provider testing
**Sources:** `src/backend/server/handlers_assist_ai_test.go:13-83`, `src/backend/agent_cmds_test.go:20-36`, `src/ui/e2e/assist.spec.ts:10-24`

- Script providers in Go; use a loopback HTTP stand-in only for browser E2E.
- Use synthetic temporary files and in-memory key stores.
- Do not read credentials, invoke `claude`/`codex`, or require network in default checks.

### One execution engine
**Sources:** `src/backend/agent_cmds_test.go:91-143`, `src/backend/testcmd.go:81-121`, `docs/ROADMAP.md:408-413`

Evaluation candidates must pass the existing catalog validation and real preview/transform path. Do not implement a second evaluator transform engine or model-side simulator.

### Explicit acceptance and versioning
**Sources:** `src/backend/server/versions_test.go:13-75`, `src/ui/e2e/assist.spec.ts:65-75`

Refined output is a draft until the user selects and adds it. Verify accepted output through ordinary workflow-step persistence and recipe version APIs; invalid or rejected output must leave the workflow unchanged.

### Test isolation and diagnostics
**Sources:** `src/backend/testcmd.go:30-76`, `src/backend/agent_cmds_test.go:91-143`

Use fresh temp data directories, deterministic fixtures, bounded previews, explicit exit-code checks, and actionable row/line diffs. Keep evaluator output machine-readable and keep it out of default CI if provider-enabled.

## No Analog Found

| File/role | Reason |
|---|---|
| Fixed Phase 22 quality evaluator with pre-registered threshold and reviewer-effort scoring | `scripts/step0-generate-eval.py` is the closest reporting scaffold, but it invokes live subscription CLIs and uses a crude recall metric. No existing evaluator pins expected intent, protected-row retention, variance, and reviewer effort together. |

Planner should decide whether this is a script extending `test --cases`, a Go test/helper around `previewCommand`, or both. Preserve the existing CLI case format regardless.

## Metadata

**Analog search scope:** `scripts/`, `examples/**/cases/`, `src/backend/assist/`, `src/backend/generate/`, `src/backend/server/`, `src/ui/e2e/`, and repository test-skill conventions.
**Tracked-source gate:** all analog paths named above were verified with `git ls-files`; no ignored runtime mirrors are referenced.
**Files scanned:** 9 tracked analogs plus phase research/validation and roadmap.
**Pattern extraction date:** 2026-12-14
