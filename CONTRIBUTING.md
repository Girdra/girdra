# Contributing to Girdra

Thank you for helping. Small fixes can go straight to a pull request. For a new feature or a large change, open an
issue first so that we can agree on the direction before you write code.

Read [the architecture](docs/architecture.md) and [the development guide](docs/development.md): they explain how to run
Girdra locally and how the code is organized. The design rules are short: one hierarchy of spaces, folders, lists and
items, and every write goes through a domain service shared by the interface, the API, MCP and workflows.

## Before you open a pull request

1. Install the hooks once: `./scripts/install-git-hooks.sh`. They refuse secrets and personal paths.
2. Run `./scripts/quality.sh`. It runs the same checks as the CI: lint, Go and interface tests, end-to-end tests and the
   documentation links. `SKIP_E2E=1` and `SKIP_MONGO=1` skip the slowest parts while you work, but run the whole script
   once before you push.
3. Add or update tests with the change, and the documentation when behaviour changes.

## Conventions

- Everything is in English: code, comments, logs, API, interface source texts and documentation. Other languages of the
  interface live in [the translation files](docs/translations.md).
- Keep a pull request to one subject. Write the title as what the change does, in the imperative: *Keep the standard
  fields of an imported list*.
- Nothing personal or tied to one installation: no private domain, name, e-mail, host path or secret.
- The licence is AGPL-3.0. A new dependency must have a compatible licence.
- Commits that change the database schema need a versioned migration, see [the development guide](docs/development.md).

## Review and release

A maintainer reviews every pull request. The checks of the CI must pass, and for a first contribution a maintainer starts
them. Only maintainers publish a release: a tag triggers a build that waits for a maintainer's approval before it
publishes the images.

## Security and conduct

Report a vulnerability privately, as described in [SECURITY.md](SECURITY.md). Everyone taking part follows the
[code of conduct](CODE_OF_CONDUCT.md).
