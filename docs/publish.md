# Publish the images privately

`scripts/publish-images.mjs` builds the `api` and `web` images for `linux/amd64` and `linux/arm64` and pushes them to
the GitHub container registry. It is meant for the time before the opening: it fails when a package is public, and it
never makes one public.

## Before

- **The version.** `compose.yaml` is its only source: the script publishes exactly the images that this file starts by
  default. To change it, replace the value everywhere in the file, commit and push to `main`:

  ```sh
  sed -i.old 's/GIRDRA_VERSION:-[^}]*/GIRDRA_VERSION:-0.2.0/' compose.yaml && rm compose.yaml.old
  ```

- **The commit.** It must be on `origin/main`, without any local change or untracked file.
- **The registry account.** The script uses the existing sign-in of Docker, which needs the `write:packages` scope, and
  never reads the token. When Docker is not signed in to `ghcr.io`:

  ```sh
  gh auth token | docker login ghcr.io --username <your GitHub name> --password-stdin
  ```

## Publish

```sh
node scripts/publish-images.mjs
```

The script checks the commit, then that neither image has this version yet, runs `scripts/quality.sh`, builds both
images, pushes them and checks that an anonymous visitor is refused. The images contain the files of the commit only.

Then test an installation with the published images:

```sh
node scripts/test-install.mjs --published
```

## When it stops

- **One image is missing.** Run the same command again on the same commit: only the missing image is pushed. If `main`
  has moved on, check out the commit that the message gives first. When both images are there, the command only checks
  that they are private.
- **The version is already published from another commit.** It is never replaced: choose another version.
- **A package is public.** GitHub cannot make it private again. Delete the package in its settings.

Two people must not publish the same version at the same time: the registry itself does not refuse to replace a version.

## Version and source code

Each image carries its version and commit, such as `0.1.0+1a2b3c4d5e6f`. The profile panel shows them, with a link to
the source code of that commit, as section 13 of the AGPL requires. If you run a modified Girdra, change the address in
`frontend/src/lib/version.ts` so that it leads to your own source code. The standard `org.opencontainers.image` labels
give the version, the commit, the licence and the repository.
