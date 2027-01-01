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

The portal itself is at `/portal` on your instance.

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
