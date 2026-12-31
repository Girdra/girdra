# Accounts and sign-in

One person owns an instance: the owner's e-mail address is in the settings. The owner and the administrators invite the
other members. Nobody else can open an account.

| Method | Setup |
| --- | --- |
| E-mail and password | Always available. Passwords have at least 12 characters and are stored as argon2id hashes. |
| Passkey | Added by each person, once signed in. It needs HTTPS or `localhost`. |
| OIDC provider | Optional. Set it in the [settings page](configuration.md#settings-page). |

## Members and roles

Invite people in **Settings › Members**.

| Role | Access |
| --- | --- |
| Owner | Everything, including the settings page. There is one owner. |
| Administrator | Everything except the settings page. |
| Member | Sees and edits what is shared with them. |
| Reader | Reads what is shared with them. |

Share a space, a folder, a list, a view or an item. The access also covers what it contains.

**Invitations.** An invitation gives a personal link, valid for 7 days and usable once, to choose a password. Girdra
e-mails it when an SMTP server is configured. Without one, copy the link and send it yourself.

## OIDC provider

Any provider that publishes an OIDC discovery document works, for example Google (`https://accounts.google.com`),
Keycloak or Authentik. The settings page asks for its issuer, the client identifier, the client secret and the redirect
address. The redirect address to declare at the provider is `https://<your domain>/api/auth/callback`.

The provider must send a verified e-mail address, which has to be the owner's or an invited member's.

## Applications that sign in with Girdra

Your own applications can use Girdra as their OIDC provider. The owner declares them in **Settings › Applications**, then
gives access to each member. An application reads `/.well-known/openid-configuration` at the public address. It is a
public client: no secret, and PKCE is required. The public address must use HTTPS.

## Failed attempts

Girdra limits sign-in attempts per account and per network address for 15 minutes. Failures made elsewhere do not block
a browser that already signed in to the account. Behind a reverse proxy, set
[`TRUSTED_PROXIES`](reverse-proxy.md#trusted_proxies); otherwise all new browsers share one limit.

## Lost password

**Owner.** On the server, run:

```sh
docker compose exec api /app/girdra-api recovery-link
```

The command prints a link, valid for one hour and usable once, to choose a new password. It cancels the earlier links.
Choosing a password signs the account out everywhere.

**Members.** They can ask the owner for a new link, or use the forgotten password form when an SMTP server is configured.
