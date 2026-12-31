# Licensing notes

Datamancer is offered only under `AGPL-3.0-only`; there is no commercial licence or other dual licence. The full text is in [LICENSE](../LICENSE); the SPDX identifier is set in `package.json`, `src/ui/package.json`, `src-tauri/Cargo.toml` and `src-tauri/tauri.conf.json`.

## Change from MIT

Versions published before this change (everything up to commit `2d2bb3c`) were released under the MIT licence, and recipients of those copies keep the rights MIT gave them. Copyright is held by one author (every commit is by Jake Lehr), so the relicensing needed no one else's consent. Releases from this change on are AGPL-3.0-only.

## Contributions

External code contributions are not accepted (see [CONTRIBUTING.md](../CONTRIBUTING.md)). Bug reports and ideas are welcome.

## Third-party dependencies

The generated notices record Go modules and the Go standard library, the UI's production npm packages, the desktop shell's normal Rust dependencies, and the C/C++ code identified in DuckDB's static archives and the Windows static runtime. This inventory is not a full audit of the toolchain or installer-generated code.

- **DuckDB:** The notice bundle uses DuckDB's upstream MIT licence for the archive's release tag and supplements the notices missing from `go-duckdb`. [The archive manifest](../third-party/duckdb/README.md) records the reviewed version, component markers and upstream notices. DuckDB's Bison parser skeleton carries a special exception.
- **Rust:** [Supplemental texts](../third-party/rust/README.md) cover crates that ship without a licence file. The generated notices give the MPL-2.0 text and source download links for unmodified MPL-only crates. An all-target entry with no text is listed separately only if it is not in the normal dependency graph of any installer target.
- **Windows:** The Go sidecar uses static linking for DuckDB and the GCC/MinGW-w64 runtime. The [runtime texts](../third-party/windows/README.md) come from the MSYS2 packages. CI checks them against the toolchain before building the Windows candidate.

Re-run the check when dependencies change. A new dependency under a licence incompatible with distribution needs a decision before it ships.

### Distribution hold: DuckDB snippets

DuckDB v1.1.3 identifies two snippets as adaptations from CC BY-SA sources, but ships them in the MIT-licensed code. The project owner must decide whether to obtain separate permission, take an upstream replacement, or document another basis for distribution; adding attribution alone is not a decision on share-alike.

| DuckDB code | Source and finding | Resolution |
|---|---|---|
| [`StringUtil::LevenshteinDistance`](https://github.com/duckdb/duckdb/blob/v1.1.3/src/common/string_util.cpp#L388-L420) | [Wikibooks, “Algorithm Implementation/Strings/Levenshtein distance”, C++](https://en.wikibooks.org/w/index.php?oldid=3744497#C++). This CC BY-SA revision was live when DuckDB [first added](https://github.com/duckdb/duckdb/commit/0850bb66cf15fb300f4b66a64d025e75f0fcd331) the adaptation. DuckDB doesn't pin the exact source revision. | Open: owner decision required. |
| [Windows `FILETIME` conversion](https://github.com/duckdb/duckdb/blob/v1.1.3/src/common/local_file_system.cpp#L994-L998) | [Stack Overflow answer 6161842 by Eugene](https://stackoverflow.com/a/6161842), CC BY-SA 3.0. DuckDB links the question; this answer uses the same named constants and conversion. | Open: owner decision required. |

Both decisions remain open under the [installer distribution hold](#installer-distribution-is-off).

## Distributing builds

Done in the repository:

- **Notices:** `make notices` regenerates `THIRD-PARTY-NOTICES.md`; CI runs `node scripts/third-party-notices.mjs --check` and rejects stale output or missing listed text. The `.deb` installs the notices as `/usr/share/doc/datamancer/THIRD-PARTY-NOTICES.md`, next to the licence as `/usr/share/doc/datamancer/copyright`.
- **Source offer:** the home screen states the licence and the repository URL, and the release checklist (see [release checks](RELEASE-CHECKS.md#licence-obligations-every-release)) requires the release notes to name the tag that matches each build.
- **Trademark:** [TRADEMARKS.md](../TRADEMARKS.md) states that the name is not licensed for modified versions. It is a statement of intent, not a registered mark.
- **Reproducible dependencies:** `Cargo.lock` is now committed. It was ignored before, so Rust dependency versions were not pinned for an application build.

The macOS and Windows Tauri bundle configurations also include both files as app resources. On macOS they are in `Datamancer.app/Contents/Resources/licenses/`; on Windows they are in the installed app's `licenses/` directory. Verify the copies in the final installers before publishing.

### Installer distribution is off

`DISTRIBUTE_INSTALLERS` in [desktop-bundles.yml](../.github/workflows/desktop-bundles.yml) is `'false'` while third-party notice gaps are open. CI still builds and smoke-tests installers on all three platforms, but does not upload them. Do not upload or publish new installers by hand while the gate is off. No workflow publishes releases.

Set the gate to `'true'` only in a reviewed change that closes each notice gap or records why it does not prevent distribution. Review licence texts and copyright notices for crates without licence files, the Windows static runtime, bundled toolchain and installer code, generated UI code, and DuckDB's upstream notices and attributed snippets.

The gate does not remove earlier CI artifacts, affect published releases, or prevent building from source.
