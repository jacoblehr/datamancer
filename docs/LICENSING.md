# Licensing notes

Datamancer is licensed under `Apache-2.0`. The full text is in [LICENSE](../LICENSE); the SPDX identifier is set in `package.json`, `src/ui/package.json`, `src-tauri/Cargo.toml` and `src-tauri/tauri.conf.json`. The Go module has no licence field, and source files carry no licence headers.

There is no `NOTICE` file. Apache-2.0 does not require the project to have one, and the notices that dependencies ship are reproduced in [THIRD-PARTY-NOTICES.md](../THIRD-PARTY-NOTICES.md).

## Licence history

| Source | Licence |
|---|---|
| Up to and including commit `2d2bb3c` | MIT |
| After that, until the change to Apache-2.0, including releases v0.1.0, v0.1.1 and v0.1.2 | AGPL-3.0-only |
| From the change to Apache-2.0 | Apache-2.0 |

A change of licence is not retroactive: recipients of earlier copies keep the rights those copies came with, and the published v0.1.x releases remain AGPL-3.0-only.

## Copyright

Copyright is held by the maintainer, Jake Lehr (also recorded as Jacob Lehr, same email address), so the change to Apache-2.0 needed no one else's consent. When the history was checked for this change, the only other identities on the main branch were:

- `dependabot[bot]`: dependency version bumps in manifests and lock files.
- `Copilot Autofix`: a co-author trailer on one maintainer commit (#21), from GitHub's automated suggestion tool.
- `worker <worker@local>`: a co-author trailer on two maintainer commits (#53, #54), from the maintainer's own coding agent.

## Contributions

External code contributions are not accepted. Any commit merged from someone else needs a [DCO sign-off](../CONTRIBUTING.md#sign-off-dco). Bug reports and ideas are welcome.

## Copied material

The development skills in `.github/skills/` come from [obra/superpowers](https://github.com/obra/superpowers) and stay under its MIT licence; see [.github/skills/LICENSE](../.github/skills/LICENSE). They are not part of any build. No other copied or vendored source was found (a search for attribution markers and vendored directories, not a line-by-line provenance check).

## Third-party dependencies

Checked for the change to Apache-2.0 against what `scripts/third-party-notices.mjs` lists.

| Ecosystem | Result |
|---|---|
| Go (32 modules and the standard library) | MIT, BSD-2/3-Clause and Apache-2.0. |
| C/C++ (DuckDB v1.1.3 and the code inside its static library) | MIT, BSD, Apache-2.0, Zlib, PostgreSQL, public domain, and the GNU Bison skeleton under GPL with its special exception. |
| npm, production (50 packages) | MIT, ISC, BSD-3-Clause, Apache-2.0 and dual combinations. |
| Rust (418 crates, including all platforms) | Permissive licences or a permissive option, except five crates that are MPL-2.0 only. |

No term found blocks an Apache-2.0 release. Some carry conditions or are copyleft:

- **MPL-2.0 only:** `cssparser`, `cssparser-macros`, `dtoa-short`, `option-ext` and `selectors`. MPL-2.0 is file-level copyleft: it covers these crates' files, not Datamancer's. Because they ship in compiled form, we must tell recipients how to get their source (at no more than the cost of distribution), not restrict their MPL rights in that source, and keep the licence notices. A modified MPL file must be published under MPL-2.0. The notices give the licence and a download address for each version; the script fails if one is not the unmodified crates.io crate. The addresses belong to crates.io, so keep them working or host the source.
- **GNU Bison skeleton:** the SQL parser inside DuckDB contains it. It is GPL, with an exception that allows distribution under other terms because this program is not itself a parser generator.
- **LGPL** is only one option for `r-efi` (`MIT OR Apache-2.0 OR LGPL-2.1-or-later`); Datamancer takes a permissive option.
- **Linux system libraries** (WebKitGTK and GTK under LGPL; libstdc++ and libgcc under GPL with the runtime exception) are linked dynamically and not bundled in the `.deb`.

Re-run the check when dependencies change; a new strong copyleft (GPL or AGPL without such an exception, SSPL), source-available or non-commercial licence without a permissive alternative needs a decision before it ships.

### DuckDB

`go-duckdb` links a prebuilt static library and ships only DuckDB's own licence. The other texts are in [third-party/duckdb](../third-party/duckdb/). For each release platform (linux amd64, macOS arm64, Windows amd64) the script searches that platform's archive for a symbol of each component, and fails if one is missing, appears where it should not, or if `go-duckdb` changes version. jemalloc is in the Linux archive only. Three entries have no symbol to search for and rest on the DuckDB source: `pcg`, the `robin-hood-hashing` function and the `base64` functions.

What that check does not show:

- The Linux binary was built and its symbols inspected. No macOS or Windows binary was linked here; for those only the archives were searched.
- The component list came from DuckDB v1.1.3's `third_party/` and extension directories and from licence markers in its source. It assumes the prebuilt archives were built from that tag, as go-duckdb's `Makefile` says; they were not rebuilt. Code copied into DuckDB without a marker would be missed.

## What the notices do not cover

`THIRD-PARTY-NOTICES.md` is not proven complete. Known gaps:

- **Crates without a licence file.** It names them and their declared licence, but has no licence text or copyright line from their authors (except the MPL text).
- **Windows static runtime.** The backend links the GCC runtime (GPL with the runtime exception), winpthreads and the mingw-w64 runtime statically. Their notices are not included, and what is linked was not inspected.
- **Toolchain and build output.** The Rust standard library, installer and WebView2 bootstrapper code, and CSS or JavaScript that build tools add to the UI bundle are not listed.
- **Upstream `NOTICE` files.** DuckDB's source tree carries none for its copies of Arrow nanoarrow/ADBC, Parquet or Thrift; the upstream files were not checked.
- **Snippets inside DuckDB.** Its source says a Levenshtein function was adapted from Wikibooks and, on Windows, a file time conversion from Stack Overflow. Both sites publish under CC BY-SA, a share-alike licence. DuckDB distributes them under MIT; whether that is sound was not determined.

### Installers are not distributed while these are open

`DISTRIBUTE_INSTALLERS` in [desktop-bundles.yml](../.github/workflows/desktop-bundles.yml) is `'false'`. CI still builds and smoke-tests the installers on all three platforms, but uploads none, and no installer built from Apache-2.0 source is to be published by hand either. No workflow publishes releases.

Set it to `'true'` only in a reviewed change that closes each gap above, or records why that gap does not prevent distribution. The switch does not remove artifacts from earlier runs, does not affect the published v0.1.x releases, and does not stop someone building from source.

## Distributing builds

Done in the repository:

- **Notices:** `THIRD-PARTY-NOTICES.md` lists Go modules and the standard library, DuckDB and the code inside it, the UI's production npm packages, and the desktop shell's normal Rust dependencies for all platforms, with each distinct licence text once; see [its limits](#what-the-notices-do-not-cover). It is generated by `make notices` (`scripts/third-party-notices.mjs`; `--check` verifies it is current) and installed by the `.deb` as `/usr/share/doc/datamancer/THIRD-PARTY-NOTICES.md`, next to the licence as `/usr/share/doc/datamancer/copyright`. The list over-includes crates for platforms the build does not target, which is harmless.
- **Source offer:** the home screen states the licence and the repository URL, and the release checklist (see [release checks](RELEASE-CHECKS.md#licence-obligations-every-release)) requires the release notes to name the tag that matches each build.
- **Trademark:** [TRADEMARKS.md](../TRADEMARKS.md) states that the name is not licensed for modified versions. It is a statement of intent, not a registered mark.
- **Reproducible dependencies:** `Cargo.lock` is now committed. It was ignored before, so Rust dependency versions were not pinned for an application build.

The macOS and Windows Tauri bundle configurations also include both files as app resources. On macOS they are in `Datamancer.app/Contents/Resources/licenses/`; on Windows they are in the installed app's `licenses/` directory. Verify the copies in the final installers before publishing.
