# Release the images

Images are built and published by GitHub Actions, never from a laptop. A release needs two things: a maintainer who
creates the tag, and a reviewer of the `release` environment who approves the run.

## Before

- **The version.** `compose.yaml` and `swarm/.env.example` hold the version that an installation starts by default. To
  change it, replace it in both files, move the notes of `CHANGELOG.md` from *Unreleased* to the new version, and merge
  that change to `main` with a pull request. The release refuses a tag that differs from `compose.yaml`.
- **The checks.** The `quality` job of [the CI](../.github/workflows/ci.yml) must be green on the commit: it runs
  `scripts/quality.sh`.
- **The repository settings** of [the rulesets guide](../.github/rulesets/README.md) are in place, in particular the
  `release` environment with its required reviewer, restricted to `v*` tags.

## Publish

```sh
git switch main && git pull
git tag -s v0.2.0 -m 'v0.2.0'
git push origin v0.2.0
```

The [release workflow](../.github/workflows/release.yml) starts and waits. A reviewer of the `release` environment
opens the run on GitHub and approves it. The job then:

1. checks that the tag is `vMAJOR.MINOR.PATCH`, that its commit is on `main` and that `compose.yaml` starts the same
   version;
2. builds `girdra-api` and `girdra-web` for `linux/amd64` and `linux/arm64` and pushes them to `ghcr.io/girdra`, with a
   provenance attestation and an SBOM;
3. signs both images by digest, without a key, with the identity of the workflow (cosign);
4. creates the GitHub release, with generated notes. A version with a suffix, such as `0.2.0-rc.1`, is a prerelease.

## Tags of the images

| Tag | Moves | Use it to |
| --- | --- | --- |
| `0.2.0` | never | Pin a version. This is the default of `compose.yaml` and `swarm/stack.yaml`. |
| `0.2` | to each patch of 0.2 | Follow fixes only. |
| `0` | to each minor of 0 | Follow new features without a new major version. |
| `latest` | to each stable release | Always run the last one. |

Prereleases only get their exact tag. A floating tag follows new releases only when you pull again: see
[the update guide](install.md#update) for a script that does it, with a backup first. Migrations only go forward, so a
floating tag also moves a database forward without asking you: keep a backup.

## Verify an image

```sh
cosign verify ghcr.io/girdra/girdra-api:0.2.0 \
  --certificate-identity-regexp '^https://github.com/Girdra/girdra/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

## The first release

GitHub packages start private. After the first release, open each package (`girdra-api`, `girdra-web`) in the settings
of the organization, link it to the repository and make it public. Anonymous pulls work only after that. GitHub cannot
make a public package private again.

## When it goes wrong

- **The run stays blocked.** Nobody approved it, or the `release` environment has no reviewer. Approve or cancel the run.
- **The tag check fails.** Delete the tag (`git push origin :v0.2.0`), fix `compose.yaml`, tag again. A version that
  reached the registry is never replaced: choose another one.
- **Only one image is there.** Run the failed job again from the same run: the images are rebuilt, and the same version
  takes the new digest. Tell the users if someone pulled the first one.

## Version and source code

Each image carries its version and commit, such as `0.2.0+1a2b3c4d5e6f…`. The profile panel shows them, with a link to
the source code of that commit, as section 13 of the AGPL requires. If you run a modified Girdra, change the address in
`frontend/src/lib/version.ts` so that it leads to your own source code. The standard `org.opencontainers.image` labels
give the version, the commit, the licence and the repository.
