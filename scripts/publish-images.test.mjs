// Runs publish-images.mjs in a temporary repository. A small program replaces "docker buildx", and an HTTP
// server on the loopback interface plays the registry seen by anonymous visitors: nothing is built or sent.
import assert from 'node:assert/strict'
import { execFileSync, spawn } from 'node:child_process'
import { cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { createServer } from 'node:http'
import { tmpdir } from 'node:os'
import { delimiter, join } from 'node:path'
import { afterEach, beforeEach, test } from 'node:test'

// $STATE/log lists the commands, $STATE/images maps each published image to its commit, $STATE/failure names an
// image whose push fails.
const fakeDocker = `#!/usr/bin/env node
const { execFileSync } = require('node:child_process')
const { appendFileSync, readFileSync, writeFileSync } = require('node:fs')
const { STATE, REAL_PATH } = process.env
const args = process.argv.slice(2)
if (args[0] === 'compose') {
  execFileSync('docker', args, { stdio: 'inherit', env: { ...process.env, PATH: REAL_PATH } })
  process.exit()
}
appendFileSync(STATE + '/log', args.join(' ') + '\\n')
const images = JSON.parse(readFileSync(STATE + '/images'))
if (args[1] === 'imagetools') {
  const commit = images[args[3]]
  if (!commit) {
    console.error('ERROR: ' + args[3] + (commit === null ? ': 403 Forbidden' : ': not found'))
    process.exit(1)
  }
  const image = { config: { Labels: { 'org.opencontainers.image.revision': commit } } }
  console.log(JSON.stringify({ 'linux/amd64': image, 'linux/arm64': image }))
}
if (args.includes('--push')) {
  const name = args[args.indexOf('--tag') + 1]
  if (name.includes(readFileSync(STATE + '/failure', 'utf8'))) process.exit(1)
  images[name] = args.find((arg) => arg.includes('image.revision=')).split('=')[1]
  writeFileSync(STATE + '/images', JSON.stringify(images))
}
`

let work, checkout, state, server, registry, isPublic, reference

const git = (...args) => execFileSync('git', args, { cwd: checkout, encoding: 'utf8' }).trim()
const commitFile = (name, content) => {
  writeFileSync(join(checkout, name), content, { mode: 0o755 })
  git('add', '.')
  git('commit', '--quiet', '--message', name)
  return git('rev-parse', 'HEAD')
}
const setImages = (images) => writeFileSync(join(state, 'images'), JSON.stringify(images))
const published = () => JSON.parse(readFileSync(join(state, 'images')))
const setFailure = (name) => writeFileSync(join(state, 'failure'), name)
const pushes = () => readFileSync(join(state, 'log'), 'utf8').split('\n').filter((line) => line.includes('--push'))

const publish = () =>
  new Promise((resolve) => {
    const child = spawn(process.execPath, ['scripts/publish-images.mjs', '--registry', registry], {
      cwd: checkout,
      env: {
        ...process.env,
        PATH: join(work, 'bin') + delimiter + process.env.PATH,
        REAL_PATH: process.env.PATH,
        STATE: state,
        GIRDRA_VERSION: '9.9.9',
      },
    })
    let output = ''
    child.stdout.on('data', (data) => (output += data))
    child.stderr.on('data', (data) => (output += data))
    child.on('close', (status) => resolve({ status, output }))
  })

beforeEach(async () => {
  work = mkdtempSync(join(tmpdir(), 'girdra-publish-test-'))
  checkout = join(work, 'checkout')
  state = join(work, 'state')
  for (const directory of [state, join(work, 'bin'), join(checkout, 'scripts'), join(checkout, 'frontend')]) {
    mkdirSync(directory, { recursive: true })
  }
  writeFileSync(join(work, 'bin', 'docker'), fakeDocker, { mode: 0o755 })
  writeFileSync(join(state, 'log'), '')
  setImages({})
  setFailure('none')

  const root = join(import.meta.dirname, '..')
  for (const file of ['compose.yaml', 'scripts/publish-images.mjs']) cpSync(join(root, file), join(checkout, file))
  execFileSync('git', ['init', '--quiet', '--bare', join(work, 'origin')])
  git('init', '--quiet', '--initial-branch', 'main')
  for (const [name, value] of [['user.name', 'Test'], ['user.email', 'test@girdra.test'], ['commit.gpgsign', 'false']]) {
    git('config', name, value)
  }
  git('remote', 'add', 'origin', join(work, 'origin'))
  commitFile('scripts/quality.sh', '#!/bin/sh\necho quality >>"$STATE/log"\n')
  git('push', '--quiet', 'origin', 'main')

  isPublic = () => false
  server = createServer((request, response) => {
    const { pathname } = new URL(request.url, 'http://registry')
    if (pathname === '/token') {
      response.writeHead(isPublic() ? 200 : 403).end(JSON.stringify({ token: 'anonymous' }))
    } else if (request.headers.authorization === 'Bearer anonymous') {
      response.writeHead(200).end('{}')
    } else {
      response.writeHead(401, { 'WWW-Authenticate': `Bearer realm="http://${registry}/token",service="test"` }).end()
    }
  })
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve))
  registry = `127.0.0.1:${server.address().port}`
  const version = /GIRDRA_VERSION:-([^}]+)/.exec(readFileSync(join(checkout, 'compose.yaml'), 'utf8'))[1]
  reference = (name) => `${registry}/nyeko-itl/girdra-${name}:${version}`
})

afterEach(() => {
  server.close()
  rmSync(work, { recursive: true, force: true })
})

test('validates, builds both images, then pushes them', async () => {
  const commit = git('rev-parse', 'HEAD')
  const { status, output } = await publish()
  assert.equal(status, 0, output)
  assert.deepEqual(published(), { [reference('api')]: commit, [reference('web')]: commit })

  const log = readFileSync(join(state, 'log'), 'utf8')
  const steps = log.split('\n').map((line) => /^quality|cacheonly|--push|buildx rm/.exec(line)?.[0]).filter(Boolean)
  assert.deepEqual(steps, ['quality', 'cacheonly', 'cacheonly', '--push', '--push', 'buildx rm'])
  const version = reference('api').split(':').at(-1)
  for (const push of pushes()) {
    assert.match(push, /--platform linux\/amd64,linux\/arm64 /)
    assert.ok(push.includes(`APP_VERSION=${version}+${commit.slice(0, 12)} `))
    assert.ok(push.includes(`image.version=${version} `))
  }
})

test('refuses a modified repository', async () => {
  writeFileSync(join(checkout, 'new-file'), '')
  const { status, output } = await publish()
  assert.equal(status, 1)
  assert.match(output, /uncommitted changes or untracked files/)
  assert.deepEqual(pushes(), [])
})

test('refuses a commit that is not on origin/main', async () => {
  commitFile('local', '')
  const { status, output } = await publish()
  assert.equal(status, 1)
  assert.match(output, /not on origin\/main/)
  assert.deepEqual(pushes(), [])
})

test('refuses a failed validation', async () => {
  commitFile('scripts/quality.sh', '#!/bin/sh\nexit 1\n')
  git('push', '--quiet', 'origin', 'main')
  const { status } = await publish()
  assert.equal(status, 1)
  assert.doesNotMatch(readFileSync(join(state, 'log'), 'utf8'), /buildx (create|build)/)
})

test('never replaces a version published from another commit', async () => {
  for (const name of ['api', 'web']) {
    setImages({ [reference(name)]: 'a'.repeat(40) })
    const { status, output } = await publish()
    assert.equal(status, 1)
    assert.match(output, new RegExp(`girdra-${name}:.* is already published, from commit a{40}`))
  }
  assert.deepEqual(pushes(), [])
})

test('refuses to guess when the registry does not answer clearly', async () => {
  setImages({ [reference('web')]: null })
  const { status, output } = await publish()
  assert.equal(status, 1)
  assert.match(output, /Cannot read .*girdra-web.*403 Forbidden/s)
  assert.deepEqual(pushes(), [])
})

test('finishes a push that stopped after the first image, also when main has moved on', async () => {
  const commit = git('rev-parse', 'HEAD')
  setFailure('girdra-web')
  const stopped = await publish()
  assert.equal(stopped.status, 1)
  assert.ok(stopped.output.includes(`git checkout ${commit}`), stopped.output)
  assert.deepEqual(published(), { [reference('api')]: commit })

  setFailure('none')
  commitFile('later', '')
  git('push', '--quiet', 'origin', 'main')
  assert.equal((await publish()).status, 1)
  git('checkout', '--quiet', commit)
  writeFileSync(join(state, 'log'), '')
  const { status, output } = await publish()
  assert.equal(status, 0, output)
  assert.equal(pushes().length, 1)
  assert.match(pushes()[0], /girdra-web/)

  // Everything is there: one more run only checks.
  writeFileSync(join(state, 'log'), '')
  assert.equal((await publish()).status, 0)
  assert.doesNotMatch(readFileSync(join(state, 'log'), 'utf8'), /quality|buildx build/)
})

test('reports a public package, before the push when it already exists', async () => {
  isPublic = () => true
  const { status, output } = await publish()
  assert.equal(status, 1)
  assert.match(output, /girdra-api IS PUBLIC/)
  assert.deepEqual(pushes(), [])
})

test('reports a package that becomes public with the push, and stops there', async () => {
  isPublic = () => Object.keys(published()).length > 0
  const { status, output } = await publish()
  assert.equal(status, 1)
  assert.match(output, /girdra-api IS PUBLIC/)
  assert.equal(pushes().length, 1)
})
