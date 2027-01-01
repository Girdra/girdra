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
| `GIRDRA_VERSION` | `latest` | Tag of the `api` and `web` images: `latest`, a line such as `0.5`, or an exact version such as `0.5.0`. |
| `GIRDRA_API_IMAGE`, `GIRDRA_WEB_IMAGE` | `ghcr.io/girdra/girdra-api`, `…/girdra-web` | Image names without a version, for a mirror or your own build. |
| `GIRDRA_LISTEN` | `127.0.0.1:8080` | Address and port of Girdra on the host. |
| `GIRDRA_DOMAIN` | empty | Domain name of the [Traefik profile](#https-with-traefik). |
| `GIRDRA_PROXY_NETWORK` | `172.30.80` | First three numbers of the network of Traefik. Change it when Docker reports an overlap. |
| `COMPOSE_PROFILES` | empty | `traefik` starts the Traefik profile. |
| `TRUSTED_PROXIES`, `ALLOW_INSECURE_HTTP` | empty, `false` | See [reverse-proxy.md](reverse-proxy.md). |

[configuration.md](configuration.md) describes the settings page and the variables of the containers.

To open Girdra from other machines without HTTPS, on a network you trust only, set `GIRDRA_LISTEN=0.0.0.0:8080` and
`ALLOW_INSECURE_HTTP=true`. Read [the limits](reverse-proxy.md#plain-http-on-a-local-network) first.

## HTTPS with Traefik

Point the domain name to the server and open ports 80 and 443. Then write in `.env`:

```sh
COMPOSE_PROFILES=traefik
GIRDRA_DOMAIN=girdra.example.com
```

Run `docker compose up -d`. Traefik obtains and renews the certificate (Let's Encrypt, HTTP challenge), and Girdra
trusts the address of this Traefik only. Do it before the first setup: the setup asks for the public address, here
`https://girdra.example.com`.

A name that is not public, such as `girdra.internal`, gets the self-signed certificate of Traefik, which your devices
must be told to trust. To use another proxy, see [reverse-proxy.md](reverse-proxy.md).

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

The command does not configure your proxy. With the Traefik profile, also change `GIRDRA_DOMAIN` in `.env` and run
`docker compose up -d`.

## A public portal on its own domain

The [public portal](portal.md) can be served on a domain of its own, including one outside the domain of your instance:
create a `CNAME` record to your instance, register the name in the settings, and let Traefik obtain its certificate. The steps are in [Use your own domain](portal.md#use-your-own-domain).

## Back up

```sh
./scripts/backup.sh
```

The archive goes to `backups/`, or to the directory given as argument. It holds the MongoDB database, the attachments
stored on disk and the settings key. It does not hold `.env`, files stored on S3, or the certificates of Traefik.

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

## Import lists from House

Girdra can take over lists from a House installation, with their statuses, fields, item types, descriptions, checklists,
the parent and child links and the **public numbers** of the items. The transfer goes through MCP only: connect an
assistant to both servers (see [mcp.md](mcp.md)), with the `girdra.write` scope on Girdra, then ask it to export each
list with `house_export_list` and to import it with `girdra_import_list`. One list at a time, smallest first.

- **Large lists.** A list of several hundred kilobytes cannot go through the assistant. Ask for the export by link
  (`delivery: link` on `house_export_list`): House gives a path that works once for ten minutes, with its SHA-256. Pass the
  full address and the hash to `girdra_import_list` as `url` and `sha256`. Girdra downloads it itself, if the host is
  listed in `IMPORT_URL_HOSTS` (`GIRDRA_IMPORT_URL_HOSTS` on Swarm). Without that variable, only the `bundle` form works.
  A large import can outlast the timeout of your assistant: the server keeps going, so check the list before you retry.
- **Not carried over.** The answer of the import lists warnings: comments, attachments, links between items, recurrences,
  automations, assignees, members and access, settings and connectors, saved views and item templates. Set them up again.
- **Public numbers are kept and reserved.** An import stops before it writes when a number already exists, and an
  archived item keeps its number. After a failure, the error names the list it created: archive it, fix the cause and
  import again. If items were already written, their numbers stay taken: delete that data, or import into a fresh
  instance.
- **Creating an item afterwards** takes the next number of its prefix. A prefix shared with the earlier installation
  continues from its highest number, so the first new item of an imported list may be far above the last imported one.
- **Statuses.** An item whose status is an identifier instead of a name is refused, and the import reports the item.

## Update

The quick way is the script, which backs up first, downloads the files of the release, pulls the images and waits for
the API to be healthy. Run it in the directory of `compose.yaml`:

```sh
scripts/update.sh --check   # tells whether a newer stable release exists (exit 10 when it does)
scripts/update.sh           # asks, then updates
scripts/update.sh --yes     # without the question: for cron or a systemd timer
```

It installs the latest stable release of the same major version. A new major version, or a chosen one, needs
`--to VERSION` after you read the release notes. `compose.yaml` of the previous version stays as `compose.yaml.previous`.
On Swarm, add `--swarm` and run it in the directory of `stack.yaml`. Nothing needs a CI: the script only reads the public
files of the release. The images are [signed](release.md#verify-an-image).

By hand:

1. Read the release notes and run `./scripts/backup.sh`.
2. Replace `compose.yaml` and the two scripts with those of the new version. It also updates MongoDB and Traefik, which are
   pinned in the file. If `GIRDRA_VERSION` in your `.env` is an exact version, change it too.
3. Run `docker compose pull`, then `docker compose up -d`.

The API migrates the database when it starts, and Girdra answers once this is done. Follow it with
`docker compose logs --follow api`.

**Which version you follow.** `compose.yaml` starts `latest`, the last stable release: each `docker compose pull` brings
the new one, without reading its notes, and the API migrates the database when it starts. To decide yourself, set
`GIRDRA_VERSION` in `.env` to an exact version (`0.5.0`), or to a line (`0.5`) that only receives fixes. Either way,
prefer a scheduled `scripts/update.sh --check`, which tells you when a release exists and updates after a backup. See
[the tags](release.md#tags-of-the-images).

**From the app.** The owner can also be told of a new release in the settings and deploy it with a button, through a small agent on
the host: see [Update from the app](updates.md).

## Go back to the previous version

Migrations only go forward. An older version refuses to start on a database that a newer one migrated, with
`unsupported schema version` in its log. Going back therefore means restoring the backup made before the update.
**Everything written since that backup is lost**: make another backup first if you want to keep a trace of it.

1. Put back the previous `compose.yaml` and scripts, and the previous `GIRDRA_VERSION` if your `.env` has one.
2. Run `./scripts/restore.sh --replace backups/<backup made before the update>`.

When the release notes say that the new version has no migration, step 1 and `docker compose up -d` are enough.
