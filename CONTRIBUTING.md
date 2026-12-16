# Contributing

Thanks for your interest in Datamancer.

## Pull requests

Datamancer is licensed under AGPL-3.0-only and its copyright is held by one author, which keeps the option of offering it under other terms (for example a commercial licence). **External code contributions are not being accepted yet**: until a contributor licence agreement is in place, a contributed patch would arrive under the AGPL only and could not be relicensed.

What is welcome now, with no agreement needed:

- Bug reports with the smallest input that reproduces the problem (a recipe plus a few rows of synthetic data is ideal; do not attach real data).
- Feature ideas and use cases. Describe the recurring job you are trying to run.
- Security reports: please do not open a public issue; contact the maintainer directly.

## Working on the code (maintainer and forks)

- `make test` runs Go and UI tests; `make lint` runs `go vet`, staticcheck, TypeScript 7 type-checking and oxlint; `make vuln` checks dependencies for known vulnerabilities.
- `make test-properties`, `make test-fuzz` and `make test-mutation` run the generative tests described in [the testing guide](docs/GENERATIVE-TESTING-PLAN.md).
- After changing dependencies, regenerate the licence notices with `make notices` and review any new licence (see [licensing notes](docs/LICENSING.md)).

## Forks

The AGPL lets you fork, modify and redistribute. A modified version you distribute or offer over a network must carry the same licence and its source. Please do not present a modified version as the official "Datamancer"; see the [trademark note](TRADEMARKS.md).
