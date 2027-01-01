# Connect an AI assistant

Girdra has an MCP server. An assistant that supports remote MCP servers can read your lists, create items and change them.
Girdra itself contains no AI and sends nothing to a provider: the assistant calls Girdra, with the access you gave it.

## Turn it on

The server is off by default. It needs HTTPS, except in development. In the settings page, section **MCP server**:

1. Check **Turn on the MCP server**.
2. Check the **public base URL**, such as `https://girdra.example.com`.
3. Fill in the **allowed client origins**, one per line. At least one is required: your own public address will do.
   Only assistants that run inside a web page need theirs here. Other assistants send no origin and are accepted.
4. Save.

## Connect

Give the assistant this address:

```text
https://girdra.example.com/mcp
```

Leave the client identifier, the secret and the headers empty: the assistant registers itself. Your browser then opens
Girdra. Sign in **as the owner**, check the requested access and accept it. Other members cannot authorize an assistant.

## Scopes

| Scope | Access |
| --- | --- |
| `girdra.read` | Read everything the owner sees. |
| `girdra.write` | Create, change and archive. It includes `girdra.read`. |
| `offline_access` | Stay connected without a new approval. |

An assistant with `girdra.read` still sees the tools that write, but Girdra refuses the call. Writes appear in the audit log.

The settings page lists the authorized assistants. Revoking one ends its access.

## Tools

The assistant receives the current list, with a description and a schema for each tool. Most tools cover one kind of
object. They take an `operation` and its `input`:

Use a list ID returned by `girdra_lists`. This example uses the default item type and status, and assigns the item to the instance owner:

```json
{
  "operation": "create_item",
  "input": {
    "listId": "<list-id>",
    "type": "Task",
    "title": "Book the train tickets",
    "description": "",
    "status": "Not started",
    "order": 0,
    "owner": "owner"
  }
}
```

The main ones:

- `girdra_spaces`, `girdra_folders` and `girdra_lists` for the hierarchy;
- `girdra_items`, `girdra_item_comments`, `girdra_item_links` and `girdra_attachments` for the work itself;
- `girdra_complete_item` closes an item and applies its recurrence;
- `girdra_read_attachment` gives the content of a file to the assistant;
- `girdra_fields`, `girdra_task_types`, `girdra_item_templates` and `girdra_saved_views` for the configuration;
- `girdra_notifications` for the inbox;
- `girdra_import_list` imports a list exported by House, [by address](#import-a-large-list) when it is large. The [installation guide](install.md#import-lists-from-house) covers the whole move.

A change needs the current `version` of the object, as in the [API](api.md#rules). Files sent by an assistant are limited
to 10 MiB.

## Import a large list

`girdra_import_list` takes the exported list as `bundle`, which is limited by what the assistant can send in one call.
For a large list, give `url` instead: the single-use address of the export, with its `sha256`. Girdra downloads it
itself, so the content never goes through the assistant.

The address must use HTTPS, name a host of `IMPORT_URL_HOSTS`, resolve to a public address and answer without redirect.
The bundle is still limited to 16 MiB. Without `IMPORT_URL_HOSTS`, only `bundle` works.

## When it does not connect

```sh
curl -i https://girdra.example.com/.well-known/oauth-protected-resource/mcp
curl -i -X POST https://girdra.example.com/mcp
```

The first command answers `200`, the second one `401` with a `WWW-Authenticate` header. `404` means that the server is off,
and `403` that the origin of the assistant is not allowed. After a change of the public address, connect the assistant again.

## For developers

The transport is Streamable HTTP without sessions: only `POST /mcp` is accepted. The authorization is OAuth 2 with dynamic
client registration and PKCE (`S256`), described by `/.well-known/oauth-authorization-server`. Access tokens last 15 minutes
by default. A refresh token works once: using it twice revokes the whole connection.

The tools are in `internal/platform/mcp`, and their groups in `catalog.go`. A few tools are shared with the automations and
the API: they are in `internal/workflowtools`.
