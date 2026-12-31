import { describe, expect, it } from 'vitest'
import { ensureRandomUuid } from './randomUuid'

describe('ensureRandomUuid', () => {
  it('provides distinct version 4 identifiers when the browser has none', () => {
    const insecure = {
      getRandomValues: <T extends ArrayBufferView>(values: T) =>
        crypto.getRandomValues(values as never) as T,
    } as Crypto
    ensureRandomUuid(insecure)

    const values = Array.from({ length: 50 }, () => insecure.randomUUID())
    expect(new Set(values).size).toBe(50)
    for (const value of values) {
      expect(value).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/)
    }
  })

  it('keeps the browser implementation', () => {
    const randomUUID = () => '00000000-0000-4000-8000-000000000000' as const
    const secure = { randomUUID } as unknown as Crypto
    ensureRandomUuid(secure)
    expect(secure.randomUUID).toBe(randomUUID)
  })
})
