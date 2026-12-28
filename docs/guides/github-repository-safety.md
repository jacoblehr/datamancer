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

## Require passing CI on `main` (item 72)

Wait until the grid fix is reviewed and passes the 30-run stress step in the pull request's browser job. That step runs on pull requests that change the grid spec. Once the manual trigger is available on the default branch, `gh workflow run ci.yml --repo jacoblehr/datamancer --ref <branch> -f repeat_grid=true` also requests the stress step.

The proposal requires pull requests with up-to-date, passing CI, including for administrators. It does not require an approving review on GitHub; the owner can choose a nonzero count if another reviewer will always be available. It blocks force pushes and branch deletion. The check contexts below are the actual job names, scoped to the GitHub Actions app (`15368`). Desktop bundle candidates only run on main pushes, and test discovery runs on a schedule or by hand, so neither is required. CodeQL default setup remains separate from these workflow checks.

Check for preexisting protection and rules before proceeding; the `PUT` replaces classic branch protection, so stop if a policy already exists and reconcile it first:

```sh
gh api repos/jacoblehr/datamancer/branches/main/protection
gh api repos/jacoblehr/datamancer/rules/branches/main
```

After owner approval, and only if the first call reports `Branch not protected` and there are no conflicting rules, run:

```sh
jq -n '{
  required_status_checks: {
    strict: true,
    checks: ([
      "Go backend",
      "Go backend (macos-15)",
      "Go backend (windows-2025)",
      "UI",
      "Browser smoke test (UI + real backend)",
      "Rust shell",
      "Linux package"
    ] | map({context: ., app_id: 15368}))
  },
  enforce_admins: true,
  required_pull_request_reviews: {required_approving_review_count: 0},
  restrictions: null,
  allow_force_pushes: false,
  allow_deletions: false
}' | gh api --method PUT repos/jacoblehr/datamancer/branches/main/protection --input - --silent
```

Verify the policy with `gh api repos/jacoblehr/datamancer/branches/main/protection`. On a pull request targeting `main` with a failing required check, confirm the merge control is disabled; do not attempt to merge it.
