<!-- generated-by: gsd-doc-writer -->
# Development guide

Datamancer is a Go backend and CLI wrapped in a React UI and Tauri desktop shell. Backend code lives under `src/backend`, frontend code under `src/ui`, and native desktop integration under `src-tauri`.

For contributor status, reporting bugs, and the current contribution policy, see [CONTRIBUTING.md](../../CONTRIBUTING.md).

## Local setup

### Prerequisites

- Node.js `>= 20.19.0` or `>= 22.12.0`.
- Go `1.26.12`, as specified by `go.mod`.
- Rust stable via `rustup` for Tauri development.
- A native C/C++ compiler with CGO support for the DuckDB dependency.
- Tauri host dependencies and a graphical session for desktop development.

On Linux, install the dependencies used by CI and package smoke tests:

```bash
sudo apt-get update
sudo apt-get install -y libwebkit2gtk-4.1-dev libayatana-appindicator3-dev \
  librsvg2-dev libssl-dev xvfb xauth x11-utils dbus-x11
```

On macOS, use an Apple silicon Mac with macOS 15 or later and install Xcode Command Line Tools. On Windows, install Visual Studio C++ build tools, WebView2, and MSYS2 UCRT64 GCC; the native build workflow adds `C:\msys64\ucrt64\bin` to `PATH` and enables CGO.

### Install dependencies

From the repository root:

```bash
npm install
go mod download
```

The root npm workspace installs the Tauri CLI and dependencies for `src/ui`. The Go module contains the backend and CLI dependencies.

### Run the desktop application

```bash
npm run dev
```

The root `dev` lifecycle builds a native Go sidecar with `scripts/build-sidecar.mjs`, then Tauri starts the UI workspace on `http://localhost:5173`. The sidecar binary is staged under `src-tauri/binaries/` for the development session.

For UI-only work, run Vite directly:

```bash
npm run dev --workspace=src/ui
```

This serves the React application without the Tauri shell. Browser end-to-end tests provide a stand-in for the Tauri bridge and start the real Go backend as needed.

### Run the backend directly

Build the CLI/backend executable without Tauri:

```bash
mkdir -p target/bin
go build -o target/bin/datamancer-backend ./src/backend
target/bin/datamancer-backend steps --json
```

Use a checked-in recipe for a complete local run:

```bash
target/bin/datamancer-backend run \
  --recipe examples/monthly-customers.recipe.yaml \
  --input examples/monthly-customers-next.csv \
  --out target/clean-customers.csv \
  --data-dir target/datamancer-cli
```

Use a separate `--data-dir` for local experiments so development state does not conflict with a running desktop process.

## Build commands

### npm scripts

| Command | Description |
|---|---|
| `npm run dev` | Builds the native Go sidecar, then starts Tauri development mode. |
| `npm run build` | Builds the native Go sidecar, builds the UI, and creates the configured Tauri bundle. |
| `npm test` | Runs the `src/ui` Vitest suite. |
| `npm run lint` | Runs the UI TypeScript checks and oxlint rules. |
| `npm run dev --workspace=src/ui` | Starts the UI's Vite development server without Tauri. |
| `npm run build --workspace=src/ui` | Type-checks and bundles the React UI into `src/ui/dist`. |
| `npm run preview --workspace=src/ui` | Serves the built UI with Vite preview. |
| `npm run test --workspace=src/ui` | Runs UI unit tests with Vitest. |
| `npm run e2e --workspace=src/ui` | Runs Playwright browser tests in `src/ui/e2e`. |
| `npm run lint --workspace=src/ui` | Runs TypeScript checks and oxlint for `src` and `e2e`. |

The root Tauri configuration invokes the workspace UI commands through `beforeDevCommand` and `beforeBuildCommand` in `src-tauri/tauri.conf.json`. The configured desktop bundle target is a Linux `.deb`; platform-specific candidate workflows also define macOS DMG and Windows NSIS builds.

### Make targets

The Makefile provides the common cross-layer workflow:

| Command | Description |
|---|---|
| `make install` | Runs `npm install` and `go mod download`. |
| `make dev` | Runs `npm run dev`. |
| `make build` | Runs `npm run build`. |
| `make go-build` | Builds the native Go sidecar through `scripts/build-sidecar.mjs`. |
| `make test` | Runs Go tests and UI tests. |
| `make lint` | Runs UI linting, `go vet`, and staticcheck. |
| `make bench-large` | Runs the opt-in large-data benchmark; `DATAMANCER_BENCH_ROWS` controls generated rows. |
| `make notices` | Regenerates third-party license notices. |
| `make vuln` | Runs Go vulnerability checks and the production npm audit. |

## Project layout

```
src/backend/          Go sidecar and CLI (datamancer-backend)
  main.go, testcmd.go, agent_cmds.go   desktop, run, test, inspect, steps, automate, restore
  domain/             core types: Dataset, Workflow, Step, Run, Binding, Issue
  server/             HTTP API used by the desktop
  duckdb/             snapshot-backed engine: transforms, profiles, grid queries
  workflow/ recipe/   step plans and workflow.v1 YAML
  binding/            input contracts and column mapping
  catalog/            step catalog, recipe JSON Schema and validation
  profiler/ generate/ diagnose/   issue scan, scan drafts, failed-run fixes
  importer/ exporter/ files and SQLite in and out
  automation/ scheduler/          inbox folders and the job queue
  store/ backup/ report/          SQLite metadata, archives, HTML run reports
  transform/          operation validation and per-cell rules shared with DuckDB UDFs
  reference/          in-memory transform and profile models; imported only by parity tests
src/ui/src/           React UI: api/, store/, hooks/, components/, views/
src-tauri/            Tauri shell: sidecar lifecycle and the invoke bridge
```

## Go development

Backend packages are under `src/backend/`. Run the complete Go suite, including race detection when matching CI, with:

```bash
go test ./...
go test -race ./...
```

Before submitting backend changes, also run:

```bash
gofmt -w src/backend
go vet ./...
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
```

The backend entry point is `src/backend/main.go`. It serves the desktop sidecar with `serve` and provides headless commands such as `run` (with `--dry-run`), `test`, `inspect` (with `--draft`), `steps` (with `--schema`), `automate`, and `restore`.

## UI development

React and TypeScript sources are under `src/ui/src/`; Playwright tests are under `src/ui/e2e/`.

Run unit tests and static checks with:

```bash
npm test --workspace=src/ui
npm run lint --workspace=src/ui
```

Run browser tests with:

```bash
npx playwright install --with-deps chromium
npm run e2e --workspace=src/ui
```

The Playwright configuration starts Vite on port `5173` and a production preview on port `4173`. A server already on those ports is never reused unless `E2E_REUSE_SERVERS=1` is set. The ports are fixed: `E2E_DEV_PORT` and `E2E_PREVIEW_PORT` fail the run, since the backend trusts WebSocket origins only on port 5173. It uses the real Go backend through the fixtures in `src/ui/e2e/`; no provider credentials or live AI service is required.

## Tauri development

Rust sources and Tauri configuration are under `src-tauri/`. The Tauri shell starts the Go sidecar and bridges frontend requests to the authenticated loopback backend. Tauri development therefore requires Rust, the host WebView dependencies, Go, and Node.js.

For a complete desktop development cycle:

```bash
npm run dev
npm run build
```

The build script detects the native Rust host target and builds the matching Go sidecar before invoking Tauri. Cross-compiling the sidecar is not configured by the repository script; use a matching native toolchain for local desktop builds.

## Code style

- **Go:** run `gofmt`; CI checks that all files under `src/` are formatted. `go vet` and staticcheck are required by `make lint`.
- **TypeScript/React:** TypeScript compiler checks run through the UI `lint` script. oxlint uses `src/ui/.oxlintrc.json` and denies warnings.
- **Tauri/Rust:** use standard Rust formatting and compiler checks when changing `src-tauri`; the repository build compiles the Tauri crate as part of `npm run build`.
- No Prettier configuration is present; do not introduce formatting changes unrelated to the touched code.

## Branches and pull requests

No branch naming convention is documented in the repository. The current contribution policy is described in [CONTRIBUTING.md](../../CONTRIBUTING.md): external code contributions are not currently accepted, while bug reports, feature ideas, and security reports are welcome. Maintainer or fork development should run the relevant tests and checks above; dependency changes also require `make notices` and a license review.

## Recommended verification sequence

For changes spanning the backend, UI, or desktop shell:

```bash
make lint
make test
npm run build
```

For UI browser behavior, add:

```bash
npm run e2e --workspace=src/ui
```

Avoid committing generated binaries, build output, test reports, or local data directories.
