---
phase: 17-reconciliation-walkthrough
status: passed
verified: '2026-12-12'
---

# Phase 17 verification

| Requirement | Evidence |
|---|---|
| REC-01 | `go test ./src/backend/samples ./src/backend/server -count=1` passed. `TestPacksMatchExamples` compares embedded bytes; `TestReconciliationGalleryRecipeParity` installs via the desktop API, checks selected inputs, runs and exports both result and recipe, then compares the exact ordered CSV from both runners. |
| REC-02 | `go test ./src/backend -run TestReconciliationSample -count=1` passed. A built CLI also ran the documented January, February and duplicate commands against a disposable data directory. Both CSVs matched the documented rows exactly; the duplicate exited 3 and the existing export was byte-identical. |

Native desktop clicks, file picker and visual presentation were not exercised. The desktop evidence is the desktop-facing integration API.
