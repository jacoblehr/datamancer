# Phase 22: Assisted step suggestions (BYOK) - Research

**Researched:** 2026-12-14  
**Domain:** Local-first recipe assistance, BYOK providers, safe draft validation/preview  
**Confidence:** HIGH for shipped architecture; MEDIUM for remaining product/evaluation decisions

## Summary

Phase 22 is substantially implemented, but not complete. The authoritative product roadmap says Steps 1–3 are built, Step 0 has only an exploratory first run without a pre-agreed quality threshold, and Step 4 has not started. The short `.planning/ROADMAP.md` is stale by comparison: it describes the assistant as gated on an unrun experiment and lists Steps 0 and 2–4 as unplanned. Planning should therefore treat the real open work as evaluation, hardening, and completion of the remaining assistant UX—not as a greenfield provider implementation. [VERIFIED: docs/ROADMAP.md:404-408] [VERIFIED: .planning/ROADMAP.md:19-21]

The safe implementation seam already exists: deterministic scan draft → optional provider refinement → structural validation → bounded preview against the real snapshot → explicit user acceptance through the ordinary workflow-step add/version path. The assistant must remain a proposal generator, never a second execution engine. No live provider calls, credentials, background spend, recipe mutation, or run should be part of research or offline verification. [VERIFIED: docs/ROADMAP.md:408-414,442-461] [VERIFIED: src/backend/assist/refine.go:74-107] [VERIFIED: src/ui/src/views/workflow/ScanDraft.tsx:19-74]

**Primary recommendation:** Plan the remaining work as a tracer/evaluation slice using the shipped `generate`/`assist`/`validate`/`preview`/`add step` path, with a fixed synthetic case set, explicit quality threshold, offline baseline comparison, and a human acceptance checkpoint before any provider-enabled evaluation.

## Architectural Responsibility Map

| Capability | Primary Tier | Secondary Tier | Rationale |
|---|---|---|---|
| Profile/issue-scan draft | API / Backend | Database / Storage | The backend profiles immutable snapshots and builds a deterministic `workflow.v1` draft without model access. [VERIFIED: src/backend/server/handlers_assist.go:10-25] |
| Provider selection, key handling, and outbound request | API / Backend | OS keychain / local endpoint | Provider calls are sidecar-owned; settings omit keys, and API keys use the OS keychain or a named environment variable. [VERIFIED: src/backend/assist/provider.go:1-15,105-151] [VERIFIED: src/backend/assist/keys.go:13-29] |
| Exact payload review and opt-in send | Browser / Client | API / Backend | The UI requests a preview, displays the exact request, then submits its hash; the server recomputes and rejects a mismatch. [VERIFIED: src/ui/src/views/workflow/AssistPanel.tsx:31-83] [VERIFIED: src/backend/server/handlers_assist_ai.go:196-253] |
| Recipe validation and provider-result parsing | API / Backend | — | `assist.Refine` extracts YAML, validates through the catalog, retries once with errors, and returns no steps when still invalid. [VERIFIED: src/backend/assist/refine.go:74-107] |
| Data-effect verification | Database / Storage | API / Backend, Browser / Client | Preview uses the existing transform preview/materialization path over immutable snapshots; the UI shows changed-row evidence before add. [VERIFIED: src/ui/src/views/workflow/ScanDraft.tsx:48-74] [VERIFIED: src/backend/server/handlers.go:53-80] |
| Persistence and reproducibility | API / Backend | Database / Storage | Acceptance must use normal workflow step mutation/versioning; provider drafts are not saved or run automatically. [VERIFIED: src/backend/server/handlers_workflows.go:254-259] [VERIFIED: docs/ROADMAP.md:457-461] |

## User Constraints

No `CONTEXT.md` exists for this phase. The user explicitly chose to proceed without one; no locked decisions, discretion items, deferred ideas, or requirement IDs were supplied. [VERIFIED: gsd init.phase-op 22 output; filesystem discovery in this session]

## Shipped vs genuinely open

### Shipped and reusable

- **Agent-facing catalog and schema:** `steps --json`, generated recipe schema, catalog/engine consistency tests, examples, and expression documentation are implemented. [VERIFIED: docs/ROADMAP.md:424-432] [VERIFIED: src/backend/agent_cmds.go:35-78] [VERIFIED: src/backend/catalog/catalog.go:1-34]
- **Offline inspection and deterministic baseline:** `inspect`, `generate` and `generate.FromInspect` produce a column-name-only contract, ordered safe steps, disabled ambiguous steps, and review items. [VERIFIED: src/backend/agent_cmds.go:80-116,296-352] [VERIFIED: src/backend/generate/generate.go:45-178]
- **Structural validation:** `catalog.Validate` checks YAML fields, operation names, parameters, declared inputs, SQL expression requirements, and compiles the recipe; it intentionally does not bind column names to a particular input. [VERIFIED: src/backend/catalog/validate.go:38-103,110-215]
- **Provider layer:** OpenAI-compatible, Anthropic, and allow-listed `claude`/`codex` CLI adapters exist; custom OpenAI-compatible base URLs support local servers. Redirects are not followed, API errors scrub keys and cap length, CLI output is bounded, and jobs run from scratch directories. [VERIFIED: src/backend/assist/provider.go:25-151,191-279]
- **Secret handling:** `assist.json` contains settings but not keys and is written owner-only; API keys are stored through `go-keyring` or read from a user-named environment variable. [VERIFIED: src/backend/assist/settings.go:8-48] [VERIFIED: src/backend/assist/keys.go:13-29]
- **Prompt review and anti-replay:** the UI shows provider/local status, byte count, exact text, and no-cell-values messaging; the server hashes the exact request and refuses a stale hash. [VERIFIED: src/ui/src/views/workflow/AssistPanel.tsx:31-83] [VERIFIED: src/backend/server/handlers_assist_ai.go:196-253]
- **Async/cancellable refinement:** generation is a single background job with polling, cancellation, a two-minute provider context budget, and a bounded retained job list. [VERIFIED: src/backend/server/handlers_assist_ai.go:10-47,220-315]
- **Explicit acceptance path:** refined steps replace the draft in the dialog, each selected step is previewed, and only the normal “Add selected step(s)” action invokes the workflow add path. [VERIFIED: src/ui/src/views/workflow/ScanDraft.tsx:29-74,104-108]
- **Verification already present:** backend assist/provider/server tests cover key non-disclosure, local/cloud settings, redirects, prompt contents, hash enforcement, one retry, cancellation, and no mutation from scan drafting; Playwright covers local OpenAI-compatible refinement, exact payload review, preview, and add. [VERIFIED: src/backend/assist/assist_test.go:20-299] [VERIFIED: src/backend/server/handlers_assist_test.go:15-170] [VERIFIED: src/backend/server/handlers_assist_ai_test.go:1-228] [VERIFIED: src/ui/e2e/assist.spec.ts:1-79]

### Open and plan-worthy

1. **Step 4 evaluation is genuinely missing:** there is no fixed provider-neutral task set, pre-pinned quality threshold, scan-only comparison, reviewer-effort measure, or regression case for the unreadable-count row-retention hazard. [VERIFIED: docs/ROADMAP.md:453-455]
2. **Step 0 is evidence, not a gate:** the recorded Claude/Codex sample run showed viability, but the roadmap explicitly says there was one run per cell and no agreed threshold; local-model evidence, repeated variance, human review, and vendor-terms review remain open. [VERIFIED: docs/ROADMAP.md:416-422]
3. **Model-assisted fixes/explanations remain out of the shipped slice:** the current diagnosis path is deterministic and supports only safe deduplication/fill suggestions; model-assisted fixes for drift/binding failures and “Explain this recipe” are not built. [VERIFIED: docs/ROADMAP.md:451-452] [VERIFIED: src/backend/server/handlers_assist.go:39-63]
4. **Provider hardening remains open:** Windows/macOS keychain behavior is untested, provider-specific quota/login errors need a message pass, streaming is absent, and per-provider token budgets are absent. [VERIFIED: docs/ROADMAP.md:434-440]
5. **Step 1 follow-up remains open:** CLI preview discovers input binding by running, but there is no bind-only column check and no per-step CLI row preview. [VERIFIED: docs/ROADMAP.md:424-432]
6. **Prompt governance remains a product gap:** the roadmap still calls for compacting the catalog sent to the assistant and retaining an auditable record of what was sent per workflow; current code shows the request before sending but does not persist a send record. [VERIFIED: docs/ROADMAP.md:446-449] [VERIFIED: src/backend/assist/refine.go:37-66]
7. **Recipe-version acceptance needs an explicit test/plan checkpoint:** current UI acceptance uses the ordinary add path, which is correct, but the remaining plan should verify accepted refined steps appear in recipe versions and that rejection/invalid results leave the recipe unchanged. [VERIFIED: src/ui/src/views/workflow/ScanDraft.tsx:63-74] [VERIFIED: docs/ROADMAP.md:448-461]

## Standard Stack

### Core

| Component | Version / source | Purpose | Recommendation |
|---|---|---|---|
| Go `testing` | Repository standard | Backend unit/integration/security-boundary tests | Use colocated tests and real temporary stores/providers; do not mock the transformation engine. [VERIFIED: .planning/codebase/TESTING.md:7-21,47-67] |
| `workflow.v1` + `catalog.Validate` | In-repo contract | Machine-readable proposal format and structural gate | Keep model output in this format; never add an assistant-specific execution format. [VERIFIED: src/backend/catalog/validate.go:38-103] |
| Existing `generate` package | In-repo | Scan-only baseline and starting draft | Compare model refinement against this baseline, not against an unconstrained blank prompt. [VERIFIED: src/backend/generate/generate.go:1-13,45-178] |
| Existing `preview` / transform preview | In-repo | Real engine effect check | Reuse the existing path; do not create a model-side simulator. [VERIFIED: src/backend/agent_cmds.go:194-280] [VERIFIED: src/backend/server/handlers_transform.go:13-25] |

### Supporting

| Component | Purpose | When to use |
|---|---|---|
| Existing local OpenAI-compatible test stand-in | Deterministic provider test | E2E only; it must remain loopback and synthetic. [VERIFIED: src/ui/e2e/assist.spec.ts:10-24] |
| `test --cases` format | Fixed evaluation harness candidate | Extend or reuse for offline recipe/output cases; keep evaluation out of default CI when provider/network access would be required. [VERIFIED: docs/ROADMAP.md:453-455] |
| Playwright + real Go backend | Human-facing tracer verification | Use for the explicit acceptance path, not for model-quality scoring. [VERIFIED: .planning/codebase/TESTING.md:7-21,88-97] |

**Installation:** No new package installation is recommended for the remaining phase. Existing provider and test dependencies are already in the repository. [VERIFIED: src/ui/package.json:1-38] [VERIFIED: go.mod:1-80]

## Package Legitimacy Audit

Not applicable: this research recommends no new external package installation. Existing dependencies should not be expanded merely to add an evaluation harness. [VERIFIED: package-installation review of the proposed remaining scope]

## Architecture Patterns

### System Architecture Diagram

```text
local file / immutable dataset snapshot
        |
        v
inspect/profile (no cell values by default)
        |
        +--> deterministic scan draft ------------------+
        |                                                 |
        +--> optional exact prompt review -- user send --> BYOK provider
                                                          |
                                                          v
                                                YAML extraction + catalog.Validate
                                                          |
                                              invalid -> one error-guided retry
                                                          |
                                      still invalid -> failed result, no offered steps
                                                          |
                                                          v
                                      existing transform preview/materialize path
                                                          |
                                      explicit user selection and acceptance
                                                          |
                                      normal workflow step/version persistence
                                                          |
                                      later normal drift/run/export path
```

All arrows above are existing in-repo flow and should be preserved; there is no model execution engine or autonomous apply/run branch. [VERIFIED: src/backend/server/handlers_assist_ai.go:173-315] [VERIFIED: src/backend/assist/refine.go:74-107] [VERIFIED: src/ui/src/views/workflow/ScanDraft.tsx:48-74]

### Recommended project structure

```text
src/backend/assist/                 # provider adapters, prompt construction, refinement
src/backend/catalog/                # recipe/operation contract and validation
src/backend/generate/               # deterministic scan baseline
src/backend/server/handlers_assist* # settings, prompt, job lifecycle
src/backend/server/handlers_transform.go
src/ui/src/views/workflow/AssistPanel.tsx
src/ui/src/views/workflow/ScanDraft.tsx
src/ui/e2e/assist.spec.ts
scripts/step0-*.{py,sh}             # synthetic evaluation/probe material
```

This structure is already present; plans should extend existing seams rather than introduce a plugin or separate assistant service. [VERIFIED: .planning/codebase/STRUCTURE.md; filesystem reads of the listed files]

### Pattern 1: Draft, validate, preview, accept

**What:** Start from `generate.FromInspect`, optionally refine with a provider, validate the complete recipe, preview selected steps against the real dataset, then add only explicitly selected steps. [VERIFIED: src/backend/generate/generate.go:45-178] [VERIFIED: src/backend/assist/refine.go:74-107] [VERIFIED: src/ui/src/views/workflow/ScanDraft.tsx:48-74]

**When to use:** Every assisted suggestion path, including a future “suggest a fix”; do not bypass the ordinary step editor/add/version path. [VERIFIED: docs/ROADMAP.md:408-413,442-461]

### Pattern 2: Exact-payload consent with hash binding

**What:** Build the request once, show the exact text, hash it, and require the same hash when starting the provider job. [VERIFIED: src/backend/assist/refine.go:37-72] [VERIFIED: src/backend/server/handlers_assist_ai.go:196-253]

**When to use:** Any new provider-enabled action; a changed profile, goal, catalog, or draft must force a new review. [VERIFIED: src/backend/server/handlers_assist_ai.go:220-253]

### Anti-patterns to avoid

- **Autonomous apply/run:** violates the stated addition gate; accepted steps must remain ordinary workflow edits and runs must remain user-directed. [VERIFIED: docs/ROADMAP.md:457-461]
- **Sending row values by default:** the default profile rejects `SamplesIncluded`; the prompt contains schema/profile/catalog/draft only. [VERIFIED: src/backend/assist/refine.go:37-52]
- **Provider-specific recipe semantics:** providers may return text, but only the shared catalog/recipe compiler decides validity. [VERIFIED: src/backend/assist/provider.go:112-120] [VERIFIED: src/backend/assist/refine.go:74-107]
- **Using `codex` as equivalent isolation to tool-less Claude:** the roadmap records that Codex has no flag removing its shell tool and is weaker even with read-only sandboxing. [VERIFIED: src/backend/assist/provider.go:276-279] [VERIFIED: docs/ROADMAP.md:418-422]
- **Treating preview success as quality success:** a valid filter can silently lose rows with unreadable values; the roadmap specifically requires a row-retention case in evaluation. [VERIFIED: docs/ROADMAP.md:453-455,474-478]

## Don't Hand-Roll

| Problem | Don't build | Use instead | Why |
|---|---|---|---|
| Recipe validity | A second JSON/YAML validator or provider-specific parser | `catalog.Validate` and `workflow.Compile` | The catalog is tied to the engine by tests and the validator invokes runner checks. [VERIFIED: src/backend/catalog/catalog.go:1-13] [VERIFIED: src/backend/catalog/validate.go:83-103] |
| Data-effect simulation | A model-side or UI-only transform simulator | Existing DuckDB transform/preview/materialize path | The product requires one execution engine and real preview evidence. [VERIFIED: docs/ROADMAP.md:408-413] [VERIFIED: src/backend/agent_cmds.go:194-280] |
| Secret storage | Plaintext settings, recipe or database key fields | OS keychain or named environment variable | Existing code and tests enforce non-disclosure. [VERIFIED: src/backend/assist/keys.go:13-29] [VERIFIED: src/backend/server/handlers_assist_test.go:45-79] |
| Provider isolation policy | Arbitrary command execution or a new plugin system | Allow-listed CLI kinds and existing provider validation | Phase 16 remains parked; current settings allow only `claude`/`codex`. [VERIFIED: src/backend/assist/provider.go:21-24,68-103] [VERIFIED: docs/ROADMAP.md:457-457] |
| Evaluation oracle | Human judgment alone or validation alone | Fixed synthetic expected outputs + reviewer acceptance rubric | Validation proves executability, not intent or row retention. [VERIFIED: docs/ROADMAP.md:453-455] |

## Tracer slice for remaining work

Plan one vertical, offline-first slice before broadening the feature:

1. **Fixture:** use the shipped synthetic samples plus a minimal synthetic case containing an unreadable count that a plausible `filter_rows` proposal could drop. The fixture must be local and contain no credentials. [ASSUMED]
2. **Baseline:** run scan-only `generate`; capture its recipe, `validate` report, `preview` JSON, output rows/keys, and reviewer checklist. [VERIFIED: src/backend/agent_cmds.go:296-352] [VERIFIED: docs/ROADMAP.md:453-455]
3. **Provider adapter test:** feed a deterministic canned provider response through `assist.Refine`; do not contact a live service. Test valid output, one validation retry, second failure, and no offered steps. [VERIFIED: src/backend/assist/assist_test.go:185-244]
4. **Real preview:** execute the accepted candidate through `preview`/transform preview and compare expected row count, key set, schema, emptied-value metrics, and drift behavior. A preview that is valid but loses the protected row fails. [VERIFIED: src/backend/agent_cmds.go:194-280] [VERIFIED: docs/ROADMAP.md:453-455]
5. **Acceptance:** in the existing UI flow, review exact payload, preview selected step, accept it, verify one ordinary recipe version is created, then verify rejection/invalid output leaves the workflow unchanged. [VERIFIED: src/ui/e2e/assist.spec.ts:30-79] [VERIFIED: src/backend/server/handlers_workflows.go:254-259]
6. **Offline gate:** make the fixed task set runnable without a key or network; provider-enabled runs are opt-in and separate from default CI. [VERIFIED: docs/ROADMAP.md:453-455]

**User acceptance checkpoint:** A human reviewer must confirm that the proposed step matches the task intent, does not remove protected rows, and is understandable/editable as a normal recipe step. This is not replaceable by `Validate` or preview alone. [VERIFIED: docs/ROADMAP.md:408-413,453-455] [ASSUMED: exact reviewer rubric is not yet fixed]

## Common Pitfalls

### Pitfall 1: Calling the first experiment a quality gate

**What goes wrong:** One-run Claude/Codex results are treated as evidence that the assistant is good enough. **Why:** no threshold was fixed before the run and the sample uses a crude recall measure. **Avoid:** pin tasks, thresholds, expected outputs, repeat count, and reviewer rubric before rerunning. **Warning sign:** a result reports parse/preview success without intent or protected-row checks. [VERIFIED: docs/ROADMAP.md:416-422,453-455]

### Pitfall 2: Prompt drift after user review

**What goes wrong:** The provider receives a profile or goal different from what the user saw. **Avoid:** retain the exact-request hash check and force re-review after any data/profile/catalog change. [VERIFIED: src/backend/server/handlers_assist_ai.go:220-253]

### Pitfall 3: Hidden data disclosure

**What goes wrong:** sample values enter the default prompt, logs, settings, or error body. **Avoid:** keep `SamplesIncluded` refusal, exact-payload review, key scrubbing, bounded errors, and tests using synthetic canaries. [VERIFIED: src/backend/assist/refine.go:37-52] [VERIFIED: src/backend/assist/provider.go:201-246] [VERIFIED: src/backend/server/handlers_assist_test.go:88-120]

### Pitfall 4: Treating a valid recipe as a safe recipe

**What goes wrong:** a syntactically valid filter, assertion, or parse changes intended rows or creates a self-failing draft. **Avoid:** compare expected rows/keys and run the human acceptance checkpoint after preview. [VERIFIED: docs/ROADMAP.md:422,453-478]

### Pitfall 5: Weak CLI isolation

**What goes wrong:** a subscription CLI can read more than the scratch directory or execute unintended tools. **Avoid:** keep CLI kinds allow-listed, retain the explicit weaker-isolation warning for Codex, and require a human/vendor-terms decision before enabling it as a supported provider. [VERIFIED: src/backend/assist/provider.go:276-279] [VERIFIED: docs/ROADMAP.md:418-422]

## Human, provider, and terms evaluation

- **Human acceptance is required:** review the exact payload, inspect the proposed operation/reason, preview effects, and explicitly accept/reject each step. [VERIFIED: src/ui/src/views/workflow/AssistPanel.tsx:61-83] [VERIFIED: src/ui/src/views/workflow/ScanDraft.tsx:45-74]
- **Provider opt-in is required:** no provider means the existing scan-only flow remains; provider setup is explicit and local-only mode rejects non-loopback providers. [VERIFIED: src/backend/assist/provider.go:68-103] [VERIFIED: src/ui/src/views/workflow/AssistSettings.tsx:49-111]
- **No live calls in this research:** the available `claude` and `codex` binaries were detected for environment reporting only; they were not invoked, no credentials were read, and no network provider was contacted. [VERIFIED: environment probe executed 2026-12-14]
- **Vendor terms remain an open checkpoint:** the roadmap explicitly requires checking terms for subscription CLI use and dropping a provider if it cannot be restricted sufficiently. This needs a human decision using current vendor terms, not an assumption in the implementation plan. [VERIFIED: docs/ROADMAP.md:418-422]
- **Defensive security scope:** evaluate disclosure, command/file access, redirect/key forwarding, prompt integrity, cancellation, bounded output, and no-mutation guarantees; do not develop exploits. [VERIFIED: src/backend/assist/provider.go:191-279] [VERIFIED: src/backend/server/handlers_assist_ai.go:220-315]

## Environment Availability

| Dependency | Required by | Available | Version | Fallback |
|---|---|---:|---|---|
| Go | Backend tests and CLI | ✓ | `go version` not printed by the installed tool probe; repository Go tool is available | — [VERIFIED: environment probe 2026-12-14] |
| Node.js | UI tests/build | ✓ | v24.24.0 | — [VERIFIED: environment probe 2026-12-14] |
| npm | UI tests/build | ✓ | 11.21.3 | — [VERIFIED: environment probe 2026-12-14] |
| Claude CLI | Optional subscription provider | ✓ | 2.1.346 | Do not invoke in default/offline tests [VERIFIED: environment probe 2026-12-14] |
| Codex CLI | Optional subscription provider | ✓ | 0.177.4 | Treat as weaker isolation; do not invoke in default/offline tests [VERIFIED: environment probe 2026-12-14] |
| Ollama | Optional local provider example | ✗ | — | Use the existing local OpenAI-compatible test stand-in; do not require a model server [VERIFIED: environment probe 2026-12-14] |

**Missing dependencies with no fallback:** None for offline planning and tests. [VERIFIED: existing test commands and environment probe]

**Missing dependencies with fallback:** Ollama is absent, but the repository's loopback HTTP stand-in covers deterministic provider integration. [VERIFIED: src/ui/e2e/assist.spec.ts:10-24]

## Validation Architecture

### Test Framework

| Property | Value |
|---|---|
| Framework | Go `testing`; Vitest 5; Playwright 1.66 [VERIFIED: .planning/codebase/TESTING.md:7-21] |
| Config | Go package tests under `src/backend`; UI package scripts in `src/ui/package.json`; Playwright config in `src/ui/playwright.config.ts` [VERIFIED: .planning/codebase/TESTING.md:7-21] |
| Quick offline run | `go test ./src/backend/assist ./src/backend/catalog ./src/backend/generate ./src/backend/server -run 'Test(Assist|Generate|Catalog|Preview|Materialize|AddStep|GeneratedDrafts)' -count=1` [VERIFIED: executed 2026-12-14; passed] |
| Full offline suite | `make test` [VERIFIED: Makefile:1-35] |
| UI/browser acceptance | `npm run e2e --workspace=src/ui -- assist.spec.ts` with the repository loopback stand-in; no external provider [VERIFIED: src/ui/e2e/assist.spec.ts:10-24] |

### Phase requirements → test map

No phase requirement IDs were provided by init, so none are invented here. [VERIFIED: user task and init output]

| Behavior | Test type | Automated command | Existing coverage |
|---|---|---|---|
| Scan-only draft remains valid and does not create a dataset | backend integration | `go test ./src/backend/server -run TestGenerateRecipeEndpointDraftsFromScanWithoutCellValues -count=1` | Yes [VERIFIED: src/backend/server/handlers_assist_test.go:15-43] |
| Provider output validates; one retry only; invalid final output offers no steps | backend unit | `go test ./src/backend/assist -run 'TestRefine' -count=1` | Yes [VERIFIED: src/backend/assist/assist_test.go:185-244] |
| Prompt contains no cell values and hash binds shown request | backend integration | `go test ./src/backend/server -run TestAssistPromptShowsExactlyWhatIsSentWithoutCellValues -count=1` | Yes [VERIFIED: src/backend/server/handlers_assist_test.go:88-120] |
| Local provider UI review → send → preview → accept | Playwright E2E | `npm run e2e --workspace=src/ui -- assist.spec.ts` | Yes, local stand-in [VERIFIED: src/ui/e2e/assist.spec.ts:10-79] |
| Protected row is retained despite valid proposed filter | backend evaluation regression | Add fixed synthetic case to the offline evaluator, then run its focused Go test | Gap; required by roadmap [VERIFIED: docs/ROADMAP.md:453-455] |
| Accepted refinement creates a normal recipe version; reject/invalid does not mutate workflow | backend + Playwright | Add focused version assertion and extend assist E2E | Partial; ordinary add path exists, explicit version assertion is open [VERIFIED: src/backend/server/handlers_workflows.go:254-259] |
| Provider terms/isolation decision | human checkpoint | Manual, provider-specific, current terms | Open; do not automate as a factual claim [VERIFIED: docs/ROADMAP.md:418-422] |

### Sampling rate

- **Per task:** focused Go tests and offline evaluator; no key/network. [VERIFIED: .planning/codebase/TESTING.md:22-35]
- **Per wave:** `make test`; if UI changes, the focused Playwright assist test. [VERIFIED: Makefile:10-22]
- **Phase gate:** full offline suite green, then human acceptance of the local-provider tracer and separate opt-in provider/terms checkpoint. [VERIFIED: workflow config and roadmap constraints]

### Wave 0 gaps

- [ ] Fixed evaluation fixture/task manifest, expected output/key assertions, and pre-agreed score threshold. [VERIFIED: docs/ROADMAP.md:453-455]
- [ ] Scan-only versus assisted comparison report including reviewer effort and variance across repeated runs. [VERIFIED: docs/ROADMAP.md:416-422,453-455]
- [ ] Protected unreadable-count row-retention regression. [VERIFIED: docs/ROADMAP.md:453-455]
- [ ] Explicit recipe-version and no-mutation assertions for accepted/rejected refined drafts. [VERIFIED: docs/ROADMAP.md:448-461]
- [ ] Human checkpoint record for local/hosted provider choice and current vendor terms. [VERIFIED: docs/ROADMAP.md:418-422]

## Security Domain

### Applicable ASVS categories

| ASVS category | Applies | Standard control |
|---|---:|---|
| V2 Authentication | yes | Preserve authenticated Tauri-to-loopback backend IPC; do not add a browser-direct provider route. [VERIFIED: .planning/codebase/ARCHITECTURE.md:24-31,150-164] |
| V3 Session Management | yes | Bound/cancel background jobs and do not persist provider login tokens. [VERIFIED: src/backend/server/handlers_assist_ai.go:10-47,260-315] |
| V4 Access Control | yes | Keep provider settings and key operations behind the existing authenticated sidecar API; allow-list CLI commands. [VERIFIED: src/backend/server/handlers.go:28-38] [VERIFIED: src/backend/assist/provider.go:68-103] |
| V5 Input Validation | yes | Validate settings, exact prompt hash, YAML fields/params/expressions, and provider reply before offering steps. [VERIFIED: src/backend/assist/provider.go:68-103] [VERIFIED: src/backend/catalog/validate.go:38-215] |
| V6 Cryptography | yes | Use SHA-256 only for prompt-integrity binding; never invent encryption or key handling in the assistant. [VERIFIED: src/backend/assist/refine.go:57-72] |

### Known defensive threat patterns

| Pattern | STRIDE | Mitigation |
|---|---|---|
| API key leakage in settings/logs/errors | Information disclosure | Keychain/env lookup, no key in settings, scrubbed/capped provider errors, tests. [VERIFIED: src/backend/assist/keys.go:13-29] [VERIFIED: src/backend/assist/provider.go:229-246] |
| Redirect forwarding a key | Information disclosure | No-redirect HTTP client and regression test. [VERIFIED: src/backend/assist/provider.go:191-201] [VERIFIED: src/backend/assist/assist_test.go:128-160] |
| Dataset values sent unintentionally | Information disclosure | Default profile has no samples; request builder refuses `SamplesIncluded`; exact payload is shown before send. [VERIFIED: src/backend/assist/refine.go:37-52] [VERIFIED: src/ui/src/views/workflow/AssistPanel.tsx:61-70] |
| Provider/CLI executes unintended actions | Elevation of privilege | OpenAI-compatible URL validation, CLI allow-list, scratch directory, Claude tool removal, Codex read-only warning. [VERIFIED: src/backend/assist/provider.go:68-103,276-279] |
| Stale or changed prompt sent after consent | Tampering | Recompute exact request and require matching SHA-256 hash. [VERIFIED: src/backend/server/handlers_assist_ai.go:220-253] |
| Invalid proposal mutates recipe | Tampering | Validate, retry once, preview, and only explicit normal add persists. [VERIFIED: src/backend/assist/refine.go:74-107] [VERIFIED: src/ui/src/views/workflow/ScanDraft.tsx:48-74] |

## Code Examples

### Offline refinement with a deterministic provider

```go
provider := &fakeProvider{replies: []string{validRecipe}}
result, err := assist.Refine(context.Background(), provider, request)
if err != nil || !result.Validation.Valid {
    t.Fatal("proposal must validate before it is offered")
}
```

This follows the existing unit-test seam; provider calls are deterministic and no network is involved. [VERIFIED: src/backend/assist/assist_test.go:185-213]

### Safe CLI tracer sequence

```text
datamancer-backend inspect --input synthetic.csv
datamancer-backend generate --input synthetic.csv --json
datamancer-backend validate --recipe draft.yaml --json
datamancer-backend preview --recipe draft.yaml --input synthetic.csv --limit 20
# only after human review: add the selected step through the normal UI/API path
```

These commands are scratch-backed for inspection/preview and return machine-readable results; `preview` returns bounded rows and per-step summaries. [VERIFIED: src/backend/agent_cmds.go:80-116,194-280]

## State of the Art

| Old approach | Current approach | Impact |
|---|---|---|
| Blank-page model recipe generation | Refine the deterministic issue-scan draft | Limits hallucinated operations and gives the model a reviewable baseline. [VERIFIED: docs/ROADMAP.md:444-445] |
| Provider call from the webview | Sidecar-owned provider call | Keeps provider/network behavior behind the backend boundary. [VERIFIED: docs/ROADMAP.md:434-436] |
| Implicit model application | Exact payload review, validation, preview, explicit add | Keeps the assistant advisory and preserves recipe/run safety. [VERIFIED: docs/ROADMAP.md:408-413,451-461] |

**Deprecated/outdated:** The short planning-roadmap statement that the assistant is still only gated on an unrun experiment is stale relative to the authoritative product roadmap and shipped code. [VERIFIED: .planning/ROADMAP.md:19-21] [VERIFIED: docs/ROADMAP.md:404-461]

## Assumptions Log

| # | Claim | Section | Risk if wrong |
|---|---|---|---|
| A1 | The tracer should use a minimal synthetic unreadable-count case in addition to shipped samples. | Tracer slice | The fixture may not represent a real user task; evaluation signal could be misleading. |
| A2 | The exact human reviewer rubric and acceptable score threshold are still undecided. | Human evaluation / Wave 0 | Planning could lock an inappropriate quality bar without product input. |
| A3 | The existing `test --cases` machinery can be extended without changing recipe semantics. | Standard stack / Validation | The evaluator may need a separate report format or runner boundary. |

## Research Resolution

The following dispositions resolve the research questions for planning. “Resolved” means that the planning route is explicit; it does not invent runtime values, human approval, provider selection, retention policy, or terms acceptance.

1. **Quality threshold — RESOLVED by mandatory decision checkpoint, runtime policy pending.**
   - Plan/task: `22-02-PLAN.md`, Task 1 (`checkpoint:decision`). It must record the pre-registered threshold, fixed task assertions, reviewer-effort rubric, repeat/variance rule, and scan-only comparison in `22-VALIDATION.md` before evaluation proceeds.
   - Enforcement: `22-03-PLAN.md`, Task 1 and Task 2 must fail closed when that artifact is absent or incomplete; parse/validate/preview alone cannot pass the quality gate. Protected unreadable-count row loss remains an unconditional failure.
   - Disposition: the threshold's actual values remain pending the human checkpoint; no approval is implied by this research resolution. [VERIFIED: docs/ROADMAP.md:453-455]
2. **Provider scope and terms — RESOLVED as offline-first plus a separate opt-in checkpoint, provider values pending.**
   - Plan/task: `22-04-PLAN.md`, Task 1 (`checkpoint:human-verify`) records an approve/reject decision, selected provider(s), current vendor terms, isolation limits, synthetic-only inputs, repeat count, credential consent, spend authorization, and any separately run evidence.
   - Enforcement: `22-03-PLAN.md`, Tasks 1–2 use only canned candidates and synthetic fixtures; default verification and CI do not invoke a provider, read credentials, or use a network. No provider is selected or approved here. [VERIFIED: src/backend/assist/provider.go:21-24,112-151,276-279] [VERIFIED: docs/ROADMAP.md:418-422]
3. **Durable “what was sent” record — RESOLVED as an explicit scope decision, not a silent omission.**
   - Plan/task: `22-01-PLAN.md`, Task 1 verifies exact-payload review/hash binding and explicitly checks that acceptance does not create a provider-specific persistence record; `22-04-PLAN.md`, Task 1 records only provider-evaluation evidence in `22-VALIDATION.md` if a human authorizes it.
   - Disposition: this phase does not add durable send-record persistence because retention, backup, and privacy policy are not decided. If the user chooses a retention policy, planning must add a new implementation task before claiming send-record support; until then, the existing review/hash behavior is the complete planned scope. [VERIFIED: src/ui/src/views/workflow/AssistPanel.tsx:61-70] [VERIFIED: src/backend/assist/settings.go:8-48]
4. **Bind-only and per-step CLI preview — RESOLVED as conditional scope with an explicit escalation route.**
   - Plan/task: `22-03-PLAN.md`, Task 2 evaluates the existing final-only bounded preview and protected-row oracle; it does not claim bind-only or per-step CLI preview is implemented.
   - Disposition: these Step 1 follow-ups remain outside the first evaluation slice. If the fixed tasks or human acceptance show that final-only preview prevents safe review, a new plan/task must be approved and executed before the phase can claim safe CLI review; they are not silently dropped or treated as complete. [VERIFIED: docs/ROADMAP.md:424-432]

## Sources

### Primary (HIGH confidence)

- `docs/ROADMAP.md:404-461` — authoritative Phase 22 scope, shipped/open status, out-of-scope items, done-when criteria, and evaluation requirements. [VERIFIED: repository source read this session]
- `src/backend/assist/` — provider, key, settings, prompt, refinement, and tests. [VERIFIED: repository source read this session]
- `src/backend/catalog/`, `src/backend/generate/`, `src/backend/agent_cmds.go` — machine-readable recipe/validation/baseline/preview seams. [VERIFIED: repository source read this session]
- `src/backend/server/handlers_assist_ai.go`, `src/ui/src/views/workflow/AssistPanel.tsx`, `ScanDraft.tsx`, `src/ui/e2e/assist.spec.ts` — consent, job, preview, acceptance, and E2E behavior. [VERIFIED: repository source read this session]

### Secondary (MEDIUM confidence)

- `.planning/ROADMAP.md`, `.planning/REQUIREMENTS.md`, `.planning/STATE.md` — planning status and historical constraints; `.planning/ROADMAP.md` is stale for Phase 22 and was reconciled against `docs/ROADMAP.md`. [VERIFIED: repository source read this session]
- `.planning/codebase/ARCHITECTURE.md`, `TESTING.md`, `STRUCTURE.md` — generated codebase map and test conventions. [VERIFIED: repository source read this session]

### Tertiary (LOW confidence)

- None used. No external web/provider documentation was fetched, and no live provider was run. [VERIFIED: session actions]

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH — directly verified in repository code/tests.
- Architecture: HIGH — direct route, UI, provider, validation, and preview reads.
- Pitfalls: HIGH for code-enforced boundaries; MEDIUM for product-quality threshold and vendor terms because those require human decisions.

**Research date:** 2026-12-14  
**Valid until:** 2027-01-13 for repository architecture; provider terms and model behavior require rechecking at execution time.
