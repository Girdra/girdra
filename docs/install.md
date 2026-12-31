# Install, update and back up with Docker Compose

`compose.yaml` runs the three services of Girdra: `web`, `api` and `mongo`. Only `web` is published, on the loopback
interface by default. On Docker Swarm behind Traefik, follow [swarm.md](swarm.md) instead: it covers the stack file and what differs.

## Requirements

- Docker Engine 25 or later, with Docker Compose 2.24 or later, on Linux 5.6 or later or Docker Desktop.
- A 64-bit processor that MongoDB supports: x86-64 with AVX, or ARMv8.2-A. A Raspberry Pi 5 works, a Raspberry Pi 4
  does not.

## Install

Copy `compose.yaml`, `scripts/backup.sh` and `scripts/restore.sh` with the same layout, or clone the repository. Then,
in the directory of `compose.yaml`:

```sh
docker compose up -d
docker compose logs api | grep 'setup code'
```

The code appears a few seconds after the start: repeat the second command if it shows nothing. Open
<http://localhost:8080> and enter the setup code.

There is no password to choose for MongoDB: the first start generates random ones, different for each installation, in
the `mongo-secrets` volume. MongoDB has no published port and its network has no route to the outside.

`docker compose down` keeps the data. **`docker compose down --volumes` deletes everything**, the settings key included.

## First start

An empty instance opens a setup screen. It asks for:

- the **setup code**, written in the log of the API container. It proves that you control the server, works once, and
  changes each time the API starts;
- the e-mail address and password of the owner;
- the **public address** people use to open Girdra, such as `https://girdra.example.com`. Sign-in only works at this
  address. Plain HTTP needs [`ALLOW_INSECURE_HTTP`](reverse-proxy.md#plain-http-on-a-local-network), except on
  `localhost`. A command [corrects it](#correct-the-public-address) later.

The owner starts with a space and a list in English, ready to rename. Example items are optional, and the settings page
removes them.

The session secret is generated. An OIDC provider, S3, SMTP, GitHub, MCP and push notifications are optional: turn them
on later in the [settings page](configuration.md#settings-page). The setup closes for good once the owner exists. Run one
API container until then: each one has its own code.

## Settings

Nothing is required. To change a value, write it in a file named `.env` next to `compose.yaml`, then run
`docker compose up -d` again.

| Variable | Default | Effect |
| --- | --- | --- |
| `GIRDRA_VERSION` | version of this `compose.yaml` | Version of the `api` and `web` images. |
| `GIRDRA_API_IMAGE`, `GIRDRA_WEB_IMAGE` | `ghcr.io/nyeko-itl/girdra-api`, `…/girdra-web` | Image names without a version, for a mirror or your own build. |
| `GIRDRA_LISTEN` | `127.0.0.1:8080` | Address and port of Girdra on the host. |
| `GIRDRA_DOMAIN` | empty | Domain name of the [Caddy profile](#https-with-caddy). |
| `GIRDRA_PROXY_NETWORK` | `172.30.80` | First three numbers of the network of Caddy. Change it when Docker reports an overlap. |
| `COMPOSE_PROFILES` | empty | `caddy` starts the Caddy profile. |
| `TRUSTED_PROXIES`, `ALLOW_INSECURE_HTTP` | empty, `false` | See [reverse-proxy.md](reverse-proxy.md). |

[configuration.md](configuration.md) describes the settings page and the variables of the containers.

To open Girdra from other machines without HTTPS, on a network you trust only, set `GIRDRA_LISTEN=0.0.0.0:8080` and
`ALLOW_INSECURE_HTTP=true`. Read [the limits](reverse-proxy.md#plain-http-on-a-local-network) first.

## HTTPS with Caddy

Point the domain name to the server and open ports 80 and 443. Then write in `.env`:

```sh
COMPOSE_PROFILES=caddy
GIRDRA_DOMAIN=girdra.example.com
```

Run `docker compose up -d`. Caddy obtains and renews the certificate, and Girdra trusts the address of this Caddy only.
Do it before the first setup: the setup asks for the public address, here `https://girdra.example.com`.

For names that are not public, such as `girdra.internal`, Caddy signs the certificate with its own authority, which your
devices must trust. To use another proxy, see [reverse-proxy.md](reverse-proxy.md).

## Correct the public address

Sign-in only works at the public address given at the first setup. If it is wrong or changes, show it, then correct it
on the server:

```sh
docker compose exec api /app/girdra-api public-address
docker compose exec api /app/girdra-api public-address https://girdra.example.com
```

The rules are those of the setup screen: a refused address changes nothing, and the command says why. The running API
applies the new address within a few seconds, without a restart.

The command also lists what you have to do for the features that this instance uses:

- passkeys belong to one host name: sign in with a password, then add new ones;
- the redirect address of the OIDC provider follows the public address: declare it at the provider;
- MCP assistants, applications that sign in with Girdra, GitHub connectors, calendar subscriptions, push notifications
  and links already sent still use the former address.

Without a password, the owner gets one with [`recovery-link`](accounts.md#lost-password), once the address is
right. The MCP server needs HTTPS: turn it off in the settings before you move to an `http://` address.

The command does not configure your proxy. With the Caddy profile, also change `GIRDRA_DOMAIN` in `.env` and run
`docker compose up -d`.

## Back up

```sh
./scripts/backup.sh
```

The archive goes to `backups/`, or to the directory given as argument. It holds the MongoDB database, the attachments
stored on disk and the settings key. It does not hold `.env`, files stored on S3, or the certificates of Caddy.

- **The archive contains the settings key.** Whoever reads it gets all the data and every stored password and token. The
  file is readable by its owner only: keep it that way, and encrypt it before you copy it elsewhere.
- **The API stops during the copy**, so that the database and the files match. Nobody can read or write meanwhile: the
  interface shows errors and a change sent at that moment is refused, not queued. The API starts again at the end, also
  when the backup fails. Choose a quiet hour for large instances.
- Keep a copy on another machine, and try a restoration from time to time. The script deletes no old archive.

## Restore

On a blank installation, before any `docker compose up`:

```sh
./scripts/restore.sh backups/girdra-20270101T030000Z.tar.gz
```

The script reads the whole archive first, restores it and starts Girdra. Accounts, passwords and the public address are
those of the backup: [correct the address](#correct-the-public-address) if it differs. When the installation already
holds data, the script refuses to run. `--replace`, before the name of the archive, **deletes this data** and restores
the archive.

Use the version of Girdra that made the backup, or a later one.

## Update

1. Read the release notes and run `./scripts/backup.sh`.
2. Replace `compose.yaml` and the two scripts with those of the new version. It also updates MongoDB and Caddy, which are
   pinned in the file. If `GIRDRA_VERSION` is in your `.env`, change it too.
3. Run `docker compose pull`, then `docker compose up -d`.

The API migrates the database when it starts, and Girdra answers once this is done. Follow it with
`docker compose logs --follow api`.

## Go back to the previous version

Migrations only go forward. An older version refuses to start on a database that a newer one migrated, with
`unsupported schema version` in its log. Going back therefore means restoring the backup made before the update.
**Everything written since that backup is lost**: make another backup first if you want to keep a trace of it.

1. Put back the previous `compose.yaml` and scripts, and the previous `GIRDRA_VERSION` if your `.env` has one.
2. Run `./scripts/restore.sh --replace backups/<backup made before the update>`.

When the release notes say that the new version has no migration, step 1 and `docker compose up -d` are enough.
