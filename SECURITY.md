# Security policy

## Report a vulnerability

Do not open a public issue for a security problem. Use GitHub's private report instead:
**Security → Report a vulnerability** on the repository, or
<https://github.com/NyeKo-ItL/girdra/security/advisories/new>.

Please include:

- the version of Girdra (shown in the profile panel) and how you run it;
- the steps to reproduce the problem, or a proof of concept;
- what an attacker gains, and what they need first (an account, network access, a signed-in owner).

You get an answer within a week. We then agree on a timeline for the fix and the disclosure, and we credit you in the
release notes unless you prefer not to be named.

## Supported versions

Only the latest release receives security fixes. Migrations only go forward, so update rather than stay behind: see
[Update](docs/install.md#update).

## Scope

In scope: the API, the web interface, the MCP server, the container images and the install files of this repository.

Out of scope: a machine or proxy configured against [the documentation](docs/reverse-proxy.md), findings that need
control of the server or of the owner's account, and denial of service by an account with legitimate access.

## Good to know when you deploy

- The archive made by `scripts/backup.sh` contains the [settings key](docs/configuration.md#settings-key): treat it as a
  secret and encrypt it before copying it elsewhere.
- `ALLOW_INSECURE_HTTP=true` is for a network you trust only.
