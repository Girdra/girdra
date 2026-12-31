import { describe, expect, it } from 'vitest'
import { createSerialExecutor } from './serialExecutor'

describe('sérialisation du coffre hors ligne', () => {
  it('évite de perdre une mise à jour concurrente read-modify-write', async () => {
    const serialize = createSerialExecutor()
    let value = 0

    await Promise.all(
      Array.from({ length: 8 }, () =>
        serialize(async () => {
          const current = value
          await Promise.resolve()
          value = current + 1
        }),
      ),
    )

    expect(value).toBe(8)
  })
})
