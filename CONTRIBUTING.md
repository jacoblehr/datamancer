# Contributing

Thanks for your interest in Datamancer.

## Pull requests

Datamancer is licensed under [Apache-2.0](LICENSE).
**External code contributions are not being accepted.**

What is welcome:

- Bug reports with the smallest input that reproduces the problem (a recipe plus a few rows of synthetic data is ideal; do not attach real data).
- Feature ideas and use cases. Describe the recurring job you are trying to run.
- Security reports: please do not open a public issue; contact the maintainer directly.

## Working on the code (maintainer and forks)

- `make test` runs Go and UI tests; `make lint` runs `go vet`, staticcheck, TypeScript 7 type-checking and oxlint; `make vuln` checks dependencies for known vulnerabilities.
- `make test-properties`, `make test-fuzz` and `make test-mutation` run the generative tests described in [the testing guide](docs/GENERATIVE-TESTING-PLAN.md).
- After changing dependencies, regenerate the licence notices with `make notices` and review any new licence (see [licensing notes](docs/LICENSING.md)).

## Forks

Apache-2.0 lets you fork, modify and redistribute, including in closed-source products. When you redistribute, include a copy of the licence, keep the existing copyright and attribution notices, and mark the files you changed. Please do not present a modified version as the official "Datamancer"; see the [trademark note](TRADEMARKS.md).
