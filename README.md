# Girdra

Self-hosted tasks and lists, with an API and an MCP server for your AI assistants.

Girdra keeps everything in one hierarchy: spaces, folders, lists, items and sub-items. Each list has its own statuses,
fields and views. One person owns an instance and shares parts of it with other members.

Girdra is being prepared for its first public release: its images are not published yet.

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

Then open <http://localhost:8080> and enter the setup code. The [installation guide](docs/install.md) lists the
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

To work on Girdra:

- [Development](docs/development.md): run it locally, tests, migrations
- [Architecture](docs/architecture.md)
- [HTTP API](docs/api.md)
- [Interface texts and languages](docs/translations.md)
- [Publish the images](docs/publish.md)

## Licence

[AGPL-3.0](LICENSE)
