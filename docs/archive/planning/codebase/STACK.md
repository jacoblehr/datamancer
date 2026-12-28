---
last_mapped_commit: a5f8fe050a6d71823e4e6bc631a66f9074c1ba8d
last_mapped_at: 2026-12-14
---
# Technology Stack

**Analysis Date:** 2026-12-14

## Languages

**Primary:**
- Go 1.26.12 - backend engine, CLI, HTTP IPC server, imports, transforms, persistence, scheduling, and exporters in `src/backend/`
- TypeScript 6.0.3 at the workspace root and TypeScript ^7.0.2 in the UI package - frontend, build configuration, and tests in `src/ui/`

**Secondary:**
- Rust 2021 edition - Tauri desktop shell and Go sidecar lifecycle in `src-tauri/`
- JavaScript/Node.js ESM - workspace scripts and Vite/Tauri tooling in `package.json` and `scripts/`
- YAML, JSON, CSV, XLSX, and Parquet - recipes, configuration, sample data, and runtime data interchange

## Runtime

**Environment:**
- Node.js 20.19+ or 22.12+ - frontend development and Tauri build tooling, documented in `README.md`
- Go 1.26.12 - backend and native sidecar build, pinned by `go.mod`
- Rust stable - Tauri shell and native desktop packaging, configured by `.github/workflows/ci.yml`
- Tauri 2 desktop runtime - native window, IPC bridge, shell, and packaging in `src-tauri/`

**Package Manager:**
- npm workspaces - root package management and `src/ui` workspace
- Go modules - `go.mod`/`go.sum`
- Cargo - `src-tauri/Cargo.toml`/`Cargo.lock`
- Lockfiles: `package-lock.json`, `go.sum`, and `Cargo.lock` present

## Frameworks

**Core:**
- Tauri 2 - desktop application shell and native packaging in `src-tauri/`
- React 19.3.1 - UI components and views in `src/ui/src/`
- Vite 8.4.2 - UI development server and production bundling in `src/ui/vite.config.ts`
- DuckDB via `github.com/marcboeker/go-duckdb` v1.8.5 - local analytical engine, CSV/Parquet processing, transforms, profiling, and SQL execution in `src/backend/duckdb/`
- SQLite via `modernc.org/sqlite` v1.64.0 - metadata store and SQLite import/export

**Testing:**
- Vitest ^5.1.2 - frontend unit tests
- Playwright ^1.66.0 - browser end-to-end tests in `src/ui/e2e/`
- Go `testing` with race-enabled CI - backend unit and integration tests
- fast-check 4.11.0 - property-based frontend tests
- Stryker 10.1.1 with Vitest runner - mutation testing configuration in `src/ui/stryker.config.json`

**Build/Dev:**
- Tauri CLI ^2.1.0 - desktop dev and packaging commands
- TypeScript compiler - UI type checking and build validation
- oxlint ^1.97.0 - frontend linting
- Tailwind CSS 3.4.0 and PostCSS - UI styling in `src/ui/`
- `scripts/build-sidecar.mjs` - native Go sidecar compilation into `src-tauri/binaries/`
- GitHub Actions - CI, database exporter checks, browser tests, and desktop bundle candidates in `.github/workflows/`

## Key Dependencies

**Critical:**
- `github.com/marcboeker/go-duckdb` v1.8.5 - embedded analytical database; uses CGO and native host builds
- `modernc.org/sqlite` v1.64.0 - pure-Go SQLite driver for metadata and file database operations
- `github.com/go-sql-driver/mysql` v1.11.0 - MySQL import/export
- `github.com/jackc/pgx/v5` v5.13.0 - PostgreSQL import/export through `database/sql`
- `github.com/xuri/excelize/v2` v2.11.1 - XLSX import/export
- `gopkg.in/yaml.v3` v3.0.1 - workflow recipe parsing
- `github.com/gorilla/websocket` v1.5.3 - authenticated live run-event stream
- `github.com/google/uuid` v1.6.0 - IDs for runtime entities and temporary views
- `@tauri-apps/api` ^2.1.0 - frontend invocation of native commands and events
- `react`, `react-dom`, and `zustand` - UI rendering and client state

**Infrastructure:**
- `github.com/zalando/go-keyring` v0.2.8 - OS keychain storage for optional AI provider keys
- `tauri-plugin-shell` 2 - launches and supervises the Go sidecar
- `tauri-plugin-dialog` 2 - native file dialogs
- `@playwright/test`, `vitest`, and `oxlint` - UI verification and linting
- `reqwest` with Rustls in `src-tauri/Cargo.toml` - Rust HTTP client dependency; backend AI calls use Go `net/http`

## Configuration

**Environment:**
- `DATAMANCER_DATA_DIR` selects the desktop/automation data directory; default is `~/.datamancer`, implemented in `src/backend/main.go`
- `DATAMANCER_DUCKDB_MEMORY`, `DATAMANCER_DUCKDB_THREADS`, and `DATAMANCER_DUCKDB_SPILL` override cooperative DuckDB resource budgets in `src/backend/duckdb/budget.go`
- `TAURI_ENV_DEBUG` controls frontend sourcemaps/minification in `src/ui/vite.config.ts`
- Optional AI API key environment variables are user-named through provider settings; key values are not stored in settings
- Test and benchmark variables are documented by tests and `Makefile`, including `DATAMANCER_TEST_SEED`, `DATAMANCER_PROPERTY_RUNS`, and `DATAMANCER_BENCH_ROWS`

**Build:**
- `package.json` and `src/ui/package.json` - npm scripts and dependencies
- `go.mod` - Go version and dependencies
- `Cargo.toml` and `src-tauri/Cargo.toml` - Rust workspace and Tauri dependencies
- `src/ui/vite.config.ts`, `src/ui/playwright.config.ts`, `src/ui/tsconfig*.json`, `src/ui/tailwind.config.ts`, and `src/ui/.oxlintrc.json` - frontend tooling
- `src-tauri/tauri.conf.json` - app metadata, CSP, sidecar, and bundle configuration
- `Makefile` - common build, test, lint, database, benchmark, and notice commands
- `.github/workflows/ci.yml` and `.github/workflows/desktop-bundles.yml` - automated verification and packaging

## Platform Requirements

**Development:**
- Node.js, npm, Go, Rust/rustup, and native Tauri WebKit dependencies on Linux; DuckDB builds require CGO/native compiler support
- Docker is required for `make test-db` MySQL/PostgreSQL integration tests
- Playwright browser dependencies are installed by CI for E2E tests

**Production:**
- Desktop bundles target Linux x64 Debian, macOS ARM64 DMG, and Windows x64 NSIS candidates via `.github/workflows/desktop-bundles.yml`
- The Tauri bundle embeds the native Go binary `datamancer-backend` from `src-tauri/binaries/`
- Release packaging is local-first; the application uses local files and embedded databases, with optional external database and AI endpoints

---

*Stack analysis: 2026-12-14*
