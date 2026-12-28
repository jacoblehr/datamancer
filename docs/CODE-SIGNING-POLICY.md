# Code signing policy (draft)

> **Draft. Datamancer releases are not code signed today.** No application has been made to SignPath Foundation. Do not
> publish this as the project's policy, or claim SignPath signing, until the project has been accepted.

## Attribution (publish only after acceptance)

Free code signing provided by [SignPath.io](https://about.signpath.io/), certificate by
[SignPath Foundation](https://signpath.org/).

## What gets signed

Only binaries built from this repository under [AGPL-3.0-only](../LICENSE): the Windows app, its `datamancer-backend`
sidecar and the installer. They are built on GitHub-hosted runners by
[the desktop bundle workflow](../.github/workflows/desktop-bundles.yml) from the tagged source. Signed binaries carry
the product name `Datamancer` and the release version.

Third-party components are listed in [the notices](../THIRD-PARTY-NOTICES.md); DuckDB is linked into the sidecar from
the prebuilt archive published for its Go bindings.

## Roles

| Role | Who |
|---|---|
| Authors (may change the source) | Jake Lehr |
| Reviewers (review changes from others) | Jake Lehr. External code contributions are [not accepted](../CONTRIBUTING.md). |
| Approvers (approve each signing request) | Jake Lehr |

Every release signing request needs manual approval. Accounts with these roles must use multi-factor authentication.

## Privacy

Datamancer processes data on the machine where it runs. It has no accounts, telemetry or update checks, and it does not
send your data anywhere. The desktop app talks to its backend over the loopback interface only. It will not transfer
information to other networked systems unless you ask it to, for example by opening the source link in your browser.

On Windows, the installer downloads Microsoft's WebView2 runtime from Microsoft if it is not already installed.

## Reporting

Report a suspected vulnerability or a signed file that did not come from this project as described in
[SECURITY.md](../SECURITY.md).

## Before applying

- Confirm multi-factor authentication on the GitHub account.
- Confirm the privacy statement against the release build, including DuckDB's extension autoloading, which the main
  analysis engine leaves at its default.
- Link this policy from the README and the releases page.
- Decide whether to qualify the name (other projects are also called Datamancer).
