#!/usr/bin/env node
// Installs Girdra with compose.yaml as a user would, then restarts, backs up, restores and adds HTTPS.
//   node scripts/test-install.mjs
// It builds the images from this checkout, unless GIRDRA_API_IMAGE, GIRDRA_WEB_IMAGE and GIRDRA_VERSION
// name existing ones. With --published, it uses the images that compose.yaml names by default.
// DOCKER_DEFAULT_PLATFORM=linux/amd64 tests another architecture; Docker then needs its containerd image store.
// Everything it creates has a unique name and is removed at the end. It needs a few minutes, so
// scripts/quality.sh does not run it.
import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { X509Certificate } from 'node:crypto'
import { cpSync, mkdirSync, mkdtempSync, readdirSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { request } from 'node:https'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { setTimeout as sleep } from 'node:timers/promises'

const root = join(import.meta.dirname, '..')
const work = mkdtempSync(join(tmpdir(), 'girdra-install-'))
const id = `girdra-install-${process.pid}`
const email = 'owner@girdra.test'
const password = 'a long enough password'
const attachment = Buffer.from('%PDF-1.4\n' + 'attachment content\n'.repeat(50_000) + '%%EOF\n')
const instances = []
const builtImages = []

const freePort = () =>
  new Promise((resolve) => {
    const server = createServer().listen(0, '127.0.0.1', () => {
      const { port } = server.address()
      server.close(() => resolve(port))
    })
  })

async function eventually(description, check) {
  let last
  for (let attempt = 0; attempt < 120; attempt++) {
    try {
      return await check()
    } catch (error) {
      last = error
      await sleep(1000)
    }
  }
  throw new Error(`${description}: ${last.message}`)
}

function images() {
  if (process.argv.includes('--published')) return {}
  const { GIRDRA_API_IMAGE, GIRDRA_WEB_IMAGE, GIRDRA_VERSION } = process.env
  if (GIRDRA_API_IMAGE && GIRDRA_WEB_IMAGE && GIRDRA_VERSION) {
    return { GIRDRA_API_IMAGE, GIRDRA_WEB_IMAGE, GIRDRA_VERSION }
  }
  const names = { GIRDRA_API_IMAGE: `${id}-api`, GIRDRA_WEB_IMAGE: `${id}-web`, GIRDRA_VERSION: 'test' }
  for (const [name, context] of [[names.GIRDRA_API_IMAGE, root], [names.GIRDRA_WEB_IMAGE, join(root, 'frontend')]]) {
    builtImages.push(`${name}:test`)
    execFileSync('docker', ['build', '--quiet', '--tag', `${name}:test`, context], { stdio: 'inherit' })
  }
  return names
}

/** One installation in its own directory, made of the published files only. */
class Instance {
  constructor(name, port, variables) {
    this.directory = join(work, name)
    this.origin = `http://localhost:${port}`
    this.variables = { COMPOSE_PROJECT_NAME: `${id}-${name}`, GIRDRA_LISTEN: `127.0.0.1:${port}`, ...variables }
    mkdirSync(join(this.directory, 'scripts'), { recursive: true })
    cpSync(join(root, 'compose.yaml'), join(this.directory, 'compose.yaml'))
    for (const script of ['backup.sh', 'restore.sh']) {
      cpSync(join(root, 'scripts', script), join(this.directory, 'scripts', script))
    }
    this.configure({})
    instances.push(this)
  }

  configure(variables) {
    Object.assign(this.variables, variables)
    writeFileSync(
      join(this.directory, '.env'),
      Object.entries(this.variables).map(([name, value]) => `${name}=${value}\n`).join(''),
    )
  }

  run(command, ...args) {
    // The .env file alone configures the instance, whatever the calling shell exports.
    const env = Object.fromEntries(
      Object.entries(process.env).filter(([name]) => !/^(GIRDRA_|COMPOSE_|TRUSTED_|ALLOW_)/.test(name)),
    )
    const result = spawnSync(command, args, { cwd: this.directory, env, encoding: 'utf8' })
    result.output = `${result.stdout}${result.stderr}`
    return result
  }

  must(command, ...args) {
    const result = this.run(command, ...args)
    assert.equal(result.status, 0, `${command} ${args.join(' ')}\n${result.output}`)
    return result.stdout.trim()
  }

  compose(...args) {
    return this.must('docker', 'compose', ...args)
  }

  async call(method, path, { body, headers = {}, status = 200 } = {}) {
    const json = body && !(body instanceof FormData)
    const response = await fetch(this.origin + path, {
      method,
      headers: {
        Origin: this.publicOrigin ?? this.origin,
        ...(this.token && { Authorization: `Bearer ${this.token}` }),
        ...(json && { 'Content-Type': 'application/json' }),
        ...headers,
      },
      body: json ? JSON.stringify(body) : body,
    })
    const content = Buffer.from(await response.arrayBuffer())
    assert.equal(response.status, status, `${method} ${path}: ${content.subarray(0, 300)}`)
    return { content, headers: response.headers, json: () => JSON.parse(content) }
  }

  setupStatus() {
    return eventually('the setup status', async () => (await this.call('GET', '/api/setup')).json().required)
  }

  async signIn() {
    this.token = undefined
    const login = await this.call('POST', '/api/auth/password/login', { body: { email, password } })
    const cookie = login.headers.getSetCookie().map((value) => value.split(';')[0]).join('; ')
    this.token = (await this.call('POST', '/api/auth/refresh', { headers: { Cookie: cookie } })).json().accessToken
    assert.ok(this.token, 'no access token')
  }

  attachments() {
    return this.call('GET', `/api/v1/attachments?ownerType=item&itemId=${this.item.id}`).then((response) => {
      const value = response.json()
      return value.items ?? value
    })
  }

  async upload(name) {
    const { version } = (await this.call('GET', `/api/v1/items/${this.item.id}`)).json()
    const body = new FormData()
    body.set('ownerType', 'item')
    body.set('itemId', this.item.id)
    body.set('parentVersion', String(version))
    body.set('file', new Blob([attachment], { type: 'application/pdf' }), name)
    return this.call('POST', '/api/v1/attachments', { body, status: 201 })
  }

  async firstItem() {
    const [list] = (await this.call('GET', '/api/v1/lists')).json()
    const items = (await this.call('GET', `/api/v1/items?listId=${list.id}`)).json()
    return items[0]
  }

  /** The account, an item, its attachment and an encrypted setting are all there. */
  async verify(item) {
    assert.equal(await this.setupStatus(), false)
    await this.signIn()
    this.item = item
    assert.equal((await this.call('GET', `/api/v1/items/${item.id}`)).json().title, item.title)
    const [stored, ...others] = await this.attachments()
    assert.equal(others.length, 0, 'unexpected attachment')
    const preview = await this.call('GET', `/api/v1/attachments/${stored.id}/preview`)
    assert.ok(preview.content.equals(attachment), 'the attachment changed')
    const settings = (await this.call('GET', '/api/v1/settings/runtime')).json()
    assert.equal(settings.smtpPasswordConfigured, true, 'the encrypted setting is lost')
  }
}

/** Accepts the pinned certificate only: its name is not the domain, but it is the one Traefik served first. */
const pinnedCertificate = (pinned) => (_name, certificate) =>
  certificate.raw.equals(new X509Certificate(pinned).raw) ? undefined : new Error('unexpected certificate')

/** HTTPS through Traefik. The certificate must be the one that was pinned, never any certificate. */
const secure = (domain, port, path, pinned) =>
  new Promise((resolve, reject) => {
    request(
      { host: '127.0.0.1', port, path, servername: domain, ca: pinned, checkServerIdentity: pinnedCertificate(pinned), headers: { Host: domain } },
      (response) => {
        response.resume()
        response.on('end', () => resolve(response.statusCode))
      },
    ).on('error', reject).end()
  })

async function main() {
  const variables = images()

  console.log('Fresh installation')
  const first = new Instance('first', await freePort(), variables)
  first.compose('up', '--detach')
  assert.equal(await first.setupStatus(), true)
  assert.equal(first.compose('port', 'web', '8080'), first.variables.GIRDRA_LISTEN)
  const mongo = first.compose('ps', '--quiet', 'mongo')
  assert.equal(execFileSync('docker', ['port', mongo], { encoding: 'utf8' }), '', 'MongoDB is published')
  const anonymous = first.run('docker', 'compose', 'exec', '-T', 'mongo', 'mongosh', '--quiet', '--norc',
    'mongodb://mongo/girdra', '--eval', 'db.settings.countDocuments()')
  assert.match(anonymous.output, /requires authentication/)

  const code = /setup code: ([A-Z0-9]+)/.exec(first.compose('logs', 'api'))[1]
  await first.call('POST', '/api/setup', {
    body: { code, email, password, publicAddress: first.origin, sampleData: true },
    status: 204,
  })
  await first.signIn()
  const item = (first.item = await first.firstItem())
  await first.upload('first.pdf')
  const settings = (await first.call('GET', '/api/v1/settings/runtime')).json()
  const keep = { mode: 'keep' }
  await first.call('PUT', '/api/v1/settings/runtime', {
    body: {
      ...Object.fromEntries(Object.entries(settings).filter(([name]) => writable.includes(name))),
      googleClientSecret: keep,
      sessionSecret: keep,
      smtpHost: 'smtp.girdra.test',
      smtpPort: 587,
      smtpUseStartTls: true,
      smtpUsername: 'girdra',
      smtpPassword: { mode: 'replace', value: 'smtp password' },
      smtpFrom: 'girdra@girdra.test',
    },
  })
  await first.verify(item)

  console.log('Restart, then new containers')
  first.compose('restart')
  await first.verify(item)
  first.compose('down')
  first.compose('up', '--detach')
  await first.verify(item)

  console.log('Backup')
  first.must('scripts/backup.sh')
  const [name, ...others] = readdirSync(join(first.directory, 'backups'))
  assert.equal(others.length, 0)
  const archive = join(first.directory, 'backups', name)
  assert.equal(statSync(archive).mode & 0o777, 0o600)
  await first.verify(item)

  console.log('Restoration on a blank instance')
  const second = new Instance('second', await freePort(), variables)
  assert.notEqual(second.run('scripts/backup.sh').status, 0, 'a blank instance was backed up')
  second.must('scripts/restore.sh', archive)
  // Sign-in only works at the public address, which is still the one of the first instance.
  second.publicOrigin = first.origin
  await second.verify(item)
  const secret = (instance) =>
    instance.compose('exec', '-T', 'mongo', 'sha256sum', '/run/girdra/root-password', '/run/girdra/app-password', '/run/girdra/replica-key')
  assert.notEqual(secret(first), secret(second), 'two installations share a password')

  console.log('Restoration over existing data')
  await first.upload('second.pdf')
  const refused = first.run('scripts/restore.sh', archive)
  assert.equal(refused.status, 1)
  assert.match(refused.output, /already holds data/)
  assert.equal((await first.attachments()).length, 2)
  first.must('scripts/restore.sh', '--replace', archive)
  await first.verify(item)

  console.log('HTTPS with Traefik')
  // No authority can validate a .internal name: Traefik keeps its default certificate, which the test accepts.
  const domain = 'girdra.internal'
  const [httpPort, httpsPort] = [await freePort(), await freePort()]
  writeFileSync(
    join(second.directory, 'compose.override.yaml'),
    `services:\n  traefik:\n    ports: !override ['127.0.0.1:${httpPort}:80', '127.0.0.1:${httpsPort}:443']\n`,
  )
  second.configure({
    COMPOSE_PROFILES: 'traefik',
    GIRDRA_DOMAIN: domain,
    GIRDRA_PROXY_NETWORK: `10.213.${process.pid % 256}`,
  })
  second.compose('up', '--detach')
  // The default certificate is self-signed and regenerated at each start: read it once, then require that exact one.
  let ca = ''
  await eventually('the default certificate', async () => {
    ca = spawnSync(
      'sh',
      ['-c', `openssl s_client -connect 127.0.0.1:${httpsPort} -servername ${domain} </dev/null 2>/dev/null | openssl x509`],
      { encoding: 'utf8' },
    ).stdout
    assert.match(ca, /BEGIN CERTIFICATE/)
  })
  await eventually('HTTPS', async () => assert.equal(await secure(domain, httpsPort, '/api/setup', ca), 200))
  // Without the trusted proxy, the web server would answer 403 to what looks like plain HTTP.
  assert.equal(await secure(domain, httpsPort, '/', ca), 200)
  const plain = await fetch(`http://127.0.0.1:${httpPort}/`, { redirect: 'manual', headers: { Host: domain } })
  assert.equal(plain.status, 301)
  await second.verify(item)

  console.log('Installation: OK')
}

// Settings that the interface sends back unchanged.
const writable = [
  'oidcIssuer', 'googleClientId', 'googleRedirectUrl', 'allowedGoogleEmail', 'appDomain', 'authDisabled',
  'mcpEnabled', 'mcpPublicBaseUrl', 'mcpAllowedOrigins', 'version',
]

function cleanUp() {
  for (const instance of instances) {
    instance.run('docker', 'compose', '--profile', '*', 'down', '--volumes', '--timeout', '5')
  }
  for (const image of builtImages) spawnSync('docker', ['image', 'rm', image])
  rmSync(work, { recursive: true, force: true })
}
process.on('SIGINT', () => {
  cleanUp()
  process.exit(130)
})

try {
  await main()
} catch (error) {
  console.error(error)
  for (const instance of instances) {
    console.error(instance.run('docker', 'compose', '--profile', '*', 'ps', '--all').output)
    console.error(instance.run('docker', 'compose', '--profile', '*', 'logs', '--tail', '15', 'api', 'web').output)
  }
  process.exitCode = 1
} finally {
  cleanUp()
}
