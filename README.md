# Girdra

Self-hosted tasks, lists and workspaces, with an API and an MCP server for your AI assistants.

Girdra is being prepared for its first public release. Installation instructions arrive with it.

## Attachments

Attachments are stored on disk by default, in `/data/files` inside the container. Mount a named volume there,
for example `-v girdra-files:/data/files`, and back it up together with MongoDB. The container runs as user
65532: a host directory mounted there must be writable by that user. `GIRDRA_FILES_DIR` changes the directory.

Any S3-compatible object storage can be used instead, from the settings page. The choice applies to new files
only: each file stays readable where it was stored, as long as the volume and the S3 settings are kept.

HTTPS, proxies and local network access: [docs/reverse-proxy.md](docs/reverse-proxy.md).

## Development

Requirements: Go 1.27, Node 26 with pnpm 12, Docker.

```sh
./scripts/install-git-hooks.sh
./scripts/quality.sh
```

## Licence

[AGPL-3.0](LICENSE)
