# Architecture

Girdra is a Go API, a Vue interface served by nginx, and MongoDB.

```text
Browser ──► web (nginx) ──► api (Go) ──► MongoDB
Assistant ──► /mcp ─┘         └──► files on disk or S3
```

`web` serves the interface and passes `/api`, `/mcp`, `/oauth` and `/.well-known` to `api`.

## One model

Everything lives in one hierarchy: space → folder → list → item → sub-item. Folders are optional. A feature is a
configuration of this hierarchy, or a link between items. It never adds a parallel model.

- Statuses, fields and views belong to a list. Item types and item templates belong to a space.
- The most precise level wins. For example, a list can replace the way its space opens items.
- An item can have a parent in the same list, and typed links to other items or web addresses.
- Views, dashboards, search and the inbox read the items. They never copy them.

## Path of a write

```text
interface ─► HTTP API ─┐
assistant ─► MCP ──────┼─► domain service ─► repository ─► MongoDB
automation ────────────┘
```

The domain service is the same for all. It checks the values, compares the version of the object and saves the change.
Nothing else may write.

## Packages

| Path | Content |
| --- | --- |
| `cmd/api` | The program: the server and the maintenance commands. |
| `internal/productivity` | The core: spaces, folders, lists, items, fields, links, views, dashboards. |
| `internal/recurrence`, `internal/itemcompletion` | Recurring items, and what happens when an item is completed. |
| `internal/workflow`, `internal/workflowtools`, `internal/tools` | Automations, and the tools they share with MCP and the API. |
| `internal/account`, `internal/household`, `internal/access` | Passwords and links, members and roles, sharing. |
| `internal/notification`, `internal/push` | Inbox and browser notifications. |
| `internal/connector`, `internal/github` | Connectors and GitHub synchronization. |
| `internal/settings`, `internal/setup`, `internal/starter` | Settings page, first start, first content. |
| `internal/platform/api` | HTTP routes. |
| `internal/platform/auth`, `internal/platform/oauth` | Sign-in, and authorization of assistants and applications. |
| `internal/platform/mcp` | MCP server. |
| `internal/platform/mongo` | Repositories, indexes and migrations. The only package that imports the MongoDB driver. |
| `internal/platform/app` | Assembly of all the parts, with Fx. Start here to see what runs. |
| `frontend/src` | Interface: `views` for the pages, `components`, `lib` for the logic without display, `locales` for the texts. |

Packages directly under `internal` hold the rules and define the interfaces they need. Those under `internal/platform`
implement them.

## Storage

- **MongoDB** holds all the data. Dates are in UTC. Transactions and change streams need a replica set.
- **Files** go to a directory or to S3. MongoDB holds their description only.
- **Secrets** stored in MongoDB are encrypted with a [key kept outside](configuration.md#settings-key).
- At each start, the API runs the missing [migrations](development.md#add-a-migration), then creates the indexes.

## Live events

MongoDB change streams tell the API what changed. The API passes it on to the browsers with server-sent events, on
`/api/v1/events`. An event names what changed and holds no content: the browser reads the object again through the API, which
checks the access. After a disconnection, a browser gets the missed events or a request to reload everything.

A new collection shown in the interface must be added to `internal/platform/mongo/live_invalidation.go`.

The browser also keeps an encrypted copy of the items. A journal of changes, on `/api/v1/sync`, keeps it up to date.

## Background jobs

They run inside the API: there is no other process.

| Work | When |
| --- | --- |
| Queued jobs, with up to 3 attempts | Every 5 seconds, or as soon as one is added |
| Recurring items | Every minute |
| Automations based on the time spent in a status | Every minute |
| GitHub webhooks received | Every second |
| Full GitHub synchronization | 2 minutes after the start, then every 30 minutes |

The queues are stored in MongoDB, so a restart loses nothing.
