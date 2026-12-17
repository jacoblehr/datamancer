---
phase: "25"
slug: findings-reports-ci-and-backend-contracts
status: verified
threats_open: 0
asvs_level: 1
created: "2026-12-17"
---

# Phase 25 — Security

ASVS Level 1 verification of the planned threat register. Blocking threshold: high. This is a mitigation audit, not a penetration test.

## Trust Boundaries

| Boundary | Data crossing |
|---|---|
| Local API → run storage and DuckDB | Run/step identifiers and typed findings filters cross into saved evidence lookup. |
| Saved findings → CSV/JSON/HTML | Raw and typed values leave the immutable snapshot through serialization and report templates. |
| Runner → CLI and retained storage | Policy results, counts, and snapshot references cross into CLI output, history, replay, and backup. |

## Threat Register

| Threat ID | Category | Component | Severity | Disposition | Mitigation evidence | Status |
|---|---|---|---|---|---|---|
| T-25-01 | Tampering | Findings filters | high | mitigate | `src/backend/duckdb/findings_query.go:31-51,84-90,124-143` — allowlisted identifiers, bound values, complete keys, and limits. | closed |
| T-25-02 | Elevation of privilege | Findings lookup | high | mitigate | `src/backend/server/handlers_findings.go:17-31,56-70` — artifact resolution uses the requested run's step metadata. | closed |
| T-25-03 | Information disclosure | Page materialization | medium | mitigate | `src/backend/duckdb/findings_query.go:12,50,135-143` — page and materialization budget. | closed |
| T-25-04 | Tampering | HTML template | high | mitigate | `src/backend/report/report.go:9,73,128-142` and report tests — contextual escaping of dynamic content. | closed |
| T-25-05 | Information disclosure | HTML sampling | high | mitigate | `src/backend/server/handlers_report.go:166-198` — bounded sampling from saved evidence and explicit shown/omitted counts. | closed |
| T-25-06 | Tampering | CSV/JSON serialization | medium | mitigate | `src/backend/exporter/findings.go:27-76,80-143,146-203` — fixed projection, typed formatting and stable arrays. | closed |
| T-25-07 | Tampering | Compare gate policy | high | mitigate | `src/backend/server/handlers_runs.go:271-329` — allowlisted policy and authoritative per-step evaluation. | closed |
| T-25-08 | Information disclosure | CLI failure summary | medium | mitigate | `src/backend/server/headless.go:32-45` — summary contains run, step, category and count, not raw row values. | closed |
| T-25-09 | Denial of service | Retention and page reads | medium | mitigate | `src/backend/server/maintenance.go:102-106` and `src/backend/duckdb/findings_query.go:50,135-143` — explicit artifact references and bounded reads. | closed |
| T-25-10 | Tampering | Replay and restore | high | mitigate | `src/backend/server/handlers_runs.go:246-249`, `src/backend/server/findings_gate_test.go:115-169`, and `src/backend/backup/backup_test.go:73-97` — scoped references, immutable replay artifacts, and restored metadata. | closed |
| T-25-SC | Tampering | Package supply chain | high | mitigate | No package or dependency changes in Phase 25. Reserved threat counted once. | closed |

## Accepted Risks Log

No accepted risks.

## Security Audit Trail

| Audit Date | Threats Total | Closed | Open | Run By |
|---|---|---|---|---|
| 2026-12-17 | 11 | 11 | 0 | `gsd-security-auditor` |

## Sign-Off

- [x] All planned threats have a disposition.
- [x] Accepted risks reviewed; none recorded.
- [x] `threats_open: 0` confirmed.
- [x] `status: verified` set in frontmatter.

**Approval:** verified 2026-12-17
