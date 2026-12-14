<!-- generated-by: gsd-doc-writer -->
# Getting started

Refinery is a local-first desktop workbench and command-line runner for repeatable tabular-data cleanup. It is built from this repository; no hosted Refinery service or AI provider is required.

## Prerequisites

### CLI-only use

- Node.js `>= 20.19.0` or `>= 22.12.0` for the repository scripts.
- Go `1.26.12`, as pinned by `go.mod`.
- A native C/C++ compiler and CGO support, required by the DuckDB dependency.

The CLI does not require Rust, Tauri, or a desktop WebView.

### Desktop development

Desktop development additionally requires stable Rust via `rustup`, the Tauri system dependencies for the host OS, and a graphical session.

On Linux, the repository's build workflow installs these Tauri and package-smoke dependencies:

```bash
sudo apt-get update
sudo apt-get install -y libwebkit2gtk-4.1-dev libayatana-appindicator3-dev librsvg2-dev libssl-dev xvfb xauth x11-utils dbus-x11
```

On macOS, install Xcode Command Line Tools. On Windows, install the Visual Studio C++ build tools, WebView2, and MSYS2 UCRT64 GCC; add `C:\msys64\ucrt64\bin` to `PATH` and set `CGO_ENABLED=1` when building. These are native build prerequisites, not production-release requirements.

## Installation

Clone the repository, enter it, and install JavaScript and Go dependencies:

```bash
git clone https://github.com/jacoblehr/refinery.git
cd refinery
npm install
go mod download
```

`npm install` installs the root Tauri CLI and the `src/ui` workspace dependencies. The repository is private and is intended to be built from source.

## First run: desktop app

Start the Tauri desktop shell with the UI development server and a freshly built Go sidecar:

```bash
npm run dev
```

The development UI is served at `http://localhost:5173` by the Tauri configuration. In the app, choose **Open sample** to load a bundled workflow, or import one of the files under `examples/`.

To build the desktop bundle instead of running development mode:

```bash
npm run build
```

The configured bundle target is a Linux `.deb`; macOS ARM64 and Windows x64 candidate workflows also exist, but installed-app verification and signed production releases are not complete.

## First run: CLI

Build the backend executable directly, then run the checked-in monthly-customer recipe against its next-month input:

```bash
mkdir -p target/bin
go build -o target/bin/refinery-backend ./src/backend

target/bin/refinery-backend run \
  --recipe examples/monthly-customers.recipe.yaml \
  --input examples/monthly-customers-next.csv \
  --out target/clean-customers.csv \
  --data-dir target/refinery-cli
```

The recipe uses `workflow.v1`, accepts the input's `customer_name` alias for the required `name` column, trims names, and validates email values. The output is written to `target/clean-customers.csv`; the source files are unchanged. The separate `--data-dir` keeps this example's contract and cache out of the default `~/.refinery-cli` directory.

Useful data-free CLI checks include:

```bash
target/bin/refinery-backend steps --json
target/bin/refinery-backend schema
target/bin/refinery-backend validate --recipe examples/monthly-customers.recipe.yaml
```

These commands do not need an external database, hosted service, or model provider.

## Common setup issues

- **`npm run dev` cannot find Rust or Tauri dependencies:** install stable Rust with `rustup` and the host-specific Tauri WebView packages listed under [Prerequisites](#desktop-development), then rerun `npm install` if dependency installation was interrupted.
- **The Go build fails in DuckDB or CGO:** use a native compiler and ensure CGO is enabled. Windows builds specifically require MSYS2 UCRT64 GCC on `PATH` and `CGO_ENABLED=1`.
- **The desktop or CLI reports that the data directory is already in use:** Refinery permits one writer per data directory. Stop the desktop, automation worker, or other CLI process, or pass a different `--data-dir` to the headless command.
- **The optional assistant asks for provider setup:** assistant features are off by default and are not part of the onboarding path. Skip them; the bundled samples, desktop workflow engine, and CLI recipes work without API credentials, a subscription CLI, or network access.

## Next steps

- [Architecture overview](../architecture/overview.md) — component boundaries and data flow.
- [Configuration reference](../configuration/reference.md) — data directories, resource limits, and optional assistant settings.
- [Development guide](development.md) — build, lint, and contributor commands.
- [Testing overview](../testing/overview.md) — test commands and CI coverage.
- [README](../../README.md) — product features and additional recipe examples.
