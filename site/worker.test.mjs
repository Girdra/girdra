import assert from 'node:assert/strict'
import { test } from 'node:test'
import worker from './worker.js'

const get = (url, init) => worker.fetch(new Request(url, init))

test('answers the Go tools for the module and its packages', async () => {
  for (const path of ['/girdra', '/girdra/cmd/api']) {
    const response = await get(`https://girdra.dev${path}?go-get=1`)
    assert.equal(response.status, 200)
    assert.match(
      await response.text(),
      /<meta name="go-import" content="girdra\.dev\/girdra git https:\/\/github\.com\/NyeKo-ItL\/girdra">/,
    )
  }
})

test('sends browsers to the repository', async () => {
  const response = await get('https://girdra.dev/girdra/cmd/api')
  assert.equal(response.status, 302)
  assert.equal(response.headers.get('location'), 'https://github.com/NyeKo-ItL/girdra')
})

test('redirects to HTTPS and to the bare domain, on a fixed host', async () => {
  const cases = {
    'http://girdra.dev/girdra?go-get=1': 'https://girdra.dev/girdra?go-get=1',
    'https://www.girdra.dev//example.org': 'https://girdra.dev//example.org',
    'https://www.girdra.com/': 'https://girdra.com/',
  }
  for (const [from, to] of Object.entries(cases)) {
    const response = await get(from)
    assert.equal(response.status, 301)
    assert.equal(response.headers.get('location'), to)
  }
  assert.equal((await get('https://girdra.com/x')).headers.get('location'), 'https://girdra.dev/')
})

test('serves the home page and refuses the rest', async () => {
  assert.equal((await get('https://girdra.dev/')).status, 200)
  assert.equal((await get('https://girdra.dev/girdra-other')).status, 404)
  assert.equal((await get('https://girdra.dev/', { method: 'POST' })).status, 405)
})
