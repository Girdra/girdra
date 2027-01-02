# Configuration

Girdra has two kinds of settings:

- the **settings page**, for everything that people use: sign-in, e-mail, storage, MCP. Only the owner opens it. Changes
  apply without a restart;
- **environment variables**, for what the containers need to start. The default values suit `compose.yaml`.

## Settings page

Open **Settings** in the interface. Girdra stores these values in MongoDB and encrypts the secrets with the
[settings key](#settings-key). A stored secret is never shown again: you can only replace it.

The page has tabs: General, Security, Notifications, Public portal and System. Girdra remembers the last tab you opened in
this browser. One button saves the settings of every tab.

| Section | What it does |
| --- | --- |
| Application and owner | Domain and e-mail address of the owner. To change the address people open, use the [command](install.md#correct-the-public-address) instead: it checks the address and lists what depends on it. |
| OIDC provider | [Sign-in with an external account](accounts.md#oidc-provider). |
| MCP server | [Access for AI assistants](mcp.md). It also lists the authorized assistants. |
| Document storage | [Disk or S3](#attachments). |
| Connector encryption | Key that encrypts the credentials of the connectors. The setup generates it. A new key encrypts them again. |
| Web Push notifications | [Notifications of the browser](#push-notifications). |
| Migration failure alerts | [SMTP server](#e-mail), and who receives an e-mail when a migration fails. |
| Sample data | Removes the example items added at the setup. |
| Sessions | Replaces the session secret, which signs everybody out. |
| Audit log | Sign-ins, changes of settings, deletions and writes made by assistants. |

The same page gives access to the members, applications, item types, item templates, automations and connectors. The GitHub connector is
configured there, not with variables.

#### GitHub: organizations and repositories

The connector uses a GitHub App. Girdra creates it for you from the connector page, on your own account or, when you
enter the login of an organization that you own, under that organization. A private App can only be installed by the
account that owns it, so create it under the organization to serve the repositories of that organization.

Then install the App on each account that you want to follow: *Install App* on its GitHub page, choosing all the
repositories or a selection. The repository picker of the connector lists the repositories of every installation that
your GitHub account can reach, so you can choose the repositories of your personal account and of several
organizations together. A repository only appears when the App is installed on it and your account can read it.
To serve both your account and organizations with one App, make the App public in its GitHub settings (*Advanced*) and
install it on each of them.

### E-mail

Girdra uses one SMTP server for invitations, forgotten passwords and migration alerts. Its fields appear in the section
**Migration failure alerts** once **Turn on email alerts** is checked. They need a server, a sender and at least one
recipient for the alerts. Use either STARTTLS, often on port 587, or implicit TLS, often on port 465.

Without an SMTP server, Girdra shows the invitation links so that you can send them yourself.

### Push notifications

They need HTTPS and a pair of VAPID keys, which identify your server to the browsers. With Node, this command creates one:

```sh
npx web-push generate-vapid-keys
```

Enter both keys in the settings, with a contact address such as `mailto:admin@example.com`. Each person then turns the
notifications on in their own browser.

## Environment variables

With `compose.yaml`, write the variables of [this table](install.md#settings) in `.env`. The file sets the others itself.
To change one of them, use a `compose.override.yaml` next to it:

```yaml
services:
  api:
    environment:
      METRICS_ENABLED: 'true'
```

### API container

| Variable | Default | Effect |
| --- | --- | --- |
| `APP_ENV` | `development` | `production` in `compose.yaml`. `development` starts [without sign-in](development.md#run-it-locally): never expose it. `test` is for the tests. |
| `APP_PORT` | `8080` | Port of the API. The `web` container expects `8080`. |
| `ALLOW_INSECURE_HTTP` | `false` | Accepts [plain HTTP](reverse-proxy.md#plain-http-on-a-local-network). Set it on `web` too. |
| `MONGO_URI` | empty | Full MongoDB address. It replaces the host, port, user and password below. |
| `MONGO_HOST`, `MONGO_PORT` | `localhost`, `27017` | Address of MongoDB. |
| `MONGO_DATABASE` | `girdra` | Name of the database. It is needed with `MONGO_URI` too. |
| `MONGO_APP_USERNAME`, `MONGO_APP_PASSWORD` | empty | MongoDB account, stored in that database. With an account, the replica set must be named `rs0`. |
| `MONGO_APP_PASSWORD_FILE` | empty | File that holds the password. It wins over `MONGO_APP_PASSWORD`. |
| `MONGO_APPLY_SCHEMAS` | `false` | `true` also installs validation rules in MongoDB. |
| `IMPORT_URL_HOSTS` | empty | Comma-separated host names that `girdra_import_list` may [download a list from](mcp.md#import-a-large-list). Empty turns it off. |
| `UPDATES_ENABLED` | `false` | `true` checks GitHub for a new release each time the settings read the update status, and lets the owner request its deployment from the settings. Off, nothing leaves the server. See [Update from the app](updates.md). |
| `UPDATES_AGENT_TOKEN` | empty | Secret that the host agent presents to carry out a requested deployment. Generate it with `openssl rand -hex 32`. See [Update from the app](updates.md). |
| `PORTAL_GITHUB_CLIENT_ID`, `PORTAL_GITHUB_CLIENT_SECRET` | empty | Client of the GitHub OAuth app that signs visitors in to the [public portal](portal.md#visitors). Both are needed; empty, the portal has no sign-in. The secret stays in the environment, never in the repository. |
| `PORTAL_TURNSTILE_SITE_KEY`, `PORTAL_TURNSTILE_SECRET_KEY` | empty | Keys of a Cloudflare Turnstile widget that protects the request form of the [public portal](portal.md#requests) against robots. Both are needed; empty, the form has no challenge. The secret stays in the environment. |
| `GIRDRA_FILES_DIR` | `/data/files` | Directory of the [attachments](#attachments). |
| `GIRDRA_SETTINGS_KEY_FILE` | `/data/keys/settings.key` | File of the [settings key](#settings-key). |
| `METRICS_ENABLED`, `METRICS_PORT` | `false`, `9090` | [Prometheus metrics](observability.md#metrics). |

MongoDB must be a replica set, even with a single server: Girdra uses transactions and change streams.

Outside the image, the two paths are `data/files` and `data/keys/settings.key`, relative to the working directory. The API
also reads a `.env` file there. A variable of the environment wins over the file.

The API checks these values when it starts. An invalid one stops it, with the reason in its log.

### Web container

| Variable | Default | Effect |
| --- | --- | --- |
| `API_UPSTREAM` | `api` | Host name of the API. |
| `TRUSTED_PROXIES` | empty | [Addresses of your proxies](reverse-proxy.md#trusted_proxies). |
| `ALLOW_INSECURE_HTTP` | `false` | Same value as on the API. |

## Settings key

Girdra encrypts the secrets it stores in MongoDB with a key kept outside MongoDB, in `/data/keys/settings.key`. The API
creates it at the first start, readable by its user only. `compose.yaml` keeps it in the `keys` volume, separate from
MongoDB.

**Back it up.** `./scripts/backup.sh` saves it with the database and the files, so
[protect the archive](install.md#back-up). To save the key alone:

```sh
docker compose cp api:/data/keys/settings.key girdra-settings.key
```

Without the key, the stored secrets are lost: session secret, OIDC and SMTP passwords, connector tokens. When the
database holds secrets and the key is missing, the API refuses to start instead of creating another one. Put your copy
back in the volume, owned by user 65532 with mode `0600`, then start it again.

## Attachments

Attachments are stored on disk by default, in `/data/files` inside the container: the `files` volume of `compose.yaml`.
Back it up together with MongoDB. The container runs as user 65532: a host directory mounted there must be writable by
that user.

Any S3-compatible object storage can be used instead, from the settings page. The address must use HTTPS. Girdra does not
create the bucket: create it first, private, with an access key limited to it. The choice applies to new files only: each
file stays readable where it was stored, as long as the volume and the S3 settings are kept.

A file can weigh 25 MiB. Girdra accepts PDF, JPEG, PNG, WebP and GIF files.

## Item numbers

Each item has a number, such as `TASK-12`, and a stable address: `https://<your domain>/items/TASK-12`. The prefix is
chosen per list. Instances created before `TASK` became the default keep `HS`, and `/hs/…` addresses still work.
