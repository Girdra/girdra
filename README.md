# Girdra

Self-hosted tasks and lists, with an API and an MCP server for your AI assistants.

Girdra keeps everything in one hierarchy: spaces, folders, lists, items and sub-items. Each list has its own statuses,
fields and views. One person owns an instance and shares parts of it with other members.

Girdra runs as three containers (`web`, `api`, MongoDB) from images published on `ghcr.io/girdra`, for `linux/amd64` and
`linux/arm64`. Each release is listed in the [changelog](CHANGELOG.md).

![A list grouped by status](docs/images/list.webp)

| Board | Item | Phone |
| --- | --- | --- |
| ![The same list as a board](docs/images/board.webp) | ![An item with its fields, description and comments](docs/images/item.webp) | <img src="docs/images/phone.webp" alt="The home page on a phone" width="220"> |

## Installation

With `compose.yaml` and Docker:

```sh
docker compose up -d
docker compose logs api | grep 'setup code'
```

Then open <http://localhost:8080> and enter the setup code. On Docker Swarm behind Traefik, follow [the Swarm guide](docs/swarm.md). The [installation guide](docs/install.md) lists the
requirements and describes the [first start](docs/install.md#first-start).

**Back up the settings key** with the database: without it, the stored passwords and tokens are lost.
`./scripts/backup.sh` [saves both](docs/install.md#back-up).

## Documentation

To run Girdra:

- [Install, update, back up and restore](docs/install.md)
- [Configuration](docs/configuration.md): settings page, environment variables, settings key, attachments
- [Accounts and sign-in](docs/accounts.md): members, passkeys, OIDC, lost password
- [Reverse proxy, HTTPS and local network](docs/reverse-proxy.md)
- [Monitoring](docs/observability.md): probes, metrics, Grafana
- [Connect an AI assistant](docs/mcp.md)
- [Import lists from House](docs/install.md#import-lists-from-house)

To work on Girdra:

- [Development](docs/development.md): run it locally, tests, migrations
- [Architecture](docs/architecture.md)
- [HTTP API](docs/api.md)
- [Interface texts and languages](docs/translations.md)
- [Public portal](docs/portal.md)
- [Update from the app](docs/updates.md)
- [Release the images](docs/release.md)
- [Contributing](CONTRIBUTING.md) and the [security policy](SECURITY.md)

## Licence

[AGPL-3.0](LICENSE)
