import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'

const template = readFileSync(join(__dirname, '../nginx.conf.template'), 'utf8')
const policy = /add_header Content-Security-Policy "([^"]+)"/.exec(template)?.[1] ?? ''
const directive = (name: string) =>
  policy
    .split(';')
    .map((part) => part.trim())
    .find((part) => part.startsWith(`${name} `))

describe('content security policy', () => {
  it('lets the pages show the GitHub avatar of a signed-in visitor, and nothing else from outside', () => {
    expect(directive('img-src')).toBe(
      "img-src 'self' data: blob: https://avatars.githubusercontent.com",
    )
  })
  it('keeps scripts and connections on the same origin', () => {
    expect(directive('script-src')).toBe("script-src 'self'")
    expect(directive('connect-src')).toBe("connect-src 'self'")
  })
})
