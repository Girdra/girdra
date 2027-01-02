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
  it('lets only the page of the portal embed the challenge of Cloudflare', () => {
    const portal =
      /location = \/portal \{[^}]*Content-Security-Policy "([^"]+)"/.exec(template)?.[1] ?? ''
    const part = (name: string) =>
      portal
        .split(';')
        .map((value) => value.trim())
        .find((value) => value.startsWith(`${name} `))
    expect(part('script-src')).toBe("script-src 'self' https://challenges.cloudflare.com")
    expect(part('frame-src')).toBe("frame-src 'self' blob: https://challenges.cloudflare.com")
    expect(part('connect-src')).toBe("connect-src 'self' https://challenges.cloudflare.com")
    // Everything else of the policy is that of the rest of the application.
    const rest = (value: string) =>
      value
        .split(';')
        .map((entry) => entry.trim())
        .filter((entry) => !/^(script|frame|connect)-src /.test(entry))
        .join('; ')
    expect(rest(portal)).toBe(rest(policy))
    expect(policy).not.toContain('challenges.cloudflare.com')
  })
  it('keeps scripts and connections on the same origin', () => {
    expect(directive('script-src')).toBe("script-src 'self'")
    expect(directive('connect-src')).toBe("connect-src 'self'")
  })
})
