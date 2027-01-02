# Changelog

All notable changes are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and
versions follow [Semantic Versioning](https://semver.org). Migrations only go forward: the notes of a release say when
it contains one, and [the update guide](docs/install.md#update) tells you to back up first.

## Unreleased

### Added

- The public portal can share saved views of a list, as tabs beside the plain list: a list, a read-only board with the colors of the statuses, or a table with the columns of the view. The publication setting chooses the shared views (none by default). The filters and sorts of a view run on the server and can use any criterion of the view (assignees, due date, votes, unpublished fields), but visitors only get the published projection of the items that pass.
- The request form of the public portal can show a Cloudflare Turnstile challenge, when `PORTAL_TURNSTILE_SITE_KEY` and `PORTAL_TURNSTILE_SECRET_KEY` are set. The server verifies the answer, and only the page of the portal may load the script of Cloudflare.
- The public portal opens on the active statuses of a list, with an **Active** filter beside **All**; views can sort and filter by the votes of the portal (read-only), and the status for moderation cannot be renamed while the list accepts requests.
- A publication setting of the portal also chooses the item prefixes to show, and its types and prefixes are picked from searchable lists in a side panel instead of typed.

### Changed

- The public portal uses the whole width of the window, in the style of the rest of the app.
- The buttons of the view toolbar show only their icon, with the name as tooltip, to free space.
- The icons are lighter and sharper: the interface uses the Phosphor icon set (light weight, filled for active states) instead of Lucide.
- The public portal hides the closed statuses (archived, won't do) unless the publication setting ticks **Show the closed statuses**, and it loads long lists page by page. The items route of the public API answers `items`, `total` and `nextCursor`.
- The public portal remembers the list and the status you chose: they are kept in the address and in your browser.
- The settings page is split in tabs (General, Security, Notifications, Public portal, System) and opens on the last tab you used.
- The HTTPS profile of `compose.yaml` runs Traefik: set `COMPOSE_PROFILES=traefik` (with `GIRDRA_DOMAIN`) instead of the former profile, then run `docker compose up -d`. Certificates are obtained again, for the same domain.
- `compose.yaml` and the Swarm example start the `latest` image: a release no longer needs a change of version in the files, and `scripts/update.sh` follows floating tags.

### Fixed

- The GitHub avatar of a signed-in visitor shows in the portal and in the settings: the content security policy of the web image now allows pictures from the GitHub avatar host.
- In a narrow window, the GitHub Actions of a list stay readable: the two most recently active repositories are shown, the others are in a menu, and the buttons of the view bar shrink to their icon when the bar is narrow.
- The status icons of the board, of the groups of a list and of the status pill take the color of their status.
- Saving a publication setting of the public portal works: the settings page no longer gets an "invalid information" error.
- The settings show a release published after the API started: the update check no longer keeps its answer for six hours.
- The repository picker of the GitHub connector keeps the repositories of every installation: the personal account and the organizations can be chosen together.

### Added

- Browsers can install Girdra as an app with its own icon: the web manifest declares the 192 and 512 pixel icons (and a maskable one), an identifier, a scope and a shortcut to the inbox. The tab icon is the Girdra mark too.
- A publication setting of the public portal holds the address of the code of conduct and moderation rules (plain https). The portal links to it, and `docs/portal.md` lists what to review before opening the portal to the public.
- Visitors signed in to the public portal can vote for a request, once each, and react with a fixed set of emojis on a request or a comment of its public thread. The portal can list the most voted first. The number of votes is counted, never edited, and the team sees it in the panel of the item.
- Items have a public thread beside the internal one. The team chooses the thread of a comment (internal by default, with a confirmation before a public post), and the portal shows the public thread under the published items. Signed-in visitors can write, answer, and edit or delete their own comment for a few minutes, where the publication setting accepts comments. Comments written before stay internal.
- Visitors of the public portal who signed in with GitHub can send a request to a list that accepts them. It waits in a « Pending moderation » status, added to the list at the first request and hidden from views, search and the portal, until the owner accepts, rejects or merges it in **Settings → Public portal**.
- Swarm: `swarm/portal.yaml` routes the domain of the public portal (`GIRDRA_PORTAL_DOMAIN`) through Traefik, with its own certificate, with no change to Traefik itself.
- Visitors can sign in to the public portal with GitHub. They are not members of the household: the portal keeps their GitHub number, login and avatar, and the owner can block one from the settings. Set `PORTAL_GITHUB_CLIENT_ID` and `PORTAL_GITHUB_CLIENT_SECRET` to turn it on.
- The GitHub App of the connector can be created under an organization, by giving its login.
- A rule of the GitHub connector can be triggered by the merge of a pull request, with the branch that the pull request targets.

## 0.4.0 - 2027-01-01

First public release.

### Added

- `scripts/update.sh` updates an installation to a release, with a backup first, for Compose and Swarm.
- Images are published by a release workflow, signed, for `linux/amd64` and `linux/arm64`, with floating tags.
- Import a list exported by House with the MCP tool `girdra_import_list`, by address for a large list.
- Run several installations on one Docker Swarm with `GIRDRA_STACK`.
- `just connect-db` opens a temporary tunnel to the database of a Swarm stack.

### Changed

- The Go module path is `go.girdra.dev/girdra`.

### Fixed

- The causes of a server error (HTTP 5xx) are written in the log of the API.

## 0.1.3 to 0.1.0

Pre-release versions, published to private images only.
