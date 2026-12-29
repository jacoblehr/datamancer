# Getting started with Datamancer

Datamancer is a local-first desktop workbench and command-line runner to understand, prepare and check recurring exports
with repeatable workflows. It also compares datasets for reconciliation and migration verification. No hosted Datamancer service or AI provider is required.

## Get Datamancer

**Clone the source** (used by the steps below):

```bash
git clone https://github.com/jacoblehr/datamancer.git
cd datamancer
```

**Or download the desktop app.** The releases predate the preparation features (open one file, view affected rows,
preview fixes, publish passing output, run on a new file). For those, run from source; see
[what the releases lack](../../README.md#what-the-releases-lack).

- [Linux x64 `.deb` — v0.1.1](https://github.com/jacoblehr/datamancer/releases/download/v0.1.1/Datamancer_0.1.1_amd64.deb)
- [macOS ARM64 `.dmg` — v0.1.0 only](https://github.com/jacoblehr/datamancer/releases/download/v0.1.0/Datamancer_0.1.0_aarch64.dmg)
- [Windows x64 `.exe` — v0.1.0 only](https://github.com/jacoblehr/datamancer/releases/download/v0.1.0/Datamancer_0.1.0_x64-setup.exe)

These are **unsigned prereleases**, so your operating system may warn or refuse to open them. Check your download
against `SHA256SUMS` on the matching release page: [v0.1.1](https://github.com/jacoblehr/datamancer/releases/tag/v0.1.1)
or [v0.1.0](https://github.com/jacoblehr/datamancer/releases/tag/v0.1.0). Installation of the v0.1.1 package was manually
verified only in a Debian 13 (trixie) x64 container; upgrading from v0.1.0 has not been verified.

In v0.1.0, the comparison below is **Migration rehearsal** under **More samples** on Home.

## First run: compare two exports

To prepare a single export in the desktop app instead, see
[prepare a recurring export](../../README.md#prepare-a-recurring-export).

You need Go (the version in `go.mod`) and a C/C++ compiler with CGO, which DuckDB requires. Node.js, Rust and the
desktop app are not needed. In a Bash shell at the repository root:

```bash
mkdir -p target/bin
CGO_ENABLED=1 go build -o target/bin/datamancer-backend ./src/backend
workdir=$(mktemp -d)
target/bin/datamancer-backend run \
  --recipe examples/sample-compare/customers.recipe.yaml \
  --input examples/sample-compare/legacy-customers.csv \
  --input replacement=examples/sample-compare/replacement-customers.csv \
  --data-dir "$workdir/state" --out "$workdir/findings.csv" \
  --report "$workdir/comparison.html"
echo "exit $?, report: $workdir/comparison.html"
```

**Exit `3` is expected:** the sample has one changed balance, one missing customer and one unexpected customer. The run
does not publish `findings.csv`, but it writes the HTML report. Open it in a browser. Your source files are unchanged.

Then try the larger [invoice migration](../../examples/sample-invoice-migration/README.md) (composite keys, reformatted
codes and dates) and the [balance migration](../../examples/sample-balance-migration/README.md) (tolerance and duplicate
keys). For your own exports, see [headless runs](headless.md).

## Desktop app from source

This also needs Node.js `>= 20.19.0` or `>= 22.12.0`, stable Rust via `rustup`, the Tauri system dependencies for your OS
and a graphical session. On Linux, the build workflow installs:

```bash
sudo apt-get update
sudo apt-get install -y libwebkit2gtk-4.1-dev libayatana-appindicator3-dev librsvg2-dev libssl-dev xvfb xauth x11-utils dbus-x11
```

On macOS, install Xcode Command Line Tools. On Windows, install the Visual Studio C++ build tools, WebView2 and MSYS2
UCRT64 GCC; add `C:\msys64\ucrt64\bin` to `PATH` and set `CGO_ENABLED=1`.

```bash
npm ci && go mod download
npm run dev     # run with hot reload
npm run build   # or bundle the app for this OS
```

In the app, choose **Try the invoice migration sample** on Home, run it, then open **Compare**.

## Common setup issues

- **`npm run dev` cannot find Rust or Tauri dependencies:** install stable Rust with `rustup` and the host-specific Tauri WebView packages listed under [Desktop app from source](#desktop-app-from-source), then rerun `npm ci` if dependency installation was interrupted.
- **The Go build fails in DuckDB or CGO:** use a native compiler and ensure CGO is enabled. Windows builds specifically require MSYS2 UCRT64 GCC on `PATH` and `CGO_ENABLED=1`.
- **The desktop or CLI reports that the data directory is already in use:** Datamancer permits one writer per data directory. Stop the desktop, automation worker, or other CLI process, or pass a different `--data-dir` to the headless command.

## Next steps

- [Architecture overview](../architecture/overview.md) — component boundaries and data flow.
- [Configuration reference](../configuration/reference.md) — data directories and resource limits.
- [Development guide](development.md) — build, lint, and contributor commands.
- [Testing overview](../testing/overview.md) — test commands and CI coverage.
- [README](../../README.md) — product features and additional recipe examples.
