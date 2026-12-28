# GitHub repository safety

These are **owner-only proposals** for `jacoblehr/datamancer`. Committing this guide does not change GitHub settings. Review the current settings before applying a proposal.

## Enable secret scanning and Dependabot security updates (item 69)

Dependabot version updates are configured in `.github/dependabot.yml`. The security settings are separate; using an authenticated repository administrator's `gh` session, run these commands only after owner approval:

```sh
printf '%s\n' '{"security_and_analysis":{"secret_scanning":{"status":"enabled"},"secret_scanning_push_protection":{"status":"enabled"}}}' |
  gh api --method PATCH repos/jacoblehr/datamancer --input - --silent
gh api --method PUT repos/jacoblehr/datamancer/vulnerability-alerts --silent
gh api --method PUT repos/jacoblehr/datamancer/automated-security-fixes --silent
```

Verify the three reported statuses are `enabled`, and confirm that the vulnerability-alerts endpoint returns `204`:

```sh
gh api repos/jacoblehr/datamancer --jq '.security_and_analysis | {secret_scanning, secret_scanning_push_protection, dependabot_security_updates}'
gh api --include repos/jacoblehr/datamancer/vulnerability-alerts
```

Triage the first alerts in the repository's Security tab. Revoke and rotate any exposed credentials before resolving their alerts; do not copy values into issues, logs, or PRs. For Dependabot alerts, review affected code paths, update and test where possible, and record the rationale for any dismissal or deferral.
