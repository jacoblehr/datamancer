# Remote branch audit — 2026-12-28

**Historical snapshot, not approval to run the commands below.** The source is
[`jacoblehr/datamancer`](https://github.com/jacoblehr/datamancer): Git remote refs
and the GitHub API's repository and all-state pull request records. The branch
heads were unchanged across the PR query. At the time, `main` was the default
branch, automatic branch deletion was off, and none of the 35 PRs were open.

The table counts commits reachable from each branch tip but not from the
observed `main`. A nonzero count can occur even for merged PRs (for example,
after a squash merge). Every listed PR targeted `main`, was opened from this
repository, and recorded the same head SHA as the live branch. “No PR” means
no same-repository head matched that name in the PR inventory.

| Remote branch | Tip SHA | Pull request state | Commits not reachable from `main` |
| --- | --- | --- | ---: |
| `copilot/analyze-test-coverage` | `69238503988be010a21397dc2a2379ac4d66b916` | [#1](https://github.com/jacoblehr/datamancer/pull/1) closed, not merged | 2 |
| `item-90-dataset-delete-guard` | `900b74852443d4919a2cadbb0ea824457eda9c6e` | [#35](https://github.com/jacoblehr/datamancer/pull/35) merged | 1 |
| `jacoblehr/compare-findings-values` | `a486da1e8b64104a8b1e44efcfe13d1301d423f5` | [#6](https://github.com/jacoblehr/datamancer/pull/6) merged | 3 |
| `jacoblehr/datamancer` | `874998f714b2abfd1d0b387917a9b8cb649a058e` | [#34](https://github.com/jacoblehr/datamancer/pull/34) merged | 4 |
| `jacoblehr/datamancer-approved` | `81542ff6d462a5c25c753af7072cebb07717cf8e` | [#32](https://github.com/jacoblehr/datamancer/pull/32) merged | 1 |
| `jacoblehr/feat-datamancer-no-spend` | `d2a7729946ec6b8d36b6984d29950c1a3d15ef2f` | [#4](https://github.com/jacoblehr/datamancer/pull/4) merged | 28 |
| `jacoblehr/fix-compare-usability` | `566e78009593242e996006bc45c6103f7deade4b` | [#21](https://github.com/jacoblehr/datamancer/pull/21) merged | 9 |
| `jacoblehr/fix-datamancer-relative-data` | `635bd3bf8b3a8c06512566cf40eb6b218d674cb9` | [#7](https://github.com/jacoblehr/datamancer/pull/7) merged | 1 |
| `jacoblehr/implement-approved-changes-2` | `8b7beadd173d32c7e99a4c61c82a74eb6959951e` | [#36](https://github.com/jacoblehr/datamancer/pull/36) merged | 2 |
| `jacoblehr/implement-cli-changes` | `d50f4ab0707e066fde8364dadd93010ca06bcb49` | [#8](https://github.com/jacoblehr/datamancer/pull/8) merged | 37 |
| `jacoblehr/implement-owner-approved-da` | `d4821bfe387928817d59dcf0f3de2b9dfd9d71c7` | [#33](https://github.com/jacoblehr/datamancer/pull/33) merged | 6 |
| `jacoblehr/implement-six-approved-fixes` | `386658329302dd779b0c29853cf4293c68b9d7a1` | [#14](https://github.com/jacoblehr/datamancer/pull/14) merged | 11 |
| `jacoblehr/land-reviewed-work` | `deba6e20ddcffa142ac70ecaf3c8f3ac86fc8ccf` | [#3](https://github.com/jacoblehr/datamancer/pull/3) closed, not merged | 15 |
| `jacoblehr/moonfish` | `11b4810279eb45907a094c78c574859c9fbebfdb` | [#19](https://github.com/jacoblehr/datamancer/pull/19) merged | 9 |
| `jacoblehr/periwinkle` | `de17def0cc25bf1458d80167ce1265147a35f672` | [#10](https://github.com/jacoblehr/datamancer/pull/10) merged | 1 |
| `jacoblehr/raw-query-imported-datasets` | `e3bceabbef7c6e7168013f6dab77091cf5069138` | No PR; tip is an ancestor of `main` | 0 |
| `jacoblehr/rust-shell-checks-ci` | `2ff8b8acde76bc2412f76552159156c530097fbd` | [#2](https://github.com/jacoblehr/datamancer/pull/2) merged | 1 |
| `jacoblehr/sculpin` | `b9ba2deec3565295f038325c10e9720274aa2233` | [#9](https://github.com/jacoblehr/datamancer/pull/9) merged | 1 |
| `main` | `1dcd51d778cb728968e14f8737a895109d06a04b` | No head PR; keep the default branch | 0 |
| `simplify-surface` | `cc516bc8f5bc948fa14b4662fc763097ca79e5b7` | No PR; tip is an ancestor of `main` | 0 |

## Proposed commands for owner approval

Before running either deletion, recheck the exact tip SHAs, current default
branch, and open PRs (both heads and bases). Exclude any branch that moved,
is now the default, has an open PR, or is the base of an open PR; recheck that
the no-PR tips are still ancestors of `main`. Do not apply this snapshot blindly.

Delete the 15 merged-PR heads and two no-PR branches whose tips are in `main`:

```sh
git push --atomic --delete https://github.com/jacoblehr/datamancer.git \
  item-90-dataset-delete-guard \
  jacoblehr/compare-findings-values \
  jacoblehr/datamancer \
  jacoblehr/datamancer-approved \
  jacoblehr/feat-datamancer-no-spend \
  jacoblehr/fix-compare-usability \
  jacoblehr/fix-datamancer-relative-data \
  jacoblehr/implement-approved-changes-2 \
  jacoblehr/implement-cli-changes \
  jacoblehr/implement-owner-approved-da \
  jacoblehr/implement-six-approved-fixes \
  jacoblehr/moonfish \
  jacoblehr/periwinkle \
  jacoblehr/raw-query-imported-datasets \
  jacoblehr/rust-shell-checks-ci \
  jacoblehr/sculpin \
  simplify-surface
```

The two closed, unmerged PR heads need a separate decision: both have commits
not reachable from `main`. Keep them unless the owner confirms that the work
can be discarded or verifies it has been preserved elsewhere. Only then:

```sh
git push --atomic --delete https://github.com/jacoblehr/datamancer.git \
  copilot/analyze-test-coverage jacoblehr/land-reviewed-work
```

Enable automatic deletion for future merges (this does not clean up existing
branches):

```sh
gh repo edit jacoblehr/datamancer --delete-branch-on-merge
gh api --method GET repos/jacoblehr/datamancer --jq .delete_branch_on_merge
```

After approved deletions, verify remaining remote heads with
`git ls-remote --heads https://github.com/jacoblehr/datamancer.git`.
