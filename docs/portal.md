# Public portal

The portal shows part of your backlog to anyone, without an account: the roadmap, and later requests, discussions,
votes and reactions. Nothing is public until you publish it.

## Publish

Open **Settings → Public portal**. A setting applies to a **space**, a **folder** or a **list**, and to everything below
it. The most precise setting wins: a hidden folder in a published space stays hidden, and a published list in a hidden
folder is shown.

A setting also says what visitors see:

- the **statuses** that are visible (all by default);
- the **item types** that are visible (all by default);
- the custom **fields** that are shown (none by default; only text, number, date, checkbox, select, multi-select and
  tags can be published, never a relation);
- whether the **description** of an item is shown (off by default).

Requests that wait for moderation are never published, whatever the setting says. The `community` tag records where an
item comes from and has no effect on what is visible.

The portal itself is at `/portal` on your instance, or on its own domain: see below.

## Public API

Read-only, without authentication. It answers `404` for everything that is not published, so that the answer reveals
nothing about what exists.

| Route | Returns |
| --- | --- |
| `GET /api/public/v1/lists` | The published lists, with their visible statuses. |
| `GET /api/public/v1/lists/{id}/items?status={statusId}` | The published items of a published list. |
| `GET /api/public/v1/items/{id}` | One published item. |

The items only carry their number, type, title, status, published fields and dates, and the description when the setting
shows it. No internal comment, assignee, link or other field is part of the answer.

The settings are managed by the owner with `GET`, `PUT` and `DELETE /api/v1/settings/portal/publications`.

## Use your own domain

Each portal can have its own domain, including one outside the domain of your instance, such as `community.example.org`.
A host that is registered serves the portal **and nothing else**: the application, its API, MCP and OAuth answer a plain
`404` there, and the front page is the portal. The session of the application is never usable from that origin, and the
portal answers carry no cookie and no cross-origin permission.

1. **Point the name at your instance.** Create a `CNAME` record from `community.example.org` to the name of your
   instance (`girdra.example.com`), or an `A`/`AAAA` record to the same address. This record is the proof that you control
   the domain: without it, nobody reaches your portal, and no certificate can be issued for it.
2. **Register the host** in **Settings → Public portal**. A name is unique on the instance, and it is a plain domain
   name: no scheme, port or path.
3. **Let the proxy issue the certificate.** With Caddy, issue certificates on demand, only for the hosts that the API
   knows. Caddy asks the API before each issuance; the API answers `200` for a registered host and `404` for any other:

```caddyfile
{
	on_demand_tls {
		ask http://web:8080/api/public/v1/tls-allowed
	}
}

girdra.example.com {
	reverse_proxy web:8080
}

https:// {
	tls {
		on_demand
	}
	reverse_proxy web:8080
}
```

With another proxy, route the new name to the web container in the same way and obtain its certificate as you do for
your own domain. A host that is not registered is served by the main application as before.
