---
last_mapped_commit: a5f8fe050a6d71823e4e6bc631a66f9074c1ba8d
last_mapped_at: 2026-12-14
---
# External Integrations

**Analysis Date:** 2026-12-14

## APIs & External Services

**Optional AI providers:**
- OpenAI-compatible APIs - recipe draft refinement, including OpenAI, OpenRouter, Ollama, LM Studio, or another configured HTTP endpoint
  - SDK/Client: Go `net/http` in `src/backend/assist/provider.go`
  - Auth: a key stored in the OS keychain or read from a user-named environment variable (`Settings.KeyEnv`); local loopback providers may omit a key
- Anthropic API - optional recipe draft refinement
  - SDK/Client: Go `net/http` in `src/backend/assist/provider.go`, POST `/v1/messages`
  - Auth: OS keychain service `datamancer-assist` or a user-named environment variable; the variable name is stored, not the key
- User-installed `claude` or `codex` CLI - optional subscription-backed recipe refinement
  - SDK/Client: `os/exec` provider in `src/backend/assist/provider.go`
  - Auth: delegated to the user's logged-in CLI; Datamancer does not store vendor login tokens

**Local application IPC:**
- Go backend HTTP server - Tauri shell and UI communication over a random loopback port
  - SDK/Client: Go `net/http`, frontend `@tauri-apps/api/core`, Rust Tauri shell proxy
  - Auth: per-launch bearer token generated in `src/backend/server/auth.go`; WebSocket clients use an authenticated subprotocol
- WebSocket event stream - live run and automation events
  - SDK/Client: `github.com/gorilla/websocket` in `src/backend/events/`, frontend WebSocket handling in `src/ui/src/hooks/useRunStream.ts`
  - Auth: launch token plus origin/host checks

## Data Storage

**Databases:**
- SQLite - workflow, project, dataset metadata, runs, events, settings, and automation state
  - Connection: local file under the selected data directory, normally `~/.datamancer/metadata.db`; CLI defaults to `~/.datamancer-cli`
  - Client: `modernc.org/sqlite` through `database/sql`, opened by `src/backend/store/store.go`
- DuckDB - embedded analytical execution engine for imports, profiles, transforms, previews, grids, and exports
  - Connection: local embedded database plus private spill directory under the data directory
  - Client: `github.com/marcboeker/go-duckdb` in `src/backend/duckdb/`
- SQLite, MySQL, and PostgreSQL - supported external SQL import/export sources
  - Connection: local SQLite file path or caller-supplied DSN for MySQL/PostgreSQL
  - Client: `database/sql` with `modernc.org/sqlite`, `github.com/go-sql-driver/mysql`, and `github.com/jackc/pgx/v5/stdlib`

**File Storage:**
- Local filesystem only - source CSV, JSON, XLSX, and Parquet files; immutable Parquet snapshots; exports; reports; backups; and temporary spill files
  - Implementation: `src/backend/importer/`, `src/backend/exporter/`, `src/backend/duckdb/`, and `src/backend/backup/`
- XLSX support uses `github.com/xuri/excelize/v2`; YAML recipes use `gopkg.in/yaml.v3`

**Caching:**
- In-process metadata caches and run snapshot caches only; dataset rows remain in Parquet/DuckDB
  - Implementation: `src/backend/server/server.go`
- DuckDB step/grid caches are local and bounded; no remote cache detected

## Authentication & Identity

**Auth Provider:**
- Custom per-process local IPC authentication
  - Implementation: `src/backend/server/auth.go` generates a cryptographically random token; `src/backend/server/server.go` exposes the loopback server; `src-tauri/src/sidecar.rs` reads `TOKEN=` and `PORT=` from the sidecar handshake and supplies the token to the shell/UI
  - Controls: exact loopback host allow-list, bearer authorization, WebSocket subprotocol token, constant-time comparison, and frontend CSP in `src-tauri/tauri.conf.json`
- OS keychain for AI credentials
  - Implementation: `github.com/zalando/go-keyring` in `src/backend/assist/keys.go`, service name `datamancer-assist`, with macOS Keychain, Windows Credential Manager, or Secret Service backends

## Monitoring & Observability

**Error Tracking:**
- None detected; errors are returned through the backend API/CLI and logged locally

**Logs:**
- Standard Go logs to stderr for backend startup, engine budgets, automation, garbage collection, and failures
- Rust sidecar supervision forwards backend stderr with a `[backend]` prefix in `src-tauri/src/sidecar.rs`
- Persisted execution events are stored in SQLite and streamed over WebSocket by `src/backend/server/server.go` and `src/backend/events/`
- GitHub Actions captures CI logs and Playwright reports/artifacts in `.github/workflows/ci.yml`

## CI/CD & Deployment

**Hosting:**
- Desktop application; no hosted runtime detected
- GitHub Actions builds Linux `.deb`, macOS ARM64 `.dmg`, and Windows x64 NSIS candidate bundles in `.github/workflows/desktop-bundles.yml`

**CI Pipeline:**
- GitHub Actions runs Go formatting, vet, staticcheck, race tests, vulnerability checks, database exporter tests, UI lint/tests/audit/build, Playwright E2E, and Linux package smoke tests in `.github/workflows/ci.yml`
- Database integration tests use disposable MySQL and PostgreSQL containers through `scripts/test-db.sh` and `Makefile`

## Environment Configuration

**Required env vars:**
- None required for local-first desktop operation; `DATAMANCER_DATA_DIR` is optional
- `DATAMANCER_DUCKDB_MEMORY`, `DATAMANCER_DUCKDB_THREADS`, and `DATAMANCER_DUCKDB_SPILL` are optional resource overrides
- AI providers may require a user-selected key environment variable such as `ANTHROPIC_API_KEY`; the exact name is configured by the user and no secret value is documented here
- External SQL import/export requires a caller-supplied DSN in dataset configuration

**Secrets location:**
- AI keys are stored in the OS keychain under `datamancer-assist`, or read at runtime from the user-named environment variable; they are excluded from settings, recipes, backups, and logs according to `src/backend/assist/keys.go` and `src/backend/assist/provider.go`
- SQL credentials reside in caller-managed DSNs/files and are not embedded in repository configuration
- No secret values were read

## Webhooks & Callbacks

**Incoming:**
- None detected from public network services
- Local HTTP routes and WebSocket events are consumed by the Tauri frontend; the backend binds only to loopback in `src/backend/server/server.go`

**Outgoing:**
- Optional HTTPS requests to configured OpenAI-compatible or Anthropic endpoints from `src/backend/assist/provider.go`
- Optional subprocess calls to local `claude`/`codex` commands
- Optional SQL connections to configured SQLite, MySQL, or PostgreSQL sources and targets from `src/backend/importer/importer.go` and `src/backend/exporter/exporter.go`

---

*Integration audit: 2026-12-14*
