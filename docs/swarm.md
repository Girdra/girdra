# Install on Docker Swarm behind Traefik

`swarm/stack.yaml` runs the same three services as `compose.yaml`: `web`, `api` and `mongo`. It targets a Swarm where a
Traefik, deployed apart, reads the Swarm labels of the services and reaches them through a shared overlay network. Nothing
is published on a host port: only Traefik receives traffic.

[install.md](install.md) stays the reference for the first start, the public address and what a backup holds. This page
covers what differs.

## Requirements

- Docker Engine 25 or later, in Swarm mode, and the commands run on a manager.
- A Traefik v3 with the Swarm provider (`--providers.swarm`, `exposedbydefault=false`), an entry point named `websecure`
  and a certificate resolver. The defaults of the stack are the network `edge` and the resolver `acme`: change them in
  `.env` for yours.
- The overlay network of Traefik exists, as an external network.
- The DNS record of the domain name points to the server. With a CDN, keep it in DNS-only mode unless you have read
  [reverse-proxy.md](reverse-proxy.md#trusted_proxies).
- A manager that holds the volumes. MongoDB and the API stay on it (`node.role == manager`): with several nodes, make
  sure it is always the same one.
- If you use private images, such as a mirror, the manager must be signed in to the registry with an account that can
  read the packages (for GitHub, a token with `read:packages`): `docker login ghcr.io`. Check with
  `docker pull <image>:<version>` before you start. The images of the project are public.

## Install

Copy the `swarm` directory to the manager, then in it:

```sh
cp .env.example .env
$EDITOR .env
```

Set `GIRDRA_VERSION`, `GIRDRA_DOMAIN` and `GIRDRA_TRUSTED_PROXIES` (see [below](#trusted-proxies)), then:

```sh
set -a; . ./.env; set +a
docker stack deploy --with-registry-auth --detach=false -c stack.yaml "$GIRDRA_STACK"
docker service logs "${GIRDRA_STACK}_api" 2>&1 | grep 'setup code'
```

`GIRDRA_STACK` (`girdra` by default) must be the name given to `docker stack deploy`: the web service reaches the API as
`<stack>_api`, the full name that cannot resolve to the `api` of another stack on the shared network, and the Traefik
routers carry the name too. The commands below write `girdra`: replace it with your stack name.

### Several installations on one Swarm

Give each installation its own directory, its own `.env` and its own `GIRDRA_STACK`, such as `girdra-preprod` and
`girdra-prod`, with a different `GIRDRA_DOMAIN`. The volumes are named after the stack, so they stay apart, and so do the
Traefik routers. Only one installation should use the name `girdra` without `GIRDRA_STACK`. Run `swarm/backup.sh` with the
same `GIRDRA_STACK`.

The first start takes up to a minute while MongoDB prepares its replica set: `docker service ls` then shows `1/1` for
the three services. The code appears a few seconds later: repeat the second command if it shows nothing.

Open `https://` and your domain, then follow [the first start](install.md#first-start). Give the same address as public
address. The certificate is requested at the first visit and can take a minute. To check from the server, once the
certificate is issued:

```sh
curl -fsS https://girdra.example.com/api/health
```

`docker stack rm girdra` stops the services and keeps the volumes. **`docker volume rm` of `girdra_keys` or
`girdra_mongo-secrets` loses the data for good.**

## Trusted proxies

Girdra reads the client address and the scheme from the headers of Traefik, only when the connection comes from a
trusted address. `GIRDRA_TRUSTED_PROXIES` gives these addresses. The network of Traefik is shared with other stacks, so
trust the address of the Traefik task alone, not the network:

```sh
docker service ps <traefik service> --filter desired-state=running --quiet --no-trunc |
  while read -r task; do
    docker inspect --type task "$task" --format \
      '{{range .NetworksAttachments}}{{if eq .Network.Spec.Name "edge"}}{{range .Addresses}}{{println .}}{{end}}{{end}}{{end}}'
  done
```

The result is like `10.0.7.5/24`: write `10.0.7.5/32`. Several Traefik tasks give several comma-separated values.

When Traefik is recreated, its address can change. The symptom is the page "Girdra refuses plain HTTP" on an `https://`
address: update the value, run `docker stack deploy` again, and the web service restarts alone.

## When it does not start

- **`docker stack deploy` is refused with `denied` or `no such image`**: the registry sign-in is missing or cannot read
  the packages. See the requirements.
- **A service stays at `0/1`**: read why with `docker service ps --no-trunc girdra_<name>` and `docker service logs girdra_<name>`.
  The API restarts on its own until MongoDB is ready.
- **The page "Girdra refuses plain HTTP" on an `https://` address**: the address in `GIRDRA_TRUSTED_PROXIES` is not the one of
  Traefik, see [above](#trusted-proxies).
- **No certificate**: Traefik issues it at the first visit, so check its log, the DNS record and that the port of the
  challenge reaches Traefik. Girdra plays no part in it.
- **404 from Traefik**: the domain in `GIRDRA_DOMAIN` differs from the one you open, or the network in
  `GIRDRA_TRAEFIK_NETWORK` is not the one Traefik reads.

## Update

`scripts/update.sh --swarm` does the steps below and checks the result; see [install.md](install.md#update). If you cloned
the repository, run `git pull` first: a new version can change `stack.yaml`, and the deploy reads the file of your
copy.

1. Run `swarm/backup.sh`.
2. Change `GIRDRA_VERSION` in `.env` if it is an exact version (with `latest`, the deploy pulls the new images), and replace `stack.yaml` and the two scripts of MongoDB with those of the new version.
3. Run the `docker stack deploy` command again. Follow the API with `docker service logs --follow girdra_api`.

The web service starts its new task before it stops the old one. The API stops first, as it migrates the database. When
an update fails, Swarm pauses it instead of going back: an older version refuses a migrated database. Read
[go back to the previous version](install.md#go-back-to-the-previous-version).

## Back up

```sh
swarm/backup.sh
```

The archive is the one of [install.md](install.md#back-up), with the same warnings: it holds the settings key. The API
stops during the copy and starts again at the end. `scripts/restore.sh` works with Compose only: it does not restore a
Swarm installation.

## Settings

| Variable | Default | Effect |
| --- | --- | --- |
| `GIRDRA_STACK` | `girdra` | Name of the stack, as given to `docker stack deploy`. |
| `GIRDRA_VERSION` | none | Tag of the `api` and `web` images: `latest`, a line such as `0.5`, or an exact version. `swarm/.env.example` uses `latest`. |
| `GIRDRA_DOMAIN` | none | Domain name of the routers. |
| `GIRDRA_PORTAL_DOMAIN` | none | Domain of the [public portal](portal.md#use-your-own-domain), with its own router and certificate. Deploy the stack with `-c stack.yaml -c portal.yaml` when it is set; `scripts/update.sh` does it. |
| `GIRDRA_TRUSTED_PROXIES` | none | [Addresses of Traefik](#trusted-proxies). |
| `GIRDRA_TRAEFIK_NETWORK` | `edge` | Overlay network shared with Traefik. |
| `GIRDRA_TRAEFIK_CERT_RESOLVER` | `acme` | Certificate resolver of Traefik. |
| `GIRDRA_PAGE_MIDDLEWARES` | empty | Middlewares of the pages, such as a maintenance page. |
| `GIRDRA_API_MIDDLEWARES` | empty | Middlewares of `/api/`, `/mcp`, `/oauth/` and `/.well-known/`. |
| `GIRDRA_IMPORT_URL_HOSTS` | empty | Hosts that the [list import](install.md#import-lists-from-house) may download from. |
| `GIRDRA_UPDATES_ENABLED` | `false` | `true` shows new releases in the settings and lets the owner request a deployment. See [Update from the app](updates.md). |
| `GIRDRA_UPDATES_AGENT_TOKEN` | empty | Secret of the host agent that carries the deployment out. |
| `GIRDRA_API_IMAGE`, `GIRDRA_WEB_IMAGE` | `ghcr.io/girdra/girdra-api`, `…/girdra-web` | Image names without a version. |

The pages and the routes of the API have two routers on the same service. A middleware that replaces a `502` to `504`
answer with a page suits the pages, not the API: its clients expect the JSON error.

## Test

`scripts/check-swarm.sh` renders the stack with `docker stack config` and checks that the two MongoDB scripts match the ones
in `compose.yaml`. `scripts/quality.sh` runs it. It does not start a Swarm: try a new version on a test stack first.
To try the stack without touching a real Swarm, run it in a throwaway `docker:dind` container with `docker swarm init`.

## Open the database with Compass

MongoDB publishes no port. `just connect-db` opens a temporary SSH tunnel to it. Copy `.connect-db.env.example` to
`.connect-db.env`, which Git ignores, and fill in the SSH host and the stack. The recipe stops when the file is missing.
It needs `socat` on your machine: the MongoDB task sits on an overlay network that the SSH host cannot route to, so each
connection goes through `docker exec` in the task. The recipe prints the connection string without the password, and
the command that reads the password from the `mongo` service. Keep `directConnection=true`: the replica set announces itself as `mongo`, which your machine does not know.
