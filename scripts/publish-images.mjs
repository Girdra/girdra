#!/usr/bin/env node
// Builds the API and web images of this commit and publishes them, for as long as they must stay private.
//   node scripts/publish-images.mjs
// compose.yaml gives the names and the version. --registry 127.0.0.1:5000 replaces ghcr.io, for a trial.
// A published version is never replaced. After an interruption, run the same command on the same commit:
// only the missing image is pushed. See docs/publish.md.
import { execFileSync, spawnSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { parseArgs } from 'node:util'

const root = join(import.meta.dirname, '..')
const platforms = ['linux/amd64', 'linux/arm64']
const builder = `girdra-release-${process.pid}`
const work = mkdtempSync(join(tmpdir(), 'girdra-release-'))
let builderCreated = false

const run = (command, ...args) => execFileSync(command, args, { cwd: root, stdio: 'inherit' })
const read = (command, args, options) =>
  execFileSync(command, args, { cwd: root, encoding: 'utf8', ...options }).trim()
const git = (...args) => read('git', args)

/** The names and the version of the images that a plain `docker compose up` starts. */
function composeImages(registry) {
  // A variable of the calling shell must not change them.
  const env = Object.fromEntries(Object.entries(process.env).filter(([name]) => !name.startsWith('GIRDRA_')))
  const { services } = JSON.parse(
    read(
      'docker',
      ['compose', '--file', 'compose.yaml', '--env-file', '/dev/null', '--profile', '*', 'config', '--format', 'json'],
      { env },
    ),
  )
  const version = services.backup.environment.GIRDRA_VERSION
  if (!/^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$/.test(version)) throw new Error(`Invalid version in compose.yaml: ${version}`)
  const images = [services.api.image, services.web.image].map((reference) => {
    const [, host, path, tag] = /^([^/]+)\/(.+):([^:]+)$/.exec(reference)
    if (tag !== version) throw new Error(`compose.yaml names several versions: ${tag} and ${version}.`)
    return { host: registry ?? host, path, version, reference: `${registry ?? host}/${path}:${version}` }
  })
  return images.map((image, index) => ({ ...image, context: ['', 'frontend'][index] }))
}

function checkRepository() {
  if (git('status', '--porcelain')) throw new Error('The repository has uncommitted changes or untracked files.')
  git('fetch', '--quiet', 'origin', '+refs/heads/main:refs/remotes/origin/main')
  const commit = git('rev-parse', 'HEAD')
  if (spawnSync('git', ['merge-base', '--is-ancestor', commit, 'refs/remotes/origin/main'], { cwd: root }).status !== 0) {
    throw new Error(`Commit ${commit} is not on origin/main.`)
  }
  return commit
}

/** The commit of a published image, or undefined when the registry does not have this version. */
function publishedCommit({ reference }) {
  const result = spawnSync(
    'docker',
    ['buildx', 'imagetools', 'inspect', reference, '--format', '{{json .Image}}'],
    { encoding: 'utf8' },
  )
  if (result.status !== 0) {
    if (result.stderr?.includes(`${reference}: not found`)) return undefined
    throw new Error(`Cannot read ${reference}. Is Docker signed in to this registry?\n${result.stderr}`)
  }
  const configurations = JSON.parse(result.stdout)
  const commits = platforms.map(
    (platform) => configurations[platform]?.config?.Labels?.['org.opencontainers.image.revision'],
  )
  return commits.every((commit) => commit === commits[0]) ? (commits[0] ?? 'unknown') : 'unknown'
}

/** The images still to push. Refuses a version published from another commit. */
function missingImages(images, commit) {
  return images.filter((image) => {
    const published = publishedCommit(image)
    if (published && published !== commit) {
      throw new Error(
        `${image.reference} is already published, from commit ${published}: it is never replaced.\n` +
          'Change the version in compose.yaml to publish this commit. To finish the version already started, ' +
          'check out its commit and run this command again.',
      )
    }
    return !published
  })
}

/** What someone without any account gets from the registry. */
async function anonymousStatus(url) {
  let response = await fetch(url)
  const challenge = /^Bearer (.*)$/i.exec(response.headers.get('www-authenticate') ?? '')
  if (response.status === 401 && challenge) {
    // Registries also give tokens to anonymous visitors, for public images only.
    const { realm, ...parameters } = Object.fromEntries(
      [...challenge[1].matchAll(/(\w+)="([^"]*)"/g)].map(([, name, value]) => [name, value]),
    )
    const answer = await fetch(`${realm}?${new URLSearchParams(parameters)}`)
    if (!answer.ok) return answer.status
    const { token, access_token: accessToken } = await answer.json()
    response = await fetch(url, { headers: { Authorization: `Bearer ${token ?? accessToken}` } })
  }
  return response.status
}

async function checkPrivate({ host, path, version }) {
  const scheme = isLocal(host) ? 'http' : 'https'
  for (const resource of [`manifests/${version}`, 'tags/list']) {
    const status = await anonymousStatus(`${scheme}://${host}/v2/${path}/${resource}`)
    if (status === 200) {
      throw new Error(
        `${host}/${path} IS PUBLIC: anyone can download it.\n` +
          'GitHub cannot make a public package private again: delete the package in its settings on GitHub.',
      )
    }
    if (![401, 403, 404].includes(status)) {
      throw new Error(`Cannot tell whether ${host}/${path} is private: HTTP ${status}. Run this command again.`)
    }
  }
}

const isLocal = (host) => /^(127\.0\.0\.1|localhost)(:|$)/.test(host)

function build({ context, version, reference }, commit, ...output) {
  run(
    'docker', 'buildx', 'build', '--builder', builder, '--platform', platforms.join(','),
    '--build-arg', `APP_VERSION=${version}+${commit.slice(0, 12)}`,
    '--label', `org.opencontainers.image.version=${version}`,
    '--label', `org.opencontainers.image.revision=${commit}`,
    '--provenance=false', '--tag', reference, ...output, join(work, 'source', context),
  )
}

async function main() {
  const { registry } = parseArgs({ options: { registry: { type: 'string' } } }).values
  const commit = checkRepository()
  const images = composeImages(registry)
  const missing = missingImages(images, commit)
  for (const image of images) await checkPrivate(image)

  if (missing.length > 0) {
    run('scripts/quality.sh')
    if (checkRepository() !== commit) throw new Error('The commit changed during the validation.')

    // The images come from the commit itself: no ignored file, such as .env, can enter them.
    mkdirSync(join(work, 'source'))
    run('git', 'archive', '--output', join(work, 'source.tar'), commit)
    run('tar', '-xf', join(work, 'source.tar'), '-C', join(work, 'source'))
    builderCreated = true
    run(
      'docker', 'buildx', 'create', '--name', builder, '--driver', 'docker-container',
      ...(isLocal(images[0].host) ? ['--driver-opt', 'network=host'] : []),
    )
    // Everything is built before the first push, which then only reads the build cache.
    for (const image of missing) build(image, commit, '--output', 'type=cacheonly')

    // Someone may have published this version in the meantime.
    for (const image of missingImages(missing, commit)) {
      try {
        build(image, commit, '--push')
      } catch {
        throw new Error(
          `The push of ${image.reference} did not finish.\n` +
            `Run "git checkout ${commit}" and this command again: it pushes only what is missing.`,
        )
      }
      await checkPrivate(image)
    }
    if (missingImages(images, commit).length > 0) throw new Error('The registry does not show the pushed images yet.')
  }

  console.log(`\nPublished from commit ${commit}, and refused to anonymous visitors:`)
  for (const { reference } of images) console.log(`  ${reference}`)
}

function cleanUp() {
  if (builderCreated) spawnSync('docker', ['buildx', 'rm', '--force', builder])
  rmSync(work, { recursive: true, force: true })
}
for (const signal of ['SIGINT', 'SIGTERM']) {
  process.on(signal, () => {
    cleanUp()
    process.exit(1)
  })
}

try {
  await main()
} catch (error) {
  console.error(`\n${error.message}`)
  process.exitCode = 1
} finally {
  cleanUp()
}
