# Development

Requirements: Go 1.27, Node 26 with pnpm 12, Docker.

```sh
./scripts/install-git-hooks.sh
```

The hook refuses a commit that contains a secret or a personal path. Write your own private words, one per line, in
`.private-words`: Git ignores this file and the hook checks them too.

## Run it locally

Start MongoDB once, as a replica set:

```sh
docker run --detach --name girdra-docs-dev-mongo --publish 127.0.0.1:27020:27017 mongo:9.0.9 --replSet rs0
docker exec girdra-docs-dev-mongo mongosh --quiet --eval 'rs.initiate({_id: "rs0", members: [{_id: 0, host: "127.0.0.1:27017"}]})'
```

If the second command cannot connect, wait a few seconds and repeat it. Later, `docker start girdra-docs-dev-mongo` is enough.

Start the API, from the root of the repository:

```sh
cp .env.example .env
go run ./cmd/api
```

Start the interface, in another terminal:

```sh
cd frontend
pnpm install
pnpm dev
```

Open <http://localhost:5173>. It passes `/api` to port 8080. **There is no sign-in and no setup**: with
`APP_ENV=development` and no saved settings, everybody is the owner. The instance starts empty.

The files and the settings key go to `data/`, which Git ignores. To start again from nothing, stop the API, run
`docker rm --force --volumes girdra-docs-dev-mongo` and delete `data/`.

To see the setup screen, the sign-in or the real web server, [install the images](#test-an-installation) instead.

## Tests

```sh
./scripts/quality.sh
```

This is the reference: run it before each push. It checks private references, then runs the Go lint and tests, the tests of the
web container, and the format, types, unit tests, build and end-to-end tests of the interface. Docker must run.
`SKIP_MONGO=1`, `SKIP_NGINX=1` and `SKIP_E2E=1` leave a part out while you work.

To run less:

| Command | Runs |
| --- | --- |
| `go test ./internal/recurrence/` | One package, without MongoDB. |
| `./scripts/test-mongo.sh -run TestMongoOldSchema ./internal/platform/mongo` | Some tests, on a disposable MongoDB. |
| `pnpm test:ci src/lib/dates.test.ts` | One unit test of the interface. |
| `E2E_MOCK_API=1 pnpm test:e2e e2e/smoke.spec.ts --project=desktop` | One browser test. Run `pnpm exec playwright install chromium` once before. |
| `pnpm typecheck` | Types and interface texts. |

Run the `pnpm` commands in `frontend`. Tests that need MongoDB are skipped without `test-mongo.sh`. The browser tests replace
the API with fixed answers: they do not check the real one.

`./scripts/format.sh` formats the code. It needs `golangci-lint` in your `PATH`.

## Add a migration

Write one when a change makes the stored data incompatible. A new optional field needs none.

1. Write the function in `internal/platform/mongo`. It must give the same result when it runs twice: a failed attempt
   runs again at the next start.
2. Add it at the end of `schemaMigrations`, in `migrations.go`, with the next version number. Never change or remove an
   entry that was released.
3. Test it on data of the previous version. `list_defaults_integration_test.go` has examples.

A new database starts directly at the last version and runs no migration. So a new index goes to `ensureIndexes`, and a new
default value to the normal code.

Migrations only go forward. An older version of Girdra refuses the migrated database.

## Test an installation

```sh
node scripts/test-install.mjs
```

It builds the images and tests `compose.yaml` on temporary instances: setup, restart, backup, restoration, HTTPS. Run it when
you change `compose.yaml`, a Dockerfile, `backup.sh` or `restore.sh`. `quality.sh` does not run it, because it takes a few
minutes.

To use your own images, build them and name them in a `.env` file:

```sh
docker build --tag girdra-api:dev .
docker build --tag girdra-web:dev frontend
```

```sh
GIRDRA_API_IMAGE=girdra-api
GIRDRA_WEB_IMAGE=girdra-web
GIRDRA_VERSION=dev
```

Then follow the [installation guide](install.md#install).
