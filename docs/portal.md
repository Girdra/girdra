# Public portal

The portal shows part of your backlog to anyone, without an account: the roadmap. A signed-in visitor can also send a
[request](#requests) and write in the [public thread](#discussion) of an item, vote for requests and react. Nothing is public until you publish it.

## Publish

Open **Settings → Public portal**. A setting applies to a **space**, a **folder** or a **list**, and to everything below
it. The most precise setting wins: a hidden folder in a published space stays hidden, and a published list in a hidden
folder is shown.

A setting also says what visitors see:

- the **statuses** that are visible (all by default, except the closed ones: a status of the group closed, such as
  *Archived* or *Won't do*, is hidden unless you tick **Show the closed statuses**);
- the **item types** that are visible (all by default);
- the **item prefixes** that are visible, such as `GIR` or `TASK` (all by default); an item must match both the types and the prefixes;
- the custom **fields** that are shown (none by default; only text, number, date, checkbox, select, multi-select and
  tags can be published, never a relation);
- whether the **description** of an item is shown (off by default).

Requests that wait for moderation are never published, whatever the setting says. The `community` tag records where an
item comes from and has no effect on what is visible.

The portal itself is at `/portal` on your instance, or on its own domain: see below.

## What the portal opens on

When a list has active and finished statuses, the portal opens on the **Active** ones; the visitor can pick **All** or
one status. Their choice, including « all », is kept in the address and in the browser. The items route takes
`status=@active` for the statuses of the active group.

## Public API

Read-only, without authentication. It answers `404` for everything that is not published, so that the answer reveals
nothing about what exists.

| Route | Returns |
| --- | --- |
| `GET /api/public/v1/lists` | The published lists, with their visible statuses. |
| `GET /api/public/v1/lists/{id}/items?status={statusId}&limit={n}&cursor={c}&sort=votes&view={viewId}` | A page of the published items of a published list: `items`, `total` and, when more follow, `nextCursor` to send back as `cursor`. A page has 50 items by default and 100 at most. Each item carries its computed `votes` and, for a signed-in visitor, `voted`; `sort=votes` puts the most voted first; `view` narrows and sorts by a [shared view](#shared-views). |
| `GET /api/public/v1/items/{id}` | One published item. |

The items only carry their number, type, title, status, published fields and dates, and the description when the setting
shows it. No internal comment, assignee, link or other field is part of the answer.

The settings are managed by the owner with `GET`, `PUT` and `DELETE /api/v1/settings/portal/publications`.

## Shared views

A publication setting can share saved views of its lists. The portal shows them as tabs beside the plain list, and a visitor picks how to read the published items: a list, a read-only **board** (one column per published status, with its color) or a **table** (the columns of the view). None is shared by default.

- Pick the views in the side panel of the setting. Any saved view can be shared, of any kind; a board and a table keep their shape and every other kind (list, cards, calendar) shows as a list. A view attached to lists that the setting does not cover is refused (`portal_view_invalid`).
- The filters and the sorts of a view run **on the server** and can use any criterion of the view: status, type, title, assignees, due date, votes, parent, custom fields, published or not. What a visitor gets is still **the published projection only**: a visitor never gets the filters of the view, and never sees a field, an assignee or a status that the setting hides.
- Think before you share a view that filters on something hidden: the items that pass show that they match it (for example, a view of the items assigned to someone shows which items they are).
- The columns of a table are limited to what the portal publishes (title, status, type, identifier, votes, dates and the published fields).
- A shared view is read live: when you change it, the portal follows at once. An archived view disappears from the portal and answers not found.
- The rules of the portal still apply: the pending requests stay out, the closed statuses are hidden unless the setting shows them, and long lists load page by page.
- Read a shared view with `GET /api/public/v1/lists/{id}/items?view={viewId}`. The lists route lists the shared views (`id`, `name`, `kind`, `showEmptyColumns` and the published `columns`). A view that is unknown or not shared answers `404`.

The portal fills the width of the window; the request form and an open item keep a readable line length. It uses the same design system as the app, in the light and dark themes.

## Requests

Tick **Accept requests from visitors** in the publication setting of a list (a space or a folder passes it down to its
lists). A visitor who signed in with GitHub then sees a form on that list: a title, a description and an optional
e-mail address. The address is kept for you, shown in the moderation queue only, and never returned by the public API.

- **The pending status.** A request is an item of the list, in the status **Pending moderation**. The server sets it
  whatever the visitor sends. Girdra adds the status to the list at its first request, unless the list already has one
  (its identifier is `portal:pending`). Requests in this status are left out of views, search, dashboards, MCP and the
  public portal. The status cannot be removed while requests wait in it or while the list accepts requests, and it
  cannot be renamed while the list accepts requests (you can rename it once the portal takes no request), and an item cannot enter or leave it by an ordinary edit.
- **Moderation.** Open **Settings → Public portal → Requests to moderate**. *Accept* moves the request to the Backlog
  (or the first active status) and tags it `community`. *Reject* archives it with a reason that the requester reads.
  *Merge* adds the request as a comment of an existing item, by its number (for example `GIR-12`), and archives it.
- **The requester** sees their own requests on the portal, with where each one stands.
- **Limits.** A visitor sends 5 requests an hour and 20 a day, an address 10 an hour, and a hidden form field catches
  robots. The team is notified in the Inbox when a request arrives.
- **Anti-spam challenge (optional).** Create a Cloudflare Turnstile widget for the domain of the portal and give its keys
  to the instance with `PORTAL_TURNSTILE_SITE_KEY` and `PORTAL_TURNSTILE_SECRET_KEY` (see
  [configuration](configuration.md)). The form then shows the challenge and the server verifies its answer with the
  secret key before anything else: a request without a valid answer is refused (`portal_captcha_failed`), and so is a
  request when Cloudflare cannot be reached. Without the keys, there is no challenge. Only the page of the portal may
  load the script of Cloudflare: its content security policy allows `challenges.cloudflare.com`, the other pages do not.

| Route | Does |
| --- | --- |
| `POST /api/public/v1/lists/{id}/requests` | Sends a request. A signed-in visitor, on a portal host, for a list that accepts requests. |
| `GET /api/public/v1/requests/mine` | The requests of the signed-in visitor. |
| `GET /api/v1/settings/portal/requests` | The moderation queue (owner). |
| `POST /api/v1/settings/portal/requests/{id}/accept`, `…/reject`, `…/merge` | Decide a request (owner). |

## Discussion

Every item has two threads: an **internal** one, which only the team reads, and a **public** one, which the portal shows
under the published items. A comment is born in one of them and stays there. Comments that existed before, and every
comment written without choosing, are internal: nothing becomes public by itself, and the portal can only read the
comments that are explicitly public.

- **The team** picks the thread in the comment form of an item (Internal is the default), and confirms before a public
  post. The two threads are marked in the item, and a comment of a visitor can be archived, not edited.
- **Visitors** can read the public thread of any published item. To write, tick **Accept comments from visitors** in the
  publication setting and sign in with GitHub. A visitor can answer a comment (one level of replies), and edit or delete
  their own comment for 15 minutes. A visitor writes 20 comments an hour at most.
- **Text.** A comment is plain text of 2000 characters at most, shown as text and never as HTML. A comment of a member of
  the team is shown as *Team*: its author's address is never sent.
- **Moderation.** Archive a public comment from the item to hide it; it is kept, not erased.

| Route | Does |
| --- | --- |
| `GET /api/public/v1/items/{id}/comments` | The public thread of a published item. |
| `POST /api/public/v1/items/{id}/comments` | Writes a comment (`body`, optional `parentId`). Signed-in visitor, on a portal host. |
| `PATCH`, `DELETE /api/public/v1/items/{id}/comments/{commentId}` | Edits or deletes one's own comment, for 15 minutes. |

The API of the application takes a `visibility` (`internal` or `public`) and a `parentId` when it creates a comment, and
returns the `visibility` of each comment.

## Votes and reactions

A visitor signed in with GitHub can **vote** for an item of a list that accepts requests, and **react** with one of a
fixed set of emojis (👍 ❤️ 🎉 🚀 👀) on such an item or on a comment of its public thread.

- One vote per visitor and item, one reaction per visitor, target and emoji. The store enforces it with a unique key, so
  two calls at the same moment still leave one. Voting twice changes nothing, and a vote can be withdrawn.
- The number of votes is counted from the votes of visitors. It is never stored on the item and nobody can edit it.
- A visitor blocked from the portal has no session: their votes and reactions cannot be added, and a blocked visitor
  loses nothing else than the right to add.
- Each visitor can add or remove 60 votes and reactions an hour.
- The team sees the count of an item in its panel. `GET /api/v1/settings/portal/votes` returns the count of every
  voted item, for the owner.
- A view can sort by **Portal votes** and filter on **Portal votes at least N**. The count is only read: it comes from
  the portal, it is not a field of the item, and a view shared with a member ignores the filter.

| Route | What it does |
| --- | --- |
| `PUT` and `DELETE /api/public/v1/items/{id}/vote` | Vote, or withdraw the vote. Returns `votes` and `voted`. |
| `GET /api/public/v1/items/{id}/reactions` | The allowed emojis and the counts on the item and on its thread. |
| `POST /api/public/v1/items/{id}/reactions` | `{target, emoji, active}`: add or remove a reaction. |

## Rules and launch

Set **Code of conduct and moderation rules** in the publication setting to a plain https address. The portal shows it
as a link under its title; the public list answers with it as `rulesUrl`. Anything that is not an `https` address
without credentials is refused (`portal_rules_url_invalid`).

Before you open the portal to the public, review what it shows, and only then share the address:

1. Open the portal signed out, and read every published list with its statuses, types and fields. Nothing internal
   should be readable there; the closed statuses stay hidden unless you chose to show them.
2. Check that the lists that take requests have a moderation status, and that the rules link opens.
3. Send a test request from a GitHub account that is not yours, accept it, reject another one, and merge a third.
4. Check that internal comments never appear in the public thread, and that a blocked visitor can no longer write,
   vote or react.
5. Confirm the GitHub application of the portal and the domain of the portal are the ones you expect.

Opening the portal is your decision: nothing here publishes it for you.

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
3. **Let Traefik route it and obtain the certificate.** With the [Swarm stack](swarm.md), set `GIRDRA_PORTAL_DOMAIN` to
   the name and deploy the stack with `portal.yaml` too (`docker stack deploy … -c stack.yaml -c portal.yaml`, which
   `scripts/update.sh` does by itself): its labels are enough, and you can skip the rest of this step. Otherwise,
   Traefik cannot issue certificates on demand, so it asks the API
   which domains are registered. Add this HTTP provider to its static configuration. The API answers with one router per
   registered domain, each with a certificate for that domain only, and Traefik polls it again every few seconds:

```yaml
providers:
  http:
    endpoint: http://web:8080/api/public/v1/proxy/traefik?service=girdra@file
    pollInterval: 15s
    headers:
      X-Forwarded-Proto: https
```

   The `service` is the Traefik service that leads to the `web` container (`girdra` in the file example of
   [reverse-proxy.md](reverse-proxy.md#traefik), or the name of your Swarm service such as `girdra-prod-web@swarm`).
   `entrypoint` (default `websecure`) and `resolver` (default `letsencrypt`) can be set in the same way. The header is
   needed because the web container answers plain HTTP only to local addresses. The Compose profile
   [`traefik`](install.md#https-with-traefik) already does all this.

With another proxy, route the new name to the web container in the same way and obtain its certificate as you do for
your own domain. A host that is not registered is served by the main application as before.

## Visitors

Reading needs no account. A visitor can sign in with GitHub to be known by name in what the next features let them
write. A visitor is **not** a member of the household: it has no access to the application, its API, MCP or OAuth, and
nothing it holds works there.

The portal keeps the GitHub number, the login and the public avatar of the account, and nothing else: no e-mail, no
GitHub token (the token is used once to read the profile, then dropped), and the OAuth app asks for no scope.
The web image allows pictures from `avatars.githubusercontent.com` in its content security policy for that reason. If you add a
policy of your own in front of Girdra, allow this host in `img-src`.

1. **Create a GitHub OAuth app**, under your account or your organization. Its homepage is your portal domain, and its
   callback URL is `https://<portal domain>/api/public/v1/auth/github/callback`.
2. **Give the client to the instance** with `PORTAL_GITHUB_CLIENT_ID` and `PORTAL_GITHUB_CLIENT_SECRET` (see
   [configuration](configuration.md)), then restart. Keep the secret in the environment of the server, never in a
   repository. Without both, nobody can sign in and the portal stays read-only.

The sign-in works on a [registered domain](#use-your-own-domain) only, so that its cookie never exists on the origin of the
application. The session is a cookie of the portal domain, `HttpOnly` and `Secure`, valid for 30 days; the server only
stores its hash. Signing out, or being blocked, ends it at once.

| Route | Does |
| --- | --- |
| `GET /api/public/v1/me` | Tells whether the sign-in is available, and who is signed in. |
| `GET /api/public/v1/auth/github/login?returnTo=/portal` | Sends the visitor to GitHub. `returnTo` is a path of the portal. |
| `GET /api/public/v1/auth/github/callback` | Where GitHub sends the visitor back; opens the session. |
| `POST /api/public/v1/auth/signout` | Ends the session. |

The owner lists the visitors and blocks or unblocks one in **Settings → Portal visitors**, or with
`GET /api/v1/settings/portal/visitors` and `PUT /api/v1/settings/portal/visitors/{id}`.
