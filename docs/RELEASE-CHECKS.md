# Release checks

## Which releases the gates apply to

The stable-release gates below apply to **stable** releases. Unsigned prereleases may be public. Mark each one as a
pre-release on GitHub and say that it is unsigned in its release notes and wherever the README links to it.

The 0.1.x line is planned as signed, manually updated releases. Until signed installers exist, every 0.1.x build stays
labelled prerelease on **all three platforms**, including Linux.

## Installer distribution is off

This applies to both prereleases and stable releases. CI builds and smoke-tests installers but does not upload them. Do not upload or publish new installers by hand while `DISTRIBUTE_INSTALLERS` is off. See the [licensing notes](LICENSING.md#installer-distribution-is-off) for what to review before turning it on.

## Preparing a release

`v0.1.0` and `v0.1.1` are already tagged and published as unsigned prereleases. For the next release, set the
new version in `src/ui/package.json`, `package-lock.json`, `src-tauri/Cargo.toml`, `Cargo.lock` and
`src-tauri/tauri.conf.json`, and draft notes under `docs/releases/`, titled
`# Datamancer <version>: data migration verification`. Don't create the tag until the release commit is
selected and the checks below pass. CI runs `npm run check:versions` and fails if these files disagree.

Every candidate build uses the release version, so its installer is named Tauri's name with `-candidate.<sha7>` before the extension, for example `Datamancer_0.1.1_amd64-candidate.d087138.deb`. Its `BUILD-INFO.txt` says it is an unreleased candidate. The release name is the same without the `-candidate.<sha7>` infix.

Only the previous database schema version upgrades, and an unknown version is refused (`initSchema` in
`src/backend/store/store.go`), so bump `SchemaVersion` at most once per release.

1. Start from a clean checkout of the proposed release commit and run `npm ci`. Regenerate and review the notices as described below. If a change is needed, include it before selecting the release commit.
2. Require green CI on the exact commit, including the browser suite and Linux package smoke. Build native candidates from that same commit, and keep the checksums and installed-app verification records with the artifacts.
3. Check that every published installer includes `LICENSE` and `THIRD-PARTY-NOTICES.md` (the Debian package installs the licence as `copyright`).
4. For a stable release, pass every [stable-release gate](#stable-release-gates).
5. Tag the verified commit. Publish the finalized notes with the corresponding source link and SHA-256 checksums for the **final** installers; regenerate the checksums after signing.
6. Publish the verified installer under its release name. In the candidate directory, rename the installer to remove `-candidate.<sha7>`, then regenerate `SHA256SUMS` for that renamed file only (`sha256sum -- <file> > SHA256SUMS`, or `shasum -a 256` on macOS). Publish only the installer and `SHA256SUMS`. Keep `BUILD-INFO.txt` and the smoke logs with the artifacts as records; do not publish them.

## Stable-release gates

- **Signed installers.** macOS: Developer ID signed and notarised. Windows: Authenticode signed. Linux: the definition of
  signed is **deferred**, so Linux releases stay marked as prereleases until it is decided. Proposed, not adopted:
  published SHA-256 checksums plus a GitHub artifact attestation.
- **Manual upgrade keeps data.** Install the previous release, create data with it, install the candidate over it, and
  confirm that projects, datasets, workflows and runs are still there.
- **Backup and restore note.** The release notes say how to [back up and restore](guides/headless.md) before upgrading.
- **Installed checks on each shipped platform.** Complete the [clean installed-app check](#clean-installed-app-check).

Auto-update and staged rollout are deferred and are not gates; users update by installing the new release by hand.

## Licence obligations (every release)

Datamancer is AGPL-3.0-only; see [licensing notes](LICENSING.md).

1. Run `make notices` and commit `THIRD-PARTY-NOTICES.md` if it changed. Dependencies change licence terms rarely but not never, so read the diff for any new licence or any `GPL`, `SSPL`, source-available or non-commercial term that has no permissive alternative.
2. Tag the release commit. The tag is the source offer for that build: put the repository URL and the tag in the release notes.
3. Verify that both notices match the release commit's copies on each target. On Linux, inspect `/usr/share/doc/datamancer/` in the `.deb`: `copyright` is the copy of `LICENSE`. On macOS, inspect `Datamancer.app/Contents/Resources/licenses/` in the mounted `.dmg`. On Windows, inspect the installed app's `licenses/` directory.
4. The app's home screen states the licence and where the source is; keep that text accurate if the repository moves.

## Recipe parity

`go test ./src/backend/server -run TestDesktopRecipeExportMatchesHeadlessAcrossMonths` imports a YAML recipe into a project, exports it through the same file endpoint the desktop uses, and runs two months through the desktop API and headless runner. The second month renames columns in both the primary and reference inputs. The test compares output CSV bytes and verifies that a restored backup can re-export the first run.

`go test ./src/backend -run 'TestRunCommand.*Drift'` checks CLI behavior: strict runs exit `3` without overwriting an existing export, even when only the reference has drifted, and rejected runs do not advance the baseline.

## Debian package

CI builds the `.deb`, installs it with APT, and runs `bash scripts/smoke-linux-package.sh`. The smoke test runs the packaged CLI, then launches the desktop under Xvfb with an isolated data directory. It checks for a visible window and initialized sidecar database; it does not drive the UI or test signing.

To smoke-test without installing locally, with Xvfb, xauth, xwininfo and D-Bus installed:

```bash
npm run build
scratch=$(mktemp -d)
dpkg-deb -x target/release/bundle/deb/Datamancer_*_amd64.deb "$scratch"
bash scripts/smoke-linux-package.sh "$scratch/usr/bin"
rm -rf -- "$scratch"
```

## macOS bundle minimum

Datamancer supports Apple silicon Macs running macOS 15 or later. The macOS Tauri override sets the app's
`LSMinimumSystemVersion` to `15.0`. Before running any installed binary, the macOS CI smoke test checks the app copied
from the candidate `.dmg`. It fails if the plist minimum is lower than the deployment target of any bundled Mach-O
binary, including the backend and every slice of a universal binary. This checks metadata, not startup on every
supported macOS version.

To check an existing app bundle or run the fixture tests (including the 10.13 plist vs. 15.0 backend mismatch):

```bash
python3 scripts/check_macos_bundle.py /path/to/Datamancer.app
python3 scripts/test_check_macos_bundle.py
```

Both commands can run on Linux or macOS with Python 3.11 or later. The bundle command requires an extracted `.app`.

## Candidate artifacts

Pushes to `main` run the [desktop bundle matrix](../.github/workflows/desktop-bundles.yml) in [CI](https://github.com/jacoblehr/datamancer/actions/workflows/ci.yml?query=branch%3Amain+event%3Apush). To test another ref or rebuild a candidate, run **Desktop bundle candidates** manually in GitHub Actions. Each platform installs the staged installer and tests the installed CLI and desktop startup (window and database), with `scripts/smoke-linux-package.sh`, `scripts/smoke-macos-app.sh` and `scripts/smoke-windows-app.ps1`. None of them drives the UI. While [distribution is off](#installer-distribution-is-off), CI uploads no candidate artifacts; see the job log for smoke output.

When distribution is enabled, sign in to GitHub and use the run's **Artifacts** section to download `datamancer-linux-x64-candidate`, `datamancer-macos-arm64-candidate`, and `datamancer-windows-x64-candidate` from the **same** run and attempt. Each contains the native installer, `BUILD-INFO.txt`, `SHA256SUMS`, and its automated smoke log. Check the job result even if an artifact exists: candidates and logs can still be uploaded if a smoke check fails after staging. These are not signed production releases.

For local native builds, install Xcode Command Line Tools on macOS; on Windows install the Visual Studio C++ build tools, WebView2 and MSYS2 UCRT64 GCC 15 (the bundled DuckDB archive requires its emulated TLS symbols; put `C:\msys64\ucrt64\bin` on `PATH` and set `CGO_ENABLED=1`). Then run `npm ci` and `npm run build`.

## Clean installed-app check

Use a disposable VM or test account on each target with no prior Datamancer install. Use only the synthetic sample. Record the tester OS version and architecture separately from the build runner's in `BUILD-INFO.txt`.

| Target | Verify checksum from the downloaded artifact directory | Install and launch |
| --- | --- | --- |
| Linux x64 | `sha256sum -c SHA256SUMS` | `sudo apt install ./*.deb`; run `datamancer` from the test user's shell. |
| macOS ARM64 (15 or later) | `shasum -a 256 -c SHA256SUMS` | Mount the `.dmg`, copy `Datamancer.app` to Applications, and run the executable named by `CFBundleExecutable` in the app's `Contents/Info.plist` from `Contents/MacOS/`. |
| Windows x64 | `Get-ChildItem *-setup*.exe \| Get-FileHash -Algorithm SHA256`; compare the installer hash to `SHA256SUMS` (case-insensitive). | Run the NSIS installer without launching at the end; launch the installed executable from PowerShell (find its path via the installed shortcut). |

1. Set `DATAMANCER_DATA_DIR` to an absolute path in a new disposable directory **before** starting the installed app. Use `export DATAMANCER_DATA_DIR="$(mktemp -d)"` on Linux/macOS or `$env:DATAMANCER_DATA_DIR = (New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid().ToString()))).FullName` in PowerShell. Launch from that shell and verify `datamancer.db` appears in that directory. If installer or OS trust policy blocks the test, record the blocker rather than disabling protections system-wide.
2. Open **Home → Samples → Statement reconciliation** and install the sample. Run the January workflow with the default statement and ledger, open the result, and export it as CSV outside the data directory. Compare header, row order and values to [`jan.csv` in the sample walkthrough](../examples/sample-reconciliation/README.md#cli). Keep the exported CSV as evidence.
3. Quit the app fully (including its sidecar), then relaunch the installed app in the same shell without changing `DATAMANCER_DATA_DIR`. Reopen the workflow and its existing January run **without rerunning or reinstalling the sample**. Export again and confirm the CSV is identical.
4. Complete the [native migration rehearsal checks](MIGRATION-PILOT.md#native-rehearsal-checks), including the rejected-run path and native save dialog. Data must remain selected until the user opens Compare.
5. Save the completed matrix below alongside the downloaded artifacts and synthetic exports. Mark each check `pass`, `fail`, or `blocked` and note the reason for anything other than `pass`. An automated startup check is not evidence that gallery, export, or relaunch worked.

| Target | Tester OS/version | Installer SHA-256 | Clean install & launch | Sample run & export | Relaunch & re-export | Evidence / blocker |
| --- | --- | --- | --- | --- | --- | --- |
| Linux x64 | Debian 13.8 x64 | `f3d431e0a8b6318c8425a1c5033032a113608c0d9788f04e6c2dc2b160233371` | pass (isolated install) | pass | pass | Datamancer `0.1.0` (`amd64`); native dialogs failed to draw under Xvfb/X11 but drew correctly on GNOME Wayland. See below. |
| macOS ARM64 | — | — | blocked | blocked | blocked | Native installed-app test not yet recorded. |
| Windows x64 | — | — | blocked | blocked | blocked | Native installed-app test not yet recorded. |

**Linux x64, tagged `v0.1.0` prerelease:** The published checksum matched `Datamancer_0.1.0_amd64.deb`. The release package was installed with `dpkg --root` in an unprivileged user namespace with an isolated package database, then launched under Xvfb/X11 with a fresh `DATAMANCER_DATA_DIR`. This was a package install, not an extraction-only check or a system-wide `apt` install. The app created `datamancer.db`; the Statement reconciliation January export matched the documented CSV byte for byte. After quitting the app and its sidecar, reopening and exporting the same saved run without rerunning it produced an identical CSV.

**Linux native rehearsal:** Data stayed selected until Compare was opened manually. The rejected run, findings export, readiness report, and unchanged rerun behaved as expected. **Native dialog display: fail under Xvfb/X11, pass on GNOME Wayland.** Under Xvfb/X11, from a result, choose **Export → Export CSV**, or from the input grid use **Compare with… → Choose replacement export**. The native dialog contents were black or transparent, although keyboard-based file selection and saving worked. Both dialogs were rechecked on a real Debian 13 GNOME Wayland desktop and drew correctly, in the released `v0.1.0` package and in the PR #4 candidate built from commit `330f985` (`.deb` SHA-256 `6eab19dc9f46cdac0d03546134a342c83a499ea267e49e87f2c8e5c5db4fa95b`). For this recheck each package was extracted into a user directory, not installed, and the dialogs were opened and cancelled only; no file was saved or opened through them.

**Earlier local preflight:** On Debian 13 x64, the bundle built, the staged installer checksum verified, and the extracted package passed the CLI and Xvfb startup smoke. That preflight was not an installed-app check.
