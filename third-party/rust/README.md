# Supplemental Rust notices

The manifest ties fallback text to exact crate versions that lack a packaged licence file. Compare the upstream text when changing versions. The generated notices record any remaining crates without texts as outside the installer target graphs.

| Text | Provenance |
| --- | --- |
| `alloc-stdlib.txt` | [Workspace BSD licence](https://github.com/dropbox/rust-alloc-no-stdlib/blob/0a81fd6928ea3b33c8cd484aa4575d50ffb98012/LICENSE) at the revision of `alloc-stdlib` 0.3.0. |
| `dlopen2.txt` | [Workspace MIT licence](https://github.com/OpenByteDev/dlopen2/blob/cc80e4a0a90d499b677fdf7743699b4b3a43a989/LICENSE) at the revision shared by `dlopen2` and `dlopen2_derive`. |
| `libappindicator.txt` | MIT licence from the published `libappindicator` 0.10.0 sibling crate. Both packages' `.cargo_vcs_info.json` point at the same workspace revision (`d9cfa26a20f9f1f91869d0253acd7d5adeda9999`). |
| `objc2-release.txt`, `objc2-historical-MIT.txt`, `objc2-MIT.txt` | The [workspace licensing statement](https://github.com/madsmtm/objc2/blob/d7d2fa23ceaa5e6096c923b081040e5d81b3b9df/LICENSE.md) is identical at the revisions of all listed crates; it grants an MIT option but links to the generic text. Include the project's [historical MIT notice for Steven Sheldon](https://github.com/madsmtm/objc2/blob/objc2-0.5.2/LICENSE.txt) and its [subsequently published MIT notice for Mads Marquart](https://github.com/madsmtm/objc2/blob/ee9a7ada2131f5944b8750428e265c15632f2a19/LICENSE-MIT.txt) to retain both attributions. |
| `webview2-rs.txt` | [Workspace MIT licence](https://github.com/wravery/webview2-rs/blob/edc2caf886175ccaebe86078c9cfe1ae2a187328/LICENSE) at the revision of the two 0.39.1 crates, byte-identical at the [0.8.1 macros crate revision](https://github.com/wravery/webview2-rs/blob/dffa41a8a46d3f5565eefbff2de57d38d399f158/LICENSE). |

The generator uses the MPL-2.0 text already supplied by the other MPL-2.0 crates for `selectors`, which publishes no separate licence file. It prints matching crates.io source URLs for recipients.
