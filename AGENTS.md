# Working on Girdra

Girdra is a self-hosted app for tasks and lists: a Go API, a Vue interface and an MCP server over MongoDB.
Read [the architecture](docs/architecture.md) and [the development guide](docs/development.md) first.

> **The repository is private for now.** It becomes public once it is secured and the owner agrees
> explicitly. Write every commit as if it were already public.

## Repository

- `girdra.com` is the product site. `girdra.dev` hosts the open source project management and the
  technical side. `go.girdra.dev` serves the Go import paths (the Go module path is `go.girdra.dev/girdra`; the service lives in the private `go-module` repository), npm packages (if any) use the `@girdra` scope.
- The CI (`.github/workflows/ci.yml`) runs the checks of `./scripts/quality.sh` as parallel jobs, and the job `quality` waits for all of them: run the script yourself before every push. A
  release is a `v*` tag; its workflow waits for a maintainer's approval before it publishes the images, see
  [the release guide](docs/release.md). Never create or move a tag without an explicit request from the owner.
- Everything is written in English: code, comments, logs, API, interface source texts, documentation.
- Nothing personal or tied to one installation: no private domain, name, e-mail, host path or secret.
  `scripts/check-private-references.sh` runs before each commit.
- The licence is AGPL-3.0. Check the licence of every new dependency.

## Commits and pull requests

Work is followed on cards, in a private tracker. A card has a number, such as `GIR-123`.

- One card per commit. Name the card in the **description** of the commit, as a last line `Refs GIR-123`.
  The same holds for the squash commit of a pull request.
- Always name the card in the body of a pull request, as a last line `Refs GIR-123`: the rules of the GitHub
  connector read it to move the card when the pull request is merged.
- Never name a card in the commit title, the code or the documentation: it means nothing to outside readers.
- Never merge or make the repository public without an explicit request from the owner.

## Architecture

- Every item lives in one hierarchy: Space → Folder → List → item → sub-item. A feature is a
  configuration of that hierarchy or a link between items, never a parallel model.
- A setting is declared at one level and inherited downwards; the most precise level wins.
- Views, dashboards, inbox, search and MCP read the canonical source without copying it.
- Every write goes through a domain service shared by the interface, the API, MCP and workflows, with
  authorization, optimistic version and logical archiving.
- Go API with Gin, Huma and Fx. Only `internal/platform/mongo` imports the MongoDB driver.
- Dates are UTC. Business rules rely on stable identifiers, never on a displayed label.
- Frontend: Vue, strict TypeScript, shadcn-vue components committed in the repository.
- Interface texts live in `frontend/src/locales`, never in the code. Words and rules: [`docs/translations.md`](docs/translations.md).
- Web addresses are in English and do not depend on the language. An address that changes keeps a redirect.

## Data migrations

- An incompatible change of stored data needs a new entry in `schemaMigrations`
  (`internal/platform/mongo/migrations.go`). It must be idempotent: a failed attempt runs again at the next start.
  See [how to add one](docs/development.md#add-a-migration).
- A new database starts directly at the latest version, so every index and default belongs to the normal
  start-up, not to a migration.
- `house…` strings kept in the code are identifiers already stored in databases or bound to encrypted
  values. Do not rename them without a migration.

## Documentation

- Short, plain English. Say what is true today, not what is planned. Run every command you write.
- Point to the generated API document and to the code instead of copying lists.

## Validation

- `./scripts/quality.sh` is the reference: private references, links of the documentation, lint, Go tests on a disposable
  MongoDB, web container and reverse proxy tests, frontend format, types, unit tests, build and end-to-end tests. Run it
  before each push.
- `./scripts/test-mongo.sh -run TestName ./internal/...` runs a subset against a disposable MongoDB.
- Business rules have unit tests; endpoints have HTTP tests.
