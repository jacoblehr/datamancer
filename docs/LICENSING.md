# Licensing notes

Refinery is `AGPL-3.0-only`. The full text is in [LICENSE](../LICENSE); the SPDX identifier is set in `package.json`, `src/ui/package.json`, `src-tauri/Cargo.toml` and `src-tauri/tauri.conf.json`.

## Change from MIT

Versions published before this change (everything up to commit `2d2bb3c`) were released under the MIT licence, and recipients of those copies keep the rights MIT gave them. Copyright is held by one author (every commit is by Jake Lehr), so the relicensing needed no one else's consent. Releases from this change on are AGPL-3.0-only.

## Third-party dependencies

Checked on the day of the change against the production dependency closure of each toolchain. Every licence is permissive or, in two cases, file-level copyleft that AGPL-3.0 can include.

| Ecosystem | Result |
|---|---|
| Go (37 modules) | MIT, BSD-2/3, Apache-2.0 and one MPL-2.0 module (`github.com/go-sql-driver/mysql`). MPL-2.0 allows combination with AGPL-3.0 (its section 3.3); keep that module's own licence file with it. |
| npm, production (54 packages) | MIT, ISC, BSD-3-Clause, Apache-2.0 and dual-licensed `MIT OR Apache-2.0`. |
| Rust (468 crates, mostly build-time and platform glue) | MIT, Apache-2.0, Zlib, Unlicense and dual combinations, plus MPL-2.0 (`cssparser`, `dtoa-short`). |

No GPL-2.0-only, proprietary or unlicensed dependency was found. Re-run the check when dependencies change; a new dependency under a licence that is not AGPL-compatible (GPL-2.0-only, SSPL, a source-available or non-commercial licence) needs a decision before it ships.

## Before distributing builds

- **Notices:** permissive licences require their copyright notice and licence text to travel with binary distributions. Generate a third-party notices file from the three dependency sets and ship it with installers. It is not generated yet.
- **Source offer:** an installer is a distribution, so provide the corresponding source (the repository tag for that release is enough) and say where it is in the app's About text or the release notes.
- **Trademark:** the licence covers code, not the name or logo. If the name matters commercially, register it and write a short trademark policy.

## If you plan dual licensing or paid editions

These are the open decisions; none is needed to ship the AGPL release.

- **Contributions:** the repository has one author today. Before accepting outside contributions, put a contributor licence agreement in place that lets the project relicense them commercially; without one, contributions arrive AGPL-only and a proprietary edition cannot include them. Until then, treat external pull requests as not accepted.
- **Module boundary:** keep community and any future proprietary extensions behind a clear interface (the Phase 16 plugin design is the natural seam), so proprietary code never has to be linked into the AGPL core.
- **Review:** have a software IP lawyer review the CLA and any commercial licence text before you sell licences.
