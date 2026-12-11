# Release checks

## Recipe parity

`go test ./src/backend/server -run TestDesktopRecipeExportMatchesHeadlessAcrossMonths` imports a YAML recipe into a project, exports it through the same file endpoint the desktop uses, and runs two months through the desktop API and headless runner. The second month renames columns in both the primary and reference inputs. The test compares output CSV bytes and verifies that a restored backup can re-export the first run.

`go test ./src/backend -run 'TestRunCommand.*Drift'` checks CLI behavior: strict runs exit `3` without overwriting an existing export, even when only the reference has drifted, and rejected runs do not advance the baseline.

## Debian package

CI builds the `.deb`, installs it with APT, and runs `bash scripts/smoke-linux-package.sh`. The smoke test runs the packaged CLI, then launches the desktop under Xvfb with an isolated data directory. It checks for a visible window and initialized sidecar database; it does not drive the UI or test signing.

To smoke-test without installing locally, with Xvfb, xauth, xwininfo and D-Bus installed:

```bash
npm run build
scratch=$(mktemp -d)
dpkg-deb -x target/release/bundle/deb/Refinery_0.1.0_amd64.deb "$scratch"
bash scripts/smoke-linux-package.sh "$scratch/usr/bin"
rm -rf -- "$scratch"
```

## macOS and Windows candidates

Run [Desktop bundle candidates](../.github/workflows/desktop-bundles.yml) manually in GitHub Actions. It builds natively on macOS ARM64 (`.dmg`) and Windows x64 (NSIS) and smoke-tests the built Go sidecar. For local native builds, install Xcode Command Line Tools on macOS; on Windows install the Visual Studio C++ build tools, WebView2 and MSYS2 UCRT64 GCC (put `C:\msys64\ucrt64\bin` on `PATH` and set `CGO_ENABLED=1`). Then run `npm ci` and `npm run build`.

The candidate workflow does not install and launch those bundles. Before publishing, test installer and sidecar startup on each target, provision platform signing and macOS notarization credentials, and configure and test signed updates against a release endpoint. Do not publish credentials or unsigned candidates as production releases.
