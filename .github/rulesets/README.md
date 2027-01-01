# Repository rules

Two rulesets for GitHub, ready to import once the repository is public: rulesets and environment reviewers need a public
repository, or a paid plan for a private one.

| File | What it does |
| --- | --- |
| `main-branch.json` | On the default branch: changes go through a pull request, squash only, with linear history. The check named `quality` must pass on an up-to-date branch, and conversations must be resolved. Nobody can delete the branch or force-push. Repository admins can merge their own pull request with the *bypass* option. |
| `release-tags.json` | Only repository admins can create, move or delete a `v*` tag. Every release starts from such a tag. |

`required_approving_review_count` is `0` because a single maintainer cannot approve their own pull request. Raise it to
`1` when there is a second maintainer.

## Import

**Settings → Rules → Rulesets → New ruleset → Import a ruleset**, once for each file. Check the result, then keep the
enforcement on *Active*.

With the GitHub CLI:

```sh
for file in .github/rulesets/*.json; do
  gh api --method POST "repos/{owner}/{repo}/rulesets" --input "$file"
done
```

The required check is the **job** `quality` of the CI workflow. If the workflow names it differently, change `context`
in `main-branch.json` before you import it, otherwise no pull request can merge.

## Also set once, in the same session

- **Settings → Code security:** turn on secret scanning, push protection, private vulnerability reporting (the
  [security policy](../../SECURITY.md) sends reporters there) and Dependabot alerts.
- **Settings → Actions → General:** *Require approval for all outside collaborators*, and set the default workflow
  permissions of `GITHUB_TOKEN` to read-only.
- **Settings → Environments → New environment `release`:** add yourself as a required reviewer, and restrict it to
  `v*` tags. The release workflow waits there for a maintainer's approval before it publishes the images.
- **Settings → General → Pull Requests:** allow squash merging only, and use the pull request title as the commit
  message.
