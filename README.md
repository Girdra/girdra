# Girdra

Self-hosted tasks, lists and workspaces, with an API and an MCP server for your AI assistants.

Girdra is being prepared for its first public release: its images are not published yet.

## Installation

With `compose.yaml` and Docker:

```sh
docker compose up -d
```

Then open <http://localhost:8080>. [docs/install.md](docs/install.md) covers the settings, HTTPS, updates, backups and
restoration.

## First start

An empty instance opens a setup screen. It asks for:

- the **setup code**, written in the log of the API container: `docker compose logs api | grep 'setup code'`. It proves
  that you control the server, works once, and changes each time the API starts;
- the e-mail address and password of the owner;
- the **public address** people use to open Girdra, such as `https://girdra.example.com`. Sign-in only works at this
  address. Plain HTTP needs [`ALLOW_INSECURE_HTTP`](docs/reverse-proxy.md#plain-http-on-a-local-network), except on
  `localhost`. A command [corrects it](docs/install.md#correct-the-public-address) later.

The owner starts with a space and a list in English, ready to rename. Example items are optional, and the settings page
removes them.

The session secret is generated. An OIDC provider, S3, SMTP, GitHub, MCP and push notifications are optional: turn them
on later in the settings. The setup closes for good once the owner exists. Run one API container until then: each one
has its own code.

## Settings key: back it up

Girdra encrypts the secrets it stores in MongoDB with a key kept outside MongoDB, in `/data/keys/settings.key`. The API
creates it at the first start, readable by its user only. `compose.yaml` keeps it in the `keys` volume, separate from
MongoDB. `GIRDRA_SETTINGS_KEY_FILE` changes the location.

**Back it up.** `./scripts/backup.sh` saves it with the database and the files, so
[protect the archive](docs/install.md#back-up). To save the key alone:

```sh
docker compose cp api:/data/keys/settings.key girdra-settings.key
```

Without the key, the stored secrets are lost: session secret, OIDC and SMTP passwords, connector tokens. When the
database holds secrets and the key is missing, the API refuses to start instead of creating another one. Put your copy
back in the volume, owned by user 65532 with mode `0600`, then start it again.

## Item numbers

Each item has a number, such as `TASK-12`, and a stable address: `https://<your domain>/items/TASK-12`. The prefix is
chosen per list. Instances created before `TASK` became the default keep `HS`, and `/hs/…` addresses still work.

## Attachments

Attachments are stored on disk by default, in `/data/files` inside the container: the `files` volume of
`compose.yaml`. Back it up together with MongoDB. The container runs as user
65532: a host directory mounted there must be writable by that user. `GIRDRA_FILES_DIR` changes the directory.

Any S3-compatible object storage can be used instead, from the settings page. The choice applies to new files
only: each file stays readable where it was stored, as long as the volume and the S3 settings are kept.

HTTPS, proxies and local network access: [docs/reverse-proxy.md](docs/reverse-proxy.md).

## Accounts and sign-in

One person owns an instance: the owner's e-mail address is in the settings. The owner invites the other members. Nobody
else can open an account.

| Method | Setup |
| --- | --- |
| E-mail and password | Always available. Passwords have at least 12 characters and are stored as argon2id hashes. |
| Passkey | Added by each person, once signed in. |
| OIDC provider | Optional. Set the issuer, client identifier, secret and redirect address in the settings. |

**OIDC.** Any provider that publishes an OIDC discovery document works, for example Google
(`https://accounts.google.com`), Keycloak or Authentik. The redirect address to declare at the provider is
`https://<your domain>/api/auth/callback`. The provider must send a verified e-mail address, which has to be the owner's
or an invited member's.

**Invitations.** An invitation gives a personal link, valid for 7 days and usable once, to choose a password. Girdra
e-mails it when an SMTP server is configured. Without one, copy the link and send it yourself.

**Failed attempts.** Girdra limits sign-in attempts per account and per network address for 15 minutes. Failures made
elsewhere do not block a browser that already signed in to the account. Behind a reverse proxy, set
`TRUSTED_PROXIES` ([details](docs/reverse-proxy.md)); otherwise all new browsers share one limit.

**Lost owner password.** On the server, run:

```sh
docker compose exec api /app/girdra-api recovery-link
```

The command prints a link, valid for one hour and usable once, to choose a new password. It cancels the earlier links.
Choosing a password signs the account out everywhere. Members can ask the owner for a new link, or use the forgotten
password form when an SMTP server is configured.

## Monitoring

The container healthcheck uses `/health`; `/ready` also checks the database. Prometheus metrics and a Grafana
dashboard are optional and off by default: see [docs/observability.md](docs/observability.md).

## Development

Requirements: Go 1.27, Node 26 with pnpm 12, Docker.

```sh
./scripts/install-git-hooks.sh
./scripts/quality.sh
node scripts/test-install.mjs # after a change of compose.yaml, a Dockerfile, backup.sh or restore.sh
```

To publish the images: [docs/publish.md](docs/publish.md).

To add a language or change a text of the interface: [docs/translations.md](docs/translations.md).

## Licence

[AGPL-3.0](LICENSE)
