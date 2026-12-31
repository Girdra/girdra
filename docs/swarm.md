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
- Images from a private registry need `docker login` on the manager, and `--with-registry-auth` below.

## Install

Copy the `swarm` directory to the manager, then in it:

```sh
cp .env.example .env
$EDITOR .env
```

Set `GIRDRA_VERSION`, `GIRDRA_DOMAIN` and `GIRDRA_TRUSTED_PROXIES` (see [below](#trusted-proxies)), then:

```sh
set -a; . ./.env; set +a
docker stack deploy --with-registry-auth --detach=false -c stack.yaml girdra
docker service logs girdra_api 2>&1 | grep 'setup code'
```

Keep `girdra` as the name of the stack: the web service reaches the API as `girdra_api`, the full name that cannot
resolve to the `api` of another stack on the shared network.

The code appears a few seconds after the start: repeat the second command if it shows nothing. Open
`https://` and your domain, then follow [the first start](install.md#first-start). Give the same address as public address.
The certificate is requested at the first visit and can take a minute.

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

## Update

1. Run `swarm/backup.sh`.
2. Change `GIRDRA_VERSION` in `.env`, and replace `stack.yaml` and the two scripts of MongoDB with those of the new version.
3. Run the two `docker stack deploy` commands again. Follow the API with `docker service logs --follow girdra_api`.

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
| `GIRDRA_VERSION` | none | Version of the `api` and `web` images. |
| `GIRDRA_DOMAIN` | none | Domain name of the routers. |
| `GIRDRA_TRUSTED_PROXIES` | none | [Addresses of Traefik](#trusted-proxies). |
| `GIRDRA_TRAEFIK_NETWORK` | `edge` | Overlay network shared with Traefik. |
| `GIRDRA_TRAEFIK_CERT_RESOLVER` | `acme` | Certificate resolver of Traefik. |
| `GIRDRA_PAGE_MIDDLEWARES` | empty | Middlewares of the pages, such as a maintenance page. |
| `GIRDRA_API_MIDDLEWARES` | empty | Middlewares of `/api/`, `/mcp`, `/oauth/` and `/.well-known/`. |
| `GIRDRA_API_IMAGE`, `GIRDRA_WEB_IMAGE` | `ghcr.io/nyeko-itl/girdra-api`, `…/girdra-web` | Image names without a version. |

The pages and the routes of the API have two routers on the same service. A middleware that replaces a `502` to `504`
answer with a page suits the pages, not the API: its clients expect the JSON error.

## Test

`scripts/check-swarm.sh` renders the stack with `docker stack config` and checks that the two MongoDB scripts match the ones
in `compose.yaml`. `scripts/quality.sh` runs it. It does not start a Swarm: try a new version on a test stack first.
